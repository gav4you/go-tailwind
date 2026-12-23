package tailwind4

import (
	"maps"
	"regexp"
	"strings"
)

// Port of compat/plugin-functions.ts, and of what it needs of
// compat/config/resolve-config.ts and compat/apply-config-to-theme.ts: the
// values for `theme(colors.red.500)`, as Tailwind 3 wrote it. A value comes
// from the variables of the stylesheet or from the theme Tailwind 3 had.

// legacyTheme is Tailwind 3's theme, with the values of the stylesheet in it.
type legacyTheme struct {
	theme    *theme
	sections object // those that are already made
}

// legacyObject is an object with values of the stylesheet in it.
type legacyObject struct {
	values  object
	options map[string]themeOptions // of the values that come from the stylesheet
	keys    []string                // of those values, in the order of the stylesheet
}

// resolve returns the CSS for a path. An object stands for its value DEFAULT,
// and a font size for the size alone.
func (l *legacyTheme) resolve(path string) (string, bool) {
	value := l.lookup(path)
	if o, ok := value.(*legacyObject); ok {
		value = o.values["DEFAULT"]
	}
	switch value := value.(type) {
	case string:
		return value, true
	case []any:
		if len(value) == 2 {
			first, ok := value[0].(string)
			return first, ok
		}
		return joinList(value), true
	}
	return "", false
}

func joinList(list []any) string {
	parts := make([]string, len(list))
	for i, part := range list {
		parts[i], _ = part.(string)
	}
	return strings.Join(parts, ", ")
}

// lookup returns a value: a string, a list, a *legacyObject, or nil when there
// is none.
func (l *legacyTheme) lookup(path string) any {
	opacity := ""
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		path, opacity = trim(path[:i]), trim(path[i+1:])
	}
	value := l.lookupKeys(keyPath(path))
	if s, ok := value.(string); ok && opacity != "" {
		return withAlpha(s, opacity)
	}
	return value
}

func (l *legacyTheme) lookupKeys(keys []string) any {
	css, options, extraOptions := l.fromStylesheet(keys)
	config := l.fromConfig(keys)
	if s, ok := config.(string); ok {
		config = strings.Replace(s, "<alpha-value>", "1", 1)
	}

	if value, ok := css.(string); ok {
		if options&themeDefault != 0 && config != nil {
			return config
		}
		return value
	}

	if config, ok := config.(*legacyObject); ok {
		css, ok := css.(*legacyObject)
		if !ok {
			return config
		}
		merged := maps.Clone(config.values)
		for _, key := range css.keys {
			// The older theme wins over `@theme default`
			if config.options[key]&themeDefault != 0 {
				if _, ok := getKeys(merged, strings.Split(key, "-")); ok {
					continue
				}
			}
			merged[unescape(key)] = css.values[key]
		}
		return &legacyObject{values: merged, options: config.options}
	}

	switch css := css.(type) {
	case []any: // a font size, with what belongs to it
		config, ok := config.([]any)
		if !ok {
			return css
		}
		size, extra := css[0], maps.Clone(css[1].(object))
		if options&themeDefault != 0 && len(config) > 0 {
			size = config[0]
		}
		if len(config) > 1 {
			if values, ok := config[1].(object); ok {
				for key := range extra {
					if value := values[key]; extraOptions[key]&themeDefault != 0 && value != nil {
						extra[key] = value
					}
				}
			}
		}
		return []any{size, extra}

	case *legacyObject:
		if value, ok := css.values["DEFAULT"]; ok && len(keys) > 1 {
			return value
		}
		return css
	}
	return config
}

// fromConfig finds a value in Tailwind 3's theme.
func (l *legacyTheme) fromConfig(keys []string) any {
	if len(keys) == 0 {
		return nil
	}
	// Names of sections have no `-`, so the first key is all of the name
	section, ok := l.section(keys[0]).(*legacyObject)
	if !ok {
		return nil
	}
	if len(keys) == 1 {
		return section
	}
	value, _ := getKeys(section.values, keys[1:])
	if o, ok := value.(object); ok {
		return &legacyObject{values: o}
	}
	return value
}

func (l *legacyTheme) section(name string) any {
	if section, ok := l.sections[name]; ok {
		return section
	}
	base, ok := defaultTheme[name]
	if !ok {
		return nil
	}
	section := &legacyObject{values: object{}}
	maps.Copy(section.values, base.values)
	if base.from != "" {
		if from, ok := l.lookup(base.from).(*legacyObject); ok {
			maps.Copy(section.values, from.values)
			section.options = from.options
		}
	}
	switch name {
	case "transitionDuration", "transitionTimingFunction":
		section.values["DEFAULT"] = nil
		if value, ok := l.theme.get("--default-" + kebabCase(name)); ok {
			section.values["DEFAULT"] = value
		}
	}
	if l.sections == nil {
		l.sections = object{}
	}
	l.sections[name] = section
	return section
}

// getKeys follows keys into a value. A key that does not exist is taken
// together with the next one: `red.500` also finds `red-500`.
func getKeys(value any, keys []string) (any, bool) {
	key := ""
	for i, next := range keys {
		key += next
		var ok bool
		var inner any
		switch value := value.(type) {
		case object:
			inner, ok = value[key]
		case []any:
			if n := toNumber(key); isPositiveInteger(key) && n < float64(len(value)) {
				inner, ok = value[int(n)], true
			}
		}
		if ok {
			value, key = inner, ""
		} else if i == len(keys)-1 {
			return nil, false
		} else {
			key += "-"
		}
	}
	return value, true
}

// fromStylesheet finds a value in the variables of the stylesheet: a string, a
// list of a string and an object for `--text-xs` with its
// `--text-xs--line-height`, or an object for a namespace.
func (l *legacyTheme) fromStylesheet(keys []string) (value any, options themeOptions, extra map[string]themeOptions) {
	if len(keys) == 1 && strings.HasPrefix(keys[0], "--") {
		if value, ok := l.theme.get(keys[0]); ok {
			return value, l.theme.options(keys[0]), nil
		}
		return nil, 0, nil
	}
	name, ok := variableName(keys)
	if !ok {
		return nil, 0, nil
	}
	name = "--" + name
	variables := l.theme.namespace(name)
	if variables.len() == 0 {
		return nil, 0, nil
	}

	found := &legacyObject{values: object{}, options: map[string]themeOptions{}}
	var nested orderedMap[string, object]
	nestedOptions := map[string]map[string]themeOptions{}
	for key, value := range variables.all() {
		if main, inner, ok := strings.Cut(key, "--"); ok {
			if !nested.has(main) {
				nested.set(main, object{})
				nestedOptions[main] = map[string]themeOptions{}
			}
			values, _ := nested.get(main)
			inner = camelCase(inner)
			values[inner] = value
			nestedOptions[main][inner] = l.theme.options(name + key)
			continue
		}
		variable := name
		if key != "" {
			variable += "-" + key
		} else {
			key = "DEFAULT"
		}
		found.values[key] = value
		found.options[key] = l.theme.options(variable)
		found.keys = append(found.keys, key)
	}
	for key, values := range nested.all() {
		options := nestedOptions[key]
		if key == "" {
			key = "DEFAULT"
		}
		value, ok := found.values[key].(string)
		if !ok {
			continue
		}
		found.values[key] = []any{value, values}
		found.options[key] = 0
		if key == "DEFAULT" {
			extra = options
		}
	}

	// One value is not an object, unless the path is that of a whole namespace
	value, ok = found.values["DEFAULT"]
	if keys[len(keys)-1] == "DEFAULT" || ok && len(keys) > 1 && len(found.values) == 1 {
		options = found.options["DEFAULT"]
		if extra != nil {
			options = l.theme.options(name)
		}
		return value, options, extra
	}
	return found, 0, nil
}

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
func variableName(keys []string) (string, bool) {
	if len(keys) > 1 && keys[1] == "DEFAULT" {
		switch keys[0] {
		case "borderWidth", "outlineWidth", "ringColor", "ringWidth", "transitionDuration", "transitionTimingFunction":
			return "default-" + kebabCase(keys[0]), true
		}
	}
	if len(keys) == 0 || keys[0] == "container" {
		return "", false
	}

	parts := make([]string, 0, len(keys))
	for i, key := range keys {
		if !isThemeKey(key) {
			return "", false
		}
		last := i == len(keys)-1
		if prefix, ok := variablePrefixes[key]; ok && i == 0 {
			key = prefix
		}
		switch {
		case key == "1" && !last:
			key = "" // `fontSize.xs[1].lineHeight` is `--text-xs--line-height`
		case key == "DEFAULT" && last:
			continue
		}
		key = strings.ReplaceAll(key, ".", "_")
		if i == 0 || strings.HasPrefix(key, "-") || key == "lineHeight" {
			key = kebabCase(key)
		}
		parts = append(parts, key)
	}
	return strings.Join(parts, "-"), true
}

func isThemeKey(key string) bool {
	for i := 0; i < len(key); i++ {
		if c := key[i]; c >= 0x80 || !isIdentByte(c) && c != '%' && c != '/' && c != '.' {
			return false
		}
	}
	return key != ""
}

var camelHump = regexp.MustCompile(`([a-z])([A-Z])`)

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
