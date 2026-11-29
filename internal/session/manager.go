package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	IndexKey     = "goexcali_sessions_index"
	ConfigKey    = "goexcali_github_config"
	DefaultScene = `{"type":"excalidraw","version":2,"source":"goexcali","elements":[],"appState":{},"files":{}}`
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
	ID         string `json:"id"`
	Title      string `json:"title"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	GithubPath string `json:"githubPath"`
	GithubSha  string `json:"githubSha"`
	SyncStatus string `json:"syncStatus"`
}

type Session struct {
	Meta
	SceneJSON string `json:"sceneJSON"`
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
	return items, nil
}

func (m *Manager) writeIndex(items []Meta) error {
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return m.kv.Set(IndexKey, string(b))
}

func blobKey(id string) string { return "goexcali_session_" + id }
func now() string              { return time.Now().UTC().Format(time.RFC3339Nano) }

func find(items []Meta, id string) (int, error) {
	for i := range items {
		if items[i].ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("session %q not found", id)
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
	meta := Meta{ID: id, Title: title, CreatedAt: t, UpdatedAt: t, SyncStatus: "local"}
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
		return Session{}, errors.New("session scene not found")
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
	if old == "" {
		return Meta{}, errors.New("session scene not found")
	}
	if old == scene {
		return items[i], nil
	}
	if err := m.blobs.Set(blobKey(id), scene); err != nil {
		return Meta{}, err
	}
	items[i].UpdatedAt = now()
	if items[i].GithubSha != "" {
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
	old, err := m.blobs.Get(blobKey(id))
	if err != nil {
		return err
	}
	if err := m.blobs.Delete(blobKey(id)); err != nil {
		return err
	}
	if err := m.writeIndex(append(items[:i], items[i+1:]...)); err != nil {
		if old != "" {
			_ = m.blobs.Set(blobKey(id), old)
		}
		return err
	}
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
func (m *Manager) UpsertRemote(path, sha, title, scene string) (Session, error) {
	if err := validateScene(scene); err != nil {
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
	if err := m.blobs.Set(blobKey(items[i].ID), scene); err != nil {
		return Session{}, err
	}
	items[i].GithubPath, items[i].GithubSha, items[i].SyncStatus, items[i].UpdatedAt = path, sha, "synced", now()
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
func (m *Manager) MarkPushed(id, path, sha, pushedScene string) error {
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
	items[i].SyncStatus = "synced"
	if current != pushedScene {
		items[i].SyncStatus = "modified"
	}
	return m.writeIndex(items)
}
