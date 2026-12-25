package tailwind

// The colours of daisyUI's themes. daisyUI writes them as OKLCH, and works out
// those that a theme leaves out, with culori 3.3.0 (MIT, Dan Burzo). This is
// the part of culori that it uses. Plugins that load culori itself get it too, see
// culoriInGo.

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// culoriColor is a colour in one of culori's colour spaces. A channel that it
// does not have ("none" in CSS, or the hue of a grey) is NaN.
type culoriColor struct {
	space string
	ch    channels
	alpha bool // it has one, which is not here
}

type channels [3]float64

// oklchString is how daisyUI writes a colour in a theme, such as
// "49.12% 0.3096 275.75".
func (c channels) oklchString() string {
	return jsmath.Format(toFixed6(toFixed6(c[0])*100)) + "% " + jsmath.Format(toFixed6(c[1])) + " " + jsmath.Format(toFixed6(c[2]))
}

// toFixed6 is Number(x.toFixed(6)) in JavaScript, and 0 for NaN.
func toFixed6(x float64) float64 {
	if x != x {
		return 0
	}
	return jsmath.Fixed(x, 6)
}

// toward mixes two OKLCH colours: interpolate([c, end], "oklch")(t), for a t that is more
// than 0. What only one of them has, the result gets from that, such as the hue when the
// other is black or white.
func (c channels) toward(end channels, t float64) channels {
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

// culoriArg is an argument of a colour function.
type culoriArg struct {
	unit  byte // 0, '%', or 'h' for a hue with a unit, which is in degrees here
	value float64
}

// of is the value of the argument where 100% stands for full.
func (a culoriArg) of(full float64) float64 {
	if a.unit == 0 || full == 100 {
		return a.value
	}
	return a.value * full / 100
}

// culoriProfiles are the colour spaces that color() can name.
var culoriProfiles = map[string]string{
	"srgb": "rgb", "srgb-linear": "lrgb", "display-p3": "p3", "a98-rgb": "a98", "prophoto-rgb": "prophoto",
	"rec2020": "rec2020", "xyz": "xyz65", "xyz-d65": "xyz65", "xyz-d50": "xyz50",
}

// parseCuloriColor reads a CSS colour like culori. It takes a hex colour
// without its "#" too, and leaves out the colour spaces for color() that only
// culori has, such as --hsv.
func parseCuloriColor(s string) (c culoriColor, ok bool) {
	if name, profile, args, alpha, ok := parseCuloriFunction(s); ok {
		c, ok = culoriFunction(name, profile, args)
		c.alpha = alpha
		return c, ok
	}
	if hex, ok := parseCuloriHex(s); ok {
		return hex, true
	}
	if m := culoriRGBRe.FindStringSubmatch(s); m != nil {
		return culoriColor{"rgb", channels{atof(m[1]) / 255, atof(m[2]) / 255, atof(m[3]) / 255}, m[4] != ""}, true
	}
	if m := culoriRGBPercentRe.FindStringSubmatch(s); m != nil {
		return culoriColor{"rgb", channels{atof(m[1]) / 100, atof(m[2]) / 100, atof(m[3]) / 100}, m[4] != ""}, true
	}
	if m := culoriHSLRe.FindStringSubmatch(s); m != nil {
		h := atof(m[1])
		switch m[2] {
		case "rad":
			h = h / math.Pi * 180
		case "grad":
			h = h / 10 * 9
		case "turn":
			h *= 360
		}
		return culoriColor{"hsl", channels{h, min(max(0, atof(m[3])/100), 1), min(max(0, atof(m[4])/100), 1)}, m[5] != ""}, true
	}
	if rgb, ok := namedColors[strings.ToLower(s)]; ok {
		return culoriColor{space: "rgb", ch: channels{float64(rgb[0]) / 255, float64(rgb[1]) / 255, float64(rgb[2]) / 255}}, true
	}
	return culoriColor{space: "rgb", alpha: true}, s == "transparent"
}

// The functions as they were before CSS had a syntax for them without commas.
var (
	culoriRGBRe        = culoriRegexp(`^rgba?\( *N *, *N *, *N *(?:, *N%? *)?\)$`)
	culoriRGBPercentRe = culoriRegexp(`^rgba?\( *N% *, *N% *, *N% *(?:, *N%? *)?\)$`)
	culoriHSLRe        = culoriRegexp(`^hsla?\( *N(deg|grad|rad|turn)? *, *N% *, *N% *(?:, *N%? *)?\)$`)
)

func culoriRegexp(s string) *lazyregexp.Regexp {
	return lazyregexp.New(strings.NewReplacer(" ", jsWS, "N", `([+-]?\d*\.?\d+(?:[eE][+-]?\d+)?)`).Replace(s))
}

func atof(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseCuloriHex(s string) (c culoriColor, ok bool) {
	s = strings.TrimPrefix(s, "#")
	n, err := strconv.ParseUint(s, 16, 64)
	if err != nil || !slices.Contains([]int{3, 4, 6, 8}, len(s)) {
		return c, false
	}
	c.space, c.alpha = "rgb", len(s)%4 == 0
	for i := range c.ch {
		if len(s) < 6 {
			c.ch[i] = float64(n>>(4*(len(s)-1-i))&0xf*0x11) / 255
		} else {
			c.ch[i] = float64(n>>(8*(len(s)/2-1-i))&0xff) / 255
		}
	}
	return c, true
}

// parseCuloriFunction reads a colour function in the syntax with spaces.
func parseCuloriFunction(s string) (name, profile string, args [3]culoriArg, alpha, ok bool) {
	p := culoriParser{jsTrim(s)}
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
	if alpha = p.skip("/"); alpha {
		p.space()
		if a, isArg := p.arg(); !isArg || a.unit == 'h' {
			return name, profile, args, alpha, false
		}
		p.space()
	}
	p.skip(")")
	p.space()
	return name, profile, args, alpha, p.s == ""
}

// culoriParser has the rest of a colour function in s.
type culoriParser struct{ s string }

func (p *culoriParser) skip(prefix string) (ok bool) {
	p.s, ok = strings.CutPrefix(p.s, prefix)
	return ok
}

func (p *culoriParser) space() { p.s = strings.TrimLeft(p.s, " \n\t") }

var (
	culoriIdentRe  = lazyregexp.New(`^(?:--|-?[a-zA-Z_\x{80}-\x{10ffff}])[-\w\x{80}-\x{10ffff}]*`)
	culoriNumberRe = lazyregexp.New(`^[+-]?(?:\d+(?:\.\d+)?|\.\d+)(?:[eE][+-]?\d+)?`)
)

// ident takes the identifier that comes next, or "".
func (p *culoriParser) ident() string {
	id := culoriIdentRe.FindString(p.s)
	p.s = p.s[len(id):]
	return id
}

func (p *culoriParser) arg() (a culoriArg, ok bool) {
	number := culoriNumberRe.FindString(p.s)
	if number == "" {
		return culoriArg{value: math.NaN()}, p.ident() == "none" && !strings.HasPrefix(p.s, "(")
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

// culoriFunction is the colour that a colour function gives.
func culoriFunction(name, profile string, args [3]culoriArg) (c culoriColor, ok bool) {
	hue := -1 // the argument that is a hue; only that can have a unit such as deg
	each := func(space string, full1, full2, full3 float64) {
		c = culoriColor{space: space, ch: channels{args[0].of(full1), args[1].of(full2), args[2].of(full3)}}
	}
	switch name {
	case "rgb", "rgba":
		each("rgb", 1, 1, 1)
		for i, a := range args {
			if a.unit == 0 {
				c.ch[i] /= 255
			}
		}
	case "hsl", "hsla":
		hue = 0
		each("hsl", 1, 1, 1)
	case "hwb":
		hue = 0
		each("hwb", 1, 1, 1)
	case "lab":
		each("lab", 100, 125, 125)
	case "oklab":
		each("oklab", 1, 0.4, 0.4)
	case "lch":
		hue = 2
		each("lch", 100, 150, 1)
	case "oklch":
		hue = 2
		each("oklch", 1, 0.4, 1)
	case "color":
		each(culoriProfiles[profile], 1, 1, 1)
	}
	if hue >= 0 {
		c.ch[hue] = args[hue].value
	}
	for i, a := range args {
		if i == hue && a.unit == '%' || i != hue && a.unit == 'h' {
			return c, false
		}
	}
	if hue == 2 {
		c.ch[1] = max(0, c.ch[1])
	}
	return c, c.space != ""
}

// ---- converting ----

// quotient is a / b as a program divides, not as the compiler does with
// constants, which have more digits.
func quotient(a, b float64) float64 { return a / b }

// matrix is a linear step from one colour space to another. float64() keeps the
// compiler from merging a multiplication with an addition, which rounds
// differently.
type matrix [3]channels

func (m *matrix) apply(c channels) (out channels) {
	for i, row := range m {
		out[i] = float64(row[0]*c[0]) + float64(row[1]*c[1]) + float64(row[2]*c[2])
	}
	return out
}

var (
	lrgbToLMS = matrix{
		{0.41222147079999993, 0.5363325363, 0.0514459929},
		{0.2119034981999999, 0.6806995450999999, 0.1073969566},
		{0.08830246189999998, 0.2817188376, 0.6299787005000002},
	}
	lmsToOKLab = matrix{
		{0.2104542553, 0.793617785, -0.0040720468},
		{1.9779984951, -2.428592205, 0.4505937099},
		{0.0259040371, 0.7827717662, -0.808675766},
	}
	oklabToLMS = matrix{
		{0.99999999845051981432, 0.39633779217376785678, 0.21580375806075880339},
		{1.0000000088817607767, -0.1055613423236563494, -0.063854174771705903402},
		{1.0000000546724109177, -0.089484182094965759684, -1.2914855378640917399},
	}
	lmsToLRGB = matrix{
		{4.076741661347994, -3.307711590408193, 0.230969928729428},
		{-1.2684380040921763, 2.6097574006633715, -0.3413193963102197},
		{-0.004196086541837188, -0.7034186144594493, 1.7076147009309444},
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

// oklch converts the colour to OKLCH.
func (c culoriColor) oklch() channels {
	switch c.space {
	case "oklch":
		return c.ch
	case "oklab":
		return labToLCH(c.ch)
	}
	rgb := c.rgb()
	lms := lrgbToLMS.apply(rgb.each(rgbToLRGB))
	lab := lmsToOKLab.apply(lms.each(jsmath.Cbrt))
	if rgb[0] == rgb[2] && rgb[2] == rgb[1] {
		lab[1], lab[2] = 0, 0
	}
	return labToLCH(lab)
}

// luminance is that of WCAG.
func (c culoriColor) luminance() float64 {
	var rgb channels
	switch c.space {
	case "lrgb":
		rgb = c.ch
	case "oklab":
		rgb = oklabToLRGB(c.ch)
	default:
		rgb = c.rgb().each(rgbToLRGB)
	}
	return float64(0.2126*rgb[0]) + float64(0.7152*rgb[1]) + float64(0.0722*rgb[2])
}

// contrastWith is the contrast that WCAG gives two colours with these
// luminances.
func contrastWith(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }

// rgb converts the colour to sRGB, with channels from 0 to 1.
func (c culoriColor) rgb() channels {
	ch := c.ch
	switch c.space {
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
		ch = oklabToLRGB(ch)
	case "oklch":
		ch = oklabToLRGB(lchToLab(ch))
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

func (c channels) each(f func(float64) float64) channels { return channels{f(c[0]), f(c[1]), f(c[2])} }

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

func oklabToLRGB(lab channels) channels { return lmsToLRGB.apply(oklabToLMS.apply(lab).each(cube)) }

// lchToLab and labToLCH are for OKLCH and OKLab as well.
func lchToLab(c channels) channels {
	if c[1] == 0 || c[1] != c[1] {
		return channels{c[0], 0, 0}
	}
	h := c[2] / 180 * math.Pi
	return channels{c[0], c[1] * jsmath.Cos(h), c[1] * jsmath.Sin(h)}
}

func labToLCH(lab channels) channels {
	c := math.Sqrt(float64(lab[1]*lab[1]) + float64(lab[2]*lab[2]))
	h := math.NaN()
	if c > 0 {
		h = normalizeHue(jsmath.Atan2(lab[2], lab[1]) * 180 / math.Pi)
	}
	return channels{lab[0], c, h}
}

func labToXYZ50(lab channels) channels {
	f := func(v float64) float64 {
		if x := cube(v); x > 216.0/24389 {
			return x
		}
		return (float64(116*v) - 16) / (24389.0 / 27)
	}
	y := (lab[0] + 16) / 116
	x, z := lab[1]/500+y, y-lab[2]/200
	var whiteX, whiteY float64 = 0.3457, 0.3585 // D50
	return channels{f(x) * (whiteX / whiteY), f(y), f(z) * ((1 - whiteX - whiteY) / whiteY)}
}

func hslToRGB(h, s, l float64) channels {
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
		return channels{m1, m2, m3}
	case 1:
		return channels{m2, m1, m3}
	case 2:
		return channels{m3, m1, m2}
	case 3:
		return channels{m3, m2, m1}
	case 4:
		return channels{m2, m3, m1}
	case 5:
		return channels{m1, m3, m2}
	}
	return channels{m3, m3, m3}
}

func hwbToRGB(h, w, b float64) channels {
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
		return channels{v, mid, low}
	case 1:
		return channels{mid, v, low}
	case 2:
		return channels{low, v, mid}
	case 3:
		return channels{low, mid, v}
	case 4:
		return channels{mid, low, v}
	case 5:
		return channels{v, low, mid}
	}
	return channels{low, low, low}
}
