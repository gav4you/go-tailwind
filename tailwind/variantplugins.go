package tailwind

// Port of variantPlugins in tailwindcss src/corePlugins.js (MIT).

import (
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// removeAlphaVariables (util/removeAlphaVariables.js).
func removeAlphaVariables(container *Node, toRemove []string) {
	var decls []*Node
	container.WalkDecls(func(d *Node) { decls = append(decls, d) })
	for _, d := range decls {
		if containsStr(toRemove, d.Prop) {
			d.Remove()
			continue
		}
		for _, v := range toRemove {
			if strings.Contains(d.Value, "/ var("+v+")") {
				d.Value = strings.Replace(d.Value, "/ var("+v+")", "", 1)
			} else if strings.Contains(d.Value, "/ var("+v+", 1)") {
				d.Value = strings.Replace(d.Value, "/ var("+v+", 1)", "", 1)
			}
		}
	}
}

func fixedFormat(f string) VariantFunc {
	return func(*VariantCtx) (string, []string, bool) { return f, nil, false }
}

func addContentVariant(name, format string) func(api *PluginAPI) {
	return func(api *PluginAPI) {
		api.AddVariantFunc(name, func(v *VariantCtx) (string, []string, bool) {
			v.api.clone.WalkRules(func(r *Node) {
				found := false
				r.WalkDecls(func(d *Node) {
					if d.Prop == "content" {
						found = true
					}
				})
				if !found {
					r.Prepend(NewDecl("content", "var(--tw-content)"))
				}
			})
			return format, nil, false
		})
	}
}

// pseudoState is a pseudo-class variant value: a format string or a function.
type pseudoState struct {
	name   string
	format string
	fn     func(v *VariantCtx) string
}

var supportsRawRe = lazyregexp.New(jsRe(`^[\w-]*\s*\(`))
var supportsOpRe = lazyregexp.New(`\b(and|or|not)\b`)

var variantPlugins = map[string]Plugin{
	"childVariant": func(api *PluginAPI) { api.AddVariant("*", "& > *") },
	"pseudoElementVariants": func(api *PluginAPI) {
		api.AddVariant("first-letter", "&::first-letter")
		api.AddVariant("first-line", "&::first-line")
		api.AddVariantFunc("marker",
			func(v *VariantCtx) (string, []string, bool) {
				removeAlphaVariables(v.api.clone, []string{"--tw-text-opacity"})
				return "& *::marker", nil, false
			},
			func(v *VariantCtx) (string, []string, bool) {
				removeAlphaVariables(v.api.clone, []string{"--tw-text-opacity"})
				return "&::marker", nil, false
			})
		api.AddVariant("selection", "& *::selection", "&::selection")
		api.AddVariant("file", "&::file-selector-button")
		api.AddVariant("placeholder", "&::placeholder")
		api.AddVariant("backdrop", "&::backdrop")
		addContentVariant("before", "&::before")(api)
		addContentVariant("after", "&::after")(api)
	},
	"pseudoClassVariants": pseudoClassVariants,
	"directionVariants": func(api *PluginAPI) {
		api.AddVariant("ltr", `&:where([dir="ltr"], [dir="ltr"] *)`)
		api.AddVariant("rtl", `&:where([dir="rtl"], [dir="rtl"] *)`)
	},
	"reducedMotionVariants": func(api *PluginAPI) {
		api.AddVariant("motion-safe", "@media (prefers-reduced-motion: no-preference)")
		api.AddVariant("motion-reduce", "@media (prefers-reduced-motion: reduce)")
	},
	"darkVariants":   darkVariants,
	"printVariant":   func(api *PluginAPI) { api.AddVariant("print", "@media print") },
	"screenVariants": screenVariants,
	"supportsVariants": func(api *PluginAPI) {
		api.MatchVariant("supports", func(value any, _ any, _ *VariantCtx) (string, []string, bool) {
			check := jsString(value)
			if !strings.HasPrefix(check, "--") {
				check = normalize(check, "")
			}
			isRaw := supportsRawRe.MatchString(check)
			if isRaw {
				check = supportsOpRe.ReplaceAllString(check, " $1 ")
				return "@supports " + check, nil, false
			}
			if !strings.Contains(check, ":") {
				check = check + ": var(--tw)"
			}
			if !(strings.HasPrefix(check, "(") && strings.HasSuffix(check, ")")) {
				check = "(" + check + ")"
			}
			return "@supports " + check, nil, false
		}, &VariantOptions{Values: themeObjOrEmpty(api, "supports")})
	},
	"hasVariants": func(api *PluginAPI) {
		noPrefix := &VariantOptions{Values: emptyObj(), noPrefix: true}
		api.MatchVariant("has", func(value any, _ any, _ *VariantCtx) (string, []string, bool) {
			return "&:has(" + normalize(jsString(value), "") + ")", nil, false
		}, noPrefix)
		for _, gp := range [][2]string{{"group", " &"}, {"peer", " ~ &"}} {
			gp := gp
			api.MatchVariant(gp[0]+"-has", func(value any, modifier any, _ *VariantCtx) (string, []string, bool) {
				m := ""
				if modifier != nil && jsString(modifier) != "" {
					m = `\/` + jsString(modifier)
				}
				return ":merge(" + api.Prefix("."+gp[0]) + m + "):has(" + normalize(jsString(value), "") + ")" + gp[1], nil, false
			}, &VariantOptions{Values: emptyObj(), noPrefix: true})
		}
	},
	"ariaVariants": func(api *PluginAPI) { attrVariants(api, "aria") },
	"dataVariants": func(api *PluginAPI) { attrVariants(api, "data") },
	"orientationVariants": func(api *PluginAPI) {
		api.AddVariant("portrait", "@media (orientation: portrait)")
		api.AddVariant("landscape", "@media (orientation: landscape)")
	},
	"prefersContrastVariants": func(api *PluginAPI) {
		api.AddVariant("contrast-more", "@media (prefers-contrast: more)")
		api.AddVariant("contrast-less", "@media (prefers-contrast: less)")
	},
	"forcedColorsVariants": func(api *PluginAPI) {
		api.AddVariant("forced-colors", "@media (forced-colors: active)")
	},
}

func themeObjOrEmpty(api *PluginAPI, key string) *Obj {
	if o := api.ThemeObj(key); o != nil {
		return o
	}
	return emptyObj()
}

func attrVariants(api *PluginAPI, kind string) {
	values := themeObjOrEmpty(api, kind)
	attr := func(value any) string {
		return "[" + kind + "-" + normalizeAttributeSelectors(normalize(jsString(value), "")) + "]"
	}
	api.MatchVariant(kind, func(value any, _ any, _ *VariantCtx) (string, []string, bool) {
		return "&" + attr(value), nil, false
	}, &VariantOptions{Values: values})
	for _, gp := range [][2]string{{"group", " &"}, {"peer", " ~ &"}} {
		gp := gp
		api.MatchVariant(gp[0]+"-"+kind, func(value any, modifier any, _ *VariantCtx) (string, []string, bool) {
			if modifier != nil && jsString(modifier) != "" {
				return ":merge(." + gp[0] + `\/` + jsString(modifier) + ")" + attr(value) + gp[1], nil, false
			}
			return ":merge(." + gp[0] + ")" + attr(value) + gp[1], nil, false
		}, &VariantOptions{Values: values})
	}
}

func pseudoClassVariants(api *PluginAPI) {
	hover := "&:hover"
	if api.ctx.cfg.flagEnabled("hoverOnlyWhenSupported") {
		hover = "@media (hover: hover) and (pointer: fine) { &:hover }"
	}
	visited := func(v *VariantCtx) string {
		removeAlphaVariables(v.api.clone, []string{"--tw-text-opacity", "--tw-border-opacity", "--tw-bg-opacity"})
		return "&:visited"
	}
	plain := func(n string) pseudoState { return pseudoState{name: n, format: "&:" + n} }
	states := []pseudoState{
		{name: "first", format: "&:first-child"},
		{name: "last", format: "&:last-child"},
		{name: "only", format: "&:only-child"},
		{name: "odd", format: "&:nth-child(odd)"},
		{name: "even", format: "&:nth-child(even)"},
		plain("first-of-type"), plain("last-of-type"), plain("only-of-type"),
		{name: "visited", fn: visited},
		plain("target"),
		{name: "open", format: "&[open]"},
		plain("default"), plain("checked"), plain("indeterminate"), plain("placeholder-shown"), plain("autofill"),
		plain("optional"), plain("required"), plain("valid"), plain("invalid"), plain("in-range"), plain("out-of-range"),
		plain("read-only"),
		plain("empty"),
		plain("focus-within"),
		{name: "hover", format: hover},
		plain("focus"), plain("focus-visible"), plain("active"), plain("enabled"), plain("disabled"),
	}
	values := emptyObj()
	for _, s := range states {
		s := s
		values.Set(s.name, s)
		api.AddVariantFunc(s.name, func(v *VariantCtx) (string, []string, bool) {
			if s.fn != nil {
				return s.fn(v), nil, false
			}
			return s.format, nil, false
		})
	}
	for _, gp := range [][2]string{{"group", " &"}, {"peer", " ~ &"}} {
		gp := gp
		api.MatchVariant(gp[0], func(value any, modifier any, v *VariantCtx) (string, []string, bool) {
			var raw string
			switch x := value.(type) {
			case pseudoState:
				if x.fn != nil {
					raw = x.fn(v)
				} else {
					raw = x.format
				}
			default:
				raw = jsString(value)
			}
			result := normalize(raw, "")
			if !strings.Contains(result, "&") {
				result = "&" + result
			}
			a := ":merge(" + api.Prefix("."+gp[0]) + ")"
			if modifier != nil && jsString(modifier) != "" {
				a = ":merge(" + api.Prefix("."+gp[0]) + `\/` + escapeClassName(jsString(modifier)) + ")"
			}
			b := gp[1]
			start, end := -1, -1
			quotes := 0
			for i := 0; i < len(result); i++ {
				c := result[i]
				if c == '&' {
					start = i
				} else if c == '\'' || c == '"' {
					quotes++
				} else if start != -1 && c == ' ' && quotes == 0 {
					end = i
				}
			}
			if start != -1 && end == -1 {
				end = len(result)
			}
			// The space can be before the last &, as in group-[&_&]
			return result[:start] + a + result[start+1:max(start+1, end)] + b + result[end:], nil, false
		}, &VariantOptions{Values: values, noPrefix: true})
	}
}

// darkMode returns the strategy that the darkMode setting names and the selector
// that follows it, which can also be a list, or a JSFunc after "variant".
func (c *Config) darkMode() (mode, selector any) {
	mode, selector = c.DarkMode, ".dark"
	switch m := mode.(type) {
	case nil:
		mode = "media"
	case []any:
		mode, _ = lookupPath(m, []string{"0"})
		if s, _ := lookupPath(m, []string{"1"}); s != nil {
			selector = s
		}
	}
	return mode, selector
}

func darkVariants(api *PluginAPI) {
	mode, selector := api.ctx.cfg.darkMode()
	switch mode {
	case false, "media":
		api.AddVariant("dark", "@media (prefers-color-scheme: dark)")
		return
	case "selector", "class", "variant":
	default:
		return
	}
	var formats []string
	switch s := selector.(type) {
	case string:
		formats = []string{s}
	case []any:
		for _, f := range s {
			f, ok := f.(string)
			if !ok {
				fail("config: the list in darkMode can only have strings")
			}
			formats = append(formats, f)
		}
	case JSFunc:
		if mode == "variant" {
			api.addVariantJS(jsArgs{"addVariant", []any{"dark", s}})
			return
		}
		fail("config: darkMode can have a function after \"variant\", not after %q", mode)
	default:
		fail("config: darkMode needs a selector after %q", mode)
	}
	switch list := strings.Join(formats, ","); mode {
	case "selector":
		api.AddVariant("dark", "&:where("+list+", "+list+" *)")
	case "class":
		api.AddVariant("dark", "&:is("+list+" *)")
	case "variant":
		for _, f := range formats {
			if f == ".dark" || !strings.Contains(f, "&") {
				return // newConfig warns
			}
		}
		api.AddVariant("dark", formats...)
	}
}

var trailingNonDigitRe = lazyregexp.New(`(\D+)$`)

func screenVariants(api *PluginAPI) {
	raw := api.Theme("screens")
	areSimple := true
	for _, kv := range forIn(raw) {
		if _, ok := kv.v.(string); !ok {
			areSimple = false
		}
	}
	screens := normalizeScreens(raw)
	units := map[string]bool{}
	unitOf := func(v string) string {
		if m := trailingNonDigitRe.FindStringSubmatch(v); m != nil {
			return m[1]
		}
		return "(none)"
	}
	for _, s := range screens {
		for _, v := range s.values {
			for _, width := range []any{v.min, v.max} {
				if width == nil {
					continue
				}
				str, ok := width.(string)
				if !ok {
					fail("config: the width %s of the screen %q is not a string, such as \"640px\"", jsString(width), s.name)
				}
				units[unitOf(str)] = true
			}
		}
	}
	consistent := len(units) <= 1
	canUseUnits := func(v string) bool {
		units[unitOf(v)] = true
		return len(units) == 1
	}
	build := func(typ string) func(value any, _ any, _ *VariantCtx) (string, []string, bool) {
		return func(value any, _ any, _ *VariantCtx) (string, []string, bool) {
			if !areSimple || !consistent {
				return "", []string{}, false
			}
			if s, ok := value.(string); ok && !canUseUnits(s) {
				return "", []string{}, false
			}
			s, _ := toScreen(value, typ)
			return "", []string{"@media " + buildMediaQuery([]*screen{s})}, false
		}
	}
	maxValues := emptyObj()
	if areSimple {
		for _, s := range screens {
			if ok, _ := isScreenSortable(s); !ok {
				continue
			}
			c := *s
			c.not = s.values[0].max == nil // max-sm is below sm
			maxValues.Set(s.name, &c)
		}
	}
	sortFor := func(typ string) func(a, b VariantValue) int {
		return func(a, b VariantValue) int { return compareScreens(typ, a.Value, b.Value) }
	}
	api.MatchVariant("max", build("max"), &VariantOptions{Values: maxValues, Sort: sortFor("max")})
	// Screens and min-* are sorted together when they can be.
	var screenSort func(a, b VariantValue) int
	if areSimple && consistent {
		screenSort = sortFor("min")
	}
	for _, s := range screens {
		api.addVariantOpts(s.name, &VariantOptions{id: "min-screens", value: s, Sort: screenSort}, "@media "+buildMediaQuery([]*screen{s}))
	}
	api.MatchVariant("min", build("min"), &VariantOptions{id: "min-screens", Sort: sortFor("min")})
}
