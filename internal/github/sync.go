package github

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"unicode"

	"github.com/yuseferi/drawvault/internal/session"
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	Sessions   *session.Manager
	cacheMu    sync.Mutex
	cache      map[discoveryKey]discoveryEntry
}

func NewClient(baseURL string, httpClient *http.Client, sessions *session.Manager) *Client {
	if baseURL == "" {
		baseURL = "https://api.github.com"
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTPClient: httpClient, Sessions: sessions}
}

type RemoteFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Sha     string `json:"sha"`
	Size    int64  `json:"size"`
	HTMLURL string `json:"htmlUrl"`
}

type PushResult struct {
	Sha       string `json:"sha"`
	CommitURL string `json:"commitUrl"`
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

func repoPath(c session.Config) string {
	return "/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo)
}

func (c *Client) request(cfg session.Config, method, endpoint string, body any, out any) (int, error) {
	status, _, err := c.requestWithHeaders(cfg, method, endpoint, body, out)
	return status, err
}

func (c *Client) requestWithHeaders(cfg session.Config, method, endpoint string, body any, out any) (int, http.Header, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.BaseURL+endpoint, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, friendlyError(cfg, endpoint, 0, "", nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var payload struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(b, &payload)
		if payload.Message == "" {
			payload.Message = strings.TrimSpace(string(b))
		}
		return resp.StatusCode, resp.Header, friendlyError(cfg, endpoint, resp.StatusCode, payload.Message, resp.Header)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, resp.Header, fmt.Errorf("decode GitHub response: %w", err)
		}
	}
	return resp.StatusCode, resp.Header, nil
}

func (c *Client) ListRemoteFiles(cfg session.Config) ([]RemoteFile, error) {
	cfg = session.NormalizeConfig(cfg)
	var err error
	cfg, err = c.resolveBranch(cfg)
	if err != nil {
		return nil, err
	}
	var contents []content
	status, err := c.request(cfg, http.MethodGet, repoPath(cfg)+"/contents/"+escapedPath(cfg.Directory)+"?ref="+url.QueryEscape(cfg.Branch), nil, &contents)
	if isEmptyRepo(err) {
		return []RemoteFile{}, nil
	}
	if status == http.StatusNotFound && !isBranchError(err) {
		if _, repoErr := c.getRepository(cfg); repoErr != nil {
			return nil, repoErr
		}
		return []RemoteFile{}, nil
	}
	if err != nil {
		return nil, c.withDefaultBranch(cfg, err)
	}
	files := []RemoteFile{}
	for _, f := range contents {
		if f.Type == "file" && strings.HasSuffix(f.Name, ".excalidraw") {
			files = append(files, RemoteFile{Name: f.Name, Path: f.Path, Sha: f.Sha, Size: f.Size, HTMLURL: f.HTMLURL})
		}
	}
	return files, nil
}

func (c *Client) Pull(cfg session.Config, remotePath string) (session.Session, error) {
	cfg = session.NormalizeConfig(cfg)
	var err error
	cfg, err = c.resolveBranch(cfg)
	if err != nil {
		return session.Session{}, err
	}
	var f content
	status, err := c.request(cfg, http.MethodGet, repoPath(cfg)+"/contents/"+escapedPath(remotePath)+"?ref="+url.QueryEscape(cfg.Branch), nil, &f)
	if err != nil {
		if status == http.StatusNotFound && !isBranchError(err) && !isEmptyRepo(err) {
			if _, repoErr := c.getRepository(cfg); repoErr != nil {
				return session.Session{}, repoErr
			}
		}
		return session.Session{}, c.withDefaultBranch(cfg, err)
	}
	if f.Encoding != "base64" {
		return session.Session{}, fmt.Errorf("unsupported GitHub content encoding %q", f.Encoding)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(f.Content, "\n", ""), "\r", ""))
	if err != nil {
		return session.Session{}, fmt.Errorf("decode GitHub content: %w", err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(decoded, &doc); err != nil {
		return session.Session{}, fmt.Errorf("decode remote scene: %w", err)
	}
	tags := []string{}
	// Prefer the new tags, falling back to legacy tags when they are absent.
	for _, key := range []string{"drawvault", "goexcali"} {
		raw, ok := doc[key]
		if !ok {
			continue
		}
		var metadata map[string]json.RawMessage
		if err := json.Unmarshal(raw, &metadata); err != nil || metadata == nil {
			return session.Session{}, fmt.Errorf("invalid %s metadata", key)
		}
		if rawTags, ok := metadata["tags"]; ok {
			if len(rawTags) == 0 || rawTags[0] != '[' {
				return session.Session{}, fmt.Errorf("invalid %s tags: expected an array of strings", key)
			}
			if err := json.Unmarshal(rawTags, &tags); err != nil {
				return session.Session{}, fmt.Errorf("invalid %s tags: %w", key, err)
			}
			break
		}
	}
	title := strings.TrimSuffix(path.Base(remotePath), ".excalidraw")
	return c.Sessions.UpsertRemote(remotePath, f.Sha, title, string(decoded), tags)
}

func sceneWithTags(scene string, tags []string) (string, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(scene), &doc); err != nil {
		return "", fmt.Errorf("decode scene: %w", err)
	}
	if doc == nil {
		return "", fmt.Errorf("scene must be an object")
	}
	// Remove stale legacy tags so clearing tags cannot resurrect them on the next pull.
	// Preserve unrelated legacy metadata and unrecognized values.
	if raw, ok := doc["goexcali"]; ok {
		var legacy map[string]json.RawMessage
		if json.Unmarshal(raw, &legacy) == nil && legacy != nil {
			delete(legacy, "tags")
			if len(legacy) == 0 {
				delete(doc, "goexcali")
			} else {
				encoded, err := json.Marshal(legacy)
				if err != nil {
					return "", err
				}
				doc["goexcali"] = encoded
			}
		}
	}
	metadata := map[string]json.RawMessage{}
	if raw, ok := doc["drawvault"]; ok {
		if err := json.Unmarshal(raw, &metadata); err != nil || metadata == nil {
			metadata = map[string]json.RawMessage{}
		}
	}
	if len(tags) > 0 {
		encodedTags, err := json.Marshal(tags)
		if err != nil {
			return "", err
		}
		metadata["tags"] = encodedTags
	} else {
		delete(metadata, "tags")
	}
	if len(metadata) > 0 {
		encodedMetadata, err := json.Marshal(metadata)
		if err != nil {
			return "", err
		}
		doc["drawvault"] = encodedMetadata
	} else {
		delete(doc, "drawvault")
	}
	b, err := json.Marshal(doc)
	return string(b), err
}

func slug(title string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if sep && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			sep = false
		} else {
			sep = true
		}
	}
	if b.Len() == 0 {
		return "untitled"
	}
	return b.String()
}

func (c *Client) Push(cfg session.Config, id string) (PushResult, error) {
	cfg = session.NormalizeConfig(cfg)
	s, err := c.Sessions.Load(id)
	if err != nil {
		return PushResult{}, err
	}
	cfg, err = c.resolveBranch(cfg)
	if err != nil {
		return PushResult{}, err
	}
	remotePath := s.GithubPath
	if remotePath == "" {
		remotePath = path.Join(cfg.Directory, slug(s.Title)+".excalidraw")
	}
	endpoint := repoPath(cfg) + "/contents/" + escapedPath(remotePath)
	var existing content
	status, err := c.request(cfg, http.MethodGet, endpoint+"?ref="+url.QueryEscape(cfg.Branch), nil, &existing)
	if err != nil && !(status == http.StatusNotFound && !isBranchError(err)) && !isEmptyRepo(err) {
		return PushResult{}, c.withDefaultBranch(cfg, err)
	}
	if err != nil && status == http.StatusNotFound && !isEmptyRepo(err) {
		if _, repoErr := c.getRepository(cfg); repoErr != nil {
			return PushResult{}, repoErr
		}
	}
	if err == nil && existing.Sha == "" {
		return PushResult{}, fmt.Errorf("GitHub response missing file sha")
	}
	pushedScene, err := sceneWithTags(s.SceneJSON, s.Tags)
	if err != nil {
		return PushResult{}, err
	}
	body := struct {
		Message string `json:"message"`
		Content string `json:"content"`
		Branch  string `json:"branch"`
		Sha     string `json:"sha,omitempty"`
	}{"chore(diagram): update " + s.Title + " via drawvault", base64.StdEncoding.EncodeToString([]byte(pushedScene)), cfg.Branch, existing.Sha}
	var response struct {
		Content struct {
			Sha string `json:"sha"`
		} `json:"content"`
		Commit struct {
			HTMLURL string `json:"html_url"`
		} `json:"commit"`
	}
	_, err = c.request(cfg, http.MethodPut, endpoint, body, &response)
	if err != nil {
		return PushResult{}, c.withDefaultBranch(cfg, err)
	}
	if response.Content.Sha == "" {
		return PushResult{}, fmt.Errorf("GitHub response missing content sha")
	}
	c.clearDiscoveryCache(cfg)
	if err := c.Sessions.MarkPushed(id, remotePath, response.Content.Sha, s.SceneJSON, s.Tags); err != nil {
		return PushResult{}, err
	}
	return PushResult{Sha: response.Content.Sha, CommitURL: response.Commit.HTMLURL}, nil
}
