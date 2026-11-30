package diagram

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func parseScene(data []byte) (map[string]json.RawMessage, []element, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("diagram: invalid scene: %w", err)
	}
	var typ string
	if json.Unmarshal(doc["type"], &typ) != nil || typ != "excalidraw" {
		return nil, nil, fmt.Errorf("diagram: invalid scene: type must be excalidraw")
	}
	raw, ok := doc["elements"]
	if !ok || len(raw) == 0 || raw[0] != '[' {
		return nil, nil, fmt.Errorf("diagram: invalid scene: elements must be an array")
	}
	var es []element
	if err := json.Unmarshal(raw, &es); err != nil {
		return nil, nil, fmt.Errorf("diagram: invalid elements: %w", err)
	}
	for _, e := range es {
		if e == nil {
			return nil, nil, fmt.Errorf("diagram: invalid element")
		}
		readLegacyMetadata(e)
	}
	return doc, es, nil
}

// Older diagrams use drawvault-prefixed customData. Preserve it while exposing
// the new names to the editor and summarizer, preferring new metadata if present.
func readLegacyMetadata(e element) {
	m := object(e["customData"])
	for key, value := range m {
		if strings.HasPrefix(key, "drawvault") {
			newKey := "drawchi" + strings.TrimPrefix(key, "drawvault")
			if _, ok := m[newKey]; !ok {
				m[newKey] = value
			}
		}
	}
}
func validate(scene []byte) error { _, _, err := parseScene(scene); return err }
func colorName(s string) string {
	if s == "" || s == "transparent" || s == "none" {
		return "none"
	}
	if len(s) != 7 || s[0] != '#' {
		return "none"
	}
	val, err := strconv.ParseUint(s[1:], 16, 24)
	if err != nil {
		return "none"
	}
	best := "none"
	dist := math.MaxFloat64
	keys := []string{"blue", "green", "red", "yellow", "orange", "violet", "gray"}
	for _, k := range keys {
		c, _ := strconv.ParseUint(palette[k][1:], 16, 24)
		d := 0.0
		for _, shift := range []uint{0, 8, 16} {
			x := float64(int((val>>shift)&255) - int((c>>shift)&255))
			d += x * x
		}
		if d < dist {
			dist = d
			best = k
		}
	}
	return best
}
func deleted(e element) bool { b, _ := e["isDeleted"].(bool); return b }
func label(e element) string {
	if v, ok := e["originalText"].(string); ok {
		return v
	}
	return str(e, "text")
}
func sceneID(e element) string {
	if id := str(object(e["customData"]), "drawchiId"); id != "" {
		return id
	}
	return str(e, "id")
}
func summarize(scene []byte) (Summary, error) {
	_, es, err := parseScene(scene)
	if err != nil {
		return Summary{}, err
	}
	s := Summary{Nodes: []SummaryNode{}, Edges: []SummaryEdge{}, FreeText: []string{}, Counts: map[string]int{}}
	byID := map[string]element{}
	textFor := map[string]string{}
	for _, e := range es {
		if deleted(e) {
			continue
		}
		s.Counts[str(e, "type")]++
		byID[str(e, "id")] = e
		if str(e, "type") == "text" && str(e, "containerId") != "" {
			textFor[str(e, "containerId")] = label(e)
		}
	}
	// Some hand-made scenes only record the reverse binding.
	for _, e := range es {
		if deleted(e) {
			continue
		}
		id := str(e, "id")
		if _, ok := textFor[id]; ok {
			continue
		}
		a, _ := e["boundElements"].([]any)
		for _, v := range a {
			b := object(v)
			if str(b, "type") == "text" {
				if t := byID[str(b, "id")]; t != nil && str(t, "type") == "text" {
					textFor[id] = label(t)
				}
			}
		}
	}
	nodeIDs := map[string]string{}
	consumed := map[string]bool{}
	for _, e := range es {
		if deleted(e) {
			continue
		}
		typ := str(e, "type")
		m := object(e["customData"])
		if str(m, "drawchiGroupContainer") != "" {
			continue
		}
		shape := typ
		isNode := true
		switch typ {
		case "rectangle", "ellipse", "diamond", "image", "frame":
		case "magicframe":
			shape = "frame"
		case "embeddable", "iframe":
			shape = "other"
		case "text":
			v, _ := m["drawchiNode"].(bool)
			if !v {
				isNode = false
			}
		default:
			isNode = false
		}
		if !isNode {
			continue
		}
		id := sceneID(e)
		nodeIDs[str(e, "id")] = id
		l := textFor[str(e, "id")]
		if typ == "text" {
			l = label(e)
			shape = "text"
		}
		s.Nodes = append(s.Nodes, SummaryNode{ID: id, Label: l, Shape: shape, Color: colorName(str(e, "backgroundColor")), Group: str(m, "drawchiGroup")})
	}
	for _, e := range es {
		if deleted(e) {
			continue
		}
		a, _ := e["boundElements"].([]any)
		for _, v := range a {
			b := object(v)
			if str(b, "type") == "text" {
				consumed[str(b, "id")] = true
			}
		}
	}
	for _, e := range es {
		if deleted(e) {
			continue
		}
		typ := str(e, "type")
		m := object(e["customData"])
		if typ == "arrow" {
			s.Edges = append(s.Edges, SummaryEdge{From: nodeIDs[str(object(e["startBinding"]), "elementId")], To: nodeIDs[str(object(e["endBinding"]), "elementId")], Label: textFor[str(e, "id")]})
		} else if typ == "text" {
			if v, _ := m["drawchiTitle"].(bool); v {
				s.Title = label(e)
				continue
			}
			if str(m, "drawchiGroupLabel") != "" {
				continue
			}
			if _, ok := nodeIDs[str(e, "id")]; ok {
				continue
			}
			if str(e, "containerId") == "" && !consumed[str(e, "id")] {
				s.FreeText = append(s.FreeText, label(e))
			}
		}
	}
	return s, nil
}
func (s Summary) markdown() string {
	var b strings.Builder
	if s.Title != "" {
		fmt.Fprintf(&b, "# %s\n\n", s.Title)
	}
	b.WriteString("## Nodes\n")
	for _, n := range s.Nodes {
		fmt.Fprintf(&b, "- %s (%s): %s\n", n.ID, n.Shape, strings.ReplaceAll(n.Label, "\n", " / "))
	}
	b.WriteString("\n## Edges\n")
	for _, e := range s.Edges {
		fmt.Fprintf(&b, "- %s → %s", e.From, e.To)
		if e.Label != "" {
			fmt.Fprintf(&b, ": %s", e.Label)
		}
		b.WriteByte('\n')
	}
	if len(s.FreeText) > 0 {
		b.WriteString("\n## Free text\n")
		for _, t := range s.FreeText {
			fmt.Fprintf(&b, "- %s\n", t)
		}
	}
	return b.String()
}
func (s Summary) mermaid() string {
	var b strings.Builder
	b.WriteString("graph LR\n")
	ids := map[string]string{}
	esc := func(s string) string {
		s = strings.ReplaceAll(s, "&", "&amp;")
		s = strings.ReplaceAll(s, "\"", "&quot;")
		return strings.ReplaceAll(s, "\n", "<br/>")
	}
	for i, n := range s.Nodes {
		id := fmt.Sprintf("n%d", i)
		ids[n.ID] = id
		text := esc(n.Label)
		switch n.Shape {
		case "ellipse":
			fmt.Fprintf(&b, "    %s([\"%s\"])\n", id, text)
		case "diamond":
			fmt.Fprintf(&b, "    %s{\"%s\"}\n", id, text)
		default:
			fmt.Fprintf(&b, "    %s[\"%s\"]\n", id, text)
		}
	}
	for i, e := range s.Edges {
		a, ok := ids[e.From]
		if !ok {
			a = fmt.Sprintf("unbound%dFrom", i)
			fmt.Fprintf(&b, "    %s[\"?\"]\n", a)
		}
		c, ok := ids[e.To]
		if !ok {
			c = fmt.Sprintf("unbound%dTo", i)
			fmt.Fprintf(&b, "    %s[\"?\"]\n", c)
		}
		if e.Label != "" {
			fmt.Fprintf(&b, "    %s -->|\"%s\"| %s\n", a, esc(e.Label), c)
		} else {
			fmt.Fprintf(&b, "    %s --> %s\n", a, c)
		}
	}
	return b.String()
}
