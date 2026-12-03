// Package cli implements the drawchi command line interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuseferi/drawchi/internal/gdrive"
	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/vault"
)

const usage = `drawchi — sync Excalidraw files with GitHub or Google Drive

Usage: drawchi [options] <command> [options] [arguments]

Commands:
  ls                         List remote drawings
  pull [--force] [local-dir] Download remote drawings (default local-dir: .)
  push [--force] [files...]  Upload changed local drawings (default: *.excalidraw)
  status                     Compare local and remote drawings
  history <file>             List revisions for a drawing
  restore <file> <revision>  Write a historical revision locally
  check                      Check access to the repository or Drive folder
  mcp [options]              Serve diagram tools over MCP (stdio by default)
  version                    Print version
  help                       Show this help

Options:
  --provider name            github (default) or gdrive
  --repo owner/repo          GitHub repository (default: git origin)
  --branch name              GitHub branch (default: repository default)
  --dir path                 GitHub remote folder (default: diagrams)
  --folder id                Google Drive folder ID (default: root)
  --token token              GitHub token, or a Google Drive access token
  --google-client-id id      Google OAuth client ID (or DRAWCHI_GOOGLE_CLIENT_ID)
  --google-client-secret s   Google OAuth client secret (or DRAWCHI_GOOGLE_CLIENT_SECRET)
  --passphrase text          Passphrase for encrypted drawings (or DRAWCHI_PASSPHRASE)
  --encrypt                  Encrypt drawings pushed in this run (.excalidraw.enc)
  --json                     Machine-readable ls, status, history, or check
  --force                    Override conflicts for pull or push

GitHub tokens come from --token, DRAWCHI_TOKEN, DRAWVAULT_TOKEN, GITHUB_TOKEN,
GH_TOKEN, or gh auth token. Drive access tokens come from --token or
DRAWCHI_GOOGLE_TOKEN; otherwise drawchi signs in with Google's device flow and
caches the refresh token in your user config directory.

State is kept in .drawchi/state.json in the local directory. Legacy
.drawvault/state.json is read if .drawchi is absent and saved to .drawchi.
To work with a directory used with pull, run other commands from that directory. Restore changes
only the local file; push it to publish the restored version.
Exit codes: 0 success, 1 error, 2 usage, 3 conflict.

MCP options: --local dir | --repo owner/repo [--branch name] [--dir path],
             --read-only, --http :8080 (loopback by default).
`

type options struct {
	repo, branch, dir, token string
	provider, folder         string
	googleClientID           string
	googleClientSecret       string
	passphrase               string
	encrypt                  bool
	json, force              bool
}

type remoteClient interface {
	provider.Provider
	provider.Historian
}

type app struct {
	client     remoteClient
	github     *github.Client
	gdrive     *gdrive.Client
	out, err   io.Writer
	version    string
	passphrase string
	encrypt    bool
}

func (a *app) githubClient() *github.Client {
	if a.github != nil {
		return a.github
	}
	if client, ok := a.client.(*github.Client); ok {
		return client
	}
	return nil
}

// Run executes a command and returns its process exit code.
func Run(ctx context.Context, args []string, out, errOut io.Writer, version string) int {
	hc := &http.Client{Timeout: 30 * time.Second}
	gh := github.New("", httpclient.NewWithHTTP(hc))
	return (&app{client: gh, github: gh, gdrive: gdrive.New("", "", httpclient.NewWithHTTP(hc)), out: out, err: errOut, version: version}).run(ctx, args)
}

// Parse flags on either side of the command or positional arguments.
func parse(args []string) (options, string, []string, error) {
	var o options
	fs := flag.NewFlagSet("drawchi", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.repo, "repo", "", "")
	fs.StringVar(&o.branch, "branch", "", "")
	fs.StringVar(&o.dir, "dir", "diagrams", "")
	fs.StringVar(&o.token, "token", "", "")
	fs.StringVar(&o.provider, "provider", "github", "")
	fs.StringVar(&o.folder, "folder", "root", "")
	fs.StringVar(&o.googleClientID, "google-client-id", "", "")
	fs.StringVar(&o.googleClientSecret, "google-client-secret", "", "")
	fs.StringVar(&o.passphrase, "passphrase", "", "")
	fs.BoolVar(&o.encrypt, "encrypt", false, "")
	fs.BoolVar(&o.json, "json", false, "")
	fs.BoolVar(&o.force, "force", false, "")
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		if a == "-h" || a == "--help" {
			return o, "help", nil, nil
		}
		flags = append(flags, a)
		name := strings.TrimLeft(strings.SplitN(a, "=", 2)[0], "-")
		if (name == "repo" || name == "branch" || name == "dir" || name == "token" || name == "provider" || name == "folder" || name == "google-client-id" || name == "google-client-secret" || name == "passphrase") && !strings.Contains(a, "=") {
			if i+1 >= len(args) {
				return o, "", nil, fmt.Errorf("%s requires a value", a)
			}
			i++
			flags = append(flags, args[i])
		}
	}
	if err := fs.Parse(flags); err != nil {
		return o, "", nil, err
	}
	switch o.provider {
	case "", "github":
		o.provider = "github"
	case "gdrive", "drive":
		o.provider = "gdrive"
	default:
		return o, "", nil, fmt.Errorf("unknown provider %q (use github or gdrive)", o.provider)
	}
	if len(positional) == 0 {
		return o, "", nil, errors.New("missing command")
	}
	cmd, rest := positional[0], positional[1:]
	switch cmd {
	case "help", "version", "ls", "status", "check":
		if len(rest) != 0 {
			return o, "", nil, fmt.Errorf("%s takes no arguments", cmd)
		}
	case "pull":
		if len(rest) > 1 {
			return o, "", nil, errors.New("pull takes at most one directory")
		}
	case "push":
	case "history":
		if len(rest) != 1 {
			return o, "", nil, errors.New("history requires a file")
		}
	case "restore":
		if len(rest) != 2 {
			return o, "", nil, errors.New("restore requires a file and revision")
		}
	default:
		return o, "", nil, fmt.Errorf("unknown command %q", cmd)
	}
	if o.force && cmd != "push" && cmd != "pull" {
		return o, "", nil, errors.New("--force is only valid for pull and push")
	}
	if o.encrypt && cmd != "push" {
		return o, "", nil, errors.New("--encrypt is only valid for push")
	}
	if o.json && cmd != "ls" && cmd != "status" && cmd != "history" && cmd != "check" {
		return o, "", nil, errors.New("--json is only valid for ls, status, history and check")
	}
	return o, cmd, rest, nil
}

func (a *app) run(ctx context.Context, args []string) int {
	o, cmd, rest, err := parse(args)
	if err != nil {
		fmt.Fprintln(a.err, err)
		fmt.Fprintln(a.err, "Run drawchi help for usage.")
		return 2
	}
	if cmd == "help" {
		fmt.Fprint(a.out, usage)
		return 0
	}
	if cmd == "version" {
		fmt.Fprintln(a.out, a.version)
		return 0
	}
	a.passphrase = o.passphrase
	if a.passphrase == "" {
		a.passphrase = os.Getenv("DRAWCHI_PASSPHRASE")
	}
	a.encrypt = o.encrypt
	if o.provider == "gdrive" {
		return a.runDrive(ctx, o, cmd, rest)
	}
	return a.runGithub(ctx, o, cmd, rest)
}

func (a *app) runGithub(ctx context.Context, o options, cmd string, rest []string) int {
	var err error
	if o.repo == "" {
		b, e := exec.CommandContext(ctx, "git", "remote", "get-url", "origin").Output()
		if e != nil {
			fmt.Fprintln(a.err, "specify --repo or configure a GitHub origin")
			return 1
		}
		o.repo = strings.TrimSpace(string(b))
	}
	owner, repo, ok := github.ParseRepoRef(o.repo)
	if !ok {
		fmt.Fprintln(a.err, "invalid GitHub repository")
		return 2
	}
	o.token = ResolveToken(ctx, o.token)
	if o.token == "" {
		fmt.Fprintln(a.err, "GitHub token required: use --token, DRAWCHI_TOKEN, DRAWVAULT_TOKEN, GITHUB_TOKEN, GH_TOKEN or gh auth login")
		return 1
	}
	if err := validRemoteDir(o.dir); err != nil {
		fmt.Fprintln(a.err, err)
		return 2
	}
	loc := provider.Location{Provider: "github", Owner: owner, Repo: repo, Branch: o.branch, Path: strings.Trim(o.dir, "/")}
	cred := provider.Credentials{Token: o.token}
	if cmd == "check" {
		report, e := a.githubClient().Check(ctx, o.token, owner, repo, o.branch)
		if e != nil {
			fmt.Fprintln(a.err, e)
			return 1
		}
		if o.json {
			if e = outputJSON(a.out, report); e != nil {
				fmt.Fprintln(a.err, e)
				return 1
			}
		} else {
			for _, c := range report.Checks {
				fmt.Fprintf(a.out, "%s: %s: %s", c.ID, c.Status, c.Message)
				if c.Hint != "" {
					fmt.Fprintf(a.out, " (%s)", c.Hint)
				}
				fmt.Fprintln(a.out)
			}
		}
		if !report.OK {
			return 1
		}
		return 0
	}
	// Resolve the default explicitly, so state is bound to the actual branch, not
	// to an empty alias that can later point to a different branch.
	if loc.Branch == "" {
		loc.Branch, err = a.defaultBranch(ctx, cred, loc)
		if err != nil {
			fmt.Fprintln(a.err, err)
			return 1
		}
	}
	root := "."
	if cmd == "pull" && len(rest) == 1 {
		root = rest[0]
	}
	var code int
	switch cmd {
	case "ls":
		code, err = a.list(ctx, cred, loc, o.json)
	case "pull":
		code, err = a.pull(ctx, cred, loc, root, o.force)
	case "push":
		code, err = a.push(ctx, cred, loc, root, rest, o.force)
	case "status":
		code, err = a.status(ctx, cred, loc, root, o.json)
	case "history":
		code, err = a.history(ctx, cred, loc, rest[0], o.json)
	case "restore":
		code, err = a.restore(ctx, cred, loc, root, rest[0], rest[1])
	}
	if err != nil {
		fmt.Fprintln(a.err, err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

func validRemoteDir(dir string) error {
	if strings.ContainsAny(dir, "\\\x00") {
		return errors.New("invalid remote folder")
	}
	for _, s := range strings.Split(dir, "/") {
		if s == "." || s == ".." {
			return errors.New("invalid remote folder")
		}
	}
	return nil
}

// ResolveToken uses the same authentication precedence as the CLI.
func ResolveToken(ctx context.Context, token string) string {
	if token != "" {
		return token
	}
	for _, key := range []string{"DRAWCHI_TOKEN", "DRAWVAULT_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"} {
		if token = os.Getenv(key); token != "" {
			return token
		}
	}
	if b, err := exec.CommandContext(ctx, "gh", "auth", "token").Output(); err == nil {
		return strings.TrimSpace(string(b))
	}
	return ""
}

// ResolveDefaultBranch resolves the repository default using the CLI's GitHub client.
func ResolveDefaultBranch(ctx context.Context, client *github.Client, cred provider.Credentials, loc provider.Location) (string, error) {
	return (&app{github: client}).defaultBranch(ctx, cred, loc)
}

// ValidRemoteDir validates the remote folder name used by the CLI.
func ValidRemoteDir(dir string) error { return validRemoteDir(dir) }

func (a *app) defaultBranch(ctx context.Context, cred provider.Credentials, loc provider.Location) (string, error) {
	u := a.githubClient().BaseURL + "/repos/" + url.PathEscape(loc.Owner) + "/" + url.PathEscape(loc.Repo)
	req := &httpclient.Request{Method: httpclient.MethodGet, URL: u, Header: httpclient.Header{}}
	req.Header.Set("Authorization", "Bearer "+cred.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := a.githubClient().HTTP.Do(ctx, req)
	if err != nil {
		return "", fmt.Errorf("resolve repository default branch: %w", err)
	}
	if resp.StatusCode != httpclient.StatusOK {
		return "", fmt.Errorf("resolve repository default branch: GitHub returned HTTP %d", resp.StatusCode)
	}
	var r struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err = json.Unmarshal(resp.Body, &r); err != nil {
		return "", err
	}
	if r.DefaultBranch == "" {
		return "", errors.New("GitHub response missing default branch")
	}
	return r.DefaultBranch, nil
}

func outputJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func fileName(name string) (string, error) {
	// The provider lists direct children only; reject traversal and platform separators.
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") || !strings.HasSuffix(name, ".excalidraw") {
		return "", fmt.Errorf("invalid drawing name %q (expected a direct .excalidraw file)", name)
	}
	return name, nil
}

func remoteFileName(name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") || !(strings.HasSuffix(name, ".excalidraw") || strings.HasSuffix(name, ".excalidraw.enc")) {
		return "", fmt.Errorf("invalid drawing name %q (expected a direct .excalidraw or .excalidraw.enc file)", name)
	}
	return name, nil
}

func fileLocation(folder provider.Location, name string) provider.Location {
	folder.Path = path.Join(folder.Path, name)
	folder.Name = name
	return folder
}

// newRemoteLocation builds the location for a file that may not exist remotely yet.
// Drive addresses files by folder + name; GitHub by folder path + name.
func newRemoteLocation(folder provider.Location, name string) provider.Location {
	if folder.Provider == "gdrive" {
		folder.Name = name
		folder.FileID = ""
		folder.Path = ""
		return folder
	}
	return fileLocation(folder, name)
}

func (a *app) findRemote(ctx context.Context, cred provider.Credentials, loc provider.Location, name string) (provider.Entry, error) {
	entries, err := a.client.List(ctx, cred, loc)
	if err != nil {
		return provider.Entry{}, err
	}
	for _, e := range entries {
		if e.Name == name {
			return e, nil
		}
	}
	return provider.Entry{}, fmt.Errorf("remote drawing %q not found: %w", name, provider.ErrNotFound)
}

type listing struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Updated   string `json:"updated"`
	SHA       string `json:"sha"`
	Encrypted bool   `json:"encrypted,omitempty"`
}

func (a *app) list(ctx context.Context, cred provider.Credentials, loc provider.Location, asJSON bool) (int, error) {
	entries, err := a.client.List(ctx, cred, loc)
	if err != nil {
		return 1, err
	}
	rows := make([]listing, 0, len(entries))
	for _, e := range entries {
		if _, err := remoteFileName(e.Name); err != nil {
			return 1, err
		}
		h, err := a.client.History(ctx, cred, e.Location, 1)
		if err != nil {
			return 1, err
		}
		updated := ""
		if len(h) > 0 {
			updated = h[0].CreatedAt
		}
		rows = append(rows, listing{e.Name, e.Size, updated, e.Location.Rev, strings.HasSuffix(e.Name, ".excalidraw.enc")})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	if asJSON {
		return 0, outputJSON(a.out, rows)
	}
	for _, r := range rows {
		note := ""
		if r.Encrypted {
			note = " (encrypted)"
		}
		fmt.Fprintf(a.out, "%s\t%d\t%s%s\n", r.Name, r.Size, r.Updated, note)
	}
	return 0, nil
}

func (a *app) history(ctx context.Context, cred provider.Credentials, loc provider.Location, name string, asJSON bool) (int, error) {
	name, err := fileName(name)
	if err != nil {
		return 2, err
	}
	remoteName := name
	if state, err := loadState(".", loc); err == nil {
		if mapped := state.Names[name]; mapped != "" {
			remoteName = mapped
		}
	}
	entry, err := a.findRemote(ctx, cred, loc, remoteName)
	if err != nil {
		return 1, err
	}
	h, err := a.client.History(ctx, cred, entry.Location, 100)
	if err != nil {
		return 1, err
	}
	if asJSON {
		return 0, outputJSON(a.out, h)
	}
	for _, r := range h {
		fmt.Fprintf(a.out, "%s\t%s\t%s\t%s\n", r.ID, r.CreatedAt, r.Author, r.Message)
	}
	return 0, nil
}

func (a *app) restore(ctx context.Context, cred provider.Credentials, loc provider.Location, root, name, rev string) (int, error) {
	name, err := fileName(name)
	if err != nil {
		return 2, err
	}
	if rev == "" {
		return 2, errors.New("revision is required")
	}
	remoteName := name
	if state, err := loadState(root, loc); err == nil {
		if mapped := state.Names[name]; mapped != "" {
			remoteName = mapped
		}
	}
	entry, err := a.findRemote(ctx, cred, loc, remoteName)
	if err != nil {
		return 1, err
	}
	data, err := a.client.ReadRevision(ctx, cred, entry.Location, rev)
	if err != nil {
		return 1, err
	}
	if strings.HasSuffix(remoteName, ".excalidraw.enc") {
		if a.passphrase == "" {
			return 1, fmt.Errorf("%s is encrypted; use --passphrase or DRAWCHI_PASSPHRASE", remoteName)
		}
		data, err = vault.OpenWithPassphrase(a.passphrase, data)
		if err != nil {
			return 1, fmt.Errorf("%s: %w", remoteName, err)
		}
	}
	if err = writeLocal(root, name, data); err != nil {
		return 1, err
	}
	fmt.Fprintf(a.out, "restored %s at %s locally\n", name, rev)
	return 0, nil
}

// Ensure the user-supplied path denotes a direct child of the working directory.
func localArg(name string) (string, error) {
	if filepath.Dir(name) != "." {
		return "", fmt.Errorf("file must be in the current directory: %s", name)
	}
	return fileName(filepath.Base(name))
}
