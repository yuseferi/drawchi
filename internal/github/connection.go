package github

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

type apiError struct {
	status  int
	message string
	text    string
	cause   error
}

func (e *apiError) Error() string { return e.text }
func (e *apiError) Unwrap() error { return e.cause }

func permissionText(header string) string {
	var permissions []string
	for _, p := range strings.Split(header, ",") {
		pair := strings.SplitN(strings.TrimSpace(p), "=", 2)
		if len(pair) != 2 {
			continue
		}
		name := strings.ReplaceAll(strings.TrimSpace(pair[0]), "_", " ")
		if name == "" {
			continue
		}
		name = strings.ToUpper(name[:1]) + name[1:]
		level := strings.TrimSpace(pair[1])
		switch level {
		case "write":
			level = "Read and write"
		case "read":
			level = "Read-only"
		}
		permissions = append(permissions, name+": "+level)
	}
	return strings.Join(permissions, "; ")
}

func friendlyError(cfg config, endpoint string, status int, message string, headers httpclient.Header) error {
	lower := strings.ToLower(message)
	var text string
	switch {
	case status == 0:
		text = "Couldn't reach api.github.com — check your connection or extensions blocking it"
	case status == httpclient.StatusUnauthorized:
		text = "Token is invalid, expired, or revoked — create or update your token"
	case status == httpclient.StatusTooManyRequests || status == httpclient.StatusForbidden && (headers.Get("X-RateLimit-Remaining") == "0" || strings.Contains(lower, "rate limit")):
		text = "GitHub rate limit exceeded"
		if seconds, err := strconv.ParseInt(headers.Get("X-RateLimit-Reset"), 10, 64); err == nil && seconds > 0 {
			text += "; resets at " + time.Unix(seconds, 0).UTC().Format(time.RFC3339)
		} else {
			text += "; try again after the rate limit resets"
		}
	case status == httpclient.StatusForbidden && (strings.Contains(lower, "resource not accessible by personal access token") || headers.Get("X-Accepted-GitHub-Permissions") != ""):
		text = "Token lacks a required permission — edit its repository permissions"
		if p := permissionText(headers.Get("X-Accepted-GitHub-Permissions")); p != "" {
			text += "; needs " + p
		}
	case status == httpclient.StatusNotFound && (strings.Contains(lower, "no commit found for the ref") || strings.Contains(lower, "branch not found")):
		text = fmt.Sprintf("Branch %s doesn't exist — check the branch name", cfg.Branch)
	case status == httpclient.StatusNotFound && strings.SplitN(endpoint, "?", 2)[0] == repoPath(cfg):
		text = "Repository not found or this token can't see it — for fine-grained tokens, add it under Repository access; tokens limited to selected repos don't include repos created later"
	case status == httpclient.StatusNotFound:
		text = "GitHub resource not found (404) — check the repository, branch, and path"
	case status == httpclient.StatusConflict && strings.Contains(lower, "empty"):
		text = "Repository is empty — push a file to create its first commit"
	case status == httpclient.StatusConflict:
		text = "GitHub reported a conflict — refresh the file and retry"
	case status == httpclient.StatusUnprocessableEntity:
		text = "GitHub rejected the request (422) — check the branch, file, and repository settings"
	default:
		text = fmt.Sprintf("GitHub request failed (%d) — check access and try again", status)
	}
	if message != "" {
		text += " (" + message + ")"
	}
	var cause error
	switch {
	case status == 0:
		cause = provider.ErrNetwork
	case status == httpclient.StatusUnauthorized:
		cause = provider.ErrAuthRequired
	case status == httpclient.StatusTooManyRequests || status == httpclient.StatusForbidden && (headers.Get("X-RateLimit-Remaining") == "0" || strings.Contains(lower, "rate limit")):
		cause = provider.ErrRateLimited
	case status == httpclient.StatusForbidden:
		cause = provider.ErrForbidden
	case status == httpclient.StatusNotFound:
		cause = provider.ErrNotFound
	}
	return &apiError{status: status, message: message, text: text, cause: cause}
}

func isBranchError(err error) bool {
	var e *apiError
	if !errors.As(err, &e) || e.status != httpclient.StatusNotFound {
		return false
	}
	msg := strings.ToLower(e.message)
	return strings.Contains(msg, "no commit found for the ref") || strings.Contains(msg, "branch not found")
}

func isEmptyRepo(err error) bool {
	var e *apiError
	return errors.As(err, &e) && (e.status == httpclient.StatusConflict || e.status == httpclient.StatusNotFound) && strings.Contains(strings.ToLower(e.message), "empty")
}

type repository struct {
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
}

func (c *Client) getRepository(ctx context.Context, cfg config) (repository, error) {
	var repo repository
	_, err := c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg), nil, &repo)
	return repo, err
}

func (c *Client) resolveBranch(ctx context.Context, cfg config) (config, error) {
	if cfg.Branch != "" {
		return cfg, nil
	}
	repo, err := c.getRepository(ctx, cfg)
	if err != nil {
		return cfg, err
	}
	if repo.DefaultBranch == "" {
		return cfg, errors.New("GitHub response missing default branch")
	}
	cfg.Branch = repo.DefaultBranch
	return cfg, nil
}

func (c *Client) withDefaultBranch(ctx context.Context, cfg config, err error) error {
	if !isBranchError(err) {
		return err
	}
	repo, lookupErr := c.getRepository(ctx, cfg)
	if lookupErr != nil || repo.DefaultBranch == "" {
		return err
	}
	return fmt.Errorf("use the default branch %s: %w", repo.DefaultBranch, err)
}

type ConnectionCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

type ConnectionReport struct {
	TokenRejected   bool              `json:"-"`
	OK              bool              `json:"ok"`
	Login           string            `json:"login"`
	RepoFullName    string            `json:"repoFullName"`
	Private         bool              `json:"private"`
	DefaultBranch   string            `json:"defaultBranch"`
	Branch          string            `json:"branch"`
	EmptyRepo       bool              `json:"emptyRepo"`
	Checks          []ConnectionCheck `json:"checks"`
	SuggestedBranch string            `json:"suggestedBranch"`
}

func (c *Client) Check(ctx context.Context, token, owner, repoName, branch string) (report ConnectionReport, err error) {
	cfg := normalizeConfig(config{Token: token, Owner: owner, Repo: repoName, Branch: branch})
	if err := validateDiscoveryConfig(cfg, true); err != nil {
		return report, err
	}
	report = ConnectionReport{OK: true, Branch: cfg.Branch, Checks: []ConnectionCheck{
		{ID: "token", Status: "skip", Message: "Skipped because a previous check failed"},
		{ID: "repo", Status: "skip", Message: "Skipped because a previous check failed"},
		{ID: "branch", Status: "skip", Message: "Skipped because a previous check failed"},
		{ID: "write", Status: "skip", Message: "Skipped because a previous check failed"},
	}}
	fail := func(i int, message, hint string) {
		report.OK = false
		report.Checks[i] = ConnectionCheck{ID: report.Checks[i].ID, Status: "fail", Message: message, Hint: hint}
	}
	pass := func(i int, message string) {
		report.Checks[i] = ConnectionCheck{ID: report.Checks[i].ID, Status: "pass", Message: message}
	}
	var user struct {
		Login string `json:"login"`
	}
	if _, err := c.request(ctx, cfg, httpclient.MethodGet, "/user", nil, &user); err != nil {
		fail(0, "Could not authenticate token", err.Error())
		report.TokenRejected = errors.Is(err, provider.ErrAuthRequired)
		return report, nil
	}
	if user.Login == "" {
		fail(0, "Could not identify token owner", "GitHub returned no login; try again")
		return report, nil
	}
	report.Login = user.Login
	pass(0, "Signed in as "+user.Login)
	repo, err := c.getRepository(ctx, cfg)
	if err != nil {
		hint := err.Error()
		if !strings.EqualFold(cfg.Owner, user.Login) {
			hint += "; for organization repositories, check organization token approval"
		}
		fail(1, "Could not access repository", hint)
		return report, nil
	}
	report.RepoFullName, report.Private, report.DefaultBranch = repo.FullName, repo.Private, repo.DefaultBranch
	visibility := "public"
	if repo.Private {
		visibility = "private"
	}
	pass(1, fmt.Sprintf("%s (%s), default branch %s", repo.FullName, visibility, repo.DefaultBranch))
	checkedBranch := cfg.Branch
	if checkedBranch == "" {
		checkedBranch = repo.DefaultBranch
	}
	report.Branch = checkedBranch
	if checkedBranch == "" {
		fail(2, "Could not determine the default branch", "Specify a branch or check the repository settings")
		return report, nil
	}
	status, branchErr := c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg)+"/branches/"+url.PathEscape(checkedBranch), nil, nil)
	if branchErr != nil {
		if status != httpclient.StatusNotFound {
			fail(2, "Could not check branch "+checkedBranch, branchErr.Error())
			return report, nil
		}
		status, commitsErr := c.request(ctx, cfg, httpclient.MethodGet, repoPath(cfg)+"/commits?per_page=1", nil, nil)
		if status == httpclient.StatusConflict {
			report.EmptyRepo = true
			report.Checks[2] = ConnectionCheck{ID: "branch", Status: "warn", Message: "Repository is empty; first push will create " + checkedBranch}
			report.Checks[3] = ConnectionCheck{ID: "write", Status: "skip", Message: "Verified on first push"}
			return report, nil
		}
		if commitsErr != nil {
			fail(2, "Could not check whether repository is empty", commitsErr.Error())
			return report, nil
		}
		hint := "Check the branch name"
		if repo.DefaultBranch != "" {
			hint = "Use the default branch " + repo.DefaultBranch
			report.SuggestedBranch = repo.DefaultBranch
		}
		fail(2, "Branch "+checkedBranch+" doesn't exist", hint)
		return report, nil
	}
	pass(2, "Branch "+checkedBranch+" exists")
	status, writeErr := c.request(ctx, cfg, httpclient.MethodPost, repoPath(cfg)+"/git/blobs", map[string]string{"content": "drawchi connection check", "encoding": "utf-8"}, nil)
	if writeErr != nil {
		if status == httpclient.StatusForbidden {
			var apiErr *apiError
			if errors.As(writeErr, &apiErr) && !strings.Contains(strings.ToLower(apiErr.text), "rate limit") {
				fail(3, "Token is read-only for this repo", "Edit the token: Repository permissions → Contents: Read and write; "+writeErr.Error())
				return report, nil
			}
		}
		fail(3, "Could not verify write access", writeErr.Error())
		return report, nil
	}
	if status != httpclient.StatusCreated {
		fail(3, "Could not verify write access", "GitHub did not create the test blob; check repository permissions")
		return report, nil
	}
	pass(3, "Token can write contents")
	return report, nil
}
