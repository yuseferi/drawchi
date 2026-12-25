package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuseferi/drawchi/internal/gdrive"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
)

// rewriteTransport sends every request to target, so code that hardcodes Google's OAuth
// endpoints can be exercised without touching the network.
type rewriteTransport struct {
	target *url.URL
	next   http.RoundTripper
	mu     sync.Mutex
	paths  []string
	forms  []url.Values
}

func (rt *rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))
	rt.mu.Lock()
	rt.paths = append(rt.paths, r.URL.Host+r.URL.Path)
	rt.forms = append(rt.forms, form)
	rt.mu.Unlock()
	r2 := r.Clone(r.Context())
	r2.URL.Scheme = rt.target.Scheme
	r2.URL.Host = rt.target.Host
	r2.Body = io.NopCloser(bytes.NewReader(body))
	r2.ContentLength = int64(len(body))
	return rt.next.RoundTrip(r2)
}

func (rt *rewriteTransport) calls() int {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return len(rt.paths)
}

// redirectOAuth points the package's default HTTP transport at handler for the test.
func redirectOAuth(t *testing.T, handler http.Handler) *rewriteTransport {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	orig := http.DefaultTransport
	rt := &rewriteTransport{target: u, next: orig}
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = orig })
	return rt
}

func isolateGoogleEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DRAWCHI_CONFIG_DIR", dir)
	t.Setenv("DRAWCHI_GOOGLE_TOKEN", "")
	t.Setenv("DRAWCHI_GOOGLE_CLIENT_ID", "")
	t.Setenv("DRAWCHI_GOOGLE_CLIENT_SECRET", "")
	return dir
}

func TestGoogleAccessTokenOptionBeatsEnvAndCache(t *testing.T) {
	isolateGoogleEnv(t)
	t.Setenv("DRAWCHI_GOOGLE_TOKEN", "env-token")
	if err := saveGoogleToken(&googleToken{AccessToken: "cached", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	token, err := (&app{}).googleAccessToken(context.Background(), options{token: "flag-token"})
	if err != nil || token != "flag-token" {
		t.Fatalf("token %q, %v", token, err)
	}
	token, err = (&app{}).googleAccessToken(context.Background(), options{})
	if err != nil || token != "env-token" {
		t.Fatalf("env should beat the cache: %q, %v", token, err)
	}
}

func TestGoogleAccessTokenWithoutCredentialsExplainsOptions(t *testing.T) {
	isolateGoogleEnv(t)
	rt := redirectOAuth(t, http.NotFoundHandler())
	token, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{})
	if err == nil || token != "" {
		t.Fatalf("expected an error, got %q, %v", token, err)
	}
	for _, want := range []string{"--token", "DRAWCHI_GOOGLE_TOKEN", "--google-client-id"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q should mention %s", err, want)
		}
	}
	if rt.calls() != 0 {
		t.Fatalf("no request should be made without a client id, got %v", rt.paths)
	}
}

func TestGoogleAccessTokenNearExpiryRefreshesAndKeepsRefreshToken(t *testing.T) {
	isolateGoogleEnv(t)
	rt := redirectOAuth(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fresh", "expires_in": 3600})
	}))
	// Expires in 30s: inside the one-minute safety margin, so it must not be reused.
	stale := &googleToken{AccessToken: "stale", RefreshToken: "keep-me", Expiry: time.Now().Add(30 * time.Second), ClientID: "client"}
	if err := saveGoogleToken(stale); err != nil {
		t.Fatal(err)
	}
	token, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{googleClientID: "client", googleClientSecret: "secret"})
	if err != nil || token != "fresh" {
		t.Fatalf("token %q, %v", token, err)
	}
	if rt.calls() != 1 || rt.paths[0] != "oauth2.googleapis.com/token" {
		t.Fatalf("calls %v", rt.paths)
	}
	form := rt.forms[0]
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "keep-me" || form.Get("client_id") != "client" || form.Get("client_secret") != "secret" {
		t.Fatalf("refresh form %v", form)
	}
	saved, err := loadGoogleToken()
	if err != nil || saved == nil {
		t.Fatalf("%v %v", saved, err)
	}
	if saved.AccessToken != "fresh" || saved.RefreshToken != "keep-me" || saved.ClientID != "client" || !saved.Expiry.After(time.Now().Add(30*time.Minute)) {
		t.Fatalf("saved token %+v", saved)
	}
}

func TestGoogleAccessTokenRefreshUsesNewRefreshToken(t *testing.T) {
	isolateGoogleEnv(t)
	redirectOAuth(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fresh", "refresh_token": "rotated", "expires_in": 3600})
	}))
	if err := saveGoogleToken(&googleToken{RefreshToken: "old", ClientID: "client"}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{googleClientID: "client"}); err != nil {
		t.Fatal(err)
	}
	saved, _ := loadGoogleToken()
	if saved == nil || saved.RefreshToken != "rotated" {
		t.Fatalf("saved %+v", saved)
	}
}

func TestGoogleAccessTokenRefreshSkippedForDifferentClient(t *testing.T) {
	isolateGoogleEnv(t)
	rt := redirectOAuth(t, http.NotFoundHandler())
	if err := saveGoogleToken(&googleToken{AccessToken: "old", RefreshToken: "r", Expiry: time.Now().Add(-time.Hour), ClientID: "other-client"}); err != nil {
		t.Fatal(err)
	}
	_, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{})
	if err == nil || !strings.Contains(err.Error(), "needs an access token") {
		t.Fatalf("expected the missing-credentials error, got %v", err)
	}
	if rt.calls() != 0 {
		t.Fatalf("a refresh token from another client must not be sent: %v", rt.paths)
	}
}

func TestGoogleAccessTokenRefreshFailureFallsBackToDeviceFlow(t *testing.T) {
	isolateGoogleEnv(t)
	rt := redirectOAuth(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.PostForm == nil {
				_ = r.ParseForm()
			}
			if r.PostForm.Get("grant_type") == "refresh_token" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "device-access", "refresh_token": "device-refresh", "expires_in": 3600})
		case "/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "ABCD-EFGH", "expires_in": 60, "interval": 1})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	if err := saveGoogleToken(&googleToken{AccessToken: "old", RefreshToken: "revoked", Expiry: time.Now().Add(-time.Hour), ClientID: "client"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	token, err := (&app{out: &out}).googleAccessToken(context.Background(), options{googleClientID: "client", googleClientSecret: "secret"})
	if err != nil || token != "device-access" {
		t.Fatalf("token %q, %v", token, err)
	}
	// refresh, device code, then one poll.
	if got := strings.Join(rt.paths, ","); got != "oauth2.googleapis.com/token,oauth2.googleapis.com/device/code,oauth2.googleapis.com/token" {
		t.Fatalf("request order %s", got)
	}
	if !strings.Contains(out.String(), "ABCD-EFGH") || !strings.Contains(out.String(), "https://www.google.com/device") {
		t.Fatalf("prompt %q", out.String())
	}
	if rt.forms[1].Get("scope") != driveScope {
		t.Fatalf("scope %v", rt.forms[1])
	}
	saved, _ := loadGoogleToken()
	if saved == nil || saved.AccessToken != "device-access" || saved.RefreshToken != "device-refresh" || saved.ClientID != "client" {
		t.Fatalf("saved %+v", saved)
	}
}

func TestGoogleAccessTokenDeviceFlowErrors(t *testing.T) {
	isolateGoogleEnv(t)
	redirectOAuth(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_client"})
	}))
	_, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{googleClientID: "bad"})
	if err == nil || !strings.Contains(err.Error(), "invalid_client") {
		t.Fatalf("got %v", err)
	}
	if saved, _ := loadGoogleToken(); saved != nil {
		t.Fatalf("a failed sign-in must not be cached: %+v", saved)
	}
}

func TestGoogleAccessTokenIgnoresCorruptCache(t *testing.T) {
	dir := isolateGoogleEnv(t)
	if err := os.WriteFile(filepath.Join(dir, "google-token.json"), []byte("{not json"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{})
	if err == nil || !strings.Contains(err.Error(), "needs an access token") {
		t.Fatalf("got %v", err)
	}
}

func TestGoogleAccessTokenCacheReadError(t *testing.T) {
	dir := isolateGoogleEnv(t)
	// A directory where the token file should be makes reading fail with a non-NotExist error.
	if err := os.Mkdir(filepath.Join(dir, "google-token.json"), 0700); err != nil {
		t.Fatal(err)
	}
	token, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{googleClientID: "client"})
	if err == nil || token != "" {
		t.Fatalf("expected a read error, got %q, %v", token, err)
	}
	if strings.Contains(err.Error(), "needs an access token") {
		t.Fatalf("read error should be reported as is: %v", err)
	}
}

func TestGoogleAccessTokenRefreshSaveError(t *testing.T) {
	dir := isolateGoogleEnv(t)
	redirectOAuth(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fresh", "expires_in": 3600})
	}))
	if err := saveGoogleToken(&googleToken{RefreshToken: "r", ClientID: "client"}); err != nil {
		t.Fatal(err)
	}
	// Make the config dir read-only so the refreshed token cannot be persisted.
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		t.Skip("directory permissions not enforced")
	}
	token, err := (&app{out: io.Discard}).googleAccessToken(context.Background(), options{googleClientID: "client"})
	if err == nil || token != "" {
		t.Fatalf("expected a save error, got %q, %v", token, err)
	}
}

// driveServer is a minimal Drive API: one folder of drawings with revision history.
type driveServer struct {
	mu        sync.Mutex
	files     map[string]*serverFile // by id
	requests  []string
	failAbout int // HTTP status for /about, 0 = ok
	failList  int // HTTP status for /files list, 0 = ok
	tokens    []string
}

type serverFile struct {
	name, head string
	content    []byte
	revisions  map[string]string // id -> content
}

func newDriveServer() *driveServer {
	return &driveServer{files: map[string]*serverFile{}}
}

func (d *driveServer) add(id, name, head, content string, older map[string]string) {
	revs := map[string]string{head: content}
	for k, v := range older {
		revs[k] = v
	}
	d.files[id] = &serverFile{name: name, head: head, content: []byte(content), revisions: revs}
}

func (d *driveServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.requests = append(d.requests, r.Method+" "+r.URL.Path)
	d.tokens = append(d.tokens, r.Header.Get("Authorization"))
	writeJSON := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.URL.Path == "/about":
		if d.failAbout != 0 {
			w.WriteHeader(d.failAbout)
			writeJSON(map[string]any{"error": map[string]any{"message": "nope"}})
			return
		}
		writeJSON(map[string]any{"user": map[string]any{"emailAddress": "me@example.com", "displayName": "Me"}})
	case r.URL.Path == "/files" && r.Method == http.MethodGet:
		if d.failList != 0 {
			w.WriteHeader(d.failList)
			writeJSON(map[string]any{"error": map[string]any{"message": "nope"}})
			return
		}
		list := []map[string]any{}
		for id, f := range d.files {
			list = append(list, map[string]any{"id": id, "name": f.name, "headRevisionId": f.head, "size": len(f.content), "modifiedTime": "2024-01-02T03:04:05Z", "parents": []string{r.URL.Query().Get("folder")}})
		}
		writeJSON(map[string]any{"files": list})
	case len(parts) == 4 && parts[0] == "files" && parts[2] == "revisions":
		f, ok := d.files[parts[1]]
		content, hasRev := "", false
		if ok {
			content, hasRev = f.revisions[parts[3]]
		}
		if !hasRev {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, content)
	case len(parts) == 3 && parts[0] == "files" && parts[2] == "revisions":
		f, ok := d.files[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(map[string]any{"revisions": []map[string]any{{"id": f.head, "modifiedTime": "2024-01-02T03:04:05Z", "size": len(f.content), "lastModifyingUser": map[string]any{"displayName": "Ada"}}}})
	case len(parts) == 2 && parts[0] == "files" && r.Method == http.MethodGet:
		f, ok := d.files[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("alt") == "media" {
			_, _ = w.Write(f.content)
			return
		}
		writeJSON(map[string]any{"id": parts[1], "name": f.name, "headRevisionId": f.head, "modifiedTime": "2024-01-02T03:04:05Z"})
	case len(parts) == 2 && parts[0] == "files" && r.Method == http.MethodPatch:
		f, ok := d.files[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.content = body
		f.head += "+"
		f.revisions[f.head] = string(body)
		writeJSON(map[string]any{"id": parts[1], "name": f.name, "headRevisionId": f.head})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newDriveApp(t *testing.T, d *driveServer) (*app, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	var out, errOut bytes.Buffer
	return &app{gdrive: gdrive.New(srv.URL, srv.URL, httpclient.NewWithHTTP(srv.Client())), out: &out, err: &errOut}, &out, &errOut
}

func TestRunDriveCheckJSON(t *testing.T) {
	d := newDriveServer()
	d.add("1", "a.excalidraw", "r1", `{"elements":[]}`, nil)
	d.add("2", "b.excalidraw", "r1", `{"elements":[]}`, nil)
	a, out, errOut := newDriveApp(t, d)
	code := a.runDrive(context.Background(), options{token: "tok", folder: "fold", json: true}, "check", nil)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got["ok"] != true || got["provider"] != "gdrive" || got["account"] != "me@example.com" || got["folderId"] != "fold" || got["drawings"] != float64(2) {
		t.Fatalf("%v", got)
	}
	for _, auth := range d.tokens {
		if auth != "Bearer tok" {
			t.Fatalf("authorization %q", auth)
		}
	}
	if errOut.Len() != 0 {
		t.Fatalf("unexpected stderr %q", errOut)
	}
}

func TestRunDriveCheckDefaultsFolderToRoot(t *testing.T) {
	d := newDriveServer()
	d.add("1", "a.excalidraw", "r1", `{}`, nil)
	a, out, errOut := newDriveApp(t, d)
	if code := a.runDrive(context.Background(), options{token: "tok"}, "check", nil); code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	if !strings.Contains(out.String(), "token: pass: me@example.com") || !strings.Contains(out.String(), "folder: pass: root (1 drawings)") {
		t.Fatal(out.String())
	}
}

func TestCheckDriveFailures(t *testing.T) {
	cases := []struct {
		name       string
		about, lst int
		wantErr    string
	}{
		{"about unauthorized", http.StatusUnauthorized, 0, "sign-in expired"},
		{"list forbidden", 0, http.StatusForbidden, "forbidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDriveServer()
			d.failAbout, d.failList = tc.about, tc.lst
			a, out, errOut := newDriveApp(t, d)
			code := a.runDrive(context.Background(), options{token: "tok", folder: "f"}, "check", nil)
			if code != 1 {
				t.Fatalf("code %d", code)
			}
			if !strings.Contains(errOut.String(), tc.wantErr) {
				t.Fatalf("stderr %q should contain %q", errOut, tc.wantErr)
			}
			if out.Len() != 0 {
				t.Fatalf("a failed check must not print results: %q", out)
			}
			if tc.about != 0 && len(d.requests) != 1 {
				t.Fatalf("list should not run after About fails: %v", d.requests)
			}
		})
	}
}

func TestCheckDriveJSONWriteError(t *testing.T) {
	d := newDriveServer()
	a, _, errOut := newDriveApp(t, d)
	a.out = failingWriter{}
	code := a.checkDrive(context.Background(), provider.Credentials{Token: "tok"}, provider.Location{Provider: "gdrive", FolderID: "f"}, true)
	if code != 1 || !strings.Contains(errOut.String(), "closed pipe") {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
}

func TestRunDriveTokenErrorStopsBeforeAnyRequest(t *testing.T) {
	isolateGoogleEnv(t)
	rt := redirectOAuth(t, http.NotFoundHandler())
	d := newDriveServer()
	a, out, errOut := newDriveApp(t, d)
	code := a.runDrive(context.Background(), options{}, "ls", nil)
	if code != 1 || !strings.Contains(errOut.String(), "needs an access token") {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	if out.Len() != 0 || len(d.requests) != 0 || rt.calls() != 0 {
		t.Fatalf("no requests expected: out=%q drive=%v oauth=%v", out, d.requests, rt.paths)
	}
}

func TestRunDriveLsPullStatusHistoryRestore(t *testing.T) {
	d := newDriveServer()
	d.add("id-a", "a.excalidraw", "r2", `{"v":2}`, map[string]string{"r1": `{"v":1}`})
	a, out, errOut := newDriveApp(t, d)
	opts := options{token: "tok", folder: "fold"}
	ctx := context.Background()
	root := t.TempDir()
	run := func(o options, cmd string, rest ...string) int {
		out.Reset()
		errOut.Reset()
		return a.runDrive(ctx, o, cmd, rest)
	}

	if code := run(opts, "ls"); code != 0 {
		t.Fatalf("ls %d: %s", code, errOut)
	}
	if got := out.String(); got != "a.excalidraw\t7\t2024-01-02T03:04:05Z\n" {
		t.Fatalf("ls output %q", got)
	}
	jsonOpts := opts
	jsonOpts.json = true
	if code := run(jsonOpts, "ls"); code != 0 {
		t.Fatalf("ls json %d: %s", code, errOut)
	}
	var rows []listing
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0].Name != "a.excalidraw" || rows[0].SHA != "head:r2" {
		t.Fatalf("%v %+v", err, rows)
	}

	if code := run(opts, "pull", root); code != 0 {
		t.Fatalf("pull %d: %s", code, errOut)
	}
	if !strings.Contains(out.String(), "pulled a.excalidraw") {
		t.Fatal(out.String())
	}
	if data, err := os.ReadFile(filepath.Join(root, "a.excalidraw")); err != nil || string(data) != `{"v":2}` {
		t.Fatalf("%q %v", data, err)
	}
	st, err := loadState(root, provider.Location{Provider: "gdrive", FolderID: "fold"})
	if err != nil || st.Provider != "gdrive" || st.FolderID != "fold" || st.Files["a.excalidraw"] != "head:r2" {
		t.Fatalf("%+v %v", st, err)
	}

	// status uses its first argument slot as "." so run it from inside the synced directory.
	t.Chdir(root)
	if code := run(opts, "status"); code != 0 {
		t.Fatalf("status %d: %s", code, errOut)
	}
	if !strings.Contains(out.String(), "in sync") {
		t.Fatal(out.String())
	}

	if code := run(opts, "history", "a.excalidraw"); code != 0 {
		t.Fatalf("history %d: %s", code, errOut)
	}
	if got := out.String(); got != "r2\t2024-01-02T03:04:05Z\tAda\t\n" {
		t.Fatalf("history output %q", got)
	}

	if code := run(opts, "restore", "a.excalidraw", "r1"); code != 0 {
		t.Fatalf("restore %d: %s", code, errOut)
	}
	if !strings.Contains(out.String(), "restored a.excalidraw at r1 locally") {
		t.Fatal(out.String())
	}
	if data, _ := os.ReadFile(filepath.Join(root, "a.excalidraw")); string(data) != `{"v":1}` {
		t.Fatalf("restore wrote %q", data)
	}
	if d.files["id-a"].head != "r2" {
		t.Fatal("restore is local only and must not change the remote")
	}

	// status now reports the restored file as locally modified.
	if code := run(opts, "status"); code != 0 {
		t.Fatalf("status %d: %s", code, errOut)
	}
	if !strings.Contains(out.String(), "local modified") {
		t.Fatal(out.String())
	}
}

func TestRunDrivePush(t *testing.T) {
	d := newDriveServer()
	d.add("id-a", "a.excalidraw", "r1", `{"v":1}`, nil)
	a, out, errOut := newDriveApp(t, d)
	opts := options{token: "tok", folder: "fold"}
	root := t.TempDir()
	if code := a.runDrive(context.Background(), opts, "pull", []string{root}); code != 0 {
		t.Fatalf("pull %d: %s", code, errOut)
	}
	t.Chdir(root)
	if err := os.WriteFile("a.excalidraw", []byte(`{"type":"excalidraw","elements":[7]}`), 0644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := a.runDrive(context.Background(), opts, "push", []string{"a.excalidraw"}); code != 0 {
		t.Fatalf("push %d: %s", code, errOut)
	}
	if !strings.Contains(out.String(), "pushed a.excalidraw") {
		t.Fatal(out.String())
	}
	if got := string(d.files["id-a"].content); got != `{"type":"excalidraw","elements":[7]}` {
		t.Fatalf("remote content %q", got)
	}
	if d.files["id-a"].head != "r1+" {
		t.Fatalf("remote head %q", d.files["id-a"].head)
	}
}

func TestRunDriveCommandErrorsReturnNonZero(t *testing.T) {
	d := newDriveServer()
	d.add("id-a", "a.excalidraw", "r1", `{}`, nil)
	a, out, errOut := newDriveApp(t, d)
	ctx := context.Background()
	t.Chdir(t.TempDir())
	opts := options{token: "tok", folder: "fold"}

	// Invalid drawing name: the sub-command's own exit code (2) is preserved.
	if code := a.runDrive(ctx, opts, "history", []string{"../evil.excalidraw"}); code != 2 {
		t.Fatalf("history code %d", code)
	}
	if !strings.Contains(errOut.String(), "invalid drawing name") {
		t.Fatalf("stderr %q", errOut)
	}

	// Missing remote drawing.
	errOut.Reset()
	if code := a.runDrive(ctx, opts, "restore", []string{"missing.excalidraw", "r1"}); code != 1 {
		t.Fatalf("restore code %d", code)
	}
	if !strings.Contains(errOut.String(), `remote drawing "missing.excalidraw" not found`) {
		t.Fatalf("stderr %q", errOut)
	}

	// Unknown revision.
	errOut.Reset()
	if code := a.runDrive(ctx, opts, "restore", []string{"a.excalidraw", "nope"}); code != 1 {
		t.Fatalf("restore code %d", code)
	}
	if _, err := os.Stat("a.excalidraw"); err == nil {
		t.Fatal("failed restore must not create a local file")
	}

	// Remote listing failure surfaces from ls.
	d.failList = http.StatusUnauthorized
	errOut.Reset()
	if code := a.runDrive(ctx, opts, "ls", nil); code != 1 || !strings.Contains(errOut.String(), "sign-in expired") {
		t.Fatalf("ls code %d stderr %q", code, errOut)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout %q", out)
	}
}

func TestRunDrivePullFolderMismatch(t *testing.T) {
	d := newDriveServer()
	d.add("id-a", "a.excalidraw", "r1", `{}`, nil)
	a, _, errOut := newDriveApp(t, d)
	root := t.TempDir()
	if code := a.runDrive(context.Background(), options{token: "tok", folder: "one"}, "pull", []string{root}); code != 0 {
		t.Fatalf("pull %d: %s", code, errOut)
	}
	errOut.Reset()
	if code := a.runDrive(context.Background(), options{token: "tok", folder: "two"}, "pull", []string{root}); code != 1 {
		t.Fatalf("code %d", code)
	}
	if errOut.Len() == 0 {
		t.Fatal("expected a folder-mismatch message")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
