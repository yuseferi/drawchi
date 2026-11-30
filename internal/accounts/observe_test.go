package accounts

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/yuseferi/drawvault/internal/provider"
	"github.com/yuseferi/drawvault/internal/session"
)

type aboutFake struct{ email string }

func (f aboutFake) About(context.Context, string) (string, string, string, error) {
	return f.email, "", "", nil
}

func TestStaleTokenFailureDoesNotInvalidateNewToken(t *testing.T) {
	s := New(session.NewMemoryStore(), nil, nil)
	a, err := s.upsert("github", "alice", "", "", "old-token", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.upsert("github", "alice", "", "", "new-token", time.Time{}); err != nil {
		t.Fatal(err)
	}
	s.ObserveToken(a.ID, "github", "old-token", provider.ErrAuthRequired)
	if c, _, err := s.Credentials(context.Background(), a.ID, "github"); err != nil || c.Token != "new-token" {
		t.Fatalf("late failure of the old token invalidated the new one: %v", err)
	}
	s.ObserveToken(a.ID, "github", "new-token", provider.ErrAuthRequired)
	if _, _, err := s.Credentials(context.Background(), a.ID, "github"); err == nil {
		t.Fatal("current token failure should invalidate the account")
	}
}

func TestDriveAuthFailureDropsToken(t *testing.T) {
	s := New(session.NewMemoryStore(), nil, aboutFake{"me@example.com"})
	a, err := s.SetGoogleToken(context.Background(), "tok", 3600)
	if err != nil || a.Status != "ok" {
		t.Fatal(a, err)
	}
	s.ObserveToken(a.ID, "gdrive", "tok", provider.ErrAuthRequired)
	list, _ := s.List(context.Background())
	if list[0].Status != "needs_auth" {
		t.Fatalf("status after 401 = %s", list[0].Status)
	}
}

func TestGoogleTokenForWrongAccountIsRejected(t *testing.T) {
	s := New(session.NewMemoryStore(), nil, aboutFake{"bob@example.com"})
	if _, err := s.SetGoogleToken(context.Background(), "tok", 3600, "alice@example.com"); err == nil {
		t.Fatal("wrong account accepted")
	}
	if list, _ := s.List(context.Background()); len(list) != 0 {
		t.Fatalf("wrong account was stored: %+v", list)
	}
}

// Simulates a crash after the vault verifier was written but before tokens were encrypted.
func TestInterruptedVaultEnableHeals(t *testing.T) {
	kv := session.NewMemoryStore()
	s := New(kv, nil, nil)
	a, err := s.upsert("github", "alice", "", "", "ghp_plain", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Vault.Enable("correct horse battery"); err != nil { // verifier only
		t.Fatal(err)
	}
	if c, _, err := s.Credentials(context.Background(), a.ID, "github"); err != nil || c.Token != "ghp_plain" {
		t.Fatalf("plain leftover token unreadable: %v", err)
	}
	if _, err = s.LockVault(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UnlockVault("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	raw, _ := kv.Get(Key)
	if strings.Contains(raw, "ghp_plain") {
		t.Fatal("token still stored in plain text after unlock")
	}
	if c, _, err := s.Credentials(context.Background(), a.ID, "github"); err != nil || c.Token != "ghp_plain" {
		t.Fatalf("resealed token unreadable: %v", err)
	}
}
