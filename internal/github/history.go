package github

import (
	"context"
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
	cfg, err := locationConfig(cred, loc)
	if err != nil {
		return nil, err
	}
	cfg, err = c.resolveBranch(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var commits []struct {
		SHA     string `json:"sha"`
		HTMLURL string `json:"html_url"`
		Author  struct {
			Login string `json:"login"`
		} `json:"author"`
		Commit struct {
			Message string `json:"message"`
			Author  struct {
				Name string `json:"name"`
				Date string `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	q := url.Values{"path": {loc.Path}, "sha": {cfg.Branch}, "per_page": {strconv.Itoa(limit)}}
	_, err = c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg)+"/commits?"+q.Encode(), nil, &commits)
	if err != nil {
		return nil, err
	}
	for _, v := range commits {
		if len(out) == limit {
			break
		}
		author := v.Author.Login
		if author == "" {
			author = v.Commit.Author.Name
		}
		out = append(out, provider.Revision{ID: v.SHA, CreatedAt: v.Commit.Author.Date, Author: author, Message: strings.SplitN(v.Commit.Message, "\n", 2)[0], WebURL: v.HTMLURL})
	}
	return out, nil
}

func (c *Client) ReadRevision(ctx context.Context, cred provider.Credentials, loc provider.Location, id string) ([]byte, error) {
	if id == "" {
		return nil, provider.ErrInvalidInput
	}
	loc.Branch = id
	f, err := c.Read(ctx, cred, loc)
	return f.Data, err
}

func (c *Client) WriteSibling(ctx context.Context, cred provider.Credentials, loc provider.Location, ext string, data []byte, _ string, message string) (string, error) {
	loc.Path = strings.TrimSuffix(loc.Path, path.Ext(loc.Path)) + ext
	r, err := c.Write(ctx, cred, loc, data, "", true, message)
	return r.Location.WebURL, err
}
