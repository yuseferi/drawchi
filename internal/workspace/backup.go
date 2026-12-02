package workspace

import (
	"encoding/json"
	"time"

	"github.com/yuseferi/drawchi/internal/accounts"
	"github.com/yuseferi/drawchi/internal/session"
)

type Backup struct {
	Format      string                   `json:"format"`
	Version     int                      `json:"version"`
	CreatedAt   string                   `json:"createdAt"`
	AppVersion  string                   `json:"appVersion"`
	Settings    Settings                 `json:"settings"`
	Sessions    []session.BackupSession  `json:"sessions"`
	Accounts    []accounts.BackupAccount `json:"accounts"`
	LibraryJSON string                   `json:"libraryJSON"`
}

func (w *Workspace) ExportBackup(includeAccounts bool, version string) (Backup, error) {
	// Take a consistent snapshot: no sync, location change or vault transition can
	// interleave with the session/account reads below.
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	b := Backup{Format: "drawchi-backup", Version: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), AppVersion: version}
	var err error
	b.Settings, err = w.GetSettings()
	if err != nil {
		return Backup{}, err
	}
	b.Sessions, err = w.Sessions.ExportSessions()
	if err != nil {
		return Backup{}, err
	}
	b.LibraryJSON, err = w.Sessions.GetLibrary()
	if err != nil {
		return Backup{}, err
	}
	if includeAccounts {
		b.Accounts, err = w.Accounts.ExportBackup()
		if err != nil {
			return Backup{}, err
		}
	}
	return b, nil
}

func (w *Workspace) ImportBackup(raw, mode string) (session.ImportSummary, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	if mode != "merge" && mode != "replace" {
		return session.ImportSummary{}, invalid("invalid import mode")
	}
	var b Backup
	if err := json.Unmarshal([]byte(raw), &b); err != nil || (b.Format != "drawchi-backup" && b.Format != "drawvault-backup") || b.Version != 1 {
		return session.ImportSummary{}, invalid("invalid backup format or version")
	}
	if _, err := time.Parse(time.RFC3339Nano, b.CreatedAt); err != nil {
		return session.ImportSummary{}, invalid("invalid backup timestamp")
	}
	if b.Settings.PreviewFormat != "none" && b.Settings.PreviewFormat != "svg" && b.Settings.PreviewFormat != "png" {
		return session.ImportSummary{}, invalid("invalid backup settings")
	}
	// Backups created before the shape library existed have no library field.
	if b.LibraryJSON == "" {
		b.LibraryJSON = "[]"
	}
	if err := session.ValidateLibrary(b.LibraryJSON); err != nil {
		return session.ImportSummary{}, err
	}
	count, aliases, err := w.Accounts.ImportBackup(b.Accounts, b.CreatedAt)
	if err != nil {
		return session.ImportSummary{}, err
	}
	for i := range b.Sessions {
		if id := aliases[b.Sessions[i].Meta.Location.AccountID]; id != "" && b.Sessions[i].Meta.Location.Provider == "github" {
			b.Sessions[i].Meta.Location.AccountID = id
		}
	}
	ids, err := w.Accounts.IDs()
	if err != nil {
		return session.ImportSummary{}, err
	}
	if l := b.Settings.DefaultLocation; l != nil && l.Provider != "browser" {
		if id := aliases[l.AccountID]; id != "" && l.Provider == "github" {
			l.AccountID = id
		}
		if ids[l.AccountID] != l.Provider {
			b.Settings.DefaultLocation = nil
		}
	}
	summary, err := w.Sessions.ImportSessions(b.Sessions, mode == "replace")
	if err != nil {
		return summary, err
	}
	summary.Accounts = count
	if err = w.Sessions.ImportLibrary(b.LibraryJSON, mode == "replace"); err != nil {
		return summary, err
	}
	_, err = w.SetSettings(b.Settings)
	return summary, err
}
