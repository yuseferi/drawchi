// Package workspace orchestrates sessions, accounts and remote storage providers.
package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/yuseferi/drawchi/internal/accounts"
	"github.com/yuseferi/drawchi/internal/github"
	"github.com/yuseferi/drawchi/internal/provider"
	"github.com/yuseferi/drawchi/internal/session"
)

// Legacy prefix retained for localStorage compatibility.
const SettingsKey = "goexcali_settings"

type Settings struct {
	AutoSync         bool               `json:"autoSync"`
	AutoSyncDelaySec int                `json:"autoSyncDelaySec"`
	PreviewFormat    string             `json:"previewFormat"`
	DefaultLocation  *provider.Location `json:"defaultLocation"`
}

func (s *Settings) UnmarshalJSON(data []byte) error {
	type settings Settings
	v := settings{AutoSyncDelaySec: 30, PreviewFormat: "none"}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*s = Settings(v)
	return nil
}

type ConflictInfo struct {
	RemoteRev        string `json:"remoteRev"`
	RemoteModifiedAt string `json:"remoteModifiedAt"`
	RemoteWebURL     string `json:"remoteWebUrl"`
}
type SyncResult struct {
	Meta      session.Meta  `json:"meta"`
	Conflict  *ConflictInfo `json:"conflict"`
	CommitURL string        `json:"commitUrl"`
}
type RemoteEntry struct {
	Name            string            `json:"name"`
	Location        provider.Location `json:"location"`
	Size            int64             `json:"size"`
	ModifiedAt      string            `json:"modifiedAt"`
	LinkedSessionID string            `json:"linkedSessionId"`
}
type Workspace struct {
	Sessions   *session.Manager
	Accounts   *accounts.Store
	kv         session.KV
	providers  map[string]provider.Provider
	mu         sync.Mutex
	settingsMu sync.Mutex
	vaultMu    sync.Mutex
	// syncMu serializes remote syncs with operations that replace a session's
	// location (SetLocation, ImportRemote, ImportBackup). Without it a push could
	// finish its remote write after the location changed, leaving the new revision
	// unrecorded and the next push with a spurious conflict. Lock order is
	// vaultMu -> syncMu; syncMu never nests vaultMu.
	syncMu    sync.Mutex
	conflicts map[string]ConflictInfo
}

func New(kv session.KV, m *session.Manager, a *accounts.Store, providers ...provider.Provider) *Workspace {
	w := &Workspace{kv: kv, Sessions: m, Accounts: a, providers: map[string]provider.Provider{}, conflicts: map[string]ConflictInfo{}}
	a.SetRepoint(w.repointAccount)
	for _, p := range providers {
		if p != nil {
			w.providers[p.Kind()] = p
		}
	}
	return w
}
func invalid(s string) error { return fmt.Errorf("%s: %w", s, provider.ErrInvalidInput) }

// Migrate converts the old configuration first, retaining the source until all steps succeed.
func (w *Workspace) Migrate() error {
	raw, e := w.kv.Get(session.ConfigKey)
	if e != nil {
		return e
	}
	base := provider.Location{Provider: "github"}
	if raw != "" {
		var c session.Config
		if e = json.Unmarshal([]byte(raw), &c); e != nil {
			return e
		}
		directory := strings.Trim(strings.TrimSpace(c.Directory), "/")
		c = session.NormalizeConfig(c)
		a, e := w.Accounts.ImportGithub(c.Token)
		if e != nil {
			return e
		}
		base.AccountID, base.Owner, base.Repo, base.Branch = a.ID, c.Owner, c.Repo, c.Branch
		settings, e := w.GetSettings()
		if e != nil {
			return e
		}
		if settings.DefaultLocation == nil {
			folder := base
			folder.Path = directory
			settings.DefaultLocation = &folder
			if _, e = w.SetSettings(settings); e != nil {
				return e
			}
		}
	}
	if e = w.Sessions.MigrateLocations(base); e != nil {
		return e
	}
	if raw != "" {
		return w.kv.Delete(session.ConfigKey)
	}
	return nil
}
func (w *Workspace) GetSettings() (Settings, error) {
	w.settingsMu.Lock()
	defer w.settingsMu.Unlock()
	return w.getSettings()
}
func (w *Workspace) getSettings() (Settings, error) {
	raw, e := w.kv.Get(SettingsKey)
	if e != nil {
		return Settings{}, e
	}
	s := Settings{AutoSyncDelaySec: 30, PreviewFormat: "none"}
	if raw != "" {
		e = json.Unmarshal([]byte(raw), &s)
	}
	return s, e
}
func (w *Workspace) SetSettings(s Settings) (Settings, error) {
	w.settingsMu.Lock()
	defer w.settingsMu.Unlock()
	return w.setSettings(s)
}

// PatchSettings applies a partial update: only keys present in patchJSON change, so two
// settings controls changed in quick succession can't overwrite each other. The read, merge
// and write happen under one lock. "defaultLocation": null clears the default.
func (w *Workspace) PatchSettings(patchJSON string) (Settings, error) {
	var patch map[string]json.RawMessage
	if err := json.Unmarshal([]byte(patchJSON), &patch); err != nil || patch == nil {
		return Settings{}, invalid("settings must be a JSON object")
	}
	w.settingsMu.Lock()
	defer w.settingsMu.Unlock()
	s, err := w.getSettings()
	if err != nil {
		return Settings{}, err
	}
	for key, raw := range patch {
		var e error
		switch key {
		case "autoSync":
			e = json.Unmarshal(raw, &s.AutoSync)
		case "autoSyncDelaySec":
			e = json.Unmarshal(raw, &s.AutoSyncDelaySec)
		case "previewFormat":
			e = json.Unmarshal(raw, &s.PreviewFormat)
		case "defaultLocation":
			var l *provider.Location
			if e = json.Unmarshal(raw, &l); e == nil {
				s.DefaultLocation = l
			}
		default:
			return Settings{}, invalid("unknown setting " + strconv.Quote(key))
		}
		if e != nil {
			return Settings{}, invalid("invalid value for " + key)
		}
	}
	return w.setSettings(s)
}
func (w *Workspace) setSettings(s Settings) (Settings, error) {
	if s.PreviewFormat != "none" && s.PreviewFormat != "svg" && s.PreviewFormat != "png" {
		return Settings{}, invalid("invalid preview format")
	}
	if s.AutoSyncDelaySec < 5 {
		s.AutoSyncDelaySec = 5
	}
	if s.AutoSyncDelaySec > 600 {
		s.AutoSyncDelaySec = 600
	}
	if s.DefaultLocation != nil {
		l := *s.DefaultLocation
		if l.Provider != "github" && l.Provider != "gdrive" && l.Provider != "browser" {
			return Settings{}, invalid("unknown provider")
		}
		l.FileID = ""
		l.Name = ""
		l.Rev = ""
		l.WebURL = ""
		if l.Provider == "browser" {
			l = provider.Location{Provider: "browser", Label: "This browser"}
		}
		s.DefaultLocation = &l
	}
	b, e := json.Marshal(s)
	if e != nil {
		return Settings{}, e
	}
	if e = w.kv.Set(SettingsKey, string(b)); e != nil {
		return Settings{}, e
	}
	return s, nil
}

func (w *Workspace) repointAccount(from, to string) error {
	if err := w.Sessions.RepointAccount(from, to); err != nil {
		return err
	}
	w.settingsMu.Lock()
	defer w.settingsMu.Unlock()
	s, err := w.getSettings()
	if err != nil {
		return err
	}
	if s.DefaultLocation != nil && s.DefaultLocation.Provider == "github" && s.DefaultLocation.AccountID == from {
		s.DefaultLocation.AccountID = to
		_, err = w.setSettings(s)
	}
	return err
}
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "untitled"
	}
	return b.String()
}
func label(l provider.Location) provider.Location {
	switch l.Provider {
	case "browser":
		l.Label = "This browser"
	case "github":
		l.Label = l.Owner + "/" + l.Repo + " › " + l.Path
		l.Name = path.Base(l.Path)
		if l.Branch != "" && l.Owner != "" && l.Repo != "" && l.Path != "" {
			l.WebURL = "https://github.com/" + url.PathEscape(l.Owner) + "/" + url.PathEscape(l.Repo) + "/blob/" + url.PathEscape(l.Branch) + "/" + strings.ReplaceAll(url.PathEscape(l.Path), "%2F", "/")
		}
	case "gdrive":
		l.Label = "My Drive"
		if l.FolderName != "" && !strings.EqualFold(l.FolderName, "root") {
			l.Label += " › " + l.FolderName
		}
		if l.Name != "" {
			l.Label += " › " + l.Name
		}
		if l.FileID != "" && l.WebURL == "" {
			l.WebURL = "https://drive.google.com/file/d/" + url.PathEscape(l.FileID) + "/view"
		}
	}
	if l.Encrypted {
		l.Label = "🔒 " + l.Label
	}
	return l
}
func (w *Workspace) SetLocation(id string, l provider.Location) (session.Meta, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	s, e := w.Sessions.Load(id)
	if e != nil {
		return session.Meta{}, e
	}
	if l.Encrypted {
		if l.Provider != "github" && l.Provider != "gdrive" {
			return session.Meta{}, invalid("only remote locations can be encrypted")
		}
		if e := w.Accounts.Vault.RequireUnlocked(); e != nil {
			return session.Meta{}, e
		}
	}
	suffix := ".excalidraw"
	if l.Encrypted {
		suffix += ".enc"
	}
	switch l.Provider {
	case "browser":
		l = provider.Location{Provider: "browser"}
	case "github":
		l.Owner, l.Repo, l.Path = strings.TrimSpace(l.Owner), strings.TrimSpace(l.Repo), strings.TrimSpace(l.Path)
		if l.AccountID == "" || l.Owner == "" || l.Repo == "" || strings.ContainsAny(l.Owner+l.Repo, "/\\") {
			return session.Meta{}, invalid("github account, owner and repo required")
		}
		if l.Path == "/" {
			l.Path = ""
		}
		if strings.HasPrefix(l.Path, "/") || strings.Contains(l.Path, "\\") {
			return session.Meta{}, invalid("invalid github path")
		}
		for _, part := range strings.Split(l.Path, "/") {
			if part == "." || part == ".." {
				return session.Meta{}, invalid("invalid github path")
			}
		}
		l = provider.Location{Provider: "github", AccountID: l.AccountID, Owner: l.Owner, Repo: l.Repo, Branch: l.Branch, Path: l.Path, Encrypted: l.Encrypted}
		if l.Path == "" || strings.HasSuffix(l.Path, "/") {
			l.Path += slug(s.Title) + suffix
		} else if l.Encrypted && !strings.HasSuffix(l.Path, ".excalidraw.enc") {
			if !strings.HasSuffix(l.Path, ".excalidraw") {
				l.Path += ".excalidraw"
			}
			l.Path += ".enc"
		}
	case "gdrive":
		if l.AccountID == "" || (l.FileID == "" && l.FolderID == "") {
			return session.Meta{}, invalid("drive account and folder or file required")
		}
		l = provider.Location{Provider: "gdrive", AccountID: l.AccountID, FolderID: l.FolderID, FolderName: l.FolderName, FileID: l.FileID, Name: l.Name, Encrypted: l.Encrypted}
		if strings.ContainsAny(l.Name, "/\\") || l.Name == "." || l.Name == ".." {
			return session.Meta{}, invalid("invalid drive file name")
		}
		if l.Name == "" && l.FileID == "" {
			l.Name = slug(s.Title) + suffix
		} else if l.Encrypted && l.FileID == "" && !strings.HasSuffix(l.Name, ".excalidraw.enc") {
			if !strings.HasSuffix(l.Name, ".excalidraw") {
				l.Name += ".excalidraw"
			}
			l.Name += ".enc"
		}
	default:
		return session.Meta{}, invalid("unknown provider")
	}
	w.clear(id)
	return w.Sessions.SetLocation(id, label(l))
}
func (w *Workspace) clear(id string) { w.mu.Lock(); delete(w.conflicts, id); w.mu.Unlock() }
func (w *Workspace) backend(ctx context.Context, l *provider.Location) (provider.Provider, provider.Credentials, error) {
	p := w.providers[l.Provider]
	if p == nil {
		return nil, provider.Credentials{}, invalid("unknown provider")
	}
	c, id, e := w.Accounts.Credentials(ctx, l.AccountID, l.Provider)
	l.AccountID = id
	return p, c, e
}

// observe reports a provider error for the credentials that were actually used, so an
// authorization failure from an older token can't invalidate a token connected since.
func (w *Workspace) observe(l provider.Location, c provider.Credentials, e error) {
	w.Accounts.ObserveToken(l.AccountID, l.Provider, c.Token, e)
}

// CheckGithubLocation preserves the diagnostic report while recording a rejected token.
func (w *Workspace) CheckGithubLocation(ctx context.Context, checker interface {
	Check(context.Context, string, string, string, string) (github.ConnectionReport, error)
}, id, owner, repo, branch string) (github.ConnectionReport, error) {
	cred, canonical, err := w.Accounts.Credentials(ctx, id, "github")
	if err != nil {
		return github.ConnectionReport{}, err
	}
	report, err := checker.Check(ctx, cred.Token, owner, repo, branch)
	w.Accounts.Observe(canonical, "github", err)
	if report.TokenRejected {
		w.Accounts.Observe(canonical, "github", provider.ErrAuthRequired)
	}
	return report, err
}
func (w *Workspace) Sync(ctx context.Context, id, mode string) (SyncResult, error) {
	if mode != "push" && mode != "pull" {
		return SyncResult{}, invalid("unknown sync mode")
	}
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	s, e := w.Sessions.Load(id)
	if e != nil {
		return SyncResult{}, e
	}
	if s.Location.Provider == "browser" {
		return SyncResult{Meta: s.Meta}, nil
	}
	if mode == "pull" {
		r, e := w.pull(ctx, s)
		return SyncResult{Meta: r.Meta}, e
	}
	return w.push(ctx, s, false)
}
func (w *Workspace) push(ctx context.Context, s session.Session, force bool) (SyncResult, error) {
	if s.Location.Encrypted {
		if e := w.Accounts.Vault.RequireUnlocked(); e != nil {
			return SyncResult{}, e
		}
	}
	p, c, e := w.backend(ctx, &s.Location)
	if e != nil {
		return SyncResult{}, e
	}
	data, e := session.SceneWithTags(s.SceneJSON, s.Tags)
	if e != nil {
		return SyncResult{}, e
	}
	if s.Location.Encrypted {
		data, e = w.Accounts.Vault.Seal(data)
		if e != nil {
			return SyncResult{}, e
		}
	}
	r, e := p.Write(ctx, c, s.Location, data, s.Location.Rev, force, "chore(diagram): update "+s.Title+" via drawchi")
	w.observe(s.Location, c, e)
	var conflict *provider.ConflictError
	if errors.As(e, &conflict) {
		info := ConflictInfo{conflict.RemoteRev, conflict.RemoteModifiedAt, conflict.RemoteWebURL}
		m, err := w.Sessions.SetConflict(s.ID, s.Location)
		if err != nil {
			return SyncResult{}, err
		}
		w.mu.Lock()
		w.conflicts[s.ID] = info
		w.mu.Unlock()
		return SyncResult{Meta: m, Conflict: &info}, nil
	}
	if e != nil {
		return SyncResult{}, e
	}
	r.Location.Encrypted = s.Location.Encrypted
	m, e := w.Sessions.CompletePush(s.ID, s.Location, label(r.Location), s.SceneJSON, s.Tags)
	if e != nil {
		return SyncResult{}, e
	}
	w.clear(s.ID)
	return SyncResult{Meta: m, CommitURL: r.CommitURL}, nil
}
func (w *Workspace) pull(ctx context.Context, s session.Session) (session.Session, error) {
	if s.Location.Encrypted {
		if e := w.Accounts.Vault.RequireUnlocked(); e != nil {
			return session.Session{}, e
		}
	}
	p, c, e := w.backend(ctx, &s.Location)
	if e != nil {
		return session.Session{}, e
	}
	loc := s.Location
	// A first Drive push can conflict with an existing filename before its ID is known.
	if loc.Provider == "gdrive" && loc.FileID == "" {
		entries, err := p.List(ctx, c, loc)
		w.observe(loc, c, err)
		if err != nil {
			return session.Session{}, err
		}
		found := false
		for _, entry := range entries {
			if entry.Name == loc.Name {
				loc = entry.Location
				found = true
				break
			}
		}
		if !found {
			return session.Session{}, fmt.Errorf("remote file not found: %w", provider.ErrNotFound)
		}
	}
	f, e := p.Read(ctx, c, loc)
	w.observe(s.Location, c, e)
	if e != nil {
		return session.Session{}, e
	}
	if s.Location.Encrypted {
		f.Data, e = w.Accounts.Vault.Open(f.Data)
		if e != nil {
			return session.Session{}, e
		}
	}
	f.Location.Encrypted = s.Location.Encrypted
	tags, e := session.SceneTags(f.Data)
	if e != nil {
		return session.Session{}, e
	}
	// The session may have been edited or moved while the read was in flight.
	out, e := w.Sessions.ReplaceRemoteIf(s.ID, &session.Expect{Location: s.Location, Scene: s.SceneJSON}, label(f.Location), string(f.Data), tags)
	if e == nil {
		w.clear(s.ID)
	}
	return out, e
}
func (w *Workspace) ResolveConflict(ctx context.Context, id, choice string) (session.Session, error) {
	if choice != "keepMine" && choice != "takeTheirs" && choice != "saveCopy" {
		return session.Session{}, invalid("unknown conflict choice")
	}
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	s, e := w.Sessions.Load(id)
	if e != nil {
		return session.Session{}, e
	}
	if s.SyncStatus != "conflict" {
		return session.Session{}, invalid("session is not conflicted")
	}
	if choice == "keepMine" {
		r, e := w.push(ctx, s, true)
		if e != nil {
			return session.Session{}, e
		}
		if r.Conflict != nil {
			return session.Session{}, fmt.Errorf("force write conflicted")
		}
		return w.Sessions.Load(id)
	}
	if choice == "takeTheirs" {
		return w.pull(ctx, s)
	}
	if s.Location.Encrypted {
		if err := w.Accounts.Vault.RequireUnlocked(); err != nil {
			return session.Session{}, err
		}
	}
	copy, e := w.Sessions.Create(s.Title + " (my copy)")
	if e != nil {
		return session.Session{}, e
	}
	if _, e = w.Sessions.Save(copy.ID, s.SceneJSON); e != nil {
		return session.Session{}, e
	}
	if _, e = w.Sessions.SetTags(copy.ID, s.Tags); e != nil {
		return session.Session{}, e
	}
	if _, e = w.pull(ctx, s); e != nil {
		return session.Session{}, e
	}
	return w.Sessions.Load(copy.ID)
}
func same(a, b provider.Location) bool {
	if a.Provider != b.Provider || a.AccountID != b.AccountID {
		return false
	}
	if a.Provider == "github" {
		return strings.EqualFold(a.Owner, b.Owner) && strings.EqualFold(a.Repo, b.Repo) && a.Branch == b.Branch && a.Path == b.Path
	}
	return a.Provider == "gdrive" && a.FileID != "" && a.FileID == b.FileID
}
func (w *Workspace) ListRemote(ctx context.Context, l provider.Location) ([]RemoteEntry, error) {
	p, c, e := w.backend(ctx, &l)
	if e != nil {
		return nil, e
	}
	entries, e := p.List(ctx, c, l)
	w.observe(l, c, e)
	if e != nil {
		return nil, e
	}
	items, e := w.Sessions.List()
	if e != nil {
		return nil, e
	}
	out := make([]RemoteEntry, 0, len(entries))
	for _, v := range entries {
		v.Location.Encrypted = strings.HasSuffix(v.Name, ".excalidraw.enc")
		r := RemoteEntry{Name: v.Name, Location: label(v.Location), Size: v.Size, ModifiedAt: v.ModifiedAt}
		for _, s := range items {
			if same(s.Location, r.Location) {
				r.LinkedSessionID = s.ID
				break
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// ErrUnsynced is returned by ImportRemote when the file is linked to a session with local
// changes that importing would discard.
var ErrUnsynced = fmt.Errorf("this file is linked to a drawing with unsynced changes; sync it first or import with replace: %w", provider.ErrInvalidInput)

// ImportRemote creates a session from a remote file, or refreshes the session already linked
// to it. A linked session that is modified or in conflict is only replaced when replace is
// true; otherwise ErrUnsynced is returned and nothing changes.
func (w *Workspace) ImportRemote(ctx context.Context, l provider.Location, replace ...bool) (session.Session, error) {
	w.vaultMu.Lock()
	defer w.vaultMu.Unlock()
	w.syncMu.Lock()
	defer w.syncMu.Unlock()
	if strings.HasSuffix(l.Path, ".excalidraw.enc") || strings.HasSuffix(l.Name, ".excalidraw.enc") {
		l.Encrypted = true
	}
	if l.Encrypted {
		if e := w.Accounts.Vault.RequireUnlocked(); e != nil {
			return session.Session{}, e
		}
	}
	p, c, e := w.backend(ctx, &l)
	if e != nil {
		return session.Session{}, e
	}
	f, e := p.Read(ctx, c, l)
	w.observe(l, c, e)
	if e != nil {
		return session.Session{}, e
	}
	if l.Encrypted {
		f.Data, e = w.Accounts.Vault.Open(f.Data)
		if e != nil {
			return session.Session{}, e
		}
	}
	f.Location.Encrypted = l.Encrypted
	tags, e := session.SceneTags(f.Data)
	if e != nil {
		return session.Session{}, e
	}
	items, e := w.Sessions.List()
	if e != nil {
		return session.Session{}, e
	}
	var id string
	for _, s := range items {
		if same(s.Location, f.Location) {
			id = s.ID
			break
		}
	}
	if id == "" {
		name := f.Location.Name
		if name == "" {
			name = path.Base(f.Location.Path)
		}
		name = strings.TrimSuffix(strings.TrimSuffix(name, ".enc"), ".excalidraw")
		return w.Sessions.ImportRemote(name, label(f.Location), string(f.Data), tags)
	}
	current, e := w.Sessions.Load(id)
	if e != nil {
		return session.Session{}, e
	}
	force := len(replace) > 0 && replace[0]
	if !force && (current.SyncStatus == "modified" || current.SyncStatus == "conflict") {
		return session.Session{}, ErrUnsynced
	}
	return w.Sessions.ReplaceRemoteIf(id, &session.Expect{Location: current.Location, Scene: current.SceneJSON}, label(f.Location), string(f.Data), tags)
}

// DriveFolderCreator is implemented by the Google Drive provider.
type DriveFolderCreator interface {
	CreateFolder(ctx context.Context, cred provider.Credentials, name, parent string) (id, created string, err error)
}

// DriveFolder is a Google Drive folder created by drawchi.
type DriveFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CreateDriveFolder creates a folder in the account's Google Drive for drawings to be saved into.
func (w *Workspace) CreateDriveFolder(ctx context.Context, accountID, name, parent string) (DriveFolder, error) {
	l := provider.Location{Provider: "gdrive", AccountID: accountID}
	p, c, err := w.backend(ctx, &l)
	if err != nil {
		return DriveFolder{}, err
	}
	creator, ok := p.(DriveFolderCreator)
	if !ok {
		return DriveFolder{}, invalid("this storage can't create folders")
	}
	id, created, err := creator.CreateFolder(ctx, c, name, parent)
	w.observe(l, c, err)
	if err != nil {
		return DriveFolder{}, err
	}
	return DriveFolder{ID: id, Name: created}, nil
}
