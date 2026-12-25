package workspace

import (
	"context"
	"errors"
	"testing"

	"github.com/yuseferi/drawchi/internal/accounts"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

type folderBackend struct {
	vaultFake
	gotName   string
	gotParent string
	gotToken  string
	err       error
}

func (f *folderBackend) CreateFolder(_ context.Context, cred provider.Credentials, name, parent string) (string, string, error) {
	f.gotName, f.gotParent, f.gotToken = name, parent, cred.Token
	if f.err != nil {
		return "", "", f.err
	}
	return "folder-id", "Created folder", nil
}

func TestCreateDriveFolder(t *testing.T) {
	ctx := context.Background()
	kv := session.NewMemoryStore()
	backend := &folderBackend{vaultFake: vaultFake{kind: "gdrive"}}
	store := accounts.New(kv, nil, backend)
	account, err := store.SetGoogleToken(ctx, "fake-access-token", 3600)
	if err != nil {
		t.Fatal(err)
	}
	w := New(kv, session.NewManager(kv, session.NewMemoryStore()), store, backend)
	folder, err := w.CreateDriveFolder(ctx, account.ID, "Diagrams", "parent-id")
	if err != nil || folder != (DriveFolder{ID: "folder-id", Name: "Created folder"}) {
		t.Fatalf("folder=%+v err=%v", folder, err)
	}
	if backend.gotName != "Diagrams" || backend.gotParent != "parent-id" || backend.gotToken != "fake-access-token" {
		t.Fatalf("backend args: name=%q parent=%q token=%q", backend.gotName, backend.gotParent, backend.gotToken)
	}
	backend.err = provider.ErrAuthRequired
	if _, err = w.CreateDriveFolder(ctx, account.ID, "Diagrams", "root"); !errors.Is(err, provider.ErrAuthRequired) {
		t.Fatalf("expected provider error, got %v", err)
	}
	if _, err = w.CreateDriveFolder(ctx, "missing", "Diagrams", "root"); !errors.Is(err, provider.ErrAuthRequired) {
		t.Fatalf("expected missing account error, got %v", err)
	}
}

func TestCreateDriveFolderUnsupportedBackend(t *testing.T) {
	ctx := context.Background()
	kv := session.NewMemoryStore()
	backend := &vaultFake{kind: "gdrive"}
	store := accounts.New(kv, nil, backend)
	account, err := store.SetGoogleToken(ctx, "fake-access-token", 3600)
	if err != nil {
		t.Fatal(err)
	}
	w := New(kv, session.NewManager(kv, session.NewMemoryStore()), store, backend)
	if _, err := w.CreateDriveFolder(ctx, account.ID, "Diagrams", "root"); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatalf("expected unsupported-backend error, got %v", err)
	}
}

func TestResolveConflictRejectsInvalidRequests(t *testing.T) {
	w, _, s := setup(t)
	ctx := context.Background()
	for _, tt := range []struct {
		name, id, choice string
		want             error
	}{
		{"unknown choice", s.ID, "discard", provider.ErrInvalidInput},
		{"missing session", "missing-session", "keepMine", provider.ErrNotFound},
		{"session not conflicted", s.ID, "takeTheirs", provider.ErrInvalidInput},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := w.ResolveConflict(ctx, tt.id, tt.choice); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSyncBrowserAndInvalidModes(t *testing.T) {
	w, _, s := setup(t)
	ctx := context.Background()
	if _, err := w.Sync(ctx, s.ID, "delete"); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatalf("invalid mode: %v", err)
	}
	if _, err := w.Sync(ctx, "missing-session", "push"); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("missing session: %v", err)
	}
	meta, err := w.SetLocation(s.ID, provider.Location{Provider: "browser"})
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"push", "pull"} {
		result, err := w.Sync(ctx, s.ID, mode)
		if err != nil || result.Meta.ID != meta.ID || result.Meta.Location.Provider != "browser" {
			t.Fatalf("%s: result=%+v error=%v", mode, result, err)
		}
	}
}
