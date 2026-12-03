package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

var testCred = provider.Credentials{Token: "token"}
var testLoc = provider.Location{Provider: "github", AccountID: "account", Owner: "o", Repo: "r", Path: "diagrams/test.excalidraw"}

func TestReadDefaultBranchAndLargeBlob(t *testing.T) {
	for _, large := range []bool{false, true} {
		t.Run(fmt.Sprintf("large=%v", large), func(t *testing.T) {
			data := []byte("hello\nworld")
			if large {
				data = []byte(strings.Repeat("x", 1024*1024+1))
			}
			encoded := base64.StdEncoding.EncodeToString(data)
			blobCalls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer token" {
					t.Errorf("authorization: %s", r.Header.Get("Authorization"))
				}
				switch r.URL.Path {
				case "/repos/o/r":
					fmt.Fprint(w, `{"default_branch":"main"}`)
				case "/repos/o/r/contents/diagrams/test.excalidraw":
					if r.URL.Query().Get("ref") != "main" {
						t.Error(r.URL)
					}
					if large {
						fmt.Fprint(w, `{"sha":"abc","html_url":"web","encoding":"none"}`)
					} else {
						fmt.Fprintf(w, `{"sha":"abc","html_url":"web","encoding":"base64","content":%q}`, encoded[:4]+"\n"+encoded[4:])
					}
				case "/repos/o/r/git/blobs/abc":
					blobCalls++
					fmt.Fprintf(w, `{"encoding":"base64","content":%q}`, encoded)
				default:
					t.Errorf("unexpected %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			file, err := New(srv.URL, httpclient.NewWithHTTP(srv.Client())).Read(context.Background(), testCred, testLoc)
			if err != nil || string(file.Data) != string(data) || file.Location.Branch != "main" || file.Location.Rev != "abc" || file.Location.WebURL != "web" || file.Location.Name != "test.excalidraw" || file.Location.AccountID != "account" {
				t.Fatalf("file %#v, err %v", file.Location, err)
			}
			if (blobCalls == 1) != large {
				t.Errorf("blob calls: %d", blobCalls)
			}
		})
	}
}

func TestWrite(t *testing.T) {
	for _, tt := range []struct {
		name, baseRev, getMode, putMode, expectedSHA string
		force, conflict                              bool
	}{
		{"create", "", "missing", "ok", "", false, false},
		{"empty repository", "", "empty", "ok", "", false, false},
		{"already exists", "", "exists", "none", "", false, true},
		{"update", "old", "none", "ok", "old", false, false},
		{"stale 409", "old", "exists", "409", "old", false, true},
		{"stale 422", "old", "exists", "422", "old", false, true},
		{"stale 422 details", "old", "exists", "422details", "old", false, true},
		{"force", "ignored", "exists", "ok", "remote", true, false},
		{"force missing", "ignored", "missing", "ok", "", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gets, puts := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/o/r":
					fmt.Fprint(w, `{"default_branch":"main"}`)
				case "/repos/o/r/commits":
					if r.URL.Query().Get("path") != testLoc.Path || r.URL.Query().Get("sha") != "main" || r.URL.Query().Get("per_page") != "1" {
						t.Error(r.URL)
					}
					fmt.Fprint(w, `[{"commit":{"committer":{"date":"2026-01-01T00:00:00Z"}}}]`)
				case "/repos/o/r/contents/diagrams/test.excalidraw":
					if r.Method == http.MethodGet {
						gets++
						if r.URL.Query().Get("ref") != "main" {
							t.Error(r.URL)
						}
						switch tt.getMode {
						case "exists":
							fmt.Fprint(w, `{"sha":"remote","html_url":"remote-url"}`)
						case "missing":
							http.NotFound(w, r)
						case "empty":
							w.WriteHeader(409)
							fmt.Fprint(w, `{"message":"Git Repository is empty."}`)
						default:
							t.Error("unexpected GET")
						}
						return
					}
					puts++
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if body["sha"] != tt.expectedSHA || body["branch"] != "main" || body["message"] != "custom message" || body["content"] != base64.StdEncoding.EncodeToString([]byte("scene")) {
						t.Errorf("body: %#v", body)
					}
					if tt.expectedSHA == "" {
						if _, exists := body["sha"]; exists {
							t.Error("sha included on create")
						}
					}
					switch tt.putMode {
					case "409":
						w.WriteHeader(409)
						fmt.Fprint(w, `{"message":"sha does not match"}`)
					case "422":
						w.WriteHeader(422)
						fmt.Fprint(w, `{"message":"sha does not match"}`)
					case "422details":
						w.WriteHeader(422)
						fmt.Fprint(w, `{"message":"Validation Failed","errors":[{"message":"sha does not match"}]}`)
					case "none":
						t.Error("unexpected PUT")
					default:
						fmt.Fprint(w, `{"content":{"sha":"new","html_url":"new-url"},"commit":{"html_url":"commit-url"}}`)
					}
				default:
					t.Errorf("unexpected %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			result, err := New(srv.URL, httpclient.NewWithHTTP(srv.Client())).Write(context.Background(), testCred, testLoc, []byte("scene"), tt.baseRev, tt.force, "custom message")
			if tt.conflict {
				var conflict *provider.ConflictError
				if !errors.As(err, &conflict) || conflict.RemoteRev != "remote" || conflict.RemoteWebURL != "remote-url" || conflict.RemoteModifiedAt != "2026-01-01T00:00:00Z" {
					t.Fatalf("conflict %#v %v", conflict, err)
				}
			} else if err != nil || result.Location.Rev != "new" || result.Location.WebURL != "new-url" || result.Location.Branch != "main" || result.Location.Name != "test.excalidraw" || result.CommitURL != "commit-url" {
				t.Fatalf("result %#v %v", result, err)
			}
			if tt.getMode == "none" && gets != 0 || tt.putMode == "none" && puts != 0 {
				t.Fatalf("gets %d puts %d", gets, puts)
			}
		})
	}
}

func TestList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r":
			fmt.Fprint(w, `{"default_branch":"main"}`)
		case "/repos/o/r/contents/diagrams":
			if r.URL.Query().Get("ref") != "main" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `[{"name":"a.excalidraw","path":"diagrams/a.excalidraw","type":"file","sha":"abc","size":10,"html_url":"url"},{"name":"secret.excalidraw.enc","path":"diagrams/secret.excalidraw.enc","type":"file","sha":"secret"},{"name":"note.txt","type":"file"},{"name":"folder.excalidraw","type":"dir"}]`)
		case "/repos/o/r/contents/missing":
			http.NotFound(w, r)
		case "/repos/o/r/contents/empty":
			w.WriteHeader(409)
			fmt.Fprint(w, `{"message":"Git Repository is empty"}`)
		default:
			t.Errorf("unexpected %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, httpclient.NewWithHTTP(srv.Client()))
	folder := testLoc
	folder.Path = "diagrams"
	files, err := c.List(context.Background(), testCred, folder)
	if err != nil || len(files) != 2 {
		t.Fatalf("list %#v %v", files, err)
	}
	want := folder
	want.Path, want.Branch, want.Name, want.Rev, want.WebURL = "diagrams/a.excalidraw", "main", "a.excalidraw", "abc", "url"
	if !reflect.DeepEqual(files[0], provider.Entry{Name: "a.excalidraw", Location: want, Size: 10}) {
		t.Fatalf("entry %#v", files[0])
	}
	if files[1].Name != "secret.excalidraw.enc" || !files[1].Location.Encrypted {
		t.Fatal(files[1])
	}
	for _, p := range []string{"missing", "empty"} {
		folder.Path = p
		files, err = c.List(context.Background(), testCred, folder)
		if err != nil || files == nil || len(files) != 0 {
			t.Fatalf("%s %#v %v", p, files, err)
		}
	}
}

func TestErrorClassificationAndUser(t *testing.T) {
	for _, tt := range []struct {
		status        int
		message, code string
	}{{401, "Bad credentials", "auth_required"}, {403, "forbidden", "forbidden"}, {403, "API rate limit exceeded", "rate_limited"}, {429, "too many requests", "rate_limited"}, {404, "not found", "not_found"}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tt.status)
			fmt.Fprintf(w, `{"message":%q}`, tt.message)
		}))
		_, _, _, err := New(srv.URL, httpclient.NewWithHTTP(srv.Client())).User(context.Background(), "t")
		srv.Close()
		if provider.Code(err) != tt.code {
			t.Errorf("status %d: %v (%s)", tt.status, err, provider.Code(err))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"login":"alice","name":"Alice","avatar_url":"avatar"}`)
	}))
	c := New(srv.URL, httpclient.NewWithHTTP(srv.Client()))
	login, name, avatar, err := c.User(context.Background(), "t")
	if err != nil || login != "alice" || name != "Alice" || avatar != "avatar" {
		t.Fatalf("user: %q %q %q %v", login, name, avatar, err)
	}
	srv.Close()
	_, _, _, err = c.User(context.Background(), "t")
	if provider.Code(err) != "network" {
		t.Fatalf("network: %v", err)
	}
	_, _, _, err = c.User(context.Background(), "")
	if provider.Code(err) != "auth_required" {
		t.Fatalf("empty token: %v", err)
	}
}

func TestParseRepoRef(t *testing.T) {
	for _, tt := range []struct {
		input, owner, repo string
		ok                 bool
	}{
		{"alice/diagrams", "alice", "diagrams", true}, {" https://github.com/alice/diagrams.git ", "alice", "diagrams", true}, {"git@github.com:alice/diagrams.git", "alice", "diagrams", true}, {"https://evil.example/alice/diagrams", "", "", false}, {"alice/repo/extra", "", "", false}, {"alice/", "", "", false},
	} {
		owner, repo, ok := ParseRepoRef(tt.input)
		if owner != tt.owner || repo != tt.repo || ok != tt.ok {
			t.Errorf("%q => %q %q %v", tt.input, owner, repo, ok)
		}
	}
}
