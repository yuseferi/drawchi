package github

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuseferi/drawvault/internal/session"
)

func TestListReposPaginationCacheAndIsolation(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/user/repos" || r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("sort") != "pushed" || r.URL.Query().Get("affiliation") != "owner,collaborator,organization_member" {
			t.Errorf("request %s", r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer token" && r.Header.Get("Authorization") != "Bearer other" {
			t.Error(r.Header)
		}
		page := r.URL.Query().Get("page")
		if page == "" {
			page = "1"
		}
		if page != "3" {
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?per_page=100&sort=pushed&affiliation=owner,collaborator,organization_member&page=%d>; rel="next", <%s/user/repos?page=4>; rel="last"`, "http://"+r.Host, int(page[0]-'0')+1, "http://"+r.Host))
		} else {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s/user/repos?page=4>; rel="next"`, r.Host))
		}
		fmt.Fprintf(w, `[{"full_name":"o/r%s","owner":{"login":"o"},"name":"r%s","private":true,"default_branch":"master","permissions":{"push":%t},"pushed_at":"2026-01-0%sT00:00:00Z"}]`, page, page, page == "2", page)
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), nil)
	repos, err := c.ListRepos(" token ")
	if err != nil || len(repos) != 3 || repos[0].FullName != "o/r3" || repos[1].Name != "r2" || !repos[1].CanPush || !repos[1].Private || repos[1].DefaultBranch != "master" || repos[1].Owner != "o" {
		t.Fatalf("repos: %#v %v", repos, err)
	}
	repos[0].Name = "corrupted"
	cached, err := c.ListRepos("token")
	if err != nil || cached[0].Name != "r3" || requests.Load() != 3 {
		t.Fatalf("cache: %#v %v requests=%d", cached, err, requests.Load())
	}
	_, err = c.ListRepos("other")
	if err != nil || requests.Load() != 6 {
		t.Fatalf("token isolation: %v requests=%d", err, requests.Load())
	}
	key := cacheKey("repos", session.Config{Token: "token"})
	c.cacheMu.Lock()
	entry := c.cache[key]
	entry.expires = time.Now().Add(-time.Second)
	c.cache[key] = entry
	c.cacheMu.Unlock()
	_, err = c.ListRepos("token")
	if err != nil || requests.Load() != 9 {
		t.Fatalf("expiry: %v requests=%d", err, requests.Load())
	}
}

func TestListBranchesPaginationAndEmpty(t *testing.T) {
	var repoRequests, branchRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/branches") {
			branchRequests.Add(1)
			if r.URL.Query().Get("per_page") != "100" {
				t.Error(r.URL)
			}
			if strings.Contains(r.URL.Path, "/empty/") {
				w.WriteHeader(409)
				fmt.Fprint(w, `{"message":"Git Repository is empty."}`)
				return
			}
			switch r.URL.Query().Get("page") {
			case "":
				w.Header().Set("Link", `<?per_page=100&page=2>; rel="next"`)
				fmt.Fprint(w, `[{"name":"z"},{"name":"master"}]`)
			case "2":
				w.Header().Set("Link", `<?per_page=100&page=3>; rel="next"`)
				fmt.Fprint(w, `[{"name":"b"}]`)
			case "3":
				w.Header().Set("Link", `<?per_page=100&page=4>; rel="next"`)
				fmt.Fprint(w, `[{"name":"a"}]`)
			default:
				t.Errorf("unexpected page %s", r.URL)
			}
			return
		}
		repoRequests.Add(1)
		fmt.Fprint(w, `{"default_branch":"master"}`)
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), nil)
	cfg := session.Config{Token: "t", Owner: "o/repo"}
	branches, err := c.ListBranches(cfg)
	if err != nil || !reflect.DeepEqual(branches, []string{"master", "a", "b", "z"}) {
		t.Fatalf("%v %v", branches, err)
	}
	branches[0] = "changed"
	cached, err := c.ListBranches(cfg)
	if err != nil || cached[0] != "master" || repoRequests.Load() != 1 || branchRequests.Load() != 3 {
		t.Fatalf("cache %v %v", cached, err)
	}
	empty, err := c.ListBranches(session.Config{Token: "t", Owner: "o", Repo: "empty"})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty: %v %v", empty, err)
	}
}

func TestListFolders(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/repos/o/r" {
			fmt.Fprint(w, `{"default_branch":"master"}`)
			return
		}
		if r.URL.EscapedPath() != "/repos/o/r/git/trees/master" || r.URL.Query().Get("recursive") != "1" {
			t.Error(r.URL)
		}
		fmt.Fprint(w, `{"truncated":true,"tree":[{"path":"root.excalidraw","type":"blob"},{"path":"docs","type":"tree"},{"path":"docs/b.excalidraw","type":"blob"},{"path":"docs/a.excalidraw","type":"blob"},{"path":"docs/sub","type":"tree"},{"path":"docs/sub/x.excalidraw","type":"blob"},{"path":"empty","type":"tree"},{"path":".git","type":"tree"},{"path":".git/a.excalidraw","type":"blob"},{"path":"docs/.hidden","type":"tree"},{"path":"docs/.hidden/a.excalidraw","type":"blob"},{"path":"node_modules","type":"tree"},{"path":"node_modules/a.excalidraw","type":"blob"},{"path":"docs/node_modules","type":"tree"},{"path":"docs/node_modules/a.excalidraw","type":"blob"},{"path":"docs/.visible-file.excalidraw","type":"blob"},{"path":"docs/image.png","type":"blob"}]}`)
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), nil)
	cfg := session.Config{Token: "t", Owner: "o", Repo: "r"}
	folders, err := c.ListFolders(cfg)
	want := []FolderOption{{Path: "docs", ExcalidrawCount: 3}, {Path: "", ExcalidrawCount: 1}, {Path: "docs/sub", ExcalidrawCount: 1}, {Path: "empty"}}
	if err != nil || !reflect.DeepEqual(folders, want) {
		t.Fatalf("folders %#v %v", folders, err)
	}
	folders[0].Path = "broken"
	cached, err := c.ListFolders(cfg)
	if err != nil || !reflect.DeepEqual(cached, want) || requests.Load() != 2 {
		t.Fatalf("cache %#v %v requests %d", cached, err, requests.Load())
	}
}

func TestDiscoveryErrorsAndEmptyFolders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r" {
			fmt.Fprint(w, `{"default_branch":"master"}`)
			return
		}
		if strings.Contains(r.URL.Path, "/git/trees/") {
			w.WriteHeader(409)
			fmt.Fprint(w, `{"message":"Git Repository is empty."}`)
			return
		}
		w.WriteHeader(401)
		fmt.Fprint(w, `{"message":"Bad credentials"}`)
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), nil)
	if _, err := c.ListRepos(" "); err == nil {
		t.Fatal("empty token accepted")
	}
	if _, err := c.ListBranches(session.Config{Token: "t"}); err == nil {
		t.Fatal("empty repo accepted")
	}
	if _, err := c.ListRepos("t"); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("friendly error: %v", err)
	}
	folders, err := c.ListFolders(session.Config{Token: "t", Owner: "o", Repo: "r"})
	if err != nil || folders == nil || len(folders) != 0 {
		t.Fatalf("empty %#v %v", folders, err)
	}
}

func TestPaginationRejectsCrossOrigin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<https://attacker.example/repos?page=2>; rel="next"`)
		fmt.Fprint(w, `[]`)
	}))
	defer server.Close()
	_, err := NewClient(server.URL, server.Client(), nil).ListRepos("secret")
	if err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("cross-origin link accepted: %v", err)
	}
}

func TestFolderBranchEncodingAndConcurrentCache(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/repos/o/r/git/trees/feature%2Ftest" {
			t.Errorf("unexpected path %s", r.URL.EscapedPath())
		}
		fmt.Fprint(w, `{"tree":[]}`)
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), nil)
	cfg := session.Config{Token: "t", Owner: "o", Repo: "r", Branch: "feature/test"}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			folders, err := c.ListFolders(cfg)
			if err != nil || !reflect.DeepEqual(folders, []FolderOption{{Path: ""}}) {
				t.Errorf("folders %v: %v", folders, err)
			}
		}()
	}
	wg.Wait()
}
