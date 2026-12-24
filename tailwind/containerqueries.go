package tailwind

// Port of @tailwindcss/container-queries 0.1.1 (MIT, Tailwind Labs, Inc.).
// Tailwind 4 has this built in.

import (
	"cmp"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

func containerQueriesPlugin(options *Obj) (*PluginDef, error) {
	d, err := handlerOnly(containerQueries)(options)
	if err != nil {
		return nil, err
	}
	d.Config = NewObj("theme", NewObj("containers", NewObj(
		"xs", "20rem", "sm", "24rem", "md", "28rem", "lg", "32rem", "xl", "36rem", "2xl", "42rem",
		"3xl", "48rem", "4xl", "56rem", "5xl", "64rem", "6xl", "72rem", "7xl", "80rem",
	)))
	return d, nil
}

// containerSizeRe matches a size with a unit.
var containerSizeRe = lazyregexp.New(`^(\d+\.\d+|\d+|\.\d+)\D+`)

func containerQueries(api *PluginAPI) {
	api.MatchUtilities([]NamedUtility{{Name: "@container", Fn: func(value, name any) []*Obj {
		return []*Obj{NewObj("container-type", value, "container-name", name)}
	}}}, MatchOptions{Values: NewObj("DEFAULT", "inline-size", "normal", "normal"), Modifiers: "any"})

	text := func(v any) string {
		if v == nil {
			return ""
		}
		return jsString(v)
	}
	api.MatchVariant("@", func(value, name any, _ *VariantCtx) (string, []string, bool) {
		size := text(value)
		if !containerSizeRe.MatchString(size) {
			return "", []string{}, false
		}
		return "@container " + text(name) + " (min-width: " + size + ")", nil, false
	}, &VariantOptions{Values: api.ThemeObj("containers"), Sort: func(a, b VariantValue) int {
		// By the number, whatever its unit is
		if order := sortNumbers(jsmath.ParseFloat(text(a.Value)), jsmath.ParseFloat(text(b.Value))); order != 0 {
			return order
		}
		// Queries without a name come last
		nameA, nameB := text(a.Modifier), text(b.Modifier)
		if nameA == "" || nameB == "" {
			return strings.Compare(nameB, nameA)
		}
		return compareEnglish(nameA, nameB)
	}})
}

// compareEnglish is a.localeCompare(b, "en", { numeric: true }) for text in
// ASCII: punctuation comes before numbers, which go by their value, and those
// before letters. Of two texts that differ only in case, the one with the first
// small letter comes first.
func compareEnglish(a, b string) int {
	const punctuation = "_-,;:!?.'\"()[]{}@*/\\&#%`^+<=>|~$"
	digit := func(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }
	next := func(s string) (token, rest string) {
		n := 1
		for digit(s) && digit(s[n:]) {
			n++
		}
		return s[:n], s[n:]
	}
	weight := func(token string) int {
		c := token[0]
		if i := strings.IndexByte(punctuation, c); i >= 0 {
			return i + 1
		} else if c <= ' ' {
			return 0
		}
		return 0x100 + int(c)
	}
	inCase := 0
	for a != "" && b != "" {
		var x, y string
		x, a = next(a)
		y, b = next(b)
		if digit(x) && digit(y) {
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if order := cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y)); order != 0 {
				return order
			}
			continue
		}
		if order := cmp.Compare(weight(strings.ToLower(x)), weight(strings.ToLower(y))); order != 0 {
			return order
		}
		if inCase == 0 {
			inCase = strings.Compare(y, x)
		}
	}
	return cmp.Or(cmp.Compare(len(a), len(b)), inCase)
}
