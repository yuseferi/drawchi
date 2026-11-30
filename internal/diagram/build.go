package diagram

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

var palette = map[string]string{"blue": "#a5d8ff", "green": "#b2f2bb", "red": "#ffc9c9", "yellow": "#ffec99", "orange": "#ffd8a8", "violet": "#d0bfff", "gray": "#e9ecef", "none": "transparent", "": "transparent"}

type element map[string]any

func hash(s string) uint32 { h := fnv.New32a(); _, _ = h.Write([]byte(s)); return h.Sum32() }
func eid(kind, id string) string {
	return fmt.Sprintf("dv-%s-%08x-%08x", kind, hash(kind+"/"+id), hash(id+"/"+kind))
}
func base(kind, id string, x, y, w, h float64) element {
	return element{"id": id, "type": kind, "x": x, "y": y, "width": w, "height": h, "angle": 0, "strokeColor": "#1e1e1e", "backgroundColor": "transparent", "fillStyle": "solid", "strokeWidth": 2, "strokeStyle": "solid", "roughness": 1, "opacity": 100, "groupIds": []string{}, "frameId": nil, "roundness": nil, "seed": int(hash(id)&0x7fffffff) + 1, "version": 1, "versionNonce": int(hash("nonce/"+id)&0x7fffffff) + 1, "isDeleted": false, "boundElements": nil, "updated": 1, "link": nil, "locked": false}
}
func str(e element, key string) string { v, _ := e[key].(string); return v }
func num(e element, key string) float64 {
	switch v := e[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		n, _ := v.Float64()
		return n
	default:
		return 0
	}
}
func object(v any) element {
	if m, ok := v.(map[string]any); ok {
		return element(m)
	}
	if m, ok := v.(element); ok {
		return m
	}
	return nil
}
func metadata(e element) element {
	m := object(e["customData"])
	if m == nil {
		m = element{}
		e["customData"] = m
	}
	return m
}
func wrap(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		r := []rune(line)
		for len(r) > 22 {
			cut := 22
			for i := 22; i > 0; i-- {
				if r[i] == ' ' {
					cut = i
					break
				}
			}
			out = append(out, string(r[:cut]))
			r = r[cut:]
			for len(r) > 0 && r[0] == ' ' {
				r = r[1:]
			}
		}
		out = append(out, string(r))
	}
	return strings.Join(out, "\n")
}
func size(label string) (float64, float64) {
	lines := strings.Split(wrap(label), "\n")
	max := 0
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > max {
			max = n
		}
	}
	return math.Max(160, float64(max)*10+40), math.Max(70, float64(len(lines))*25+30)
}
func textElement(id, text string, x, y, w, h, font float64, container any) element {
	e := base("text", id, x, y, w, h)
	e["text"] = wrap(text)
	e["originalText"] = text
	e["fontSize"] = font
	e["fontFamily"] = 5
	e["textAlign"] = "center"
	e["verticalAlign"] = "middle"
	e["containerId"] = container
	e["autoResize"] = false
	e["lineHeight"] = 1.25
	return e
}
func edgeLabelSize(label string) (float64, float64) {
	lines := strings.Split(label, "\n")
	width := 0
	for _, line := range lines {
		if n := utf8.RuneCountInString(line); n > width {
			width = n
		}
	}
	return float64(width)*8 + 24, float64(len(lines)) * 20
}
func groupLabelSize(label string) (float64, float64) {
	return edgeLabelSize(strings.ReplaceAll(label, "\n", " "))
}
func nodeElements(n Node, x, y float64) []element {
	w, h := size(n.Label)
	shape := n.Shape
	if shape == "" {
		shape = "rectangle"
	}
	id := eid("node", n.ID)
	if shape == "text" {
		e := textElement(id, n.Label, x, y, w, h, 20, nil)
		e["backgroundColor"] = palette[n.Color]
		metadata(e)["drawvaultId"] = n.ID
		metadata(e)["drawvaultNode"] = true
		if n.Group != "" {
			metadata(e)["drawvaultGroup"] = n.Group
		}
		return []element{e}
	}
	e := base(shape, id, x, y, w, h)
	e["backgroundColor"] = palette[n.Color]
	e["roundness"] = map[string]any{"type": 3}
	metadata(e)["drawvaultId"] = n.ID
	if n.Group != "" {
		metadata(e)["drawvaultGroup"] = n.Group
	}
	tid := eid("text", n.ID)
	t := textElement(tid, n.Label, x+10, y+(h-float64(len(strings.Split(wrap(n.Label), "\n")))*25)/2, w-20, float64(len(strings.Split(wrap(n.Label), "\n")))*25, 20, id)
	e["boundElements"] = []any{map[string]any{"id": tid, "type": "text"}}
	return []element{e, t}
}
func bound(e element, id, typ string) {
	a, _ := e["boundElements"].([]any)
	for _, v := range a {
		if str(object(v), "id") == id {
			return
		}
	}
	e["boundElements"] = append(a, map[string]any{"id": id, "type": typ})
}
func arrowEndpoints(a, b element) (sx, sy, ex, ey float64) {
	ax, ay, aw, ah := num(a, "x"), num(a, "y"), num(a, "width"), num(a, "height")
	bx, by, bw, bh := num(b, "x"), num(b, "y"), num(b, "width"), num(b, "height")
	dx, dy := bx+bw/2-(ax+aw/2), by+bh/2-(ay+ah/2)
	sx, sy, ex, ey = ax+aw/2, ay+ah/2, bx+bw/2, by+bh/2
	if math.Abs(dx) >= math.Abs(dy) {
		sign := 1.0
		if dx < 0 {
			sign = -1
		}
		sx += sign * (aw/2 + 4)
		ex -= sign * (bw/2 + 4)
	} else {
		sign := 1.0
		if dy < 0 {
			sign = -1
		}
		sy += sign * (ah/2 + 4)
		ey -= sign * (bh/2 + 4)
	}
	return
}
func arrowElements(edge Edge, id string, a, b element) []element {
	sx, sy, ex, ey := arrowEndpoints(a, b)
	e := base("arrow", id, sx, sy, math.Abs(ex-sx), math.Abs(ey-sy))
	e["points"] = [][]float64{{0, 0}, {ex - sx, ey - sy}}
	e["startBinding"] = map[string]any{"elementId": str(a, "id"), "focus": 0, "gap": 4}
	e["endBinding"] = map[string]any{"elementId": str(b, "id"), "focus": 0, "gap": 4}
	e["lastCommittedPoint"] = nil
	e["elbowed"] = false
	e["startArrowhead"] = nil
	e["endArrowhead"] = "arrow"
	if edge.Arrows == "both" {
		e["startArrowhead"] = "arrow"
	}
	if edge.Arrows == "none" {
		e["endArrowhead"] = nil
	}
	if edge.Style != "" {
		e["strokeStyle"] = edge.Style
	}
	metadata(e)["drawvaultEdge"] = edge.From + "->" + edge.To
	bound(a, id, "arrow")
	bound(b, id, "arrow")
	if edge.Label == "" {
		return []element{e}
	}
	tid := eid("edge-text", id)
	w, h := edgeLabelSize(edge.Label)
	t := textElement(tid, edge.Label, (sx+ex)/2-w/2, (sy+ey)/2-h/2, w, h, 16, id)
	t["text"] = edge.Label
	bound(e, tid, "text")
	return []element{e, t}
}
func validateSpec(s Spec) error {
	if s.Direction != "" && s.Direction != "LR" && s.Direction != "TB" {
		return fmt.Errorf("%w: unknown direction %q", ErrInvalidSpec, s.Direction)
	}
	groups := map[string]bool{}
	for i, g := range s.Groups {
		if g.ID == "" || groups[g.ID] {
			return fmt.Errorf("%w: group %d: empty or duplicate id %q", ErrInvalidSpec, i, g.ID)
		}
		groups[g.ID] = true
	}
	nodes := map[string]bool{}
	for i, n := range s.Nodes {
		if n.ID == "" || nodes[n.ID] {
			return fmt.Errorf("%w: node %d: empty or duplicate id %q", ErrInvalidSpec, i, n.ID)
		}
		nodes[n.ID] = true
		if n.Shape != "" && n.Shape != "rectangle" && n.Shape != "ellipse" && n.Shape != "diamond" && n.Shape != "text" {
			return fmt.Errorf("%w: node %d: unknown shape %q", ErrInvalidSpec, i, n.Shape)
		}
		if _, ok := palette[n.Color]; !ok {
			return fmt.Errorf("%w: node %d: unknown colour %q", ErrInvalidSpec, i, n.Color)
		}
		if n.Group != "" && !groups[n.Group] {
			return fmt.Errorf("%w: node %d: unknown group %q", ErrInvalidSpec, i, n.Group)
		}
	}
	for i, e := range s.Edges {
		for _, id := range []string{e.From, e.To} {
			if !nodes[id] {
				return fmt.Errorf("%w: edge %d: unknown node %q", ErrInvalidSpec, i, id)
			}
		}
		if e.Style != "" && e.Style != "solid" && e.Style != "dashed" && e.Style != "dotted" {
			return fmt.Errorf("%w: edge %d: unknown style %q", ErrInvalidSpec, i, e.Style)
		}
		if e.Arrows != "" && e.Arrows != "end" && e.Arrows != "both" && e.Arrows != "none" {
			return fmt.Errorf("%w: edge %d: unknown arrows %q", ErrInvalidSpec, i, e.Arrows)
		}
	}
	return nil
}

// layout breaks DFS back-edges, then assigns longest-path ranks in topological order.
func layout(s Spec) map[string][2]float64 {
	n := len(s.Nodes)
	ids := map[string]int{}
	for i, v := range s.Nodes {
		ids[v.ID] = i
	}
	adj := make([][]int, n)
	for _, e := range s.Edges {
		adj[ids[e.From]] = append(adj[ids[e.From]], ids[e.To])
	}
	state := make([]int, n)
	dag := make([][]int, n)
	var order []int
	var dfs func(int)
	dfs = func(i int) {
		state[i] = 1
		for _, j := range adj[i] {
			if state[j] == 1 {
				continue
			}
			dag[i] = append(dag[i], j)
			if state[j] == 0 {
				dfs(j)
			}
		}
		state[i] = 2
		order = append(order, i)
	}
	for i := 0; i < n; i++ {
		if state[i] == 0 {
			dfs(i)
		}
	}
	rank := make([]int, n)
	maxRank := 0
	for i := len(order) - 1; i >= 0; i-- {
		u := order[i]
		for _, v := range dag[u] {
			if rank[v] < rank[u]+1 {
				rank[v] = rank[u] + 1
				if rank[v] > maxRank {
					maxRank = rank[v]
				}
			}
		}
	}
	layers := make([][]int, maxRank+1)
	for i, r := range rank {
		layers[r] = append(layers[r], i)
	}
	neighbors := make([][]int, n)
	for u, vs := range dag {
		for _, v := range vs {
			neighbors[u] = append(neighbors[u], v)
			neighbors[v] = append(neighbors[v], u)
		}
	}
	pos := make([]int, n)
	for sweep := 0; sweep < 4; sweep++ {
		for _, l := range layers {
			for i, v := range l {
				pos[v] = i
			}
		}
		for k := 0; k < len(layers); k++ {
			r := k
			if sweep%2 == 1 {
				r = len(layers) - 1 - k
			}
			scores := make(map[int]float64)
			for _, v := range layers[r] {
				sum, count := 0, 0
				for _, w := range neighbors[v] {
					if (sweep%2 == 0 && rank[w] < r) || (sweep%2 == 1 && rank[w] > r) {
						sum += pos[w]
						count++
					}
				}
				if count > 0 {
					scores[v] = float64(sum) / float64(count)
				} else {
					scores[v] = float64(pos[v])
				}
			}
			sort.SliceStable(layers[r], func(i, j int) bool { return scores[layers[r][i]] < scores[layers[r][j]] })
		}
	}
	result := map[string][2]float64{}
	labelGap := make([]float64, maxRank+1)
	for _, edge := range s.Edges {
		if edge.Label == "" {
			continue
		}
		lo, hi := rank[ids[edge.From]], rank[ids[edge.To]]
		if lo > hi {
			lo, hi = hi, lo
		}
		w, _ := edgeLabelSize(edge.Label)
		for r := lo; r < hi; r++ {
			labelGap[r] = math.Max(labelGap[r], w)
		}
	}
	main := 100.0
	for r, layer := range layers {
		cross, maxMain := 100.0, 0.0
		for _, i := range layer {
			w, h := size(s.Nodes[i].Label)
			x, y := main, cross
			if s.Direction == "TB" {
				x, y = cross, main
				cross += w + 80
				maxMain = math.Max(maxMain, h)
			} else {
				cross += h + 80
				maxMain = math.Max(maxMain, w)
			}
			result[s.Nodes[i].ID] = [2]float64{x, y}
		}
		main += maxMain + 140 + labelGap[r]
	}
	separateGroups(s, result)
	return result
}

// Group bounding boxes can span multiple ranks; give each populated group a
// separate cross-axis lane, preserving the rank coordinates within each lane.
func separateGroups(s Spec, positions map[string][2]float64) {
	type bucket struct {
		group  string
		nodes  []Node
		bounds rect
	}
	var buckets []bucket
	groupIndex := map[string]int{}
	for _, g := range s.Groups {
		groupIndex[g.ID] = len(buckets)
		buckets = append(buckets, bucket{group: g.ID})
	}
	for _, n := range s.Nodes {
		if n.Group != "" {
			i := groupIndex[n.Group]
			buckets[i].nodes = append(buckets[i].nodes, n)
		} else {
			buckets = append(buckets, bucket{nodes: []Node{n}})
		}
	}
	groupLabels := map[string]string{}
	for _, g := range s.Groups {
		groupLabels[g.ID] = g.Label
	}
	for i := range buckets {
		for j, n := range buckets[i].nodes {
			p := positions[n.ID]
			w, h := size(n.Label)
			r := rect{p[0], p[1], w, h}
			if j == 0 {
				buckets[i].bounds = r
			} else {
				buckets[i].bounds = union(buckets[i].bounds, r)
			}
		}
		if len(buckets[i].nodes) > 0 && buckets[i].group != "" {
			buckets[i].bounds = groupBounds(buckets[i].bounds)
			w, _ := groupLabelSize(groupLabels[buckets[i].group])
			buckets[i].bounds.w = math.Max(buckets[i].bounds.w, w+40)
		}
	}
	var placed []rect
	for _, b := range buckets {
		if len(b.nodes) == 0 {
			continue
		}
		r := b.bounds
		shift := 0.0
		for {
			next := shift
			candidate := r
			if s.Direction == "TB" {
				candidate.x += shift
			} else {
				candidate.y += shift
			}
			for _, old := range placed {
				if candidate.intersects(old.expanded(40)) {
					if s.Direction == "TB" {
						next = math.Max(next, old.right()+40-r.x)
					} else {
						next = math.Max(next, old.bottom()+40-r.y)
					}
				}
			}
			if next == shift {
				break
			}
			shift = next
		}
		if s.Direction == "TB" {
			r.x += shift
		} else {
			r.y += shift
		}
		placed = append(placed, r)
		for _, n := range b.nodes {
			p := positions[n.ID]
			if s.Direction == "TB" {
				p[0] += shift
			} else {
				p[1] += shift
			}
			positions[n.ID] = p
		}
	}
}
func assignIndices(es []element) {
	idx := "a0"
	for _, e := range es {
		e["index"] = idx
		idx += "V"
	}
}
func build(spec Spec) ([]byte, error) {
	if err := validateSpec(spec); err != nil {
		return nil, err
	}
	positions := layout(spec)
	nodes := map[string]element{}
	var es []element
	// Backgrounds are below nodes and arrows.
	for _, g := range spec.Groups {
		minx, miny, maxx, maxy := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, n := range spec.Nodes {
			if n.Group != g.ID {
				continue
			}
			p := positions[n.ID]
			w, h := size(n.Label)
			minx = math.Min(minx, p[0])
			miny = math.Min(miny, p[1])
			maxx = math.Max(maxx, p[0]+w)
			maxy = math.Max(maxy, p[1]+h)
		}
		if math.IsInf(minx, 1) {
			continue
		}
		labelWidth, labelHeight := groupLabelSize(g.Label)
		gb := groupBounds(rect{minx, miny, maxx - minx, maxy - miny})
		gb.w = math.Max(gb.w, labelWidth+40)
		e := base("rectangle", eid("group", g.ID), gb.x, gb.y, gb.w, gb.h)
		e["backgroundColor"] = "#f8f9fa"
		e["strokeStyle"] = "dashed"
		metadata(e)["drawvaultGroupContainer"] = g.ID
		es = append(es, e)
		t := textElement(eid("group-label", g.ID), g.Label, gb.x+20, gb.y+20, labelWidth, labelHeight, 16, nil)
		t["text"] = strings.ReplaceAll(g.Label, "\n", " ")
		t["textAlign"] = "left"
		metadata(t)["drawvaultGroupLabel"] = g.ID
		es = append(es, t)
	}
	if spec.Title != "" {
		top := math.Inf(1)
		for _, e := range es {
			top = math.Min(top, num(e, "y"))
		}
		for _, p := range positions {
			top = math.Min(top, p[1])
		}
		if math.IsInf(top, 1) {
			top = 100
		}
		t := textElement(eid("title", "title"), spec.Title, 100, top-80, math.Max(200, float64(utf8.RuneCountInString(spec.Title))*17), 40, 32, nil)
		t["text"] = spec.Title
		t["textAlign"] = "left"
		metadata(t)["drawvaultTitle"] = true
		es = append(es, t)
	}
	for _, n := range spec.Nodes {
		p := positions[n.ID]
		ne := nodeElements(n, p[0], p[1])
		nodes[n.ID] = ne[0]
		es = append(es, ne...)
	}
	for i, e := range spec.Edges {
		ae := arrowElements(e, eid("edge", fmt.Sprintf("%s/%s/%d", e.From, e.To, i)), nodes[e.From], nodes[e.To])
		var label element
		if len(ae) > 1 {
			label = ae[1]
		}
		routeArrow(ae[0], label, nodes)
		es = append(es, ae...)
	}
	if es == nil {
		es = []element{}
	}
	assignIndices(es)
	direction := spec.Direction
	if direction == "" {
		direction = "LR"
	}
	return json.Marshal(map[string]any{"type": "excalidraw", "version": 2, "source": "drawvault", "customData": map[string]any{"drawvaultDirection": direction}, "elements": es, "appState": map[string]any{"viewBackgroundColor": "#ffffff"}, "files": map[string]any{}})
}
