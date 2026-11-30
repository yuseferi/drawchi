package workspace

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/yuseferi/drawchi/internal/accounts"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

func TestBackupAccountsAndSettings(t *testing.T) {
	kv := session.NewMemoryStore()
	m := session.NewManager(kv, kv)
	a := accounts.New(kv, nil, nil)
	w := New(kv, m, a)
	_, _ = m.Create("one")
	b, err := w.ExportBackup(false, "v-test")
	if err != nil || b.Accounts != nil || b.AppVersion != "v-test" || len(b.Sessions) != 1 {
		t.Fatalf("%+v %v", b, err)
	}
	if b.Format != "drawchi-backup" {
		t.Fatal(b.Format)
	}
	legacy := b
	legacy.Format = "drawvault-backup"
	legacyRaw, _ := json.Marshal(legacy)
	if _, err := w.ImportBackup(string(legacyRaw), "merge"); err != nil {
		t.Fatal(err)
	}
	b.CreatedAt = "2099-01-01T00:00:00Z"
	b.Accounts = []accounts.BackupAccount{{ID: "gh", Provider: "github", Login: "Test", Token: "secret"}, {ID: "gd", Provider: "gdrive", Login: "a", Token: "never"}}
	b.Settings.DefaultLocation = &provider.Location{Provider: "github", AccountID: "gh"}
	raw, _ := json.Marshal(b)
	sum, err := w.ImportBackup(string(raw), "replace")
	if err != nil || sum.Accounts != 1 || sum.Updated != 1 {
		t.Fatalf("%+v %v", sum, err)
	}
	out, err := w.ExportBackup(true, "v")
	if err != nil || len(out.Accounts) != 1 || out.Accounts[0].Token != "secret" || out.Settings.DefaultLocation == nil {
		t.Fatalf("%+v %v", out, err)
	}
	b.Accounts = nil
	b.Settings.DefaultLocation.AccountID = "missing"
	raw, _ = json.Marshal(b)
	_, err = w.ImportBackup(string(raw), "merge")
	if err != nil {
		t.Fatal(err)
	}
	settings, _ := w.GetSettings()
	if settings.DefaultLocation != nil {
		t.Fatal(settings)
	}
	_, err = w.ImportBackup(`{"format":"no","version":2}`, "merge")
	if !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatal(err)
	}
}

func TestBackupLibrary(t *testing.T) {
	kv, blobs := session.NewMemoryStore(), session.NewMemoryStore()
	m := session.NewManager(kv, blobs)
	w := New(kv, m, accounts.New(kv, nil, nil))
	if err := m.SaveLibrary(`[{"id":"a","created":10,"elements":[]}]`); err != nil {
		t.Fatal(err)
	}
	b, err := w.ExportBackup(false, "test")
	if err != nil || b.LibraryJSON != `[{"id":"a","created":10,"elements":[]}]` {
		t.Fatalf("%+v %v", b, err)
	}
	if err = m.SaveLibrary(`[{"id":"a","created":20,"elements":[]},{"id":"b","created":1,"elements":[]}]`); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	if _, err = w.ImportBackup(string(raw), "merge"); err != nil {
		t.Fatal(err)
	}
	got, _ := m.GetLibrary()
	if got != `[{"id":"a","created":20,"elements":[]},{"id":"b","created":1,"elements":[]}]` {
		t.Fatal(got)
	}
	if _, err = w.ImportBackup(string(raw), "replace"); err != nil {
		t.Fatal(err)
	}
	got, _ = m.GetLibrary()
	if got != b.LibraryJSON {
		t.Fatal(got)
	}
	b.LibraryJSON = `[{"elements":null}]`
	raw, _ = json.Marshal(b)
	if _, err = w.ImportBackup(string(raw), "replace"); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatal(err)
	}
	got, _ = m.GetLibrary()
	if got == b.LibraryJSON {
		t.Fatal("invalid library persisted")
	}
	// Older version-1 backups did not contain the field.
	b.LibraryJSON = ""
	raw, _ = json.Marshal(b)
	if _, err = w.ImportBackup(string(raw), "replace"); err != nil {
		t.Fatal(err)
	}
	got, _ = m.GetLibrary()
	if got != "[]" {
		t.Fatal(got)
	}
}
