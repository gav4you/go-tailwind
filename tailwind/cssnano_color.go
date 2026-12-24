package tailwind

// Port of colord 2.9 (MIT, Vlad Shilov) with its plugins names and minify, as
// cssnano uses it.

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// colord is a colour in sRGB. a is from 0 to 1, the others from 0 to 255.
type colord struct{ r, g, b, a float64 }

const colordNumber = `([+-]?\d*\.?\d+)`

var (
	colordHexRe = lazyregexp.New(`^#[0-9a-fA-F]{3,8}$`)
	colordRGBRe = [2]*lazyregexp.Regexp{
		lazyregexp.New(jsRe(`(?i)^rgba?\(\s*` + colordNumber + `(%)?\s*,\s*` + colordNumber + `(%)?\s*,\s*` + colordNumber + `(%)?\s*(?:,\s*` + colordNumber + `(%)?\s*)?\)$`)),
		lazyregexp.New(jsRe(`(?i)^rgba?\(\s*` + colordNumber + `(%)?\s+` + colordNumber + `(%)?\s+` + colordNumber + `(%)?\s*(?:\/\s*` + colordNumber + `(%)?\s*)?\)$`)),
	}
	colordHSLRe = [2]*lazyregexp.Regexp{
		lazyregexp.New(jsRe(`(?i)^hsla?\(\s*` + colordNumber + `(deg|rad|grad|turn)?\s*,\s*` + colordNumber + `%\s*,\s*` + colordNumber + `%\s*(?:,\s*` + colordNumber + `(%)?\s*)?\)$`)),
		lazyregexp.New(jsRe(`(?i)^hsla?\(\s*` + colordNumber + `(deg|rad|grad|turn)?\s+` + colordNumber + `%\s+` + colordNumber + `%\s*(?:\/\s*` + colordNumber + `(%)?\s*)?\)$`)),
	}
)

// parseColord reads a colour. ok is false for what is none.
func parseColord(s string) (c colord, ok bool) {
	s = jsTrim(s)
	alpha := func(number, percent string) float64 {
		switch {
		case number == "":
			return 1
		case percent != "":
			return clamp(jsmath.ParseFloat(number)/100, 0, 1)
		}
		return clamp(jsmath.ParseFloat(number), 0, 1)
	}
	match := func(re [2]*lazyregexp.Regexp) []string {
		if m := re[0].FindStringSubmatch(s); m != nil {
			return m
		}
		return re[1].FindStringSubmatch(s)
	}
	switch {
	case strings.HasPrefix(s, "#"):
		return parseHexColord(s)
	case !strings.HasSuffix(s, ")"):
		hex := "#0000"
		if name := strings.ToLower(s); name != "transparent" {
			if hex = loadCSSNanoData().ColorNames[name][0]; hex == "" {
				return c, false
			}
		}
		return parseHexColord(hex)
	case s[0] == 'r' || s[0] == 'R':
		m := match(colordRGBRe)
		if m == nil || m[2] != m[4] || m[4] != m[6] {
			return c, false
		}
		channel := func(number string) float64 {
			f := jsmath.ParseFloat(number)
			if m[2] != "" {
				f /= 100.0 / 255
			}
			return clamp(f, 0, 255)
		}
		return colord{channel(m[1]), channel(m[3]), channel(m[5]), alpha(m[7], m[8])}, true
	}
	m := match(colordHSLRe)
	if m == nil {
		return c, false
	}
	h := jsmath.ParseFloat(m[1])
	switch m[2] { // as in the original, in lower case only
	case "grad":
		h *= 0.9
	case "turn":
		h *= 360
	case "rad":
		h *= 360 / (2 * math.Pi)
	}
	if h = math.Mod(h, 360); h <= 0 {
		h += 360
	}
	return colordFromHSL(h, clamp(jsmath.ParseFloat(m[3]), 0, 100), clamp(jsmath.ParseFloat(m[4]), 0, 100), alpha(m[5], m[6])), true
}

func clamp(f, low, high float64) float64 { return max(low, min(f, high)) }

func parseHexColord(s string) (c colord, ok bool) {
	if !colordHexRe.MatchString(s) {
		return c, false
	}
	size := 2
	switch s = s[1:]; len(s) {
	case 3, 4:
		size = 1
	case 6, 8:
	default:
		return c, false
	}
	channel := func(i int) float64 {
		digits := s[i*size : (i+1)*size]
		if size == 1 {
			digits += digits
		}
		n, _ := strconv.ParseUint(digits, 16, 8)
		return float64(n)
	}
	c = colord{channel(0), channel(1), channel(2), 1}
	if len(s) == 4*size {
		c.a = roundTo(channel(3)/255, 100)
	}
	return c, true
}

// roundTo rounds as Math.round(n * f) / n does.
func roundTo(f, n float64) float64 { return jsmath.Round(n*f)/n + 0 }

// colordFromHSL goes by way of HSV, as the original does. The conversions to
// float64 keep a compiler from joining two operations, which rounds only once.
func colordFromHSL(h, s, l, a float64) colord {
	from := l
	if l >= 50 {
		from = 100 - l
	}
	s = float64(s * (from / 100))
	v := l + s
	if s > 0 {
		s = 2 * s / v * 100
	} else {
		s = 0
	}
	h = float64(h / 360 * 6)
	s /= 100
	v /= 100
	sector := math.Floor(h)
	part := h - sector
	p := v * (1 - s)
	q := v * (1 - float64(part*s))
	t := v * (1 - float64((1-h+sector)*s))
	i := int(sector) % 6
	return colord{
		255 * [6]float64{v, q, p, p, t, v}[i],
		255 * [6]float64{t, v, v, q, p, p}[i],
		255 * [6]float64{p, p, t, v, v, q}[i],
		a,
	}
}

// hsl returns the hue, the saturation and the lightness, rounded.
func (c colord) hsl() (h, s, l float64) {
	high, low := max(c.r, c.g, c.b), min(c.r, c.g, c.b)
	if d := high - low; d != 0 {
		switch high {
		case c.r:
			h = (c.g - c.b) / d
		case c.g:
			h = 2 + (c.b-c.r)/d
		default:
			h = 4 + (c.r-c.g)/d
		}
	}
	if h < 0 {
		h += 6
	}
	if high != 0 {
		s = (high - low) / high * 100
	}
	v := high / 255 * 100
	twice := (200 - s) * v / 100
	if twice > 0 && twice < 200 {
		half := twice
		if twice > 100 {
			half = 200 - twice
		}
		s = s * v / 100 / half * 100
	} else {
		s = 0
	}
	return jsmath.Round(60 * h), jsmath.Round(s), jsmath.Round(twice / 2)
}

// colordNames has the name of each colour by its code.
var colordNames = sync.OnceValue(func() map[string]string {
	names := map[string]string{}
	for _, c := range loadCSSNanoData().ColorNames {
		names[c[0]] = c[1]
	}
	return names
})

func (c colord) hex() string {
	digits := func(f float64) string {
		s := strconv.FormatInt(int64(f), 16)
		if len(s) < 2 {
			s = "0" + s
		}
		return s
	}
	s := "#" + digits(jsmath.Round(c.r)) + digits(jsmath.Round(c.g)) + digits(jsmath.Round(c.b))
	if a := roundTo(c.a, 1000); a < 1 {
		s += digits(jsmath.Round(255 * a))
	}
	return s
}

// shortHex is the shortest code for the colour, or "" when a code of 8 digits
// is not exact enough.
func (c colord) shortHex() string {
	hex, a := c.hex(), roundTo(c.a, 1000)
	if a > 0 && a < 1 {
		n, _ := strconv.ParseUint(hex[7:], 16, 8)
		if roundTo(float64(n)/255, 100) != a {
			return ""
		}
	}
	if hex[1] == hex[2] && hex[3] == hex[4] && hex[5] == hex[6] {
		short := "#" + hex[1:2] + hex[3:4] + hex[5:6]
		if a == 1 {
			return short
		}
		if hex[7] == hex[8] {
			return short + hex[7:8]
		}
	}
	return hex
}

// minifyColor is the shortest way to write a colour. What is none stays as it
// is.
func (m *cssnano) minifyColor(text string) string {
	c, ok := parseColord(text)
	if !ok {
		return text
	}
	a := roundTo(c.a, 1000)
	r, g, b := jsmath.Format(jsmath.Round(c.r)), jsmath.Format(jsmath.Round(c.g)), jsmath.Format(jsmath.Round(c.b))
	h, s, l := c.hsl()
	hsl := jsmath.Format(h) + "," + jsmath.Format(s) + "%," + jsmath.Format(l) + "%"
	best := ""
	add := func(s string) {
		if s != "" && (best == "" || len(s) < len(best)) {
			best = s
		}
	}
	if a == 1 || m.hasAlphaHex {
		add(c.shortHex())
	}
	if a == 1 {
		add("rgb(" + r + "," + g + "," + b + ")")
		add("hsl(" + hsl + ")")
		add(colordNames()[c.hex()])
	} else {
		alpha := shortNumber(a)
		add("rgba(" + r + "," + g + "," + b + "," + alpha + ")")
		add("hsla(" + hsl + "," + alpha + ")")
		if m.hasTransparent && a == 0 && r+g+b == "000" {
			add("transparent")
		}
	}
	if utf16Len(best) < utf16Len(text) {
		return best
	}
	return strings.ToLower(text)
}
