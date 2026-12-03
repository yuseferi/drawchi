package github

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

type RepoOption struct {
	FullName      string `json:"fullName"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"defaultBranch"`
	CanPush       bool   `json:"canPush"`
	PushedAt      string `json:"pushedAt"`
}

type FolderOption struct {
	Path            string `json:"path"`
	ExcalidrawCount int    `json:"excalidrawCount"`
}

// maxDiscoveryPages bounds picker requests so a huge account cannot stall the
// wizard: 3 pages of 100 repositories or branches (300 total). The cap is
// documented in docs/github-sync.md.
const maxDiscoveryPages = 3

type discoveryKey struct {
	token                     [32]byte
	kind, owner, repo, branch string
}
type discoveryEntry struct {
	expires time.Time
	value   any
}

func cacheKey(kind string, cfg config) discoveryKey {
	return discoveryKey{token: sha256.Sum256([]byte(cfg.Token)), kind: kind, owner: strings.ToLower(cfg.Owner), repo: strings.ToLower(cfg.Repo), branch: cfg.Branch}
}

func (c *Client) cacheGet(key discoveryKey) (any, bool) {
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	entry, ok := c.cache[key]
	if ok && time.Now().Before(entry.expires) {
		return entry.value, true
	}
	if ok {
		delete(c.cache, key)
	}
	return nil, false
}

func (c *Client) cacheSet(key discoveryKey, value any) {
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	if c.cache == nil {
		c.cache = make(map[discoveryKey]discoveryEntry)
	}
	now := time.Now()
	for k, entry := range c.cache {
		if !now.Before(entry.expires) {
			delete(c.cache, k)
		}
	}
	if len(c.cache) >= 256 {
		for k := range c.cache {
			delete(c.cache, k)
			break
		}
	}
	c.cache[key] = discoveryEntry{expires: now.Add(time.Minute), value: value}
}

func (c *Client) clearDiscoveryCache(cfg config) {
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	for key := range c.cache {
		if key.token == sha256.Sum256([]byte(cfg.Token)) && (key.kind == "repos" || strings.EqualFold(key.owner, cfg.Owner) && strings.EqualFold(key.repo, cfg.Repo)) {
			delete(c.cache, key)
		}
	}
}

func validateDiscoveryConfig(cfg config, needsRepo bool) error {
	if cfg.Token == "" {
		return fmt.Errorf("GitHub token is required: %w", provider.ErrAuthRequired)
	}
	if needsRepo && (cfg.Owner == "" || cfg.Repo == "") {
		return fmt.Errorf("GitHub owner and repository are required: %w", provider.ErrInvalidInput)
	}
	return nil
}

func splitLinks(header string) []string {
	var links []string
	start := 0
	inURL, inQuote := false, false
	for i, ch := range header {
		switch ch {
		case '<':
			if !inQuote {
				inURL = true
			}
		case '>':
			if !inQuote {
				inURL = false
			}
		case '"':
			if !inURL {
				inQuote = !inQuote
			}
		case ',':
			if !inURL && !inQuote {
				links = append(links, header[start:i])
				start = i + 1
			}
		}
	}
	return append(links, header[start:])
}

// Follow only same-origin pagination links so a forged Link cannot receive the token.
func (c *Client) nextEndpoint(current string, headers httpclient.Header) (string, error) {
	for _, header := range headers.Values("Link") {
		for _, item := range splitLinks(header) {
			pieces := strings.Split(item, ";")
			if len(pieces) < 2 {
				continue
			}
			next := false
			for _, param := range pieces[1:] {
				name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
				if ok && strings.EqualFold(name, "rel") {
					for _, rel := range strings.Fields(strings.Trim(value, `"`)) {
						if rel == "next" {
							next = true
						}
					}
				}
			}
			if !next {
				continue
			}
			raw := strings.TrimSpace(pieces[0])
			if !strings.HasPrefix(raw, "<") || !strings.HasSuffix(raw, ">") {
				return "", errors.New("invalid GitHub pagination link")
			}
			ref, err := url.Parse(raw[1 : len(raw)-1])
			if err != nil {
				return "", fmt.Errorf("invalid GitHub pagination link: %w", err)
			}
			base, err := url.Parse(c.BaseURL)
			if err != nil {
				return "", err
			}
			currentURL, err := url.Parse(c.BaseURL + current)
			if err != nil {
				return "", err
			}
			resolved := currentURL.ResolveReference(ref)
			if !strings.EqualFold(base.Scheme, resolved.Scheme) || !strings.EqualFold(base.Host, resolved.Host) || resolved.User != nil {
				return "", errors.New("unsafe GitHub pagination link")
			}
			basePath := strings.TrimRight(base.EscapedPath(), "/")
			resolvedPath := resolved.EscapedPath()
			if !strings.HasPrefix(resolvedPath, basePath+"/") {
				return "", errors.New("unsafe GitHub pagination link")
			}
			endpoint := strings.TrimPrefix(resolvedPath, basePath)
			if resolved.RawQuery != "" {
				endpoint += "?" + resolved.RawQuery
			}
			return endpoint, nil
		}
	}
	return "", nil
}

func (c *Client) ListRepos(ctx context.Context, token string) ([]RepoOption, error) {
	cfg := normalizeConfig(config{Token: token})
	if err := validateDiscoveryConfig(cfg, false); err != nil {
		return nil, err
	}
	key := cacheKey("repos", cfg)
	if cached, ok := c.cacheGet(key); ok {
		return append([]RepoOption{}, cached.([]RepoOption)...), nil
	}
	results := []RepoOption{}
	endpoint := "/user/repos?per_page=100&sort=pushed&affiliation=owner,collaborator,organization_member"
	for page := 0; page < maxDiscoveryPages && endpoint != ""; page++ {
		var items []struct {
			FullName string `json:"full_name"`
			Owner    struct {
				Login string `json:"login"`
			} `json:"owner"`
			Name          string `json:"name"`
			Private       bool   `json:"private"`
			DefaultBranch string `json:"default_branch"`
			Permissions   struct {
				Push bool `json:"push"`
			} `json:"permissions"`
			PushedAt string `json:"pushed_at"`
		}
		_, headers, err := c.requestWithHeaders(ctx, cfg, httpclient.MethodGet, endpoint, nil, &items)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			results = append(results, RepoOption{FullName: item.FullName, Owner: item.Owner.Login, Name: item.Name, Private: item.Private, DefaultBranch: item.DefaultBranch, CanPush: item.Permissions.Push, PushedAt: item.PushedAt})
		}
		if page < maxDiscoveryPages-1 {
			endpoint, err = c.nextEndpoint(endpoint, headers)
			if err != nil {
				return nil, err
			}
		}
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].PushedAt > results[j].PushedAt })
	c.cacheSet(key, results)
	return append([]RepoOption{}, results...), nil
}

func (c *Client) ListBranches(ctx context.Context, token, owner, repoName string) ([]string, error) {
	cfg := normalizeConfig(config{Token: token, Owner: owner, Repo: repoName})
	if err := validateDiscoveryConfig(cfg, true); err != nil {
		return nil, err
	}
	cfg.Branch = ""
	key := cacheKey("branches", cfg)
	if cached, ok := c.cacheGet(key); ok {
		return append([]string{}, cached.([]string)...), nil
	}
	repo, err := c.getRepository(ctx, cfg)
	if err != nil {
		return nil, err
	}
	results := []string{}
	endpoint := repoPath(cfg) + "/branches?per_page=100"
	for page := 0; page < maxDiscoveryPages && endpoint != ""; page++ {
		var items []struct {
			Name string `json:"name"`
		}
		status, headers, err := c.requestWithHeaders(ctx, cfg, httpclient.MethodGet, endpoint, nil, &items)
		if status == httpclient.StatusConflict {
			c.cacheSet(key, results)
			return results, nil
		}
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			results = append(results, item.Name)
		}
		if page < maxDiscoveryPages-1 {
			endpoint, err = c.nextEndpoint(endpoint, headers)
			if err != nil {
				return nil, err
			}
		}
	}
	sort.Slice(results, func(i, j int) bool {
		if (results[i] == repo.DefaultBranch) != (results[j] == repo.DefaultBranch) {
			return results[i] == repo.DefaultBranch
		}
		return results[i] < results[j]
	})
	c.cacheSet(key, results)
	return append([]string{}, results...), nil
}

func (c *Client) ListFolders(ctx context.Context, token, owner, repo, branch string) ([]FolderOption, error) {
	cfg := normalizeConfig(config{Token: token, Owner: owner, Repo: repo, Branch: branch})
	if err := validateDiscoveryConfig(cfg, true); err != nil {
		return nil, err
	}
	key := cacheKey("folders", cfg)
	if cached, ok := c.cacheGet(key); ok {
		return append([]FolderOption{}, cached.([]FolderOption)...), nil
	}
	var err error
	cfg, err = c.resolveBranch(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	_, err = c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg)+"/git/trees/"+url.PathEscape(cfg.Branch)+"?recursive=1", nil, &tree)
	if isEmptyRepo(err) {
		results := []FolderOption{}
		c.cacheSet(key, results)
		return results, nil
	}
	if err != nil {
		return nil, c.withDefaultBranch(ctx, cfg, err)
	}
	counts := map[string]int{"": 0}
	for _, item := range tree.Tree {
		name := strings.Trim(item.Path, "/")
		if name == "" {
			continue
		}
		parent := name
		if item.Type != "tree" {
			parent = path.Dir(name)
			if parent == "." {
				parent = ""
			}
		}
		hidden := false
		for _, part := range strings.Split(parent, "/") {
			if strings.HasPrefix(part, ".") || part == "node_modules" {
				hidden = true
				break
			}
		}
		if hidden {
			continue
		}
		if item.Type == "tree" {
			if _, ok := counts[name]; !ok {
				counts[name] = 0
			}
		}
		if item.Type == "blob" && (strings.HasSuffix(name, ".excalidraw") || strings.HasSuffix(name, ".excalidraw.enc")) {
			counts[parent]++
		}
	}
	results := make([]FolderOption, 0, len(counts))
	for p, count := range counts {
		results = append(results, FolderOption{Path: p, ExcalidrawCount: count})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].ExcalidrawCount != results[j].ExcalidrawCount {
			return results[i].ExcalidrawCount > results[j].ExcalidrawCount
		}
		return results[i].Path < results[j].Path
	})
	c.cacheSet(key, results)
	return append([]FolderOption{}, results...), nil
}
