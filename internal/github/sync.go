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
	"unicode"

	"github.com/yuseferi/goexcali/internal/session"
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	Sessions   *session.Manager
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
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.BaseURL+endpoint, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, fmt.Errorf("GitHub API: %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode GitHub response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func (c *Client) TestConnection(cfg session.Config) (bool, error) {
	cfg = session.NormalizeConfig(cfg)
	_, err := c.request(cfg, http.MethodGet, repoPath(cfg), nil, nil)
	return err == nil, err
}

func (c *Client) ListRemoteFiles(cfg session.Config) ([]RemoteFile, error) {
	cfg = session.NormalizeConfig(cfg)
	var contents []content
	status, err := c.request(cfg, http.MethodGet, repoPath(cfg)+"/contents/"+escapedPath(cfg.Directory)+"?ref="+url.QueryEscape(cfg.Branch), nil, &contents)
	if status == http.StatusNotFound {
		return []RemoteFile{}, nil
	}
	if err != nil {
		return nil, err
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
	var f content
	_, err := c.request(cfg, http.MethodGet, repoPath(cfg)+"/contents/"+escapedPath(remotePath)+"?ref="+url.QueryEscape(cfg.Branch), nil, &f)
	if err != nil {
		return session.Session{}, err
	}
	if f.Encoding != "base64" {
		return session.Session{}, fmt.Errorf("unsupported GitHub content encoding %q", f.Encoding)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(f.Content, "\n", ""), "\r", ""))
	if err != nil {
		return session.Session{}, fmt.Errorf("decode GitHub content: %w", err)
	}
	title := strings.TrimSuffix(path.Base(remotePath), ".excalidraw")
	return c.Sessions.UpsertRemote(remotePath, f.Sha, title, string(decoded))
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
	remotePath := s.GithubPath
	if remotePath == "" {
		remotePath = path.Join(cfg.Directory, slug(s.Title)+".excalidraw")
	}
	endpoint := repoPath(cfg) + "/contents/" + escapedPath(remotePath)
	var existing content
	status, err := c.request(cfg, http.MethodGet, endpoint+"?ref="+url.QueryEscape(cfg.Branch), nil, &existing)
	if err != nil && status != http.StatusNotFound {
		return PushResult{}, err
	}
	if err == nil && existing.Sha == "" {
		return PushResult{}, fmt.Errorf("GitHub response missing file sha")
	}
	body := struct {
		Message string `json:"message"`
		Content string `json:"content"`
		Branch  string `json:"branch"`
		Sha     string `json:"sha,omitempty"`
	}{"chore(diagram): update " + s.Title + " via GoExcali", base64.StdEncoding.EncodeToString([]byte(s.SceneJSON)), cfg.Branch, existing.Sha}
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
		return PushResult{}, err
	}
	if response.Content.Sha == "" {
		return PushResult{}, fmt.Errorf("GitHub response missing content sha")
	}
	if err := c.Sessions.MarkPushed(id, remotePath, response.Content.Sha, s.SceneJSON); err != nil {
		return PushResult{}, err
	}
	return PushResult{Sha: response.Content.Sha, CommitURL: response.Commit.HTMLURL}, nil
}
