package accounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuseferi/drawvault/internal/provider"
	"github.com/yuseferi/drawvault/internal/session"
)

type profiles struct{}

func (profiles) User(context.Context, string) (string, string, string, error) {
	return "alice", "Alice", "", nil
}
func (profiles) About(context.Context, string) (string, string, string, error) {
	return "alice@example.com", "Alice", "", nil
}
func TestCredentialsAndExpiry(t *testing.T) {
	kv := session.NewMemoryStore()
	s := New(kv, profiles{}, profiles{})
	ctx := context.Background()
	gh, e := s.ConnectGithub(ctx, "secret")
	if e != nil || gh.Status != "ok" {
		t.Fatal(gh, e)
	}
	s.Observe(gh.ID, "github", provider.ErrAuthRequired)
	if _, _, e = s.Credentials(ctx, gh.ID, "github"); !errors.Is(e, provider.ErrAuthRequired) {
		t.Fatal(e)
	}
	gh2, e := s.ConnectGithub(ctx, "new-secret")
	if e != nil || gh.ID != gh2.ID || gh2.Status != "ok" {
		t.Fatal(gh2, e)
	}
	d, e := s.SetGoogleToken(ctx, "ephemeral-secret", 3600)
	if e != nil || d.Status != "ok" {
		t.Fatal(d, e)
	}
	raw, _ := kv.Get(Key)
	if strings.Contains(raw, "ephemeral-secret") {
		t.Fatal("drive token persisted")
	}
	s.tokens[d.ID] = googleToken{"expired", time.Now().Add(-time.Second)}
	if _, _, e = s.Credentials(ctx, d.ID, "gdrive"); !errors.Is(e, provider.ErrAuthRequired) {
		t.Fatal(e)
	}
	reloaded := New(kv, profiles{}, profiles{})
	all, e := reloaded.List(ctx)
	if e != nil || len(all) != 2 || all[1].Status != "needs_auth" {
		t.Fatal(all, e)
	}
	if e = s.Disconnect(gh.ID); e != nil {
		t.Fatal(e)
	}
}
