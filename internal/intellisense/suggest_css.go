package intellisense

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// place is where the cursor is in a stylesheet.
type place struct {
	around    []string // the rules around it, from the outside, without their braces
	statement string   // what is written of the statement, up to the cursor
	next      byte     // what follows the cursor
}

// placeIn returns the place of an offset in a stylesheet.
func placeIn(sheet Sheet, offset int) (p place) {
	start, brackets := sheet.Start, 0
	for i := sheet.Start; i < offset; i++ {
		switch c := sheet.Text[i]; {
		case c == '\\':
			i++
		case c == '"' || c == '\'':
			i = skipLineString(sheet.Text[:offset], i) - 1
		case c == '(':
			brackets++
		case c == ')':
			brackets = max(brackets-1, 0)
		case c == '{':
			p.around = append(p.around, strings.TrimSpace(sheet.Text[start:i]))
			start, brackets = i+1, 0
		case c == '}':
			if n := len(p.around); n > 0 {
				p.around = p.around[:n-1]
			}
			start, brackets = i+1, 0
		case c == ';' && brackets == 0, c == '\n' && sheet.Indented:
			start = i + 1
		case c == '@' && brackets == 0 && startsLine(sheet.Text[start:i]):
			start = i // what is before it isn't finished
		}
	}
	line := sheet.Text[strings.LastIndexByte(sheet.Text[:offset], '\n')+1 : offset]
	if sheet.Indented && len(p.around) == 0 && line != strings.TrimLeft(line, " \t") {
		p.around = []string{"&"}
	}
	if offset < len(sheet.Text) {
		p.next = sheet.Text[offset]
	}
	p.statement = strings.TrimLeft(sheet.Text[min(start, offset):offset], " \t\r\n\f")
	return p
}

// startsLine reports whether a text ends with a new line and maybe spaces.
func startsLine(before string) bool { return strings.HasSuffix(strings.TrimRight(before, " \t"), "\n") }

// isIn reports whether a rule such as @utility is around the place.
func (p place) isIn(rule string) bool {
	return slices.ContainsFunc(p.around, func(around string) bool { return strings.HasPrefix(around, rule) })
}

// IsIn reports whether a rule such as @utility is around an offset.
func (s Sheet) IsIn(rule string, offset int) bool { return placeIn(s, offset).isIn(rule) }

var (
	ruleNameRe     = lazyregexp.New(`^@[a-zA-Z-]*$`)
	optionRe       = lazyregexp.New(`^@(?:(theme)\s+|(?:import|reference)\b.*\btheme\(\s*)((?:[^\s{;()]+\s+)*)([a-z]*)$`)
	layerRe        = lazyregexp.New(`^@layer\s+(?:[^\s,]+\s*,\s*)*([\w-]*)$`)
	tailwindRuleRe = lazyregexp.New(`^@tailwind\s+(\w*)$`)
	screenRe       = lazyregexp.New(`^@screen\s+([\w-]*)$`)
	variantRuleRe  = lazyregexp.New(`^@variant\s+(?:.*[\s,:])?([^\s,:{]*)$`)
	fileNameRe     = lazyregexp.New(`^@(config|plugin|import|reference|source(?:\s+not)?)\s*(?:"([^"]*)|'([^']*))$`)
	folderNameRe   = lazyregexp.New(`^@(?:import|reference|tailwind)\b.*\bsource\(\s*(?:"([^"]*)|'([^']*))$`)
	argumentRe     = lazyregexp.New(`(?:^|[\s:;/*(){},+-])(theme|--theme|var|--value|--modifier)\(\s*([^()]*)$`)
	namespaceRe    = lazyregexp.New(`^-[\w-]*$`)
	functionNameRe = lazyregexp.New(`^[\w-]+\s*:(?:.*[\s,(])?((?:--[a-z]*|-)?)$`)
	utilityRe      = lazyregexp.New(`^@utility\s+([^\s{]+?)(?:-\*)?$`)
)

// suggestInSheet returns the suggestions for a place in a stylesheet that is not in an
// @apply rule.
func (s *System) suggestInSheet(sheet Sheet, offset int, o SuggestOptions) (found Suggestions) {
	four, p := s.Version == 4, placeIn(sheet, offset)
	// They take the place of what is written of a name
	of := func(written string, items []Suggestion) Suggestions {
		return Suggestions{Start: offset - len(written), End: offset, After: offset, Items: items}
	}
	names := func(names ...string) (items []Suggestion) {
		for _, name := range names {
			items = append(items, Suggestion{Label: name, Kind: AClass})
		}
		return items
	}

	statement := strings.ReplaceAll(p.statement, "\n", " ")
	if ruleNameRe.MatchString(statement) {
		return of(statement, s.rules(p))
	}
	if m := optionRe.FindStringSubmatch(statement); m != nil && four {
		var items []Suggestion
		for _, name := range themeOptionNames {
			if !slices.Contains(strings.Fields(m[2]), name) {
				items = append(items, Suggestion{Label: name, Kind: AValue, Text: themeOptionText(name, m[1] == "")})
			}
		}
		for _, name := range s.four.ThemeVariants() {
			items = append(items, Suggestion{Label: name, Kind: AVariant, Detail: strings.Join(s.four.Selectors(name), ", ")})
		}
		return of(m[3], items)
	}
	if m := layerRe.FindStringSubmatch(statement); m != nil {
		if four {
			return of(m[1], names("theme", "base", "components", "utilities"))
		}
		return of(m[1], names("base", "components", "utilities"))
	}
	if m := tailwindRuleRe.FindStringSubmatch(statement); m != nil {
		if four {
			return of(m[1], names("utilities"))
		}
		return of(m[1], names("base", "components", "utilities", "variants"))
	}
	if m := screenRe.FindStringSubmatch(statement); m != nil {
		return of(m[1], s.screens())
	}
	if m := variantRuleRe.FindStringSubmatch(statement); m != nil && four {
		var items []Suggestion
		for _, v := range s.Variants() {
			item := Suggestion{Label: v.Written, Kind: AVariant, Detail: strings.Join(s.Selectors(v), ", ")}
			if v.Arbitrary && o.Snippets {
				item.Insert, item.Snippet = strings.Replace(snippetText(v.Written), "[]", "[$1]", 1), true
			}
			items = append(items, item)
		}
		return of(m[1], items)
	}
	if m := folderNameRe.FindStringSubmatch(statement); m != nil && four {
		written := m[1] + m[2]
		return of(written[strings.LastIndexByte(written, '/')+1:], files(written, func(string) bool { return false }, o.ReadDir))
	}
	if m := fileNameRe.FindStringSubmatch(statement); m != nil {
		written := m[2] + m[3]
		if !four && m[1] != "config" {
			return found
		}
		if !strings.HasPrefix(written, ".") && !strings.HasPrefix(written, "/") {
			var items []Suggestion
			switch m[1] {
			case "plugin":
				items = names(o.Plugins...)
			case "import":
				items = names("tailwindcss", "tailwindcss/theme.css", "tailwindcss/preflight.css", "tailwindcss/utilities.css", "tw-animate-css")
			}
			if strings.HasPrefix(m[1], "source") || m[1] == "config" {
				items = append(items, Suggestion{Label: "./", Kind: AFolder, More: true}, Suggestion{Label: "../", Kind: AFolder, More: true})
			}
			for i := range items {
				if items[i].Kind == AClass {
					items[i].Kind = AVariant // a package
				}
			}
			return of(written, items)
		}
		return of(written[strings.LastIndexByte(written, '/')+1:], files(written, isFileFor(m[1]), o.ReadDir))
	}
	if m := argumentRe.FindStringSubmatch(statement); m != nil {
		switch name, written := m[1], strings.TrimLeft(m[2], `"'`); {
		case strings.ContainsAny(written, `"'`):
			return found
		case name == "--value" || name == "--modifier":
			if !four {
				return found
			}
			last := strings.TrimLeft(written[strings.LastIndexByte(written, ',')+1:], " ")
			return of(last, s.dataTypes(p, name, written))
		case strings.ContainsAny(written, ",/"):
			return found
		case four:
			return of(written, s.themeVariables(name))
		case name == "theme":
			return s.themeKeys(written, offset, p.next)
		}
		return found
	}
	if n := len(p.around); four && n > 0 && strings.HasPrefix(p.around[n-1], "@theme") {
		if namespaceRe.MatchString(statement) {
			return of(statement, namespaceSuggestions())
		}
	}
	if m := functionNameRe.FindStringSubmatch(statement); m != nil && four {
		if inUtility := p.isIn("@utility"); inUtility || m[1] != "" {
			return of(m[1], functionSuggestions(inUtility, o.Snippets))
		}
	}
	return found
}

// rules returns the at-rules of Tailwind that can be at a place.
func (s *System) rules(p place) (items []Suggestion) {
	add := func(name, text string) {
		items = append(items, Suggestion{Label: name, Kind: ARule, Text: text})
	}
	inside := len(p.around) > 0
	isStyle := slices.ContainsFunc(p.around, func(rule string) bool {
		return !strings.HasPrefix(rule, "@") || strings.HasPrefix(rule, "@utility")
	})
	if s.Version == 3 {
		if inside {
			add("@apply", "Puts the CSS of classes into this rule, as in `@apply p-4 hover:underline;`.")
		} else {
			add("@tailwind", "Puts Tailwind's own CSS here: `base`, `components`, `utilities` or `variants`.")
			add("@config", "Names the config for this stylesheet, as in `@config \"./tailwind.config.js\";`.")
		}
		if !isStyle {
			add("@layer", "Says with which part of Tailwind's CSS these rules go: `base`, `components` or `utilities`. Classes in the last two are only in the CSS if a page has them.")
		}
		add("@screen", "Is a media query for a screen of the config, as in `@screen md { … }`.")
		return items
	}
	if p.isIn("@custom-variant") {
		add("@slot", "Is where the CSS of a class goes that has this variant.")
	}
	if inside && !strings.HasPrefix(p.around[len(p.around)-1], "@theme") {
		add("@apply", "Puts the CSS of classes into this rule, as in `@apply p-4 hover:underline;`.")
		add("@variant", "Uses a variant in CSS, as in `@variant dark { … }`.")
	}
	if !isStyle && !p.isIn("@theme") {
		add("@layer", "Says in which layer these rules are. Tailwind has the layers `theme`, `base`, `components` and `utilities`.")
	}
	if inside {
		return items
	}
	add("@import", "Puts another stylesheet here. `@import \"tailwindcss\";` is all of Tailwind.")
	add("@theme", "Sets the colors, sizes and fonts that there are classes for, as in `@theme { --color-brand: #3f3cbb; }` for `bg-brand`.")
	add("@utility", "Adds a class that works with all variants, as in `@utility tab-4 { tab-size: 4; }`.")
	add("@custom-variant", "Adds a variant, as in `@custom-variant dark (&:where(.dark, .dark *));`.")
	add("@source", "Names more files that have classes, as in `@source \"../components\";`.")
	add("@source not", "Names files that Tailwind leaves out when it looks for classes.")
	add("@source inline", "Names classes that are in the CSS even if no page has them, as in `@source inline(\"{hover:,}underline\");`.")
	add("@reference", "Makes the theme and the classes of another stylesheet known for `@apply` and `@variant`, without its CSS. This is for the `<style>` of a component.")
	add("@plugin", "Loads a plugin, as in `@plugin \"@tailwindcss/typography\";`.")
	add("@config", "Loads a config for Tailwind 3, as in `@config \"./tailwind.config.js\";`.")
	return items
}

// screens returns the screens of the theme.
func (s *System) screens() (items []Suggestion) {
	if s.three != nil {
		for _, screen := range s.three.Screens() {
			items = append(items, Suggestion{Label: screen.Name, Kind: AClass, Detail: s.Values.AnnotatedSelector(screen.Query)})
		}
		return items
	}
	for _, v := range s.four.Variables() {
		if name, ok := strings.CutPrefix(v.Name, "--breakpoint-"); ok {
			items = append(items, Suggestion{Label: name, Kind: AClass, Detail: s.Values.Annotated(v.Value)})
		}
	}
	return items
}

// themeVariables returns the variables of the theme for a function.
func (s *System) themeVariables(function string) (items []Suggestion) {
	prefix := "--"
	if function == "var" && s.Prefix != "" {
		prefix += strings.TrimSuffix(s.Prefix, ":") + "-"
	}
	for _, v := range s.four.Variables() {
		x := Suggestion{Label: prefix + strings.TrimPrefix(v.Name, "--"), Kind: AVariable, Detail: oneLine(v.Value)}
		if c, ok := ReadColor(v.Value); ok {
			x.Kind = AColor
			if !(c.HasAlpha && c.Alpha == 0) {
				x.Color = c.Hex()
			}
		}
		items = append(items, x)
	}
	return items
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// themeKeys returns the keys of the config's theme for what is written of a path.
func (s *System) themeKeys(written string, offset int, next byte) Suggestions {
	// The last part is what is being written. If the object before it does not exist, it
	// starts earlier: 0.5 in spacing.0.5
	for end := len(written); ; {
		start := strings.LastIndexAny(written[:end], ".[]") + 1
		keys, ok := s.three.ThemeKeys(strings.TrimRight(written[:start], ".[]"))
		if !ok && start > 0 {
			end = start - 1
			continue
		}
		var before byte
		if start > 0 {
			before = written[start-1]
		}
		found := Suggestions{Start: offset - len(written) + start, End: offset, After: offset}
		for _, k := range keys {
			x := Suggestion{Label: k.Name, Kind: AValue, Detail: k.Value}
			if c, ok := ReadColor(k.Value); ok {
				x.Kind = AColor
				if !(c.HasAlpha && c.Alpha == 0) {
					x.Color = c.Hex()
				}
			} else if isColorKeyword(k.Value) {
				x.Kind = AColor
			}
			if k.Keys >= 0 {
				x.Kind, x.Detail = AVariant, counted(k.Keys, "value")
			}
			if hasDot := strings.Contains(k.Name, "."); hasDot && before == '.' {
				x.Bracket = true
			}
			if (x.Bracket || before == '[') && next != ']' {
				x.Insert = k.Name + "]"
			}
			found.Items = append(found.Items, x)
		}
		return found
	}
}

func isColorKeyword(value string) bool {
	return strings.EqualFold(value, "currentColor") || strings.EqualFold(value, "transparent")
}

func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return number(n) + " " + what + "s"
}

// files returns the folders, and the files that fit, for what is written of a name.
func files(written string, fits func(name string) bool, readDir func(string) []fs.DirEntry) (items []Suggestion) {
	if readDir == nil {
		return nil
	}
	folder, start := path.Split(written)
	for _, e := range readDir(cmp.Or(folder, ".")) {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, ".") && !strings.HasPrefix(start, "."), name == "node_modules" && start == "":
		case e.IsDir():
			items = append(items, Suggestion{Label: name + "/", Kind: AFolder, More: true})
		case fits(name):
			items = append(items, Suggestion{Label: name, Kind: AFile})
		}
	}
	return items
}

// isFileFor returns which files an at-rule can name.
func isFileFor(rule string) func(name string) bool {
	switch rule {
	case "config", "plugin":
		return func(name string) bool {
			switch path.Ext(name) {
			case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
				return !strings.HasSuffix(strings.TrimSuffix(name, path.Ext(name)), ".d")
			}
			return false
		}
	case "import", "reference":
		return filekind.IsStylesheet
	}
	return func(name string) bool { // Tailwind doesn't look for class names in stylesheets
		return !filekind.IsStylesheet(name) && (filekind.IsCode(name) || path.Ext(name) == ".md" || isKnown(name))
	}
}

// namespace is a group of variables of the theme.
type namespace struct{ name, text string }

// namespaces are those that Tailwind has classes or variants for.
var namespaces = []namespace{
	{"--color-", "Colors: `bg-*`, `text-*`, `border-*` and others"},
	{"--font-", "Fonts: `font-*`"},
	{"--text-", "Font sizes: `text-*`"},
	{"--font-weight-", "Font weights: `font-*`"},
	{"--tracking-", "Spaces between letters: `tracking-*`"},
	{"--leading-", "Line heights: `leading-*`"},
	{"--breakpoint-", "Widths of the window: the variants `sm:*` and others"},
	{"--container-", "Widths: the variants `@sm:*` and others, and `max-w-*`"},
	{"--spacing-", "Sizes with a name: `p-*`, `w-*`, `gap-*` and others"},
	{"--radius-", "Round corners: `rounded-*`"},
	{"--shadow-", "Shadows: `shadow-*`"},
	{"--inset-shadow-", "Shadows inside: `inset-shadow-*`"},
	{"--drop-shadow-", "Shadows as a filter: `drop-shadow-*`"},
	{"--text-shadow-", "Shadows of texts: `text-shadow-*`"},
	{"--blur-", "Blurs: `blur-*`"},
	{"--perspective-", "Perspectives: `perspective-*`"},
	{"--aspect-", "Ratios of width and height: `aspect-*`"},
	{"--ease-", "Courses of a transition: `ease-*`"},
	{"--animate-", "Animations: `animate-*`"},
}

func namespaceSuggestions() (items []Suggestion) {
	for _, n := range namespaces {
		items = append(items, Suggestion{Label: n.name, Kind: AVariable, Text: n.text})
	}
	items = append(items, Suggestion{Label: "--spacing", Kind: AVariable, Text: "The step of all sizes with a number: `p-4` is 4 of it"})
	for _, name := range []string{"--default-transition-duration", "--default-transition-timing-function", "--default-font-family", "--default-font-feature-settings",
		"--default-font-variation-settings", "--default-mono-font-family", "--default-mono-font-feature-settings", "--default-mono-font-variation-settings"} {
		items = append(items, Suggestion{Label: name, Kind: AVariable})
	}
	return items
}

// functionSuggestions are the functions of Tailwind 4. Two are only for @utility.
func functionSuggestions(inUtility, snippets bool) (items []Suggestion) {
	add := func(name, text string) {
		x := Suggestion{Label: name + "()", Kind: AFunction, Insert: name + "(", Text: text, More: true}
		if snippets {
			x.Insert, x.Snippet = name+"($1)", true
		}
		items = append(items, x)
	}
	if inUtility {
		add("--value", "The value in the name of the class: `md` in `text-md`.")
		add("--modifier", "What follows the slash in the name of the class: `6` in `text-md/6`.")
	}
	add("--theme", "A value of the theme, as in `--theme(--color-red-500)`.")
	add("--spacing", "A size, as in `--spacing(4)` for that of `p-4`.")
	add("--alpha", "A color with an opacity, as in `--alpha(var(--color-red-500) / 50%)`.")
	return items
}

// dataTypes returns what can be in --value() and --modifier(), with examples for the
// @utility around the place.
func (s *System) dataTypes(p place, function, written string) (items []Suggestion) {
	utility := ""
	for _, rule := range p.around {
		if m := utilityRe.FindStringSubmatch(rule); m != nil {
			utility = m[1]
		}
	}
	if utility == "" {
		return nil
	}
	utility += "-"
	if function == "--modifier" {
		utility += "*/"
	}
	var has []string
	for argument := range strings.SplitSeq(written, ",") {
		has = append(has, strings.TrimSpace(argument))
	}
	add := func(name, text string) {
		if !slices.Contains(has[:len(has)-1], name) {
			items = append(items, Suggestion{Label: name, Kind: AClass, Text: text})
		}
	}
	for _, n := range namespaces {
		add(n.name+"*", "The values of the theme that start with `"+n.name+"`")
	}
	add("integer", "A number: `"+utility+"6`")
	add("number", "A number in steps of 0.25: `"+utility+"6` and `"+utility+"7.25`")
	add("percentage", "`"+utility+"50%`")
	if function == "--value" {
		add("ratio", "`"+utility+"16/9`")
	}
	for _, t := range [][2]string{{"[integer]", "123"}, {"[number]", "10.234"}, {"[length]", "12px"}, {"[percentage]", "10.5%"}, {"[ratio]", "16/9"}, {"[color]", "#663399"},
		{"[angle]", "12deg"}, {"[url]", "url(…)"}, {"[image]", "linear-gradient(…)"}, {"[position]", "top_center"}, {"[bg-size]", "50%_auto"}, {"[line-width]", "thin"},
		{"[vector]", "1,_0,_0"}, {"[family-name]", "Inter"}, {"[generic-name]", "serif"}, {"[absolute-size]", "large"}, {"[relative-size]", "larger"}, {"[*]", "…"}} {
		add(t[0], "`"+utility+"["+t[1]+"]`")
	}
	return items
}
