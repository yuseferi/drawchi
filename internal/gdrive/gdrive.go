// Package gdrive implements the storage provider using the Google Drive v3 API.
package gdrive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

const (
	defaultAPI    = "https://www.googleapis.com/drive/v3"
	defaultUpload = "https://www.googleapis.com/upload/drive/v3"
	fileFields    = "id,name,version,headRevisionId,modifiedTime,webViewLink,parents"
	mimeType      = "application/vnd.excalidraw+json"
)

// maxListPages bounds library listing: 5 pages of 100 files (500 total). The cap
// is documented in docs/google-drive.md.
const maxListPages = 5

// Client talks to the Drive API with per-request bearer credentials.
type Client struct {
	apiBase    string
	uploadBase string
	hc         httpclient.Client
}

var _ provider.Provider = (*Client)(nil)

// New constructs a client. Empty base URLs and a nil HTTP client use defaults.
func New(apiBase, uploadBase string, hc httpclient.Client) *Client {
	if apiBase == "" {
		apiBase = defaultAPI
	}
	if uploadBase == "" {
		uploadBase = defaultUpload
	}
	if hc == nil {
		hc = httpclient.New()
	}
	return &Client{strings.TrimRight(apiBase, "/"), strings.TrimRight(uploadBase, "/"), hc}
}

// Kind identifies this provider as Google Drive.
func (*Client) Kind() string { return "gdrive" }

type driveFile struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	HeadRevisionID string      `json:"headRevisionId"`
	Version        string      `json:"version"`
	Size           json.Number `json:"size"`
	ModifiedTime   string      `json:"modifiedTime"`
	WebViewLink    string      `json:"webViewLink"`
	Parents        []string    `json:"parents"`
	Trashed        bool        `json:"trashed"`
}

type fileList struct {
	NextPageToken string      `json:"nextPageToken"`
	Files         []driveFile `json:"files"`
}

// About returns the signed-in user's profile as exposed by Drive.
func (c *Client) About(ctx context.Context, token string) (email, displayName, photoURL string, err error) {
	var result struct {
		User struct {
			Email       string `json:"emailAddress"`
			DisplayName string `json:"displayName"`
			PhotoURL    string `json:"photoLink"`
		} `json:"user"`
	}
	err = c.jsonRequest(ctx, token, httpclient.MethodGet, c.apiBase+"/about", url.Values{"fields": {"user(emailAddress,displayName,photoLink)"}}, "", nil, &result)
	return result.User.Email, result.User.DisplayName, result.User.PhotoURL, err
}

// Read retrieves metadata and contents of a Drive file.
func (c *Client) Read(ctx context.Context, cred provider.Credentials, loc provider.Location) (provider.File, error) {
	if loc.FileID == "" {
		return provider.File{}, fmt.Errorf("Google Drive file ID is required: %w", provider.ErrInvalidInput)
	}
	// Metadata and content are separate requests. If the file changes in between, the bytes
	// could belong to a newer version than the one recorded, so confirm the version is
	// unchanged after downloading and retry a couple of times if it isn't.
	for attempt := 0; ; attempt++ {
		f, err := c.metadata(ctx, cred.Token, loc.FileID)
		if err != nil {
			return provider.File{}, err
		}
		data, err := c.request(ctx, cred.Token, httpclient.MethodGet, c.apiBase+"/files/"+url.PathEscape(loc.FileID), url.Values{"alt": {"media"}, "supportsAllDrives": {"true"}}, "", nil)
		if err != nil {
			return provider.File{}, err
		}
		after, err := c.metadata(ctx, cred.Token, loc.FileID)
		if err != nil {
			return provider.File{}, err
		}
		if after.revision() == f.revision() || attempt == 2 {
			return provider.File{Data: data, Location: resolveLocation(loc, after), ModifiedAt: after.ModifiedTime}, nil
		}
	}
}

func (c *Client) metadata(ctx context.Context, token, id string) (driveFile, error) {
	var f driveFile
	err := c.jsonRequest(ctx, token, httpclient.MethodGet, c.apiBase+"/files/"+url.PathEscape(id), url.Values{"fields": {fileFields + ",trashed"}, "supportsAllDrives": {"true"}}, "", nil, &f)
	if err != nil {
		return f, err
	}
	if f.Trashed {
		return f, fmt.Errorf("Google Drive file is in the trash: %w", provider.ErrNotFound)
	}
	return f, nil
}

// Write creates or updates a file after checking the currently visible version.
// Drive does not provide an atomic version-conditional upload, so the check and
// upload are separate requests.
func (c *Client) Write(ctx context.Context, cred provider.Credentials, loc provider.Location, data []byte, baseRev string, force bool, _ string) (provider.WriteResult, error) {
	if loc.FileID == "" {
		if loc.Name == "" {
			return provider.WriteResult{}, fmt.Errorf("Google Drive file name is required: %w", provider.ErrInvalidInput)
		}
		folder := loc.FolderID
		if folder == "" {
			folder = "root"
		}
		loc.FolderID = folder
		q := "name = '" + escapeQuery(loc.Name) + "' and '" + escapeQuery(folder) + "' in parents and trashed = false"
		var found fileList
		err := c.jsonRequest(ctx, cred.Token, httpclient.MethodGet, c.apiBase+"/files", url.Values{"q": {q}, "fields": {"files(id,version,headRevisionId,modifiedTime,webViewLink)"}, "supportsAllDrives": {"true"}, "includeItemsFromAllDrives": {"true"}}, "", nil, &found)
		if err != nil {
			return provider.WriteResult{}, err
		}
		if len(found.Files) != 0 {
			f := found.Files[0]
			if !force {
				return provider.WriteResult{}, conflict(f)
			}
			loc.FileID = f.ID
			return c.uploadMedia(ctx, cred.Token, loc, f, data)
		}
		return c.create(ctx, cred.Token, loc, data)
	}

	f, err := c.metadata(ctx, cred.Token, loc.FileID)
	if err != nil {
		return provider.WriteResult{}, err
	}
	// Drive can advance version for server-side metadata changes. Older
	// clients stored a numeric version, so require an exact match for those.
	if !force && (baseRev == "" || (baseRev != f.revision() && baseRev != f.Version)) {
		return provider.WriteResult{}, conflict(f)
	}
	return c.uploadMedia(ctx, cred.Token, loc, f, data)
}

func (f driveFile) revision() string {
	if f.HeadRevisionID != "" {
		return "head:" + f.HeadRevisionID
	}
	return f.Version
}

func conflict(f driveFile) *provider.ConflictError {
	return &provider.ConflictError{RemoteRev: f.revision(), RemoteModifiedAt: f.ModifiedTime, RemoteWebURL: f.WebViewLink}
}

func (c *Client) create(ctx context.Context, token string, loc provider.Location, data []byte) (provider.WriteResult, error) {
	return c.createWithMime(ctx, token, loc, data, mimeType)
}

func multipartRelated(metadata []byte, mimeType string, data []byte) (string, []byte, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", nil, err
	}
	boundary := "drawchi-" + hex.EncodeToString(random[:])
	var body bytes.Buffer
	fmt.Fprintf(&body, "--%s\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n", boundary)
	body.Write(metadata)
	fmt.Fprintf(&body, "\r\n--%s\r\nContent-Type: %s\r\n\r\n", boundary, mimeType)
	body.Write(data)
	fmt.Fprintf(&body, "\r\n--%s--\r\n", boundary)
	return "multipart/related; boundary=" + boundary, body.Bytes(), nil
}

func (c *Client) createWithMime(ctx context.Context, token string, loc provider.Location, data []byte, mimeType string) (provider.WriteResult, error) {
	metadata, err := json.Marshal(struct {
		Name     string   `json:"name"`
		MimeType string   `json:"mimeType"`
		Parents  []string `json:"parents"`
	}{loc.Name, mimeType, []string{loc.FolderID}})
	if err != nil {
		return provider.WriteResult{}, err
	}
	contentType, body, err := multipartRelated(metadata, mimeType, data)
	if err != nil {
		return provider.WriteResult{}, err
	}
	var f driveFile
	err = c.jsonRequest(ctx, token, httpclient.MethodPost, c.uploadBase+"/files", url.Values{"uploadType": {"multipart"}, "fields": {fileFields}, "supportsAllDrives": {"true"}}, contentType, body, &f)
	if err != nil {
		return provider.WriteResult{}, err
	}
	return provider.WriteResult{Location: resolveLocation(loc, f)}, nil
}

func (c *Client) uploadMedia(ctx context.Context, token string, loc provider.Location, current driveFile, data []byte) (provider.WriteResult, error) {
	return c.uploadMediaWithMime(ctx, token, loc, current, data, mimeType)
}

func (c *Client) uploadMediaWithMime(ctx context.Context, token string, loc provider.Location, current driveFile, data []byte, mimeType string) (provider.WriteResult, error) {
	loc = resolveLocation(loc, current)
	var f driveFile
	err := c.jsonRequest(ctx, token, httpclient.MethodPatch, c.uploadBase+"/files/"+url.PathEscape(loc.FileID), url.Values{"uploadType": {"media"}, "fields": {fileFields}, "supportsAllDrives": {"true"}}, mimeType, data, &f)
	if err != nil {
		return provider.WriteResult{}, err
	}
	return provider.WriteResult{Location: resolveLocation(loc, f)}, nil
}

// List returns up to maxListPages pages of visible .excalidraw files.
func (c *Client) List(ctx context.Context, cred provider.Credentials, folder provider.Location) ([]provider.Entry, error) {
	q := "trashed = false and name contains '.excalidraw'"
	if folder.FolderID != "" {
		q += " and '" + escapeQuery(folder.FolderID) + "' in parents"
	}
	params := url.Values{"q": {q}, "fields": {"nextPageToken,files(id,name,version,headRevisionId,size,modifiedTime,webViewLink,parents)"}, "pageSize": {"100"}, "supportsAllDrives": {"true"}, "includeItemsFromAllDrives": {"true"}}
	entries := make([]provider.Entry, 0)
	for page := 0; page < maxListPages; page++ {
		var result fileList
		if err := c.jsonRequest(ctx, cred.Token, httpclient.MethodGet, c.apiBase+"/files", params, "", nil, &result); err != nil {
			return nil, err
		}
		for _, f := range result.Files {
			if !(strings.HasSuffix(f.Name, ".excalidraw") || strings.HasSuffix(f.Name, ".excalidraw.enc")) {
				continue
			}
			size, _ := f.Size.Int64()
			loc := provider.Location{Provider: "gdrive", AccountID: folder.AccountID, Encrypted: strings.HasSuffix(f.Name, ".excalidraw.enc")}
			if len(f.Parents) > 0 && f.Parents[0] == folder.FolderID {
				loc.FolderName = folder.FolderName
			}
			entries = append(entries, provider.Entry{Name: f.Name, Location: resolveLocation(loc, f), Size: size, ModifiedAt: f.ModifiedTime})
		}
		if result.NextPageToken == "" {
			break
		}
		params.Set("pageToken", result.NextPageToken)
	}
	return entries, nil
}

func escapeQuery(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}

// resolveLocation preserves caller-owned display/account fields when the API
// omits optional fields, while replacing fields returned by Drive.
func resolveLocation(loc provider.Location, f driveFile) provider.Location {
	loc.Provider = "gdrive"
	if f.ID != "" {
		loc.FileID = f.ID
	}
	if f.Name != "" {
		loc.Name = f.Name
	}
	loc.Rev = f.revision()
	loc.WebURL = f.WebViewLink
	if len(f.Parents) > 0 {
		loc.FolderID = f.Parents[0]
	}
	return loc
}

// CreateFolder creates a Drive folder named name inside parent ("" or "root" = My Drive) and
// returns its id. Folders created by drawchi stay accessible under the drive.file scope.
func (c *Client) CreateFolder(ctx context.Context, cred provider.Credentials, name, parent string) (id, created string, err error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return "", "", fmt.Errorf("folder name must be 1 to 255 characters: %w", provider.ErrInvalidInput)
	}
	if parent == "" {
		parent = "root"
	}
	meta, err := json.Marshal(map[string]any{"name": name, "mimeType": "application/vnd.google-apps.folder", "parents": []string{parent}})
	if err != nil {
		return "", "", err
	}
	var f struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err = c.jsonRequest(ctx, cred.Token, httpclient.MethodPost, c.apiBase+"/files", url.Values{"fields": {"id,name"}, "supportsAllDrives": {"true"}}, "application/json", meta, &f); err != nil {
		return "", "", err
	}
	if f.ID == "" {
		return "", "", errors.New("Google Drive did not return the new folder")
	}
	return f.ID, f.Name, nil
}

func (c *Client) jsonRequest(ctx context.Context, token, method, endpoint string, query url.Values, contentType string, body []byte, out any) error {
	data, err := c.request(ctx, token, method, endpoint, query, contentType, body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("invalid Google Drive response: %w", err)
	}
	return nil
}

func (c *Client) request(ctx context.Context, token, method, endpoint string, query url.Values, contentType string, body []byte) ([]byte, error) {
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req := &httpclient.Request{Method: method, URL: endpoint, Header: httpclient.Header{}, Body: body}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.hc.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("Google Drive request failed: %v: %w", err, provider.ErrNetwork)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiError(resp.StatusCode, resp.Body)
	}
	return resp.Body, nil
}

func apiError(status int, data []byte) error {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &envelope)
	message := "Google Drive request failed"
	var kind error
	switch status {
	case httpclient.StatusUnauthorized:
		message, kind = "Google sign-in expired — reconnect Google Drive", provider.ErrAuthRequired
	case httpclient.StatusForbidden:
		message, kind = "Google Drive access forbidden — drive.file only sees files drawchi created or you picked", provider.ErrForbidden
		for _, e := range envelope.Error.Errors {
			if e.Reason == "rateLimitExceeded" || e.Reason == "userRateLimitExceeded" {
				message, kind = "Google Drive rate limit exceeded", provider.ErrRateLimited
				break
			}
		}
	case httpclient.StatusNotFound:
		message, kind = "Google Drive file not found", provider.ErrNotFound
	case httpclient.StatusTooManyRequests:
		message, kind = "Google Drive rate limit exceeded — try again in a minute", provider.ErrRateLimited
	}
	if envelope.Error.Message != "" {
		message += " (" + envelope.Error.Message + ")"
	}
	if kind != nil {
		return fmt.Errorf("%s: %w", message, kind)
	}
	return fmt.Errorf("%s (HTTP %d)", message, status)
}
