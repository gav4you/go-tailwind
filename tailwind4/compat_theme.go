package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of compat/plugin-functions.ts and compat/apply-config-to-theme.ts: the
// function theme() for paths such as `colors.red.500`, and the variables that
// the theme of a config becomes.

// cssValues is the property in which theme() says which of the values come from
// the stylesheet, with the options that they have there.
const cssValues = "__CSS_VALUES__"

// themeFunction is the function theme() of configs and plugins. A value comes
// from the variables of the stylesheet or from the configs.
type themeFunction struct {
	theme  *theme
	config *mergedTheme
	call   func(section any) any // for sections that are functions; may be nil
}

// get returns the value for a path, or def when there is none.
func (f *themeFunction) get(path string, def any) any {
	var value any
	if f.theme.corrected { // `width.1/2` has a slash in its name: #20604
		value = f.lookup(keyPath(path))
	}
	if isNullish(value) {
		opacity := ""
		if i := strings.LastIndexByte(path, '/'); i >= 0 {
			path, opacity = trim(path[:i]), trim(path[i+1:])
		}
		value = f.lookup(keyPath(path))
		if s, ok := value.(string); ok && opacity != "" {
			value = f.theme.withAlpha(s, opacity)
		}
	}
	if isNullish(value) {
		return def
	}
	return value
}

func (f *themeFunction) lookup(keys []string) any {
	css, options := f.theme.lookup(keys)
	config, _ := getPath(f.config, keys)
	if f.call != nil {
		config = f.call(config)
	}
	config = orNil(config)
	if s, ok := config.(string); ok {
		config = strings.Replace(s, "<alpha-value>", "1", 1)
	}

	if _, ok := css.(string); ok {
		if isDefault(options) && config != nil {
			return config
		}
		return css
	}

	if config, ok := config.(*tailwind.Obj); ok {
		f.theme.budget.spend(objectSize(entries(css), config.Len()))
		return mergeCSSValues(css, config)
	}

	switch value := css.(type) {
	case []any: // a value and what belongs to it, as of a font size
		options, hasOptions := options.([]any)
		config, ok := config.([]any)
		if !ok || !hasOptions {
			return css
		}
		base, extra := value[0], value[1].(*tailwind.Obj)
		if isDefault(options[0]) && len(config) > 0 && !isNullish(config[0]) {
			base = config[0]
		}
		if len(config) > 1 {
			for key := range extra.All() {
				option, _ := own(options[1], key)
				if value, _ := own(config[1], key); isDefault(option) && !isNullish(value) {
					extra.Set(key, value)
				}
			}
		}
		return []any{base, extra}

	case *tailwind.Obj:
		// With both `--color-foo` and `--color-foo-bar`, `colors.foo` is the
		// first one, not an object
		if value, ok := value.Get("DEFAULT"); ok && len(keys) > 1 {
			return value
		}
		return css
	}
	return config
}

func isDefault(options any) bool {
	n, _ := number(options)
	return themeOptions(n)&themeDefault != 0
}

// mergeCSSValues adds the values of the stylesheet to those of a config.
func mergeCSSValues(css any, config *tailwind.Obj) *tailwind.Obj {
	merged := config.Clone()
	options, hasOptions := config.Get(cssValues)

	if css == nil && hasOptions {
		values := tailwind.NewObj()
		for key := range entries(options) {
			value, _ := config.Get(key)
			values.Set(key, value)
		}
		css = values
		merged = tailwind.NewObj()
		for key, value := range config.All() {
			if !values.Has(key) {
				merged.Set(key, value)
			}
		}
	}
	for key, value := range entries(css) {
		if key == cssValues {
			continue
		}
		// The config wins over `@theme default`
		if option, _ := own(options, key); isDefault(option) {
			if value, _ := getPath(merged, strings.Split(key, "-")); value != nil {
				continue
			}
		}
		merged.Set(unescape(key), value)
	}
	return merged
}

// lookup finds a value in the variables of the theme: a string, a list of a
// string and an object for `--text-xs` with its `--text-xs--line-height`, or an
// object for a namespace. The options have the same shape.
func (t *theme) lookup(keys []string) (value, options any) {
	if len(keys) == 1 && strings.HasPrefix(keys[0], "--") {
		if value, ok := t.get(keys[0]); ok {
			return value, float64(t.options(keys[0]))
		}
		return nil, 0.0
	}

	name, ok := t.variableName(keys)
	if !ok {
		name = "null"
	}
	name = "--" + name
	variables := t.namespace(name)
	t.budget.spend(int64(t.values.len()/4) + objectSize(variables, 0))
	n := 0
	for range variables {
		n++
	}
	if n == 0 {
		return nil, 0.0
	}

	type nestedValues struct{ values, options *tailwind.Obj }
	nested := orderedMap[string, nestedValues]{}
	values, allOptions := tailwind.SizedObj(n+1), tailwind.SizedObj(n)
	for key, value := range variables {
		if main, inner, ok := strings.Cut(key, "--"); ok {
			n, ok := nested.get(main)
			if !ok {
				n = nestedValues{tailwind.NewObj(), tailwind.NewObj()}
				nested.set(main, n)
			}
			inner = camelCase(inner)
			n.values.Set(inner, value)
			n.options.Set(inner, float64(t.options(name+key)))
			continue
		}
		variable := name
		switch key {
		case itself:
			key = "DEFAULT"
		case "": // Tailwind takes the options of `--color` for `--color-` too
		default:
			variable += "-" + key
		}
		values.Set(key, value)
		allOptions.Set(key, float64(t.options(variable)))
	}
	for key, n := range nested.all() {
		if key == "" {
			key = "DEFAULT"
		}
		if value, _ := values.Get(key); value != nil {
			if _, ok := value.(string); ok {
				values.Set(key, []any{value, n.values})
				allOptions.Set(key, []any{float64(t.options(name)), n.options})
			}
		}
	}

	// One value is not an object, unless the path is that of a whole namespace
	value, ok = values.Get("DEFAULT")
	if keys[len(keys)-1] == "DEFAULT" || ok && len(keys) > 1 && values.Len() == 1 {
		if options, ok = allOptions.Get("DEFAULT"); !ok {
			options = 0.0
		}
		return value, options
	}
	values.Set(cssValues, allOptions)
	return values, allOptions
}

// resolve returns the CSS for `theme(…)` in a stylesheet. An object stands for
// its value DEFAULT, and a font size for the size alone.
func (f *themeFunction) resolve(path string) (string, bool) {
	value := f.get(path, nil)
	if o, ok := value.(*tailwind.Obj); ok {
		value, _ = o.Get("DEFAULT")
	}
	if list, ok := value.([]any); ok {
		if len(list) != 2 {
			return joinValues(list, ", "), true
		}
		value = list[0]
	}
	s, ok := value.(string)
	return s, ok
}

// ---- from paths to variables ----

// variablePrefixes are the namespaces that have another name than the section
// of Tailwind 3's theme.
var variablePrefixes = map[string]string{
	"animation":                "animate",
	"aspectRatio":              "aspect",
	"borderRadius":             "radius",
	"boxShadow":                "shadow",
	"colors":                   "color",
	"containers":               "container",
	"fontFamily":               "font",
	"fontSize":                 "text",
	"letterSpacing":            "tracking",
	"lineHeight":               "leading",
	"maxWidth":                 "container",
	"screens":                  "breakpoint",
	"transitionTimingFunction": "ease",
}

// variableName is keyPathToCssProperty: the variable for a path, without its
// `--`. Not every path can have one.
func (f fixes) variableName(keys []string) (string, bool) {
	names := f.variableNames(keys)
	if len(names) == 0 {
		return "", false
	}
	return names[0], true
}

// variableNames is keyPathsToCssProperty. A `1` in a path is what belongs to a font size, as
// in `fontSize.xs[1].lineHeight`, or a name, as in `colors.gray.1.light`. That can't be
// told, so with the corrections there can be a variable for both: #19254.
func (f fixes) variableNames(keys []string) []string {
	if len(keys) > 1 && keys[1] == "DEFAULT" {
		switch keys[0] {
		case "borderWidth", "outlineWidth", "ringColor", "ringWidth", "transitionDuration", "transitionTimingFunction":
			return []string{"default-" + kebabCase(keys[0])}
		}
	}
	if len(keys) == 0 || keys[0] == "container" ||
		slices.ContainsFunc(keys, func(key string) bool { return !isThemeKey(key) }) {
		return nil
	}

	last := len(keys) - 1
	if !f.corrected {
		return []string{joinKeys(keys, func(i int) bool { return keys[i] == "1" && i < last })}
	}
	names := []string{joinKeys(keys, func(int) bool { return false })}
	one := last
	for one >= 0 && keys[one] != "1" {
		one--
	}
	if one >= 0 && one < last && keys[last] != "DEFAULT" {
		names = []string{joinKeys(keys, func(i int) bool { return i == one }), names[0]}
	}
	return names
}

// joinKeys makes the name of a variable. isTuple says which keys only stand for the second
// value of a list: `fontSize.xs[1].lineHeight` is `--text-xs--line-height`.
func joinKeys(keys []string, isTuple func(i int) bool) string {
	parts := make([]string, 0, len(keys))
	for i, key := range keys {
		last := i == len(keys)-1
		if prefix, ok := variablePrefixes[key]; ok && i == 0 {
			key = prefix
		}
		switch {
		case isTuple(i):
			key = ""
		case key == "DEFAULT" && last:
			continue
		}
		key = strings.ReplaceAll(key, ".", "_")
		if i == 0 || strings.HasPrefix(key, "-") || key == "lineHeight" {
			key = kebabCase(key)
		}
		parts = append(parts, key)
	}
	return strings.Join(parts, "-")
}

func isThemeKey(key string) bool {
	for i := 0; i < len(key); i++ {
		if c := key[i]; c >= 0x80 || !isIdentByte(c) && c != '%' && c != '/' && c != '.' {
			return false
		}
	}
	return key != ""
}

var camelHump = lazyregexp.New(`([a-z])([A-Z])`)

func kebabCase(name string) string {
	return camelHump.ReplaceAllStringFunc(name, func(hump string) string {
		return hump[:1] + "-" + strings.ToLower(hump[1:])
	})
}

func camelCase(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] == '-' && i+1 < len(name) && isLower(name[i+1]) {
			i++
			b.WriteByte(name[i] - 'a' + 'A')
		} else {
			b.WriteByte(name[i])
		}
	}
	return b.String()
}

// keyPath splits a path into its keys: `a[b.c].d` is a, b.c and d. Port of
// utils/to-key-path.ts.
func keyPath(path string) []string {
	var keys []string
	for _, part := range segment(path, '.') {
		if strings.IndexByte(part, '[') < 0 {
			keys = append(keys, part)
			continue
		}
		for {
			open := strings.IndexByte(part, '[')
			if open < 0 {
				break
			}
			end := strings.IndexByte(part[open:], ']')
			if end < 0 {
				break
			}
			if open > 0 {
				keys = append(keys, part[:open])
			}
			keys = append(keys, part[open+1:open+end])
			part = part[open+end+1:]
		}
		if part != "" {
			keys = append(keys, part)
		}
	}
	return keys
}

// ---- from a config to variables ----

// applyConfig adds the theme of a config to the variables. They are not written
// to the CSS: a utility gets the value itself.
func (t *theme) applyConfig(config *mergedTheme) {
	for _, section := range config.replaced {
		for _, name := range t.variableNames([]string{section}) {
			if name != "" {
				t.clearNamespace("--"+name, themeDefault)
			}
		}
	}

	eachThemeValue(config.object(), nil, func(keys []string, value any) {
		n, isNumber := number(value)
		s, isString := value.(string)
		if !isNumber && !isString {
			return
		}
		if isNumber {
			s = numberString(n)
		} else {
			s = strings.ReplaceAll(s, "<alpha-value>", "1")
			n = parseFloatPrefix(s)
		}
		// Opacities are percentages in Tailwind 4
		if keys[0] == "opacity" && n >= 0 && n <= 1 {
			s = numberString(n*100) + "%"
		}
		for _, name := range t.variableNames(keys) {
			if name != "" {
				t.add("--"+name, t.wideKeyword(s), themeInline|themeReference|themeDefault, nil)
			}
		}
	})

	fonts, ok := config.section("fontFamily")
	if !ok {
		return
	}
	for _, font := range []struct{ section, key, variable string }{
		{"sans", "--font-sans", "--default-font"},
		{"mono", "--font-mono", "--default-mono-font"},
	} {
		value, _ := own(fonts, font.section)
		family, extra := value, any(nil)
		if list, ok := value.([]any); ok {
			family = joinValues(list, ", ")
			if len(list) == 2 {
				switch list[1].(type) {
				case *tailwind.Obj, []any:
					family, extra = list[0], list[1]
				}
			}
		}
		if family, ok := family.(string); ok && family != "" && t.options(font.key)&themeDefault != 0 {
			const options = themeInline | themeDefault
			setting := func(key string) string {
				if s, _ := own(extra, key); !isNullish(s) {
					return t.wideKeyword(jsString(s))
				}
				return "normal"
			}
			t.add(font.variable+"-family", t.wideKeyword(family), options, nil)
			t.add(font.variable+"-feature-settings", setting("fontFeatureSettings"), options, nil)
			t.add(font.variable+"-variation-settings", setting("fontVariationSettings"), options, nil)
		}
	}
}

// eachThemeValue is themeableValues: it calls add for every value in a theme
// that can be a variable.
func eachThemeValue(v any, keys []string, add func(keys []string, value any)) {
	for key, value := range ownEntries(v) {
		if isNullish(value) {
			continue
		}
		keys := append(slices.Clip(keys), key)
		list, isList := value.([]any)
		isString := func(v any) bool { _, ok := v.(string); return ok }
		isPrimitive := func(v any) bool { _, ok := number(v); return ok || isString(v) }
		switch {
		case isPrimitive(value):
			add(keys, value)

		case isList && len(list) == 2 && isPrimitive(list[0]) && isFlat(list[1], isPrimitive):
			add(keys, list[0])
			for key, value := range ownEntries(list[1]) {
				add(append(slices.Clip(keys), "-"+key), value)
			}

		case isList && !slices.ContainsFunc(list, func(v any) bool { return !isString(v) }):
			if keys[0] != "fontSize" {
				add(keys, joinValues(list, ", "))
				break
			}
			if len(list) > 0 {
				add(keys, list[0])
			}
			if len(list) >= 2 {
				add(append(slices.Clip(keys), "-line-height"), list[1])
			}

		default:
			eachThemeValue(value, keys, add)
		}
	}
}

// isFlat reports whether a value is an object or a list with only such values.
func isFlat(v any, is func(any) bool) bool {
	switch v.(type) {
	case *tailwind.Obj, []any:
	default:
		return false
	}
	for _, value := range ownEntries(v) {
		if !is(value) {
			return false
		}
	}
	return true
}
