package go4wind

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/look"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file has what keeps the look of Tailwind 3 where the defaults of Tailwind 4 are others,
// and the settings of a config that are for single class names.

var (
	ringColor       = lazyregexp.New(`--tw-ring-color:\s*([^;}]+)`)
	hasPlaceholder  = lazyregexp.New(`(?i)\bplaceholder\b["']?\s*[=:]`)
	hasButton       = lazyregexp.New(`(?i)<button\b|role=["']button["']|type=["'](?:button|submit|reset)["']|\b(?:h|html)\.Button\(`)
	hasDialog       = lazyregexp.New(`(?i)<dialog\b|\b(?:h|html)\.Dialog\(`)
	ringWidth       = lazyregexp.New(`(?:^|[\s"'\x60:!])(?:[^\s"'\x60]*:)?!?[\w-]*?ring(?:-\d+|-\[[^\]\s]+\])?(?:$|[\s"'\x60])`)
	borderVariables = `
/*
  In Tailwind 3 a border without a color was gray, and in Tailwind 4 it has the color of the
  text. This keeps the gray ones. It can go once every border has a color.
*/
@layer base {
  *,
  ::after,
  ::before,
  ::backdrop,
  ::file-selector-button {
    border-color: COLOR;
  }
}`
	placeholderRule = `
/* The text in an empty field was gray in Tailwind 3. In Tailwind 4 it is a fainter color of the text. */
@layer base {
  input::placeholder,
  textarea::placeholder {
    color: COLOR;
  }
}`
	buttonRule = `
/* Buttons had the pointer of a link in Tailwind 3. */
@layer base {
  button:where(:not(:disabled)),
  [role="button"]:where(:not(:disabled)) {
    cursor: pointer;
  }
}`
	dialogRule = `
/* In Tailwind 4 a dialog has no margin, so it is not in the middle any more. */
@layer base {
  dialog {
    margin: auto;
  }
}`
)

// addCompatible finds the rules that a project needs to look as it did, and no others.
func (u *upgrader) addCompatible(c *upgradeConfig) {
	add := func(css, color string) {
		c.rules.Compatible = append(c.rules.Compatible, strings.Replace(css, "COLOR", color, 1))
	}
	color := func(name, otherwise string) string {
		if !u.uo.likeTailwind { // whose tool forgets the prefix, so that all borders lose their gray
			plain := ""
			if c.rules.Config != nil {
				plain, _, _ = strings.Cut(c.rules.Config.Theme, "@theme inline")
			}
			if c.names.IsInline(name) && !strings.Contains(plain, name+":") {
				return "--theme(" + name + ", " + otherwise + ")"
			}
			name = c.names.WithPrefix(name)
		}
		return "var(" + name + ", " + otherwise + ")"
	}
	hasBase := !c.rules.NoPreflight
	if border := defaultOf(c.cfg.Theme, "borderColor"); hasBase && !strings.EqualFold(border, "currentColor") {
		if c.names.Variable("borderColor.DEFAULT") == "" {
			border = color("--color-gray-200", "currentcolor")
		}
		add(borderVariables, cmp.Or(border, "currentcolor"))
	}
	if u.uo.likeTailwind {
		return
	}
	if !u.uo.NewLook && strings.Contains(c.before, ":hover") {
		if hasFuture(c.user, "hoverOnlyWhenSupported") {
			c.rules.Variants = append(c.rules.Variants, "/* Some phones say that they have a mouse, but not a fine one, so Tailwind 3 asked for that too */\n@custom-variant hover {\n  @media (hover: hover) and (pointer: fine) {\n    &:hover {\n      @slot;\n    }\n  }\n}")
		} else {
			c.rules.Variants = append(c.rules.Variants, "/*\n  Tailwind 4 has styles for hover only where there is a mouse. This keeps them for touch\n  screens too, where a tap sets them off.\n*/\n@custom-variant hover (&:hover);")
		}
	}
	any := func(is func(text string) bool) bool {
		return slices.ContainsFunc(c.files, func(file string) bool { return is(u.texts[file].Old) })
	}
	if hasBase && !u.uo.NewLook && any(hasPlaceholder.MatchString) {
		gray := "#9ca3af" // as in Tailwind 3 when the project has no such color
		if c.names.Variable("colors.gray.400") != "" {
			gray = color("--color-gray-400", gray)
		}
		add(placeholderRule, gray)
	}
	if hasBase && !u.uo.NewLook && any(hasButton.MatchString) {
		add(buttonRule, "")
	}
	if hasBase && any(hasDialog.MatchString) {
		add(dialogRule, "")
	}
	for _, b := range browserLooks {
		if hasBase && (!u.uo.NewLook || b.isLost) && any(b.is) {
			add("\n"+b.css, "")
		}
	}
	c.rules.Theme = append(c.rules.Theme, u.columns(c)...)
	if m := ringColor.FindStringSubmatch(c.before); m != nil && any(ringWidth.MatchString) && c.names.Variable("ringColor.DEFAULT") == "" {
		c.rules.Theme = append(c.rules.Theme, "/* A ring without a color was blue in Tailwind 3 */", "--default-ring-color: "+strings.TrimSpace(m[1])+";")
	}
}

// browserLooks are what elements look like in the browser itself, which Tailwind 3 left alone. The
// base styles of Tailwind 4 take it away.
var browserLooks = []struct {
	is     func(page string) bool
	css    string
	isLost bool // what it was made for doesn't work without it
}{
	{lazyregexp.New(`(?i)<(?:input|select|textarea)\b|\b(?:h|html)\.(?:Input|Select|Textarea)\(`).MatchString, `
/*
  Fields had the background that browsers give them in Tailwind 3. In Tailwind 4 one sees what is
  behind them.
*/
@layer base {
  input:where(:not([type="button"], [type="reset"], [type="submit"])),
  select,
  textarea {
    background-color: revert;
  }
}`, false},
	{lazyregexp.New(`(?i)type=\\?["']?file\b|\.Type\("file"\)`).MatchString, `
/* The button of a field for files was the one of the browser in Tailwind 3. */
@layer base {
  ::file-selector-button {
    margin: revert;
    padding: revert;
    border: revert;
    border-radius: revert;
    background-color: revert;
    color: revert;
  }
}`, false},
	{lazyregexp.New(`(?i)type=\\?["']?search\b|\.Type\("search"\)`).MatchString, `
/* Fields for a search had the ring of the focus inside in Tailwind 3, and looked as others in Safari. */
@layer base {
  [type="search"] {
    -webkit-appearance: textfield;
    outline-offset: -2px;
  }
}`, false},
	{hasBareCell, `
/* The cells of a table had the padding that browsers give them in Tailwind 3. */
@layer base {
  td,
  th {
    padding: 1px;
  }
}`, false},
	{lazyregexp.New(`(?i)<\w[^<>]*\spopover\b`).MatchString, `
/* In Tailwind 4 a popover has no margin, so it is not in the middle any more. */
@layer base {
  [popover] {
    margin: auto;
    padding: 0.25em;
  }
}`, true},
}

var (
	cellTag = lazyregexp.New(`(?i)<t[dh](?:\s[^<>]*)?>|\b(?:h|html)\.T[dh]\(`)
	padding = lazyregexp.New(`[\s"'\x60:!-]p[xy]?-[\w\[.]`)
)

// hasBareCell reports whether a table in a page has a cell that has no class for its padding.
func hasBareCell(page string) bool {
	return slices.ContainsFunc(cellTag.FindAllStringSubmatch(page, -1), func(tag []string) bool { return !padding.MatchString(tag[0]) })
}

// columns returns the widths of `columns-3xl` and others that the project uses, where `max-w-3xl`
// has another width: both have the same variable in Tailwind 4.
func (u *upgrader) columns(c *upgradeConfig) (lines []string) {
	for class := range ruledClasses(c.before) {
		_, key, ok := strings.Cut(class, "columns-")
		if !ok {
			continue
		}
		width, _ := orDefault(objectOf(c.cfg.Theme, "columns"), key, "").(string)
		now := c.names.Theme("--container-" + key)
		if line := "--columns-" + key + ": " + width + ";"; width != "" && now != "" && now != width && c.names.Theme("--columns-"+key) == "" && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	slices.Sort(lines)
	return lines
}

// defaultOf returns the DEFAULT of a section of the theme.
func defaultOf(theme *tailwind.Obj, section string) string {
	value, _ := objectOf(theme, section).Get("DEFAULT")
	text, _ := value.(string)
	return text
}

// inlined returns the class names that the config always or never wants in the stylesheet, as
// `@source` has them.
func (u *upgrader) inlined(c *upgradeConfig, quote string) (sources []string) {
	list := func(lead string, names []string) {
		var line []string
		length := 0
		flush := func() {
			if len(line) > 0 {
				sources = append(sources, lead+"inline("+quote+strings.Join(line, " ")+quote+")")
				line, length = nil, 0
			}
		}
		for _, name := range names {
			if strings.ContainsAny(name, `{}\`+quote) {
				u.note(c.file, 0, 0, "names the class %s, which has to go into an @source inline(…) by hand", name)
				continue
			}
			if length += len(name) + 1; length > 90 {
				flush()
				length = len(name)
			}
			line = append(line, name)
		}
		flush()
	}
	rename := func(name string) string {
		one := &upgrade.Class{Name: name}
		for _, e := range u.elements(c) {
			e.Upgrade([]*upgrade.Class{one}, func(_ *upgrade.Class, message string) { u.note(c.file, 0, 0, "%s", message) })
		}
		if one.Changed {
			name = one.New
		}
		names := strings.Fields(name)
		for i, name := range names {
			names[i] = c.names.Class(name)
		}
		return strings.Join(names, " ")
	}
	always := slices.Clone(c.cfg.Safelist)
	if len(c.cfg.SafelistPatterns) > 0 {
		css, err := tailwind.NewBuilder(c.cfg, "@tailwind components; @tailwind utilities;", tailwind.Options{}).Build(nil)
		if err == nil {
			for name := range ruledClasses(css) {
				if !slices.Contains(always, name) {
					always = append(always, name)
				}
			}
			slices.Sort(always[len(c.cfg.Safelist):])
		}
	}
	var names []string
	for _, name := range always {
		if name = rename(name); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	list("", names)
	if c.isMoved {
		list("not ", c.cfg.Blocklist)
	}
	for _, name := range []string{"separator", "corePlugins"} {
		value, ok := c.user.Get(name)
		switch o, _ := value.(*tailwind.Obj); {
		case !ok || name == "separator" && value == ":" || name == "corePlugins" && o != nil && !hasFalse(o):
		case name == "corePlugins" && o != nil && o.Len() == 1 && c.rules.NoPreflight:
		default:
			u.note(c.file, 0, 0, "has the setting %s, which Tailwind 4 doesn't have", name)
		}
	}
	return sources
}

func hasFalse(o *tailwind.Obj) bool {
	for _, v := range o.All() {
		if v == false {
			return true
		}
	}
	return false
}

// hasFuture reports whether a config has switched something on under `future`.
func hasFuture(config *tailwind.Obj, name string) bool {
	if v, _ := config.Get("future"); v == "all" {
		return true
	}
	on, _ := objectOf(config, "future").Get(name)
	return on == true
}

var (
	definedVariable = lazyregexp.New(`(?m)^\s*(--[\w-]+):`)
	capital         = lazyregexp.New(`[A-Z]`)
	variableLine    = lazyregexp.New(`(?m)^\s*--[\w-]+:.*$`)
)

// mayRead reports whether a config that stays may read a color with code of its own.
func (c *upgradeConfig) mayRead(name string) bool {
	color, ok := strings.CutPrefix(name, "--color-")
	family, _, _ := strings.Cut(color, "-")
	return ok && c.file != "" && !c.isMoved && len(family) > 2 && strings.Contains(c.src, "colors."+family)
}

var themeLine = lazyregexp.New(`(?m)^\s*(--[\w-]+): (.+);$`)

// addMissing gives the stylesheet what a config that stays has in Tailwind 3 and not in Tailwind 4,
// which passes over a color that is a function. It reports whether there is any.
func (u *upgrader) addMissing(root *upgradeSheet, names *tailwind4.Upgrader) bool {
	c := root.config
	if c.theme == "" && len(c.gradients) == 0 || u.uo.likeTailwind {
		return false
	}
	loadsColors := !u.uo.NewLook && strings.Contains(c.src, "tailwindcss/colors")
	var lines []string
	for _, m := range themeLine.FindAllStringSubmatch(c.theme, -1) {
		isForPlugin := slices.ContainsFunc(c.left, func(section string) bool {
			return strings.HasPrefix(m[1], "--"+strings.ToLower(capital.ReplaceAllString(strings.TrimPrefix(section, "theme."), "-$0"))+"-")
		})
		now := names.Theme(m[1])
		// The colors that the config loads are those of Tailwind 4 now
		isOther := loadsColors && strings.HasPrefix(m[1], "--color-") && !look.IsSame(now, m[2])
		if m[2] != "initial" && !isForPlugin && (now == "" || isOther) {
			lines = append(lines, m[1]+": "+m[2]+";")
		}
	}
	s := root.themeSheet()
	if len(lines)+len(c.gradients) == 0 || s == nil {
		return false
	}
	why := "/* What the config had in Tailwind 3, and does not have in Tailwind 4 */"
	for _, isLate := range []bool{false, true} { // see isLate in tailwind4/upgrade_classes.go
		some := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return strings.Contains(line, "var(") != isLate })
		if len(some) > 0 {
			s.AddTheme(map[bool]string{true: " inline"}[isLate], append([]string{why}, some...))
		}
	}
	if len(c.gradients) > 0 {
		s.AddGradients(c.gradients)
		lines = nil
		for _, g := range c.gradients { // in place of the one in the config
			lines = append(lines, "--background-image-"+g.Name+": "+g.Image+";")
		}
		s.AddTheme(" inline", lines)
	}
	u.texts[s.File].New = s.String()
	return true
}

// sharedSizes are the sizes that have other names in Tailwind 4, with their sections in the config.
var sharedSizes = []struct{ class, section, variable string }{
	{"shadow", "boxShadow", "--shadow"},
	{"rounded", "borderRadius", "--radius"},
	{"drop-shadow", "dropShadow", "--drop-shadow"},
	{"backdrop-blur", "backdropBlur", "--backdrop-blur"},
	{"blur", "blur", "--blur"},
}

// addShared is for a stylesheet whose templates have got their names for another one, which has
// other sizes: where shadow-sm is shadow-xs now, this one gets its shadow-sm under that name.
func (u *upgrader) addShared(root *upgradeSheet, elements []upgrade.TagClasses) {
	c := root.config
	plain := func(class, separator string) string {
		_, name := upgrade.CutVariants(class, separator)
		return strings.Trim(name, "!")
	}
	var lines []string
	isDone := map[string]bool{}
	for _, element := range elements {
		for _, pair := range element.Pairs {
			if len(strings.Fields(pair.New)) != 1 || c.names4.Class(pair.Old) == pair.New || isDone[pair.Old] {
				continue
			}
			isDone[pair.Old] = true
			old, ok := strings.CutPrefix(plain(pair.Old, c.cfg.Separator), c.cfg.Prefix)
			now := plain(pair.New, ":")
			for _, size := range sharedSizes {
				was, isOld := sizeOf(old, size.class)
				key, isNew := sizeOf(now, size.class)
				value, _ := orDefault(objectOf(c.cfg.Theme, size.section), was, "").(string)
				if !ok || !isOld || !isNew || value == "" {
					continue
				}
				variable := size.variable
				if key != "DEFAULT" {
					variable += "-" + key
				}
				line := variable + ": " + value + ";"
				if !look.IsSame(c.names4.Theme(variable), value) && !slices.ContainsFunc(lines, func(other string) bool { return strings.HasPrefix(other, variable+":") }) {
					lines = append(lines, line)
				}
				break
			}
		}
	}
	s := root.themeSheet()
	if len(lines) == 0 || s == nil {
		return
	}
	slices.Sort(lines)
	s.AddTheme(" inline reference", append([]string{"/* Another stylesheet is for the same pages, and there these sizes have the names of Tailwind 4 */"}, lines...))
	u.texts[s.File].New = s.String()
}

// sizeOf returns the size in a class such as `shadow-sm` or `rounded-t`, or DEFAULT.
func sizeOf(class, name string) (size string, ok bool) {
	rest, ok := strings.CutPrefix(class, name)
	if name == "rounded" {
		rest = corner.ReplaceAllString(rest, "")
	}
	switch {
	case !ok:
		return "", false
	case rest == "":
		return "DEFAULT", true
	}
	return strings.CutPrefix(rest, "-")
}

var corner = lazyregexp.New(`^-(?:[trblse]|tl|tr|bl|br|ss|se|es|ee)\b`)

// stateRule returns the rule with what a plugin does for states of elements, which classes would win
// against in Tailwind 4. In the layer of the classes it counts as much as in Tailwind 3.
func (u *upgrader) stateRule() string {
	if len(u.known.states) == 0 || u.uo.NewLook {
		return ""
	}
	type rule struct{ selector, decls string }
	var rules []rule
	for _, state := range slices.Sorted(maps.Keys(u.known.states)) {
		parts := strings.SplitN(state, "\x00", 3)
		if i := len(rules) - 1; i < 0 || rules[i].selector != parts[1] {
			rules = append(rules, rule{selector: parts[1]})
		}
		rules[len(rules)-1].decls += "    " + parts[2] + "\n"
	}
	var b strings.Builder
	for i, r := range rules {
		b.WriteString("  " + r.selector)
		if i+1 < len(rules) && rules[i+1].decls == r.decls {
			b.WriteString(",\n")
			continue
		}
		b.WriteString(" {\n" + r.decls + "  }\n")
	}
	return `
/*
  What a plugin does for a state, such as the color of a checked box. In Tailwind 4 a class for the
  element would win against that.
*/
@layer utilities {
` + b.String() + "}"
}

var smallText = lazyregexp.New(`<(?:small|sub|sup|big)\b|style=["'][^"']*font-size`)

// hasOwnSizes reports whether a project has texts with a size and no line height. They take over
// the one of the text around them.
func (u *upgrader) hasOwnSizes(c *upgradeConfig) bool {
	hasAny := false
	for _, s := range u.order {
		s.Sizes(func(hasHeight bool) { hasAny = hasAny || !hasHeight })
	}
	return hasAny || slices.ContainsFunc(c.files, func(file string) bool { return smallText.MatchString(u.texts[file].Old) }) ||
		slices.ContainsFunc(c.elements, func(f fileElements) bool {
			return slices.ContainsFunc(f.elements, func(e upgrade.TagClasses) bool {
				return slices.ContainsFunc(e.Pairs, func(pair upgrade.Pair) bool {
					return strings.Contains(pair.Old, "text-") && !strings.Contains(pair.New, "/") && c.old.sets(pair.Old, "font-size") != "" && c.old.sets(pair.Old, "line-height") == ""
				})
			})
		})
}

// keepValues gives the variables of the theme that a project uses, by the CSS of its new
// stylesheet, the values that they had in Tailwind 3. It reports whether there are any.
func (u *upgrader) keepValues(root *upgradeSheet, names *tailwind4.Upgrader, css string) bool {
	c := root.config
	if u.uo.NewLook || u.uo.likeTailwind {
		return false
	}
	lead := "--"
	if c.rules.Prefix != "" {
		lead += c.rules.Prefix + "-"
	}
	isUsed := map[string]bool{}
	for _, m := range definedVariable.FindAllStringSubmatch(css, -1) {
		if name, ok := strings.CutPrefix(m[1], lead); ok {
			isUsed["--"+name] = true
		}
	}
	inRules := variableLine.ReplaceAllStringFunc(css, func(line string) string {
		if name, ok := strings.CutPrefix(definedVariable.FindStringSubmatch(line)[1], lead); ok && names.Theme("--"+name) != "" {
			return ""
		}
		return line // such as --tw-prose-body of the plugin for typography
	})
	hasOwnSizes := u.hasOwnSizes(c)
	var lines, heights, shadows, taken []string
	for _, v := range names.OldValues() {
		line := v.Name + ": " + v.Old + ";"
		switch {
		case v.Taken:
			name := lead + strings.TrimPrefix(v.Name, "--")
			if own := u.variables[name]; strings.Contains(css, "var("+name) && !(len(own) == 1 && look.IsSame(own[0], v.Old)) {
				taken = append(taken, line)
			}
		// A plugin can have written the value into its rules
		case !isUsed[v.Name] && !strings.Contains(inRules, v.Now) && !c.mayRead(v.Name):
		case strings.HasSuffix(v.Name, "--line-height"):
			if hasOwnSizes {
				heights = append(heights, line)
			}
		case strings.HasPrefix(v.Name, "--drop-shadow"):
			shadows = append(shadows, line)
		default:
			lines = append(lines, line)
		}
	}
	if len(lines)+len(heights)+len(shadows)+len(taken) == 0 {
		return false
	}
	s := root.themeSheet()
	if s == nil {
		s = root
	}
	const why = "/* What Tailwind 4 has other values for. Without a line, its new one counts */"
	if len(lines) > 0 {
		s.AddTheme("", append([]string{why}, lines...))
	}
	if len(heights) > 0 {
		s.AddTheme("", append([]string{
			"/*",
			"  A text with a size and no line height of its own, such as text-[14px], had that of the text",
			"  around it. In Tailwind 4 that is a multiple of the size.",
			"*/",
		}, heights...))
	}
	if len(shadows) > 0 { // Tailwind 4 draws none for two in a variable
		if len(lines) == 0 {
			shadows = append([]string{why}, shadows...)
		}
		s.AddTheme(" inline", shadows)
	}
	if len(taken) > 0 {
		s.AddTheme(" inline reference", append([]string{"/* The project has variables with these names, which are for something else */"}, taken...))
	}
	u.texts[s.File].New = s.String()
	return true
}
