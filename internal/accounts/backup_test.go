package accounts

import (
	"testing"
	"time"

	"github.com/yuseferi/drawvault/internal/session"
)

func TestBackupTokensAndDedupe(t *testing.T) {
	kv := session.NewMemoryStore()
	s := New(kv, nil, nil)
	local, err := s.upsert("github", "Alice", "", "", "local", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.upsert("gdrive", "mail", "", "", "google-secret", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.ExportBackup()
	if err != nil || len(out) != 2 || out[1].Token != "" {
		t.Fatalf("%+v %v", out, err)
	}
	input := []BackupAccount{{ID: "other", Provider: "github", Login: "ALICE", Token: "backup"}, {ID: "g", Provider: "gdrive", Login: "mail", Token: "secret"}}
	count, aliases, err := s.ImportBackup(input, "2000-01-01T00:00:00Z")
	if err != nil || count != 1 || aliases["other"] != local.ID {
		t.Fatalf("%d %v %v", count, aliases, err)
	}
	out, _ = s.ExportBackup()
	if out[0].Token != "local" {
		t.Fatal(out)
	}
	_, _, err = s.ImportBackup(input, "2099-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	// Even a newer backup must not replace a working token: backup tokens are unverified.
	out, _ = s.ExportBackup()
	if out[0].Token != "local" || len(out) != 2 {
		t.Fatal(out)
	}
	// It may fill in an account whose token was rejected.
	s.invalid[local.ID] = true
	if _, _, err = s.ImportBackup(input, "2099-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if out, _ = s.ExportBackup(); out[0].Token != "backup" {
		t.Fatal(out)
	}
}
