// Package shades makes the shades of a color, from 50 to 950, so that it is certain which of them
// can be read on which others.
//
// Each shade is as light in one color as in all others. So a rule that goes by the numbers alone is
// true for every color: a text that is 500 away from what is behind it has a contrast of 4.5 to 1 or
// more. White counts as 0, and black as 1000. The idea is from the design system of the government
// of the United States, which calls such a number a magic one.
package shades

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Name is the pattern of a name that a color can have, in a variable and in a class.
const Name = `^[A-Za-z0-9]+([_-]+[A-Za-z0-9]+)*$`

// Steps are the names of the shades.
var Steps = [11]int{50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950}

// contrasts is what each shade has on white, by the formula of WCAG. Black has 21, and two shades
// have the quotient of their numbers on each other. So of all shades, with white and black,
//
//   - those that are 400 apart have at least 3, for large text, icons and the borders of fields
//   - those that are 500 apart have at least 4.5, for text
//   - those that are 700 apart have at least 7, for text by the strictest rule
//
// and a little more, because a screen has only 256 steps of red, green and blue. As far as that
// goes, they are the ones of Tailwind's own colors.
var contrasts = [11]float64{1.05, 1.13, 1.3, 1.65, 3.06, 4.58, 5.6, 7.15, 9.5, 14.1, 17.5}

// Of returns the shades of a color, such as #3f3cbb, in the same notation.
func Of(color string) (shades [11]string, err error) {
	c, err := parse(color)
	if err != nil {
		return shades, err
	}
	w := wayOf(c.oklch())
	for i, contrast := range contrasts {
		low, high := 0.0, 1.0 // lightness
		for range 12 {
			if l := (low + high) / 2; w.at(l).rgb().onWhite() > contrast {
				low = l
			} else {
				high = l
			}
		}
		shades[i] = w.at(high).rgb().darker(contrast).String()
	}
	return shades, nil
}

// Place returns the number that a color has among all shades: 0 for white, 1000 for black, and 700
// for one that is as light as a shade with that number. So the rule goes for the color as well.
func Place(color string) (int, error) {
	c, err := parse(color)
	if err != nil {
		return 0, err
	}
	contrast := c.onWhite()
	from, low := 0, 1.0 // white
	for i, high := range append(contrasts[:], 21) {
		to := 1000
		if i < len(Steps) {
			to = Steps[i]
		}
		if contrast <= high || to == 1000 {
			return from + int(math.Round(float64(to-from)*math.Log(contrast/low)/math.Log(high/low))), nil
		}
		from, low = to, high
	}
	panic("no color is darker than black")
}

// A way is how a color changes when it gets lighter or darker: between Tailwind's own palettes with
// the hues next to it. So the shades of any red of Tailwind's are like those of Tailwind's red, and
// a yellow gets brown and not green.
type way struct {
	one, next    *[11]oklch
	part         float64 // of the way from one to the next
	gray, strong float64 // how much it has of the strength of slate, and of the two
}

func wayOf(c oklch) way {
	var w way
	before, after := -360.0, 360.0
	for i := range palettes {
		p := &palettes[i]
		switch turn := angle(at(p, c.light).hue - c.hue); {
		case turn <= 0 && turn > before:
			w.one, before = p, turn
		case turn > 0 && turn < after:
			w.next, after = p, turn
		}
	}
	w.part = -before / (after - before)
	gray, strong := at(&slate, c.light).chroma, w.between(c.light).chroma
	switch {
	case c.chroma <= gray:
		w.gray = c.chroma / gray
	case c.chroma <= strong:
		w.strong = (c.chroma - gray) / (strong - gray)
		w.gray = 1 - w.strong
	default:
		w.strong = c.chroma / strong
	}
	return w
}

// at returns the color of the way that has a lightness, or the strongest one that a screen can show
// in its place.
func (w way) at(light float64) oklch {
	c := w.between(light)
	c.chroma = w.gray*at(&slate, light).chroma + w.strong*c.chroma
	if c.isShown() {
		return c
	}
	low, high := 0.0, c.chroma
	for range 12 {
		if c.chroma = (low + high) / 2; c.isShown() {
			low = c.chroma
		} else {
			high = c.chroma
		}
	}
	c.chroma = low
	return c
}

func (w way) between(light float64) oklch {
	one, next := at(w.one, light), at(w.next, light)
	return oklch{light, one.chroma + w.part*(next.chroma-one.chroma), one.hue + w.part*angle(next.hue-one.hue)}
}

// at returns the color that a palette has for a lightness, also between two shades.
func at(p *[11]oklch, light float64) oklch {
	for i := 1; i < len(p); i++ {
		if a, b := p[i-1], p[i]; light >= b.light {
			part := max(0, (a.light-light)/(a.light-b.light))
			return oklch{light, a.chroma + part*(b.chroma-a.chroma), a.hue + part*angle(b.hue-a.hue)}
		}
	}
	return oklch{light, p[10].chroma, p[10].hue}
}

// angle returns the shorter way around for a difference of two hues.
func angle(turn float64) float64 { return math.Mod(turn+900, 360) - 180 }

// rgb is a color of a screen, with channels from 0 to 1.
type rgb [3]float64

func parse(color string) (c rgb, err error) {
	digits, ok := strings.CutPrefix(color, "#")
	if len(digits) == 3 {
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	}
	n, err := strconv.ParseUint(digits, 16, 32)
	if !ok || len(digits) != 6 || err != nil {
		return c, fmt.Errorf("a color has to be like #3f3cbb, not %q", color)
	}
	return rgb{float64(n>>16) / 255, float64(n>>8&255) / 255, float64(n&255) / 255}, nil
}

func (c rgb) String() string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(c[0]*255)), int(math.Round(c[1]*255)), int(math.Round(c[2]*255)))
}

// onWhite returns the contrast of a color on white: https://www.w3.org/TR/WCAG22/#dfn-contrast-ratio
func (c rgb) onWhite() float64 { return 1.05 / (c.luminance() + 0.05) }

func (c rgb) luminance() float64 {
	return 0.2126*linear(c[0]) + 0.7152*linear(c[1]) + 0.0722*linear(c[2])
}

// darker mixes a color with as much black as it needs for a contrast on white. That is next to
// nothing, but for some blues: when one of these gets lighter, the strongest one that a screen can
// show is all at once another one, so no lightness has just this contrast.
func (c rgb) darker(contrast float64) rgb {
	part := (1.05/contrast - 0.05) / c.luminance()
	for i, v := range c {
		c[i] = gamma(linear(v) * part)
	}
	return c
}

func linear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func gamma(v float64) float64 {
	if v = max(0, min(1, v)); v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// oklch is a color as people see it: https://bottosson.github.io/posts/oklab/
type oklch struct{ light, chroma, hue float64 }

func (c rgb) oklch() oklch {
	r, g, b := linear(c[0]), linear(c[1]), linear(c[2])
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	x := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	y := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s
	return oklch{0.2104542553*l + 0.7936177850*m - 0.0040720468*s, math.Hypot(x, y), math.Atan2(y, x) * 180 / math.Pi}
}

func (o oklch) linear() [3]float64 {
	sin, cos := math.Sincos(o.hue * math.Pi / 180)
	x, y := o.chroma*cos, o.chroma*sin
	l := o.light + 0.3963377774*x + 0.2158037573*y
	m := o.light - 0.1055613458*x - 0.0638541728*y
	s := o.light - 0.0894841775*x - 1.2914855480*y
	l, m, s = l*l*l, m*m*m, s*s*s
	return [3]float64{
		4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	}
}

func (o oklch) rgb() rgb {
	c := o.linear()
	return rgb{gamma(c[0]), gamma(c[1]), gamma(c[2])}
}

func (o oklch) isShown() bool {
	const near = 1e-4
	c := o.linear()
	return min(c[0], c[1], c[2]) >= -near && max(c[0], c[1], c[2]) <= 1+near
}

// slate is the strongest of Tailwind's grays. Its hue doesn't count.
var slate = [11]oklch{{.984, .003, 0}, {.968, .007, 0}, {.929, .013, 0}, {.869, .022, 0}, {.704, .04, 0}, {.554, .046, 0}, {.446, .043, 0}, {.372, .044, 0}, {.279, .041, 0}, {.208, .042, 0}, {.129, .042, 0}}

// palettes are the shades of Tailwind's own colors, but for the grays.
var palettes = [17][11]oklch{
	{{.971, .013, 17.4}, {.936, .032, 17.7}, {.885, .062, 18.3}, {.808, .114, 19.6}, {.704, .191, 22.2}, {.637, .237, 25.3}, {.577, .245, 27.3}, {.505, .213, 27.5}, {.444, .177, 26.9}, {.396, .141, 25.7}, {.258, .092, 26}},             // red
	{{.98, .016, 73.7}, {.954, .038, 75.2}, {.901, .076, 70.7}, {.837, .128, 66.3}, {.75, .183, 55.9}, {.705, .213, 47.6}, {.646, .222, 41.1}, {.553, .195, 38.4}, {.47, .157, 37.3}, {.408, .123, 38.2}, {.266, .079, 36.3}},              // orange
	{{.987, .022, 95.3}, {.962, .059, 95.6}, {.924, .12, 95.7}, {.879, .169, 91.6}, {.828, .189, 84.4}, {.769, .188, 70.1}, {.666, .179, 58.3}, {.555, .163, 49}, {.473, .137, 46.2}, {.414, .112, 45.9}, {.279, .077, 45.6}},              // amber
	{{.987, .026, 102.2}, {.973, .071, 103.2}, {.945, .129, 101.5}, {.905, .182, 98.1}, {.852, .199, 91.9}, {.795, .184, 86}, {.681, .162, 75.8}, {.554, .135, 66.4}, {.476, .114, 61.9}, {.421, .095, 57.7}, {.286, .066, 53.8}},          // yellow
	{{.986, .031, 120.8}, {.967, .067, 122.3}, {.938, .127, 124.3}, {.897, .196, 126.7}, {.841, .238, 128.9}, {.768, .233, 130.9}, {.648, .2, 131.7}, {.532, .157, 131.6}, {.453, .124, 130.9}, {.405, .101, 131.1}, {.274, .072, 132.1}},  // lime
	{{.982, .018, 155.8}, {.962, .044, 156.7}, {.925, .084, 156}, {.871, .15, 154.4}, {.792, .209, 151.7}, {.723, .219, 149.6}, {.627, .194, 149.2}, {.527, .154, 150.1}, {.448, .119, 151.3}, {.393, .095, 152.5}, {.266, .065, 152.9}},   // green
	{{.979, .021, 166.1}, {.95, .052, 163.1}, {.905, .093, 164.2}, {.845, .143, 165}, {.765, .177, 163.2}, {.696, .17, 162.5}, {.596, .145, 163.2}, {.508, .118, 165.6}, {.432, .095, 166.9}, {.378, .077, 168.9}, {.262, .051, 172.6}},    // emerald
	{{.984, .014, 180.7}, {.953, .051, 180.8}, {.91, .096, 180.4}, {.855, .138, 181.1}, {.777, .152, 181.9}, {.704, .14, 182.5}, {.6, .118, 184.7}, {.511, .096, 186.4}, {.437, .078, 188.2}, {.386, .063, 188.4}, {.277, .046, 192.5}},    // teal
	{{.984, .019, 200.9}, {.956, .045, 203.4}, {.917, .08, 205}, {.865, .127, 207.1}, {.789, .154, 211.5}, {.715, .143, 215.2}, {.609, .126, 221.7}, {.52, .105, 223.1}, {.45, .085, 224.3}, {.398, .07, 227.4}, {.302, .056, 229.7}},      // cyan
	{{.977, .013, 236.6}, {.951, .026, 236.8}, {.901, .058, 230.9}, {.828, .111, 230.3}, {.746, .16, 232.7}, {.685, .169, 237.3}, {.588, .158, 242}, {.5, .134, 242.7}, {.443, .11, 240.8}, {.391, .09, 240.9}, {.293, .066, 243.2}},       // sky
	{{.97, .014, 254.6}, {.932, .032, 255.6}, {.882, .059, 254.1}, {.809, .105, 251.8}, {.707, .165, 254.6}, {.623, .214, 259.8}, {.546, .245, 262.9}, {.488, .243, 264.4}, {.424, .199, 265.6}, {.379, .146, 265.5}, {.282, .091, 267.9}}, // blue
	{{.962, .018, 272.3}, {.93, .034, 272.8}, {.87, .065, 274}, {.785, .115, 274.7}, {.673, .182, 276.9}, {.585, .233, 277.1}, {.511, .262, 277}, {.457, .24, 277}, {.398, .195, 277.4}, {.359, .144, 278.7}, {.257, .09, 281.3}},          // indigo
	{{.969, .016, 293.8}, {.943, .029, 294.6}, {.894, .057, 293.3}, {.811, .111, 293.6}, {.702, .183, 293.5}, {.606, .25, 292.7}, {.541, .281, 293}, {.491, .27, 292.6}, {.432, .232, 292.8}, {.38, .189, 293.7}, {.283, .141, 291.1}},     // violet
	{{.977, .014, 308.3}, {.946, .033, 307.2}, {.902, .063, 306.7}, {.827, .119, 306.4}, {.714, .203, 305.5}, {.627, .265, 303.9}, {.558, .288, 302.3}, {.496, .265, 301.9}, {.438, .218, 303.7}, {.381, .176, 305}, {.291, .149, 302.7}},  // purple
	{{.977, .017, 320.1}, {.952, .037, 318.9}, {.903, .076, 319.6}, {.833, .145, 321.4}, {.74, .238, 322.2}, {.667, .295, 322.2}, {.591, .293, 322.9}, {.518, .253, 323.9}, {.452, .211, 324.6}, {.401, .17, 325.6}, {.293, .136, 325.7}},  // fuchsia
	{{.971, .014, 343.2}, {.948, .028, 342.3}, {.899, .061, 343.2}, {.823, .12, 346}, {.718, .202, 349.8}, {.656, .241, 354.3}, {.592, .249, 0.6}, {.525, .223, 4}, {.459, .187, 3.8}, {.408, .153, 2.4}, {.284, .109, 3.9}},               // pink
	{{.969, .015, 12.4}, {.941, .03, 12.6}, {.892, .058, 10}, {.81, .117, 11.6}, {.712, .194, 13.4}, {.645, .246, 16.4}, {.586, .253, 17.6}, {.514, .222, 16.9}, {.455, .188, 13.7}, {.41, .159, 10.3}, {.271, .105, 12.1}},                // rose
}
