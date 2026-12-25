package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

func TestValidRemoteDir(t *testing.T) {
	for _, tt := range []struct {
		dir   string
		valid bool
	}{
		{"", true}, {"diagrams/team", true}, {"diagrams/a b", true},
		{"../secret", false}, {"folder/./file", false}, {"folder\\file", false}, {"abc\x00def", false},
	} {
		t.Run(tt.dir, func(t *testing.T) {
			if err := ValidRemoteDir(tt.dir); (err == nil) != tt.valid {
				t.Fatalf("ValidRemoteDir(%q) = %v", tt.dir, err)
			}
		})
	}
}

func TestResolveDefaultBranchResponses(t *testing.T) {
	for _, tt := range []struct {
		name       string
		status     int
		body, want string
		wantErr    bool
	}{
		{"success", http.StatusOK, `{"default_branch":"trunk"}`, "trunk", false},
		{"not found", http.StatusNotFound, `{}`, "", true},
		{"invalid JSON", http.StatusOK, `{`, "", true},
		{"missing branch", http.StatusOK, `{}`, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/owner/repo" || r.Header.Get("Authorization") != "Bearer fake-token" {
					t.Errorf("unexpected request: %s authorization=%q", r.URL, r.Header.Get("Authorization"))
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			client := github.New(server.URL, httpclient.NewWithHTTP(server.Client()))
			got, err := ResolveDefaultBranch(context.Background(), client, provider.Credentials{Token: "fake-token"}, provider.Location{Owner: "owner", Repo: "repo"})
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Fatalf("branch=%q err=%v", got, err)
			}
		})
	}
}
