package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/yuseferi/drawchi/internal/cli"
	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

type GitHubBackend struct {
	client    *github.Client
	cred      provider.Credentials
	loc       provider.Location
	stateRoot string
	initMu    sync.Mutex
	mu        sync.Mutex
}

func NewGitHubBackend(ctx context.Context, repo, branch, dir string) (*GitHubBackend, error) {
	owner, name, ok := github.ParseRepoRef(repo)
	if !ok {
		return nil, errors.New("invalid GitHub repository")
	}
	token := cli.ResolveToken(ctx, "")
	return newGitHubBackend(ctx, github.New("", httpclient.NewWithHTTP(&http.Client{Timeout: 30 * time.Second})), provider.Credentials{Token: token}, provider.Location{Provider: "github", Owner: owner, Repo: name, Branch: branch, Path: dir}, ".")
}
func newGitHubBackend(ctx context.Context, c *github.Client, cred provider.Credentials, loc provider.Location, root string) (*GitHubBackend, error) {
	if err := cli.ValidRemoteDir(loc.Path); err != nil {
		return nil, err
	}
	loc.Path = strings.Trim(loc.Path, "/")
	b := &GitHubBackend{client: c, cred: cred, loc: loc, stateRoot: root}
	// Missing credentials are reported by tools instead of aborting MCP startup.
	if cred.Token == "" {
		return b, nil
	}
	if loc.Branch == "" {
		var err error
		loc.Branch, err = cli.ResolveDefaultBranch(ctx, c, cred, loc)
		if err != nil {
			return nil, err
		}
	}
	if _, err := cli.LoadState(root, loc); err != nil {
		return nil, err
	}
	b.loc = loc
	return b, nil
}

// ready retries token discovery so `gh auth login` can fix a running server.
func (b *GitHubBackend) ready(ctx context.Context) error {
	b.initMu.Lock()
	defer b.initMu.Unlock()
	if b.cred.Token != "" {
		return nil
	}
	token := cli.ResolveToken(ctx, "")
	if token == "" {
		return errors.New("GitHub token required. Set DRAWCHI_TOKEN or GITHUB_TOKEN, or run `gh auth login` (then retry); DRAWVAULT_TOKEN and GH_TOKEN are also supported")
	}
	cred := provider.Credentials{Token: token}
	loc := b.loc
	if loc.Branch == "" {
		var err error
		loc.Branch, err = cli.ResolveDefaultBranch(ctx, b.client, cred, loc)
		if err != nil {
			return err
		}
	}
	if _, err := cli.LoadState(b.stateRoot, loc); err != nil {
		return err
	}
	b.cred, b.loc = cred, loc
	return nil
}
func (b *GitHubBackend) file(p string) (provider.Location, error) {
	if err := validPath(p, false); err != nil {
		return provider.Location{}, err
	}
	loc := b.loc
	loc.Path = path.Join(loc.Path, p)
	loc.Name = path.Base(p)
	return loc, nil
}
func (b *GitHubBackend) List(ctx context.Context, folder string) ([]FileInfo, error) {
	if err := b.ready(ctx); err != nil {
		return nil, err
	}
	if err := validPath(folder, true); err != nil {
		return nil, err
	}
	base := strings.Trim(path.Join(b.loc.Path, folder), "/")
	if base == "." {
		base = ""
	}
	folders, err := b.client.ListFolders(ctx, b.cred.Token, b.loc.Owner, b.loc.Repo, b.loc.Branch)
	if err != nil {
		return nil, err
	}
	rows := []FileInfo{}
	for _, sub := range folders {
		if sub.ExcalidrawCount == 0 || base != "" && sub.Path != base && !strings.HasPrefix(sub.Path, base+"/") {
			continue
		}
		loc := b.loc
		loc.Path = sub.Path
		entries, err := b.client.List(ctx, b.cred, loc)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name, ".excalidraw") {
				continue
			}
			p := path.Join(sub.Path, e.Name)
			if b.loc.Path != "" {
				p = strings.TrimPrefix(p, b.loc.Path+"/")
			}
			h, err := b.History(ctx, p, 1)
			if err != nil {
				return nil, err
			}
			date := ""
			if len(h) > 0 {
				date = h[0].Date
			}
			rows = append(rows, FileInfo{e.Name, p, e.Size, date})
		}
	}
	return rows, nil
}
func (b *GitHubBackend) Read(ctx context.Context, p string) (File, error) {
	if err := b.ready(ctx); err != nil {
		return File{}, err
	}
	loc, err := b.file(p)
	if err != nil {
		return File{}, err
	}
	f, err := b.client.Read(ctx, b.cred, loc)
	return File{Data: f.Data, Revision: f.Location.Rev, URL: f.Location.WebURL}, err
}
func (b *GitHubBackend) Write(ctx context.Context, p string, data []byte, base, verb string, overwrite bool) (File, error) {
	if err := b.ready(ctx); err != nil {
		return File{}, err
	}
	loc, err := b.file(p)
	if err != nil {
		return File{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	state, err := cli.LoadState(b.stateRoot, b.loc)
	if err != nil {
		return File{}, err
	}
	if !overwrite && base != "" {
		return File{}, errors.New("drawing already exists")
	}
	// A known CLI base must not be silently discarded if someone changed the remote.
	if known := state.Files[p]; known != "" && known != base {
		return File{}, errors.New("conflict: remote revision differs from .drawchi/state.json; sync before writing")
	}
	r, err := b.client.Write(ctx, b.cred, loc, data, base, false, fmt.Sprintf("chore(diagram): %s %s via drawchi MCP", verb, path.Base(p)))
	if err != nil {
		return File{}, err
	}
	state.Files[p] = r.Location.Rev
	if err = cli.SaveState(b.stateRoot, state); err != nil {
		return File{}, fmt.Errorf("drawing written, but state could not be saved: %w", err)
	}
	return File{Data: data, Revision: r.Location.Rev, URL: r.Location.WebURL}, nil
}
func (b *GitHubBackend) History(ctx context.Context, p string, limit int) ([]Revision, error) {
	if err := b.ready(ctx); err != nil {
		return nil, err
	}
	loc, err := b.file(p)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	entries, err := b.client.History(ctx, b.cred, loc, limit)
	if err != nil {
		return nil, err
	}
	out := []Revision{}
	for _, r := range entries {
		out = append(out, Revision{r.ID, r.Message, r.CreatedAt, r.Author})
	}
	return out, nil
}
func (b *GitHubBackend) ReadRevision(ctx context.Context, p, rev string) ([]byte, error) {
	if err := b.ready(ctx); err != nil {
		return nil, err
	}
	loc, err := b.file(p)
	if err != nil {
		return nil, err
	}
	if rev == "" {
		return nil, errors.New("revision is required")
	}
	return b.client.ReadRevision(ctx, b.cred, loc, rev)
}
