package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

type profileFunc func(context.Context, string) (string, string, string, error)

func (f profileFunc) User(ctx context.Context, token string) (string, string, string, error) {
	return f(ctx, token)
}

func TestCredentialErrorMessages(t *testing.T) {
	ctx := context.Background()
	gh := profileFunc(func(_ context.Context, token string) (string, string, string, error) {
		if token == "bad" {
			return "", "", "", fmt.Errorf("rejected: %w", provider.ErrAuthRequired)
		}
		return "alice", "Alice", "", nil
	})
	s := New(session.NewMemoryStore(), gh, profiles{})
	connected, err := s.ConnectGithub(ctx, "good")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := s.ImportGithub("bad")
	if err != nil {
		t.Fatal(err)
	}
	drive, err := s.SetGoogleToken(ctx, "token", 3600)
	if err != nil {
		t.Fatal(err)
	}
	s.Observe(connected.ID, "github", provider.ErrAuthRequired)
	s.tokens[drive.ID] = googleToken{"expired", time.Now().Add(-time.Second)}
	checks := []struct{ id, kind, message string }{
		{legacy.ID, "github", "GitHub account from your old settings needs a new token. Reconnect it in Storage settings."},
		{legacy.ID, "github", "GitHub account from your old settings needs a new token. Reconnect it in Storage settings."},
		{connected.ID, "github", "GitHub account alice needs a new token. Reconnect it in Storage settings."},
		{drive.ID, "gdrive", "Sign in to Google Drive (alice@example.com) again to continue."},
		{"removed", "github", "This drawing's storage account is no longer connected. Choose a new location or reconnect the account."},
		{connected.ID, "gdrive", "This drawing's storage account is no longer connected. Choose a new location or reconnect the account."},
	}
	for _, check := range checks {
		_, _, err := s.Credentials(ctx, check.id, check.kind)
		if !errors.Is(err, provider.ErrAuthRequired) || err.Error() != check.message {
			t.Errorf("credentials %s: got %v, want %q", check.id, err, check.message)
		}
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 3 || list[1].DisplayName != "GitHub (from previous settings)" || list[1].Status != "invalid" {
		t.Fatal(list, err)
	}
	if err := s.Disconnect(connected.ID); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.Credentials(ctx, connected.ID, "github")
	if !errors.Is(err, provider.ErrAuthRequired) || err.Error() != checks[4].message {
		t.Fatal(err)
	}
}

func TestConnectGithubMergesOnlyUnusableMigrations(t *testing.T) {
	ctx := context.Background()
	transient := errors.New("offline")
	gh := profileFunc(func(_ context.Context, token string) (string, string, string, error) {
		switch token {
		case "bad":
			return "", "", "", provider.ErrAuthRequired
		case "offline":
			return "", "", "", transient
		case "other":
			return "bob", "Bob", "", nil
		default:
			return "alice", "Alice", "", nil
		}
	})
	kv := session.NewMemoryStore()
	s := New(kv, gh, nil)
	bad, _ := s.ImportGithub("bad")
	empty, _ := s.ImportGithub("")
	offline, _ := s.ImportGithub("offline")
	other, _ := s.ImportGithub("other")
	var repointed [][2]string
	s.SetRepoint(func(from, to string) error {
		repointed = append(repointed, [2]string{from, to})
		return nil
	})
	connected, err := s.ConnectGithub(ctx, "new")
	if err != nil {
		t.Fatal(err)
	}
	if len(repointed) != 2 || repointed[0] != [2]string{bad.ID, connected.ID} || repointed[1] != [2]string{empty.ID, connected.ID} {
		t.Fatal(repointed)
	}
	raw, err := kv.Get(Key)
	if err != nil {
		t.Fatal(err)
	}
	var records []record
	if err := json.Unmarshal([]byte(raw), &records); err != nil || len(records) != 3 || records[0].ID != offline.ID || records[1].ID != other.ID || records[2].ID != connected.ID {
		t.Fatal(records, err)
	}
	// Remove the transient failure so credential resolution can proceed.
	gh = func(_ context.Context, token string) (string, string, string, error) {
		if token == "offline" {
			return "carol", "Carol", "", nil
		}
		return "bob", "Bob", "", nil
	}
	s.github = gh
	for _, old := range []string{bad.ID, empty.ID} {
		cred, canonical, err := s.Credentials(ctx, old, "github")
		if err != nil || canonical != connected.ID || cred.Token != "new" {
			t.Fatal(cred, canonical, err)
		}
	}
}

func TestConnectGithubMergeFailureCanRetry(t *testing.T) {
	ctx := context.Background()
	s := New(session.NewMemoryStore(), profileFunc(func(_ context.Context, token string) (string, string, string, error) {
		if token == "bad" {
			return "", "", "", provider.ErrAuthRequired
		}
		return "alice", "Alice", "", nil
	}), nil)
	legacy, err := s.ImportGithub("bad")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("reference migration failed")
	s.SetRepoint(func(_, _ string) error { return failure })
	if _, err = s.ConnectGithub(ctx, "new"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	var destination string
	s.SetRepoint(func(from, to string) error {
		if from != legacy.ID {
			t.Errorf("unexpected source %s", from)
		}
		destination = to
		return nil
	})
	connected, err := s.ConnectGithub(ctx, "new")
	if err != nil || destination != connected.ID {
		t.Fatal(connected, destination, err)
	}
	cred, canonical, err := s.Credentials(ctx, legacy.ID, "github")
	if err != nil || canonical != connected.ID || cred.Token != "new" {
		t.Fatal(cred, canonical, err)
	}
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
