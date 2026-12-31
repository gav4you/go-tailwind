package intellisense

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lightningcss"
)

// This file has the values of a theme for what is no browser: a mail, a chart, an image. These
// know no variables, no rem and no oklch().

// PlainValue is a value of the theme.
type PlainValue struct {
	Group string // "color" for --color-brand, or "" for a variable in none of Tailwind's groups
	Name  string // "brand", or "" for the one that has only the name of its group
	Theme string // "" for the usual value, or "dark" for one that is only there
	Value string // a color as #3f3cbb, and a size in pixels
	CSS   string // as the project has it
}

// Variable returns the name of its variable with Tailwind 4, without a prefix.
func (v PlainValue) Variable() string {
	switch {
	case v.Group == "":
		return "--" + v.Name
	case v.Name == "":
		return "--" + v.Group
	}
	return "--" + v.Group + "-" + v.Name
}

// PlainValues returns all values of the theme. The usual ones come first, in the order of the theme,
// and behind them those of each other theme.
func (s *System) PlainValues() []PlainValue {
	in := *s // which has the values without functions
	in.outside, in.inThemes = s.setOutside(), nil
	if s.four != nil {
		variable := s.Values.Variable
		in.Values.Variable = func(name string) (string, bool) {
			value, ok := variable(name)
			return s.four.WithoutFunctions(value), ok
		}
	}
	var usual, others []PlainValue
	var themes []string // in the order of the stylesheet
	names := in.themeNames()
	everything := in.asSet()
	everything.Pixels = false
	for _, v := range in.namedValues() {
		if v.Group == "breakpoint" { // which scripts ask a browser about
			v.Value = v.CSS
			usual = append(usual, v)
			continue
		}
		value := v.CSS
		if s.four != nil {
			value = "var(--" + strings.Replace(s.Prefix, ":", "-", 1) + strings.TrimPrefix(v.Variable(), "--") + ")"
		}
		// Those that the stylesheet sets itself stay, since each theme can have its own value for them
		value = replaceVariables(value, true, func(r reference) (string, bool) {
			name := strings.TrimSpace(r.name)
			if in.Values.Variable == nil || len(in.outside[name]) > 0 {
				return "", false
			}
			return in.Values.Variable(name)
		})
		inThemes := in.withUsual(value)
		if len(inThemes) > 0 && inThemes[0].value != "" {
			value = inThemes[0].value
		} else {
			value = everything.Inlined(oneSpaced(everything.Inlined(value)))
		}
		if value == "initial" { // as in --theme(--font-mono--font-feature-settings, initial)
			continue
		}
		v.Value = in.plain(sideOf(value, 0))
		usual = append(usual, v)
		seen := map[string]bool{"": true}
		add := func(theme, css string) {
			if other := in.plain(css); !seen[theme] && other != v.Value {
				if !slices.Contains(themes, theme) {
					themes = append(themes, theme)
				}
				others = append(others, PlainValue{Group: v.Group, Name: v.Name, Theme: theme, Value: other, CSS: css})
			}
			seen[theme] = true
		}
		for _, t := range inThemes[min(1, len(inThemes)):] {
			name := names[t.where]
			if name == "" {
				name = themeName(t.pagePart)
			}
			side := 0
			if name == "dark" {
				side = 1
			}
			add(name, sideOf(t.value, side))
		}
		if dark := sideOf(value, 1); dark != value {
			add("dark", dark)
		}
	}
	slices.SortStableFunc(others, func(a, b PlainValue) int { return slices.Index(themes, a.Theme) - slices.Index(themes, b.Theme) })
	return append(usual, others...)
}

// themeNames returns the names of the variants that a `@theme` has values for, by where they count.
func (s *System) themeNames() map[string]string {
	names := map[string]string{}
	if s.four != nil {
		for _, part := range s.four.ThemeParts() {
			names[strings.TrimSpace(part.Media+" "+part.Selector)] = part.Variant
		}
	}
	return names
}

var (
	themeSelectorRe = lazyregexp.New(`^(?::root|:host|html|body|\*)?(?:\.([\w-]+)|\[[\w-]+[~|^$*]?=\s*["']?([\w-]+)["']?\s*\])$`)
	themeMediaRe    = lazyregexp.New(`^@media \(prefers-color-scheme:\s*(dark|light)\)$`)
)

// themeName returns the name of the theme that a part of a page has: dark for .dark,
// [data-theme=dark] and @media (prefers-color-scheme: dark). It is "" for others.
func themeName(p pagePart) string {
	if m := themeMediaRe.FindStringSubmatch(p.media); m != nil && (p.selector == "" || strings.Contains(p.selector, ":not(")) {
		return m[1]
	}
	if m := themeSelectorRe.FindStringSubmatch(p.selector); m != nil && p.media == "" {
		return m[1] + m[2]
	}
	return ""
}

// namedValues returns the values of the theme as the project has them.
func (s *System) namedValues() (all []PlainValue) {
	if s.four != nil {
		for _, v := range s.four.Variables() {
			var in space
			name := strings.TrimPrefix(v.Name, "--")
			for _, sp := range spaces {
				if rest, ok := strings.CutPrefix(v.Name, sp.variable); ok && len(sp.variable) > len(in.variable) && (rest == "" || rest[0] == '-') {
					in, name = sp, strings.TrimPrefix(rest, "-")
				}
			}
			all = append(all, PlainValue{Group: strings.TrimPrefix(in.variable, "--"), Name: name, CSS: oneSpaced(strings.TrimSpace(v.Value))})
		}
		return all
	}
	for _, v := range s.themeValues() {
		group, text := kebab(v.space), v.text
		if i := slices.IndexFunc(spaces, func(sp space) bool { return sp.title == v.space }); i >= 0 {
			group = strings.TrimPrefix(spaces[i].variable, "--")
		} else if !v.isOwn { // a hundred kinds of values, such as those for gridColumnStart
			continue
		}
		var more []PlainValue
		if group == "text" { // 1rem, line-height 1.5rem
			matches := besideSizeRe.FindAllStringSubmatchIndex(text, -1)
			for i, m := range slices.Backward(matches) {
				end := len(text)
				if i+1 < len(matches) {
					end = matches[i+1][0]
				}
				more = append(more, PlainValue{Group: group, Name: v.name + "--" + kebab(text[m[2]:m[3]]), CSS: text[m[1]:end]})
			}
			if len(matches) > 0 {
				text = text[:matches[0][0]]
			}
			slices.Reverse(more)
		}
		all = append(append(all, PlainValue{Group: group, Name: v.name, CSS: text}), more...)
	}
	return all
}

var besideSizeRe = lazyregexp.New(`, (line-height|letterSpacing|fontWeight) `)

// kebab returns border-width for borderWidth.
func kebab(name string) string {
	var b strings.Builder
	for _, r := range name {
		if 'A' <= r && r <= 'Z' {
			b.WriteByte('-')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// sideOf returns a value with one side of each light-dark() in it: 0 is the one for light.
func sideOf(value string, side int) string {
	const name = "light-dark("
	start := strings.Index(value, name)
	if start < 0 {
		return value
	}
	end := closing(value, start+len(name))
	if end == len(value) {
		return value
	}
	sides := splitOutside(value[start+len(name):end], ',')
	if len(sides) != 2 {
		return value
	}
	return value[:start] + sideOf(strings.TrimSpace(sides[side]), side) + sideOf(value[end+1:], side)
}

// plain returns a value without variables for what is no browser.
func (s *System) plain(value string) string {
	if hex := PlainColor(value); hex != "" {
		return hex
	}
	value = s.Values.inPixels(withPlainColors(value))
	if worked := replaceCalc(value, func(expression string, _, _ int) (string, bool) { return Evaluate(expression) }); worked != value {
		return worked
	}
	return value
}

// PlainColor returns a color as #3f3cbb, or as #3f3cbb80 if one can see through it. It returns ""
// for what is no color.
func PlainColor(value string) string {
	if value == "transparent" { // which mails know, and #00000000 not
		return value
	}
	if c, ok := ReadColor(value); ok {
		return c.Hex()
	}
	if plain, ok := lightningcss.PlainColor(value); ok {
		if c, ok := culori.Parse(plain); ok {
			return c.Hex()
		}
	}
	return ""
}

// withPlainColors has these in place of the functions in a longer value, such as a shadow.
func withPlainColors(value string) string {
	var b strings.Builder
	from := 0
	for i := 0; i < len(value); {
		_, rest := functionName(value[i:])
		switch {
		case value[i] == '"' || value[i] == '\'':
			i = skipString(value, i)
		case rest == 0:
			i++
		default:
			end := closing(value, i+rest)
			if end == len(value) {
				return value
			}
			if hex := PlainColor(value[i : end+1]); hex != "" {
				b.WriteString(value[from:i] + hex)
				from, i = end+1, end+1
			} else {
				i += rest
			}
		}
	}
	return b.String() + value[from:]
}

// GroupTitle says what the values of a group are, such as "text sizes" for "text".
func GroupTitle(group string) string {
	for _, sp := range spaces {
		if sp.variable == "--"+group {
			return sp.title
		}
	}
	if group == "" {
		return otherVariables
	}
	return strings.ReplaceAll(group, "-", " ")
}

// PartOf returns the one of the [Parts] that a group belongs to.
func PartOf(group string) string {
	for _, sp := range spaces {
		if sp.variable == "--"+group {
			return sp.part
		}
	}
	return "other"
}
