package session

import (
	"encoding/json"
	"errors"
	"testing"
)

type failIndexKV struct {
	*MemoryStore
	fail bool
}

func (f *failIndexKV) Set(key, value string) error {
	if f.fail && key == IndexKey {
		return errors.New("storage full")
	}
	return f.MemoryStore.Set(key, value)
}

func TestCRUDAndModified(t *testing.T) {
	m := NewManager(NewMemoryStore(), NewMemoryStore())
	items, err := m.List()
	if err != nil || len(items) != 0 || items == nil {
		t.Fatalf("initial list: %#v %v", items, err)
	}
	s, err := m.Create("First")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(s.SceneJSON), &doc); err != nil || doc["type"] != "excalidraw" {
		t.Fatalf("default scene: %s %v", s.SceneJSON, err)
	}
	if s.SyncStatus != "local" || s.ID == "" {
		t.Fatalf("new session: %#v", s)
	}
	loaded, err := m.Load(s.ID)
	if err != nil || loaded.SceneJSON != s.SceneJSON {
		t.Fatalf("load: %#v %v", loaded, err)
	}
	if _, err := m.Save(s.ID, `{"type":"other"}`); err == nil {
		t.Fatal("accepted invalid scene")
	}
	meta, err := m.Rename(s.ID, "Renamed")
	if err != nil || meta.Title != "Renamed" {
		t.Fatalf("rename: %#v %v", meta, err)
	}
	if err := m.MarkPushed(s.ID, "diagrams/a.excalidraw", "sha", s.SceneJSON, s.Tags); err != nil {
		t.Fatal(err)
	}
	meta, err = m.Save(s.ID, s.SceneJSON)
	if err != nil || meta.SyncStatus != "synced" {
		t.Fatalf("unchanged save: %#v %v", meta, err)
	}
	changed := `{"type":"excalidraw","elements":[{}]}`
	meta, err = m.Save(s.ID, changed)
	if err != nil || meta.SyncStatus != "modified" {
		t.Fatalf("changed save: %#v %v", meta, err)
	}
	if err := m.Delete(s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Load(s.ID); err == nil {
		t.Fatal("loaded deleted session")
	}
	items, err = m.List()
	if err != nil || len(items) != 0 {
		t.Fatalf("after delete: %#v %v", items, err)
	}
}

func TestUpsertRemoteAndConcurrentPush(t *testing.T) {
	m := NewManager(NewMemoryStore(), NewMemoryStore())
	s, err := m.UpsertRemote("diagrams/a.excalidraw", "one", "a", DefaultScene, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed := `{"type":"excalidraw","elements":[1]}`
	if _, err := m.Save(s.ID, changed); err != nil {
		t.Fatal(err)
	}
	if err := m.MarkPushed(s.ID, s.GithubPath, "two", DefaultScene, s.Tags); err != nil {
		t.Fatal(err)
	}
	s, err = m.Load(s.ID)
	if err != nil || s.SyncStatus != "modified" || s.GithubSha != "two" {
		t.Fatalf("concurrent push: %#v %v", s, err)
	}
	updated, err := m.UpsertRemote(s.GithubPath, "three", "a", DefaultScene, nil)
	if err != nil || updated.ID != s.ID || updated.SyncStatus != "synced" {
		t.Fatalf("upsert: %#v %v", updated, err)
	}
}

func TestDeleteKeepsSessionWhenIndexWriteFails(t *testing.T) {
	kv := &failIndexKV{MemoryStore: NewMemoryStore()}
	blobs := NewMemoryStore()
	m := NewManager(kv, blobs)
	s, err := m.Create("keep")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetThumbnail(s.ID, "<svg/>"); err != nil {
		t.Fatal(err)
	}
	kv.fail = true
	if err := m.Delete(s.ID); err == nil {
		t.Fatal("expected index write failure")
	}
	if scene, _ := blobs.Get(blobKey(s.ID)); scene == "" {
		t.Fatal("scene deleted despite failed index write")
	}
	if thumb, _ := blobs.Get(thumbnailKey(s.ID)); thumb == "" {
		t.Fatal("thumbnail deleted despite failed index write")
	}
	if _, err := m.Load(s.ID); err != nil {
		t.Fatal("session lost:", err)
	}
	kv.fail = false
	if err := m.Delete(s.ID); err != nil {
		t.Fatal(err)
	}
	if scene, _ := blobs.Get(blobKey(s.ID)); scene != "" {
		t.Fatal("scene left behind")
	}
	if thumb, _ := blobs.Get(thumbnailKey(s.ID)); thumb != "" {
		t.Fatal("thumbnail left behind")
	}
}
