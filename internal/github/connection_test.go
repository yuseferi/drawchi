package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuseferi/drawvault/internal/session"
)

func TestConnectionReports(t *testing.T) {
	tests := []struct {
		name     string
		failure  string
		statuses []string
		branch   string
		empty    bool
	}{
		{"full pass", "", []string{"pass", "pass", "pass", "pass"}, "", false},
		{"bad token", "token", []string{"fail", "skip", "skip", "skip"}, "", false},
		{"repo inaccessible", "repo", []string{"pass", "fail", "skip", "skip"}, "", false},
		{"missing branch", "branch", []string{"pass", "pass", "fail", "skip"}, "missing", false},
		{"empty repo", "empty", []string{"pass", "pass", "warn", "skip"}, "", true},
		{"read only", "write", []string{"pass", "pass", "pass", "fail"}, "", false},
		{"rate limited", "rate", []string{"pass", "pass", "pass", "fail"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer token" {
					t.Errorf("token header: %q", r.Header.Get("Authorization"))
				}
				switch r.URL.Path {
				case "/user":
					if tt.failure == "token" {
						w.WriteHeader(401)
						fmt.Fprint(w, `{"message":"Bad credentials"}`)
						return
					}
					fmt.Fprint(w, `{"login":"alice"}`)
				case "/repos/org/repo":
					if tt.failure == "repo" {
						w.WriteHeader(404)
						fmt.Fprint(w, `{"message":"Not Found"}`)
						return
					}
					fmt.Fprint(w, `{"full_name":"org/repo","private":true,"default_branch":"master","size":0}`)
				case "/repos/org/repo/branches/master", "/repos/org/repo/branches/missing":
					if tt.failure == "branch" || tt.failure == "empty" {
						w.WriteHeader(404)
						fmt.Fprint(w, `{"message":"Branch not found"}`)
						return
					}
					fmt.Fprint(w, `{}`)
				case "/repos/org/repo/commits":
					if r.URL.RawQuery != "per_page=1" {
						t.Error(r.URL.RawQuery)
					}
					if tt.failure == "empty" {
						w.WriteHeader(409)
						fmt.Fprint(w, `{"message":"Git Repository is empty."}`)
						return
					}
					fmt.Fprint(w, `[{}]`)
				case "/repos/org/repo/git/blobs":
					if r.Method != http.MethodPost {
						t.Error(r.Method)
					}
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["content"] != "drawvault connection check" || body["encoding"] != "utf-8" {
						t.Errorf("blob %#v %v", body, err)
					}
					if tt.failure == "write" {
						w.Header().Set("X-Accepted-GitHub-Permissions", "contents=write")
						w.WriteHeader(403)
						fmt.Fprint(w, `{"message":"Resource not accessible by personal access token"}`)
						return
					}
					if tt.failure == "rate" {
						w.Header().Set("X-RateLimit-Remaining", "0")
						w.WriteHeader(403)
						fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
						return
					}
					w.WriteHeader(201)
					fmt.Fprint(w, `{}`)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			cfg := session.Config{Token: " token ", Owner: "https://github.com/org/repo.git", Branch: tt.branch}
			report, err := NewClient(server.URL, server.Client(), nil).TestConnection(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if report.OK != (tt.failure == "" || tt.failure == "empty") || report.EmptyRepo != tt.empty || len(report.Checks) != 4 {
				t.Fatalf("report: %#v", report)
			}
			for i, status := range tt.statuses {
				if report.Checks[i].Status != status || report.Checks[i].ID != []string{"token", "repo", "branch", "write"}[i] {
					t.Errorf("check %d: %#v", i, report.Checks[i])
				}
			}
			if tt.failure != "token" && report.Login != "alice" {
				t.Error(report.Login)
			}
			if tt.failure != "token" && tt.failure != "repo" && (report.RepoFullName != "org/repo" || !report.Private || report.DefaultBranch != "master") {
				t.Errorf("repo: %#v", report)
			}
			if report.SuggestedConfig == nil || report.SuggestedConfig.Token != "token" || report.SuggestedConfig.Owner != "org" || report.SuggestedConfig.Repo != "repo" {
				t.Fatalf("suggestion %#v", report.SuggestedConfig)
			}
			if tt.failure == "branch" && (report.SuggestedConfig.Branch != "master" || !strings.Contains(report.Checks[2].Hint, "master")) {
				t.Error(report)
			}
			if tt.failure == "repo" && (!strings.Contains(report.Checks[1].Hint, "Repository access") || !strings.Contains(report.Checks[1].Hint, "approval")) {
				t.Error(report.Checks[1])
			}
			if tt.failure == "write" && !strings.Contains(report.Checks[3].Hint, "Contents: Read and write") {
				t.Error(report.Checks[3])
			}
			if tt.failure == "rate" && !strings.Contains(report.Checks[3].Hint, "rate limit") {
				t.Error(report.Checks[3])
			}
		})
	}
}

func TestConnectionInvalidAndNoSuggestion(t *testing.T) {
	c := NewClient("", nil, nil)
	for _, cfg := range []session.Config{{}, {Token: "x"}, {Token: "x", Owner: "o"}} {
		if _, err := c.TestConnection(cfg); err == nil {
			t.Fatalf("accepted %#v", cfg)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			fmt.Fprint(w, `{"login":"o"}`)
		case "/repos/o/r":
			fmt.Fprint(w, `{"full_name":"o/r","default_branch":"master"}`)
		case "/repos/o/r/branches/master":
			fmt.Fprint(w, `{}`)
		case "/repos/o/r/git/blobs":
			w.WriteHeader(201)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	}))
	defer server.Close()
	report, err := NewClient(server.URL, server.Client(), nil).TestConnection(session.Config{Token: "x", Owner: "o", Repo: "r", Directory: "diagrams"})
	if err != nil || !report.OK || report.Branch != "master" || report.SuggestedConfig != nil {
		t.Fatalf("%#v %v", report, err)
	}
}

func TestFriendlyErrors(t *testing.T) {
	cfg := session.Config{Owner: "o", Repo: "r", Branch: "bad"}
	tests := []struct {
		status        int
		endpoint, msg string
		header        http.Header
		want          []string
	}{
		{0, "", "", nil, []string{"Couldn't reach api.github.com", "extensions"}},
		{401, "", "Bad credentials", nil, []string{"invalid", "Bad credentials"}},
		{403, "", "Resource not accessible by personal access token", http.Header{"X-Accepted-Github-Permissions": {"contents=write"}}, []string{"Contents: Read and write", "Resource not accessible"}},
		{403, "", "rate limit exceeded", http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1700000000"}}, []string{"rate limit", "2023-11-14", "rate limit exceeded"}},
		{404, "/repos/o/r", "Not Found", nil, []string{"Repository access", "created later", "Not Found"}},
		{404, "", "No commit found for the ref bad", nil, []string{"Branch bad doesn't exist", "No commit found"}},
		{409, "", "Git Repository is empty", nil, []string{"empty", "first commit"}},
		{409, "", "conflict", nil, []string{"conflict", "retry"}},
		{422, "", "Validation Failed", nil, []string{"422", "Validation Failed"}},
	}
	for _, tt := range tests {
		err := friendlyError(cfg, tt.endpoint, tt.status, tt.msg, tt.header)
		for _, want := range tt.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%d: %s missing %q", tt.status, err, want)
			}
		}
	}
}

func TestResolveDefaultAndEmptyPush(t *testing.T) {
	m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
	s, err := m.Create("Example")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r":
			fmt.Fprint(w, `{"default_branch":"master"}`)
		case "/repos/o/r/contents/diagrams":
			if r.URL.Query().Get("ref") != "master" {
				t.Error(r.URL)
			}
			w.WriteHeader(409)
			fmt.Fprint(w, `{"message":"This repository is empty."}`)
		case "/repos/o/r/contents/diagrams/example.excalidraw":
			if r.Method == http.MethodGet {
				if r.URL.Query().Get("ref") != "master" {
					t.Error(r.URL)
				}
				w.WriteHeader(404)
				fmt.Fprint(w, `{"message":"This repository is empty."}`)
				return
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["branch"] != "master" {
				t.Errorf("body %#v %v", body, err)
			}
			if _, ok := body["sha"]; ok {
				t.Errorf("unexpected sha %#v", body)
			}
			fmt.Fprint(w, `{"content":{"sha":"new"},"commit":{"html_url":"url"}}`)
		case "/repos/o/r/contents/diagrams/existing.excalidraw":
			if r.URL.Query().Get("ref") != "master" {
				t.Error(r.URL)
			}
			fmt.Fprintf(w, `{"sha":"old","encoding":"base64","content":%q}`, "eyJ0eXBlIjoiZXhjYWxpZHJhdyJ9")
		default:
			t.Errorf("unexpected %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), m)
	cfg := session.Config{Token: "token", Owner: "o", Repo: "r"}
	files, err := c.ListRemoteFiles(cfg)
	if err != nil || files == nil || len(files) != 0 {
		t.Fatalf("list %#v %v", files, err)
	}
	result, err := c.Push(cfg, s.ID)
	if err != nil || result.Sha != "new" {
		t.Fatalf("push %#v %v", result, err)
	}
	if _, err := c.Pull(cfg, "diagrams/existing.excalidraw"); err != nil {
		t.Fatal(err)
	}
}

func TestRepoAndBranchErrorsAreNotHidden(t *testing.T) {
	for _, mode := range []string{"repo", "branch"} {
		t.Run(mode, func(t *testing.T) {
			m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
			s, err := m.Create("Example")
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/o/r" && mode == "branch" {
					fmt.Fprint(w, `{"default_branch":"master"}`)
					return
				}
				w.WriteHeader(404)
				if mode == "branch" {
					fmt.Fprint(w, `{"message":"No commit found for the ref bad"}`)
				} else {
					fmt.Fprint(w, `{"message":"Not Found"}`)
				}
			}))
			defer server.Close()
			c := NewClient(server.URL, server.Client(), m)
			cfg := session.Config{Token: "token", Owner: "o", Repo: "r", Branch: "bad"}
			want := "Repository access"
			if mode == "branch" {
				want = "default branch master"
			}
			_, listErr := c.ListRemoteFiles(cfg)
			_, pullErr := c.Pull(cfg, "foo.excalidraw")
			_, pushErr := c.Push(cfg, s.ID)
			for _, err := range []error{listErr, pullErr, pushErr} {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("wanted %q, got %v", want, err)
				}
			}
		})
	}
}
