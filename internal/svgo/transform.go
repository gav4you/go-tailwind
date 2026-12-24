package svgo

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// The float64() around products in this package keep a compiler from joining a
// multiplication and an addition, which rounds only once.

// transform is a part of the attribute of that name, such as "rotate(45)".
type transform struct {
	name string
	data []float64
}

// at is number i, or NaN for one that is missing, as in JavaScript.
func at(numbers []float64, i int) float64 {
	if i < 0 || i >= len(numbers) {
		return math.NaN()
	}
	return numbers[i]
}

// isSet says whether JavaScript takes a number for true.
func isSet(x float64) bool { return x == x && x != 0 }

func orZero(x float64) float64 {
	if isSet(x) {
		return x
	}
	return 0
}

const transformNames = `matrix|translate|scale|rotate|skewX|skewY`

var (
	transformParts = lazyregexp.New(spaceRE + `*(` + transformNames + `)` + spaceRE + `*\(` + spaceRE + `*(` + lineRE + `)` + spaceRE + `*\)[,` + spaceChars + `]*`)
	transformName  = lazyregexp.New(`^(?:` + transformNames + `)$`)
)

// parseTransforms reads an attribute. Numbers between two transforms belong to
// the first one.
func parseTransforms(s string) []transform {
	var transforms []transform
	read := func(part string) {
		if transformName.MatchString(part) {
			transforms = append(transforms, transform{name: part})
		} else if n := len(transforms); n > 0 {
			transforms[n-1].data = append(transforms[n-1].data, findNumbers(part)...)
		}
	}
	end := 0
	for _, m := range transformParts.FindAllStringSubmatchIndex(s, -1) {
		read(s[end:m[0]])
		read(s[m[2]:m[3]])
		read(s[m[4]:m[5]])
		end = m[1]
	}
	read(s[end:])
	if n := len(transforms); n == 0 || len(transforms[n-1].data) == 0 {
		return nil
	}
	return transforms
}

var anyNumber = lazyregexp.New(`[-+]?(?:[0-9]*\.[0-9]+|[0-9]+\.?)(?:[eE][-+]?[0-9]+)?`)

func findNumbers(s string) []float64 {
	var numbers []float64
	for _, at := range anyNumber.FindAllStringIndex(s, -1) {
		numbers = append(numbers, jsmath.Number(s[at[0]:at[1]]))
	}
	return numbers
}

// matrix is the numbers that stand for a transform. Those of "matrix(1 2)" are
// too few.
func (t transform) matrix() []float64 {
	x, y := at(t.data, 0), at(t.data, 1)
	switch t.name {
	case "translate":
		return []float64{1, 0, 0, 1, x, orZero(y)}
	case "scale":
		if !isSet(y) {
			y = x
		}
		return []float64{x, 0, 0, y, 0, 0}
	case "rotate":
		cos, sin := jsmath.Cos(radians(x)), jsmath.Sin(radians(x))
		cx, cy := orZero(y), orZero(at(t.data, 2))
		return []float64{cos, sin, -sin, cos, float64((1-cos)*cx) + float64(sin*cy), float64((1-cos)*cy) - float64(sin*cx)}
	case "skewX":
		return []float64{1, 0, jsmath.Tan(radians(x)), 1, 0, 0}
	case "skewY":
		return []float64{1, jsmath.Tan(radians(x)), 0, 1, 0, 0}
	}
	return t.data
}

func radians(degrees float64) float64 { return degrees * math.Pi / 180 }

func multiply(a, b []float64) []float64 {
	sum := func(i, j, k, l int) float64 { return float64(at(a, i)*at(b, j)) + float64(at(a, k)*at(b, l)) }
	return []float64{sum(0, 0, 2, 1), sum(1, 0, 3, 1), sum(0, 2, 2, 3), sum(1, 2, 3, 3), sum(0, 4, 2, 5) + at(a, 4), sum(1, 4, 3, 5) + at(a, 5)}
}

// multiplyAll gives the matrix for several transforms, or no numbers for none.
func multiplyAll(transforms []transform) []float64 {
	var m []float64
	for i, t := range transforms {
		if i == 0 {
			m = t.matrix()
		} else {
			m = multiply(m, t.matrix())
		}
	}
	return m
}

// convertTransform writes all transforms of an element as one, in the shortest
// form.
func (m *image) convertTransform() {
	m.each(func(n *node) {
		for _, name := range []string{"transform", "gradientTransform", "patternTransform"} {
			value, ok := n.lookup(name)
			if !ok {
				continue
			}
			short, err := shortTransform(value)
			if err != nil {
				m.err = err
			} else if short == "" {
				n.del(name)
			} else {
				n.set(name, short)
			}
		}
	})
}

func shortTransform(s string) (short string, err error) {
	transforms := parseTransforms(s)
	r := roundingFor(transforms)
	if len(transforms) > 1 {
		transforms = []transform{{"matrix", multiplyAll(transforms)}}
	}
	if len(transforms) == 1 && transforms[0].name == "matrix" {
		m := transforms[0].data
		if len(m) < 4 && isSet(at(m, 1)) && !isSet(at(m, 2)) {
			return "", errSVGO // It takes the missing number for one of a scale.
		}
		short := r.decompose(m)
		if len(r.print(short)) <= len(r.print(transforms)) {
			transforms = short
		}
	}
	var useful []transform
	for _, t := range transforms {
		r.round(t)
		if len(t.data) == 2 && (t.name == "translate" && !isSet(t.data[1]) || t.name == "scale" && t.data[0] == t.data[1]) {
			t.data = t.data[:1]
		}
		if !t.isUseless() {
			useful = append(useful, t)
		}
	}
	return r.print(useful), nil
}

// decompose looks for simple transforms that do the same as a matrix.
func (r rounding) decompose(m []float64) []transform {
	a, b, c, d, e, f := at(m, 0), at(m, 1), at(m, 2), at(m, 3), at(m, 4), at(m, 5)
	arc := func(radians float64) float64 { return toFixed(radians*180/math.Pi, r.length) }
	var transforms []transform
	add := func(name string, data ...float64) { transforms = append(transforms, transform{name, data}) }
	if isSet(f) {
		add("translate", e, f)
	} else if isSet(e) {
		add("translate", e)
	}
	sx := toFixed(jsmath.Hypot(a, b), r.matrix)
	sy := toFixed((float64(a*d)-float64(b*c))/sx, r.matrix)
	columns := float64(a*c) + float64(b*d)
	rows := float64(a*b) + float64(c*d)
	scaleFirst := rows != 0 || sx == sy
	switch {
	case !isSet(b) && isSet(c):
		add("skewX", arc(jsmath.Atan(c/sy)))
	case isSet(b) && !isSet(c):
		add("skewY", arc(jsmath.Atan(b/a)))
		sx, sy = a, d
	case !isSet(columns) || sx == 1 && sy == 1 || !scaleFirst:
		if !scaleFirst {
			sx, sy = jsmath.Hypot(a, c), jsmath.Hypot(b, d)
			if toFixed(a, r.matrix) < 0 {
				sx = -sx
			}
			if d < 0 || sign(b) == sign(c) && toFixed(d, r.matrix) == 0 {
				sy = -sy
			}
			add("scale", sx, sy)
		}
		angle := arc(jsmath.Acos(min(max(-1, a/sx), 1)))
		turn := b
		if !scaleFirst {
			turn *= sy
		}
		if turn < 0 {
			angle = -angle
		}
		rotates := isSet(angle)
		if rotates {
			add("rotate", angle)
		}
		if isSet(rows) && isSet(columns) {
			add("skewX", arc(jsmath.Atan(columns/float64(sx*sx))))
		}
		if rotates && (isSet(e) || isSet(f)) {
			// A rotation can have the translation in it, as its centre.
			transforms = transforms[1:]
			versine, sin, x, y, scale := 1-a/sx, b/sx, e, f, 1.0
			if !scaleFirst {
				sin, x, y, scale = b/sy, float64(e*sy), float64(f*sx), float64(sx*sy)
			}
			all := float64(float64(versine*versine)+float64(sin*sin)) * scale
			i := slices.IndexFunc(transforms, func(t transform) bool { return t.name == "rotate" })
			transforms[i].data = append(transforms[i].data, (float64(versine*x)-float64(sin*y))/all, (float64(versine*y)+float64(sin*x))/all)
		}
	case isSet(b) || isSet(c):
		return []transform{{"matrix", m}}
	}
	if scaleFirst && (sx != 1 || sy != 1) || len(transforms) == 0 {
		if sx == sy {
			add("scale", sx)
		} else {
			add("scale", sx, sy)
		}
	}
	return transforms
}

// sign is Math.sign.
func sign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return x
}

func (t transform) isUseless() bool {
	x, y := at(t.data, 0), at(t.data, 1)
	switch t.name {
	case "translate":
		return !isSet(x) && !isSet(y)
	case "rotate":
		return !isSet(x)
	case "skewX", "skewY":
		return !isSet(x) && len(t.data) == 1
	case "scale":
		return x == 1 && (len(t.data) < 2 || y == 1)
	}
	return x == 1 && at(t.data, 3) == 1 && !isSet(y) && !isSet(at(t.data, 2)) && !isSet(at(t.data, 4)) && !isSet(at(t.data, 5))
}

// rounding is how many digits numbers get after the point.
type rounding struct{ length, angle, matrix int }

// roundingFor gives no more digits to a result than the matrices have that it is
// made of.
func roundingFor(transforms []transform) rounding {
	r := rounding{length: 3, matrix: 5}
	afterPoint, all := 0, -1
	for _, t := range transforms {
		if t.name != "matrix" {
			continue
		}
		for _, x := range t.data[:min(4, len(t.data))] {
			s := jsmath.Format(x)
			if i := strings.IndexByte(s, '.'); i >= 0 {
				afterPoint = max(afterPoint, len(s)-i-1)
			}
			all = max(all, len(strings.Map(func(c rune) rune {
				if c < '0' || c > '9' {
					return -1
				}
				return c
			}, s)))
		}
	}
	if all < 0 {
		all = r.matrix
	}
	if afterPoint > 0 {
		r.matrix = min(r.matrix, afterPoint)
	}
	r.angle = max(0, min(r.length, all-2))
	return r
}

func (r rounding) round(t transform) {
	switch t.name {
	case "translate":
		smartRound(t.data, r.length)
	case "rotate":
		smartRound(t.data[:min(1, len(t.data))], r.angle)
		smartRound(t.data[min(1, len(t.data)):], r.length)
	case "skewX", "skewY":
		smartRound(t.data, r.angle)
	case "scale":
		smartRound(t.data, r.matrix)
	case "matrix":
		smartRound(t.data[:min(4, len(t.data))], r.matrix)
		smartRound(t.data[min(4, len(t.data)):], r.length)
	}
}

func (r rounding) print(transforms []transform) string {
	var b strings.Builder
	for _, t := range transforms {
		r.round(t)
		b.WriteString(t.name + "(")
		for i, x := range t.data {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(formatNumber(x))
		}
		b.WriteByte(')')
	}
	return b.String()
}

// smartRound leaves out one more digit where that changes a number by less than
// the last one can say.
func smartRound(numbers []float64, digits int) {
	for i, x := range numbers {
		switch {
		case digits == 0:
			numbers[i] = jsmath.Round(x)
		case toFixed(x, digits) != x:
			short := jsmath.Fixed(x, digits-1)
			if jsmath.Fixed(math.Abs(short-x), digits+1) >= 1/math.Pow10(digits) {
				short = jsmath.Fixed(x, digits)
			}
			numbers[i] = short
		}
	}
}
