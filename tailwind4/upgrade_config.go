package tailwind4

import (
	"cmp"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of codemods/config/migrate-js-config.ts of Tailwind's upgrade tool, for the parts of a
// config that need the design system: the theme and `darkMode`. internal/upgrade has the rest.
//
// Each part is in an `@tw-bucket`, which says where in the stylesheet it belongs.

// UpgraderForConfig returns what changes the class names of a project that has nothing but a
// config: its stylesheet has no theme of its own yet. base is the folder of the config. Port
// of prepareConfig (codemods/template/prepare-config.ts).
func UpgraderForConfig(config *tailwind.Obj, base string, from3 bool) (u *Upgrader, err error) {
	defer catch(&err)
	old := ""
	if prefix := resolveConfig(plainDesignSystem().theme, nil, configFile{config: config}).setting("prefix"); truthy(prefix) {
		old = jsString(prefix)
	}
	css := `@import "tailwindcss"`
	if old != "" {
		css += " prefix(" + NewPrefix(old) + ")"
	}
	c, err := Compile(css+`; @config "config";`, Options{Base: base, LoadModule: func(ModuleRequest) (Module, error) {
		return Module{Base: base, Config: config}, nil
	}})
	if err != nil {
		return nil, err
	}
	return c.Upgrader(UpgradeOptions{From3: from3, Prefix: old, Config: config}), nil
}

var prefixLetters = lazyregexp.New(`[a-z]+`)

// NewPrefix returns the prefix for version 4 that is the most like one for version 3: `tw` for
// `tw-`. It can have nothing but small letters.
func NewPrefix(old string) string {
	return cmp.Or(prefixLetters.FindString(strings.ToLower(old)), "tw")
}

// Prefix returns the prefix that the class names have now, such as "tw", or nothing.
func (u *Upgrader) Prefix() string { return u.ds.theme.prefix }

// DarkModeCSS returns the `@custom-variant` for a `darkMode`. It is empty if the config
// doesn't change what `dark:` does.
func DarkModeCSS(mode any) string {
	variant := darkVariant(mode, func(string) {})
	list, ok := variant.([]any)
	if text, isText := variant.(string); isText {
		list, ok = []any{text}, true
	}
	if !ok {
		return ""
	}
	if text := jsString(arguments(list).at(0)); len(list) == 1 && !strings.Contains(text, "{") {
		return "\n@tw-bucket custom-variant {\n@custom-variant dark (" + text + ");\n}\n"
	}
	var b strings.Builder
	for _, variant := range list {
		if text := jsString(variant); strings.Contains(text, "{") {
			b.WriteString(strings.Replace(text, "}", "{ @slot }}", 1) + "\n")
		} else {
			b.WriteString(text + "{ @slot }\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n@tw-bucket custom-variant {\n@custom-variant dark {" + b.String() + "};\n}\n"
}

// ThemeCSS returns the theme of the config as CSS: an `@utility container`, an `@theme`, and
// a `@custom-variant` for each value in `aria`, `data` and `supports`. It has nothing from
// the presets and the plugins of the config.
func (u *Upgrader) ThemeCSS() (css string, err error) {
	defer catch(&err)
	config := u.options.Config.Clone()
	config.Delete("presets")
	config.Set("plugins", []any{})
	theme := resolveConfig(u.ds.theme, nil, configFile{config: config}).theme
	sections := theme.object()
	isReset := map[string]bool{} // the sections that replace Tailwind's own, and whether it says so
	for _, key := range theme.replaced {
		isReset[key] = false
	}
	if _, ok := isReset["spacing"]; !ok {
		u.dropPlainSpacing(sections)
	}

	var b strings.Builder
	take := func(name string) (any, bool) {
		section, ok := sections.Get(name)
		sections.Delete(name)
		return section, ok
	}
	keyframes := ""
	if section, ok := take("keyframes"); ok {
		var rules []*node
		for name, steps := range entries(section) {
			rules = append(rules, atRule("@keyframes", name, cssInJS(u.ds.budget, steps)...))
		}
		keyframes = trim(toCSS(rules)) + "\n"
	}
	if section, ok := take("container"); ok {
		if nodes := u.ds.containerNodes(section); len(nodes) > 0 {
			b.WriteString("\n@tw-bucket theme {\n" + toCSS([]*node{atRule("@utility", "container", nodes...)}) + "}\n")
		}
	}
	type customVariant struct{ kind, name, rule string }
	var variants []customVariant
	for _, kind := range []string{"aria", "data", "supports"} {
		section, _ := take(kind)
		for key, value := range entries(section) {
			switch value := jsString(value); {
			case kind == "supports" && !isPropertyWithVariable(key, value):
				variants = append(variants, customVariant{kind, key, "{@supports(" + value + "){@slot;}}"})
			case kind == "aria" && value != key+"=true" && value != key+`="true"` && value != key+"='true'",
				kind == "data" && value != key:
				variants = append(variants, customVariant{kind, key, "(&[" + kind + "-" + value + "]);"})
			}
		}
	}

	var lines []string
	before := ""
	eachThemeValue(sections, nil, func(keys []string, value any) {
		text, isString := value.(string)
		n, isNumber := number(value)
		if isNumber {
			text = numberString(n)
		} else if !isString {
			return
		} else {
			text = strings.Replace(withoutAlpha(text), "<alpha-value>", "1", 1)
			n = parseFloatPrefix(text)
		}
		if keys[0] == "opacity" {
			isPercentage := isString
			if n >= 0 && n <= 1 {
				text, isPercentage = numberString(n*100)+"%", true
			}
			if isPercentage && len(keys) > 1 && keys[1] == strings.TrimSuffix(text, "%") && isValidOpacityValue(keys[1]) {
				return // any number works
			}
		}

		if section := themeSection(keys); section != before {
			lines, before = append(lines, ""), section
		}
		name, ok := variableName(keys)
		if !ok {
			return
		}
		if done, ok := isReset[keys[0]]; ok && !done && !strings.HasPrefix(name, "default-") {
			isReset[keys[0]] = true
			if namespace, ok := variableName(keys[:1]); ok {
				lines = append(lines, "  "+escape("--"+namespace)+"-*: initial;")
			}
		}
		lines = append(lines, "  "+escape("--"+name)+": "+text+";")
	})
	if keyframes != "" {
		lines = append(lines, "", keyframes)
	}
	if len(lines) > 0 {
		b.WriteString("\n@tw-bucket theme {\n\n@theme {\n" + strings.Join(lines, "\n") + "\n}\n}\n")
	}

	if len(variants) > 0 {
		b.WriteString("\n@tw-bucket custom-variant {\n")
		before := ""
		for _, v := range variants {
			if v.kind != before {
				b.WriteByte('\n')
			}
			before = v.kind
			b.WriteString("@custom-variant " + v.kind + "-" + v.name + " " + v.rule + "\n")
		}
		b.WriteString("}\n")
	}
	return b.String(), nil
}

// themeSection is createSectionKey: the values with the same one stand together, with a blank
// line around them.
func themeSection(keys []string) string {
	end := len(keys) - 1
	for i, key := range keys[1:] {
		if strings.HasPrefix(key, "-") {
			end = i // what belongs to a font size stands with the size
			break
		}
	}
	return strings.Join(keys[:end], "-")
}

// withoutAlpha takes ` / <alpha-value>` out of a color: in version 4 a color has its full
// strength, and a class like `bg-brand/50` mixes it.
func withoutAlpha(color string) string {
	at := strings.Index(color, "<alpha-value>")
	for at >= 0 {
		if before, ok := strings.CutSuffix(trimEnd(color[:at]), "/"); ok {
			return trimEnd(before) + color[at+len("<alpha-value>"):]
		}
		next := strings.Index(color[at+1:], "<alpha-value>")
		if next < 0 {
			break
		}
		at += 1 + next
	}
	return color
}

// isPropertyWithVariable reports whether the value for `supports-x` is the property x and a
// variable, which version 4 does by itself: `supports-grid` is `(grid: var(--tw))`.
func isPropertyWithVariable(property, value string) bool {
	nodes := parseValue(value)
	if len(nodes) == 1 && nodes[0].kind == functionValue && nodes[0].value == "" {
		nodes = nodes[0].nodes
	}
	return len(nodes) == 3 && nodes[0].kind == wordValue && nodes[0].value == property &&
		nodes[2].kind == functionValue && nodes[2].value == "var"
}

// dropPlainSpacing is removeUnnecessarySpacingKeys: a spacing that is a multiple of
// `--spacing`, as `4: '1rem'` is, needs no variable of its own.
func (u *Upgrader) dropPlainSpacing(sections *tailwind.Obj) {
	scale, _ := u.ds.theme.get("--spacing")
	times, unit := splitUnit(scale)
	if times == "" || unit == "" {
		return
	}
	section, _ := sections.Get("spacing")
	spacing, ok := section.(*tailwind.Obj)
	if !ok {
		return
	}
	for key, value := range spacing.Clone().All() {
		n, unitHere := splitUnit(jsString(value))
		if n != "" && unitHere == unit && isValidSpacingMultiplier(key) && parseFloatPrefix(n) == toNumber(key)*parseFloatPrefix(times) {
			spacing.Delete(key)
			u.ds.theme.clearNamespace(escape("--spacing-"+strings.ReplaceAll(key, ".", "_")), 0)
		}
	}
}

// splitUnit splits `0.25rem` into its number and its unit.
func splitUnit(value string) (number, unit string) {
	i := 0
	for i < len(value) && (isDigit(value[i]) || value[i] == '.') {
		i++
	}
	return value[:i], value[i:]
}
