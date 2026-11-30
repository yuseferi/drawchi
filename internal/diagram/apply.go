package diagram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
)

type editable struct {
	e                       element
	raw                     json.RawMessage
	changed, removed, added bool
}

func apply(scene []byte, ops []Op) ([]byte, error) {
	doc, _, err := parseScene(scene)
	if err != nil {
		return nil, err
	}
	var raws []json.RawMessage
	if err = json.Unmarshal(doc["elements"], &raws); err != nil {
		return nil, err
	}
	var all []*editable
	last := ""
	for _, raw := range raws {
		var e element
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&e); err != nil {
			return nil, err
		}
		readLegacyMetadata(e)
		all = append(all, &editable{e: e, raw: raw})
		if idx := str(e, "index"); idx > last {
			last = idx
		}
	}
	if last == "" {
		last = "a0"
	}
	newID := func(kind, key string) string {
		id := eid(kind, key)
		for i := 0; ; i++ {
			found := false
			for _, v := range all {
				if str(v.e, "id") == id {
					found = true
					break
				}
			}
			if !found {
				return id
			}
			id = eid(kind, fmt.Sprintf("%s/%d", key, i))
		}
	}
	appendElements := func(es ...element) {
		for _, e := range es {
			last += "V"
			e["index"] = last
			all = append(all, &editable{e: e, added: true})
		}
	}
	findNode := func(id string) *editable {
		for _, v := range all {
			if v.removed || deleted(v.e) || sceneID(v.e) != id {
				continue
			}
			typ := str(v.e, "type")
			switch typ {
			case "rectangle", "ellipse", "diamond", "image", "frame", "magicframe":
				if str(object(v.e["customData"]), "drawchiGroupContainer") == "" {
					return v
				}
			case "text":
				yes, _ := object(v.e["customData"])["drawchiNode"].(bool)
				if yes {
					return v
				}
			}
		}
		return nil
	}
	byElementID := func(id string) *editable {
		for _, v := range all {
			if !v.removed && !deleted(v.e) && str(v.e, "id") == id {
				return v
			}
		}
		return nil
	}
	findText := func(v *editable) *editable {
		id := str(v.e, "id")
		for _, t := range all {
			if !t.removed && !deleted(t.e) && str(t.e, "type") == "text" && str(t.e, "containerId") == id {
				return t
			}
		}
		a, _ := v.e["boundElements"].([]any)
		for _, x := range a {
			if str(object(x), "type") == "text" {
				if t := byElementID(str(object(x), "id")); t != nil {
					return t
				}
			}
		}
		return nil
	}
	cleanRefs := func() {
		removed := map[string]bool{}
		for _, v := range all {
			if v.removed {
				removed[str(v.e, "id")] = true
			}
		}
		for _, v := range all {
			if v.removed || deleted(v.e) {
				continue
			}
			a, ok := v.e["boundElements"].([]any)
			if !ok {
				continue
			}
			out := make([]any, 0, len(a))
			for _, x := range a {
				if !removed[str(object(x), "id")] {
					out = append(out, x)
				}
			}
			if len(out) != len(a) {
				if len(out) == 0 {
					v.e["boundElements"] = nil
				} else {
					v.e["boundElements"] = out
				}
				v.changed = true
			}
		}
	}
	removeArrow := func(v *editable) {
		v.removed = true
		if t := findText(v); t != nil {
			t.removed = true
		}
	}
	for opIndex, op := range ops {
		switch op.Op {
		case "add_node":
			if op.Node == nil {
				return nil, fmt.Errorf("%w: operation %d: node required", ErrInvalidSpec, opIndex)
			}
			n := *op.Node
			if findNode(n.ID) != nil {
				return nil, fmt.Errorf("%w: duplicate node %q", ErrInvalidSpec, n.ID)
			} // Validate the node without requiring an existing group container.
			test := Spec{Nodes: []Node{n}}
			if n.Group != "" {
				test.Groups = []Group{{ID: n.Group}}
			}
			if err := validateSpec(test); err != nil {
				return nil, err
			}
			maxx := 0.0
			var group *editable
			var obstacles []rect
			var active []*editable
			for _, v := range all {
				if v.removed || deleted(v.e) {
					continue
				}
				active = append(active, v)
				if n.Group != "" && str(object(v.e["customData"]), "drawchiGroupContainer") == n.Group {
					group = v
					continue
				}
				r := bounds(v.e)
				maxx = math.Max(maxx, r.right())
				if r.w > 0 && r.h > 0 {
					obstacles = append(obstacles, r)
				}
			}
			if n.Group != "" && group == nil {
				return nil, fmt.Errorf("%w: group %q", ErrNotFound, n.Group)
			}
			x, y := maxx+140, 100.0
			vertical := false
			var neighbor *editable
			if raw := doc["customData"]; len(raw) > 0 {
				var meta map[string]any
				if json.Unmarshal(raw, &meta) == nil {
					direction, ok := meta["drawchiDirection"]
					if !ok {
						direction = meta["drawvaultDirection"]
					}
					vertical = direction == "TB"
				}
			}
			for _, future := range ops[opIndex+1:] {
				if future.Op != "add_edge" || future.Edge == nil {
					continue
				}
				other := ""
				if future.Edge.From == n.ID {
					other = future.Edge.To
				} else if future.Edge.To == n.ID {
					other = future.Edge.From
				}
				if neighbor = findNode(other); neighbor != nil {
					gap := 140.0
					if future.Edge.Label != "" {
						w, _ := edgeLabelSize(future.Edge.Label)
						gap += w
					}
					if vertical {
						x = num(neighbor.e, "x")
						y = num(neighbor.e, "y") + num(neighbor.e, "height") + gap
					} else {
						x = num(neighbor.e, "x") + num(neighbor.e, "width") + gap
						y = num(neighbor.e, "y")
					}
					break
				}
			}
			w, h := size(n.Label)
			// Candidate coordinates consist of the first neighbour slot, then
			// the ends of obstacles. This is finite even when a group cannot
			// be extended without enclosing unrelated content.
			startX, startY := x, y
			if group != nil {
				r := bounds(group.e)
				startX = math.Max(startX, r.x+30)
				startY = math.Max(startY, r.y+groupTop)
			}
			xs, ys := []float64{startX}, []float64{startY}
			for _, r := range obstacles {
				if r.right()+60 > startX {
					xs = append(xs, r.right()+60)
				}
				if r.bottom()+60 > startY {
					ys = append(ys, r.bottom()+60)
				}
			}
			sort.Float64s(xs)
			sort.Float64s(ys)
			found := false
			straight := false
			bestDistance := math.Inf(1)
			var desired rect
			check := func(cx, cy float64) bool {
				candidate := rect{cx, cy, w, h}
				for _, r := range obstacles {
					if candidate.intersects(r.expanded(10)) {
						return false
					}
				}
				if group == nil {
					return true
				}
				old := bounds(group.e)
				desired = union(old, groupBounds(candidate))
				for _, v := range active {
					if v == group {
						continue
					}
					m := object(v.e["customData"])
					if str(m, "drawchiGroup") == n.Group || str(m, "drawchiGroupLabel") == n.Group {
						continue
					}
					r := bounds(v.e)
					if r.w <= 0 || r.h <= 0 {
						continue
					}
					spacing := 0.0
					if str(m, "drawchiGroupContainer") != "" {
						spacing = 40
					}
					if desired.expanded(spacing).intersects(r) && !old.expanded(spacing).intersects(r) {
						return false
					}
				}
				return true
			}
			consider := func(cx, cy float64) {
				if !check(cx, cy) {
					return
				}
				clear := true
				if neighbor != nil {
					candidate := element{"id": "__candidate__", "x": cx, "y": cy, "width": w, "height": h}
					sx, sy, ex, ey := arrowEndpoints(neighbor.e, candidate)
					var otherNodes []rect
					for _, v := range active {
						if v == neighbor {
							continue
						}
						if found := findNode(sceneID(v.e)); found == v {
							otherNodes = append(otherNodes, bounds(v.e).expanded(4))
						}
					}
					clear = segmentClear(point{sx, sy}, point{ex, ey}, otherNodes)
				}
				distance := math.Hypot(cx-startX, cy-startY)
				if !found || (clear && !straight) || (clear == straight && distance < bestDistance) {
					x, y, found, straight, bestDistance = cx, cy, true, clear, distance
				}
			}
			if vertical {
				for _, cy := range ys {
					for _, cx := range xs {
						consider(cx, cy)
					}
				}
			} else {
				for _, cx := range xs {
					for _, cy := range ys {
						consider(cx, cy)
					}
				}
			}
			if !found {
				return nil, fmt.Errorf("%w: group %q cannot extend without overlapping existing elements", ErrInvalidSpec, n.Group)
			}
			_ = check(x, y) // restore the selected group's bounds after scoring candidates
			if group != nil && desired != bounds(group.e) {
				group.e["x"] = desired.x
				group.e["y"] = desired.y
				group.e["width"] = desired.w
				group.e["height"] = desired.h
				group.changed = true
			}
			ne := nodeElements(n, x, y) // Ensure generated ids do not collide with hand-drawn elements.
			id := newID("node", n.ID)
			ne[0]["id"] = id
			if len(ne) > 1 {
				tid := newID("text", n.ID)
				ne[1]["id"] = tid
				ne[1]["containerId"] = id
				ne[0]["boundElements"] = []any{map[string]any{"id": tid, "type": "text"}}
			}
			appendElements(ne...)
		case "add_edge":
			if op.Edge == nil {
				return nil, fmt.Errorf("%w: operation %d: edge required", ErrInvalidSpec, opIndex)
			}
			edge := *op.Edge
			a, b := findNode(edge.From), findNode(edge.To)
			if a == nil {
				return nil, fmt.Errorf("%w: node %q", ErrNotFound, edge.From)
			}
			if b == nil {
				return nil, fmt.Errorf("%w: node %q", ErrNotFound, edge.To)
			}
			if err := validateSpec(Spec{Nodes: []Node{{ID: edge.From}, {ID: edge.To}}, Edges: []Edge{edge}}); err != nil && edge.From != edge.To {
				return nil, err
			}
			if edge.From == edge.To {
				if err := validateSpec(Spec{Nodes: []Node{{ID: edge.From}}, Edges: []Edge{edge}}); err != nil {
					return nil, err
				}
			}
			id := newID("edge", fmt.Sprintf("%s/%s", edge.From, edge.To))
			ae := arrowElements(edge, id, a.e, b.e)
			{
				nodeBoxes := map[string]element{}
				for _, v := range all {
					if v.removed || deleted(v.e) {
						continue
					}
					if found := findNode(sceneID(v.e)); found == v {
						nodeBoxes[str(v.e, "id")] = v.e
					}
				}
				var label element
				if len(ae) > 1 {
					label = ae[1]
				}
				routeArrow(ae[0], label, nodeBoxes)
			}
			a.changed = true
			b.changed = true
			if len(ae) > 1 {
				tid := newID("edge-text", id)
				ae[1]["id"] = tid
				ae[0]["boundElements"] = []any{map[string]any{"id": tid, "type": "text"}}
			}
			appendElements(ae...)
		case "remove_node":
			v := findNode(op.ID)
			if v == nil {
				return nil, fmt.Errorf("%w: node %q", ErrNotFound, op.ID)
			}
			id := str(v.e, "id")
			if t := findText(v); t != nil {
				t.removed = true
			}
			v.removed = true
			for _, a := range all {
				if a.removed || deleted(a.e) || str(a.e, "type") != "arrow" {
					continue
				}
				if str(object(a.e["startBinding"]), "elementId") == id || str(object(a.e["endBinding"]), "elementId") == id {
					removeArrow(a)
				}
			}
			cleanRefs()
		case "remove_edge":
			if op.Edge == nil {
				return nil, fmt.Errorf("%w: operation %d: edge required", ErrInvalidSpec, opIndex)
			}
			a, b := findNode(op.Edge.From), findNode(op.Edge.To)
			if a == nil || b == nil {
				return nil, fmt.Errorf("%w: edge %q -> %q", ErrNotFound, op.Edge.From, op.Edge.To)
			}
			found := false
			for _, v := range all {
				if v.removed || deleted(v.e) || str(v.e, "type") != "arrow" {
					continue
				}
				if str(object(v.e["startBinding"]), "elementId") == str(a.e, "id") && str(object(v.e["endBinding"]), "elementId") == str(b.e, "id") {
					removeArrow(v)
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("%w: edge %q -> %q", ErrNotFound, op.Edge.From, op.Edge.To)
			}
			cleanRefs()
		case "relabel":
			v := findNode(op.ID)
			if v == nil {
				return nil, fmt.Errorf("%w: node %q", ErrNotFound, op.ID)
			}
			t := v
			if str(v.e, "type") != "text" {
				t = findText(v)
				if t == nil {
					id := newID("text", op.ID)
					t = &editable{e: textElement(id, op.Label, num(v.e, "x")+10, num(v.e, "y")+10, math.Max(20, num(v.e, "width")-20), 25, 20, str(v.e, "id")), added: true}
					last += "V"
					t.e["index"] = last
					all = append(all, t)
					bound(v.e, id, "text")
					v.changed = true
				}
			}
			t.e["text"] = wrap(op.Label)
			t.e["originalText"] = op.Label
			t.changed = true
		case "recolor":
			v := findNode(op.ID)
			if v == nil {
				return nil, fmt.Errorf("%w: node %q", ErrNotFound, op.ID)
			}
			c, ok := palette[op.Color]
			if !ok {
				return nil, fmt.Errorf("%w: unknown colour %q", ErrInvalidSpec, op.Color)
			}
			v.e["backgroundColor"] = c
			v.changed = true
		case "set_title":
			var title *editable
			for _, v := range all {
				if !v.removed && !deleted(v.e) {
					if yes, _ := object(v.e["customData"])["drawchiTitle"].(bool); yes {
						title = v
						break
					}
				}
			}
			if title == nil && op.Label != "" {
				top := math.Inf(1)
				for _, v := range all {
					if !v.removed && !deleted(v.e) {
						top = math.Min(top, bounds(v.e).y)
					}
				}
				if math.IsInf(top, 1) {
					top = 100
				}
				t := textElement(newID("title", "title"), op.Label, 100, top-80, math.Max(200, float64(len(op.Label))*17), 40, 32, nil)
				t["text"] = op.Label
				t["textAlign"] = "left"
				metadata(t)["drawchiTitle"] = true
				appendElements(t)
			} else if title != nil {
				if op.Label == "" {
					title.removed = true
				} else {
					title.e["text"] = op.Label
					title.e["originalText"] = op.Label
					title.changed = true
				}
			}
		default:
			return nil, fmt.Errorf("%w: operation %d: unknown op %q", ErrInvalidSpec, opIndex, op.Op)
		}
	}
	var elements bytes.Buffer
	elements.WriteByte('[')
	first := true
	now := time.Now().UnixMilli()
	for _, v := range all {
		if v.removed {
			continue
		}
		if !first {
			elements.WriteByte(',')
		}
		first = false
		if v.changed && !v.added {
			version := num(v.e, "version") + 1
			v.e["version"] = version
			nonce := int(hash(fmt.Sprintf("%s/%v/%d", str(v.e, "id"), version, now))&0x7fffffff) + 1
			if float64(nonce) == num(v.e, "versionNonce") {
				nonce = nonce%0x7fffffff + 1
			}
			v.e["versionNonce"] = nonce
			updated := now
			if previous := int64(num(v.e, "updated")); updated <= previous {
				updated = previous + 1
			}
			v.e["updated"] = updated
		}
		if v.changed || v.added {
			raw, err := json.Marshal(v.e)
			if err != nil {
				return nil, err
			}
			elements.Write(raw)
		} else {
			elements.Write(v.raw)
		}
	}
	elements.WriteByte(']')
	// Serialize the envelope separately so untouched element object bytes are copied verbatim.
	var out bytes.Buffer
	out.WriteByte('{')
	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		if i > 0 {
			out.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		out.Write(key)
		out.WriteByte(':')
		if k == "elements" {
			out.Write(elements.Bytes())
		} else {
			out.Write(doc[k])
		}
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}
