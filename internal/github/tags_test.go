package github

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/yuseferi/drawvault/internal/session"
)

func TestPushTagsAndConcurrentEdits(t *testing.T) {
	m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
	s, err := m.Create("A")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetTags(s.ID, []string{" Zebra ", "alpha"}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"sha":"old"}`)
			return
		}
		var body struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(body.Content)
		var doc map[string]json.RawMessage
		if err != nil || json.Unmarshal(decoded, &doc) != nil {
			t.Errorf("bad scene: %s %v", decoded, err)
			return
		}
		if string(doc["elements"]) != "[]" || string(doc["type"]) != `"excalidraw"` {
			t.Errorf("lost scene data: %s", decoded)
		}
		if calls.Add(1) == 1 {
			var metadata struct {
				Tags []string `json:"tags"`
			}
			if err := json.Unmarshal(doc["drawvault"], &metadata); err != nil || !reflect.DeepEqual(metadata.Tags, []string{"alpha", "Zebra"}) {
				t.Errorf("metadata: %#v %v", metadata, err)
			}
			if _, err := m.SetTags(s.ID, []string{"changed"}); err != nil {
				t.Error(err)
			}
		} else if _, ok := doc["drawvault"]; ok {
			t.Errorf("empty tags included: %s", decoded)
		}
		fmt.Fprint(w, `{"content":{"sha":"new"},"commit":{}}`)
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), m)
	cfg := session.Config{Owner: "o", Repo: "r", Branch: "main"}
	if _, err := c.Push(cfg, s.ID); err != nil {
		t.Fatal(err)
	}
	got, err := m.Load(s.ID)
	if err != nil || got.SyncStatus != "modified" || got.SceneJSON != s.SceneJSON {
		t.Fatalf("after concurrent push: %#v %v", got, err)
	}
	if _, err := m.SetTags(s.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Push(cfg, s.ID); err != nil {
		t.Fatal(err)
	}
	got, err = m.Load(s.ID)
	if err != nil || got.SyncStatus != "synced" {
		t.Fatalf("second push: %#v %v", got, err)
	}
}

func TestPullTagsOverwrite(t *testing.T) {
	m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
	var scene atomic.Value
	scene.Store(`{"type":"excalidraw","elements":[],"drawvault":{"tags":["  Project\tA ","project a","Z"]}}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encoded := base64.StdEncoding.EncodeToString([]byte(scene.Load().(string)))
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "abc", "encoding": "base64", "content": encoded})
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), m)
	cfg := session.Config{Owner: "o", Repo: "r", Branch: "main"}
	s, err := c.Pull(cfg, "diagrams/a.excalidraw")
	if err != nil || !reflect.DeepEqual(s.Tags, []string{"Project A", "Z"}) || s.SyncStatus != "synced" {
		t.Fatalf("initial pull: %#v %v", s, err)
	}
	if _, err := m.SetTags(s.ID, []string{"local"}); err != nil {
		t.Fatal(err)
	}
	scene.Store(`{"type":"excalidraw","elements":[],"drawvault":{"tags":["remote"]}}`)
	updated, err := c.Pull(cfg, "diagrams/a.excalidraw")
	if err != nil || updated.ID != s.ID || !reflect.DeepEqual(updated.Tags, []string{"remote"}) || updated.SyncStatus != "synced" {
		t.Fatalf("replace tags: %#v %v", updated, err)
	}
	if _, err := m.SetTags(s.ID, []string{"local again"}); err != nil {
		t.Fatal(err)
	}
	scene.Store(`{"type":"excalidraw","elements":[]}`)
	updated, err = c.Pull(cfg, "diagrams/a.excalidraw")
	if err != nil || updated.ID != s.ID || updated.Tags == nil || len(updated.Tags) != 0 || updated.SyncStatus != "synced" {
		t.Fatalf("overwrite: %#v %v", updated, err)
	}
	scene.Store(`{"type":"excalidraw","drawvault":{"tags":[""]}}`)
	if _, err := c.Pull(cfg, "diagrams/a.excalidraw"); err == nil {
		t.Fatal("accepted invalid remote tags")
	}
	stored, err := m.Load(s.ID)
	if err != nil || stored.SceneJSON != updated.SceneJSON {
		t.Fatalf("invalid pull modified session: %#v %v", stored, err)
	}
}

func TestPullLegacyTagsAndPreferDrawvault(t *testing.T) {
	m := session.NewManager(session.NewMemoryStore(), session.NewMemoryStore())
	var scene atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encoded := base64.StdEncoding.EncodeToString([]byte(scene.Load().(string)))
		_ = json.NewEncoder(w).Encode(map[string]string{"sha": "abc", "encoding": "base64", "content": encoded})
	}))
	defer server.Close()
	c := NewClient(server.URL, server.Client(), m)
	cfg := session.Config{Owner: "o", Repo: "r", Branch: "main"}
	tests := []struct {
		name, scene string
		want        []string
	}{
		{"legacy fallback", `{"type":"excalidraw","goexcali":{"tags":["legacy"]}}`, []string{"legacy"}},
		{"fallback when new tags absent", `{"type":"excalidraw","drawvault":{"other":true},"goexcali":{"tags":["legacy"]}}`, []string{"legacy"}},
		{"new metadata", `{"type":"excalidraw","drawvault":{"tags":["new"]}}`, []string{"new"}},
		{"new preferred", `{"type":"excalidraw","drawvault":{"tags":["new"]},"goexcali":{"tags":["legacy"]}}`, []string{"new"}},
		{"empty new preferred", `{"type":"excalidraw","drawvault":{"tags":[]},"goexcali":{"tags":["legacy"]}}`, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scene.Store(tt.scene)
			got, err := c.Pull(cfg, "diagrams/a.excalidraw")
			if err != nil || !reflect.DeepEqual(got.Tags, tt.want) {
				t.Fatalf("tags: %#v, error: %v; want %#v", got.Tags, err, tt.want)
			}
		})
	}
}

func TestSceneWithTagsRemovesLegacyTags(t *testing.T) {
	for _, tags := range [][]string{{"new"}, nil} {
		scene := `{"goexcali":{"other":{"a":1},"tags":["old"]},"drawvault":{"other":true,"tags":["old"]}}`
		got, err := sceneWithTags(scene, tags)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]map[string]json.RawMessage
		if err := json.Unmarshal([]byte(got), &doc); err != nil {
			t.Fatal(err)
		}
		if _, ok := doc["goexcali"]["tags"]; ok || string(doc["goexcali"]["other"]) != `{"a":1}` || string(doc["drawvault"]["other"]) != `true` {
			t.Fatalf("legacy or unrelated metadata changed: %s", got)
		}
		newTags, ok := doc["drawvault"]["tags"]
		if (len(tags) > 0 && string(newTags) != `["new"]`) || (len(tags) == 0 && ok) {
			t.Fatalf("incorrect tags: %s", got)
		}
	}
}

func TestSceneWithTagsPreservesOtherMetadata(t *testing.T) {
	scene := `{"type":"excalidraw","elements":[{"x":12345678901234567890}],"drawvault":{"other":{"a":1},"tags":["old"]}}`
	got, err := sceneWithTags(scene, []string{"new"})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
	if string(doc["elements"]) != `[{"x":12345678901234567890}]` {
		t.Fatalf("elements changed: %s", doc["elements"])
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(doc["drawvault"], &metadata); err != nil || string(metadata["other"]) != `{"a":1}` || string(metadata["tags"]) != `["new"]` {
		t.Fatalf("metadata changed: %s, %v", doc["drawvault"], err)
	}
}
