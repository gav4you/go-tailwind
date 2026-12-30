package designtokens

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/intellisense"
)

// This file writes the values of tokens as CSS.

// number writes a number with at most five digits behind the point. Figma has 0.47999998927116394 for
// 0.48.
func number(n float64) string {
	n = math.Round(n*1e5) / 1e5
	if n == 0 {
		return "0" // and not -0
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// colorOf writes a color. ok is false for what is none, such as a gradient.
func colorOf(value any) (css string, ok bool) {
	switch x := value.(type) {
	case string:
		return colorText(strings.TrimSpace(x))
	case *object:
		return colorObject(x)
	}
	return "", false
}

var (
	hexRe     = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	colorRe   = regexp.MustCompile(`^(?:color-mix|light-dark|(?:rgb|hsl|hwb|lab|lch|oklab|oklch|color)\(\s*from\s).*\)$`)
	hexRgbaRe = regexp.MustCompile(`^rgba?\(\s*(#[0-9a-fA-F]{3,8})\s*[,/]\s*([\d.]+%?)\s*\)$`)
)

func colorText(s string) (string, bool) {
	if m := hexRgbaRe.FindStringSubmatch(s); m != nil { // as Tokens Studio writes it: rgba({blue.500}, 0.5)
		if plain := intellisense.PlainColor(m[1]); len(plain) == 7 {
			return "rgb(" + rgbOf(plain) + " / " + m[2] + ")", true
		}
	}
	if hexRe.MatchString(s) {
		return strings.ToLower(s), true
	}
	isColor := strings.EqualFold(s, "currentcolor") || intellisense.PlainColor(s) != "" || colorRe.MatchString(s) && !strings.Contains(s, "var(")
	return s, isColor && isSafe(s)
}

// rgbOf returns "0 170 119" for #00aa77.
func rgbOf(hex string) string {
	var all []string
	for i := 1; i < 7; i += 2 {
		n, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		all = append(all, strconv.FormatUint(n, 10))
	}
	return strings.Join(all, " ")
}

// colorObject writes {"colorSpace": "srgb", "components": [0, 0.67, 0.47], "alpha": 0.5}:
// https://www.designtokens.org/tr/2025.10/color/
func colorObject(o *object) (string, bool) {
	parts, _ := o.values["components"].([]any)
	if o.has("channels") { // which it was called before
		parts, _ = o.values["channels"].([]any)
	}
	alpha, hasAlpha := o.values["alpha"].(float64)
	isSolid := !hasAlpha || alpha >= 1
	if len(parts) != 3 {
		if hex := o.text("hex"); hexRe.MatchString(hex) && isSolid {
			return strings.ToLower(hex), true
		}
		return "", false
	}
	texts := make([]string, 3)
	numbers := make([]float64, 3)
	for i, part := range parts {
		switch part := part.(type) {
		case float64:
			numbers[i], texts[i] = part, number(part)
		case string:
			if part != "none" {
				return "", false
			}
			texts[i] = part
		default:
			return "", false
		}
	}
	end := ")"
	if !isSolid {
		end = " / " + number(alpha) + ")"
	}
	space := o.text("colorSpace")
	switch space {
	case "srgb":
		all := make([]string, 3)
		hex := "#"
		for i, n := range numbers {
			if n < -0.001 || n > 1.001 { // outside of what #00aa77 can say
				return "color(srgb " + strings.Join(texts, " ") + end, true
			}
			eight := int(math.Round(n * 255))
			all[i] = strconv.Itoa(eight)
			hex += string("0123456789abcdef"[eight>>4]) + string("0123456789abcdef"[eight&15])
		}
		if isSolid {
			return hex, true
		}
		return "rgb(" + strings.Join(all, " ") + end, true
	case "hsl", "hwb":
		for _, i := range []int{1, 2} {
			if texts[i] != "none" {
				texts[i] += "%"
			}
		}
		return space + "(" + strings.Join(texts, " ") + end, true
	case "lab", "lch", "oklab", "oklch":
		return space + "(" + strings.Join(texts, " ") + end, true
	case "srgb-linear", "display-p3", "a98-rgb", "prophoto-rgb", "rec2020", "xyz-d65", "xyz-d50", "xyz":
		return "color(" + space + " " + strings.Join(texts, " ") + end, true
	}
	return "", false
}

// quantity is a number with its unit.
type quantity struct {
	n    float64
	unit string // "", "px", "rem", "em", "%", "ms" and so on
}

func (q quantity) String() string { return number(q.n) + q.unit }

var quantityRe = regexp.MustCompile(`^([-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?)\s*(%|[a-zA-Z]*)$`)

// quantityOf reads 16, "16", "16px" and {"value": 16, "unit": "px"}.
func quantityOf(value any) (q quantity, ok bool) {
	switch x := value.(type) {
	case float64:
		return quantity{n: x}, true
	case string:
		m := quantityRe.FindStringSubmatch(strings.TrimSpace(x))
		if m == nil {
			return q, false
		}
		n, err := strconv.ParseFloat(m[1], 64)
		return quantity{n, strings.ToLower(m[2])}, err == nil
	case *object:
		n, ok := quantityOf(x.values["value"])
		if n.unit == "" {
			n.unit = strings.ToLower(x.text("unit"))
		}
		return n, ok
	}
	return q, false
}

// isSafe says if a text can be the value of a variable: it doesn't end it.
func isSafe(s string) bool {
	depth, quote := 0, rune(0)
	for _, r := range s {
		switch {
		case r == '\\' || r == '\n' || r == '\r':
			return false
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '(':
			depth++
		case r == ')':
			depth--
		case strings.ContainsRune(";{}<", r):
			return false
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0 && quote == 0 && !strings.Contains(s, "/*") && strings.TrimSpace(s) != ""
}

// lengthOf writes a size. A number without a unit is in pixels, as in Figma. note is what it is in
// pixels, where that isn't in the text.
func lengthOf(value any, inRem bool) (css, note string, ok bool) {
	q, ok := quantityOf(value)
	if !ok {
		s, isText := value.(string)
		if isText && isLength(s) {
			return s, "", true
		}
		return "", "", false
	}
	if q.unit == "" || q.unit == "px" {
		q.unit = "px"
		if inRem && q.n != 0 {
			return number(q.n/16) + "rem", q.String(), true
		}
	}
	return q.String(), "", slices.Contains(units, q.unit)
}

// units are those of CSS for lengths. A file can have others too, such as dp for Android.
var units = strings.Fields("px rem em % vw vh vi vb vmin vmax svw svh svi svb svmin svmax lvw lvh lvi lvb lvmin lvmax dvw dvh dvi dvb dvmin dvmax " +
	"cqw cqh cqi cqb cqmin cqmax ch ex cap ic lh rch rex rcap ric rlh pt pc in cm mm q")

var lengthRe = regexp.MustCompile(`^(?:calc|clamp|min|max)\(`)

// isLength says if a text is a size that has no single number, such as clamp(1rem, 2vw, 3rem).
func isLength(s string) bool {
	depth := 0
	for i, r := range s { // the first bracket ends at the end
		switch r {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 && i < len(s)-1 {
				return false
			}
		}
	}
	return lengthRe.MatchString(s) && isSafe(s)
}

var weights = map[string]string{
	"thin": "100", "hairline": "100",
	"extralight": "200", "ultralight": "200",
	"light":  "300",
	"normal": "400", "regular": "400", "book": "400", "roman": "400",
	"medium":   "500",
	"semibold": "600", "demibold": "600", "semi": "600", "demi": "600",
	"bold":      "700",
	"extrabold": "800", "ultrabold": "800",
	"black": "900", "heavy": "900",
	"extrablack": "950", "ultrablack": "950",
}

func weightOf(value any) (string, bool) {
	if q, ok := quantityOf(value); ok {
		return number(q.n), q.unit == "" && q.n >= 1 && q.n <= 1000
	}
	name, _ := value.(string)
	weight, ok := weights[strings.ReplaceAll(kebab(name), "-", "")]
	return weight, ok
}

// Words in the names of fonts that say what kind they are.
var (
	mono  = strings.Fields("mono code menlo monaco consolas courier inconsolata iosevka")
	serif = strings.Fields("serif slab georgia times garamond merriweather lora playfair palatino cambria baskerville didot bodoni fraunces newsreader literata charter")
)

// noFonts are values of other things that have to do with fonts, as in font/style.
var noFonts = strings.Fields("auto none normal italic oblique inherit initial unset revert")

var fontRe = regexp.MustCompile(`^-?[a-zA-Z_][\w-]*(?: [a-zA-Z_][\w-]*)*$`)

// fontOf writes fonts, with one behind them that every device has.
func fontOf(value any) (string, bool) {
	var names []string
	switch x := value.(type) {
	case string:
		names = strings.Split(x, ",")
	case []any:
		for _, name := range x {
			name, _ := name.(string) // "" is no font
			names = append(names, strings.Split(name, ",")...)
		}
	}
	general := ""
	for i, name := range names {
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		if !isSafe(name) || strings.ContainsAny(name, `"'(`) || slices.Contains(noFonts, strings.ToLower(name)) {
			return "", false
		}
		words := strings.Split(kebab(name), "-")
		switch {
		case slices.Contains([]string{"sans-serif", "serif", "monospace", "cursive", "fantasy", "math", "emoji", "system-ui"}, strings.ToLower(name)) || strings.HasPrefix(name, "ui-"):
			general = name
		case i == 0 && slices.ContainsFunc(words, func(word string) bool { return slices.Contains(mono, word) }):
			general = "monospace"
		case i == 0 && !slices.Contains(words, "sans") && slices.ContainsFunc(words, func(word string) bool { return slices.Contains(serif, word) }):
			general = "serif"
		}
		if !fontRe.MatchString(name) {
			name = `"` + name + `"`
		}
		names[i] = name
	}
	if len(names) == 0 {
		return "", false
	}
	if general == "" {
		general = "sans-serif"
	}
	if !slices.Contains(names, general) {
		names = append(names, general)
	}
	return strings.Join(names, ", "), true
}

// leadingOf writes the height of a line. A small number counts the size of the text, and a large one is
// in pixels.
func leadingOf(value any) (css, note string, ok bool) {
	if s, ok := value.(string); ok && slices.Contains([]string{"auto", "normal"}, strings.ToLower(s)) {
		return "normal", "", true
	}
	q, ok := quantityOf(value)
	switch {
	case !ok:
		return lengthOf(value, true)
	case q.unit == "%":
		return number(q.n / 100), "", true
	case q.unit == "" && q.n <= 4:
		return number(q.n), "", true
	}
	return lengthOf(value, true)
}

func trackingOf(value any) (css string, ok bool) {
	if q, ok := quantityOf(value); ok && q.unit == "%" {
		return number(q.n/100) + "em", true
	}
	css, _, ok = lengthOf(value, false)
	return css, ok
}

func timeOf(value any) (string, bool) {
	q, ok := quantityOf(value)
	if q.unit == "" {
		q.unit = "ms"
	}
	return q.String(), ok && (q.unit == "ms" || q.unit == "s")
}

func easeOf(value any) (string, bool) {
	switch x := value.(type) {
	case string:
		ok := strings.HasPrefix(x, "cubic-bezier(") || strings.HasPrefix(x, "linear(") || strings.HasPrefix(x, "steps(") ||
			slices.Contains([]string{"linear", "ease", "ease-in", "ease-out", "ease-in-out"}, x)
		return x, ok && isSafe(x)
	case []any:
		if len(x) != 4 {
			return "", false
		}
		all := make([]string, 4)
		for i, e := range x {
			n, ok := e.(float64)
			if !ok {
				return "", false
			}
			all[i] = number(n)
		}
		return "cubic-bezier(" + strings.Join(all, ", ") + ")", true
	}
	return "", false
}

func opacityOf(value any) (string, bool) {
	q, ok := quantityOf(value)
	if q.unit == "" && q.n > 1 { // Figma counts to 100
		q.unit = "%"
	}
	return q.String(), ok && (q.unit == "" || q.unit == "%")
}

var ratioRe = regexp.MustCompile(`^\s*([\d.]+)\s*[:/]\s*([\d.]+)\s*$`)

func aspectOf(value any) (string, bool) {
	if s, ok := value.(string); ok {
		if m := ratioRe.FindStringSubmatch(s); m != nil {
			return m[1] + " / " + m[2], true
		}
	}
	q, ok := quantityOf(value)
	return q.String(), ok && q.unit == "" && q.n > 0
}
