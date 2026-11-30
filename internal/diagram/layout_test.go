package diagram

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func assertGeometry(t *testing.T, scene []byte, labels bool) {
	t.Helper()
	_, es, err := parseScene(scene)
	if err != nil {
		t.Fatal(err)
	}
	var nodes, groups, edgeLabels []element
	arrows := map[string]bool{}
	for _, e := range es {
		if deleted(e) {
			continue
		}
		if str(e, "type") == "arrow" {
			arrows[str(e, "id")] = true
		}
	}
	for _, e := range es {
		if deleted(e) {
			continue
		}
		m := object(e["customData"])
		if str(m, "drawvaultGroupContainer") != "" {
			groups = append(groups, e)
			continue
		}
		if str(m, "drawvaultId") != "" {
			nodes = append(nodes, e)
			continue
		}
		if str(e, "type") == "text" && arrows[str(e, "containerId")] {
			edgeLabels = append(edgeLabels, e)
		}
	}
	for i, a := range nodes {
		for _, b := range nodes[i+1:] {
			if bounds(a).intersects(bounds(b)) {
				t.Errorf("node overlap %s and %s", sceneID(a), sceneID(b))
			}
		}
	}
	for i, a := range groups {
		for _, b := range groups[i+1:] {
			if bounds(a).expanded(20).intersects(bounds(b).expanded(20)) {
				t.Errorf("groups overlap or less than 40px apart: %s %s", str(a, "id"), str(b, "id"))
			}
		}
	}
	if labels {
		for _, label := range edgeLabels {
			for _, n := range nodes {
				if bounds(label).intersects(bounds(n)) {
					t.Errorf("edge label %q overlaps node %q", str(label, "text"), sceneID(n))
				}
			}
		}
	}
	for _, e := range es {
		m := object(e["customData"])
		gid := str(m, "drawvaultGroup")
		if gid == "" {
			continue
		}
		for _, g := range groups {
			if str(object(g["customData"]), "drawvaultGroupContainer") != gid {
				continue
			}
			r, b := bounds(e), bounds(g)
			if r.x < b.x+30 || r.right() > b.right()-30 || r.y < b.y+60 || r.bottom() > b.bottom()-30 {
				t.Errorf("group %s lacks member padding", gid)
			}
		}
	}
	for _, label := range es {
		gid := str(object(label["customData"]), "drawvaultGroupLabel")
		if gid == "" {
			continue
		}
		for _, g := range groups {
			if str(object(g["customData"]), "drawvaultGroupContainer") != gid {
				continue
			}
			box, outer := bounds(label), bounds(g)
			if box.x < outer.x || box.y < outer.y || box.right() > outer.right() || box.bottom() > outer.bottom() {
				t.Errorf("group label outside %s", gid)
			}
			for _, node := range nodes {
				if str(object(node["customData"]), "drawvaultGroup") == gid && box.bottom()+20 > bounds(node).y {
					t.Errorf("group label too close to node %s", sceneID(node))
				}
			}
		}
	}
	for _, e := range es {
		if yes, _ := object(e["customData"])["drawvaultTitle"].(bool); !yes {
			continue
		}
		titleBottom := bounds(e).bottom()
		for _, other := range es {
			if e["id"] == other["id"] || deleted(other) {
				continue
			}
			if num(other, "y") < titleBottom+40 {
				t.Errorf("title has insufficient clearance to %s", str(other, "id"))
			}
		}
	}
}

func checkoutSpec() Spec {
	return Spec{Title: "Checkout flow", Direction: "LR", Groups: []Group{{ID: "be", Label: "Backend"}}, Nodes: []Node{{ID: "web", Label: "Web"}, {ID: "api", Label: "API", Group: "be"}, {ID: "pay", Label: "Payments", Shape: "diamond", Group: "be"}, {ID: "db", Label: "Database", Shape: "ellipse"}}, Edges: []Edge{{From: "web", To: "api", Label: "HTTPS"}, {From: "api", To: "pay"}, {From: "api", To: "db", Style: "dashed"}}}
}

func TestLayoutRegressions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		spec     Spec
		neighbor string
	}{{"checkout", checkoutSpec(), "api"}, {"sample", sampleSpec(), "gateway"}} {
		t.Run(tc.name, func(t *testing.T) {
			scene, err := Build(tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			assertGeometry(t, scene, true)
			out, err := Apply(scene, []Op{{Op: "add_node", Node: &Node{ID: "cache", Label: "Redis"}}, {Op: "add_edge", Edge: &Edge{From: tc.neighbor, To: "cache"}}})
			if err != nil {
				t.Fatal(err)
			}
			assertGeometry(t, out, false)
		})
	}
	fixture, err := os.ReadFile(filepath.Join("testdata", "sample.excalidraw"))
	if err != nil {
		t.Fatal(err)
	}
	assertGeometry(t, fixture, true)
}

func TestGroupExtension(t *testing.T) {
	s := Spec{Groups: []Group{{ID: "g", Label: "Group"}}, Nodes: []Node{{ID: "a", Label: "A", Group: "g"}, {ID: "b", Label: "B", Group: "g"}}, Edges: []Edge{{From: "a", To: "b"}}}
	input, err := Build(s)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Apply(input, []Op{{Op: "add_node", Node: &Node{ID: "c", Label: "C", Group: "g"}}, {Op: "add_edge", Edge: &Edge{From: "a", To: "c"}}})
	if err != nil {
		t.Fatal(err)
	}
	assertGeometry(t, out, false)
	_, before, _ := parseScene(input)
	_, after, _ := parseScene(out)
	var a, b element
	for _, e := range before {
		if str(object(e["customData"]), "drawvaultGroupContainer") == "g" {
			a = e
		}
	}
	for _, e := range after {
		if str(object(e["customData"]), "drawvaultGroupContainer") == "g" {
			b = e
		}
	}
	if a == nil || b == nil || bounds(b).h <= bounds(a).h || num(b, "version") != num(a, "version")+1 {
		t.Fatalf("group not extended: %v %v", a, b)
	}
}

func TestGroupExtensionWithNeighbors(t *testing.T) {
	s := checkoutSpec()
	scene, err := Build(s)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Apply(scene, []Op{{Op: "add_node", Node: &Node{ID: "cache", Label: "Redis", Group: "be"}}, {Op: "add_edge", Edge: &Edge{From: "api", To: "cache"}}})
	if err != nil {
		t.Fatal(err)
	}
	assertGeometry(t, out, false)
}

func TestLabelRoutingAroundIntermediateNode(t *testing.T) {
	s := Spec{Nodes: []Node{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}}, Edges: []Edge{{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "a", To: "c", Label: "Bypass"}}}
	scene, err := Build(s)
	if err != nil {
		t.Fatal(err)
	}
	assertGeometry(t, scene, true)
	_, es, _ := parseScene(scene)
	for _, e := range es {
		if str(e, "type") == "arrow" && str(object(e["customData"]), "drawvaultEdge") == "a->c" {
			points, _ := e["points"].([]any)
			if len(points) != 3 {
				t.Fatalf("label did not route around intermediate node: %v", e)
			}
			var mid element
			for _, n := range es {
				if sceneID(n) == "b" {
					mid = n
					break
				}
			}
			p0 := points[0].([]any)
			p1 := points[1].([]any)
			p2 := points[2].([]any)
			coords := func(p []any) point {
				v := element{"x": p[0], "y": p[1]}
				return point{num(e, "x") + num(v, "x"), num(e, "y") + num(v, "y")}
			}
			if segmentIntersects(coords(p0), coords(p1), bounds(mid)) || segmentIntersects(coords(p1), coords(p2), bounds(mid)) {
				t.Fatal("bent arrow crosses intermediate node")
			}
			return
		}
	}
	t.Fatal("missing arrow")
}

func TestAddedEdgeStraightAndBound(t *testing.T) {
	for _, s := range []Spec{checkoutSpec(), {Nodes: []Node{{ID: "api", Label: "API"}}}} {
		scene, err := Build(s)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Apply(scene, []Op{{Op: "add_node", Node: &Node{ID: "cache", Label: "Redis", Color: "red"}}, {Op: "add_edge", Edge: &Edge{From: "api", To: "cache", Label: "cache reads"}}})
		if err != nil {
			t.Fatal(err)
		}
		_, es, err := parseScene(out)
		if err != nil {
			t.Fatal(err)
		}
		var arrow, label element
		nodes := map[string]element{}
		for _, e := range es {
			if str(object(e["customData"]), "drawvaultId") != "" {
				nodes[str(e, "id")] = e
			}
			if str(object(e["customData"]), "drawvaultEdge") == "api->cache" {
				arrow = e
			}
			if str(e, "originalText") == "cache reads" {
				label = e
			}
		}
		if arrow == nil || label == nil {
			t.Fatal("missing arrow or label")
		}
		points, _ := arrow["points"].([]any)
		if len(points) != 2 {
			t.Fatalf("expected straight arrow, got %v", points)
		}
		if str(label, "containerId") != str(arrow, "id") {
			t.Fatal("label not bound to arrow")
		}
		bindings, _ := arrow["boundElements"].([]any)
		if len(bindings) != 1 || str(object(bindings[0]), "id") != str(label, "id") || str(object(bindings[0]), "type") != "text" {
			t.Fatal("arrow missing label binding")
		}
		xy0, _ := points[0].([]any)
		xy1, _ := points[1].([]any)
		p0 := element{"x": xy0[0], "y": xy0[1]}
		p1 := element{"x": xy1[0], "y": xy1[1]}
		a := point{num(arrow, "x") + num(p0, "x"), num(arrow, "y") + num(p0, "y")}
		b := point{num(arrow, "x") + num(p1, "x"), num(arrow, "y") + num(p1, "y")}
		if !segmentClear(a, b, arrowObstacles(nodes, str(object(arrow["startBinding"]), "elementId"), str(object(arrow["endBinding"]), "elementId"))) {
			t.Fatal("straight arrow crosses another node")
		}
	}
}

func TestStraightArrowNotBentForLabelOverlap(t *testing.T) {
	arrow := base("arrow", "arrow", 0, 0, 200, 0)
	arrow["points"] = [][]float64{{0, 0}, {200, 0}}
	arrow["startBinding"] = map[string]any{"elementId": "a"}
	arrow["endBinding"] = map[string]any{"elementId": "b"}
	label := textElement("label", "Label", 80, 0, 40, 20, 16, "arrow")
	nodes := map[string]element{"a": base("rectangle", "a", -160, -35, 160, 70), "b": base("rectangle", "b", 200, -35, 160, 70), "near": base("rectangle", "near", 95, 9, 10, 10)}
	routeArrow(arrow, label, nodes)
	if len(arrow["points"].([][]float64)) != 2 {
		t.Fatal("label overlap alone caused a bend")
	}
}

func TestRankGapAndGroupClearance(t *testing.T) {
	for _, dir := range []string{"LR", "TB"} {
		s := Spec{Direction: dir, Groups: []Group{{ID: "g1", Label: "First"}, {ID: "g2", Label: "Second"}}, Nodes: []Node{{ID: "a", Label: "A", Group: "g1"}, {ID: "b", Label: "B", Group: "g2"}}, Edges: []Edge{{From: "a", To: "b", Label: "Long edge label"}}}
		scene, err := Build(s)
		if err != nil {
			t.Fatal(err)
		}
		assertGeometry(t, scene, true)
		_, es, _ := parseScene(scene)
		var a, b element
		for _, e := range es {
			if sceneID(e) == "a" {
				a = e
			}
			if sceneID(e) == "b" {
				b = e
			}
		}
		w, _ := edgeLabelSize("Long edge label")
		gap := bounds(b).x - bounds(a).right()
		if dir == "TB" {
			gap = bounds(b).y - bounds(a).bottom()
		}
		if gap < 140+w-0.001 || math.IsNaN(gap) {
			t.Fatalf("%s rank gap %v", dir, gap)
		}
	}
}
