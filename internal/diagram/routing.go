package diagram

import (
	"math"
	"sort"
)

type point struct{ x, y float64 }

// segmentIntersects tests the segment against a rectangle using slab clipping.
func segmentIntersects(a, b point, r rect) bool {
	lo, hi := 0.0, 1.0
	for _, axis := range [][4]float64{{a.x, b.x - a.x, r.x, r.right()}, {a.y, b.y - a.y, r.y, r.bottom()}} {
		start, delta, min, max := axis[0], axis[1], axis[2], axis[3]
		if math.Abs(delta) < 1e-9 {
			if start < min || start > max {
				return false
			}
			continue
		}
		t1, t2 := (min-start)/delta, (max-start)/delta
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		lo = math.Max(lo, t1)
		hi = math.Min(hi, t2)
		if lo > hi {
			return false
		}
	}
	return true
}

func segmentClear(a, b point, obstacles []rect) bool {
	for _, r := range obstacles {
		if segmentIntersects(a, b, r) {
			return false
		}
	}
	return true
}

// Exclude the bound endpoints; their gap and focus belong to the binding, not
// the router. Sort by element ID so map iteration never changes the geometry.
func arrowObstacles(nodes map[string]element, startID, endID string) []rect {
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []rect
	for _, id := range ids {
		e := nodes[id]
		if str(e, "id") == startID || str(e, "id") == endID {
			continue
		}
		r := bounds(e)
		if r.w > 0 && r.h > 0 {
			out = append(out, r.expanded(4))
		}
	}
	return out
}

func routeArrow(arrow, label element, nodes map[string]element) {
	pts, ok := arrow["points"].([][]float64)
	if !ok || len(pts) != 2 {
		return
	}
	a := point{num(arrow, "x"), num(arrow, "y")}
	b := point{a.x + pts[1][0], a.y + pts[1][1]}
	obstacles := arrowObstacles(nodes, str(object(arrow["startBinding"]), "elementId"), str(object(arrow["endBinding"]), "elementId"))
	if segmentClear(a, b, obstacles) {
		return
	}
	// A single bend is enough only when both legs avoid every obstacle. Search
	// the nearest padded obstacle corners and projections, rather than routing
	// to the far edge of the entire diagram just to relocate the label.
	var candidates []point
	for _, r := range obstacles {
		l, rr, top, bottom := r.x-12, r.right()+12, r.y-12, r.bottom()+12
		candidates = append(candidates, point{l, top}, point{l, bottom}, point{rr, top}, point{rr, bottom}, point{(a.x + b.x) / 2, top}, point{(a.x + b.x) / 2, bottom}, point{l, (a.y + b.y) / 2}, point{rr, (a.y + b.y) / 2})
	}
	// Project a point beyond each obstacle far enough for both legs to clear
	// it. Merely choosing a corner leaves one of the legs cutting through it.
	for _, r := range obstacles {
		if math.Abs(b.x-a.x) >= math.Abs(b.y-a.y) {
			mx := (a.x + b.x) / 2
			dx := b.x - a.x
			if math.Abs(dx) < 1e-9 {
				continue
			}
			f1 := (r.x - a.x) / dx
			f2 := (r.right() - a.x) / dx
			factor := math.Min(1-math.Abs(2*f1-1), 1-math.Abs(2*f2-1))
			if factor <= 0 {
				continue
			}
			baseY := (a.y + b.y) / 2
			margin := 24.0
			if label != nil {
				margin += num(label, "height") / 2
			}
			span := math.Max(math.Abs(r.y-baseY), math.Abs(r.bottom()-baseY)) + margin + math.Abs(b.y-a.y)
			candidates = append(candidates, point{mx, baseY - span/factor}, point{mx, baseY + span/factor})
		} else {
			my := (a.y + b.y) / 2
			dy := b.y - a.y
			if math.Abs(dy) < 1e-9 {
				continue
			}
			f1 := (r.y - a.y) / dy
			f2 := (r.bottom() - a.y) / dy
			factor := math.Min(1-math.Abs(2*f1-1), 1-math.Abs(2*f2-1))
			if factor <= 0 {
				continue
			}
			baseX := (a.x + b.x) / 2
			margin := 24.0
			if label != nil {
				margin += num(label, "width") / 2
			}
			span := math.Max(math.Abs(r.x-baseX), math.Abs(r.right()-baseX)) + margin + math.Abs(b.x-a.x)
			candidates = append(candidates, point{baseX - span/factor, my}, point{baseX + span/factor, my})
		}
	}
	best := math.Inf(1)
	var bend point
	found := false
	// First prefer a bend whose bound text clears nodes; if none exists,
	// preserving a collision-free arrow path is more important than label
	// clearance. In both passes the path itself must clear every obstacle.
	for pass := 0; pass < 2 && !found; pass++ {
		for _, p := range candidates {
			if !segmentClear(a, p, obstacles) || !segmentClear(p, b, obstacles) {
				continue
			}
			if label != nil && pass == 0 {
				box := rect{p.x - num(label, "width")/2, p.y - num(label, "height")/2, num(label, "width"), num(label, "height")}
				blocked := false
				for _, n := range nodes {
					if box.intersects(bounds(n).expanded(4)) {
						blocked = true
						break
					}
				}
				if blocked {
					continue
				}
			}
			score := math.Hypot(p.x-a.x, p.y-a.y) + math.Hypot(b.x-p.x, b.y-p.y)
			if score < best {
				best, bend, found = score, p, true
			}
		}
	}
	if !found {
		return
	}
	arrow["points"] = [][]float64{{0, 0}, {bend.x - a.x, bend.y - a.y}, {b.x - a.x, b.y - a.y}}
	arrow["width"] = math.Max(math.Max(a.x, b.x), bend.x) - math.Min(math.Min(a.x, b.x), bend.x)
	arrow["height"] = math.Max(math.Max(a.y, b.y), bend.y) - math.Min(math.Min(a.y, b.y), bend.y)
	if label != nil {
		label["x"] = bend.x - num(label, "width")/2
		label["y"] = bend.y - num(label, "height")/2
	}
}
