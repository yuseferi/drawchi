package workspace

import (
	"context"
	"errors"
	"path"
	"strings"
	"testing"

	"github.com/yuseferi/drawvault/internal/accounts"
	"github.com/yuseferi/drawvault/internal/provider"
	"github.com/yuseferi/drawvault/internal/session"
)

type vaultFake struct {
	fake
	kind string
}

func (f *vaultFake) History(context.Context, provider.Credentials, provider.Location, int) ([]provider.Revision, error) {
	return []provider.Revision{{ID: "old"}}, nil
}
func (f *vaultFake) ReadRevision(context.Context, provider.Credentials, provider.Location, string) ([]byte, error) {
	return f.data, nil
}

func (f *vaultFake) Kind() string { return f.kind }
func (f *vaultFake) About(context.Context, string) (string, string, string, error) {
	return "a@example.org", "Alice", "", nil
}
func (f *vaultFake) Write(ctx context.Context, c provider.Credentials, l provider.Location, b []byte, rev string, force bool, msg string) (provider.WriteResult, error) {
	if f.kind == "gdrive" && l.FileID == "" {
		l.FileID = "file-1"
	}
	return f.fake.Write(ctx, c, l, b, rev, force, msg)
}
func (f *vaultFake) List(_ context.Context, _ provider.Credentials, _ provider.Location) ([]provider.Entry, error) {
	if f.rev == 0 {
		return nil, nil
	}
	name := f.loc.Name
	if name == "" {
		name = path.Base(f.loc.Path)
	}
	loc := f.loc
	loc.Encrypted = false
	return []provider.Entry{{Name: name, Location: loc}}, nil
}

func TestEncryptedSyncAndImport(t *testing.T) {
	for _, kind := range []string{"github", "gdrive"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			kv := session.NewMemoryStore()
			f := &vaultFake{kind: kind}
			a := accounts.New(kv, f, f)
			m := session.NewManager(kv, session.NewMemoryStore())
			w := New(kv, m, a, f)
			var acct accounts.Account
			var err error
			if kind == "github" {
				acct, err = a.ConnectGithub(ctx, "token")
			} else {
				acct, err = a.SetGoogleToken(ctx, "token", 3600)
			}
			if err != nil {
				t.Fatal(err)
			}
			s, err := m.Create("Hello")
			if err != nil {
				t.Fatal(err)
			}
			loc := provider.Location{Provider: kind, AccountID: acct.ID, Owner: "alice", Repo: "draw", Path: "/", FolderID: "root", Encrypted: true}
			if _, err = w.SetLocation(s.ID, loc); !errors.Is(err, provider.ErrLocked) {
				t.Fatal(err)
			}
			if _, err = w.EnableVault("correct horse battery"); err != nil {
				t.Fatal(err)
			}
			meta, err := w.SetLocation(s.ID, loc)
			if err != nil || !strings.HasPrefix(meta.Location.Label, "🔒 ") {
				t.Fatal(meta, err)
			}
			if kind == "github" && meta.Location.Path != "hello.excalidraw.enc" || kind == "gdrive" && meta.Location.Name != "hello.excalidraw.enc" {
				t.Fatal(meta.Location)
			}
			if _, err = m.SetTags(s.ID, []string{"Secret Tag"}); err != nil {
				t.Fatal(err)
			}
			if _, err = w.Sync(ctx, s.ID, "push"); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(f.data), "drawvault-encrypted") || strings.Contains(string(f.data), "Secret Tag") || strings.Contains(string(f.data), "excalidraw\"") {
				t.Fatal(string(f.data))
			}
			if _, err = w.DisableVault("correct horse battery"); !errors.Is(err, provider.ErrInvalidInput) {
				t.Fatal(err)
			}
			if _, err = w.WritePreview(ctx, s.ID, "svg", ""); !errors.Is(err, provider.ErrInvalidInput) {
				t.Fatal(err)
			}
			if _, err = m.SetTags(s.ID, []string{"Other"}); err != nil {
				t.Fatal(err)
			}
			if _, err = w.Sync(ctx, s.ID, "pull"); err != nil {
				t.Fatal(err)
			}
			got, err := m.Load(s.ID)
			if err != nil || len(got.Tags) != 1 || got.Tags[0] != "Secret Tag" {
				t.Fatal(got, err)
			}
			revision, err := w.LoadRevision(ctx, s.ID, "old")
			if err != nil || len(revision.Tags) != 1 || revision.Tags[0] != "Secret Tag" || strings.Contains(revision.SceneJSON, `"drawvault":`) {
				t.Fatal(revision, err)
			}
			if _, err = m.SetTags(s.ID, []string{"Other"}); err != nil {
				t.Fatal(err)
			}
			restored, err := w.RestoreRevision(ctx, s.ID, "old")
			if err != nil || restored.Tags[0] != "Secret Tag" {
				t.Fatal(restored, err)
			}
			entries, err := w.ListRemote(ctx, loc)
			if err != nil || len(entries) != 1 || !entries[0].Location.Encrypted {
				t.Fatal(entries, err)
			}
			if err = m.Delete(s.ID); err != nil {
				t.Fatal(err)
			}
			imported, err := w.ImportRemote(ctx, entries[0].Location)
			if err != nil || !imported.Location.Encrypted || imported.Tags[0] != "Secret Tag" {
				t.Fatal(imported, err)
			}
			if _, err = w.LockVault(); err != nil {
				t.Fatal(err)
			}
			if _, err = w.Sync(ctx, imported.ID, "pull"); !errors.Is(err, provider.ErrLocked) {
				t.Fatal(err)
			}
		})
	}
}
