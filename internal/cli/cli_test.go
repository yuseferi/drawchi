package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
)

func TestParse(t *testing.T) {
	cases := []struct {
		args []string
		cmd  string
		code bool
	}{
		{[]string{"--repo", "a/b", "push", "x.excalidraw", "--force"}, "push", true},
		{[]string{"status", "--json"}, "status", true},
		{[]string{"pull", "--force", "dir"}, "pull", true},
		{[]string{"restore", "a.excalidraw"}, "", false},
		{[]string{"ls", "--force"}, "", false},
		{[]string{"--bogus", "ls"}, "", false},
		{[]string{"--repo"}, "", false},
		{[]string{"push", "--help"}, "help", true},
	}
	for _, tc := range cases {
		_, cmd, _, err := parse(tc.args)
		if (err == nil) != tc.code || cmd != tc.cmd {
			t.Errorf("parse(%q) = %q, %v", tc.args, cmd, err)
		}
	}
}

type fakeGitHub struct {
	mu        sync.Mutex
	files     map[string][]byte
	revisions map[string][]byte
	failRead  map[string]bool
	puts      int
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.URL.Path == "/repos/o/r":
		write(map[string]any{"full_name": "o/r", "default_branch": "main", "private": true})
	case r.URL.Path == "/user":
		write(map[string]string{"login": "o"})
	case r.URL.Path == "/repos/o/r/branches/main":
		write(map[string]string{"name": "main"})
	case r.URL.Path == "/repos/o/r/git/blobs" && r.Method == "POST":
		w.WriteHeader(201)
		write(map[string]string{"sha": "check"})
	case r.URL.Path == "/repos/o/r/commits":
		write([]any{map[string]any{"sha": "old", "commit": map[string]any{"message": "old", "author": map[string]string{"name": "o", "date": "2026-01-01T00:00:00Z"}}}})
	case r.URL.Path == "/repos/o/r/contents/diagrams" && r.Method == "GET":
		var rows = []any{}
		for name, data := range f.files {
			rows = append(rows, map[string]any{"name": name, "path": "diagrams/" + name, "sha": blobSHA(data), "size": len(data), "type": "file"})
		}
		write(rows)
	case strings.HasPrefix(r.URL.Path, "/repos/o/r/contents/diagrams/"):
		name := strings.TrimPrefix(r.URL.Path, "/repos/o/r/contents/diagrams/")
		if r.Method == "GET" {
			if f.failRead[name] {
				w.WriteHeader(500)
				write(map[string]string{"message": "boom"})
				return
			}
			data, ok := f.files[name]
			if rev := r.URL.Query().Get("ref"); rev == "old" {
				data, ok = f.revisions[name]
			}
			if !ok {
				w.WriteHeader(404)
				write(map[string]string{"message": "Not Found"})
				return
			}
			write(map[string]any{"sha": blobSHA(data), "encoding": "base64", "content": base64.StdEncoding.EncodeToString(data), "name": name})
			return
		}
		if r.Method == "PUT" {
			var body struct {
				Content string `json:"content"`
				SHA     string `json:"sha"`
				Message string `json:"message"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			current, ok := f.files[name]
			if ok && body.SHA != blobSHA(current) || !ok && body.SHA != "" {
				w.WriteHeader(409)
				write(map[string]string{"message": "sha mismatch"})
				return
			}
			data, err := base64.StdEncoding.DecodeString(body.Content)
			if err != nil {
				w.WriteHeader(400)
				return
			}
			if body.Message != "chore(diagram): update "+name+" via drawchi CLI" {
				w.WriteHeader(400)
				return
			}
			f.files[name] = data
			f.puts++
			write(map[string]any{"content": map[string]string{"sha": blobSHA(data)}, "commit": map[string]string{"html_url": "https://example.test/commit"}})
			return
		}
		w.WriteHeader(405)
	default:
		w.WriteHeader(404)
		write(map[string]string{"message": "Not Found"})
	}
}

func TestSyncFlows(t *testing.T) {
	original := []byte(`{"type":"excalidraw","elements":[]}`)
	local := []byte(`{"type":"excalidraw","elements":[1]}`)
	remote := []byte(`{"type":"excalidraw","elements":[2]}`)
	fake := &fakeGitHub{files: map[string][]byte{"a.excalidraw": original}, revisions: map[string][]byte{"a.excalidraw": original}}
	server := httptest.NewServer(fake)
	defer server.Close()
	root := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	t.Setenv("DRAWCHI_TOKEN", "test-token")
	var out, errOut bytes.Buffer
	a := &app{client: github.New(server.URL, httpclient.NewWithHTTP(server.Client())), out: &out, err: &errOut, version: "test"}
	run := func(expected int, args ...string) string {
		t.Helper()
		out.Reset()
		errOut.Reset()
		args = append([]string{"--repo", "o/r"}, args...)
		code := a.run(context.Background(), args)
		if code != expected {
			t.Fatalf("%v: code=%d want=%d stdout=%s stderr=%s", args, code, expected, out.String(), errOut.String())
		}
		return out.String()
	}
	read := func() []byte {
		t.Helper()
		b, err := os.ReadFile("a.excalidraw")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	run(0, "check", "--json")
	run(0, "pull")
	if !bytes.Equal(read(), original) {
		t.Fatal("pull content mismatch")
	}
	if got := run(0, "status", "--json"); !strings.Contains(got, "in sync") {
		t.Fatal(got)
	}
	if err := os.WriteFile("a.excalidraw", local, 0644); err != nil {
		t.Fatal(err)
	}
	if got := run(0, "status"); !strings.Contains(got, "local modified") {
		t.Fatal(got)
	}
	run(0, "push")
	if fake.puts != 1 {
		t.Fatalf("puts = %d", fake.puts)
	}
	if got := run(0, "ls", "--json"); !strings.Contains(got, "2026-01-01") {
		t.Fatal(got)
	}
	if got := run(0, "history", "a.excalidraw", "--json"); !strings.Contains(got, "old") {
		t.Fatal(got)
	}
	if err := os.WriteFile("a.excalidraw", original, 0644); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.files["a.excalidraw"] = remote
	fake.mu.Unlock()
	if got := run(0, "status"); !strings.Contains(got, "conflict") {
		t.Fatal(got)
	}
	run(3, "push")
	if fake.puts != 1 {
		t.Fatal("conflicting push wrote")
	}
	run(3, "pull")
	if !bytes.Equal(read(), original) {
		t.Fatal("conflicting pull overwrote file")
	}
	run(0, "pull", "--force")
	if !bytes.Equal(read(), remote) {
		t.Fatal("forced pull failed")
	}
	run(0, "restore", "a.excalidraw", "old")
	if !bytes.Equal(read(), original) {
		t.Fatal("restore failed")
	}
	if got := run(0, "status"); !strings.Contains(got, "local modified") {
		t.Fatal(got)
	}
	run(0, "push")
	if fake.puts != 2 {
		t.Fatal("restored push failed")
	}
	fake.mu.Lock()
	fake.files["a.excalidraw"] = remote
	fake.mu.Unlock()
	if got := run(0, "status"); !strings.Contains(got, "remote changed") {
		t.Fatal(got)
	}
	run(0, "push", "--force")
	if fake.puts != 3 {
		t.Fatal("forced push did not replace remote-only change")
	}
	if err := os.WriteFile("a.excalidraw", []byte(`{"type":"other"}`), 0644); err != nil {
		t.Fatal(err)
	}
	run(1, "push")
	b, err := os.ReadFile(filepath.Join(".drawchi", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "test-token") {
		t.Fatal("token persisted")
	}
}

func TestPullToDirectory(t *testing.T) {
	fake := &fakeGitHub{files: map[string][]byte{"a.excalidraw": []byte(`{"type":"excalidraw"}`)}, revisions: map[string][]byte{}}
	s := httptest.NewServer(fake)
	defer s.Close()
	var out, errOut bytes.Buffer
	a := &app{client: github.New(s.URL, httpclient.NewWithHTTP(s.Client())), out: &out, err: &errOut}
	t.Setenv("DRAWCHI_TOKEN", "test")
	dir := filepath.Join(t.TempDir(), "new")
	if code := a.run(context.Background(), []string{"--repo=o/r", "pull", dir}); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".drawchi", "state.json")); err != nil {
		t.Fatal(err)
	}
}

func TestTargetMismatchAndUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	a := &app{client: github.New("", nil), out: &out, err: &errOut}
	if got := a.run(context.Background(), []string{"restore", "x"}); got != 2 {
		t.Fatal(got)
	}
	if got := a.run(context.Background(), []string{"version"}); got != 0 {
		t.Fatal(got)
	}
}

func TestPullReadsBeforeWriting(t *testing.T) {
	files := map[string][]byte{
		"a.excalidraw": []byte(`{"type":"excalidraw","elements":[1]}`),
		"b.excalidraw": []byte(`{"type":"excalidraw","elements":[2]}`),
	}
	fake := &fakeGitHub{files: files, revisions: map[string][]byte{}, failRead: map[string]bool{"b.excalidraw": true}}
	server := httptest.NewServer(fake)
	defer server.Close()
	root := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	t.Setenv("DRAWCHI_TOKEN", "test-token")
	var out, errOut bytes.Buffer
	a := &app{client: github.New(server.URL, httpclient.NewWithHTTP(server.Client())), out: &out, err: &errOut, version: "test"}
	if code := a.run(context.Background(), []string{"--repo=o/r", "pull"}); code != 1 {
		t.Fatalf("pull with a failed read returned %d, want 1", code)
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".excalidraw") {
			t.Fatalf("wrote %s despite a failed read", entry.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".drawchi", "state.json")); !os.IsNotExist(err) {
		t.Fatal("state written despite a failed read")
	}
	fake.mu.Lock()
	fake.failRead = nil
	fake.mu.Unlock()
	if code := a.run(context.Background(), []string{"--repo=o/r", "pull"}); code != 0 {
		t.Fatalf("retry returned %d: %s", code, errOut.String())
	}
	for _, name := range []string{"a.excalidraw", "b.excalidraw"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}
