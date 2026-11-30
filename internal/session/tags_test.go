package session

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeTags(t *testing.T) {
	tags, err := NormalizeTags([]string{"  Zebra\tTEAM ", "alpha", "zebra team", " É ", strings.Repeat("界", 32), "ALPHA"})
	want := []string{"alpha", "Zebra TEAM", "É", strings.Repeat("界", 32)}
	if err != nil || !reflect.DeepEqual(tags, want) {
		t.Fatalf("got %#v, %v; want %#v", tags, err, want)
	}
	for _, tags := range [][]string{{" "}, {strings.Repeat("界", 33)}, func() []string {
		x := []string{}
		for i := 0; i < 21; i++ {
			x = append(x, fmt.Sprint(i))
		}
		return x
	}()} {
		if _, err := NormalizeTags(tags); err == nil {
			t.Errorf("accepted %#v", tags)
		}
	}
	if tags, err := NormalizeTags(nil); err != nil || tags == nil || len(tags) != 0 {
		t.Fatalf("empty: %#v %v", tags, err)
	}
	duplicates := make([]string, 21)
	for i := range duplicates {
		duplicates[i] = "same"
	}
	if tags, err := NormalizeTags(duplicates); err != nil || len(tags) != 1 {
		t.Fatalf("duplicates: %#v %v", tags, err)
	}
	if tags, err := NormalizeTags([]string{"Σ", "ς"}); err != nil || !reflect.DeepEqual(tags, []string{"Σ"}) {
		t.Fatalf("unicode folding: %#v %v", tags, err)
	}
}

func TestLegacyTagsAndMarshal(t *testing.T) {
	kv, blobs := NewMemoryStore(), NewMemoryStore()
	if err := kv.Set(IndexKey, `[{"id":"old","title":"legacy","syncStatus":"local"}]`); err != nil {
		t.Fatal(err)
	}
	if err := blobs.Set(blobKey("old"), DefaultScene); err != nil {
		t.Fatal(err)
	}
	m := NewManager(kv, blobs)
	s, err := m.Load("old")
	if err != nil || s.Tags == nil || len(s.Tags) != 0 {
		t.Fatalf("legacy: %#v %v", s, err)
	}
	for _, value := range []any{s, s.Meta, Meta{}, Session{}} {
		b, err := json.Marshal(value)
		if err != nil || !strings.Contains(string(b), `"tags":[]`) {
			t.Fatalf("marshal %s: %v", b, err)
		}
		if _, ok := value.(Session); ok && !strings.Contains(string(b), `"sceneJSON":`) {
			t.Fatalf("missing scene: %s", b)
		}
	}
}

func TestSetAndListTags(t *testing.T) {
	m := NewManager(NewMemoryStore(), NewMemoryStore())
	empty, err := m.ListTags()
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty list: %#v %v", empty, err)
	}
	a, err := m.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Create("b")
	if err != nil {
		t.Fatal(err)
	}
	meta, err := m.SetTags(a.ID, []string{"Zeta", "alpha"})
	if err != nil || meta.SyncStatus != "local" || meta.UpdatedAt == a.UpdatedAt {
		t.Fatalf("local tags: %#v %v", meta, err)
	}
	if err := m.MarkPushed(a.ID, "a", "sha", a.SceneJSON, meta.Tags); err != nil {
		t.Fatal(err)
	}
	meta, err = m.SetTags(a.ID, []string{"ALPHA", "Zeta"})
	if err != nil || meta.SyncStatus != "modified" {
		t.Fatalf("synced tags: %#v %v", meta, err)
	}
	if _, err := m.SetTags(b.ID, []string{"alpha", "Beta"}); err != nil {
		t.Fatal(err)
	}
	counts, err := m.ListTags()
	want := []TagCount{{"ALPHA", 2}, {"Beta", 1}, {"Zeta", 1}}
	if err != nil || !reflect.DeepEqual(counts, want) {
		t.Fatalf("counts: %#v %v", counts, err)
	}
	meta, err = m.Save(a.ID, `{"type":"excalidraw","elements":[1]}`)
	if err != nil || !reflect.DeepEqual(meta.Tags, []string{"ALPHA", "Zeta"}) {
		t.Fatalf("save lost tags: %#v %v", meta, err)
	}
	if _, err := m.SetTags("missing", []string{"tag"}); err == nil {
		t.Fatal("missing id accepted")
	}
}

func TestMarkPushedDetectsConcurrentTagChanges(t *testing.T) {
	m := NewManager(NewMemoryStore(), NewMemoryStore())
	s, err := m.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetTags(s.ID, []string{"new"}); err != nil {
		t.Fatal(err)
	}
	if err := m.MarkPushed(s.ID, "a", "sha", s.SceneJSON, s.Tags); err != nil {
		t.Fatal(err)
	}
	got, err := m.Load(s.ID)
	if err != nil || got.SyncStatus != "modified" {
		t.Fatalf("concurrent tags: %#v %v", got, err)
	}
}
