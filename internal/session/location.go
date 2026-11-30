package session

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/yuseferi/drawvault/internal/provider"
)

// RepointAccount updates references without changing revisions or sync state.
func (m *Manager) RepointAccount(from, to string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return err
	}
	changed := false
	for i := range items {
		if items[i].Location.Provider == "github" && items[i].Location.AccountID == from {
			items[i].Location.AccountID = to
			changed = true
		}
	}
	if changed {
		return m.writeIndex(items)
	}
	return nil
}

// MigrateLocations fills only legacy records, so retrying after a partial migration is safe.
func (m *Manager) MigrateLocations(base provider.Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return err
	}
	changed := false
	for i := range items {
		if items[i].Location.Provider != "" {
			continue
		}
		changed = true
		if items[i].GithubPath != "" {
			items[i].Location = base
			items[i].Location.Provider = "github"
			items[i].Location.Path, items[i].Location.Rev = items[i].GithubPath, items[i].GithubSha
			items[i].Location.Label = items[i].Location.Owner + "/" + items[i].Location.Repo + " › " + items[i].GithubPath
		} else {
			items[i].Location = provider.Location{Provider: "browser", Label: "This browser"}
		}
	}
	if changed {
		return m.writeIndex(items)
	}
	return nil
}

// SetLocation changes a session's target without writing to it.
func (m *Manager) SetLocation(id string, loc provider.Location) (Meta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return Meta{}, err
	}
	i, err := find(items, id)
	if err != nil {
		return Meta{}, err
	}
	items[i].Location, items[i].SyncStatus, items[i].UpdatedAt = loc, "local", now()
	items[i].GithubPath, items[i].GithubSha = "", ""
	if loc.Provider == "github" {
		items[i].GithubPath, items[i].GithubSha = loc.Path, loc.Rev
	}
	if err := m.writeIndex(items); err != nil {
		return Meta{}, err
	}
	return items[i], nil
}

func (m *Manager) SetConflict(id string, original provider.Location) (Meta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return Meta{}, err
	}
	i, err := find(items, id)
	if err != nil {
		return Meta{}, err
	}
	if items[i].Location != original {
		return Meta{}, fmt.Errorf("location changed during sync")
	}
	items[i].SyncStatus = "conflict"
	if err = m.writeIndex(items); err != nil {
		return Meta{}, err
	}
	return items[i], nil
}

// CompletePush records the returned revision, preserving concurrent scene and tag edits.
func (m *Manager) CompletePush(id string, original, loc provider.Location, scene string, tags []string) (Meta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return Meta{}, err
	}
	i, err := find(items, id)
	if err != nil {
		return Meta{}, err
	}
	if items[i].Location != original {
		return Meta{}, fmt.Errorf("location changed during sync")
	}
	current, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return Meta{}, err
	}
	items[i].Location = loc
	items[i].GithubPath, items[i].GithubSha = "", ""
	if loc.Provider == "github" {
		items[i].GithubPath, items[i].GithubSha = loc.Path, loc.Rev
	}
	items[i].SyncStatus = "synced"
	if current != scene || !slices.Equal(items[i].Tags, tags) {
		items[i].SyncStatus = "modified"
	}
	if err = m.writeIndex(items); err != nil {
		return Meta{}, err
	}
	return items[i], nil
}

// ErrChangedMeanwhile reports that a session was edited or moved while a remote read was in
// flight, so applying the remote content would silently discard that change.
var ErrChangedMeanwhile = fmt.Errorf("the drawing changed while the remote version was loading; nothing was replaced: %w", provider.ErrInvalidInput)

// Expect describes the session state a remote read started from.
type Expect struct {
	Location provider.Location
	Scene    string
}

// ReplaceRemote replaces a session's content after reading a remote file.
func (m *Manager) ReplaceRemote(id string, loc provider.Location, scene string, tags []string) (Session, error) {
	return m.ReplaceRemoteIf(id, nil, loc, scene, tags)
}

// ReplaceRemoteIf is ReplaceRemote that first checks, under the manager lock, that the
// session still has the expected location and scene. A nil expect skips the check.
func (m *Manager) ReplaceRemoteIf(id string, expect *Expect, loc provider.Location, scene string, tags []string) (Session, error) {
	if err := validateScene(scene); err != nil {
		return Session{}, err
	}
	tags, err := NormalizeTags(tags)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return Session{}, err
	}
	i, err := find(items, id)
	if err != nil {
		return Session{}, err
	}
	old, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return Session{}, err
	}
	if expect != nil && (items[i].Location != expect.Location || old != expect.Scene) {
		return Session{}, ErrChangedMeanwhile
	}
	if err = m.blobs.Delete(thumbnailKey(id)); err != nil {
		return Session{}, err
	}
	if err = m.blobs.Set(blobKey(id), scene); err != nil {
		return Session{}, err
	}
	items[i].Location, items[i].Tags, items[i].SyncStatus, items[i].UpdatedAt = loc, tags, "synced", now()
	items[i].GithubPath, items[i].GithubSha = "", ""
	if loc.Provider == "github" {
		items[i].GithubPath, items[i].GithubSha = loc.Path, loc.Rev
	}
	if err = m.writeIndex(items); err != nil {
		_ = m.blobs.Set(blobKey(id), old)
		return Session{}, err
	}
	return Session{Meta: items[i], SceneJSON: scene}, nil
}

// RestoreRevision updates content and tags together without changing the remote revision.
func (m *Manager) RestoreRevision(id string, original provider.Location, scene string, tags []string) (Session, error) {
	if err := validateScene(scene); err != nil {
		return Session{}, err
	}
	tags, err := NormalizeTags(tags)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return Session{}, err
	}
	i, err := find(items, id)
	if err != nil {
		return Session{}, err
	}
	if items[i].Location != original {
		return Session{}, fmt.Errorf("location changed during restore")
	}
	old, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return Session{}, err
	}
	if err = m.blobs.Delete(thumbnailKey(id)); err != nil {
		return Session{}, err
	}
	if err = m.blobs.Set(blobKey(id), scene); err != nil {
		return Session{}, err
	}
	items[i].Tags, items[i].UpdatedAt = tags, now()
	if items[i].SyncStatus != "conflict" {
		items[i].SyncStatus = "modified"
	}
	if err = m.writeIndex(items); err != nil {
		_ = m.blobs.Set(blobKey(id), old)
		return Session{}, err
	}
	return Session{Meta: items[i], SceneJSON: scene}, nil
}

// ImportRemote commits a new remote scene in one index update.
func (m *Manager) ImportRemote(title string, loc provider.Location, scene string, tags []string) (Session, error) {
	if err := validateScene(scene); err != nil {
		return Session{}, err
	}
	tags, err := NormalizeTags(tags)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return Session{}, err
	}
	id, err := newID()
	if err != nil {
		return Session{}, err
	}
	t := now()
	meta := Meta{ID: id, Title: title, CreatedAt: t, UpdatedAt: t, Location: loc, Tags: tags, SyncStatus: "synced"}
	if loc.Provider == "github" {
		meta.GithubPath, meta.GithubSha = loc.Path, loc.Rev
	}
	if err = m.blobs.Set(blobKey(id), scene); err != nil {
		return Session{}, err
	}
	if err = m.writeIndex(append(items, meta)); err != nil {
		_ = m.blobs.Delete(blobKey(id))
		return Session{}, err
	}
	return Session{Meta: meta, SceneJSON: scene}, nil
}

// SceneWithTags injects portable metadata only for the provider write.
func SceneWithTags(scene string, tags []string) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(scene), &doc); err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, fmt.Errorf("invalid scene")
	}
	delete(doc, "goexcali")
	delete(doc, "drawvault")
	if len(tags) > 0 {
		b, err := json.Marshal(struct {
			Tags []string `json:"tags"`
		}{tags})
		if err != nil {
			return nil, err
		}
		doc["drawvault"] = b
	}
	return json.Marshal(doc)
}

func SceneTags(scene []byte) ([]string, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(scene, &doc); err != nil {
		return nil, err
	}
	var meta struct {
		Tags []string `json:"tags"`
	}
	raw, ok := doc["drawvault"]
	if ok {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}
		_, ok = fields["tags"]
	}
	if !ok {
		raw = doc["goexcali"]
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &meta); err != nil {
			return nil, err
		}
	}
	return NormalizeTags(meta.Tags)
}
