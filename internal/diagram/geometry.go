package diagram

import "math"

type rect struct{ x, y, w, h float64 }

func (r rect) right() float64  { return r.x + r.w }
func (r rect) bottom() float64 { return r.y + r.h }
func (r rect) intersects(s rect) bool {
	return r.x < s.right() && s.x < r.right() && r.y < s.bottom() && s.y < r.bottom()
}
func (r rect) expanded(p float64) rect { return rect{r.x - p, r.y - p, r.w + 2*p, r.h + 2*p} }
func union(a, b rect) rect {
	x, y := math.Min(a.x, b.x), math.Min(a.y, b.y)
	return rect{x, y, math.Max(a.right(), b.right()) - x, math.Max(a.bottom(), b.bottom()) - y}
}
func bounds(e element) rect {
	x, y, w, h := num(e, "x"), num(e, "y"), num(e, "width"), num(e, "height")
	if w < 0 {
		x += w
		w = -w
	}
	if h < 0 {
		y += h
		h = -h
	}
	if points, ok := e["points"].([]any); ok && len(points) > 0 {
		minx, miny, maxx, maxy := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range points {
			if xy, ok := p.([]any); ok && len(xy) >= 2 {
				v := element{"x": xy[0], "y": xy[1]}
				px, py := num(e, "x")+num(v, "x"), num(e, "y")+num(v, "y")
				minx = math.Min(minx, px)
				miny = math.Min(miny, py)
				maxx = math.Max(maxx, px)
				maxy = math.Max(maxy, py)
			}
		}
		if !math.IsInf(minx, 1) {
			x, y, w, h = minx, miny, maxx-minx, maxy-miny
		}
	}
	if points, ok := e["points"].([][]float64); ok && len(points) > 0 {
		minx, miny, maxx, maxy := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range points {
			if len(p) >= 2 {
				px, py := num(e, "x")+p[0], num(e, "y")+p[1]
				minx = math.Min(minx, px)
				miny = math.Min(miny, py)
				maxx = math.Max(maxx, px)
				maxy = math.Max(maxy, py)
			}
		}
		if !math.IsInf(minx, 1) {
			x, y, w, h = minx, miny, maxx-minx, maxy-miny
		}
	}
	angle := num(e, "angle")
	if angle != 0 {
		c, s := math.Abs(math.Cos(angle)), math.Abs(math.Sin(angle))
		nw, nh := c*w+s*h, s*w+c*h
		x -= (nw - w) / 2
		y -= (nh - h) / 2
		w, h = nw, nh
	}
	return rect{x, y, w, h}
}

const groupTop = 75.0

func groupBounds(r rect) rect { return rect{r.x - 30, r.y - groupTop, r.w + 60, r.h + groupTop + 30} }
