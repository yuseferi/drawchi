package workspace

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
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

type BackupPreview struct {
	session.ImportSummary
	Token string `json:"token"`
	Empty bool   `json:"empty"`
}

func parseBackup(raw, mode string) (Backup, error) {
	if mode != "merge" && mode != "replace" {
		return Backup{}, invalid("invalid import mode")
	}
	var b Backup
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return Backup{}, invalid("invalid backup format or version")
	}
	sessions, ok := fields["sessions"]
	if !ok || len(sessions) == 0 || sessions[0] != '[' {
		return Backup{}, invalid("backup sessions must be an array")
	}
	if err := json.Unmarshal([]byte(raw), &b); err != nil || (b.Format != "drawchi-backup" && b.Format != "drawvault-backup") || b.Version != 1 {
		return Backup{}, invalid("invalid backup format or version")
	}
	if _, err := time.Parse(time.RFC3339Nano, b.CreatedAt); err != nil {
		return Backup{}, invalid("invalid backup timestamp")
	}
	if b.Settings.PreviewFormat != "none" && b.Settings.PreviewFormat != "svg" && b.Settings.PreviewFormat != "png" {
		return Backup{}, invalid("invalid backup settings")
	}
	// Backups created before the shape library existed have no library field.
	if b.LibraryJSON == "" {
		b.LibraryJSON = "[]"
	}
	if err := session.ValidateLibrary(b.LibraryJSON); err != nil {
		return Backup{}, err
	}
	return b, nil
}

func (w *Workspace) previewBackup(raw, mode string) (Backup, BackupPreview, error) {
	b, err := parseBackup(raw, mode)
	if err != nil {
		return Backup{}, BackupPreview{}, err
	}
	summary, fingerprint, err := w.Sessions.PreviewImport(b.Sessions, mode == "replace")
	if err != nil {
		return Backup{}, BackupPreview{}, err
	}
	token := fmt.Sprintf("%x", sha256.Sum256([]byte(raw+"\x00"+mode+"\x00"+fingerprint)))
	return b, BackupPreview{ImportSummary: summary, Token: token, Empty: len(b.Sessions) == 0}, nil
}

func (w *Workspace) PreviewBackup(raw, mode string) (BackupPreview, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	_, preview, err := w.previewBackup(raw, mode)
	return preview, err
}

// ImportBackupReviewed rejects an outdated review before changing accounts or sessions.
func (w *Workspace) ImportBackupReviewed(raw, mode, token string) (session.ImportSummary, error) {
	return w.importBackup(raw, mode, token, true)
}

func (w *Workspace) ImportBackup(raw, mode string) (session.ImportSummary, error) {
	return w.importBackup(raw, mode, "", false)
}

func (w *Workspace) importBackup(raw, mode, token string, reviewed bool) (session.ImportSummary, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	b, preview, err := w.previewBackup(raw, mode)
	if err != nil {
		return session.ImportSummary{}, err
	}
	if reviewed && (token == "" || token != preview.Token) {
		return session.ImportSummary{}, invalid("The backup or drawings changed. Review the restore again.")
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
