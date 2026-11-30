package session

import "testing"

// An index entry whose scene blob is missing (cleared IndexedDB, interrupted
// migration) must still open and save instead of failing.
func TestMissingSceneOpensEmptyAndSaves(t *testing.T) {
	kv, blobs := NewMemoryStore(), NewMemoryStore()
	if err := kv.Set(IndexKey, `[{"id":"s1","title":"Old","createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","syncStatus":"local"}]`); err != nil {
		t.Fatal(err)
	}
	m := NewManager(kv, blobs)
	s, err := m.Load("s1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.SceneJSON != DefaultScene {
		t.Fatalf("scene = %q, want default", s.SceneJSON)
	}
	scene := `{"type":"excalidraw","version":2,"elements":[],"appState":{},"files":{}}`
	if _, err := m.Save("s1", scene); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, _ := blobs.Get(blobKey("s1")); got != scene {
		t.Fatalf("stored scene = %q", got)
	}
}
