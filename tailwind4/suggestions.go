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
// With a `±` in front, there are also classes with a minus in front. After a `/` are the
// modifiers that the classes take: the values on another line, as in `current/opacities`,
// or names in the theme. The last lines have the utilities that Tailwind does not suggest
// any more, and all those with a value in the order in which it defines them.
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

// functionalOrder has the places of Tailwind's own utilities with a value in their order.
var functionalOrder = sync.OnceValue(func() map[string]int {
	order := map[string]int{}
	for i, name := range suggestions()["order-of-utilities"] {
		order[name] = i
	}
	return order
})

// suggestion is a value to offer for a utility.
type suggestion struct {
	value     string   // "" when the name of the utility is a class by itself
	negative  bool     // `-z-10` is one too
	modifiers []string // that it takes, such as `50` for a color
}

func (s suggestion) class(utility string) string {
	if s.value == "" {
		return utility
	}
	return utility + "-" + s.value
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
	valuesOf := map[string][]string{} // for modifiers
	for _, word := range suggestions()[name] {
		word, modifier := cutModifier(word)
		word, negative := strings.CutPrefix(word, "±")
		if _, ok := valuesOf[modifier]; !ok {
			valuesOf[modifier] = u.modifiers(modifier)
		}
		values := []string{word}
		if namespace, ok := strings.CutSuffix(word, "-*"); ok {
			values = u.theme.names(namespace)
		} else if word == "spacing" && u.corrected && strings.HasPrefix(name, "mask-conic-") {
			continue // #20859
		} else if word == "fractions" || word == "spacing" && u.hasSpacing() {
			values = suggestions()[word]
		} else if word == "DEFAULT" || u.theme.values.has(word) {
			values = []string{""}
		} else if word == "spacing" || strings.HasPrefix(word, "--") {
			continue // not in the theme
		}
		for _, value := range values {
			all = append(all, suggestion{value, negative, valuesOf[modifier]})
		}
	}
	for _, values := range u.suggestions[name] {
		all = append(all, values()...)
	}
	return all
}

// cutModifier cuts the name of the modifiers off a word, which is not the end of a
// fraction.
func cutModifier(word string) (value, modifier string) {
	if i := strings.LastIndexByte(word, '/'); i >= 0 && !isDigit(word[i+1]) {
		return word[:i], word[i+1:]
	}
	return word, ""
}

// modifiers returns the ones that a name stands for.
func (u *utilities) modifiers(name string) []string {
	var all []string
	for _, word := range append(suggestions()[name], name) {
		if namespace, ok := strings.CutSuffix(word, "-*"); ok {
			all = append(all, u.theme.names(namespace)...)
		} else if word != name {
			all = append(all, word)
		}
	}
	return all
}

var decimalName = lazyregexp.New(`(\d+)_(\d+)`)

// names returns the names in a namespace, as they are in class names. Port of
// keysInNamespaces in theme.ts.
func (t *theme) names(namespace string) []string {
	names := t.keys(namespace)
	for i := range names {
		names[i] = decimalName.ReplaceAllString(names[i], "$1.$2")
	}
	return names
}

// keys are the names in a namespace as the variables have them. It is keysInNamespaces.
func (t *theme) keys(namespace string) (names []string) {
	for key := range t.values.all() {
		name, ok := strings.CutPrefix(key, namespace+"-")
		if ok && !strings.Contains(key[2:], "--") && !isIgnoredThemeKey(key, namespace) {
			names = append(names, name)
		}
	}
	return names
}

// options are what a `@utility` lists for its value or its modifier.
type options struct {
	names, namespaces []string
	numbers, integers bool // as multiples of `--spacing`
}

func (o *options) add(arg *valueNode, isSpacing bool) {
	option := arg.value
	if arg.kind != wordValue || option == "" {
		return
	}
	first, last := option[0], option[len(option)-1]
	switch {
	case (first == '\'' || first == '"') && first == last:
		o.names = append(o.names, slice(option, 1, len(option)-1))
	case strings.HasPrefix(option, "--"):
		namespace, _, _ := strings.Cut(option, "-*")
		o.namespaces = append(o.namespaces, namespace)
	case isSpacing:
		o.numbers = o.numbers || option == "number"
		o.integers = o.integers || option == "integer"
	}
}

func (o *options) values(t *theme) []string {
	all := slices.Clone(o.names)
	for _, number := range suggestions()["spacing"] {
		if o.numbers || o.integers && isPositiveInteger(number) {
			all = append(all, number)
		}
	}
	for _, namespace := range o.namespaces {
		all = append(all, t.names(namespace)...)
	}
	return all
}

// suggestValues offers for a `@utility` with a value the names that it lists,
// those that it takes from the theme, and multiples of `--spacing`.
func (u *utilities) suggestValues(name string, utility *node) {
	var values, modifiers options
	walk(&utility.nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != declarationNode || !strings.Contains(n.value, "--value(") && !strings.Contains(n.value, "--modifier(") {
			return nodeAction{}
		}
		ast := u.theme.fixes.parseValue(n.value)
		walk(&ast, func(fn *valueNode, at *visit[*valueNode]) valueAction {
			o := &values
			if fn.isFunction("--modifier") {
				o = &modifiers
			} else if !fn.isFunction("--value") {
				return valueAction{}
			}
			isSpacing := slices.ContainsFunc(at.path(), func(n *valueNode) bool { return n.isFunction("--spacing") })
			for _, arg := range fn.nodes {
				o.add(arg, isSpacing)
			}
			return valueAction{}
		}, nil)
		return nodeAction{}
	}, nil)

	u.suggest(name, func() []suggestion {
		var all []suggestion
		modifiers := modifiers.values(u.theme)
		for _, value := range values.values(u.theme) {
			all = append(all, suggestion{value: value, modifiers: modifiers})
		}
		return all
	})
}
