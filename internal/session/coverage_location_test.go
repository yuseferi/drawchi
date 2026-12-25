package session

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/yuseferi/drawchi/internal/provider"
)

type failGetStore struct {
	*MemoryStore
	key string
}

func (f *failGetStore) Get(key string) (string, error) {
	if key == f.key {
		return "", errors.New("read failed")
	}
	return f.MemoryStore.Get(key)
}

func writeTestIndex(t *testing.T, kv KV, items []Meta) {
	t.Helper()
	b, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	if err := kv.Set(IndexKey, string(b)); err != nil {
		t.Fatal(err)
	}
}

func ghLoc(account, path, rev string) provider.Location {
	return provider.Location{Provider: "github", AccountID: account, Owner: "o", Repo: "r", Branch: "main", Path: path, Rev: rev}
}

func mustCreate(t *testing.T, m *Manager, title string) Session {
	t.Helper()
	s, err := m.Create(title)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRepointAccount(t *testing.T) {
	kv := &failIndexKV{MemoryStore: NewMemoryStore()}
	m := NewManager(kv, NewMemoryStore())
	a := mustCreate(t, m, "a")
	b := mustCreate(t, m, "b")
	c := mustCreate(t, m, "c")
	if _, err := m.SetLocation(a.ID, ghLoc("old", "a.excalidraw", "r1")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetLocation(b.ID, ghLoc("other", "b.excalidraw", "r2")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetLocation(c.ID, provider.Location{Provider: "gdrive", AccountID: "old", FileID: "f"}); err != nil {
		t.Fatal(err)
	}
	before, _ := m.List()

	// No match: index is untouched.
	if err := m.RepointAccount("missing", "new"); err != nil {
		t.Fatal(err)
	}
	after, _ := m.List()
	if !slices.EqualFunc(before, after, func(x, y Meta) bool { return x.Location == y.Location && x.UpdatedAt == y.UpdatedAt }) {
		t.Fatalf("no-op repoint changed index: %#v", after)
	}

	if err := m.RepointAccount("old", "new"); err != nil {
		t.Fatal(err)
	}
	items, _ := m.List()
	if items[0].Location.AccountID != "new" || items[0].Location.Rev != "r1" || items[0].UpdatedAt != before[0].UpdatedAt || items[0].SyncStatus != before[0].SyncStatus {
		t.Fatalf("github session not repointed cleanly: %#v", items[0])
	}
	if items[1].Location.AccountID != "other" {
		t.Fatalf("unrelated account changed: %#v", items[1])
	}
	if items[2].Location.AccountID != "old" {
		t.Fatalf("non-github provider changed: %#v", items[2])
	}

	kv.fail = true
	if err := m.RepointAccount("new", "again"); err == nil {
		t.Fatal("expected index write failure")
	}
	kv.fail = false
	items, _ = m.List()
	if items[0].Location.AccountID != "new" {
		t.Fatalf("failed write altered index: %#v", items[0])
	}
}

func TestRepointAndMigrateRejectCorruptIndex(t *testing.T) {
	kv := NewMemoryStore()
	_ = kv.Set(IndexKey, "{not json")
	m := NewManager(kv, NewMemoryStore())
	if err := m.RepointAccount("a", "b"); err == nil {
		t.Fatal("expected decode error")
	}
	if err := m.MigrateLocations(provider.Location{}); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestMigrateLocations(t *testing.T) {
	kv := &failIndexKV{MemoryStore: NewMemoryStore()}
	m := NewManager(kv, NewMemoryStore())
	existing := Meta{ID: "keep", Tags: []string{"x"}, Location: provider.Location{Provider: "gdrive", FileID: "f"}}
	writeTestIndex(t, kv, []Meta{
		{ID: "legacy-gh", GithubPath: "d/a.excalidraw", GithubSha: "sha1"},
		{ID: "legacy-local"},
		existing,
	})
	base := provider.Location{AccountID: "acct", Owner: "own", Repo: "rep", Branch: "main"}

	kv.fail = true
	if err := m.MigrateLocations(base); err == nil {
		t.Fatal("expected index write failure")
	}
	kv.fail = false

	if err := m.MigrateLocations(base); err != nil {
		t.Fatal(err)
	}
	items, _ := m.List()
	gh := items[0].Location
	if gh.Provider != "github" || gh.Path != "d/a.excalidraw" || gh.Rev != "sha1" || gh.AccountID != "acct" || gh.Label != "own/rep › d/a.excalidraw" {
		t.Fatalf("github migration: %#v", gh)
	}
	if items[1].Location.Provider != "browser" || items[1].Location.Label != "This browser" {
		t.Fatalf("local migration: %#v", items[1].Location)
	}
	if items[2].Location != existing.Location || !slices.Equal(items[2].Tags, []string{"x"}) {
		t.Fatalf("already-migrated record changed: %#v", items[2])
	}

	// Retrying is idempotent and does not write when nothing is legacy.
	kv.fail = true
	if err := m.MigrateLocations(provider.Location{Owner: "different"}); err != nil {
		t.Fatalf("no-op migration should not write: %v", err)
	}
	kv.fail = false
	again, _ := m.List()
	if again[0].Location != gh {
		t.Fatalf("migration not idempotent: %#v", again[0].Location)
	}
}

func TestSetConflict(t *testing.T) {
	kv := &failIndexKV{MemoryStore: NewMemoryStore()}
	m := NewManager(kv, NewMemoryStore())
	s := mustCreate(t, m, "c")
	loc := ghLoc("acct", "c.excalidraw", "r1")
	if _, err := m.SetLocation(s.ID, loc); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetTags(s.ID, []string{"keep"}); err != nil {
		t.Fatal(err)
	}

	if _, err := m.SetConflict("missing", loc); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("missing session: %v", err)
	}
	moved := loc
	moved.Path = "elsewhere.excalidraw"
	if _, err := m.SetConflict(s.ID, moved); err == nil || !strings.Contains(err.Error(), "location changed") {
		t.Fatalf("changed location accepted: %v", err)
	}
	if cur, _ := m.List(); cur[0].SyncStatus == "conflict" {
		t.Fatal("status changed despite rejection")
	}

	kv.fail = true
	if _, err := m.SetConflict(s.ID, loc); err == nil {
		t.Fatal("expected write failure")
	}
	kv.fail = false

	meta, err := m.SetConflict(s.ID, loc)
	if err != nil {
		t.Fatal(err)
	}
	if meta.SyncStatus != "conflict" || meta.Location != loc || meta.GithubSha != "r1" || !slices.Equal(meta.Tags, []string{"keep"}) {
		t.Fatalf("conflict meta: %#v", meta)
	}
	loaded, _ := m.Load(s.ID)
	if loaded.SyncStatus != "conflict" {
		t.Fatalf("not persisted: %#v", loaded.Meta)
	}
}

func TestCompletePush(t *testing.T) {
	kv := &failIndexKV{MemoryStore: NewMemoryStore()}
	blobs := NewMemoryStore()
	m := NewManager(kv, blobs)
	s := mustCreate(t, m, "p")
	orig := ghLoc("acct", "p.excalidraw", "r1")
	if _, err := m.SetLocation(s.ID, orig); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetTags(s.ID, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	pushed := orig
	pushed.Rev = "r2"

	t.Run("success marks synced and records revision", func(t *testing.T) {
		meta, err := m.CompletePush(s.ID, orig, pushed, s.SceneJSON, []string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		if meta.SyncStatus != "synced" || meta.Location.Rev != "r2" || meta.GithubSha != "r2" || meta.GithubPath != "p.excalidraw" {
			t.Fatalf("meta: %#v", meta)
		}
		if !slices.Equal(meta.Tags, []string{"a", "b"}) {
			t.Fatalf("tags lost: %#v", meta.Tags)
		}
	})

	t.Run("scene edited during push stays modified", func(t *testing.T) {
		edited := `{"type":"excalidraw","elements":[1]}`
		if _, err := m.Save(s.ID, edited); err != nil {
			t.Fatal(err)
		}
		next := pushed
		next.Rev = "r3"
		meta, err := m.CompletePush(s.ID, pushed, next, s.SceneJSON, []string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		if meta.SyncStatus != "modified" || meta.Location.Rev != "r3" {
			t.Fatalf("meta: %#v", meta)
		}
		if scene, _ := blobs.Get(blobKey(s.ID)); scene != edited {
			t.Fatalf("edit overwritten: %s", scene)
		}
		pushed = next
	})

	t.Run("tags edited during push stay modified", func(t *testing.T) {
		scene, _ := blobs.Get(blobKey(s.ID))
		if _, err := m.SetTags(s.ID, []string{"a", "b", "c"}); err != nil {
			t.Fatal(err)
		}
		next := pushed
		next.Rev = "r4"
		meta, err := m.CompletePush(s.ID, pushed, next, scene, []string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		if meta.SyncStatus != "modified" || !slices.Equal(meta.Tags, []string{"a", "b", "c"}) || meta.Location.Rev != "r4" {
			t.Fatalf("meta: %#v", meta)
		}
		pushed = next
	})

	t.Run("unchanged scene and tags is synced", func(t *testing.T) {
		scene, _ := blobs.Get(blobKey(s.ID))
		next := pushed
		next.Rev = "r5"
		meta, err := m.CompletePush(s.ID, pushed, next, scene, []string{"a", "b", "c"})
		if err != nil || meta.SyncStatus != "synced" || meta.Location.Rev != "r5" {
			t.Fatalf("meta: %#v %v", meta, err)
		}
		pushed = next
	})

	t.Run("non-github target clears github fields", func(t *testing.T) {
		scene, _ := blobs.Get(blobKey(s.ID))
		drive := provider.Location{Provider: "gdrive", AccountID: "g", FileID: "f", Rev: "d1"}
		meta, err := m.CompletePush(s.ID, pushed, drive, scene, []string{"a", "b", "c"})
		if err != nil {
			t.Fatal(err)
		}
		if meta.GithubPath != "" || meta.GithubSha != "" || meta.Location != drive || meta.SyncStatus != "synced" {
			t.Fatalf("meta: %#v", meta)
		}
		pushed = drive
	})

	t.Run("changed location rejected", func(t *testing.T) {
		before, _ := m.List()
		stale := ghLoc("acct", "stale.excalidraw", "x")
		_, err := m.CompletePush(s.ID, stale, ghLoc("acct", "stale.excalidraw", "y"), s.SceneJSON, nil)
		if err == nil || !strings.Contains(err.Error(), "location changed") {
			t.Fatalf("err: %v", err)
		}
		after, _ := m.List()
		if after[0].Location != before[0].Location || after[0].SyncStatus != before[0].SyncStatus {
			t.Fatalf("index changed on rejection: %#v", after[0])
		}
	})

	t.Run("unknown session", func(t *testing.T) {
		if _, err := m.CompletePush("missing", orig, pushed, "", nil); !errors.Is(err, provider.ErrNotFound) {
			t.Fatalf("err: %v", err)
		}
	})

	t.Run("index write failure", func(t *testing.T) {
		scene, _ := blobs.Get(blobKey(s.ID))
		next := ghLoc("acct", "q.excalidraw", "z")
		kv.fail = true
		_, err := m.CompletePush(s.ID, pushed, next, scene, []string{"a", "b", "c"})
		kv.fail = false
		if err == nil {
			t.Fatal("expected write failure")
		}
		cur, _ := m.List()
		if cur[0].Location != pushed {
			t.Fatalf("location changed despite failure: %#v", cur[0].Location)
		}
	})
}

func TestCompletePushBlobReadError(t *testing.T) {
	blobs := &failGetStore{MemoryStore: NewMemoryStore()}
	m := NewManager(NewMemoryStore(), blobs)
	s := mustCreate(t, m, "b")
	loc := ghLoc("acct", "b.excalidraw", "r1")
	if _, err := m.SetLocation(s.ID, loc); err != nil {
		t.Fatal(err)
	}
	blobs.key = blobKey(s.ID)
	if _, err := m.CompletePush(s.ID, loc, ghLoc("acct", "b.excalidraw", "r2"), s.SceneJSON, nil); err == nil {
		t.Fatal("expected scene read error")
	}
	cur, _ := m.List()
	if cur[0].Location != loc {
		t.Fatalf("location changed despite read error: %#v", cur[0].Location)
	}
}

func TestLocationOpsReportIndexReadErrors(t *testing.T) {
	kv := NewMemoryStore()
	_ = kv.Set(IndexKey, "[broken")
	m := NewManager(kv, NewMemoryStore())
	loc := provider.Location{Provider: "github"}
	if _, err := m.SetConflict("x", loc); err == nil {
		t.Fatal("SetConflict should fail on corrupt index")
	}
	if _, err := m.CompletePush("x", loc, loc, "", nil); err == nil {
		t.Fatal("CompletePush should fail on corrupt index")
	}
}

func validBackup(id, updated string, tags ...string) BackupSession {
	return BackupSession{
		Meta: Meta{
			ID: id, Title: id, CreatedAt: "2024-01-01T00:00:00Z", UpdatedAt: updated,
			SyncStatus: "local", Tags: tags,
			Location: provider.Location{Provider: "browser", Label: "This browser"},
		},
		SceneJSON: `{"type":"excalidraw","version":2,"elements":[]}`,
	}
}

func TestExportSessions(t *testing.T) {
	kv := NewMemoryStore()
	blobs := NewMemoryStore()
	m := NewManager(kv, blobs)

	empty, err := m.ExportSessions()
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty export: %#v %v", empty, err)
	}

	a := mustCreate(t, m, "a")
	b := mustCreate(t, m, "b")
	edited := `{"type":"excalidraw","elements":[1]}`
	if _, err := m.Save(a.ID, edited); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetTags(a.ID, []string{"t"}); err != nil {
		t.Fatal(err)
	}
	// A missing scene blob falls back to the default scene.
	if err := blobs.Delete(blobKey(b.ID)); err != nil {
		t.Fatal(err)
	}
	out, err := m.ExportSessions()
	if err != nil || len(out) != 2 {
		t.Fatalf("export: %#v %v", out, err)
	}
	if out[0].Meta.ID != a.ID || out[0].SceneJSON != edited || !slices.Equal(out[0].Meta.Tags, []string{"t"}) {
		t.Fatalf("first: %#v", out[0])
	}
	if out[1].Meta.ID != b.ID || out[1].SceneJSON != DefaultScene {
		t.Fatalf("second: %#v", out[1])
	}

	_ = kv.Set(IndexKey, "{bad")
	if _, err := m.ExportSessions(); err == nil {
		t.Fatal("expected index decode error")
	}
}

func TestExportSessionsBlobReadError(t *testing.T) {
	blobs := &failGetStore{MemoryStore: NewMemoryStore()}
	m := NewManager(NewMemoryStore(), blobs)
	s := mustCreate(t, m, "x")
	blobs.key = blobKey(s.ID)
	if _, err := m.ExportSessions(); err == nil {
		t.Fatal("expected blob read error")
	}
}

func TestPreviewImport(t *testing.T) {
	kv := NewMemoryStore()
	m := NewManager(kv, NewMemoryStore())
	existing := mustCreate(t, m, "existing")
	rawBefore, _ := kv.Get(IndexKey)

	newer := validBackup(existing.ID, "2999-01-01T00:00:00Z", "n")
	older := validBackup(existing.ID, "2000-01-01T00:00:00Z")
	fresh := validBackup("fresh-id", "2024-02-02T00:00:00Z")

	t.Run("valid additions and updates", func(t *testing.T) {
		sum, fp, err := m.PreviewImport([]BackupSession{newer, fresh}, false)
		if err != nil || fp == "" {
			t.Fatalf("%v %q", err, fp)
		}
		if sum != (ImportSummary{Added: 1, Updated: 1}) {
			t.Fatalf("summary: %#v", sum)
		}
	})

	t.Run("older duplicate and invalid entries are skipped in merge", func(t *testing.T) {
		badScene := validBackup("bad-scene", "2024-02-02T00:00:00Z")
		badScene.SceneJSON = `{"type":"other"}`
		badID := validBackup("bad/id", "2024-02-02T00:00:00Z")
		badDate := validBackup("bad-date", "yesterday")
		badTags := validBackup("bad-tags", "2024-02-02T00:00:00Z", "")
		dup := fresh
		sum, _, err := m.PreviewImport([]BackupSession{older, badScene, badID, badDate, badTags, fresh, dup}, false)
		if err != nil {
			t.Fatal(err)
		}
		if sum != (ImportSummary{Added: 1, Skipped: 6}) {
			t.Fatalf("summary: %#v", sum)
		}
	})

	t.Run("replace counts deletions", func(t *testing.T) {
		sum, _, err := m.PreviewImport([]BackupSession{fresh}, true)
		if err != nil || sum != (ImportSummary{Added: 1, Deleted: 1}) {
			t.Fatalf("summary: %#v %v", sum, err)
		}
	})

	t.Run("replace rejects invalid input atomically", func(t *testing.T) {
		bad := validBackup("bad-scene", "2024-02-02T00:00:00Z")
		bad.SceneJSON = `not json`
		_, fp, err := m.PreviewImport([]BackupSession{fresh, bad}, true)
		if !errors.Is(err, provider.ErrInvalidInput) || fp != "" {
			t.Fatalf("fp=%q err=%v", fp, err)
		}
		_, _, err = m.PreviewImport([]BackupSession{fresh, fresh}, true)
		if !errors.Is(err, provider.ErrInvalidInput) {
			t.Fatalf("duplicate in replace: %v", err)
		}
	})

	t.Run("fingerprint is stable until workspace changes", func(t *testing.T) {
		_, fp1, err := m.PreviewImport([]BackupSession{fresh}, false)
		if err != nil {
			t.Fatal(err)
		}
		_, fp2, _ := m.PreviewImport(nil, true)
		if fp1 != fp2 {
			t.Fatalf("fingerprint differs for same workspace: %s %s", fp1, fp2)
		}
		if raw, _ := kv.Get(IndexKey); raw != rawBefore {
			t.Fatal("preview mutated the index")
		}
		if _, err := m.Rename(existing.ID, "changed"); err != nil {
			t.Fatal(err)
		}
		_, fp3, _ := m.PreviewImport([]BackupSession{fresh}, false)
		if fp3 == fp1 {
			t.Fatal("fingerprint did not change after workspace edit")
		}
	})

	t.Run("empty input on empty workspace", func(t *testing.T) {
		e := NewManager(NewMemoryStore(), NewMemoryStore())
		sum, fp, err := e.PreviewImport(nil, false)
		if err != nil || sum != (ImportSummary{}) || fp == "" {
			t.Fatalf("%#v %q %v", sum, fp, err)
		}
	})

	t.Run("corrupt index", func(t *testing.T) {
		c := NewMemoryStore()
		_ = c.Set(IndexKey, "{bad")
		if _, _, err := NewManager(c, NewMemoryStore()).PreviewImport(nil, false); err == nil {
			t.Fatal("expected decode error")
		}
	})
}
