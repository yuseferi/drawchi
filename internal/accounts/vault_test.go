package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yuseferi/drawvault/internal/provider"
	"github.com/yuseferi/drawvault/internal/session"
)

func TestVaultTokens(t *testing.T) {
	ctx := context.Background()
	kv := session.NewMemoryStore()
	s := New(kv, profiles{}, profiles{})
	a, err := s.ConnectGithub(ctx, "super-secret-token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.EnableVault("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	raw, _ := kv.Get(Key)
	if strings.Contains(raw, "super-secret-token") || !strings.Contains(raw, "drawvault-encrypted") {
		t.Fatal(raw)
	}
	b, err := s.ExportBackup()
	if err != nil || b[0].Token != "super-secret-token" {
		t.Fatal(b, err)
	}
	if _, err = s.LockVault(); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx)
	if err != nil || list[0].Status != "locked" {
		t.Fatal(list, err)
	}
	if _, _, err = s.Credentials(ctx, a.ID, "github"); !errors.Is(err, provider.ErrLocked) {
		t.Fatal(err)
	}
	if _, err = s.ConnectGithub(ctx, "new-token"); !errors.Is(err, provider.ErrLocked) {
		t.Fatal(err)
	}
	if _, err = s.ExportBackup(); !errors.Is(err, provider.ErrLocked) {
		t.Fatal(err)
	}
	if _, err = s.UnlockVault("not the password"); !errors.Is(err, provider.ErrBadPassphrase) {
		t.Fatal(err)
	}
	if _, err = s.UnlockVault("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	cred, _, err := s.Credentials(ctx, a.ID, "github")
	if err != nil || cred.Token != "super-secret-token" {
		t.Fatal(cred, err)
	}
	if _, err = s.ConnectGithub(ctx, "new-token"); err != nil {
		t.Fatal(err)
	}
	raw, _ = kv.Get(Key)
	if strings.Contains(raw, "new-token") {
		t.Fatal(raw)
	}
	if _, err = s.DisableVault("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	raw, _ = kv.Get(Key)
	if !strings.Contains(raw, "new-token") {
		t.Fatal(raw)
	}
}
