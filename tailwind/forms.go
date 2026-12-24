package tailwind

// Ports of @tailwindcss/forms 0.5.11 (MIT, Tailwind Labs, Inc.) and of
// mini-svg-data-uri 1.4.4 (MIT, Taylor Hunt), which it uses.

import (
	"fmt"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// formsRule is styles for elements (base) and for classes; class is empty
// where only elements get them.
type formsRule struct {
	base, class []string
	styles      *Obj
}

// formsPlugin is @tailwindcss/forms. The option strategy is "base" (styles
// for the elements themselves) or "class" (.form-input and so on); without it
// the plugin adds both.
func formsPlugin(options *Obj) (*PluginDef, error) {
	strategy, _ := options.Get("strategy")
	return &PluginDef{Handler: func(api *PluginAPI) {
		rules := formsRules(api)
		styles := func(selectors func(r formsRule) []string) (out []*Obj) {
			for _, r := range rules {
				if s := selectors(r); s != nil {
					out = append(out, NewObj(strings.Join(s, ","), r.styles))
				}
			}
			return out
		}
		if strategy == nil || strategy == "base" {
			api.AddBase(styles(func(r formsRule) []string { return r.base }))
		}
		if strategy == nil || strategy == "class" {
			api.AddComponents(styles(func(r formsRule) []string { return r.class }), nil)
		}
	}}, nil
}

func formsRules(api *PluginAPI) []formsRule {
	const grayPath, bluePath = "colors.gray.500", "colors.blue.600"
	gray, blue := api.color("gray", "500"), api.color("blue", "600")
	theme := func(path, def string) string {
		s, ok := api.Theme(path, def).(string)
		if !ok {
			fail("@tailwindcss/forms: theme('%s') is not a colour", path)
		}
		return s
	}
	color := func(path, def, opacity string) string {
		return strings.Replace(theme(path, def), "<alpha-value>", "var("+opacity+", 1)", 1)
	}
	// An image cannot use the variables of the page.
	chevron := theme(grayPath, gray)
	if chevron == "" || strings.Contains(chevron, "var(") {
		chevron = gray
	}
	chevron = strings.Replace(chevron, "<alpha-value>", "1", 1)
	svg := func(s string) string { return `url("` + svgToDataURI(s) + `")` }
	ring := func(offset, width string) []any {
		return []any{
			"outline", "2px solid transparent",
			"outline-offset", "2px",
			"--tw-ring-inset", "var(--tw-empty,/*!*/ /*!*/)",
			"--tw-ring-offset-width", offset,
			"--tw-ring-offset-color", "#fff",
			"--tw-ring-color", color(bluePath, blue, "--tw-ring-opacity"),
			"--tw-ring-offset-shadow", "var(--tw-ring-inset) 0 0 0 var(--tw-ring-offset-width) var(--tw-ring-offset-color)",
			"--tw-ring-shadow", "var(--tw-ring-inset) 0 0 0 calc(" + width + " + var(--tw-ring-offset-width)) var(--tw-ring-color)",
			"box-shadow", "var(--tw-ring-offset-shadow), var(--tw-ring-shadow), var(--tw-shadow)",
		}
	}
	each := func(selector string, suffixes ...string) (out []string) {
		for _, s := range suffixes {
			out = append(out, selector+s)
		}
		return out
	}
	dateParts := []string{"", "-year-field", "-month-field", "-day-field", "-hour-field", "-minute-field", "-second-field", "-millisecond-field", "-meridiem-field"}
	forcedColors := NewObj("appearance", "auto")

	// The sizes are those of Tailwind's default theme, whatever the project's
	// own theme says.
	return []formsRule{
		{
			[]string{
				"input:where([type='text'])", "input:where(:not([type]))", "input:where([type='email'])",
				"input:where([type='url'])", "input:where([type='password'])", "input:where([type='number'])",
				"input:where([type='date'])", "input:where([type='datetime-local'])", "input:where([type='month'])",
				"input:where([type='search'])", "input:where([type='tel'])", "input:where([type='time'])",
				"input:where([type='week'])", "select:where([multiple])", "textarea", "select",
			},
			[]string{".form-input", ".form-textarea", ".form-select", ".form-multiselect"},
			NewObj(
				"appearance", "none",
				"background-color", "#fff",
				"border-color", color(grayPath, gray, "--tw-border-opacity"),
				"border-width", "1px",
				"border-radius", "0px",
				"padding-top", "0.5rem",
				"padding-right", "0.75rem",
				"padding-bottom", "0.5rem",
				"padding-left", "0.75rem",
				"font-size", "1rem",
				"line-height", "1.5rem",
				"--tw-shadow", "0 0 #0000",
				"&:focus", NewObj(append(ring("0px", "1px"), "border-color", color(bluePath, blue, "--tw-border-opacity"))...),
			),
		},
		{
			[]string{"input::placeholder", "textarea::placeholder"},
			[]string{".form-input::placeholder", ".form-textarea::placeholder"},
			NewObj("color", color(grayPath, gray, "--tw-text-opacity"), "opacity", "1"),
		},
		{
			[]string{"::-webkit-datetime-edit-fields-wrapper"},
			[]string{".form-input::-webkit-datetime-edit-fields-wrapper"},
			NewObj("padding", "0"),
		},
		{ // https://bugs.webkit.org/show_bug.cgi?id=198959
			[]string{"::-webkit-date-and-time-value"},
			[]string{".form-input::-webkit-date-and-time-value"},
			NewObj("min-height", "1.5em"),
		},
		{ // Safari on iOS centres these.
			[]string{"::-webkit-date-and-time-value"},
			[]string{".form-input::-webkit-date-and-time-value"},
			NewObj("text-align", "inherit"),
		},
		{ // Safari on macOS adds space below a block of these.
			[]string{"::-webkit-datetime-edit"},
			[]string{".form-input::-webkit-datetime-edit"},
			NewObj("display", "inline-flex"),
		},
		{ // https://github.com/tailwindlabs/tailwindcss-forms/issues/95
			each("::-webkit-datetime-edit", dateParts...),
			each(".form-input::-webkit-datetime-edit", dateParts...),
			NewObj("padding-top", 0, "padding-bottom", 0),
		},
		{
			[]string{"select"},
			[]string{".form-select"},
			NewObj(
				"background-image", svg(`<svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 20 20"><path stroke="`+chevron+`" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M6 8l4 4 4-4"/></svg>`),
				"background-position", "right 0.5rem center",
				"background-repeat", "no-repeat",
				"background-size", "1.5em 1.5em",
				"padding-right", "2.5rem",
				"print-color-adjust", "exact",
			),
		},
		{
			[]string{"select:where([multiple])", `select:where([size]:not([size="1"]))`},
			[]string{`.form-select:where([size]:not([size="1"]))`},
			NewObj(
				"background-image", "initial",
				"background-position", "initial",
				"background-repeat", "unset",
				"background-size", "initial",
				"padding-right", "0.75rem",
				"print-color-adjust", "unset",
			),
		},
		{
			[]string{"input:where([type='checkbox'])", "input:where([type='radio'])"},
			[]string{".form-checkbox", ".form-radio"},
			NewObj(
				"appearance", "none",
				"padding", "0",
				"print-color-adjust", "exact",
				"display", "inline-block",
				"vertical-align", "middle",
				"background-origin", "border-box",
				"user-select", "none",
				"flex-shrink", "0",
				"height", "1rem",
				"width", "1rem",
				"color", color(bluePath, blue, "--tw-text-opacity"),
				"background-color", "#fff",
				"border-color", color(grayPath, gray, "--tw-border-opacity"),
				"border-width", "1px",
				"--tw-shadow", "0 0 #0000",
			),
		},
		{
			[]string{"input:where([type='checkbox'])"},
			[]string{".form-checkbox"},
			NewObj("border-radius", "0px"),
		},
		{
			[]string{"input:where([type='radio'])"},
			[]string{".form-radio"},
			NewObj("border-radius", "100%"),
		},
		{
			[]string{"input:where([type='checkbox']):focus", "input:where([type='radio']):focus"},
			[]string{".form-checkbox:focus", ".form-radio:focus"},
			NewObj(ring("2px", "2px")...),
		},
		{
			[]string{"input:where([type='checkbox']):checked", "input:where([type='radio']):checked"},
			[]string{".form-checkbox:checked", ".form-radio:checked"},
			NewObj(
				"border-color", "transparent",
				"background-color", "currentColor",
				"background-size", "100% 100%",
				"background-position", "center",
				"background-repeat", "no-repeat",
			),
		},
		{
			[]string{"input:where([type='checkbox']):checked"},
			[]string{".form-checkbox:checked"},
			NewObj(
				"background-image", svg(`<svg viewBox="0 0 16 16" fill="white" xmlns="http://www.w3.org/2000/svg"><path d="M12.207 4.793a1 1 0 010 1.414l-5 5a1 1 0 01-1.414 0l-2-2a1 1 0 011.414-1.414L6.5 9.086l4.293-4.293a1 1 0 011.414 0z"/></svg>`),
				"@media (forced-colors: active) ", forcedColors,
			),
		},
		{
			[]string{"input:where([type='radio']):checked"},
			[]string{".form-radio:checked"},
			NewObj(
				"background-image", svg(`<svg viewBox="0 0 16 16" fill="white" xmlns="http://www.w3.org/2000/svg"><circle cx="8" cy="8" r="3"/></svg>`),
				"@media (forced-colors: active) ", forcedColors,
			),
		},
		{
			append(each("input:where([type='checkbox']):checked", ":hover", ":focus"), each("input:where([type='radio']):checked", ":hover", ":focus")...),
			append(each(".form-checkbox:checked", ":hover", ":focus"), each(".form-radio:checked", ":hover", ":focus")...),
			NewObj("border-color", "transparent", "background-color", "currentColor"),
		},
		{
			[]string{"input:where([type='checkbox']):indeterminate"},
			[]string{".form-checkbox:indeterminate"},
			NewObj(
				"background-image", svg(`<svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 16 16"><path stroke="white" stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 8h8"/></svg>`),
				"border-color", "transparent",
				"background-color", "currentColor",
				"background-size", "100% 100%",
				"background-position", "center",
				"background-repeat", "no-repeat",
				"@media (forced-colors: active) ", forcedColors,
			),
		},
		{
			each("input:where([type='checkbox']):indeterminate", ":hover", ":focus"),
			each(".form-checkbox:indeterminate", ":hover", ":focus"),
			NewObj("border-color", "transparent", "background-color", "currentColor"),
		},
		{
			[]string{"input:where([type='file'])"}, nil,
			NewObj(
				"background", "unset",
				"border-color", "inherit",
				"border-width", "0",
				"border-radius", "0",
				"padding", "0",
				"font-size", "unset",
				"line-height", "inherit",
			),
		},
		{
			[]string{"input:where([type='file']):focus"}, nil,
			NewObj("outline", []any{"1px solid ButtonText", "1px auto -webkit-focus-ring-color"}),
		},
	}
}

// ---- mini-svg-data-uri ----

// svgToDataURI writes an SVG image as a data: URI, escaping no more than it
// has to.
func svgToDataURI(svg string) string {
	svg = strings.Join(strings.FieldsFunc(strings.TrimPrefix(svg, "\ufeff"), func(r rune) bool { return r < 0x10000 && isJSSpace(uint16(r)) }), " ")
	svg = hexWordRe.ReplaceAllStringFunc(svg, func(s string) string {
		hex := strings.ToLower(s[1:])
		switch {
		case len(hex) == 4 && hex[3] == 'f', len(hex) == 8 && hex[6:] == "ff":
			hex = hex[:len(hex)/4*3] // opaque
		}
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if name, ok := shortColorNames[hex]; ok {
			return name
		}
		return s
	})
	svg = strings.ReplaceAll(svg, `"`, "'")
	var b strings.Builder
	b.WriteString("data:image/svg+xml,")
	for i := 0; i < len(svg); i++ {
		c := svg[i]
		if isJSWord(uint16(c)) || strings.IndexByte("-.!~*'() =:/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02x", c)
		}
	}
	return b.String()
}

var hexWordRe = lazyregexp.New(`#\w+`)

// shortColorNames are the colours whose name is shorter than their hex code
// with %23 for the #.
var shortColorNames = map[string]string{
	"00ffff": "aqua", "f0ffff": "azure", "f5f5dc": "beige", "ffe4c4": "bisque", "000000": "black",
	"0000ff": "blue", "a52a2a": "brown", "ff7f50": "coral", "fff8dc": "cornsilk", "dc143c": "crimson",
	"00008b": "darkblue", "008b8b": "darkcyan", "a9a9a9": "darkgrey", "8b0000": "darkred",
	"ff1493": "deeppink", "696969": "dimgrey", "ffd700": "gold", "008000": "green", "808080": "grey",
	"f0fff0": "honeydew", "ff69b4": "hotpink", "4b0082": "indigo", "fffff0": "ivory", "f0e68c": "khaki",
	"e6e6fa": "lavender", "00ff00": "lime", "faf0e6": "linen", "800000": "maroon", "ffe4b5": "moccasin",
	"000080": "navy", "fdf5e6": "oldlace", "808000": "olive", "ffa500": "orange", "da70d6": "orchid",
	"cd853f": "peru", "ffc0cb": "pink", "dda0dd": "plum", "800080": "purple", "ff0000": "red",
	"fa8072": "salmon", "2e8b57": "seagreen", "fff5ee": "seashell", "a0522d": "sienna", "c0c0c0": "silver",
	"87ceeb": "skyblue", "fffafa": "snow", "d2b48c": "tan", "008080": "teal", "d8bfd8": "thistle",
	"ff6347": "tomato", "ee82ee": "violet", "f5deb3": "wheat", "ffffff": "white",
}
