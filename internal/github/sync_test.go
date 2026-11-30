package github

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/yuseferi/drawvault/internal/session"
)

func TestPushNewAndUpdate(t *testing.T) {
	for _, exists := range []bool{false, true} {
		t.Run(fmt.Sprintf("exists=%v", exists), func(t *testing.T) {
			m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
			s, err := m.Create("My Diagram")
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/owner/repo" {
					fmt.Fprint(w, `{"default_branch":"main"}`)
					return
				}
				if r.URL.Path != "/repos/owner/repo/contents/diagrams/my-diagram.excalidraw" {
					t.Errorf("path = %s", r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
					t.Errorf("headers = %v", r.Header)
				}
				switch r.Method {
				case http.MethodGet:
					if r.URL.Query().Get("ref") != "main" {
						t.Errorf("ref = %s", r.URL.RawQuery)
					}
					if !exists {
						http.NotFound(w, r)
						return
					}
					fmt.Fprint(w, `{"sha":"old"}`)
				case http.MethodPut:
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						return
					}
					if exists && body["sha"] != "old" {
						t.Errorf("sha = %v", body["sha"])
					}
					if !exists {
						if _, ok := body["sha"]; ok {
							t.Errorf("new file included sha")
						}
					}
					decoded, err := base64.StdEncoding.DecodeString(body["content"].(string))
					var got, want map[string]any
					if err != nil || json.Unmarshal(decoded, &got) != nil || json.Unmarshal([]byte(s.SceneJSON), &want) != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("scene = %s, err %v", decoded, err)
					}
					if body["branch"] != "main" || body["message"] != "chore(diagram): update My Diagram via drawvault" {
						t.Errorf("body = %#v", body)
					}
					fmt.Fprint(w, `{"content":{"sha":"new"},"commit":{"html_url":"https://github.com/commit"}}`)
				default:
					t.Errorf("method %s", r.Method)
				}
			}))
			defer server.Close()
			c := NewClient(server.URL, server.Client(), m)
			res, err := c.Push(session.Config{Owner: "owner", Repo: "repo", Token: "token", Branch: "main"}, s.ID)
			if err != nil || res.Sha != "new" || res.CommitURL != "https://github.com/commit" {
				t.Fatalf("push: %#v %v", res, err)
			}
			got, err := m.Load(s.ID)
			if err != nil || got.SyncStatus != "synced" || got.GithubSha != "new" || got.GithubPath != "diagrams/my-diagram.excalidraw" {
				t.Fatalf("metadata: %#v %v", got, err)
			}
		})
	}
}

func TestListAndPull(t *testing.T) {
	m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r":
			fmt.Fprint(w, `{"default_branch":"main"}`)
		case "/repos/o/r/contents/diagrams":
			fmt.Fprint(w, `[{"name":"a.excalidraw","path":"diagrams/a.excalidraw","type":"file","sha":"abc","size":10,"html_url":"https://example.com/a"},{"name":"note.txt","type":"file"},{"name":"folder.excalidraw","type":"dir"}]`)
		case "/repos/o/r/contents/missing":
			http.NotFound(w, r)
		case "/repos/o/r/contents/diagrams/a.excalidraw":
			encoded := base64.StdEncoding.EncodeToString([]byte(session.DefaultScene))
			encoded = encoded[:8] + "\n" + encoded[8:]
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "abc", "encoding": "base64", "content": encoded})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), m)
	cfg := session.Config{Owner: "o", Repo: "r", Branch: "feature/test"}
	files, err := c.ListRemoteFiles(cfg)
	if err != nil || len(files) != 1 || files[0].HTMLURL != "https://example.com/a" {
		t.Fatalf("list: %#v %v", files, err)
	}
	cfg.Directory = "missing"
	files, err = c.ListRemoteFiles(cfg)
	if err != nil || files == nil || len(files) != 0 {
		t.Fatalf("404 list: %#v %v", files, err)
	}
	s, err := c.Pull(cfg, "diagrams/a.excalidraw")
	if err != nil || s.SceneJSON != session.DefaultScene || s.GithubSha != "abc" || s.SyncStatus != "synced" {
		t.Fatalf("pull: %#v %v", s, err)
	}
	s2, err := c.Pull(cfg, "diagrams/a.excalidraw")
	if err != nil || s2.ID != s.ID {
		t.Fatalf("pull update: %#v %v", s2, err)
	}
	_, err = c.Pull(cfg, "missing.excalidraw")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("pull 404: %v", err)
	}
}
