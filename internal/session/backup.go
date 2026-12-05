package session

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/yuseferi/drawchi/internal/provider"
)

// maxBackupScene bounds one imported scene (embedded images make scenes large, but a backup
// is not a way to fill browser storage without limit).
const maxBackupScene = 64 << 20

func validBackupScene(scene string) bool {
	if len(scene) > maxBackupScene {
		return false
	}
	var doc struct {
		Type     string            `json:"type"`
		Version  int               `json:"version"`
		Elements []json.RawMessage `json:"elements"`
	}
	return json.Unmarshal([]byte(scene), &doc) == nil && doc.Type == "excalidraw" && doc.Version == 2 && doc.Elements != nil
}

// validBackupID accepts the ids drawchi generates (hex) and other simple identifiers, and
// rejects anything that could confuse storage keys or the UI.
func validBackupID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// sanitizeBackupMeta resets fields that drawchi can't trust from a file to safe values.
func sanitizeBackupMeta(m Meta) Meta {
	switch m.SyncStatus {
	case "local", "synced", "modified", "conflict":
	default:
		m.SyncStatus = "local"
	}
	switch m.Location.Provider {
	case "github", "gdrive":
	default:
		m.Location = provider.Location{Provider: "browser", Label: "This browser"}
		m.SyncStatus = "local"
	}
	if len(m.Title) > 500 {
		m.Title = m.Title[:500]
	}
	return m
}

type BackupSession struct {
	Meta      Meta   `json:"meta"`
	SceneJSON string `json:"sceneJSON"`
}

type ImportSummary struct {
	Added    int `json:"added"`
	Updated  int `json:"updated"`
	Skipped  int `json:"skipped"`
	Accounts int `json:"accounts"`
	Deleted  int `json:"deleted"`
}

func (m *Manager) ExportSessions() ([]BackupSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return nil, err
	}
	out := make([]BackupSession, 0, len(items))
	for _, item := range items {
		scene, err := m.blobs.Get(blobKey(item.ID))
		if err != nil {
			return nil, err
		}
		if scene == "" {
			scene = DefaultScene
		}
		out = append(out, BackupSession{item, scene})
	}
	return out, nil
}

// planImport is shared by preview and import so their validation and counts agree.
func planImport(old []Meta, input []BackupSession, replace bool) ([]Meta, map[string]string, ImportSummary, error) {
	oldByID := make(map[string]Meta, len(old))
	for _, v := range old {
		oldByID[v.ID] = v
	}
	items := make([]Meta, 0, len(old)+len(input))
	positions := map[string]int{}
	if !replace {
		items = append(items, old...)
		for i, v := range items {
			positions[v.ID] = i
		}
	}
	seen := map[string]bool{}
	writes := map[string]string{}
	summary := ImportSummary{}
	for _, v := range input {
		updated, dateErr := time.Parse(time.RFC3339Nano, v.Meta.UpdatedAt)
		_, createdErr := time.Parse(time.RFC3339Nano, v.Meta.CreatedAt)
		tags, tagErr := NormalizeTags(v.Meta.Tags)
		if !validBackupID(v.Meta.ID) || seen[v.Meta.ID] || dateErr != nil || createdErr != nil || tagErr != nil || !validBackupScene(v.SceneJSON) {
			// Replace deletes everything not in the backup, so it must be all-or-nothing:
			// a damaged backup must never wipe the workspace.
			if replace {
				return nil, nil, ImportSummary{}, fmt.Errorf("the backup contains an invalid or duplicate drawing (%q); nothing was replaced: %w", v.Meta.ID, provider.ErrInvalidInput)
			}
			summary.Skipped++
			continue
		}
		seen[v.Meta.ID] = true
		v.Meta = sanitizeBackupMeta(v.Meta)
		v.Meta.Tags = tags
		previous, exists := oldByID[v.Meta.ID]
		if exists && !replace {
			oldTime, e := time.Parse(time.RFC3339Nano, previous.UpdatedAt)
			if e == nil && !updated.After(oldTime) {
				summary.Skipped++
				continue
			}
		}
		if exists {
			summary.Updated++
		} else {
			summary.Added++
		}
		if i, ok := positions[v.Meta.ID]; ok {
			items[i] = v.Meta
		} else {
			positions[v.Meta.ID] = len(items)
			items = append(items, v.Meta)
		}
		writes[v.Meta.ID] = v.SceneJSON
	}
	if replace {
		for _, v := range old {
			if _, ok := writes[v.ID]; !ok {
				summary.Deleted++
			}
		}
	}
	return items, writes, summary, nil
}

// PreviewImport validates drawings and returns a fingerprint of the current session index.
func (m *Manager) PreviewImport(input []BackupSession, replace bool) (ImportSummary, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old, err := m.index()
	if err != nil {
		return ImportSummary{}, "", err
	}
	_, _, summary, err := planImport(old, input, replace)
	if err != nil {
		return ImportSummary{}, "", err
	}
	raw, err := json.Marshal(old)
	if err != nil {
		return ImportSummary{}, "", err
	}
	return summary, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

// ImportSessions prepares the complete index before committing it, rolling back scene writes on failure.
func (m *Manager) ImportSessions(input []BackupSession, replace bool) (ImportSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old, err := m.index()
	if err != nil {
		return ImportSummary{}, err
	}
	items, writes, summary, err := planImport(old, input, replace)
	if err != nil {
		return ImportSummary{}, err
	}
	// Save old scenes before any mutation, allowing rollback on storage failure.
	original := make(map[string]string, len(writes))
	for id := range writes {
		original[id], err = m.blobs.Get(blobKey(id))
		if err != nil {
			return ImportSummary{}, err
		}
	}
	rollback := func() {
		for id, scene := range original {
			if scene == "" {
				_ = m.blobs.Delete(blobKey(id))
			} else {
				_ = m.blobs.Set(blobKey(id), scene)
			}
		}
	}
	for id, scene := range writes {
		if err = m.blobs.Delete(thumbnailKey(id)); err != nil {
			rollback()
			return ImportSummary{}, err
		}
		if err = m.blobs.Set(blobKey(id), scene); err != nil {
			rollback()
			return ImportSummary{}, err
		}
	}
	if err = m.writeIndex(items); err != nil {
		rollback()
		return ImportSummary{}, fmt.Errorf("write imported index: %w", err)
	}
	if replace {
		for _, v := range old {
			if _, ok := writes[v.ID]; !ok {
				if err = m.blobs.Delete(thumbnailKey(v.ID)); err != nil {
					return summary, err
				}
				if err = m.blobs.Delete(blobKey(v.ID)); err != nil {
					return summary, err
				}
			}
		}
	}
	return summary, nil
}
