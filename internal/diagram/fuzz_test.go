package diagram

import (
	"encoding/json"
	"testing"
)

func FuzzValidate(f *testing.F) {
	for _, seed := range []string{`{"type":"excalidraw","version":2,"elements":[]}`, ``, `{`, `null`, `[]`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, scene []byte) {
		_ = Validate(scene)
	})
}

func FuzzSummarize(f *testing.F) {
	for _, seed := range []string{`{"type":"excalidraw","version":2,"elements":[]}`, ``, `{`, `null`, `[]`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, scene []byte) {
		_, _ = Summarize(scene)
	})
}

func FuzzApply(f *testing.F) {
	scene := []byte(`{"type":"excalidraw","version":2,"elements":[]}`)
	f.Add(scene, []byte(`[{"op":"add_node","node":{"id":"a","label":"A"}}]`))
	f.Add(scene, []byte(`[]`))
	f.Add([]byte(`{`), []byte(``))
	f.Fuzz(func(t *testing.T, scene, opsJSON []byte) {
		var ops []Op
		if json.Unmarshal(opsJSON, &ops) != nil {
			return
		}
		_, _ = Apply(scene, ops)
	})
}

func FuzzBuild(f *testing.F) {
	f.Add("title", "LR", "a", "A", "b", "B", "a", "b")
	f.Add("", "", "", "", "", "", "", "")
	f.Fuzz(func(t *testing.T, title, direction, id1, label1, id2, label2, from, to string) {
		_, _ = Build(Spec{
			Title:     title,
			Direction: direction,
			Nodes:     []Node{{ID: id1, Label: label1}, {ID: id2, Label: label2}},
			Edges:     []Edge{{From: from, To: to}},
		})
	})
}
