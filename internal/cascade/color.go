package cascade

import (
	"math"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lightningcss"
)

// This file finds out which colors a browser shows.

// Color is red, green, blue and how opaque it is, each from 0 to 1.
type Color struct{ R, G, B, A float64 }

// Over returns the color that shows where this one is on top of another one.
func (c Color) Over(o Color) Color {
	a := c.A + o.A*(1-c.A)
	if a == 0 {
		return Color{}
	}
	mix := func(top, below float64) float64 { return (top*c.A + below*o.A*(1-c.A)) / a }
	return Color{mix(c.R, o.R), mix(c.G, o.G), mix(c.B, o.B), a}
}

// Contrast returns how well one color can be told from another one, as WCAG has it: from 1 for
// the same to 21 for black and white.
func Contrast(a, b Color) float64 {
	light, dark := a.luminance(), b.luminance()
	if light < dark {
		light, dark = dark, light
	}
	return (light + 0.05) / (dark + 0.05)
}

func (c Color) luminance() float64 {
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// ofSystem has the colors that a browser takes from the system, in a light and in a dark theme.
var ofSystem = map[string][2]Color{
	"canvas":     {gray(255), gray(18)},
	"canvastext": {gray(0), gray(255)},
	"linktext":   {rgb(0, 0, 238), rgb(158, 158, 255)},
	"buttonface": {gray(240), gray(107)},
	"buttontext": {gray(0), gray(255)},
	"field":      {gray(255), gray(59)},
	"fieldtext":  {gray(0), gray(255)},
	"mark":       {rgb(255, 255, 0), rgb(255, 255, 0)},
	"marktext":   {gray(0), gray(0)},
}

func rgb(r, g, b float64) Color { return Color{r / 255, g / 255, b / 255, 1} }
func gray(v float64) Color      { return rgb(v, v, v) }

// Canvas returns the color that is behind a whole page.
func (s *Style) Canvas() (c Color, ok bool) {
	for s.Around != nil {
		s = s.Around
	}
	isDark, ok := s.isDark()
	return system("canvas", isDark), ok
}

func system(name string, isDark bool) Color {
	if isDark {
		return ofSystem[name][1]
	}
	return ofSystem[name][0]
}

// isDark reports whether the browser takes the dark ones of its own colors for the element.
func (s *Style) isDark() (is, ok bool) {
	if !s.sheet.props["color-scheme"] {
		return false, false
	}
	v := s.Get("color-scheme")
	if v.IsUnknown {
		return false, false
	}
	hasLight, hasDark := false, false
	for _, word := range strings.Fields(strings.ToLower(v.Text)) {
		hasLight, hasDark = hasLight || word == "light", hasDark || word == "dark"
	}
	return hasDark && (!hasLight || s.on.IsDark), true
}

// Color returns the value of a property that is a color. ok is false if it isn't known. by has
// what says it.
func (s *Style) Color(prop string) (c Color, by Value, ok bool) {
	by = s.Get(prop)
	c, ok = by.color(prop)
	return Color{unit(c.R), unit(c.G), unit(c.B), unit(c.A)}, by, ok
}

// color returns the color that a value is for a property, also one that sRGB doesn't have.
func (v Value) color(prop string) (c Color, ok bool) {
	switch {
	case v.IsUnknown:
		return c, false
	case v.IsSet:
		return v.Of.read(v.Text, prop == "color")
	case prop != "color":
		return c, true
	}
	isDark, ok := v.Of.isDark()
	return system("canvastext", isDark), ok && !(isDark && v.By != nil) // Chrome has black for "initial" there
}

func unit(v float64) float64 { return min(max(v, 0), 1) }

// current returns what currentcolor stands for. In the color itself that is the one of the
// element around it.
func (s *Style) current(isInColor bool) (c Color, ok bool) {
	if !isInColor {
		return s.Get("color").color("color")
	}
	if s.Around != nil {
		return s.Around.Get("color").color("color")
	}
	isDark, ok := s.isDark()
	return system("canvastext", isDark), ok && !isDark
}

// read reads a color as the element has it. One that sRGB doesn't have is below 0 or above 1
// somewhere. isInColor is set if it is the color of the element itself.
func (s *Style) read(text string, isInColor bool) (c Color, ok bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	if _, ok := ofSystem[text]; ok {
		isDark, ok := s.isDark()
		return system(text, isDark), ok
	}
	if text == "currentcolor" {
		return s.current(isInColor)
	}
	if name, inside, ok := strings.Cut(text, "("); ok && strings.HasSuffix(inside, ")") {
		inside = strings.TrimSpace(inside[:len(inside)-1])
		switch {
		case name == "light-dark":
			isDark, ok := s.isDark()
			both := split(inside, ",")
			if !ok || len(both) != 2 {
				return c, false
			}
			light, ok := s.read(both[0], isInColor)
			dark, ok2 := s.read(both[1], isInColor)
			if isDark {
				light = dark
			}
			return light, ok && ok2 // without one of them it is no color at all
		case name == "color-mix":
			return s.mix(split(inside, ","), isInColor)
		case strings.HasPrefix(inside, "from ") && colorRe.MatchString(text):
			parts := words(inside[len("from "):])
			if len(parts) > 3 && strings.Join(parts[1:4], " ") == channels[name] {
				return s.withOther(parts, isInColor)
			}
			if mixRe.MatchString(text) {
				return c, false
			}
		}
	}
	css, err := lightningcss.ParseEntirely(lightningcss.NewParser(text), lightningcss.ParseColor)
	if err != nil {
		return c, false
	}
	rgba, ok := css.SRGB()
	return Color{rgba[0], rgba[1], rgba[2], rgba[3]}, ok
}

// words splits a text at its spaces, and at a slash.
func words(text string) (all []string) {
	for i, part := range split(text, "/") {
		if i > 0 {
			all = append(all, "/")
		}
		for _, word := range split(part, " \t\r\n") {
			if word != "" {
				all = append(all, word)
			}
		}
	}
	return all
}

// channels has the names of the parts of a color in the functions for one.
var channels = map[string]string{
	"rgb": "r g b", "rgba": "r g b", "hsl": "h s l", "hsla": "h s l", "hwb": "h w b",
	"lab": "l a b", "oklab": "l a b", "lch": "l c h", "oklch": "l c h",
}

// mixRe is for what the package for colors reads in another way than a browser, or not at all.
var mixRe = lazyregexp.New(`color-mix\(|light-dark\(|currentcolor`)

// withOther reads what is behind "from" in one such as "oklch(from red l c h / 50%)", which is a color
// that is only more or less opaque than the other one.
func (s *Style) withOther(parts []string, isInColor bool) (c Color, ok bool) {
	if c, ok = s.read(parts[0], isInColor); !ok || len(parts) == 4 {
		return c, ok
	}
	if len(parts) != 6 || parts[4] != "/" {
		return c, false
	}
	if parts[5] != "alpha" {
		c.A, ok = share(parts[5])
	}
	return c, ok
}

// share reads "0.5" or "50%".
func share(text string) (is float64, ok bool) {
	number, isPercent := strings.CutSuffix(text, "%")
	is, err := strconv.ParseFloat(number, 64)
	if isPercent {
		is /= 100
	}
	return is, err == nil
}

// mix reads what is in "color-mix(in oklab, red 20%, blue)". That of lightningcss follows an old
// standard: there a mixture with black or white gets all of the hue of the other color.
func (s *Style) mix(inside []string, isInColor bool) (c Color, ok bool) {
	if len(inside) != 3 {
		return c, false
	}
	var both [2]Color
	var shares [2]float64
	for i, one := range inside[1:] {
		shares[i] = -1
		text := ""
		for _, word := range words(one) {
			if is, ok := share(word); ok && strings.HasSuffix(word, "%") {
				shares[i] = is
			} else if text != "" {
				return c, false
			} else {
				text = word
			}
		}
		if both[i], ok = s.read(text, isInColor); !ok {
			return c, false
		}
	}
	switch {
	case shares[0] < 0 && shares[1] < 0:
		shares = [2]float64{0.5, 0.5}
	case shares[0] < 0:
		shares[0] = 1 - shares[1]
	case shares[1] < 0:
		shares[1] = 1 - shares[0]
	}
	sum := shares[0] + shares[1]
	if sum <= 0 {
		return c, false
	}
	var a, b [3]float64
	switch in := words(inside[0]); strings.Join(in, " ") {
	case "in srgb":
		a, b = [3]float64{both[0].R, both[0].G, both[0].B}, [3]float64{both[1].R, both[1].G, both[1].B}
	case "in oklab", "in oklch", "in oklch shorter hue":
		if a, b = both[0].oklab(), both[1].oklab(); in[1] == "oklch" {
			a, b = round(a), round(b)
			for i, one := range []*[3]float64{&a, &b} {
				switch other := []*[3]float64{&b, &a}[i]; {
				case one[1] < 0.0004: // a gray has no hue
					one[2] = other[2]
				case one[1] < 0.03: // from where on it has one isn't the same everywhere
					return c, false
				}
			}
			if d := b[2] - a[2]; d > math.Pi {
				a[2] += 2 * math.Pi
			} else if d < -math.Pi {
				b[2] += 2 * math.Pi
			}
		}
	default:
		return c, false
	}
	p, q := shares[0]/sum, shares[1]/sum
	c.A = both[0].A*p + both[1].A*q
	var m [3]float64
	for i := range m {
		if i == 2 && strings.Contains(inside[0], "oklch") {
			m[i] = a[i]*p + b[i]*q
		} else if c.A > 0 {
			m[i] = (a[i]*both[0].A*p + b[i]*both[1].A*q) / c.A
		}
	}
	c.A *= min(sum, 1)
	switch {
	case strings.Contains(inside[0], "oklch"):
		m = [3]float64{m[0], m[1] * math.Cos(m[2]), m[1] * math.Sin(m[2])}
		fallthrough
	case strings.Contains(inside[0], "oklab"):
		return ofOKLab(m, c.A), true
	}
	return Color{m[0], m[1], m[2], c.A}, true
}

// round returns lightness, chroma and hue.
func round(lab [3]float64) [3]float64 {
	return [3]float64{lab[0], math.Hypot(lab[1], lab[2]), math.Atan2(lab[2], lab[1])}
}

// linear and curved turn a part of a color in sRGB into how much light it is, and back.
func linear(v float64) float64 {
	if math.Abs(v) <= 0.04045 {
		return v / 12.92
	}
	return math.Copysign(math.Pow((math.Abs(v)+0.055)/1.055, 2.4), v)
}

func curved(v float64) float64 {
	if math.Abs(v) <= 0.0031308 {
		return v * 12.92
	}
	return math.Copysign(1.055*math.Pow(math.Abs(v), 1/2.4)-0.055, v)
}

// The numbers are those of the standard, https://bottosson.github.io/posts/oklab/.
func (c Color) oklab() [3]float64 {
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func ofOKLab(lab [3]float64, alpha float64) Color {
	l := lab[0] + 0.3963377774*lab[1] + 0.2158037573*lab[2]
	m := lab[0] - 0.1055613458*lab[1] - 0.0638541728*lab[2]
	s := lab[0] - 0.0894841775*lab[1] - 1.2914855480*lab[2]
	l, m, s = l*l*l, m*m*m, s*s*s
	return Color{
		curved(4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		curved(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		curved(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s),
		alpha,
	}
}

// isWrong reports whether a browser leaves out what a stylesheet says about a property, because it
// isn't a value for it.
func isWrong(prop, value string) bool {
	if strings.Contains(value, Any) || variableRe.MatchString(value) {
		return false // it is known only at the element
	}
	switch value = strings.ToLower(strings.TrimSpace(value)); value {
	case "inherit", "initial", "unset", "revert", "revert-layer":
		return false
	}
	switch prop {
	case "color", "background-color":
		return !isColor(value)
	case "background":
		_, _, ok := partsOf(value)
		return !ok
	}
	return false
}

// Opacity returns how opaque an element is, from 0 to 1.
func (s *Style) Opacity() (is float64, ok bool) {
	v := s.Get("opacity")
	if v.IsUnknown || !v.IsSet {
		return 1, !v.IsUnknown
	}
	is, ok = share(v.Text)
	return unit(is), ok
}

// pictureRe is for the functions that make a picture.
var pictureRe = lazyregexp.New(`(?i)^(?:url|image|-webkit-image-set|image-set|cross-fade|-webkit-cross-fade|element|paint|src|(?:-webkit-|-moz-)?(?:repeating-)?(?:linear|radial|conic)-gradient)\(`)

// partsOf returns what a value for all of the background says about its color and its picture. ok
// is false if it isn't one.
func partsOf(text string) (color, picture string, ok bool) {
	layers := split(text, ",")
	for i, layer := range layers {
		hasAny := false
		for _, word := range split(layer, " \t\r\n/") {
			if word == "" {
				continue
			}
			hasAny = true
			switch {
			case pictureRe.MatchString(word):
				picture = word
			case isColor(word):
				if color != "" || i < len(layers)-1 {
					return "", "", false // only the last one can have it
				}
				color = word
			case !placeRe.MatchString(word):
				return "", "", false
			}
		}
		if !hasAny {
			return "", "", false
		}
	}
	return color, picture, true
}

// placeRe is for what a background can have besides a color and a picture.
var placeRe = lazyregexp.New(`(?i)^(?:none|repeat|repeat-x|repeat-y|no-repeat|space|round|scroll|fixed|local|top|bottom|left|right|center|auto|cover|contain|border-box|padding-box|content-box|text|[-+]?\.?[0-9].*|(?:calc|min|max|clamp)\(.*)$`)

// colorRe is for the functions that make a color.
var colorRe = lazyregexp.New(`(?i)^(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix|light-dark|contrast-color|device-cmyk|alpha)\(`)

// isColor reports whether a word is a color. One with a function counts also if this package can't
// work it out, such as a mixture with one of the system's colors.
func isColor(word string) bool {
	if strings.EqualFold(word, "currentcolor") || colorRe.MatchString(word) {
		return true
	}
	_, err := lightningcss.ParseEntirely(lightningcss.NewParser(word), lightningcss.ParseColor)
	return err == nil
}
