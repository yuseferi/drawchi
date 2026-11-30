package diagram

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func sampleSpec() Spec {
	return Spec{Title: "Service architecture", Direction: "LR", Groups: []Group{{ID: "clients", Label: "Clients"}, {ID: "backend", Label: "Backend"}}, Nodes: []Node{{ID: "web", Label: "Web app", Color: "blue", Group: "clients"}, {ID: "mobile", Label: "Mobile app", Color: "blue", Group: "clients"}, {ID: "gateway", Label: "API gateway", Color: "violet", Group: "backend"}, {ID: "auth", Label: "Identity", Shape: "ellipse", Color: "yellow", Group: "backend"}, {ID: "service", Label: "Application service", Color: "green", Group: "backend"}, {ID: "database", Label: "Database", Shape: "diamond", Color: "orange", Group: "backend"}}, Edges: []Edge{{From: "web", To: "gateway"}, {From: "mobile", To: "gateway"}, {From: "gateway", To: "auth", Label: "authenticate", Style: "dashed"}, {From: "gateway", To: "service"}, {From: "service", To: "database", Label: "query"}}}
}

func TestBuildSummary(t *testing.T) {
	spec := sampleSpec()
	a, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(spec)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("build is not deterministic", err)
	}
	if err := Validate(a); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Type     string    `json:"type"`
		Version  int       `json:"version"`
		Source   string    `json:"source"`
		Elements []element `json:"elements"`
	}
	if err := json.Unmarshal(a, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Type != "excalidraw" || doc.Version != 2 || doc.Source != "drawvault" {
		t.Fatal(doc)
	}
	last := ""
	for _, e := range doc.Elements {
		idx := str(e, "index")
		if idx <= last {
			t.Fatalf("invalid index order %q after %q", idx, last)
		}
		last = idx
		for _, key := range []string{"seed", "version", "versionNonce", "boundElements", "updated", "frameId", "groupIds"} {
			if _, ok := e[key]; !ok {
				t.Fatalf("%s missing %s", str(e, "id"), key)
			}
		}
	}
	s, err := Summarize(a)
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != spec.Title || len(s.Nodes) != len(spec.Nodes) || len(s.Edges) != len(spec.Edges) || len(s.FreeText) != 0 {
		t.Fatalf("summary: %+v", s)
	}
	for i, n := range spec.Nodes {
		shape := n.Shape
		if shape == "" {
			shape = "rectangle"
		}
		got := s.Nodes[i]
		if got.ID != n.ID || got.Label != n.Label || got.Shape != shape || got.Color != n.Color || got.Group != n.Group {
			t.Fatalf("node: %+v versus %+v", got, n)
		}
	}
	for i, e := range spec.Edges {
		got := s.Edges[i]
		if got.From != e.From || got.To != e.To || got.Label != e.Label {
			t.Fatalf("edge: %+v versus %+v", got, e)
		}
	}
	if !strings.Contains(s.Markdown(), "## Nodes") || !strings.Contains(s.Markdown(), "authenticate") || !strings.Contains(s.Mermaid(), "graph LR") || !strings.Contains(s.Mermaid(), "authenticate") {
		t.Fatal("missing markdown/mermaid content")
	}
}
func TestInvalid(t *testing.T) {
	tests := []Spec{{Nodes: []Node{{ID: "x"}, {ID: "x"}}}, {Nodes: []Node{{ID: "x"}}, Edges: []Edge{{From: "x", To: "missing"}}}, {Nodes: []Node{{ID: "x", Shape: "star"}}}, {Nodes: []Node{{ID: "x", Color: "pink"}}}, {Nodes: []Node{{ID: "x"}}, Edges: []Edge{{From: "x", To: "x", Style: "wavy"}}}}
	for _, s := range tests {
		if _, err := Build(s); !errors.Is(err, ErrInvalidSpec) {
			t.Fatalf("expected invalid spec: %v", err)
		}
	}
	for _, s := range []string{"{}", `{"type":"excalidraw","elements":null}`, `{"type":"other","elements":[]}`} {
		if Validate([]byte(s)) == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}
func TestHandSceneAndApply(t *testing.T) {
	input, err := os.ReadFile(filepath.Join("testdata", "hand.excalidraw"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Summarize(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Nodes) != 2 || len(s.Edges) != 1 || s.Nodes[0].Label != "Alpha" || s.Edges[0].Label != "uses" || s.Edges[0].From != "a" || s.Edges[0].To != "b" {
		t.Fatalf("bad summary %+v", s)
	}
	ops := []Op{{Op: "relabel", ID: "a", Label: "Renamed"}, {Op: "recolor", ID: "a", Color: "red"}, {Op: "add_node", Node: &Node{ID: "c", Label: "Gamma"}}, {Op: "add_edge", Edge: &Edge{From: "b", To: "c"}}}
	out, err := Apply(input, ops)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`{ "id":"pen", "type":"freedraw", "points":[[0,0],[9,9]], "index":"a6", "customFuture": [1, {"z": true}] }`)) {
		t.Fatalf("untouched object altered: %s", out)
	}
	sum, err := Summarize(out)
	if err != nil || len(sum.Nodes) != 3 || len(sum.Edges) != 2 || sum.Nodes[0].Label != "Renamed" || sum.Nodes[0].Color != "red" {
		t.Fatalf("bad edit %+v %v", sum, err)
	}
	var d struct {
		Elements []element      `json:"elements"`
		Extra    map[string]any `json:"extraDoc"`
	}
	if err = json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	if d.Elements[0]["mystery"] == nil || num(d.Elements[0], "version") != 2 || d.Extra["keep"] != true {
		t.Fatal("lost fields or version")
	}
	var b, c element
	for _, v := range d.Elements {
		if str(v, "id") == "b" {
			b = v
		}
		if sceneID(v) == "c" {
			c = v
		}
	}
	if num(c, "x") != num(b, "x")+num(b, "width")+140 {
		t.Fatal("new node not near connected neighbour")
	}
	out, err = Apply(out, []Op{{Op: "remove_node", ID: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	sum, err = Summarize(out)
	if err != nil || len(sum.Nodes) != 2 || len(sum.Edges) != 0 {
		t.Fatalf("cascade %+v %v", sum, err)
	}
	if !bytes.Contains(out, []byte(`"id":"pen"`)) {
		t.Fatal("freedraw lost")
	}
	if _, err = Apply(out, []Op{{Op: "remove_node", ID: "missing"}}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
func TestHandReverseBindingsAndFreeText(t *testing.T) {
	input := []byte(`{"type":"excalidraw","elements":[{"id":"box","type":"rectangle","backgroundColor":"transparent","boundElements":[{"id":"label","type":"text"}]},{"id":"label","type":"text","text":"Reverse"},{"id":"free","type":"text","text":"Notes"},{"id":"arrow","type":"arrow"},{"id":"gone","type":"rectangle","isDeleted":true}]}`)
	s, err := Summarize(input)
	if err != nil {
		t.Fatal(err)
	}
	if s.Nodes[0].Label != "Reverse" || !reflect.DeepEqual(s.FreeText, []string{"Notes"}) || len(s.Edges) != 1 || s.Edges[0].From != "" || s.Edges[0].To != "" || s.Counts["rectangle"] != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestCyclesTextAndRemoveEdge(t *testing.T) {
	spec := Spec{Direction: "TB", Nodes: []Node{{ID: "a", Label: "A long label that should wrap over multiple lines", Color: "violet"}, {ID: "b", Label: "Text node", Shape: "text", Color: "yellow"}}, Edges: []Edge{{From: "a", To: "b", Arrows: "both"}, {From: "b", To: "a", Arrows: "none"}}}
	scene, err := Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Summarize(scene)
	if err != nil || len(s.Nodes) != 2 || s.Nodes[0].Label != spec.Nodes[0].Label || s.Nodes[1].Shape != "text" || s.Nodes[1].Color != "yellow" || len(s.Edges) != 2 {
		t.Fatalf("round trip: %+v, %v", s, err)
	}
	_, es, err := parseScene(scene)
	if err != nil {
		t.Fatal(err)
	}
	var a, b element
	for _, e := range es {
		switch sceneID(e) {
		case "a":
			a = e
		case "b":
			b = e
		}
	}
	if num(b, "y") <= num(a, "y") {
		t.Fatal("top-to-bottom layout did not rank cycle")
	}
	updated, err := Apply(scene, []Op{{Op: "remove_edge", Edge: &Edge{From: "a", To: "b"}}, {Op: "set_title", Label: "New heading"}})
	if err != nil {
		t.Fatal(err)
	}
	s, err = Summarize(updated)
	if err != nil || len(s.Edges) != 1 || s.Edges[0].From != "b" || s.Title != "New heading" {
		t.Fatalf("after edits: %+v, %v", s, err)
	}
}

func TestApplyPreservesUnknownIntegerAndReferences(t *testing.T) {
	input := []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"rectangle","version":1,"updated":1,"boundElements":[{"id":"missing","type":"arrow"}],"unknownLarge":9007199254740993},{"id":"b","type":"rectangle","version":1,"updated":1},{"id":"ab","type":"arrow","startBinding":{"elementId":"a"},"endBinding":{"elementId":"b"}}]}`)
	out, err := Apply(input, []Op{{Op: "recolor", ID: "a", Color: "blue"}, {Op: "remove_node", ID: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`"unknownLarge":9007199254740993`)) || !bytes.Contains(out, []byte(`"id":"missing"`)) {
		t.Fatalf("unknown data lost: %s", out)
	}
}

// Set DRAWVAULT_WRITE_SAMPLE=1 when intentionally regenerating the visual fixture.
func TestGenerateSample(t *testing.T) {
	if os.Getenv("DRAWVAULT_WRITE_SAMPLE") != "1" {
		return
	}
	data, err := Build(sampleSpec())
	if err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err = json.Indent(&pretty, data, "", "  "); err != nil {
		t.Fatal(err)
	}
	pretty.WriteByte('\n')
	if err = os.WriteFile(filepath.Join("testdata", "sample.excalidraw"), pretty.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}
