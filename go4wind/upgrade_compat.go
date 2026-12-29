package go4wind

import (
	"cmp"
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
  button:not(:disabled),
  [role="button"]:not(:disabled) {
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
			if c.names.IsInline(name) && (c.rules.Config == nil || !strings.Contains(c.rules.Config.Theme, name+":")) {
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
	if m := ringColor.FindStringSubmatch(c.before); m != nil && any(ringWidth.MatchString) && c.names.Variable("ringColor.DEFAULT") == "" {
		c.rules.Theme = append(c.rules.Theme, "/* A ring without a color was blue in Tailwind 3 */", "--default-ring-color: "+strings.TrimSpace(m[1])+";")
	}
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
	if c.theme == "" || u.uo.likeTailwind {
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
	if len(lines) == 0 || s == nil {
		return false
	}
	s.AddTheme("", append([]string{"/* What the config had in Tailwind 3, and does not have in Tailwind 4 */"}, lines...))
	u.texts[s.File].New = s.String()
	return true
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
	inRules := variableLine.ReplaceAllString(css, "")
	var lines, shadows, taken []string
	for _, v := range names.OldValues() {
		line := v.Name + ": " + v.Old + ";"
		switch {
		case v.Taken:
			name := lead + strings.TrimPrefix(v.Name, "--")
			if own := u.variables[name]; strings.Contains(css, "var("+name) && !(len(own) == 1 && look.IsSame(own[0], v.Old)) {
				taken = append(taken, line)
			}
		// A plugin can have written the value into its rules
		case !isUsed[v.Name] && !strings.Contains(inRules, v.Now) && !c.mayRead(v.Name), strings.HasSuffix(v.Name, "--line-height"):
		case strings.HasPrefix(v.Name, "--drop-shadow"):
			shadows = append(shadows, line)
		default:
			lines = append(lines, line)
		}
	}
	if len(lines)+len(shadows)+len(taken) == 0 {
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
	if len(shadows) > 0 { // Tailwind 4 draws none for two in a variable
		if len(lines) == 0 {
			shadows = append([]string{why}, shadows...)
		}
		s.AddTheme(" inline", shadows)
	}
	if len(taken) > 0 {
		s.AddTheme(" inline", append([]string{"/* The project has variables with these names, which are for something else */"}, taken...))
	}
	u.texts[s.File].New = s.String()
	return true
}
