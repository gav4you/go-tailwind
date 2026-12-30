package svgo

import (
	"math"
	"slices"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jssort"
)

// svgo's mergePaths, with its test whether two paths overlap: the hulls around
// their points must not (Gilbert, Johnson and Keerthi's algorithm).

// mergePaths joins paths that follow each other and have the same attributes.
func (m *image) mergePaths() {
	m.each(func(n *node) {
		removed := map[*node]bool{}
		var prev *node
		var before *outline // of prev and those that have joined it
		joined := false
		flush := func() {
			if joined {
				prev.set("d", printPath(withoutMoves(prev.path), -1))
			}
			joined = false
		}
		for _, c := range n.children {
			if !isPlainPath(c) {
				flush()
				prev = nil
				continue
			}
			if prev != nil && !c.hasMarkers() && sameAttrs(prev, c) {
				if before == nil {
					before = outlineOf(prev.commands())
				}
				next := outlineOf(c.commands())
				if !before.overlaps(next) {
					before.add(next)
					prev.path = append(prev.path, c.path...)
					joined = true
					removed[c] = true
					continue
				}
			}
			flush()
			prev, before = c, nil
		}
		flush()
		if len(removed) > 0 {
			n.children = slices.DeleteFunc(n.children, func(c *node) bool { return removed[c] })
		}
	})
}

func isPlainPath(n *node) bool {
	return n.kind == element && n.name == "path" && len(n.children) == 0 && n.has("d")
}

func (n *node) hasMarkers() bool {
	for _, name := range []string{"marker-start", "marker-mid", "marker-end"} {
		if _, ok := n.style(name); ok {
			return true
		}
	}
	return false
}

// sameAttrs says whether two paths have the same attributes but for d.
func sameAttrs(a, b *node) bool {
	return len(a.attrs) == len(b.attrs) && !slices.ContainsFunc(b.attrs, func(at attr) bool {
		v, ok := a.lookup(at.name)
		return at.name != "d" && (!ok || v != at.value)
	})
}

// outline is the points of a path, with a box around them and (0, 0).
type outline struct {
	shapes    []*shape // for each of its parts
	low, high point
}

func (o *outline) add(p *outline) {
	o.shapes = append(o.shapes, p.shapes...)
	o.low = point{min(o.low[0], p.low[0]), min(o.low[1], p.low[1])}
	o.high = point{max(o.high[0], p.high[0]), max(o.high[1], p.high[1])}
}

func (o *outline) overlaps(p *outline) bool {
	if o.high[0] <= p.low[0] || p.high[0] <= o.low[0] || o.high[1] <= p.low[1] || p.high[1] <= o.low[1] {
		return false
	}
	all := func(f func(s, t *shape) bool) bool {
		for _, s := range o.shapes {
			for _, t := range p.shapes {
				if !f(s, t) {
					return false
				}
			}
		}
		return true
	}
	return !all((*shape).isBeside) && !all(func(s, t *shape) bool { return !hullsOverlap(s.outerPoints(), t.outerPoints()) })
}

// shape is a list of points, with where the outermost ones are in it.
type shape struct {
	points                 []point
	minX, minY, maxX, maxY int
	hull                   *shape
}

func (s *shape) add(p point) {
	n := len(s.points)
	if n == 0 || p[1] > s.points[s.maxY][1] {
		s.maxY = n
	}
	if n == 0 || p[0] > s.points[s.maxX][0] {
		s.maxX = n
	}
	if n == 0 || p[1] < s.points[s.minY][1] {
		s.minY = n
	}
	if n == 0 || p[0] < s.points[s.minX][0] {
		s.minX = n
	}
	s.points = append(s.points, p)
}

func (s *shape) isBeside(t *shape) bool {
	return s.points[s.maxX][0] <= t.points[t.minX][0] || t.points[t.maxX][0] <= s.points[s.minX][0] ||
		s.points[s.maxY][1] <= t.points[t.minY][1] || t.points[t.maxY][1] <= s.points[s.minY][1]
}

func hullsOverlap(a, b *shape) bool {
	if len(a.points) < 3 || len(b.points) < 3 {
		return false
	}
	support := func(direction point) point { return minus(a.support(direction), b.support(negative(direction))) }
	simplex := []point{support(point{1, 0})}
	direction := negative(simplex[0])
	for range 10_000 {
		simplex = append(simplex, support(direction))
		if dot(direction, simplex[len(simplex)-1]) <= 0 {
			return false
		}
		if simplex, direction = nextSimplex(simplex, direction); simplex == nil {
			return true
		}
	}
	return true
}

// support is the point of a hull that is the farthest in a direction.
func (s *shape) support(direction point) point {
	i := s.minY
	switch {
	case direction[1] >= 0 && direction[0] < 0:
		i = s.maxY
	case direction[1] >= 0:
		i = s.maxX
	case direction[0] < 0:
		i = s.minX
	}
	i %= len(s.points)
	for highest := math.Inf(-1); ; {
		far := dot(s.points[i], direction)
		if !(far > highest) {
			break
		}
		highest = far
		i = (i + 1) % len(s.points)
	}
	if i == 0 {
		i = len(s.points)
	}
	return s.points[i-1]
}

// nextSimplex looks for (0, 0) in a line or triangle. It returns nil if it is in
// there, and otherwise the side that it is beyond, or only the last point if it is
// beyond none. That is so with points that aren't numbers: an arc that ends where
// it starts has some.
func nextSimplex(simplex []point, direction point) ([]point, point) {
	a, b := simplex[len(simplex)-1], simplex[len(simplex)-2]
	ab, ao := minus(b, a), negative(a)
	if len(simplex) == 2 {
		if dot(ab, ao) > 0 {
			return simplex, normal(ab, a)
		}
		return []point{a}, ao
	}
	c := simplex[0]
	ac := minus(c, a)
	if away := normal(ab, ac); dot(away, ao) > 0 {
		if dot(ab, ao) > 0 {
			return []point{b, a}, away
		}
		return []point{a}, ao
	}
	if away := normal(ac, ab); dot(away, ao) > 0 {
		if dot(ac, ao) > 0 {
			return []point{c, a}, away
		}
		return []point{a}, ao
	}
	return nil, direction
}

func negative(p point) point { return point{-p[0], -p[1]} }
func minus(p, q point) point { return point{p[0] - q[0], p[1] - q[1]} }
func dot(p, q point) float64 { return float64(p[0]*q[0]) + float64(p[1]*q[1]) }

// normal is at right angles to p, and away from from.
func normal(p, from point) point {
	n := point{-p[1], p[0]}
	if dot(n, negative(from)) < 0 {
		return negative(n)
	}
	return n
}

// outerPoints gives the hull of a shape: the points that a line around all of
// them goes through.
func (s *shape) outerPoints() *shape {
	if s.hull != nil {
		return s.hull
	}
	points := jssort.Sort(s.points, func(p, q point) int {
		by := p[0] - q[0]
		if p[0] == q[0] {
			by = p[1] - q[1]
		}
		switch {
		case by < 0:
			return -1
		case by > 0:
			return 1
		}
		return 0 // also if one isn't a number
	})
	half := func(order []point, isOuter func(p, outermost point) bool) (line []point, at int) {
		outermost := order[0]
		for _, p := range order {
			for len(line) >= 2 && cross(line[len(line)-2], line[len(line)-1], p) <= 0 {
				line = line[:len(line)-1]
			}
			if isOuter(p, outermost) {
				outermost = p
				at = len(line)
			}
			line = append(line, p)
		}
		return line[:len(line)-1], at
	}
	lower, bottom := half(points, func(p, q point) bool { return p[1] < q[1] })
	slices.Reverse(points)
	upper, top := half(points, func(p, q point) bool { return p[1] > q[1] })
	s.hull = &shape{points: slices.Concat(lower, upper), maxX: len(lower), minY: bottom}
	if n := len(s.hull.points); n > 0 {
		s.hull.maxY = (len(lower) + top) % n
	}
	return s.hull
}

func cross(o, a, b point) float64 {
	return float64((a[0]-o[0])*(b[1]-o[1])) - float64((a[1]-o[1])*(b[0]-o[0]))
}

func middle(p, q point) point { return point{0.5 * (p[0] + q[0]), 0.5 * (p[1] + q[1])} }

// outlineOf gives points around each part of a path.
func outlineOf(path []command) *outline {
	all := new(outline)
	var s *shape
	var control point // how far the last control point is from the end of its curve
	var before byte
	for _, c := range toAbsolute(path) {
		p := func(i int) point { return point{c.args[i], c.args[i+1]} }
		var base point
		if c.name == 'M' {
			s = new(shape)
			all.shapes = append(all.shapes, s)
		} else {
			base = s.points[len(s.points)-1]
		}
		switch c.name {
		case 'H':
			s.add(point{c.args[0], base[1]})
		case 'V':
			s.add(point{base[0], c.args[0]})
		case 'Q':
			s.add(p(0))
			control = minus(p(2), p(0))
		case 'T':
			if before == 'Q' || before == 'T' {
				at := point{base[0] + control[0], base[1] + control[1]}
				s.add(at)
				control = minus(p(0), at)
			}
		case 'C':
			s.add(middle(base, p(0)))
			s.add(middle(p(0), p(2)))
			s.add(middle(p(2), p(4)))
			control = minus(p(4), p(2))
		case 'S':
			at := base
			if before == 'C' || before == 'S' {
				s.add(point{base[0] + float64(0.5*control[0]), base[1] + float64(0.5*control[1])})
				at = point{base[0] + control[0], base[1] + control[1]}
			}
			s.add(middle(at, p(0)))
			s.add(middle(p(0), p(2)))
			control = minus(p(2), p(0))
		case 'A':
			curves := arcToCurves(base, c.args)
			for i := range len(curves) / 3 {
				var curve [3]point
				for j, q := range curves[3*i : 3*i+3] {
					curve[j] = point{q[0] + base[0], q[1] + base[1]}
				}
				s.add(middle(base, curve[0]))
				s.add(middle(curve[0], curve[1]))
				s.add(middle(curve[1], curve[2]))
				if 3*i+3 < len(curves) {
					base = curve[2]
					s.add(base)
				}
			}
		}
		if n := len(c.args); n >= 2 {
			s.add(p(n - 2))
		}
		before = c.name
	}
	for _, s := range all.shapes {
		all.low = point{min(all.low[0], s.points[s.minX][0]), min(all.low[1], s.points[s.minY][1])}
		all.high = point{max(all.high[0], s.points[s.maxX][0]), max(all.high[1], s.points[s.maxY][1])}
	}
	return all
}

func toAbsolute(path []command) []command {
	var start, cursor point
	absolute := make([]command, len(path))
	for i, c := range path {
		name := c.name &^ 0x20
		args := slices.Clone(c.args)
		points := args
		switch name {
		case 'Z':
			cursor = start
		case 'H', 'V':
			axis := 0
			if name == 'V' {
				axis = 1
			}
			if name != c.name {
				args[0] += cursor[axis]
			}
			cursor[axis] = args[0]
		case 'A':
			points = args[5:]
			fallthrough
		default:
			if name != c.name {
				for j := range points {
					points[j] += cursor[j%2]
				}
			}
			cursor = point(points[len(points)-2:])
			if name == 'M' {
				start = cursor
			}
		}
		absolute[i] = command{name, args}
	}
	return absolute
}

// arcToCurves gives the points of curves that are about the same as an arc. The
// points of each are measured from its start. SVGO has it from Snap.svg
// (Apache-2.0, Adobe Systems Incorporated).
func arcToCurves(from point, args []float64) []point {
	pi := math.Pi
	turn := pi / 180 * orZero(args[2])
	rotate := func(p point, by float64) point {
		sin, cos := jsmath.Sin(by), jsmath.Cos(by)
		return point{float64(p[0]*cos) - float64(p[1]*sin), float64(p[0]*sin) + float64(p[1]*cos)}
	}
	// The original has the x that is turned already in the y.
	twice := func(p point) point {
		p[0] = rotate(p, -turn)[0]
		p[1] = rotate(p, -turn)[1]
		return p
	}
	from, to := twice(from), twice(point{args[5], args[6]})
	rx, ry := args[0], args[1]
	large, sweep := args[3] != 0, args[4] != 0
	x, y := (from[0]-to[0])/2, (from[1]-to[1])/2
	if h := float64(x*x)/float64(rx*rx) + float64(y*y)/float64(ry*ry); h > 1 {
		h = math.Sqrt(h)
		rx, ry = h*rx, h*ry
	}
	rx2, ry2 := rx*rx, ry*ry
	k := math.Sqrt(math.Abs((float64(rx2*ry2) - float64(float64(rx2*y)*y) - float64(float64(ry2*x)*x)) / (float64(float64(rx2*y)*y) + float64(float64(ry2*x)*x))))
	if large == sweep {
		k = -k
	}
	cx := float64(float64(k*rx)*y)/ry + float64((from[0]+to[0])/2)
	cy := float64(float64(k*-ry)*x)/rx + float64((from[1]+to[1])/2)
	angle := func(p point) float64 {
		a := jsmath.Asin(jsmath.Fixed((p[1]-cy)/ry, 9))
		if p[0] < cx {
			a = pi - a
		}
		if a < 0 {
			a = float64(pi*2) + a
		}
		return a
	}
	start, end := angle(from), angle(to)
	if sweep && start > end {
		start -= pi * 2
	}
	if !sweep && end > start {
		end -= pi * 2
	}

	var curves []point
	for isLast := false; !isLast; {
		// A curve goes no more than a third around.
		stop, at := end, to
		third := pi * 120 / 180
		if isLast = !(math.Abs(end-start) > third); !isLast {
			if !(sweep && end > start) {
				third = -third
			}
			stop = start + third
			at = point{cx + float64(rx*jsmath.Cos(stop)), cy + float64(ry*jsmath.Sin(stop))}
		}
		t := jsmath.Tan((stop - start) / 4)
		hx, hy := float64(4.0/3*rx)*t, float64(4.0/3*ry)*t
		curves = append(curves,
			point{-hx * jsmath.Sin(start), hy * jsmath.Cos(start)},
			point{at[0] + float64(hx*jsmath.Sin(stop)) - from[0], at[1] - float64(hy*jsmath.Cos(stop)) - from[1]},
			minus(at, from))
		start, from = stop, at
	}
	for i, p := range curves {
		curves[i] = rotate(p, turn)
	}
	return curves
}
