package go4wind

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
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
	if border := defaultOf(c.cfg.Theme, "borderColor"); !strings.EqualFold(border, "currentColor") {
		if c.names.Variable("borderColor.DEFAULT") == "" {
			border = "var(--color-gray-200, currentcolor)"
		}
		add(borderVariables, cmp.Or(border, "currentcolor"))
	}
	if u.uo.likeTailwind {
		return
	}
	any := func(is func(text string) bool) bool {
		return slices.ContainsFunc(c.files, func(file string) bool { return is(u.texts[file].Old) })
	}
	if any(hasPlaceholder.MatchString) {
		color := "var(--color-gray-400, #9ca3af)"
		if c.names.Variable("colors.gray.400") == "" {
			color = "#9ca3af" // as in Tailwind 3 when the project has no such color
		}
		add(placeholderRule, color)
	}
	if any(hasButton.MatchString) {
		add(buttonRule, "")
	}
	if any(hasDialog.MatchString) {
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
	list("not ", c.cfg.Blocklist)
	for _, name := range []string{"separator", "corePlugins"} {
		value, ok := c.user.Get(name)
		switch o, _ := value.(*tailwind.Obj); {
		case !ok || name == "separator" && value == ":" || name == "corePlugins" && o != nil && !hasFalse(o):
		case name == "corePlugins" && o != nil && o.Len() == 1 && c.rules.NoPreflight:
		default:
			u.note(c.file, 0, 0, "has the setting %s, which Tailwind 4 doesn't have", name)
		}
	}
	if text, ok := c.cfg.Important.(string); ok {
		u.note(c.file, 0, 0, "has important: %q. For Tailwind 4, write %s { @tailwind utilities; } in a @layer utilities in place of the @import for the utilities", text, text)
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

// themeColors returns the variables with the colors of Tailwind 3 for those of the default
// palette that the new stylesheet uses, because they are other ones in Tailwind 4.
func themeColors(css string) (lines []string) {
	old := tailwind.Colors()
	seen := map[string]bool{}
	for _, m := range defaultColor.FindAllStringSubmatch(css, -1) {
		shade, _ := objectOf(old, m[2]).Get(m[3])
		if text, _ := shade.(string); text != "" && !seen[m[1]] && strings.HasPrefix(m[4], "oklch(") {
			seen[m[1]] = true
			lines = append(lines, fmt.Sprintf("%s: %s;", m[1], text))
		}
	}
	return lines
}

var defaultColor = lazyregexp.New(`(?m)^\s*(--(?:\w+-)?color-([a-z]+)-(\d+)):\s*([^;]+);`)
