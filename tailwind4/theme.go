package tailwind4

import (
	"iter"
	"slices"
	"strings"
)

// Port of theme.ts: the variables that `@theme` defines.

type themeOptions uint8

const (
	themeInline    themeOptions = 1 << iota // write the value, not `var(--…)`
	themeReference                          // do not write the variable
	themeDefault                            // may be overridden by any other
	themeStatic                             // write the variable also when it is not used
	themeUsed                               // the variable is used
)

type themeValue struct {
	value   string
	options themeOptions
	src     *Place
}

type theme struct {
	prefix    string
	values    orderedMap[string, *themeValue]
	keyframes []*node
	budget    *budget
	fixes

	// keepsVariables is set while class names are compared: the utilities then have the
	// variables of `@theme inline` too, not their values.
	keepsVariables bool

	variants []*themeVariant // see theme_variants.go
	written  map[string]bool // the variables that a utility had the value of, not the name; nil when nobody asks
}

// ignoredThemeKeys are namespaces that start like another one but are not part
// of it: `--font-weight-bold` is not the font `weight-bold`.
var ignoredThemeKeys = map[string][]string{
	"--font":  {"--font-weight", "--font-size"},
	"--inset": {"--inset-shadow", "--inset-ring"},
	"--text": {
		"--text-color",
		"--text-decoration-color",
		"--text-decoration-thickness",
		"--text-indent",
		"--text-shadow",
		"--text-underline-offset",
	},
	"--grid-column": {"--grid-column-start", "--grid-column-end"},
	"--grid-row":    {"--grid-row-start", "--grid-row-end"},
}

func isIgnoredThemeKey(key, namespace string) bool {
	return slices.ContainsFunc(ignoredThemeKeys[namespace], func(ignored string) bool {
		return key == ignored || strings.HasPrefix(key, ignored) && key[len(ignored)] == '-'
	})
}

// add sets a variable. src is where the stylesheet has it, nil for one from a
// config.
func (t *theme) add(key, value string, options themeOptions, src *Place) {
	if strings.HasSuffix(key, "-*") {
		if value != "initial" {
			throw("Invalid theme value `%s` for namespace `%s`", value, key)
		}
		if key == "--*" {
			t.values.clear()
		} else {
			t.clearNamespace(strings.TrimSuffix(key, "-*"), 0)
		}
	}

	if options&themeDefault != 0 {
		if existing, ok := t.values.get(key); ok && existing.options&themeDefault == 0 {
			return
		}
	}

	if value == "initial" {
		t.values.delete(key)
	} else {
		t.values.set(key, &themeValue{value, options, src})
	}
}

func (t *theme) get(keys ...string) (string, bool) {
	for _, key := range keys {
		if v, ok := t.values.get(key); ok {
			return t.write(key, v), true
		}
	}
	return "", false
}

// write returns the value of a variable for one who writes it down.
func (t *theme) write(key string, v *themeValue) string {
	if t.written != nil {
		t.written[key] = true
	}
	return v.value
}

// clone returns a copy that later changes do not reach.
func (t *theme) clone() *theme {
	c := &theme{prefix: t.prefix, budget: t.budget, fixes: t.fixes}
	for key, v := range t.values.all() {
		c.values.set(key, &themeValue{v.value, v.options, v.src})
	}
	return c
}

func (t *theme) options(key string) themeOptions {
	if v, ok := t.values.get(unescape(t.unprefixKey(key))); ok {
		return v.options
	}
	return 0
}

func (t *theme) prefixKey(key string) string {
	if t.prefix == "" {
		return key
	}
	return "--" + t.prefix + "-" + slice(key, 2, len(key))
}

func (t *theme) unprefixKey(key string) string {
	if t.prefix == "" {
		return key
	}
	return "--" + slice(key, 3+len(t.prefix), len(key))
}

// clearNamespace deletes the variables of a namespace that have the options.
func (t *theme) clearNamespace(namespace string, options themeOptions) {
	for _, key := range t.values.keys() {
		if strings.HasPrefix(key, namespace) && t.options(key)&options == options && !slices.ContainsFunc(
			ignoredThemeKeys[namespace], func(ignored string) bool { return strings.HasPrefix(key, ignored) }) {
			t.values.delete(key)
		}
	}
}

// findValue finds a value in the first of the namespaces that has it: the key
// and the value, nil when none has.
func (t *theme) findValue(name string, namespaces []string) (string, *themeValue) {
	for _, namespace := range namespaces {
		key := namespace + "-" + name
		v, ok := t.values.get(key)
		if !ok {
			// `2.5` may be registered as `--spacing-2_5`
			if strings.IndexByte(name, '.') < 0 {
				continue
			}
			key = namespace + "-" + strings.ReplaceAll(name, ".", "_")
			if v, ok = t.values.get(key); !ok {
				continue
			}
		}
		if !isIgnoredThemeKey(key, namespace) {
			return key, v
		}
	}
	return "", nil
}

// findKey finds the first of the keys that the theme has.
func (t *theme) findKey(keys []string) (string, *themeValue) {
	for _, key := range keys {
		if v, ok := t.values.get(key); ok && !isIgnoredThemeKey(key, key) {
			return key, v
		}
	}
	return "", nil
}

func (t *theme) variable(key string, v *themeValue) string {
	// The variables of a `@reference` are not written, so they may not exist
	// in the browser: their value is the fallback.
	if v.options&themeReference != 0 && v.value != "" {
		return "var(" + escape(t.prefixKey(key)) + ", " + v.value + ")"
	}
	return "var(" + escape(t.prefixKey(key)) + ")"
}

// markUsed notes that a variable is used. It reports whether that is new.
func (t *theme) markUsed(key string) bool {
	v := t.used(key)
	if v == nil || v.options&themeUsed != 0 {
		return false
	}
	v.options |= themeUsed
	return true
}

// used returns the value of a variable that is used, or nil when it isn't one of the theme.
func (t *theme) used(key string) *themeValue {
	v, _ := t.values.get(unescape(t.unprefixKey(key)))
	return v
}

func (t *theme) print(key string, v *themeValue, options themeOptions) (string, bool) {
	if v == nil {
		return "", false
	}
	if !t.keepsVariables {
		options |= v.options
	}
	switch {
	case options&themeInline != 0:
		return t.write(key, v), true
	}
	return t.variable(key, v), true
}

// resolve returns the CSS for a name in one of the namespaces: `red-500` in
// `--color` is `var(--color-red-500)`.
func (t *theme) resolve(name string, namespaces ...string) (string, bool) {
	key, v := t.findValue(name, namespaces)
	return t.print(key, v, 0)
}

// resolveKey returns the CSS for the first of the keys that the theme has.
func (t *theme) resolveKey(options themeOptions, keys ...string) (string, bool) {
	key, v := t.findKey(keys)
	return t.print(key, v, options)
}

// resolveValue is resolve, but always returns the value itself.
func (t *theme) resolveValue(name string, namespaces ...string) (string, bool) {
	if key, v := t.findValue(name, namespaces); v != nil {
		return t.write(key, v), true
	}
	return "", false
}

// resolveKeyValue is resolveKey, but always returns the value itself.
func (t *theme) resolveKeyValue(keys ...string) (string, bool) {
	if key, v := t.findKey(keys); v != nil {
		return t.write(key, v), true
	}
	return "", false
}

// resolveWith is resolve that also returns values that belong to the one it
// finds, such as `--text-sm--line-height`, by their nested key.
func (t *theme) resolveWith(name string, namespaces []string, nested ...string) (string, map[string]string, bool) {
	key, v := t.findValue(name, namespaces)
	if v == nil {
		return "", nil, false
	}
	extra := map[string]string{}
	for _, name := range nested {
		if n, ok := t.values.get(key + name); ok {
			extra[name], _ = t.print(key+name, n, 0)
		}
	}
	value, _ := t.print(key, v, 0)
	return value, extra, true
}

// itself is the name that namespace gives the value of the namespace itself. An
// empty name is that of a variable such as `--color-`, which the color 1.DEFAULT of
// a config becomes.
const itself = "\x00"

// namespace visits the names and values of a namespace, as they are in the
// theme, which must not change meanwhile.
func (t *theme) namespace(namespace string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for key, v := range t.values.all() {
			name, ok := strings.CutPrefix(key, namespace)
			switch {
			case !ok || name != "" && name[0] != '-':
				continue
			case name == "":
				name = itself
			case !strings.HasPrefix(name, "--"): // as in `--text-sm--line-height`
				name = name[1:]
			}
			if !yield(name, v.value) {
				return
			}
		}
	}
}

func (t *theme) addKeyframes(n *node) {
	if !slices.Contains(t.keyframes, n) {
		t.keyframes = append(t.keyframes, n)
	}
}

func (t *theme) removeKeyframes(name string) {
	name = keyframesName(name)
	t.keyframes = slices.DeleteFunc(t.keyframes, func(n *node) bool { return keyframesName(n.params) == name })
}
