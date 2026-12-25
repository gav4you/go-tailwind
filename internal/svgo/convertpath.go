package svgo

// svgo's convertPathData: a path gets the transform worked in, relative or
// absolute points as is shorter, arcs in place of curves, and round numbers.

import (
	"math"
	"slices"

	"github.com/gav4you/go4wind/internal/jsmath"
)

// pathDigits is how many digits the numbers in a path get after the point.
const pathDigits = 3

// tolerance is how far a shorter path may be from the first one. It is a
// variable because Go works with constants exactly, and JavaScript rounds.
var tolerance = 0.001

type point [2]float64

// segment is a command with what this step has to know about it.
type segment struct {
	command
	base, end point     // where it starts and ends
	curve     []float64 // the curve that it was, if it is an arc now
}

func (m *image) convertPathData() {
	m.each((*node).applyTransform)
	m.each(func(n *node) {
		if !data().PathElems[n.name] || !n.has("d") || len(n.commands()) == 0 {
			return
		}
		stroke, stroked := n.style("stroke")
		linecap, hasLinecap := n.style("stroke-linecap")
		linejoin, _ := n.style("stroke-linejoin")
		_, hasMarkers := n.style("marker-mid")
		stroked = stroked && stroke != "none"
		s := simplifier{
			path:       relativePath(n.commands()),
			hasMarkers: hasMarkers,
			hasCaps:    stroked && hasLinecap && linecap != "butt",
			canClose:   !stroked || linecap == "round" && linejoin == "round",
		}
		if path := s.run(); s.err != nil {
			m.err = s.err
		} else {
			n.setCommands(mixedPath(path))
		}
	})
}

// relativePath makes all commands relative but the first one.
func relativePath(path []command) []*segment {
	var start, cursor point
	segments := make([]*segment, len(path))
	for i, c := range path {
		s := &segment{command: c, base: cursor}
		name := c.name | 0x20
		points := c.args
		switch name {
		case 'z':
			cursor = start
		case 'h', 'v':
			axis := 0
			if name == 'v' {
				axis = 1
			}
			if name != c.name {
				c.args[0] -= cursor[axis]
			}
			cursor[axis] += c.args[0]
		case 'a':
			points = c.args[5:]
			fallthrough
		default:
			if name != c.name {
				for j := range points {
					points[j] -= cursor[j%2]
				}
			}
			cursor[0] += points[len(points)-2]
			cursor[1] += points[len(points)-1]
			if name == 'm' {
				start = cursor
			}
		}
		if i > 0 && name != 'z' {
			s.name = name
		}
		s.end = cursor
		segments[i] = s
	}
	return segments
}

// simplifier goes through a path, and shortens or drops its commands.
type simplifier struct {
	path       []*segment // what is left of it
	hasMarkers bool       // at the points
	hasCaps    bool       // so that a line without a length can be seen
	canClose   bool       // with "z" in place of a line to the start

	prev       *segment // the last one that stays
	at, start  point    // where the rounded path has got to, and where its last part starts
	control    point    // of the curve before, for "t"
	hasControl bool
	err        error
}

func (s *simplifier) get(i int) *segment {
	if i < len(s.path) {
		return s.path[i]
	}
	return nil
}

func (s *simplifier) run() []*segment {
	var kept []*segment
	s.prev = new(segment)
	for ; len(s.path) > 0; s.path = s.path[1:] {
		item := s.path[0]
		control, hasControl := s.control, s.hasControl
		s.hasControl = false
		if item.name|0x20 == 'z' {
			s.at = s.start
			if s.prev.name|0x20 == 'z' {
				continue
			}
		} else if !s.simplify(item, control, hasControl) {
			continue
		}
		if item.name|0x20 == 'z' && s.canClose && math.Abs(item.base[0]-item.end[0]) < tolerance/10 && math.Abs(item.base[1]-item.end[1]) < tolerance/10 {
			continue
		}
		switch item.name {
		case 'q':
			s.control, s.hasControl = point{item.args[0] + item.base[0], item.args[1] + item.base[1]}, true
		case 't':
			s.control, s.hasControl = item.end, true
			if hasControl {
				s.control = reflect(control, item.base)
			}
		}
		s.prev = item
		kept = append(kept, item)
	}
	return kept
}

// simplify makes the next command shorter. It returns false if the path is the
// same without it. control is where a "q" before it has its control point.
func (s *simplifier) simplify(item *segment, control point, hasControl bool) bool {
	prev, next := s.prev, s.get(1)
	curve := item.args
	if item.name == 's' {
		curve = smoothCurve(prev.args, item.args)
	}
	if (item.name == 'c' || item.name == 's') && isConvex(curve) {
		if c, ok := findCircle(curve); ok {
			if next, ok = s.makeArcs(curve, c); !ok {
				return false
			}
		}
	}

	// The rounded path up to here ends a bit off the exact one.
	name, args := item.name, item.args
	switch name {
	case 'M':
	case 'h':
		args[0] += item.base[0] - s.at[0]
	case 'v':
		args[0] += item.base[1] - s.at[1]
	default:
		points := args
		if name == 'a' {
			points = args[5:]
		}
		for j := range points {
			points[j] += item.base[j%2] - s.at[j%2]
		}
	}
	roundPoints(args)
	switch name {
	case 'h':
		s.at[0] += args[0]
	case 'v':
		s.at[1] += args[0]
	default:
		s.at[0] += args[len(args)-2]
		s.at[1] += args[len(args)-1]
	}
	roundPoints(s.at[:])
	if name|0x20 == 'm' {
		s.start = s.at
	}

	height := math.NaN()
	if name == 'a' {
		height = sagitta(args[0], args[1], args)
		for digits := pathDigits; digits >= 0; digits-- {
			radius := toFixed(args[0], digits)
			if !(math.Abs(height-sagitta(radius, radius, args)) < tolerance) {
				break
			}
			args[0], args[1] = radius, radius
		}
	}

	straight := false
	switch name {
	case 'c', 's':
		curve := curve
		if name == 'c' {
			curve = args
		}
		if straight = isStraight(curve); straight {
			next.makeLonghand('s', args)
		}
	case 'q':
		if straight = isStraight(args); straight {
			next.makeLonghand('t', args)
		}
	case 't':
		straight = prev.name != 'q' && prev.name != 't'
	case 'a':
		straight = args[0] == 0 || args[1] == 0 || height < tolerance
	}
	if straight {
		name, args = 'l', args[len(args)-2:]
	}

	if name == 'c' {
		if q, ok := quadratic(item.base, args); ok && len(printNumbers(q)) < len(printNumbers(args)) {
			name, args = 'q', q
			next.makeLonghand('s', args)
		}
	}
	if name == 'l' {
		if args[1] == 0 {
			name, args = 'h', args[:1]
		} else if args[0] == 0 {
			name, args = 'v', args[1:]
		}
	}

	if !s.hasMarkers && (name == 'm' || name == 'h' || name == 'v') && name == prev.name|0x20 && (name == 'm' || (prev.args[0] >= 0) == (args[0] >= 0)) {
		for j, x := range args {
			prev.args[j] += x
		}
		prev.end = item.end
		return false
	}

	if name == 'q' && prev.name == 't' && !hasControl {
		// There was a command between the two, and svgo has forgotten the point.
		s.err = errSVGO
		return false
	}
	if (name == 'c' || name == 'q') && s.isSmooth(name, args, item.base, control) {
		if name == 'c' {
			name = 's'
		} else {
			name = 't'
		}
		args = args[2:]
	}

	if !s.hasCaps && name|0x20 != 'm' {
		points := args
		if name == 'a' {
			points = args[5:]
		}
		if !slices.ContainsFunc(points, func(x float64) bool { return x != 0 }) {
			return false
		}
	}
	if (name == 'l' || name == 'h' || name == 'v') && (s.canClose || next != nil && next.name|0x20 == 'z') &&
		math.Abs(s.start[0]-item.end[0]) < tolerance && math.Abs(s.start[1]-item.end[1]) < tolerance {
		name, args = 'z', nil
	}
	item.name, item.args = name, args
	return true
}

// makeArcs puts an arc, or two for a full circle, in the place of the next curve
// and those that follow it, if that is shorter. It also returns the command after
// the last curve that it looked at, and false if the arc before goes on instead.
func (s *simplifier) makeArcs(curve []float64, c circle) (next *segment, stays bool) {
	item, prev := s.path[0], s.prev
	radius := []float64{c.radius}
	roundPoints(radius)
	sweep := 0.0
	if float64(curve[5]*curve[0])-float64(curve[4]*curve[1]) > 0 {
		sweep = 1
	}
	newArc := func(base, end point, x, y float64) *segment {
		return &segment{command: command{'a', []float64{radius[0], radius[0], 0, 0, sweep, x, y}}, base: base, end: end}
	}
	arc := newArc(item.base, item.end, curve[4], curve[5])
	arcs, curves := []*segment{arc}, []*segment{item}
	angle := c.angle(curve)
	turn := func(by float64) {
		if angle += by; angle > math.Pi {
			arc.args[3] = 1
		}
	}
	endAt := func(end point) {
		arc.end = end
		arc.args[5] = end[0] - arc.base[0]
		arc.args[6] = end[1] - arc.base[1]
	}

	var before []float64
	if prev.name == 'c' && isConvex(prev.args) {
		before = prev.args
	} else if prev.name == 'a' {
		before = prev.curve
	}
	hasPrev := 0
	if before != nil {
		if whole := c.move(before[4], before[5]); whole.has(before) {
			curves = []*segment{prev, item}
			arc.base = prev.base
			endAt(arc.end)
			turn(whole.angle(before))
			hasPrev = 1
		}
	}

	c = c.move(-curve[4], -curve[5])
	first := "" // point of a curve that can't be "s" any more
	j := 1
	for ; ; j++ {
		next = s.get(j)
		if next == nil || next.name != 'c' && next.name != 's' {
			break
		}
		curve := next.args
		if next.name == 's' {
			curve = smoothCurve(s.path[j-1].args, next.args)
			first = printRounded(command{'c', curve[:2]})
		}
		if !isConvex(curve) || !c.has(curve) {
			break
		}
		by := c.angle(curve)
		if angle+by-2*math.Pi > 1e-3 {
			angle += by
			break
		}
		turn(by)
		curves = append(curves, next)
		if 2*math.Pi-angle > 1e-3 {
			endAt(next.end)
			c = c.move(-curve[4], -curve[5])
			continue
		}
		// One arc can't end where it starts.
		arc.args[5] = 2 * (c.center[0] - curve[4])
		arc.args[6] = 2 * (c.center[1] - curve[5])
		arc.end = point{arc.base[0] + arc.args[5], arc.base[1] + arc.args[6]}
		arcs = append(arcs, newArc(arc.end, next.end, next.end[0]-arc.end[0], next.end[1]-arc.end[1]))
		j++
		break
	}

	length := func(list []*segment) (n int) {
		for _, s := range list {
			n += len(printRounded(s.command))
		}
		return n
	}
	if length(arcs)+len(first) >= length(curves) {
		return next, true
	}
	s.get(j).makeLonghand('s', s.path[j-1].args)
	if hasPrev > 0 {
		roundPoints(arcs[0].args)
		s.at[0] += arcs[0].args[5] - prev.args[len(prev.args)-2]
		s.at[1] += arcs[0].args[6] - prev.args[len(prev.args)-1]
		prev.name, prev.args, prev.end = 'a', arcs[0].args, arcs[0].end
		item.base = prev.end
		arcs = arcs[1:]
	}
	if len(curves) == 1 {
		item.curve = slices.Clone(curve)
	} else if n := len(curves) - 1 - hasPrev; n > 0 {
		if len(arcs) > 1 {
			s.path[n] = arcs[1]
			n--
		}
		s.path = s.path[n:]
		s.path[0] = item
	}
	if len(arcs) == 0 {
		return next, false
	}
	item.name, item.args, item.end = 'a', arcs[0].args, arcs[0].end
	return next, true
}

// makeLonghand gives a curve that leaves out its first control point what the
// arguments of the command before make of it.
func (s *segment) makeLonghand(name byte, before []float64) {
	if s == nil || s.name != name {
		return
	}
	s.name = 'c'
	if name == 't' {
		s.name = 'q'
	}
	s.args = smoothCurve(before, s.args)
}

// smoothCurve puts the first control point before the arguments.
func smoothCurve(before, args []float64) []float64 {
	n := len(before)
	return append([]float64{at(before, n-2) - at(before, n-4), at(before, n-1) - at(before, n-3)}, args...)
}

// isSmooth says whether the first control point of a curve is where one expects
// it after the command before.
func (s *simplifier) isSmooth(name byte, args []float64, base, control point) bool {
	near := func(x, y float64) bool { return math.Abs(x) < tolerance && math.Abs(y) < tolerance }
	prev := s.prev.args
	switch {
	case name == 'c' && s.prev.name == 'c':
		return near(args[0]+(prev[2]-prev[4]), args[1]+(prev[3]-prev[5]))
	case name == 'c' && s.prev.name == 's':
		return near(args[0]+(prev[0]-prev[2]), args[1]+(prev[1]-prev[3]))
	case name == 'c':
		return near(args[0], args[1])
	case s.prev.name == 'q':
		return near(args[0]-(prev[2]-prev[0]), args[1]-(prev[3]-prev[1]))
	case s.prev.name == 't':
		expected := reflect(control, base)
		return near(expected[0]-(args[0]+base[0]), expected[1]-(args[1]+base[1]))
	}
	return false
}

// quadratic looks for a curve with one control point that is the same.
func quadratic(base point, args []float64) (q []float64, ok bool) {
	q = slices.Clone(args[2:])
	for i, start := range base {
		x1 := float64(0.75*(start+args[i])) - float64(0.25*start)
		x2 := float64(0.75*(start+args[i+2])) - float64(0.25*(start+args[i+4]))
		if !(math.Abs(x1-x2) < tolerance*2) {
			return nil, false
		}
		q[i] = x1 + x2 - start
	}
	roundPoints(q)
	return q, true
}

// mixedPath writes points as absolute ones where that is shorter.
func mixedPath(path []*segment) []command {
	mixed := make([]command, 0, len(path))
	for i, s := range path {
		c := s.command
		if i > 0 && c.name|0x20 != 'z' {
			relative, absolute := slices.Clone(c.args), slices.Clone(c.args)
			switch points := absolute; c.name {
			case 'h':
				absolute[0] += s.base[0]
			case 'v':
				absolute[0] += s.base[1]
			case 'a':
				points = absolute[5:]
				fallthrough
			default:
				for j := range points {
					points[j] += s.base[j%2]
				}
			}
			roundPoints(absolute)
			roundPoints(relative)
			long, short := len(printNumbers(relative)), len(printNumbers(absolute))
			prev := mixed[i-1]
			if short < long && !(c.name == prev.name && short == long-1 && (c.args[0] < 0 || c.args[0] > 0 && c.args[0] < 1 && hasFraction(prev.args))) {
				c = command{c.name - 0x20, absolute}
			}
		}
		mixed = append(mixed, c)
	}
	return mixed
}

// hasFraction says whether the last number is one with digits after the point.
func hasFraction(numbers []float64) bool {
	return isSet(math.Mod(at(numbers, len(numbers)-1), 1))
}

// roundPoints leaves out one more digit where that is as good.
func roundPoints(numbers []float64) {
	for i, x := range numbers {
		if fixed := toFixed(x, pathDigits); fixed != x {
			numbers[i] = toFixed(x, pathDigits-1)
			if toFixed(math.Abs(numbers[i]-x), pathDigits+1) >= tolerance {
				numbers[i] = fixed
			}
		}
	}
}

func printRounded(c command) string {
	numbers := slices.Clone(c.args)
	roundPoints(numbers)
	return string(c.name) + printNumbers(numbers)
}

func reflect(p, base point) point {
	return point{float64(2*base[0]) - p[0], float64(2*base[1]) - p[1]}
}

func distance(p, q point) float64 {
	x, y := p[0]-q[0], p[1]-q[1]
	return math.Sqrt(float64(x*x) + float64(y*y))
}

// sagitta is the height of an arc with these radii and the end of args, or NaN
// if it is more than half a circle, or not one of a circle.
func sagitta(rx, ry float64, args []float64) float64 {
	if args[3] == 1 || math.Abs(rx-ry) > tolerance {
		return math.NaN()
	}
	chord := distance(point{args[5], args[6]}, point{})
	if chord > rx*2 {
		return math.NaN()
	}
	return rx - math.Sqrt(float64(rx*rx)-float64(0.25*float64(chord*chord)))
}

// isStraight says whether the control points of a curve are on the line to its
// end.
func isStraight(args []float64) bool {
	i := len(args) - 2
	a, b := -args[i+1], args[i]
	d := 1 / (float64(a*a) + float64(b*b))
	if i <= 1 || d != d || math.IsInf(d, 0) {
		return false
	}
	for i -= 2; i >= 0; i -= 2 {
		off := float64(a*args[i]) + float64(b*args[i+1])
		if math.Sqrt(float64(off*off)*d) > tolerance {
			return false
		}
	}
	return true
}

// isConvex says whether a curve bends to one side only.
func isConvex(c []float64) bool {
	p, ok := intersection(point{}, point{c[2], c[3]}, point{c[0], c[1]}, point{c[4], c[5]})
	for i, x := range p {
		ok = ok && (c[i+2] < x) == (x < 0) && (c[i+4] < x) == (x < c[i])
	}
	return ok
}

// intersection is where the line from p to q meets the one from r to s.
func intersection(p, q, r, s point) (at point, ok bool) {
	a1, b1, c1 := p[1]-q[1], q[0]-p[0], float64(p[0]*q[1])-float64(q[0]*p[1])
	a2, b2, c2 := r[1]-s[1], s[0]-r[0], float64(r[0]*s[1])-float64(r[1]*s[0])
	d := float64(a1*b2) - float64(a2*b1)
	at = point{(float64(b1*c2) - float64(b2*c1)) / d, (float64(a1*c2) - float64(a2*c1)) / -d}
	return at, d != 0 && !math.IsNaN(at[0]-at[0]) && !math.IsNaN(at[1]-at[1])
}

type circle struct {
	center point
	radius float64
}

func (c circle) move(x, y float64) circle {
	return circle{point{c.center[0] + x, c.center[1] + y}, c.radius}
}

// slack is how far a curve may be from the circle.
func (c circle) slack() float64 { return min(2.5*tolerance, float64(0.5*c.radius)/100) }

// has says whether a curve is a part of the circle.
func (c circle) has(curve []float64, places ...float64) bool {
	if places == nil {
		places = []float64{0, 0.25, 0.5, 0.75, 1}
	}
	return !slices.ContainsFunc(places, func(t float64) bool {
		return !(math.Abs(distance(pointOn(curve, t), c.center)-c.radius) <= c.slack())
	})
}

// angle is that of the arc from the start of a curve to its end.
func (c circle) angle(curve []float64) float64 {
	x1, y1 := -c.center[0], -c.center[1]
	x2, y2 := curve[4]-c.center[0], curve[5]-c.center[1]
	lengths := float64(float64(x1*x1)+float64(y1*y1)) * float64(float64(x2*x2)+float64(y2*y2))
	return jsmath.Acos((float64(x1*x2) + float64(y1*y2)) / math.Sqrt(lengths))
}

// pointOn is the point of a curve at t, which goes from 0 to 1.
func pointOn(curve []float64, t float64) point {
	left := 1 - t
	a, b, c := float64(float64(3*float64(left*left))*t), float64(float64(3*left)*float64(t*t)), float64(float64(t*t)*t)
	return point{
		float64(a*curve[0]) + float64(b*curve[2]) + float64(c*curve[4]),
		float64(a*curve[1]) + float64(b*curve[3]) + float64(c*curve[5]),
	}
}

// findCircle gives the circle that a curve is a part of.
func findCircle(curve []float64) (c circle, ok bool) {
	middle := pointOn(curve, 0.5)
	m1 := point{middle[0] / 2, middle[1] / 2}
	m2 := point{(middle[0] + curve[4]) / 2, (middle[1] + curve[5]) / 2}
	center, ok := intersection(m1, point{m1[0] + m1[1], m1[1] - m1[0]}, m2, point{m2[0] + (m2[1] - middle[1]), m2[1] - (m2[0] - middle[0])})
	c = circle{center, distance(point{}, center)}
	return c, ok && c.radius < 1e15 && c.has(curve, 0.25, 0.75)
}

// applyTransform works the transform of a path into its points.
func (n *node) applyTransform() {
	value := n.attr("transform")
	if value == "" || !n.has("d") || n.has("id") || n.has("style") ||
		slices.ContainsFunc(n.attrs, func(a attr) bool {
			return data().ReferencesProps[a.name] && urlReference.MatchString(a.value)
		}) {
		return
	}
	m := multiplyAll(parseTransforms(value))
	a, b, c, d := at(m, 0), at(m, 1), at(m, 2), at(m, 3)
	stroke, _ := n.style("stroke")
	stroked := stroke != "" && stroke != "none"
	if stroked && (a != d || b != -c) && (a != -d || b != c) {
		return
	}
	defer n.del("transform")
	if valid := len(m) >= 6 && !slices.ContainsFunc(m[:6], func(x float64) bool { return x != x }); valid {
		transformPath(n.commands(), m)
	} else if data().PathElems[n.name] {
		return // svgo makes a path of NaN here.
	}
	if scale := jsmath.Fixed(math.Sqrt(float64(a*a)+float64(b*b)), 5); stroked && scale != 1 && n.attr("vector-effect") != "non-scaling-stroke" {
		width, _ := n.style("stroke-width")
		if width == "" {
			width = "1"
		}
		for _, a := range []attr{{"stroke-width", width}, {"stroke-dashoffset", n.attr("stroke-dashoffset")}, {"stroke-dasharray", n.attr("stroke-dasharray")}} {
			if a.name == "stroke-width" || n.has(a.name) {
				n.set(a.name, anyNumber.ReplaceAllStringFunc(trim(a.value), func(s string) string {
					return formatNumber(jsmath.Number(s) * scale)
				}))
			}
		}
	}
}

// transformPath changes the points of a path in place.
func transformPath(path []command, m []float64) {
	var start, cursor point
	move := func(p []float64, relative bool) {
		x := float64(m[0]*p[0]) + float64(m[2]*p[1])
		y := float64(m[1]*p[0]) + float64(m[3]*p[1])
		if !relative {
			x += m[4]
			y += m[5]
		}
		p[0], p[1] = x, y
	}
	for i := range path {
		c := &path[i]
		name := c.name | 0x20
		relative := name == c.name
		origin := cursor
		if !relative {
			origin = point{}
		}
		switch name {
		case 'z':
			cursor = start
			continue
		case 'h', 'v':
			// A line that can go anywhere.
			x, y := c.args[0], cursor[1]-origin[1]
			if name == 'v' {
				x, y = cursor[0]-origin[0], x
			}
			c.name, c.args = c.name-name+'l', []float64{x, y}
		}
		last := c.args[len(c.args)-2:]
		end := point{origin[0] + last[0], origin[1] + last[1]}
		if name == 'a' {
			from := cursor
			if relative {
				from = point{}
			}
			transformArc(from, c.args, m)
			if angle := c.args[2]; math.Abs(angle) > 80 {
				c.args[0], c.args[1] = c.args[1], c.args[0]
				if angle > 0 {
					c.args[2] = angle - 90
				} else {
					c.args[2] = angle + 90
				}
			}
			move(last, relative)
		} else {
			for p := range slices.Chunk(c.args, 2) {
				move(p, relative)
			}
		}
		cursor = end
		if name == 'm' {
			start = cursor
		}
	}
}

// transformArc changes the radii and the angle of an arc that starts at from.
func transformArc(from point, arc, m []float64) {
	x, y := arc[5]-from[0], arc[6]-from[1]
	a, b := arc[0], arc[1]
	turn := radians(arc[2])
	cos, sin := jsmath.Cos(turn), jsmath.Sin(turn)
	if a > 0 && b > 0 {
		// Radii that are too small to get to the end grow.
		p, q := float64(x*cos)+float64(y*sin), float64(y*cos)-float64(x*sin)
		if h := float64(p*p)/float64(float64(4*a)*a) + float64(q*q)/float64(float64(4*b)*b); h > 1 {
			a *= math.Sqrt(h)
			b *= math.Sqrt(h)
		}
	}
	e := multiply(m, []float64{a * cos, a * sin, -b * sin, b * cos, 0, 0})
	last := float64(e[2]*e[2]) + float64(e[3]*e[3])
	sum := float64(e[0]*e[0]) + float64(e[1]*e[1]) + last
	root := float64(jsmath.Hypot(e[0]-e[3], e[1]+e[2]) * jsmath.Hypot(e[0]+e[3], e[1]-e[2]))
	if !isSet(root) { // a circle
		arc[0] = math.Sqrt(sum / 2)
		arc[1] = arc[0]
		arc[2] = 0
	} else {
		major, minor := float64((sum+root)/2), float64((sum-root)/2)
		isMajor := math.Abs(major-last) > 1e-6
		off := minor - last
		if isMajor {
			off = major - last
		}
		rows := float64(e[0]*e[2]) + float64(e[1]*e[3])
		term1 := float64(e[0]*off) + float64(e[2]*rows)
		term2 := float64(e[1]*off) + float64(e[3]*rows)
		arc[0], arc[1] = math.Sqrt(major), math.Sqrt(minor)
		term, negative := term2, term1 > 0
		if isMajor {
			term, negative = term1, term2 < 0
		}
		angle := jsmath.Acos(term / jsmath.Hypot(term1, term2))
		if negative {
			angle = -angle
		}
		arc[2] = angle * 180 / math.Pi
	}
	if (m[0] < 0) != (m[3] < 0) {
		arc[4] = 1 - arc[4]
	}
}
