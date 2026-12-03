package gdrive

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

var _ provider.Historian = (*Client)(nil)
var _ provider.SiblingWriter = (*Client)(nil)

func (c *Client) History(ctx context.Context, cred provider.Credentials, loc provider.Location, limit int) ([]provider.Revision, error) {
	out := []provider.Revision{}
	if limit <= 0 {
		return out, nil
	}
	if loc.FileID == "" {
		return nil, provider.ErrInvalidInput
	}
	params := url.Values{"fields": {"nextPageToken,revisions(id,modifiedTime,size,lastModifyingUser(displayName))"}, "pageSize": {strconv.Itoa(limit)}}
	for {
		var result struct {
			NextPageToken string `json:"nextPageToken"`
			Revisions     []struct {
				ID           string      `json:"id"`
				ModifiedTime string      `json:"modifiedTime"`
				Size         json.Number `json:"size"`
				User         struct {
					DisplayName string `json:"displayName"`
				} `json:"lastModifyingUser"`
			} `json:"revisions"`
		}
		if err := c.jsonRequest(ctx, cred.Token, httpclient.MethodGet, c.apiBase+"/files/"+url.PathEscape(loc.FileID)+"/revisions", params, "", nil, &result); err != nil {
			return nil, err
		}
		for _, r := range result.Revisions {
			size, _ := r.Size.Int64()
			out = append(out, provider.Revision{ID: r.ID, CreatedAt: r.ModifiedTime, Size: size, Author: r.User.DisplayName, WebURL: loc.WebURL})
		}
		if len(out) > limit {
			out = append([]provider.Revision(nil), out[len(out)-limit:]...)
		}
		if result.NextPageToken == "" {
			break
		}
		if result.NextPageToken == params.Get("pageToken") {
			return nil, fmt.Errorf("Google Drive returned repeated revision page token")
		}
		params.Set("pageToken", result.NextPageToken)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

func (c *Client) ReadRevision(ctx context.Context, cred provider.Credentials, loc provider.Location, id string) ([]byte, error) {
	if loc.FileID == "" || id == "" {
		return nil, provider.ErrInvalidInput
	}
	return c.request(ctx, cred.Token, httpclient.MethodGet, c.apiBase+"/files/"+url.PathEscape(loc.FileID)+"/revisions/"+url.PathEscape(id), url.Values{"alt": {"media"}}, "", nil)
}

func (c *Client) WriteSibling(ctx context.Context, cred provider.Credentials, loc provider.Location, ext string, data []byte, mimeType, _ string) (string, error) {
	if loc.FolderID == "" || loc.Name == "" {
		if loc.FileID == "" {
			return "", provider.ErrInvalidInput
		}
		f, err := c.metadata(ctx, cred.Token, loc.FileID)
		if err != nil {
			return "", err
		}
		if loc.FolderID == "" && len(f.Parents) > 0 {
			loc.FolderID = f.Parents[0]
		}
		if loc.Name == "" {
			loc.Name = f.Name
		}
	}
	if loc.FolderID == "" || loc.Name == "" {
		return "", provider.ErrInvalidInput
	}
	loc.Name = strings.TrimSuffix(loc.Name, path.Ext(loc.Name)) + ext
	q := "name = '" + escapeQuery(loc.Name) + "' and '" + escapeQuery(loc.FolderID) + "' in parents and trashed = false"
	var found fileList
	if err := c.jsonRequest(ctx, cred.Token, httpclient.MethodGet, c.apiBase+"/files", url.Values{"q": {q}, "fields": {"files(id,webViewLink)"}, "supportsAllDrives": {"true"}, "includeItemsFromAllDrives": {"true"}}, "", nil, &found); err != nil {
		return "", err
	}
	var r provider.WriteResult
	var err error
	if len(found.Files) > 0 {
		loc.FileID = found.Files[0].ID
		r, err = c.uploadMediaWithMime(ctx, cred.Token, loc, found.Files[0], data, mimeType)
		if err == nil && r.Location.WebURL == "" {
			r.Location.WebURL = found.Files[0].WebViewLink
		}
	} else {
		loc.FileID = ""
		r, err = c.createWithMime(ctx, cred.Token, loc, data, mimeType)
	}
	return r.Location.WebURL, err
}
