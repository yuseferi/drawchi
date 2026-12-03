package mcpserver

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

func TestGitHubBackendMCP(t *testing.T) {
	var mu sync.Mutex
	var data []byte
	var sha, message string
	blob := func(b []byte) string {
		h := sha1.New()
		fmt.Fprintf(h, "blob %d\x00", len(b))
		h.Write(b)
		return hex.EncodeToString(h.Sum(nil))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/repos/acme/drawings":
			fmt.Fprint(w, `{"default_branch":"main"}`)
		case strings.HasSuffix(r.URL.Path, "/git/trees/main"):
			if data == nil {
				fmt.Fprint(w, `{"tree":[{"path":"diagrams","type":"tree"}]}`)
			} else {
				fmt.Fprint(w, `{"tree":[{"path":"diagrams","type":"tree"},{"path":"diagrams/arch.excalidraw","type":"blob"}]}`)
			}
		case strings.HasSuffix(r.URL.Path, "/commits"):
			fmt.Fprint(w, `[{"sha":"abc123","commit":{"message":"initial","author":{"name":"Test","date":"2026-01-01T00:00:00Z"}}}]`)
		case strings.HasSuffix(r.URL.Path, "/contents/diagrams"):
			if data == nil {
				fmt.Fprint(w, `[]`)
			} else {
				json.NewEncoder(w).Encode([]any{map[string]any{"name": "arch.excalidraw", "path": "diagrams/arch.excalidraw", "type": "file", "size": len(data), "sha": sha}})
			}
		case strings.HasSuffix(r.URL.Path, "/contents/diagrams/arch.excalidraw") && r.Method == http.MethodGet:
			if data == nil {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"message":"Not Found"}`)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"name": "arch.excalidraw", "sha": sha, "encoding": "base64", "content": base64.StdEncoding.EncodeToString(data), "html_url": "https://github.com/acme/drawings/blob/main/diagrams/arch.excalidraw"})
		case strings.HasSuffix(r.URL.Path, "/contents/diagrams/arch.excalidraw") && r.Method == http.MethodPut:
			var req struct {
				SHA     string `json:"sha"`
				Content string `json:"content"`
				Message string `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if req.SHA != sha {
				w.WriteHeader(409)
				fmt.Fprint(w, `{"message":"sha does not match"}`)
				return
			}
			data, _ = base64.StdEncoding.DecodeString(req.Content)
			sha = blob(data)
			message = req.Message
			json.NewEncoder(w).Encode(map[string]any{"content": map[string]any{"sha": sha, "html_url": "https://github.com/acme/drawings/blob/main/diagrams/arch.excalidraw"}})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	b, err := newGitHubBackend(ctx, github.New(server.URL, httpclient.NewWithHTTP(server.Client())), provider.Credentials{Token: "test-token"}, provider.Location{Provider: "github", Owner: "acme", Repo: "drawings", Path: "diagrams"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, b, false)
	created := call(t, cs, "create_diagram", map[string]any{"path": "arch.excalidraw", "spec": map[string]any{"title": "GitHub", "nodes": []any{}}}, false)
	for _, want := range []string{"Committed diagrams/arch.excalidraw to acme/drawings@main:", "https://github.com/acme/drawings/blob/main/diagrams/arch.excalidraw", "open the Library in the sidebar", "graph LR"} {
		if !strings.Contains(contentText(t, created), want) {
			t.Errorf("create missing %q: %s", want, contentText(t, created))
		}
	}
	call(t, cs, "list_diagrams", map[string]any{}, false)
	call(t, cs, "read_diagram", map[string]any{"path": "arch.excalidraw"}, false)
	call(t, cs, "diagram_history", map[string]any{"path": "arch.excalidraw"}, false)
	updated := call(t, cs, "update_diagram", map[string]any{"path": "arch.excalidraw", "ops": []any{map[string]any{"op": "set_title", "label": "Updated"}}}, false)
	if !strings.Contains(contentText(t, updated), "Committed diagrams/arch.excalidraw to acme/drawings@main:") || !strings.Contains(contentText(t, updated), "graph LR") {
		t.Errorf("unexpected update text: %s", contentText(t, updated))
	}
	mu.Lock()
	if message != "chore(diagram): update arch.excalidraw via drawchi MCP" {
		t.Error(message)
	}
	data = []byte(`{"type":"excalidraw","elements":[],"title":"external"}`)
	sha = blob(data)
	mu.Unlock()
	call(t, cs, "update_diagram", map[string]any{"path": "arch.excalidraw", "ops": []any{map[string]any{"op": "set_title", "label": "conflict"}}}, true)
}

func TestGitHubTokenCanBeAddedAfterStartup(t *testing.T) {
	for _, key := range []string{"DRAWCHI_TOKEN", "DRAWVAULT_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"} {
		t.Setenv(key, "")
	}
	t.Setenv("PATH", t.TempDir())
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer newly-added-token" {
			t.Error("unexpected credentials")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/repos/acme/drawings":
			fmt.Fprint(w, `{"default_branch":"main"}`)
		case "/repos/acme/drawings/git/trees/main":
			fmt.Fprint(w, `{"tree":[]}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	b, err := newGitHubBackend(context.Background(), github.New(server.URL, httpclient.NewWithHTTP(server.Client())), provider.Credentials{}, provider.Location{Provider: "github", Owner: "acme", Repo: "drawings", Path: "diagrams"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, b, false)
	res := call(t, cs, "list_diagrams", map[string]any{}, true)
	if !strings.Contains(contentText(t, res), "Set DRAWCHI_TOKEN or GITHUB_TOKEN") {
		t.Fatal(contentText(t, res))
	}
	t.Setenv("GITHUB_TOKEN", "newly-added-token")
	call(t, cs, "list_diagrams", map[string]any{}, false)
	if requests != 2 {
		t.Fatalf("expected default branch and tree lookup, got %d", requests)
	}
}
