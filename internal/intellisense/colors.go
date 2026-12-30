package intellisense

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Declaration is one that a class sets.
type Declaration struct{ Property, Value string }

// ClassColor is the color that a class stands for, which an editor shows next to its name.
type ClassColor struct {
	Color culori.Color
	// Keyword is "transparent" or "currentColor" for a class that has one of these in
	// place of a color.
	Keyword string
}

// colorProperties are those that a class with a color can set. With another property it
// is about more than the color.
var colorProperties = []string{
	"accent-color", "caret-color", "color", "column-rule-color", "background-color",
	"border-color", "border-top-color", "border-right-color", "border-bottom-color", "border-left-color",
	"border-inline-color", "border-inline-start-color", "border-inline-end-color",
	"border-block-color", "border-block-start-color", "border-block-end-color",
	"fill", "outline-color", "stop-color", "stroke", "text-decoration-color",
}

// ColorOf returns the color of a class with these declarations. ok is false when it has
// none, or several.
func (v *Values) ColorOf(declarations []Declaration) (color ClassColor, ok bool) {
	declarations = slices.DeleteFunc(slices.Clone(declarations), func(d Declaration) bool {
		switch d.Property {
		case "content":
			return d.Value == `""` || d.Value == "''" || d.Value == "var(--tw-content)"
		case "mask-image", "mask-composite", "--tw-drop-shadow":
			return true
		}
		return false
	})
	isVariable := func(d Declaration) bool { return strings.HasPrefix(d.Property, "--") }
	if slices.ContainsFunc(declarations, func(d Declaration) bool { return !isVariable(d) }) {
		declarations = slices.DeleteFunc(declarations, isVariable)
		if slices.ContainsFunc(declarations, func(d Declaration) bool { return !slices.Contains(colorProperties, d.Property) }) {
			return color, false
		}
	}

	// The class has a color if they are all the same, but for how opaque they are
	name, alpha := "", 0.0
	for _, d := range declarations {
		for _, found := range v.colorsIn(d.Value) {
			opaque, itsAlpha := found.Color, 1.0
			if opaque.HasAlpha {
				itsAlpha = opaque.Alpha
			}
			opaque.HasAlpha = false
			itsName := found.Keyword
			if itsName == "" {
				itsName = opaque.CSS()
			}
			switch {
			case name == "":
				name, alpha, color = itsName, itsAlpha, found
			case name != itsName:
				return ClassColor{}, false
			case found.Keyword != "" || alpha == itsAlpha:
			case alpha == 0:
				alpha, color = itsAlpha, found
			case itsAlpha != 0:
				return ClassColor{}, false
			}
		}
	}
	return color, name != ""
}

var (
	shadowRe    = lazyregexp.New(`(?:box|drop)-shadow`)
	colorMixRe  = lazyregexp.New(`color-mix\(in [^,]+,\s*(.*?)\s*(\d+|\.\d+|\d+\.\d+)%,\s*transparent\)`)
	lightDarkRe = lazyregexp.New(`light-dark\(\s*(.*?)\s*,\s*.*?\s*\)`)
	varRe       = lazyregexp.New(`var\([^)]+\)`)
	channel     = `(?:-?[\d.]+(?:%|deg|g?rad|turn)?|var\([^)]+\))`
	channelsRe  = lazyregexp.New(`(?i)^\s*(?:` + channel + `(?:\s*[,/]\s*|\s+)){2,3}` + channel + `\s*$`)
	exactRe     = lazyregexp.New(`^(?:rgba?|hsla?|(?:ok)?(?:lab|lch))\s*\([^)]+\)$|^#[0-9a-fA-F]+$`)
)

// colorsIn finds the colors in a value.
func (v *Values) colorsIn(value string) (found []ClassColor) {
	if shadowRe.MatchString(value) && !strings.Contains(value, "--tw-drop-shadow") {
		return nil
	}
	value = v.resolved(value)
	value = replaceAll(colorMixRe, value, func(m []string) string {
		if strings.HasPrefix(m[1], "var(") {
			return m[0]
		}
		c, ok := culori.Parse(m[1])
		if !ok {
			return m[0]
		}
		c.Alpha, c.HasAlpha = jsmath.Number(m[2])/100, true
		return c.CSS()
	})
	value = lightDarkRe.ReplaceAllString(value, "$1")
	for _, place := range findColors(strings.ToLower(value)) {
		text := value[place[0]:place[1]]
		if at := varRe.FindStringIndex(text); at != nil {
			text = text[:at[0]] + "1" + text[at[1]:]
		}
		if keyword := keywordOf(text); keyword != "" {
			found = append(found, ClassColor{Keyword: keyword})
		} else if c, ok := culori.Parse(text); ok {
			found = append(found, ClassColor{Color: c})
		}
	}
	return found
}

// resolved has the values of variables in place of them, as far as they are known.
func (v *Values) resolved(value string) string {
	seen := map[string]bool{}
	return replaceVariables(value, true, func(r reference) (string, bool) {
		if v.Variable != nil && strings.HasPrefix(r.name, "--") {
			if seen[r.name] {
				return "", false
			}
			if value, ok := v.Variable(r.name); ok {
				if strings.Contains(value, "var(") {
					seen[r.name] = true
				}
				return value, true
			}
		}
		if r.fallback != "" {
			return r.fallback, true
		}
		switch r.name {
		case "--tw-text-shadow-alpha", "--tw-drop-shadow-alpha", "--tw-shadow-alpha":
			return "100%", true
		}
		return "", false
	})
}

func replaceAll(re *lazyregexp.Regexp, s string, by func(m []string) string) string {
	return re.ReplaceAllStringFunc(s, func(match string) string { return by(re.FindStringSubmatch(match)) })
}

// findColors returns where there are colors in a value in small letters: names, codes
// such as #ff0000 and functions with 3 or 4 channels.
func findColors(s string) (places [][2]int) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case 'a' <= c && c <= 'z':
			end := i + 1
			for end < len(s) && ('a' <= s[end] && s[end] <= 'z' || '0' <= s[end] && s[end] <= '9' || s[end] == '-') {
				end++
			}
			next := byte(' ')
			if end < len(s) {
				next = s[end]
			}
			if strings.IndexByte("(,) \n\t\r", next) < 0 {
				continue // not a name, but its end can be one
			}
			name := s[i:end]
			if _, isName := culori.Names[name]; isName || name == "transparent" || name == "currentcolor" {
				places = append(places, [2]int{i, end})
				i = end - 1
				continue
			}
			if next == '(' && isColorFunction(name) {
				if last := closing(s, end+1); last < len(s) && channelsRe.MatchString(s[end+1:last]) {
					places = append(places, [2]int{i, last + 1})
					i = last + 1
				}
				continue
			}
			i = end - 1
		case c == '#':
			end := i + 1
			for end < len(s) && end < i+9 && ('0' <= s[end] && s[end] <= '9' || 'a' <= s[end] && s[end] <= 'f') {
				end++
			}
			if end < i+9 && end < len(s) && strings.IndexByte(",) \t\n\r", s[end]) < 0 {
				continue
			}
			switch end - i - 1 {
			case 3, 4, 6, 8:
				places = append(places, [2]int{i, end})
			}
			i = end - 1
		}
	}
	return places
}

func isColorFunction(name string) bool {
	return name == "hwb" || name == "color" || slices.Contains(colorFunctions, name)
}

// ReadColor reads a value that is a color and nothing else, and neither transparent nor
// currentColor.
func ReadColor(value string) (c culori.Color, ok bool) {
	value = strings.TrimSpace(value)
	if _, isName := culori.Names[value]; !isName && !exactRe.MatchString(value) {
		return c, false
	}
	return culori.Parse(value)
}

func keywordOf(value string) string {
	switch strings.ToLower(value) {
	case "transparent":
		return "transparent"
	case "currentcolor":
		return "currentColor"
	}
	return ""
}

// colorlessRe matches classes that never have a color, which saves the time to look.
var colorlessRe = lazyregexp.New(`^-|^((min-|max-)?[wh]|z|start|indent|flex|columns|order|rounded|row|col|size|basis|end|delay|duration|ease|font|top|left|bottom|right|leading|cursor|(backdrop-)?(opacity|brightness|sepia|saturate|hue-rotate|grayscale|contrast|blur)|(space|scale|skew|rotate|translate|border-spacing|gap)(-[xyz])?|(scroll-)?[pm][trblxyse]?|mask)-`)

// Colorless reports whether a class of Tailwind 4 has a name that is never for a color.
func Colorless(class string) bool { return colorlessRe.MatchString(class) }
