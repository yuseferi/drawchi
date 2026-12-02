package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yuseferi/drawchi/internal/provider"
)

const (
	// legacy prefix kept for data compatibility
	IndexKey     = "goexcali_sessions_index"
	ConfigKey    = "goexcali_github_config"
	DefaultScene = `{"type":"excalidraw","version":2,"source":"drawchi","elements":[],"appState":{},"files":{}}`
)

// KV and BlobStore return an empty string for missing keys.
type KV interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

type BlobStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

type Meta struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	CreatedAt  string            `json:"createdAt"`
	UpdatedAt  string            `json:"updatedAt"`
	GithubPath string            `json:"githubPath"`
	GithubSha  string            `json:"githubSha"`
	SyncStatus string            `json:"syncStatus"`
	Tags       []string          `json:"tags"`
	Location   provider.Location `json:"location"`
}

// MarshalJSON ensures even a zero-valued Meta exposes an empty tags array.
func (m Meta) MarshalJSON() ([]byte, error) {
	type meta Meta
	if m.Tags == nil {
		m.Tags = []string{}
	}
	if m.Location.Provider != "" {
		m.GithubPath, m.GithubSha = "", ""
		if m.Location.Provider == "github" {
			m.GithubPath, m.GithubSha = m.Location.Path, m.Location.Rev
		}
	}
	return json.Marshal(meta(m))
}

// NormalizeTags validates, deduplicates and sorts tag names.
func NormalizeTags(tags []string) ([]string, error) {
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.Join(strings.Fields(tag), " ")
		if n := utf8.RuneCountInString(tag); n < 1 || n > 32 {
			return nil, errors.New("tag must contain 1 to 32 characters")
		}
		duplicate := false
		for _, existing := range normalized {
			if strings.EqualFold(existing, tag) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			normalized = append(normalized, tag)
			if len(normalized) > 20 {
				return nil, errors.New("at most 20 tags are allowed")
			}
		}
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		return strings.ToLower(normalized[i]) < strings.ToLower(normalized[j])
	})
	return normalized, nil
}

type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type Session struct {
	Meta
	SceneJSON string `json:"sceneJSON"`
}

// Session embeds Meta; explicitly marshal both metadata and scene.
func (s Session) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(s.Meta)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err = json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	fields["sceneJSON"] = s.SceneJSON
	return json.Marshal(fields)
}

type Config struct {
	Token     string `json:"token"`
	Owner     string `json:"owner"`
	Repo      string `json:"repo"`
	Branch    string `json:"branch"`
	Directory string `json:"directory"`
}

func NormalizeConfig(c Config) Config {
	c.Token = strings.TrimSpace(c.Token)
	c.Owner = strings.TrimSpace(c.Owner)
	c.Repo = strings.TrimSuffix(strings.TrimSpace(c.Repo), ".git")
	owner := c.Owner
	validOwner := !strings.Contains(owner, "://") && !strings.Contains(owner, "@")
	if strings.HasPrefix(owner, "git@github.com:") {
		owner = strings.TrimPrefix(owner, "git@github.com:")
		validOwner = true
	} else if u, err := url.Parse(owner); err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, "github.com") {
		owner = strings.TrimPrefix(u.Path, "/")
		validOwner = true
	}
	parts := strings.Split(strings.Trim(owner, "/"), "/")
	if validOwner && len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
		repo := strings.TrimSuffix(parts[1], ".git")
		if c.Repo == "" || strings.EqualFold(c.Repo, repo) {
			c.Owner, c.Repo = parts[0], repo
		}
	}
	c.Branch = strings.TrimSpace(c.Branch)
	c.Directory = strings.Trim(strings.TrimSpace(c.Directory), "/")
	if c.Directory == "" {
		c.Directory = "diagrams"
	}
	return c
}

type Manager struct {
	mu    sync.Mutex
	kv    KV
	blobs BlobStore
}

func NewManager(kv KV, blobs BlobStore) *Manager { return &Manager{kv: kv, blobs: blobs} }

func (m *Manager) index() ([]Meta, error) {
	s, err := m.kv.Get(IndexKey)
	if err != nil {
		return nil, err
	}
	items := []Meta{}
	if s != "" {
		if err := json.Unmarshal([]byte(s), &items); err != nil {
			return nil, fmt.Errorf("decode session index: %w", err)
		}
		if items == nil {
			items = []Meta{}
		}
	}
	for i := range items {
		if items[i].Tags == nil {
			items[i].Tags = []string{}
		}
	}
	return items, nil
}

func (m *Manager) writeIndex(items []Meta) error {
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return m.kv.Set(IndexKey, string(b))
}

// legacy prefix kept for data compatibility
func blobKey(id string) string { return "goexcali_session_" + id }
func now() string              { return time.Now().UTC().Format(time.RFC3339Nano) }

func find(items []Meta, id string) (int, error) {
	for i := range items {
		if items[i].ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("session %q not found: %w", id, provider.ErrNotFound)
}

func validateScene(s string) error {
	var doc struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		return fmt.Errorf("invalid scene JSON: %w", err)
	}
	if doc.Type != "excalidraw" {
		return errors.New("scene type must be excalidraw")
	}
	return nil
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *Manager) List() ([]Meta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.index()
}

func (m *Manager) Create(title string) (Session, error) {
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
	meta := Meta{ID: id, Title: title, CreatedAt: t, UpdatedAt: t, SyncStatus: "local", Tags: []string{}, Location: provider.Location{Provider: "browser", Label: "This browser"}}
	if err := m.blobs.Set(blobKey(id), DefaultScene); err != nil {
		return Session{}, err
	}
	if err := m.writeIndex(append(items, meta)); err != nil {
		_ = m.blobs.Delete(blobKey(id))
		return Session{}, err
	}
	return Session{Meta: meta, SceneJSON: DefaultScene}, nil
}

func (m *Manager) Load(id string) (Session, error) {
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
	scene, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return Session{}, err
	}
	if scene == "" {
		// The index entry survived but its scene didn't (cleared IndexedDB, partial
		// migration): open it as an empty canvas instead of failing.
		scene = DefaultScene
	}
	return Session{Meta: items[i], SceneJSON: scene}, nil
}

func (m *Manager) Save(id, scene string) (Meta, error) {
	if err := validateScene(scene); err != nil {
		return Meta{}, err
	}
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
	old, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return Meta{}, err
	}
	if old == scene {
		return items[i], nil
	}
	if err := m.blobs.Delete(thumbnailKey(id)); err != nil {
		return Meta{}, err
	}
	if err := m.blobs.Set(blobKey(id), scene); err != nil {
		return Meta{}, err
	}
	items[i].UpdatedAt = now()
	if items[i].SyncStatus == "synced" {
		items[i].SyncStatus = "modified"
	}
	if err := m.writeIndex(items); err != nil {
		_ = m.blobs.Set(blobKey(id), old)
		return Meta{}, err
	}
	return items[i], nil
}

func (m *Manager) Rename(id, title string) (Meta, error) {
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
	items[i].Title, items[i].UpdatedAt = title, now()
	if err := m.writeIndex(items); err != nil {
		return Meta{}, err
	}
	return items[i], nil
}

func (m *Manager) SetTags(id string, tags []string) (Meta, error) {
	tags, err := NormalizeTags(tags)
	if err != nil {
		return Meta{}, err
	}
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
	if slices.Equal(items[i].Tags, tags) {
		return items[i], nil
	}
	items[i].Tags = tags
	items[i].UpdatedAt = now()
	if items[i].SyncStatus == "synced" {
		items[i].SyncStatus = "modified"
	}
	if err := m.writeIndex(items); err != nil {
		return Meta{}, err
	}
	return items[i], nil
}

func (m *Manager) ListTags() ([]TagCount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return nil, err
	}
	counts := []TagCount{}
	for _, item := range items {
		for _, tag := range item.Tags {
			found := false
			for i := range counts {
				if strings.EqualFold(counts[i].Tag, tag) {
					counts[i].Count++
					found = true
					break
				}
			}
			if !found {
				counts = append(counts, TagCount{Tag: tag, Count: 1})
			}
		}
	}
	sort.Slice(counts, func(i, j int) bool {
		if counts[i].Count != counts[j].Count {
			return counts[i].Count > counts[j].Count
		}
		return strings.ToLower(counts[i].Tag) < strings.ToLower(counts[j].Tag)
	})
	return counts, nil
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return err
	}
	i, err := find(items, id)
	if err != nil {
		return err
	}
	// The index is the source of truth: commit the removal first, then clean up
	// blobs. A failed index write leaves the session fully intact (including its
	// thumbnail); once the index no longer references it, leftover blobs are
	// unreachable and harmless.
	if err := m.writeIndex(append(items[:i], items[i+1:]...)); err != nil {
		return err
	}
	_ = m.blobs.Delete(thumbnailKey(id))
	_ = m.blobs.Delete(blobKey(id))
	return nil
}

func (m *Manager) GetConfig() (*Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.kv.Get(ConfigKey)
	if err != nil || s == "" {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		return nil, fmt.Errorf("decode github config: %w", err)
	}
	c = NormalizeConfig(c)
	return &c, nil
}

func (m *Manager) SetConfig(c Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, err := json.Marshal(NormalizeConfig(c))
	if err != nil {
		return err
	}
	return m.kv.Set(ConfigKey, string(b))
}

// UpsertRemote creates or replaces the scene identified by its GitHub path.
func (m *Manager) UpsertRemote(path, sha, title, scene string, tags []string) (Session, error) {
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
	i := -1
	for j := range items {
		if items[j].GithubPath == path {
			i = j
			break
		}
	}
	created := i < 0
	if created {
		id, err := newID()
		if err != nil {
			return Session{}, err
		}
		t := now()
		items = append(items, Meta{ID: id, Title: title, CreatedAt: t})
		i = len(items) - 1
	}
	old, err := m.blobs.Get(blobKey(items[i].ID))
	if err != nil {
		return Session{}, err
	}
	if err := m.blobs.Delete(thumbnailKey(items[i].ID)); err != nil {
		return Session{}, err
	}
	if err := m.blobs.Set(blobKey(items[i].ID), scene); err != nil {
		return Session{}, err
	}
	items[i].GithubPath, items[i].GithubSha, items[i].SyncStatus, items[i].UpdatedAt = path, sha, "synced", now()
	items[i].Location = provider.Location{Provider: "github", Path: path, Rev: sha}
	items[i].Tags = tags
	if err := m.writeIndex(items); err != nil {
		if created {
			_ = m.blobs.Delete(blobKey(items[i].ID))
		} else {
			_ = m.blobs.Set(blobKey(items[i].ID), old)
		}
		return Session{}, err
	}
	return Session{Meta: items[i], SceneJSON: scene}, nil
}

// MarkPushed preserves concurrent edits made while the network request was in flight.
func (m *Manager) MarkPushed(id, path, sha, pushedScene string, pushedTags []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return err
	}
	i, err := find(items, id)
	if err != nil {
		return err
	}
	current, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return err
	}
	items[i].GithubPath, items[i].GithubSha = path, sha
	items[i].Location.Provider, items[i].Location.Path, items[i].Location.Rev = "github", path, sha
	items[i].SyncStatus = "synced"
	if current != pushedScene || !slices.Equal(items[i].Tags, pushedTags) {
		items[i].SyncStatus = "modified"
	}
	return m.writeIndex(items)
}
