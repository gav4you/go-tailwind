// Package culori reads the colors of CSS and converts them, with the same results as the
// npm package culori (MIT, Dan Burzo), as far as daisyUI 4 and Tailwind's language server
// use it: the first has version 3.3.0, the second version 4.0.2.
package culori

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Color is a color in one of culori's color spaces.
type Color struct {
	Space string
	// Ch are its channels. One that it does not have ("none" in CSS, or the hue of a grey)
	// is NaN.
	Ch Channels

	Alpha    float64 // from 0 to 1, if it has one
	HasAlpha bool

	is4 bool // from Parse, so that it converts like culori 4
}

// Channels are the three channels of a color.
type Channels [3]float64

// Toward mixes two OKLCH colors: interpolate([c, end], "oklch")(t), for a t that is more
// than 0. What only one of them has, the result gets from that, such as the hue when the
// other is black or white.
func (c Channels) Toward(end Channels, t float64) Channels {
	c[2], end[2] = normalizeHue(c[2]), normalizeHue(end[2])
	if turn := end[2] - c[2]; turn == turn {
		if math.Abs(turn) > 180 {
			turn -= float64(360 * sign(turn))
		}
		end[2] = turn + c[2]
	}
	for i := range c {
		switch {
		case c[i] != c[i]:
			c[i] = end[i]
		case end[i] == end[i]:
			c[i] += float64(t * (end[i] - c[i]))
		}
	}
	return c
}

func normalizeHue(h float64) float64 {
	if h = math.Mod(h, 360); h < 0 {
		h += 360
	}
	return h
}

// ---- reading ----

// argument is an argument of a color function.
type argument struct {
	unit  byte // 0, '%', or 'h' for a hue with a unit, which is in degrees here
	value float64
}

// of is the value of the argument where 100% stands for full.
func (a argument) of(full float64) float64 {
	if a.unit == 0 || full == 100 {
		return a.value
	}
	return a.value * full / 100
}

// profiles are the color spaces that color() can name.
var profiles = map[string]string{
	"srgb": "rgb", "srgb-linear": "lrgb", "display-p3": "p3", "a98-rgb": "a98", "prophoto-rgb": "prophoto",
	"rec2020": "rec2020", "xyz": "xyz65", "xyz-d65": "xyz65", "xyz-d50": "xyz50",
}

// Parse reads a CSS color like culori 4. It takes a hex color without its "#" too, and
// leaves out the color spaces for color() that only culori has, such as --hsv.
func Parse(s string) (Color, bool) { return parse(s, true) }

// Parse3 reads a color like culori 3, which divides the numbers in hsl(200 50 40) by
// nothing, takes any lightness and alpha, and rounds its matrices for OKLab otherwise.
func Parse3(s string) (Color, bool) { return parse(s, false) }

func parse(s string, is4 bool) (c Color, ok bool) {
	c, ok = parseAny(s, is4)
	c.is4 = is4
	if is4 {
		c.Alpha = min(max(0, c.Alpha), 1)
	}
	return c, ok
}

func parseAny(s string, is4 bool) (c Color, ok bool) {
	if name, profile, args, alpha, ok := parseFunction(s); ok {
		c, ok = function(name, profile, args, is4)
		if alpha != nil && alpha.value == alpha.value {
			c.HasAlpha, c.Alpha = true, alpha.of(1)
		}
		return c, ok
	}
	if hex, ok := parseHex(s); ok {
		return hex, true
	}
	legacy := func(space string, ch Channels, alpha, percent string) (Color, bool) {
		c := Color{Space: space, Ch: ch, HasAlpha: alpha != "", Alpha: atof(alpha)}
		if percent != "" {
			c.Alpha /= 100
		}
		return c, true
	}
	if m := rgbRe.FindStringSubmatch(s); m != nil {
		return legacy("rgb", Channels{atof(m[1]) / 255, atof(m[2]) / 255, atof(m[3]) / 255}, m[4], m[5])
	}
	if m := rgbPercentRe.FindStringSubmatch(s); m != nil {
		return legacy("rgb", Channels{atof(m[1]) / 100, atof(m[2]) / 100, atof(m[3]) / 100}, m[4], m[5])
	}
	if m := hslRe.FindStringSubmatch(s); m != nil {
		h := atof(m[1])
		switch m[2] {
		case "rad":
			h = h / math.Pi * 180
		case "grad":
			h = h / 10 * 9
		case "turn":
			h *= 360
		}
		return legacy("hsl", Channels{h, min(max(0, atof(m[3])/100), 1), min(max(0, atof(m[4])/100), 1)}, m[5], m[6])
	}
	if rgb, ok := Names[strings.ToLower(s)]; ok {
		return Color{Space: "rgb", Ch: Channels{float64(rgb[0]) / 255, float64(rgb[1]) / 255, float64(rgb[2]) / 255}}, true
	}
	return Color{Space: "rgb", HasAlpha: true}, s == "transparent"
}

// The functions as they were before CSS had a syntax for them without commas.
var (
	rgbRe        = legacyRegexp(`^rgba?\( *N *, *N *, *N *(?:, *N(%?) *)?\)$`)
	rgbPercentRe = legacyRegexp(`^rgba?\( *N% *, *N% *, *N% *(?:, *N(%?) *)?\)$`)
	hslRe        = legacyRegexp(`^hsla?\( *N(deg|grad|rad|turn)? *, *N% *, *N% *(?:, *N(%?) *)?\)$`)
)

// space is JavaScript's \s.
const space = `[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

func legacyRegexp(s string) *lazyregexp.Regexp {
	return lazyregexp.New(strings.NewReplacer(" ", space, "N", `([+-]?\d*\.?\d+(?:[eE][+-]?\d+)?)`).Replace(s))
}

func atof(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseHex(s string) (c Color, ok bool) {
	s = strings.TrimPrefix(s, "#")
	n, err := strconv.ParseUint(s, 16, 64)
	if err != nil || !slices.Contains([]int{3, 4, 6, 8}, len(s)) {
		return c, false
	}
	channel := func(i int) float64 {
		if len(s) < 6 {
			return float64(n>>(4*(len(s)-1-i))&0xf*0x11) / 255
		}
		return float64(n>>(8*(len(s)/2-1-i))&0xff) / 255
	}
	c.Space, c.Ch = "rgb", Channels{channel(0), channel(1), channel(2)}
	if c.HasAlpha = len(s)%4 == 0; c.HasAlpha {
		c.Alpha = channel(3)
	}
	return c, true
}

// parseFunction reads a color function in the syntax with spaces. alpha is nil if there is
// none.
func parseFunction(s string) (name, profile string, args [3]argument, alpha *argument, ok bool) {
	p := parser{strings.TrimFunc(s, jsmath.IsSpace)}
	if name = p.ident(); strings.HasPrefix(name, "-") || !p.skip("(") {
		return
	}
	if name == "color" {
		p.space()
		if profile = p.ident(); strings.HasPrefix(p.s, "(") {
			return
		}
	}
	for i := range args {
		p.space()
		if args[i], ok = p.arg(); !ok {
			return
		}
	}
	p.space()
	if p.skip("/") {
		p.space()
		a, isArg := p.arg()
		if !isArg || a.unit == 'h' {
			return name, profile, args, nil, false
		}
		alpha = &a
		p.space()
	}
	p.skip(")")
	p.space()
	return name, profile, args, alpha, p.s == ""
}

// parser has the rest of a color function in s.
type parser struct{ s string }

func (p *parser) skip(prefix string) (ok bool) {
	p.s, ok = strings.CutPrefix(p.s, prefix)
	return ok
}

func (p *parser) space() { p.s = strings.TrimLeft(p.s, " \n\t") }

var (
	identRe  = lazyregexp.New(`^(?:--|-?[a-zA-Z_\x{80}-\x{10ffff}])[-\w\x{80}-\x{10ffff}]*`)
	numberRe = lazyregexp.New(`^[+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:[eE][+-]?\d+)?`)
)

// ident takes the identifier that comes next, or "".
func (p *parser) ident() string {
	id := identRe.FindString(p.s)
	p.s = p.s[len(id):]
	return id
}

func (p *parser) arg() (a argument, ok bool) {
	number := numberRe.FindString(p.s)
	if number == "" {
		return argument{value: math.NaN()}, p.ident() == "none" && !strings.HasPrefix(p.s, "(")
	}
	p.s = p.s[len(number):]
	a.value = atof(number)
	if p.skip("%") {
		a.unit = '%'
		return a, true
	}
	unit := p.ident()
	if unit == "" {
		return a, true
	}
	a.unit = 'h'
	switch unit {
	case "deg":
	case "rad":
		a.value *= quotient(180, math.Pi)
	case "grad":
		a.value *= 0.9
	case "turn":
		a.value *= 360
	default:
		return a, false
	}
	return a, true
}

// function is the color that a color function gives.
func function(name, profile string, args [3]argument, is4 bool) (c Color, ok bool) {
	hue := -1 // the argument that is a hue; only that can have a unit such as deg
	each := func(space string, full1, full2, full3 float64) {
		c = Color{Space: space, Ch: Channels{args[0].of(full1), args[1].of(full2), args[2].of(full3)}}
	}
	// percents are two channels from 0 to 100, also when they are no percentages
	percents := func() {
		if is4 {
			c.Ch[1], c.Ch[2] = args[1].value/100, args[2].value/100
		}
	}
	// lightness is one from 0 to full
	lightness := func(full float64) {
		if is4 {
			c.Ch[0] = min(max(0, c.Ch[0]), full)
		}
	}
	switch name {
	case "rgb", "rgba":
		each("rgb", 1, 1, 1)
		for i, a := range args {
			if a.unit == 0 {
				c.Ch[i] /= 255
			}
		}
	case "hsl", "hsla":
		hue = 0
		each("hsl", 1, 1, 1)
		percents()
	case "hwb":
		hue = 0
		each("hwb", 1, 1, 1)
		percents()
	case "lab":
		each("lab", 100, 125, 125)
		lightness(100)
	case "oklab":
		each("oklab", 1, 0.4, 0.4)
		lightness(1)
	case "lch":
		hue = 2
		each("lch", 100, 150, 1)
		lightness(100)
	case "oklch":
		hue = 2
		each("oklch", 1, 0.4, 1)
		lightness(1)
	case "color":
		each(profiles[profile], 1, 1, 1)
	}
	if hue >= 0 {
		c.Ch[hue] = args[hue].value
	}
	for i, a := range args {
		if i == hue && a.unit == '%' || i != hue && a.unit == 'h' {
			return c, false
		}
	}
	if hue == 2 {
		c.Ch[1] = max(0, c.Ch[1])
	}
	return c, c.Space != ""
}

// ---- converting ----

// quotient is a / b as a program divides, not as the compiler does with
// constants, which have more digits.
func quotient(a, b float64) float64 { return a / b }

// matrix is a linear step from one color space to another. float64() keeps the
// compiler from merging a multiplication with an addition, which rounds
// differently.
type matrix [3]Channels

func (m *matrix) apply(c Channels) (out Channels) {
	for i, row := range m {
		out[i] = float64(row[0]*c[0]) + float64(row[1]*c[1]) + float64(row[2]*c[2])
	}
	return out
}

var (
	lrgbToLMS3 = matrix{
		{0.41222147079999993, 0.5363325363, 0.0514459929},
		{0.2119034981999999, 0.6806995450999999, 0.1073969566},
		{0.08830246189999998, 0.2817188376, 0.6299787005000002},
	}
	lmsToOKLab3 = matrix{
		{0.2104542553, 0.793617785, -0.0040720468},
		{1.9779984951, -2.428592205, 0.4505937099},
		{0.0259040371, 0.7827717662, -0.808675766},
	}
	oklabToLMS3 = matrix{
		{0.99999999845051981432, 0.39633779217376785678, 0.21580375806075880339},
		{1.0000000088817607767, -0.1055613423236563494, -0.063854174771705903402},
		{1.0000000546724109177, -0.089484182094965759684, -1.2914855378640917399},
	}
	lmsToLRGB3 = matrix{
		{4.076741661347994, -3.307711590408193, 0.230969928729428},
		{-1.2684380040921763, 2.6097574006633715, -0.3413193963102197},
		{-0.004196086541837188, -0.7034186144594493, 1.7076147009309444},
	}
	oklabToLMS = matrix{
		{1, 0.3963377773761749, 0.2158037573099136},
		{1, -0.1055613458156586, -0.0638541728258133},
		{1, -0.0894841775298119, -1.2914855480194092},
	}
	lmsToLRGB = matrix{
		{4.0767416360759574, -3.3077115392580616, 0.2309699031821044},
		{-1.2684379732850317, 2.6097573492876887, -0.3413193760026573},
		{-0.0041960761386756, -0.7034186179359362, 1.7076146940746117},
	}
	xyz50ToLRGB = matrix{
		{3.1341359569958707, -1.6173863321612538, -0.4906619460083532},
		{-0.978795502912089, 1.916254567259524, 0.03344273116131949},
		{0.07195537988411677, -0.2289768264158322, 1.405386058324125},
	}
	xyz65ToLRGB = matrix{
		{3.2409699419045226, -1.5373831775700939, -0.4986107602930034},
		{-0.9692436362808796, 1.8759675015077204, 0.0415550574071756},
		{0.0556300796969936, -0.2039769588889765, 1.0569715142428784},
	}
	p3ToXYZ65 = matrix{
		{0.486570948648216, 0.265667693169093, 0.1982172852343625},
		{0.2289745640697487, 0.6917385218365062, 0.079286914093745},
		{0, 0.0451133818589026, 1.043944368900976},
	}
	a98ToXYZ65 = matrix{
		{0.5766690429101305, 0.1855582379065463, 0.1882286462349947},
		{0.297344975250536, 0.6273635662554661, 0.0752914584939979},
		{0.0270313613864123, 0.0706888525358272, 0.9913375368376386},
	}
	prophotoToXYZ50 = matrix{
		{0.7977666449006423, 0.1351812974005331, 0.0313477341283922},
		{0.2880748288194013, 0.7118352342418731, 0.0000899369387256},
		{0, 0, 0.8251046025104602},
	}
	rec2020ToXYZ65 = matrix{
		{0.6369580483012911, 0.1446169035862083, 0.1688809751641721},
		{0.262700212011267, 0.6779980715188708, 0.059301716469862},
		{0, 0.0280726930490874, 1.0609850577107909},
	}
)

// OKLCH converts a color of Parse3 to OKLCH.
func (c Color) OKLCH() Channels {
	switch c.Space {
	case "oklch":
		return c.Ch
	case "oklab":
		return labToLCH(c.Ch)
	}
	rgb := c.RGB()
	lms := lrgbToLMS3.apply(rgb.each(rgbToLRGB))
	lab := lmsToOKLab3.apply(lms.each(jsmath.Cbrt))
	if rgb[0] == rgb[2] && rgb[2] == rgb[1] {
		lab[1], lab[2] = 0, 0
	}
	return labToLCH(lab)
}

// Luminance is that of WCAG, for a color of Parse3.
func (c Color) Luminance() float64 {
	var rgb Channels
	switch c.Space {
	case "lrgb":
		rgb = c.Ch
	case "oklab":
		rgb = c.oklabToLRGB(c.Ch)
	default:
		rgb = c.RGB().each(rgbToLRGB)
	}
	return float64(0.2126*rgb[0]) + float64(0.7152*rgb[1]) + float64(0.0722*rgb[2])
}

// Contrast is the contrast that WCAG gives two colors with these luminances.
func Contrast(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }

// RGB converts the color to sRGB. Its channels are from 0 to 1, or out of that when sRGB
// does not have the color.
func (c Color) RGB() Channels {
	ch := c.Ch
	if c.is4 {
		for i := range ch {
			if ch[i] != ch[i] {
				ch[i] = 0
			}
		}
	}
	switch c.Space {
	case "rgb":
		return ch
	case "hsl":
		return hslToRGB(ch[0], ch[1], ch[2])
	case "hwb":
		return hwbToRGB(ch[0], ch[1], ch[2])
	case "lab":
		ch = xyz50ToLRGB.apply(labToXYZ50(ch))
	case "lch":
		ch = xyz50ToLRGB.apply(labToXYZ50(lchToLab(ch)))
	case "oklab":
		ch = c.oklabToLRGB(ch)
	case "oklch":
		ch = c.oklabToLRGB(lchToLab(ch))
	case "p3":
		ch = xyz65ToLRGB.apply(p3ToXYZ65.apply(ch.each(rgbToLRGB)))
	case "a98":
		ch = xyz65ToLRGB.apply(a98ToXYZ65.apply(ch.each(func(v float64) float64 {
			return jsmath.Pow(math.Abs(v), 563.0/256) * sign(v)
		})))
	case "prophoto":
		ch = xyz50ToLRGB.apply(prophotoToXYZ50.apply(ch.each(func(v float64) float64 {
			if math.Abs(v) >= 16.0/512 {
				return sign(v) * jsmath.Pow(math.Abs(v), 1.8)
			}
			return v / 16
		})))
	case "rec2020":
		ch = xyz65ToLRGB.apply(rec2020ToXYZ65.apply(ch.each(func(v float64) float64 {
			var alpha, beta float64 = 1.09929682680944, 0.018053968510807
			if math.Abs(v) < beta*4.5 {
				return v / 4.5
			}
			return math.Copysign(jsmath.Pow((math.Abs(v)+alpha-1)/alpha, quotient(1, 0.45)), v)
		})))
	case "xyz50":
		ch = xyz50ToLRGB.apply(ch)
	case "xyz65":
		ch = xyz65ToLRGB.apply(ch)
	}
	return ch.each(lrgbToRGB)
}

// InRGB reports whether sRGB has the color.
func (c Color) InRGB() bool {
	for _, v := range c.RGB() {
		if v < 0 || v > 1 {
			return false
		}
	}
	return true
}

// Clamped is a color of sRGB with channels from 0 to 1, and the alpha, 1 for a color
// without one: what the protocol for language servers wants.
func (c Color) Clamped() (red, green, blue, alpha float64) {
	rgb := c.RGB().each(clamp)
	alpha = 1
	if c.HasAlpha {
		alpha = c.Alpha
	}
	return rgb[0], rgb[1], rgb[2], alpha
}

// Hex writes the color with 6 digits, or with 8 if it is not opaque.
func (c Color) Hex() string {
	rgb := c.bytes()
	if !c.HasAlpha || c.Alpha == 1 {
		return fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2])
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", rgb[0], rgb[1], rgb[2], toByte(c.Alpha))
}

// CSS writes the color as rgb(1, 2, 3), or as rgba(1, 2, 3, 0.5) if it is not opaque.
func (c Color) CSS() string {
	rgb := c.bytes()
	if !c.HasAlpha || c.Alpha == 1 {
		return fmt.Sprintf("rgb(%d, %d, %d)", rgb[0], rgb[1], rgb[2])
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", rgb[0], rgb[1], rgb[2], jsmath.Format(jsmath.Round(clamp(c.Alpha)*100)/100))
}

func (c Color) bytes() (rgb [3]int) {
	for i, v := range c.RGB() {
		rgb[i] = toByte(v)
	}
	return rgb
}

func clamp(v float64) float64 { return max(0, min(1, v)) }

func toByte(v float64) int { return int(jsmath.Round(clamp(v) * 255)) }

func (c Channels) each(f func(float64) float64) Channels { return Channels{f(c[0]), f(c[1]), f(c[2])} }

func sign(v float64) float64 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return v
}

func rgbToLRGB(v float64) float64 {
	abs := math.Abs(v)
	if abs <= 0.04045 {
		return v / 12.92
	}
	return math.Copysign(jsmath.Pow((abs+0.055)/1.055, 2.4), v)
}

func lrgbToRGB(v float64) float64 {
	if abs := math.Abs(v); abs > 0.0031308 {
		return math.Copysign(1, v) * (float64(1.055*jsmath.Pow(abs, quotient(1, 2.4))) - 0.055)
	}
	return v * 12.92
}

func cube(v float64) float64 { return jsmath.Pow(v, 3) }

func (c Color) oklabToLRGB(lab Channels) Channels {
	if c.is4 {
		return lmsToLRGB.apply(oklabToLMS.apply(lab).each(cube))
	}
	return lmsToLRGB3.apply(oklabToLMS3.apply(lab).each(cube))
}

// lchToLab and labToLCH are for OKLCH and OKLab as well.
func lchToLab(c Channels) Channels {
	if c[1] == 0 || c[1] != c[1] {
		return Channels{c[0], 0, 0}
	}
	h := c[2] / 180 * math.Pi
	return Channels{c[0], c[1] * jsmath.Cos(h), c[1] * jsmath.Sin(h)}
}

func labToLCH(lab Channels) Channels {
	c := math.Sqrt(float64(lab[1]*lab[1]) + float64(lab[2]*lab[2]))
	h := math.NaN()
	if c > 0 {
		h = normalizeHue(jsmath.Atan2(lab[2], lab[1]) * 180 / math.Pi)
	}
	return Channels{lab[0], c, h}
}

func labToXYZ50(lab Channels) Channels {
	f := func(v float64) float64 {
		if x := cube(v); x > 216.0/24389 {
			return x
		}
		return (float64(116*v) - 16) / (24389.0 / 27)
	}
	y := (lab[0] + 16) / 116
	x, z := lab[1]/500+y, y-lab[2]/200
	var whiteX, whiteY float64 = 0.3457, 0.3585 // D50
	return Channels{f(x) * (whiteX / whiteY), f(y), f(z) * ((1 - whiteX - whiteY) / whiteY)}
}

func hslToRGB(h, s, l float64) Channels {
	h = normalizeHue(h)
	k := 1 - l
	if l < 0.5 {
		k = l
	}
	m1 := l + float64(s*k)
	m2 := m1 - float64((m1-l)*2*math.Abs(math.Mod(h/60, 2)-1))
	m3 := float64(2*l) - m1
	switch math.Floor(h / 60) {
	case 0:
		return Channels{m1, m2, m3}
	case 1:
		return Channels{m2, m1, m3}
	case 2:
		return Channels{m3, m1, m2}
	case 3:
		return Channels{m3, m2, m1}
	case 4:
		return Channels{m2, m3, m1}
	case 5:
		return Channels{m1, m3, m2}
	}
	return Channels{m3, m3, m3}
}

func hwbToRGB(h, w, b float64) Channels {
	if sum := w + b; sum > 1 {
		w /= sum
		b /= sum
	}
	s := 1.0
	if b != 1 {
		s = 1 - w/(1-b)
	}
	v := 1 - b
	h = normalizeHue(h)
	low, mid := v*(1-s), v*(1-float64(s*math.Abs(math.Mod(h/60, 2)-1)))
	switch math.Floor(h / 60) {
	case 0:
		return Channels{v, mid, low}
	case 1:
		return Channels{mid, v, low}
	case 2:
		return Channels{low, v, mid}
	case 3:
		return Channels{low, mid, v}
	case 4:
		return Channels{mid, low, v}
	case 5:
		return Channels{v, low, mid}
	}
	return Channels{low, low, low}
}
