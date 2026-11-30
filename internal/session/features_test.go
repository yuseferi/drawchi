package session

import (
	"errors"
	"strings"
	"testing"

	"github.com/yuseferi/drawvault/internal/provider"
)

func TestSearchAndThumbnails(t *testing.T) {
	s := NewMemoryStore()
	m := NewManager(s, s)
	title, _ := m.Create("Café diagram")
	tag, _ := m.Create("tags")
	_, _ = m.SetTags(tag.ID, []string{"cafe"})
	text, _ := m.Create("text")
	scene := `{"type":"excalidraw","version":2,"elements":[{"type":"rectangle","text":"cafe"},{"type":"text","isDeleted":true,"text":"cafe"},{"type":"text","containerId":"shape","originalText":"` + strings.Repeat("x", 80) + ` café ` + strings.Repeat("y", 100) + `"}]}`
	if _, err := m.Save(text.ID, scene); err != nil {
		t.Fatal(err)
	}
	deleted, _ := m.Create("deleted")
	_, _ = m.Save(deleted.ID, `{"type":"excalidraw","elements":[{"type":"text","text":"cafe","isDeleted":true}]}`)
	hits, err := m.Search("CAFE")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 3 || hits[0].SessionID != title.ID || hits[1].SessionID != tag.ID || hits[2].SessionID != text.ID {
		t.Fatalf("ranking: %+v", hits)
	}
	if !strings.Contains(hits[2].Snippet, "café") || !strings.HasPrefix(hits[2].Snippet, "…") || !strings.HasSuffix(hits[2].Snippet, "…") {
		t.Fatal(hits[2].Snippet)
	}
	if hits, _ = m.Search("   "); len(hits) != 0 {
		t.Fatal(hits)
	}
	if err := m.SetThumbnail(text.ID, "bad"); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := m.SetThumbnail(text.ID, "<svg"+strings.Repeat("x", 65533)); !errors.Is(err, provider.ErrInvalidInput) {
		t.Fatal(err)
	}
	if err := m.SetThumbnail(text.ID, "<svg/>"); err != nil {
		t.Fatal(err)
	}
	_, _ = m.Save(text.ID, scene)
	thumbs, _ := m.GetThumbnails([]string{text.ID})
	if thumbs[text.ID] == "" {
		t.Fatal("unchanged save invalidated")
	}
	_, _ = m.Save(text.ID, DefaultScene)
	thumbs, _ = m.GetThumbnails([]string{text.ID})
	if len(thumbs) != 0 {
		t.Fatal(thumbs)
	}
	_ = m.SetThumbnail(text.ID, "<svg/>")
	_ = m.Delete(text.ID)
	thumbs, _ = m.GetThumbnails([]string{text.ID})
	if len(thumbs) != 0 {
		t.Fatal(thumbs)
	}
}

func TestSearchLatinFolding(t *testing.T) {
	store := NewMemoryStore()
	m := NewManager(store, store)
	words := []struct {
		value string
		query string
	}{
		{"café", "cafe"}, {"École", "ecole"}, {"München", "MUNCHEN"},
		{"niño", "nino"}, {"façade", "facade"}, {"smør", "smor"},
		{"Straße", "STRASSE"}, {"Æther", "aether"}, {"cœur", "coeur"},
		{"Łódź", "lodz"}, {"đàn", "dan"}, {"cafe\u0301", "café"},
		{"Žůžo", "zuzo"},
	}
	for _, word := range words {
		s, err := m.Create(word.value)
		if err != nil {
			t.Fatal(err)
		}
		hits, err := m.Search(word.query)
		found := false
		for _, hit := range hits {
			if hit.SessionID == s.ID {
				found = true
			}
		}
		if err != nil || !found {
			t.Errorf("search %q for %q: %+v, %v", word.query, word.value, hits, err)
		}
	}
	// Expanded characters must still map snippet offsets to original runes.
	s, err := m.Create("snippet")
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Save(s.ID, `{"type":"excalidraw","elements":[{"type":"text","text":"before Straße after"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := m.Search("strasse")
	if err != nil || len(hits) != 2 || hits[1].Snippet != "before Straße after" {
		t.Fatalf("expanded snippet: %+v, %v", hits, err)
	}
}

func TestImportSessionsMergeReplace(t *testing.T) {
	s := NewMemoryStore()
	m := NewManager(s, s)
	a, _ := m.Create("old")
	b, _ := m.Create("remove")
	newer := a.Meta
	newer.UpdatedAt = "2099-01-01T00:00:00Z"
	newer.Title = "new"
	newer.Tags = []string{" A  B ", "a b"}
	older := b.Meta
	older.UpdatedAt = "2000-01-01T00:00:00Z"
	invalid := newer
	invalid.ID = "bad"
	_ = m.SetThumbnail(a.ID, "<svg/>")
	in := []BackupSession{{newer, DefaultScene}, {older, DefaultScene}, {invalid, "{}"}}
	sum, err := m.ImportSessions(in, false)
	if err != nil || sum.Updated != 1 || sum.Skipped != 2 {
		t.Fatalf("%+v %v", sum, err)
	}
	got, _ := m.Load(a.ID)
	if got.Title != "new" || len(got.Tags) != 1 || got.Tags[0] != "A B" {
		t.Fatal(got)
	}
	thumb, _ := m.GetThumbnails([]string{a.ID})
	if len(thumb) != 0 {
		t.Fatal(thumb)
	}
	_ = m.SetThumbnail(b.ID, "<svg/>")
	sum, err = m.ImportSessions([]BackupSession{{newer, DefaultScene}}, true)
	if err != nil || sum.Updated != 1 {
		t.Fatalf("%+v %v", sum, err)
	}
	items, _ := m.List()
	if len(items) != 1 || items[0].ID != a.ID {
		t.Fatal(items)
	}
	thumb, _ = m.GetThumbnails([]string{b.ID})
	if len(thumb) != 0 {
		t.Fatal(thumb)
	}
}

func TestThumbnailRemoteAndRestore(t *testing.T) {
	s := NewMemoryStore()
	m := NewManager(s, s)
	a, _ := m.Create("remote")
	loc := provider.Location{Provider: "github", AccountID: "a"}
	if _, err := m.SetLocation(a.ID, loc); err != nil {
		t.Fatal(err)
	}
	for _, action := range []func() error{
		func() error { _, e := m.ReplaceRemote(a.ID, loc, DefaultScene, nil); return e },
		func() error { _, e := m.RestoreRevision(a.ID, loc, DefaultScene, nil); return e },
	} {
		if err := m.SetThumbnail(a.ID, "<svg/>"); err != nil {
			t.Fatal(err)
		}
		if err := action(); err != nil {
			t.Fatal(err)
		}
		thumbs, err := m.GetThumbnails([]string{a.ID})
		if err != nil || len(thumbs) != 0 {
			t.Fatalf("%v %v", thumbs, err)
		}
	}
}

func TestReplaceImportIsAllOrNothing(t *testing.T) {
	m := NewManager(NewMemoryStore(), NewMemoryStore())
	keep, err := m.Create("Keep me")
	if err != nil {
		t.Fatal(err)
	}
	good := BackupSession{Meta: Meta{ID: "abc", Title: "ok", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}, SceneJSON: DefaultScene}
	for name, bad := range map[string]BackupSession{
		"bad scene":  {Meta: Meta{ID: "x1", CreatedAt: good.Meta.CreatedAt, UpdatedAt: good.Meta.UpdatedAt}, SceneJSON: `{"type":"excalidraw","version":2,"elements":"bad"}`},
		"path id":    {Meta: Meta{ID: "../etc", CreatedAt: good.Meta.CreatedAt, UpdatedAt: good.Meta.UpdatedAt}, SceneJSON: DefaultScene},
		"control id": {Meta: Meta{ID: "a\x00b", CreatedAt: good.Meta.CreatedAt, UpdatedAt: good.Meta.UpdatedAt}, SceneJSON: DefaultScene},
		"duplicate":  good,
	} {
		input := []BackupSession{good, bad}
		if _, err := m.ImportSessions(input, true); err == nil {
			t.Errorf("%s: replace import succeeded", name)
		}
		if _, err := m.Load(keep.ID); err != nil {
			t.Fatalf("%s: existing session deleted: %v", name, err)
		}
	}
	s, err := m.ImportSessions([]BackupSession{{Meta: Meta{ID: "p1", CreatedAt: good.Meta.CreatedAt, UpdatedAt: good.Meta.UpdatedAt, SyncStatus: "weird", Location: provider.Location{Provider: "ftp"}}, SceneJSON: DefaultScene}}, false)
	if err != nil || s.Added != 1 {
		t.Fatal(s, err)
	}
	got, _ := m.Load("p1")
	if got.Location.Provider != "browser" || got.SyncStatus != "local" {
		t.Fatalf("untrusted meta kept: %+v", got.Meta)
	}
}
