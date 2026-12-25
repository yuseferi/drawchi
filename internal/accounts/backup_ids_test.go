package accounts

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

type failingAccountRead struct{ *session.MemoryStore }

func (f failingAccountRead) Get(string) (string, error) {
	return "", errors.New("storage unavailable")
}

func TestIDsReturnsPersistedProvidersWithoutResolving(t *testing.T) {
	kv := session.NewMemoryStore()
	githubCalls := 0
	github := profileFunc(func(context.Context, string) (string, string, string, error) {
		githubCalls++
		return "alice", "Alice", "", nil
	})
	store := New(kv, github, nil)
	githubAccount, err := store.ConnectGithub(context.Background(), "fake-token")
	if err != nil {
		t.Fatal(err)
	}
	count, _, err := store.ImportBackup([]BackupAccount{{ID: "second", Provider: "github", Login: "bob", Token: "fake-backup-token"}}, "2024-01-01T00:00:00Z")
	if err != nil || count != 1 {
		t.Fatalf("import: count=%d err=%v", count, err)
	}
	beforeCalls := githubCalls
	ids, err := store.IDs()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{githubAccount.ID: "github", "second": "github"}
	if !reflect.DeepEqual(ids, want) || githubCalls != beforeCalls {
		t.Fatalf("ids=%v calls=%d, want %v and %d calls", ids, githubCalls, want, beforeCalls)
	}
}

func TestIDsReportsStorageErrors(t *testing.T) {
	for _, kv := range []session.KV{failingAccountRead{session.NewMemoryStore()}, func() session.KV {
		store := session.NewMemoryStore()
		if err := store.Set(Key, "invalid json"); err != nil {
			t.Fatal(err)
		}
		return store
	}()} {
		if _, err := New(kv, nil, nil).IDs(); err == nil {
			t.Fatal("expected persisted-account read error")
		}
	}
}

func TestConnectGithubValidatesProfileAndToken(t *testing.T) {
	ctx := context.Background()
	store := New(session.NewMemoryStore(), nil, nil)
	if _, err := store.ConnectGithub(ctx, "  "); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatalf("empty token: %v", err)
	}
	if _, err := store.ConnectGithub(ctx, "token"); !errors.Is(err, provider.ErrAuthRequired) {
		t.Fatalf("missing provider: %v", err)
	}
	lookupErr := errors.New("offline")
	store = New(session.NewMemoryStore(), profileFunc(func(context.Context, string) (string, string, string, error) {
		return "", "", "", lookupErr
	}), nil)
	if _, err := store.ConnectGithub(ctx, "token"); !errors.Is(err, lookupErr) {
		t.Fatalf("profile error: %v", err)
	}
	store = New(session.NewMemoryStore(), profileFunc(func(context.Context, string) (string, string, string, error) {
		return " ", "Name", "", nil
	}), nil)
	if _, err := store.ConnectGithub(ctx, "token"); err == nil {
		t.Fatal("expected empty profile login to be rejected")
	}
}

func TestImportGithubDoesNotDuplicateMigratedCredential(t *testing.T) {
	store := New(session.NewMemoryStore(), nil, nil)
	first, err := store.ImportGithub("fake-token")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.ImportGithub("fake-token")
	if err != nil {
		t.Fatal(err)
	}
	ids, err := store.IDs()
	if err != nil || first.ID != second.ID || len(ids) != 1 {
		t.Fatalf("first=%v second=%v ids=%v error=%v", first.ID, second.ID, ids, err)
	}
}
