package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuseferi/drawchi/internal/accounts"
	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/httpclient"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

type resolvingProfiles struct {
	calls     atomic.Int32
	err       error
	rejectOld bool
}

func (p *resolvingProfiles) User(_ context.Context, token string) (string, string, string, error) {
	p.calls.Add(1)
	if p.rejectOld && token == "old-token" {
		return "", "", "", provider.ErrAuthRequired
	}
	return "alice", "Alice Smith", "avatar", p.err
}

func migrationFixture(t *testing.T, duplicate bool) (*Workspace, *resolvingProfiles, string, string) {
	t.Helper()
	kv := session.NewMemoryStore()
	profiles := &resolvingProfiles{}
	blobs := session.NewMemoryStore()
	_ = blobs.Set("goexcali_session_legacy", session.DefaultScene)
	m := session.NewManager(kv, blobs)
	a := accounts.New(kv, profiles, nil)
	w := New(kv, m, a)
	var existing string
	if duplicate {
		acct, e := a.ConnectGithub(context.Background(), "new-token")
		if e != nil {
			t.Fatal(e)
		}
		existing = acct.ID
	}
	_ = kv.Set(session.ConfigKey, `{"token":"old-token","owner":"organization","repo":"repo","branch":"main","directory":"diagrams"}`)
	_ = kv.Set(session.IndexKey, `[{"id":"legacy","title":"Old","githubPath":"diagrams/a.excalidraw","githubSha":"sha","syncStatus":"synced"}]`)
	if err := w.Migrate(); err != nil {
		t.Fatal(err)
	}
	items, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	return w, profiles, items[0].Location.AccountID, existing
}

func TestMigratedAccountResolution(t *testing.T) {
	for _, viaList := range []bool{true, false} {
		t.Run(fmt.Sprintf("list=%v", viaList), func(t *testing.T) {
			w, p, id, _ := migrationFixture(t, false)
			raw, _ := w.kv.Get(accounts.Key)
			if !strings.Contains(raw, `"login":""`) || !strings.Contains(raw, `"needsResolution":true`) {
				t.Fatal(raw)
			}
			if p.calls.Load() != 0 {
				t.Fatal(p.calls.Load())
			}
			ctx := context.Background()
			if viaList {
				list, e := w.Accounts.List(ctx)
				if e != nil || len(list) != 1 || list[0].Login != "alice" || list[0].DisplayName != "Alice Smith" || list[0].AvatarURL != "avatar" {
					t.Fatal(list, e)
				}
			} else {
				c, canonical, e := w.Accounts.Credentials(ctx, id, "github")
				if e != nil || canonical != id || c.Token != "old-token" {
					t.Fatal(c, canonical, e)
				}
			}
			list, e := w.Accounts.List(ctx)
			if e != nil || list[0].Login != "alice" || p.calls.Load() != 1 {
				t.Fatal(list, e, p.calls.Load())
			}
			items, _ := w.Sessions.List()
			if items[0].Location.Owner != "organization" {
				t.Fatal(items)
			}
		})
	}
}

func TestMigratedAccountDedupeOnPush(t *testing.T) {
	w, p, migrated, existing := migrationFixture(t, true)
	ctx := context.Background()
	if migrated == existing {
		t.Fatal("migration incorrectly reused identity")
	}
	pstore := &fake{rev: 1, loc: provider.Location{Rev: "sha"}}
	w.providers["github"] = pstore
	result, err := w.Sync(ctx, "legacy", "push")
	if err != nil || result.Meta.Location.AccountID != existing || result.Meta.SyncStatus != "synced" {
		t.Fatal(result, err)
	}
	items, _ := w.Sessions.List()
	settings, e := w.GetSettings()
	if e != nil || items[0].Location.AccountID != existing || settings.DefaultLocation.AccountID != existing {
		t.Fatal(items, settings, e)
	}
	list, e := w.Accounts.List(ctx)
	if e != nil || len(list) != 1 || list[0].ID != existing || p.calls.Load() != 2 {
		t.Fatal(list, e, p.calls.Load())
	}
	cred, canonical, err := w.Accounts.Credentials(ctx, migrated, "github")
	if err != nil || canonical != existing || cred.Token != "new-token" {
		t.Fatal(cred, canonical, err)
	}
}

func TestMigratedAccountDedupeViaListAndConcurrentCalls(t *testing.T) {
	w, p, migrated, existing := migrationFixture(t, true)
	ctx := context.Background()
	var wg sync.WaitGroup
	errch := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			list, err := w.Accounts.List(ctx)
			if err != nil {
				errch <- err
				return
			}
			if len(list) != 1 || list[0].ID != existing {
				errch <- fmt.Errorf("unexpected accounts: %+v", list)
			}
		}()
	}
	wg.Wait()
	close(errch)
	for err := range errch {
		t.Error(err)
	}
	if p.calls.Load() != 2 {
		t.Fatal("profile lookup was not serialized", p.calls.Load())
	}
	items, _ := w.Sessions.List()
	settings, err := w.GetSettings()
	if err != nil || items[0].Location.AccountID != existing || settings.DefaultLocation.AccountID != existing {
		t.Fatal(items, settings, err)
	}
	cred, id, err := w.Accounts.Credentials(ctx, migrated, "github")
	if err != nil || id != existing || cred.Token != "new-token" {
		t.Fatal(cred, id, err)
	}
}

func TestMigratedAccountResolutionFailure(t *testing.T) {
	w, p, id, _ := migrationFixture(t, false)
	ctx := context.Background()
	p.err = provider.ErrAuthRequired
	list, err := w.Accounts.List(ctx)
	if err != nil || len(list) != 1 || list[0].Status != "invalid" || list[0].Login != "" || list[0].DisplayName != "GitHub (from previous settings)" {
		t.Fatal(list, err)
	}
	if _, _, err = w.Accounts.Credentials(ctx, id, "github"); !errors.Is(err, provider.ErrAuthRequired) {
		t.Fatal(err)
	}
	if p.calls.Load() != 1 {
		t.Fatal(p.calls.Load())
	}
}

func TestReconnectRejectedMigration(t *testing.T) {
	for _, existing := range []bool{false, true} {
		for _, preflight := range []bool{false, true} {
			t.Run(fmt.Sprintf("existing=%v/preflight=%v", existing, preflight), func(t *testing.T) {
				w, p, migrated, oldExisting := migrationFixture(t, existing)
				ctx := context.Background()
				p.err = provider.ErrAuthRequired
				w.providers["github"] = &fake{}
				if preflight {
					settings, err := w.GetSettings()
					if err != nil {
						t.Fatal(err)
					}
					_, err = w.ListRemote(ctx, *settings.DefaultLocation)
					if !errors.Is(err, provider.ErrAuthRequired) || err.Error() != "GitHub account from your old settings needs a new token. Reconnect it in Storage settings." {
						t.Fatal(err)
					}
				}
				// The refreshed token succeeds while the migrated token stays rejected.
				p.err = nil
				p.rejectOld = true
				connected, err := w.Accounts.ConnectGithub(ctx, "new-token")
				if err != nil {
					t.Fatal(err)
				}
				if existing && connected.ID != oldExisting {
					t.Fatalf("expected existing ID %s, got %s", oldExisting, connected.ID)
				}
				items, err := w.Sessions.List()
				if err != nil {
					t.Fatal(err)
				}
				settings, err := w.GetSettings()
				if err != nil || items[0].Location.AccountID != connected.ID || settings.DefaultLocation.AccountID != connected.ID {
					t.Fatal(items, settings, err)
				}
				cred, canonical, err := w.Accounts.Credentials(ctx, migrated, "github")
				if err != nil || canonical != connected.ID || cred.Token != "new-token" {
					t.Fatal(cred, canonical, err)
				}
				list, err := w.Accounts.List(ctx)
				if err != nil || len(list) != 1 || list[0].ID != connected.ID {
					t.Fatal(list, err)
				}
				if _, err = w.ListRemote(ctx, *settings.DefaultLocation); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestMigrationDedupesSameToken(t *testing.T) {
	w, p, id, existing := migrationFixture(t, false)
	ctx := context.Background()
	connected, err := w.Accounts.ConnectGithub(ctx, "old-token")
	if err != nil {
		t.Fatal(err)
	}
	if connected.ID == id || existing != "" {
		t.Fatal(connected, id)
	}
	list, err := w.Accounts.List(ctx)
	if err != nil || len(list) != 1 || list[0].ID != connected.ID || p.calls.Load() != 2 {
		t.Fatal(list, err, p.calls.Load())
	}
	items, _ := w.Sessions.List()
	settings, err := w.GetSettings()
	if err != nil || items[0].Location.AccountID != connected.ID || settings.DefaultLocation.AccountID != connected.ID {
		t.Fatal(items, settings, err)
	}
}

func TestResolutionOnExistingAccountCredentials(t *testing.T) {
	w, p, _, existing := migrationFixture(t, true)
	cred, id, err := w.Accounts.Credentials(context.Background(), existing, "github")
	if err != nil || id != existing || cred.Token != "new-token" || p.calls.Load() != 2 {
		t.Fatal(cred, id, err, p.calls.Load())
	}
	items, _ := w.Sessions.List()
	settings, err := w.GetSettings()
	if err != nil || items[0].Location.AccountID != existing || settings.DefaultLocation.AccountID != existing {
		t.Fatal(items, settings, err)
	}
}

func TestGithubCheckRejectedKeepsReport(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" {
			t.Errorf("unexpected: %s", r.URL)
			return
		}
		if n.Add(1) == 1 {
			fmt.Fprint(w, `{"login":"alice"}`)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"message":"bad credentials"}`)
	}))
	defer srv.Close()
	gh := github.New(srv.URL, httpclient.NewWithHTTP(srv.Client()))
	kv := session.NewMemoryStore()
	a := accounts.New(kv, gh, nil)
	ws := New(kv, session.NewManager(kv, session.NewMemoryStore()), a, gh)
	ctx := context.Background()
	acct, e := a.ConnectGithub(ctx, "token")
	if e != nil {
		t.Fatal(e)
	}
	report, e := ws.CheckGithubLocation(ctx, gh, acct.ID, "org", "repo", "")
	if e != nil || report.OK || !report.TokenRejected || report.Checks[0].Status != "fail" {
		t.Fatal(report, e)
	}
	envelope := ResultFrom(report, e)
	if !envelope.OK || envelope.Data == nil {
		t.Fatal(envelope)
	}
	all, e := a.List(ctx)
	if e != nil || all[0].Status != "invalid" {
		t.Fatal(all, e)
	}
}

type fake struct {
	data    []byte
	loc     provider.Location
	rev     int
	force   bool
	message string
	onRead  func() // test hook: runs during Read, simulating work that happens mid-request
	onWrite func() // test hook: runs during Write, simulating work that happens mid-request
	blobRev bool   // use Git blob SHAs as revisions, like the real GitHub provider
}

func (*fake) Kind() string { return "github" }
func (*fake) User(context.Context, string) (string, string, string, error) {
	return "alice", "Alice", "", nil
}
func (f *fake) Read(_ context.Context, _ provider.Credentials, l provider.Location) (provider.File, error) {
	if f.onRead != nil {
		f.onRead()
	}
	if f.rev == 0 {
		return provider.File{}, provider.ErrNotFound
	}
	return provider.File{Data: f.data, Location: f.loc}, nil
}
func (f *fake) Write(_ context.Context, _ provider.Credentials, l provider.Location, data []byte, base string, force bool, msg string) (provider.WriteResult, error) {
	if f.onWrite != nil {
		f.onWrite()
	}
	f.force = force
	f.message = msg
	if !force && ((f.rev > 0 && base != f.loc.Rev) || (f.rev == 0 && base != "")) {
		return provider.WriteResult{}, &provider.ConflictError{RemoteRev: f.loc.Rev}
	}
	f.rev++
	l.Rev = fmt.Sprint(f.rev)
	if f.blobRev {
		l.Rev = gitBlobSHA(data)
	}
	if l.Branch == "" {
		l.Branch = "main"
	}
	f.loc = l
	f.data = append([]byte(nil), data...)
	return provider.WriteResult{Location: l, CommitURL: "commit"}, nil
}
func (f *fake) List(_ context.Context, _ provider.Credentials, l provider.Location) ([]provider.Entry, error) {
	if f.rev == 0 {
		return nil, nil
	}
	return []provider.Entry{{Name: "hello.excalidraw", Location: f.loc}}, nil
}
func setup(t *testing.T) (*Workspace, *fake, session.Session) {
	t.Helper()
	kv := session.NewMemoryStore()
	m := session.NewManager(kv, session.NewMemoryStore())
	f := &fake{}
	a := accounts.New(kv, f, nil)
	acct, e := a.ConnectGithub(context.Background(), "secret")
	if e != nil {
		t.Fatal(e)
	}
	w := New(kv, m, a, f)
	s, e := m.Create("Hello")
	if e != nil {
		t.Fatal(e)
	}
	meta, e := w.SetLocation(s.ID, provider.Location{Provider: "github", AccountID: acct.ID, Owner: "alice", Repo: "repo", Path: "diagrams/"})
	if e != nil {
		t.Fatal(e)
	}
	s.Meta = meta
	return w, f, s
}
func TestMigration(t *testing.T) {
	kv := session.NewMemoryStore()
	kv.Set(session.ConfigKey, `{"token":"secret","owner":"alice","repo":"repo","branch":"main","directory":"diagrams"}`)
	kv.Set(session.IndexKey, `[{"id":"1","title":"Old","githubPath":"x.excalidraw","githubSha":"sha","tags":["tag"],"syncStatus":"synced"},{"id":"2","title":"Browser"}]`)
	m := session.NewManager(kv, session.NewMemoryStore())
	a := accounts.New(kv, nil, nil)
	w := New(kv, m, a)
	if e := w.Migrate(); e != nil {
		t.Fatal(e)
	}
	if e := w.Migrate(); e != nil {
		t.Fatal(e)
	}
	items, e := m.List()
	if e != nil || items[0].Location.AccountID == "" || items[0].Location.Rev != "sha" || items[0].Location.Path != "x.excalidraw" || items[1].Location.Provider != "browser" || items[0].Tags[0] != "tag" {
		t.Fatal(items, e)
	}
	settings, e := w.GetSettings()
	if e != nil || settings.DefaultLocation.Path != "diagrams" {
		t.Fatal(settings, e)
	}
	raw, _ := kv.Get(session.ConfigKey)
	if raw != "" {
		t.Fatal(raw)
	}
	rawAccounts, _ := kv.Get(accounts.Key)
	if !strings.Contains(rawAccounts, `"needsResolution":true`) {
		t.Fatal(rawAccounts)
	}
}

func TestMigrationWithoutConfig(t *testing.T) {
	kv := session.NewMemoryStore()
	_ = kv.Set(session.IndexKey, `[{"id":"old","githubPath":"x.excalidraw","githubSha":"abc"}]`)
	w := New(kv, session.NewManager(kv, session.NewMemoryStore()), accounts.New(kv, nil, nil))
	if err := w.Migrate(); err != nil {
		t.Fatal(err)
	}
	items, err := w.Sessions.List()
	if err != nil || items[0].Location.Provider != "github" || items[0].Location.AccountID != "" || items[0].Location.Rev != "abc" {
		t.Fatal(items, err)
	}
}
func TestLocation(t *testing.T) {
	w, _, s := setup(t)
	if s.Location.Label != "alice/repo › diagrams/hello.excalidraw" || s.GithubPath != s.Location.Path {
		t.Fatal(s)
	}
	_, e := w.SetLocation(s.ID, provider.Location{Provider: "github"})
	if !errors.Is(e, provider.ErrInvalidInput) {
		t.Fatal(e)
	}
	m, e := w.SetLocation(s.ID, provider.Location{Provider: "gdrive", AccountID: "g", FolderID: "root", FolderName: "root"})
	if e != nil || m.Location.Label != "My Drive › hello.excalidraw" {
		t.Fatal(m, e)
	}
	m, e = w.SetLocation(s.ID, provider.Location{Provider: "browser"})
	if e != nil || m.Location.Label != "This browser" || m.GithubPath != "" {
		t.Fatal(m, e)
	}
}
func TestPushConflictResolutions(t *testing.T) {
	for _, choice := range []string{"keepMine", "takeTheirs", "saveCopy"} {
		t.Run(choice, func(t *testing.T) {
			w, f, s := setup(t)
			ctx := context.Background()
			w.Sessions.SetTags(s.ID, []string{"Tag"})
			r, e := w.Sync(ctx, s.ID, "push")
			if e != nil || r.Meta.SyncStatus != "synced" || r.Meta.Location.Branch != "main" || !strings.Contains(string(f.data), `"drawchi"`) || f.message != "chore(diagram): update Hello via drawchi" {
				t.Fatal(r, e, string(f.data))
			}
			if _, e = w.Sessions.Save(s.ID, `{"type":"excalidraw","elements":[1]}`); e != nil {
				t.Fatal(e)
			}
			if _, e = w.Sync(ctx, s.ID, "push"); e != nil {
				t.Fatal(e)
			}
			f.rev++
			f.loc.Rev = fmt.Sprint(f.rev)
			f.data = []byte(`{"type":"excalidraw","elements":[2],"goexcali":{"tags":["Remote"]}}`)
			r, e = w.Sync(ctx, s.ID, "push")
			if e != nil || r.Conflict == nil || r.Meta.SyncStatus != "conflict" {
				t.Fatal(r, e)
			}
			out, e := w.ResolveConflict(ctx, s.ID, choice)
			if e != nil {
				t.Fatal(e)
			}
			loaded, _ := w.Sessions.Load(s.ID)
			if loaded.SyncStatus != "synced" {
				t.Fatal(loaded)
			}
			if choice == "keepMine" {
				if !f.force || !strings.Contains(loaded.SceneJSON, "[1]") {
					t.Fatal(loaded)
				}
			} else if !strings.Contains(loaded.SceneJSON, "[2]") || len(loaded.Tags) != 1 || loaded.Tags[0] != "Remote" {
				t.Fatal(loaded)
			}
			if choice == "saveCopy" && (out.Location.Provider != "browser" || !strings.Contains(out.SceneJSON, "[1]") || out.Title != "Hello (my copy)") {
				t.Fatal(out)
			}
		})
	}
}
func TestListImport(t *testing.T) {
	w, f, s := setup(t)
	ctx := context.Background()
	r, e := w.Sync(ctx, s.ID, "push")
	if e != nil {
		t.Fatal(e)
	}
	list, e := w.ListRemote(ctx, r.Meta.Location)
	if e != nil || len(list) != 1 || list[0].LinkedSessionID != s.ID {
		t.Fatal(list, e)
	}
	out, e := w.ImportRemote(ctx, r.Meta.Location)
	if e != nil || out.ID != s.ID {
		t.Fatal(out, e)
	}
	w.Sessions.Delete(s.ID)
	out, e = w.ImportRemote(ctx, f.loc)
	if e != nil || out.ID == s.ID || out.Title != "hello" {
		t.Fatal(out, e)
	}
	var doc map[string]any
	if e = json.Unmarshal(f.data, &doc); e != nil {
		t.Fatal(e)
	}
}

func TestLocationChangeWaitsForInFlightSync(t *testing.T) {
	w, f, s := setup(t)
	ctx := context.Background()
	if _, e := w.Sync(ctx, s.ID, "push"); e != nil {
		t.Fatal(e)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	f.onWrite = func() { close(entered); <-release }
	syncDone := make(chan error, 1)
	go func() { _, e := w.Sync(ctx, s.ID, "push"); syncDone <- e }()
	<-entered
	locDone := make(chan error, 1)
	go func() {
		_, e := w.SetLocation(s.ID, provider.Location{Provider: "github", AccountID: s.Location.AccountID, Owner: "alice", Repo: "repo", Branch: "main", Path: "diagrams/new.excalidraw"})
		locDone <- e
	}()
	select {
	case e := <-locDone:
		t.Fatalf("SetLocation completed while a sync was writing: %v", e)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if e := <-syncDone; e != nil {
		t.Fatal(e)
	}
	if e := <-locDone; e != nil {
		t.Fatal(e)
	}
	loaded, e := w.Sessions.Load(s.ID)
	if e != nil || loaded.Location.Path != "diagrams/new.excalidraw" || loaded.SyncStatus != "local" {
		t.Fatalf("location after serialized sync: %#v %v", loaded, e)
	}
}
