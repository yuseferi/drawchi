package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuseferi/drawchi/internal/gdrive"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/vault"
)

func TestGoogleAccessTokenFromEnv(t *testing.T) {
	t.Setenv("DRAWCHI_GOOGLE_TOKEN", "env-token")
	a := &app{}
	token, err := a.googleAccessToken(context.Background(), options{})
	if err != nil || token != "env-token" {
		t.Fatalf("token %q, %v", token, err)
	}
}

func TestGoogleDeviceFlow(t *testing.T) {
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/device":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "CODE-123", "verification_url": "https://example.test/device", "expires_in": 60, "interval": 0})
		case "/token":
			polls++
			if polls < 2 {
				w.WriteHeader(http.StatusPreconditionRequired)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "access", "refresh_token": "refresh", "expires_in": 3600})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	var out bytes.Buffer
	oauth := &oauthClient{hc: srv.Client(), deviceURL: srv.URL + "/device", tokenURL: srv.URL + "/token", clientID: "client", out: &out, pollWait: time.Millisecond}
	token, err := oauth.deviceFlow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "access" || token.RefreshToken != "refresh" || token.ClientID != "client" {
		t.Fatalf("%+v", token)
	}
	if !strings.Contains(out.String(), "CODE-123") || !strings.Contains(out.String(), "https://example.test/device") {
		t.Fatal(out.String())
	}
}

func TestGoogleRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "new-access", "expires_in": 3600})
	}))
	defer srv.Close()
	oauth := &oauthClient{hc: srv.Client(), tokenURL: srv.URL, clientID: "client"}
	token, err := oauth.refresh(context.Background(), "refresh")
	if err != nil || token.AccessToken != "new-access" {
		t.Fatalf("%+v %v", token, err)
	}
}

func TestGoogleTokenCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DRAWCHI_CONFIG_DIR", dir)
	t.Setenv("DRAWCHI_GOOGLE_TOKEN", "")
	want := &googleToken{AccessToken: "cached", RefreshToken: "refresh", Expiry: time.Now().Add(time.Hour), ClientID: "client"}
	if err := saveGoogleToken(want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "google-token.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
	a := &app{}
	got, err := a.googleAccessToken(context.Background(), options{})
	if err != nil || got != "cached" {
		t.Fatalf("token %q, %v", got, err)
	}
}

type fakeDrive struct {
	kind  string
	files map[string][]byte
	revs  map[string]string
	next  int
}

func newFakeDrive() *fakeDrive {
	return &fakeDrive{files: map[string][]byte{}, revs: map[string]string{}}
}

func (f *fakeDrive) Kind() string {
	if f.kind != "" {
		return f.kind
	}
	return "gdrive"
}

func (f *fakeDrive) Read(_ context.Context, _ provider.Credentials, loc provider.Location) (provider.File, error) {
	data, ok := f.files[loc.Name]
	if !ok {
		return provider.File{}, provider.ErrNotFound
	}
	loc.Rev = f.revs[loc.Name]
	return provider.File{Data: append([]byte(nil), data...), Location: loc}, nil
}

func (f *fakeDrive) Write(_ context.Context, _ provider.Credentials, loc provider.Location, data []byte, baseRev string, force bool, _ string) (provider.WriteResult, error) {
	current, exists := f.revs[loc.Name]
	if !force {
		if baseRev == "" && exists || baseRev != "" && (!exists || current != baseRev) {
			return provider.WriteResult{}, &provider.ConflictError{RemoteRev: current}
		}
	}
	f.next++
	f.files[loc.Name] = append([]byte(nil), data...)
	f.revs[loc.Name] = fmt.Sprintf("v%d", f.next)
	loc.FileID = "id-" + loc.Name
	loc.Rev = f.revs[loc.Name]
	return provider.WriteResult{Location: loc}, nil
}

func (f *fakeDrive) List(_ context.Context, _ provider.Credentials, loc provider.Location) ([]provider.Entry, error) {
	entries := []provider.Entry{}
	for name, data := range f.files {
		entries = append(entries, provider.Entry{
			Name:     name,
			Location: provider.Location{Provider: f.Kind(), FolderID: loc.FolderID, FileID: "id-" + name, Name: name, Rev: f.revs[name]},
			Size:     int64(len(data)),
		})
	}
	return entries, nil
}

func (f *fakeDrive) History(context.Context, provider.Credentials, provider.Location, int) ([]provider.Revision, error) {
	return nil, nil
}

func (f *fakeDrive) ReadRevision(context.Context, provider.Credentials, provider.Location, string) ([]byte, error) {
	return nil, provider.ErrNotFound
}

func TestDriveSyncFlow(t *testing.T) {
	root := t.TempDir()
	remote := newFakeDrive()
	remote.files["a.excalidraw"] = []byte(`{"type":"excalidraw","elements":[1]}`)
	remote.revs["a.excalidraw"] = "v1"
	loc := provider.Location{Provider: "gdrive", FolderID: "folder"}
	var out, errOut bytes.Buffer
	a := &app{client: remote, out: &out, err: &errOut}

	if code, err := a.pull(context.Background(), provider.Credentials{}, loc, root, false); err != nil || code != 0 {
		t.Fatalf("pull: code %d, %v", code, err)
	}
	state, err := loadState(root, loc)
	if err != nil {
		t.Fatal(err)
	}
	if state.Provider != "gdrive" || state.FolderID != "folder" || state.Files["a.excalidraw"] != "v1" || state.Local["a.excalidraw"] == "" {
		t.Fatalf("%+v", state)
	}
	out.Reset()
	if code, err := a.status(context.Background(), provider.Credentials{}, loc, root, false); err != nil || code != 0 {
		t.Fatalf("status: code %d, %v", code, err)
	}
	if !strings.Contains(out.String(), "in sync") {
		t.Fatal(out.String())
	}

	// Local edit -> modified; remote edit too -> conflict.
	if err := os.WriteFile(filepath.Join(root, "a.excalidraw"), []byte(`{"type":"excalidraw","elements":[2]}`), 0644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	_, _ = a.status(context.Background(), provider.Credentials{}, loc, root, false)
	if !strings.Contains(out.String(), "local modified") {
		t.Fatal(out.String())
	}
	remote.files["a.excalidraw"] = []byte(`{"type":"excalidraw","elements":[3]}`)
	remote.revs["a.excalidraw"] = "v2"
	out.Reset()
	_, _ = a.status(context.Background(), provider.Credentials{}, loc, root, false)
	if !strings.Contains(out.String(), "conflict") {
		t.Fatal(out.String())
	}
	if code, _ := a.pull(context.Background(), provider.Credentials{}, loc, root, false); code != 3 {
		t.Fatalf("conflicting pull returned %d", code)
	}
	if code, err := a.pull(context.Background(), provider.Credentials{}, loc, root, true); err != nil || code != 0 {
		t.Fatalf("forced pull: code %d, %v", code, err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "a.excalidraw"))
	if string(data) != string(remote.files["a.excalidraw"]) {
		t.Fatal("forced pull did not take the remote version")
	}

	// A new local drawing is created remotely, then pushed again after an edit.
	if err := os.WriteFile(filepath.Join(root, "b.excalidraw"), []byte(`{"type":"excalidraw","elements":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if code, err := a.push(context.Background(), provider.Credentials{}, loc, root, []string{"b.excalidraw"}, false); err != nil || code != 0 {
		t.Fatalf("push new: code %d, %v", code, err)
	}
	if _, ok := remote.files["b.excalidraw"]; !ok {
		t.Fatal("new drawing was not created remotely")
	}
	if err := os.WriteFile(filepath.Join(root, "b.excalidraw"), []byte(`{"type":"excalidraw","elements":[4]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if code, err := a.push(context.Background(), provider.Credentials{}, loc, root, []string{"b.excalidraw"}, false); err != nil || code != 0 {
		t.Fatalf("push update: code %d, %v", code, err)
	}
	state, _ = loadState(root, loc)
	if state.Files["b.excalidraw"] == "" || state.Local["b.excalidraw"] == "" {
		t.Fatalf("%+v", state)
	}
}

func TestStateProviderMismatch(t *testing.T) {
	root := t.TempDir()
	loc := provider.Location{Provider: "gdrive", FolderID: "one"}
	if err := saveState(root, state{Provider: "gdrive", FolderID: "one", Files: map[string]string{}, Local: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := loadState(root, provider.Location{Provider: "gdrive", FolderID: "two"}); err == nil {
		t.Fatal("expected a folder mismatch")
	}
	if _, err := loadState(root, provider.Location{Provider: "github", Owner: "a", Repo: "b", Branch: "main", Path: "diagrams"}); err == nil {
		t.Fatal("expected a provider mismatch")
	}
	if _, err := loadState(root, loc); err != nil {
		t.Fatal(err)
	}
}

func TestNewRemoteLocation(t *testing.T) {
	gh := newRemoteLocation(provider.Location{Provider: "github", Path: "diagrams"}, "a.excalidraw")
	if gh.Path != "diagrams/a.excalidraw" {
		t.Fatal(gh.Path)
	}
	drive := newRemoteLocation(provider.Location{Provider: "gdrive", FolderID: "folder"}, "a.excalidraw")
	if drive.FolderID != "folder" || drive.Name != "a.excalidraw" || drive.FileID != "" {
		t.Fatalf("%+v", drive)
	}
}

func TestRunDriveCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/about"):
			_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{"emailAddress": "a@example.com", "displayName": "A"}})
		case strings.HasPrefix(r.URL.Path, "/files"):
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	a := &app{gdrive: gdrive.New(srv.URL, srv.URL, httpclient.NewWithHTTP(srv.Client())), out: &out, err: &errOut}
	if code := a.runDrive(context.Background(), options{token: "token", folder: "folder"}, "check", nil); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "a@example.com") || !strings.Contains(out.String(), "folder") {
		t.Fatal(out.String())
	}
}

func TestLocalNameForRemote(t *testing.T) {
	if name, encrypted := localNameForRemote("a.excalidraw"); name != "a.excalidraw" || encrypted {
		t.Fatal(name, encrypted)
	}
	if name, encrypted := localNameForRemote("a.excalidraw.enc"); name != "a.excalidraw" || !encrypted {
		t.Fatal(name, encrypted)
	}
	if _, err := remoteFileName("../a.excalidraw"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
	if _, err := remoteFileName("a.excalidraw.enc"); err != nil {
		t.Fatal(err)
	}
}

func TestEncryptedDriveSync(t *testing.T) {
	const passphrase = "correct horse battery"
	root := t.TempDir()
	remote := newFakeDrive()
	sealed, err := vault.SealWithPassphrase(passphrase, []byte(`{"type":"excalidraw","elements":[1]}`))
	if err != nil {
		t.Fatal(err)
	}
	remote.files["secret.excalidraw.enc"] = sealed
	remote.revs["secret.excalidraw.enc"] = "v1"
	loc := provider.Location{Provider: "gdrive", FolderID: "folder"}
	var out, errOut bytes.Buffer
	a := &app{client: remote, out: &out, err: &errOut, passphrase: passphrase}

	if code, err := a.pull(context.Background(), provider.Credentials{}, loc, root, false); err != nil || code != 0 {
		t.Fatalf("pull: code %d, %v", code, err)
	}
	local, err := os.ReadFile(filepath.Join(root, "secret.excalidraw"))
	if err != nil || string(local) != `{"type":"excalidraw","elements":[1]}` {
		t.Fatalf("%s %v", local, err)
	}
	state, err := loadState(root, loc)
	if err != nil {
		t.Fatal(err)
	}
	if state.Names["secret.excalidraw"] != "secret.excalidraw.enc" || state.Files["secret.excalidraw"] != "v1" {
		t.Fatalf("%+v", state)
	}
	out.Reset()
	if code, err := a.status(context.Background(), provider.Credentials{}, loc, root, false); err != nil || code != 0 {
		t.Fatalf("status: code %d, %v", code, err)
	}
	if !strings.Contains(out.String(), "in sync") {
		t.Fatal(out.String())
	}

	if err := os.WriteFile(filepath.Join(root, "secret.excalidraw"), []byte(`{"type":"excalidraw","elements":[2]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if code, err := a.push(context.Background(), provider.Credentials{}, loc, root, nil, false); err != nil || code != 0 {
		t.Fatalf("push: code %d, %v", code, err)
	}
	plain, err := vault.OpenWithPassphrase(passphrase, remote.files["secret.excalidraw.enc"])
	if err != nil || string(plain) != `{"type":"excalidraw","elements":[2]}` {
		t.Fatalf("%s %v", plain, err)
	}

	// A wrong passphrase fails to decrypt on pull.
	a.passphrase = "wrong passphrase"
	if code, _ := a.pull(context.Background(), provider.Credentials{}, loc, t.TempDir(), false); code == 0 {
		t.Fatal("expected a decryption failure")
	}
}

func TestEncryptedGithubSync(t *testing.T) {
	const passphrase = "correct horse battery"
	root := t.TempDir()
	remote := newFakeDrive()
	remote.kind = "github"
	sealed, err := vault.SealWithPassphrase(passphrase, []byte(`{"type":"excalidraw","elements":[1]}`))
	if err != nil {
		t.Fatal(err)
	}
	remote.files["secret.excalidraw.enc"] = sealed
	remote.revs["secret.excalidraw.enc"] = "sha-enc"
	loc := provider.Location{Provider: "github", Owner: "acme", Repo: "diagrams", Branch: "main", Path: "diagrams"}
	var out, errOut bytes.Buffer
	a := &app{client: remote, out: &out, err: &errOut, passphrase: passphrase}
	if code, err := a.pull(context.Background(), provider.Credentials{}, loc, root, false); err != nil || code != 0 {
		t.Fatalf("pull: code %d, %v", code, err)
	}
	state, _ := loadState(root, loc)
	if state.Names["secret.excalidraw"] != "secret.excalidraw.enc" {
		t.Fatalf("%+v", state)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.excalidraw"), []byte(`{"type":"excalidraw","elements":[2]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if code, err := a.push(context.Background(), provider.Credentials{}, loc, root, nil, false); err != nil || code != 0 {
		t.Fatalf("push: code %d, %v", code, err)
	}
	plain, err := vault.OpenWithPassphrase(passphrase, remote.files["secret.excalidraw.enc"])
	if err != nil || string(plain) != `{"type":"excalidraw","elements":[2]}` {
		t.Fatalf("%s %v", plain, err)
	}
}

func TestPushEncryptFlag(t *testing.T) {
	const passphrase = "correct horse battery"
	root := t.TempDir()
	remote := newFakeDrive()
	loc := provider.Location{Provider: "gdrive", FolderID: "folder"}
	var out, errOut bytes.Buffer
	a := &app{client: remote, out: &out, err: &errOut, passphrase: passphrase, encrypt: true}
	if err := os.WriteFile(filepath.Join(root, "a.excalidraw"), []byte(`{"type":"excalidraw","elements":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if code, err := a.push(context.Background(), provider.Credentials{}, loc, root, nil, false); err != nil || code != 0 {
		t.Fatalf("push: code %d, %v", code, err)
	}
	if _, ok := remote.files["a.excalidraw.enc"]; !ok {
		t.Fatalf("remote files: %v", remote.files)
	}
	if _, ok := remote.files["a.excalidraw"]; ok {
		t.Fatal("plaintext remote file should not exist")
	}
	state, _ := loadState(root, loc)
	if state.Names["a.excalidraw"] != "a.excalidraw.enc" {
		t.Fatalf("%+v", state)
	}
	plain, err := vault.OpenWithPassphrase(passphrase, remote.files["a.excalidraw.enc"])
	if err != nil || string(plain) != `{"type":"excalidraw","elements":[]}` {
		t.Fatalf("%s %v", plain, err)
	}
}
