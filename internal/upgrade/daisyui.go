package upgrade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// DaisyUI changes the class names of daisyUI 4, which is for Tailwind 3, to those of daisyUI
// 5: https://daisyui.com/docs/upgrade/.
type DaisyUI struct {
	Prefix    string // of Tailwind: "tw-"
	Own       string // the option prefix of daisyUI
	Separator string
	// Has reports whether Tailwind 3 has made CSS for a class.
	Has func(class string) bool
}

// daisyUINames are the classes with something else in their place that looks the same, or as
// daisyUI 5 has it.
var daisyUINames = map[string]string{
	"btm-nav":             "§dock",
	"btm-nav-label":       "§dock-label",
	"btm-nav-xs":          "§dock-xs",
	"btm-nav-sm":          "§dock-sm",
	"btm-nav-md":          "§dock-md",
	"btm-nav-lg":          "§dock-lg",
	"card-bordered":       "§card-border",
	"card-compact":        "§card-sm",
	"card-normal":         "§card-md",
	"tabs-bordered":       "§tabs-border",
	"tabs-boxed":          "§tabs-box",
	"tabs-lifted":         "§tabs-lift",
	"form-control":        "flex flex-col",
	"label-text":          "text-sm text-base-content",
	"label-text-alt":      "text-xs text-base-content",
	"file-input-bordered": "", // all of them have a border now
	"input-bordered":      "",
	"select-bordered":     "",
	"textarea-bordered":   "",
	"no-animation":        "",
	"menu-compact":        "§menu-sm",
	"menu-normal":         "§menu-md",
	"table-compact":       "§table-sm",
	"table-normal":        "§table-md",
	"drawer-mobile":       "lg:§drawer-open",
}

// daisyUIGone are those that need somebody to look at the page.
var daisyUIGone = map[string]string{
	"artboard":             "",
	"artboard-demo":        "",
	"artboard-horizontal":  "",
	"btn-group":            "join, with join-item for each button",
	"btn-group-horizontal": "join-horizontal, with join-item for each button",
	"btn-group-vertical":   "join-vertical, with join-item for each button",
	"input-group":          "join, with join-item for each part",
	"input-group-vertical": "join-vertical, with join-item for each part",
	"mask-parallelogram":   "",
	"mask-parallelogram-2": "",
	"mask-parallelogram-3": "",
	"mask-parallelogram-4": "",
	"phone-1":              "",
	"phone-2":              "",
	"phone-3":              "",
	"phone-4":              "",
	"phone-5":              "",
	"phone-6":              "",
	"tab-bordered":         "tabs-border for the whole row",
	"tab-lifted":           "tabs-lift for the whole row",
}

var daisyUICorners = lazyregexp.New(`^(rounded(?:-[a-z]{1,2})?)-(btn|badge)$`)

// Upgrade is for [Element].
func (d *DaisyUI) Upgrade(classes []*Class, note func(c *Class, message string)) {
	has := func(name string) bool {
		return slices.ContainsFunc(classes, func(c *Class) bool { _, bare, ok := d.split(c.Name); return ok && bare == name })
	}
	for _, c := range classes {
		variants, name, ok := d.split(c.Name)
		if !ok {
			continue
		}
		if m := daisyUICorners.FindStringSubmatch(name); m != nil {
			c.Replace(variants + d.Prefix + m[1] + map[string]string{"btn": "-field", "badge": "-selector"}[m[2]])
			continue
		}
		now, isRenamed := daisyUINames[name]
		instead, isGone := daisyUIGone[name]
		switch {
		case (name == "online" || name == "offline" || name == "placeholder") && has("avatar"):
			now, isRenamed = "§avatar-"+name, true
		case name == "hover" && c.Tag == "tr":
			now, isRenamed = "hover:bg-base-300", true
		case (name == "active" || name == "disabled") && d.Has(c.Name):
			dock := ""
			if name == "active" {
				dock = ", and in a dock " + d.Own + "dock-active"
			}
			note(c, "in a menu of daisyUI 5 this is "+d.Own+"menu-"+name+dock)
			continue
		case name == "footer" && !has("footer-center") && !has("footer-horizontal") && d.Has(c.Name):
			now, isRenamed = "§footer md:§footer-horizontal", true
		}
		if name == "filter" {
			// It is a component of version 5, and in Tailwind blur-sm and the like need no filter
			// beside them since version 3
			c.Replace("")
			continue
		}
		switch {
		case !isRenamed && !isGone || !d.Has(c.Name) && name != "hover":
		case isRenamed:
			names := strings.Fields(now)
			for i, name := range names {
				inner, name := CutVariants(name, ":")
				inner = strings.ReplaceAll(inner, ":", d.Separator)
				name, isOwn := strings.CutPrefix(name, "§")
				if isOwn {
					name = d.Own + name
				}
				names[i] = variants + inner + d.Prefix + name
			}
			c.Replace(strings.Join(names, " "))
		case instead == "":
			note(c, "daisyUI 5 has no "+c.Name)
		default:
			note(c, "daisyUI 5 has no "+c.Name+", but "+instead)
		}
	}
}

// split cuts a class of daisyUI into its variants and the name without prefixes.
func (d *DaisyUI) split(class string) (variants, name string, ok bool) {
	variants, name = CutVariants(class, d.Separator)
	name, ok = strings.CutPrefix(strings.TrimPrefix(name, "!"), d.Prefix)
	if own, has := strings.CutPrefix(name, d.Own); has {
		name = own
	} else if !daisyUICorners.MatchString(name) {
		return "", "", false
	}
	return variants, name, ok
}

// CutVariants cuts a class name before the last separator that is not in brackets.
func CutVariants(class, separator string) (variants, name string) {
	depth, end := 0, 0
	for i := 0; i < len(class); i++ {
		switch c := class[i]; {
		case c == '\\':
			i++
		case c == '[' || c == '(':
			depth++
		case c == ']' || c == ')':
			depth--
		case depth == 0 && strings.HasPrefix(class[i:], separator):
			i += len(separator) - 1
			end = i + 1
		}
	}
	return class[:end], class[end:]
}
