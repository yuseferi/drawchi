package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"sync"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

type Client struct {
	BaseURL string
	HTTP    httpclient.Client
	cacheMu sync.Mutex
	cache   map[discoveryKey]discoveryEntry
}

var _ provider.Provider = (*Client)(nil)

func New(baseURL string, hc httpclient.Client) *Client {
	if baseURL == "" {
		baseURL = "https://api.github.com"
	}
	if hc == nil {
		hc = httpclient.New()
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: hc}
}

func (c *Client) Kind() string { return "github" }

type config struct{ Token, Owner, Repo, Branch string }

func normalizeConfig(c config) config {
	c.Token, c.Owner, c.Repo, c.Branch = strings.TrimSpace(c.Token), strings.TrimSpace(c.Owner), strings.TrimSuffix(strings.TrimSpace(c.Repo), ".git"), strings.TrimSpace(c.Branch)
	return c
}

// ParseRepoRef accepts a GitHub owner/repo, HTTPS URL, or SSH clone URL.
func ParseRepoRef(s string) (owner, repo string, ok bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "git@github.com:") {
		s = strings.TrimPrefix(s, "git@github.com:")
	} else if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "", "", false
		}
		s = u.Path
	} else if strings.ContainsAny(s, "@:") {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) != 2 {
		return "", "", false
	}
	owner, repo = parts[0], strings.TrimSuffix(parts[1], ".git")
	if owner == "" || repo == "" || owner == "." || owner == ".." || repo == "." || repo == ".." || strings.ContainsAny(owner+repo, "?# \t\r\n") {
		return "", "", false
	}
	return owner, repo, true
}

type content struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Sha      string `json:"sha"`
	Size     int64  `json:"size"`
	HTMLURL  string `json:"html_url"`
	Type     string `json:"type"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

func escapedPath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
func repoPath(cfg config) string {
	return "/repos/" + url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo)
}

func (c *Client) request(ctx context.Context, cfg config, method, endpoint string, body, out any) (int, error) {
	status, _, err := c.requestWithHeaders(ctx, cfg, method, endpoint, body, out)
	return status, err
}

func (c *Client) requestWithHeaders(ctx context.Context, cfg config, method, endpoint string, body, out any) (int, httpclient.Header, error) {
	var data []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		data = b
	}
	req := &httpclient.Request{Method: method, URL: c.BaseURL + endpoint, Header: httpclient.Header{}, Body: data}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if method == httpclient.MethodGet {
		// GitHub responses are cacheable for 60s, so the browser's fetch cache can hand
		// back a stale sha and turn every write into a false conflict. Per the Fetch spec,
		// a conditional header switches the request to cache mode "no-store" (Cache-Control
		// itself isn't allowed by GitHub's CORS policy). The value never matches an ETag.
		req.Header.Set("If-None-Match", `"drawchi-bypass-cache"`)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(ctx, req)
	if err != nil {
		return 0, nil, friendlyError(cfg, endpoint, 0, "", nil)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b := resp.Body
		if len(b) > 4096 {
			b = b[:4096]
		}
		var payload struct {
			Message string            `json:"message"`
			Errors  []json.RawMessage `json:"errors"`
		}
		_ = json.Unmarshal(b, &payload)
		for _, detail := range payload.Errors {
			var text string
			if json.Unmarshal(detail, &text) != nil {
				var item struct {
					Message string `json:"message"`
				}
				_ = json.Unmarshal(detail, &item)
				text = item.Message
			}
			if text != "" {
				if payload.Message != "" {
					payload.Message += "; "
				}
				payload.Message += text
			}
		}
		if payload.Message == "" {
			payload.Message = strings.TrimSpace(string(b))
		}
		return resp.StatusCode, resp.Header, friendlyError(cfg, endpoint, resp.StatusCode, payload.Message, resp.Header)
	}
	if out != nil {
		if err := json.Unmarshal(resp.Body, out); err != nil {
			return resp.StatusCode, resp.Header, fmt.Errorf("decode GitHub response: %w", err)
		}
	}
	return resp.StatusCode, resp.Header, nil
}

func locationConfig(cred provider.Credentials, loc provider.Location) (config, error) {
	cfg := normalizeConfig(config{Token: cred.Token, Owner: loc.Owner, Repo: loc.Repo, Branch: loc.Branch})
	return cfg, validateDiscoveryConfig(cfg, true)
}

func (c *Client) User(ctx context.Context, token string) (login, name, avatarURL string, err error) {
	cfg := normalizeConfig(config{Token: token})
	if err = validateDiscoveryConfig(cfg, false); err != nil {
		return
	}
	var user struct {
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	_, err = c.request(ctx, cfg, httpclient.MethodGet, "/user", nil, &user)
	if err == nil && user.Login == "" {
		err = errors.New("GitHub returned no login")
	}
	return user.Login, user.Name, user.AvatarURL, err
}

func contentsEndpoint(cfg config, p string) string {
	return repoPath(cfg) + "/contents/" + escapedPath(strings.Trim(p, "/"))
}
func getEndpoint(cfg config, p string) string {
	return contentsEndpoint(cfg, p) + "?ref=" + url.QueryEscape(cfg.Branch)
}
func resolvedLocation(loc provider.Location, cfg config, file content) provider.Location {
	loc.Provider, loc.Owner, loc.Repo, loc.Branch = "github", cfg.Owner, cfg.Repo, cfg.Branch
	loc.Name, loc.Rev, loc.WebURL = path.Base(loc.Path), file.Sha, file.HTMLURL
	return loc
}

func (c *Client) Read(ctx context.Context, cred provider.Credentials, loc provider.Location) (provider.File, error) {
	cfg, err := locationConfig(cred, loc)
	if err != nil {
		return provider.File{}, err
	}
	cfg, err = c.resolveBranch(ctx, cfg)
	if err != nil {
		return provider.File{}, err
	}
	var file content
	_, err = c.request(ctx, cfg, httpclient.MethodGet, getEndpoint(cfg, loc.Path), nil, &file)
	if err != nil {
		if isEmptyRepo(err) {
			return provider.File{}, fmt.Errorf("file not found in empty repository: %w", provider.ErrNotFound)
		}
		return provider.File{}, c.withDefaultBranch(ctx, cfg, err)
	}
	if file.Encoding == "none" {
		if file.Sha == "" {
			return provider.File{}, errors.New("GitHub response missing file sha")
		}
		var blob content
		_, err = c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg)+"/git/blobs/"+url.PathEscape(file.Sha), nil, &blob)
		if err != nil {
			return provider.File{}, err
		}
		file.Encoding, file.Content = blob.Encoding, blob.Content
	}
	if file.Encoding != "base64" {
		return provider.File{}, fmt.Errorf("unsupported GitHub content encoding %q", file.Encoding)
	}
	data, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(file.Content, "\n", ""), "\r", ""))
	if err != nil {
		return provider.File{}, fmt.Errorf("decode GitHub content: %w", err)
	}
	return provider.File{Data: data, Location: resolvedLocation(loc, cfg, file)}, nil
}

func (c *Client) conflict(ctx context.Context, cfg config, p string, f content) *provider.ConflictError {
	result := &provider.ConflictError{RemoteRev: f.Sha, RemoteWebURL: f.HTMLURL}
	if f.Sha != "" {
		var commits []struct {
			Commit struct {
				Committer struct {
					Date string `json:"date"`
				} `json:"committer"`
			} `json:"commit"`
		}
		q := url.Values{"path": {p}, "sha": {cfg.Branch}, "per_page": {"1"}}
		if _, err := c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg)+"/commits?"+q.Encode(), nil, &commits); err == nil && len(commits) > 0 {
			result.RemoteModifiedAt = commits[0].Commit.Committer.Date
		}
	}
	return result
}

func (c *Client) Write(ctx context.Context, cred provider.Credentials, loc provider.Location, data []byte, baseRev string, force bool, message string) (provider.WriteResult, error) {
	cfg, err := locationConfig(cred, loc)
	if err != nil {
		return provider.WriteResult{}, err
	}
	cfg, err = c.resolveBranch(ctx, cfg)
	if err != nil {
		return provider.WriteResult{}, err
	}
	sha := baseRev
	if force || baseRev == "" {
		var current content
		status, readErr := c.request(ctx, cfg, httpclient.MethodGet, getEndpoint(cfg, loc.Path), nil, &current)
		if readErr != nil && !(status == httpclient.StatusNotFound && !isBranchError(readErr)) && !isEmptyRepo(readErr) {
			return provider.WriteResult{}, c.withDefaultBranch(ctx, cfg, readErr)
		}
		if readErr == nil {
			if current.Sha == "" {
				return provider.WriteResult{}, errors.New("GitHub response missing file sha")
			}
			if !force {
				return provider.WriteResult{}, c.conflict(ctx, cfg, loc.Path, current)
			}
			sha = current.Sha
		} else {
			sha = ""
		}
	}
	body := struct {
		Message string `json:"message"`
		Content string `json:"content"`
		Branch  string `json:"branch"`
		Sha     string `json:"sha,omitempty"`
	}{message, base64.StdEncoding.EncodeToString(data), cfg.Branch, sha}
	var response struct {
		Content content `json:"content"`
		Commit  struct {
			HTMLURL string `json:"html_url"`
		} `json:"commit"`
	}
	status, err := c.request(ctx, cfg, httpclient.MethodPut, contentsEndpoint(cfg, loc.Path), body, &response)
	if err != nil {
		var apiErr *apiError
		stale := status == httpclient.StatusConflict && !isEmptyRepo(err)
		if status == httpclient.StatusUnprocessableEntity && errors.As(err, &apiErr) {
			msg := strings.ToLower(apiErr.message)
			stale = strings.Contains(msg, "does not match") || strings.Contains(msg, "sha") && (strings.Contains(msg, "match") || strings.Contains(msg, "supplied"))
		}
		if stale {
			var current content
			readStatus, readErr := c.request(ctx, cfg, httpclient.MethodGet, getEndpoint(cfg, loc.Path), nil, &current)
			if readErr == nil {
				return provider.WriteResult{}, c.conflict(ctx, cfg, loc.Path, current)
			}
			if readStatus == httpclient.StatusNotFound && !isBranchError(readErr) {
				return provider.WriteResult{}, c.conflict(ctx, cfg, loc.Path, content{})
			}
			return provider.WriteResult{}, readErr
		}
		return provider.WriteResult{}, c.withDefaultBranch(ctx, cfg, err)
	}
	if response.Content.Sha == "" {
		return provider.WriteResult{}, errors.New("GitHub response missing content sha")
	}
	c.clearDiscoveryCache(cfg)
	return provider.WriteResult{Location: resolvedLocation(loc, cfg, response.Content), CommitURL: response.Commit.HTMLURL}, nil
}

func (c *Client) List(ctx context.Context, cred provider.Credentials, folder provider.Location) ([]provider.Entry, error) {
	cfg, err := locationConfig(cred, folder)
	if err != nil {
		return nil, err
	}
	cfg, err = c.resolveBranch(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var contents []content
	status, err := c.request(ctx, cfg, httpclient.MethodGet, getEndpoint(cfg, folder.Path), nil, &contents)
	if isEmptyRepo(err) {
		return []provider.Entry{}, nil
	}
	if status == httpclient.StatusNotFound && !isBranchError(err) {
		if _, repoErr := c.getRepository(ctx, cfg); repoErr != nil {
			return nil, repoErr
		}
		return []provider.Entry{}, nil
	}
	if err != nil {
		return nil, c.withDefaultBranch(ctx, cfg, err)
	}
	entries := []provider.Entry{}
	for _, f := range contents {
		if f.Type != "file" || !(strings.HasSuffix(f.Name, ".excalidraw") || strings.HasSuffix(f.Name, ".excalidraw.enc")) {
			continue
		}
		loc := folder
		loc.Encrypted = strings.HasSuffix(f.Name, ".excalidraw.enc")
		loc.Path = f.Path
		if loc.Path == "" {
			loc.Path = path.Join(folder.Path, f.Name)
		}
		entries = append(entries, provider.Entry{Name: f.Name, Location: resolvedLocation(loc, cfg, f), Size: f.Size})
	}
	return entries, nil
}
