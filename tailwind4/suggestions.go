package tailwind4

import (
	_ "embed"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of the calls of `suggest` in utilities.ts: the values that editors offer
// for a utility.

// suggestions.txt has a line for each group of Tailwind's own utilities:
//
//	z: ±--z-index-* auto ±0 ±10 ±20 ±30 ±40 ±50
//
// Its words are values, or stand for some:
//
//	--z-index-*    the names in that namespace of the theme
//	fractions      the values on the line `fractions`
//	spacing        the values on the line `spacing`, if the theme has `--spacing`
//	DEFAULT        no value: `border` is a class too
//	--shadow       no value, if the theme has this variable
//
// With a `±` in front, there are also classes with a minus in front. The last
// line has the utilities that Tailwind does not suggest any more.
//
//go:embed suggestions.txt
var suggestionsText string

var suggestions = sync.OnceValue(func() map[string][]string {
	words := map[string][]string{}
	for line := range strings.Lines(suggestionsText) {
		names, values, _ := strings.Cut(line, ":")
		for _, name := range strings.Fields(names) {
			words[name] = strings.Fields(values)
		}
	}
	return words
})

// suggestion is a value to offer for a utility.
type suggestion struct {
	value    string // "" when the name of the utility is a class by itself
	negative bool   // `-z-10` is one too
}

// suggest adds to what is offered for a utility.
func (u *utilities) suggest(name string, values func() []suggestion) {
	if u.suggestions == nil {
		u.suggestions = map[string][]func() []suggestion{}
	}
	u.suggestions[name] = append(u.suggestions[name], values)
}

// suggested returns what is offered for a utility with a value.
func (u *utilities) suggested(name string) []suggestion {
	var all []suggestion
	for _, word := range suggestions()[name] {
		word, negative := strings.CutPrefix(word, "±")
		values := []string{word}
		if namespace, ok := strings.CutSuffix(word, "-*"); ok {
			values = u.theme.names(namespace)
		} else if word == "fractions" || word == "spacing" && u.hasSpacing() {
			values = suggestions()[word]
		} else if word == "DEFAULT" || u.theme.values.has(word) {
			values = []string{""}
		} else if word == "spacing" || strings.HasPrefix(word, "--") {
			continue // not in the theme
		}
		for _, value := range values {
			all = append(all, suggestion{value, negative})
		}
	}
	for _, values := range u.suggestions[name] {
		all = append(all, values()...)
	}
	return all
}

var decimalName = lazyregexp.New(`(\d+)_(\d+)`)

// names returns the names in a namespace, as they are in class names. Port of
// keysInNamespaces in theme.ts.
func (t *theme) names(namespace string) []string {
	var names []string
	for key := range t.values.all() {
		name, ok := strings.CutPrefix(key, namespace+"-")
		if ok && !strings.Contains(key[2:], "--") && !isIgnoredThemeKey(key, namespace) {
			names = append(names, decimalName.ReplaceAllString(name, "$1.$2"))
		}
	}
	return names
}

// suggestValues offers for a `@utility` with a value the names that it lists,
// those that it takes from the theme, and multiples of `--spacing`.
func (u *utilities) suggestValues(name string, utility *node) {
	var names, namespaces []string
	numbers, integers := false, false // as multiples of `--spacing`
	walk(&utility.nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != declarationNode || !strings.Contains(n.value, "--value(") {
			return nodeAction{}
		}
		ast := parseValue(n.value)
		walk(&ast, func(fn *valueNode, at *visit[*valueNode]) valueAction {
			if !fn.isFunction("--value") {
				return valueAction{}
			}
			isSpacing := slices.ContainsFunc(at.path(), func(n *valueNode) bool { return n.isFunction("--spacing") })
			for _, arg := range fn.nodes {
				option := arg.value
				if arg.kind != wordValue || option == "" {
					continue
				}
				first, last := option[0], option[len(option)-1]
				switch {
				case (first == '\'' || first == '"') && first == last:
					names = append(names, slice(option, 1, len(option)-1))
				case strings.HasPrefix(option, "--"):
					namespace, _, _ := strings.Cut(option, "-*")
					namespaces = append(namespaces, namespace)
				case isSpacing:
					numbers = numbers || option == "number"
					integers = integers || option == "integer"
				}
			}
			return valueAction{}
		}, nil)
		return nodeAction{}
	}, nil)

	u.suggest(name, func() []suggestion {
		var all []suggestion
		for _, name := range names {
			all = append(all, suggestion{value: name})
		}
		for _, namespace := range namespaces {
			for _, name := range u.theme.names(namespace) {
				all = append(all, suggestion{value: name})
			}
		}
		for _, number := range suggestions()["spacing"] {
			if numbers || integers && isPositiveInteger(number) {
				all = append(all, suggestion{value: number})
			}
		}
		return all
	})
}
