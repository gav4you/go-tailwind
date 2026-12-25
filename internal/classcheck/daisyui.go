package classcheck

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// The classes that daisyUI had once and does not have any more. A project can
// still have them from an older version, and people write them from what they
// read about one.

// instead says what the next version of daisyUI has in place of a class.
type instead struct {
	class string // "" when there is nothing
	how   string // what to say of it when it is more than another name
}

const (
	inPlace = "which has %s in its place"
	forRow  = "which has %s for the whole row of tabs"
	enough  = "where %s is enough"
	border  = "where %s has a border without it"
)

var dropped = map[string]instead{
	// In version 3
	"drawer-mobile": {"lg:drawer-open", ""},
	"menu-compact":  {"menu-sm", ""},
	"menu-normal":   {"menu-md", ""},
	"table-compact": {"table-sm", ""},
	"table-normal":  {"table-md", ""},

	// In version 4
	"btn-group":            {"join", inPlace},
	"btn-group-horizontal": {"join-horizontal", inPlace},
	"btn-group-vertical":   {"join-vertical", inPlace},
	"input-group":          {"join", inPlace},
	"input-group-vertical": {"join-vertical", inPlace},
	"input-group-xs":       {},
	"input-group-sm":       {},
	"input-group-md":       {},
	"input-group-lg":       {},
	"tab-bordered":         {"tabs-bordered", forRow},
	"tab-lifted":           {"tabs-lifted", forRow},
	"tab-xs":               {"tabs-xs", forRow},
	"tab-sm":               {"tabs-sm", forRow},
	"tab-md":               {"tabs-md", forRow},
	"tab-lg":               {"tabs-lg", forRow},

	// In version 5
	"artboard":             {},
	"artboard-demo":        {},
	"artboard-horizontal":  {},
	"btm-nav":              {"dock", ""},
	"btm-nav-label":        {"dock-label", inPlace}, // it is only in the rule of dock
	"btm-nav-xs":           {"dock-xs", ""},
	"btm-nav-sm":           {"dock-sm", ""},
	"btm-nav-md":           {"dock-md", ""},
	"btm-nav-lg":           {"dock-lg", ""},
	"card-bordered":        {"card-border", ""},
	"card-compact":         {"card-sm", ""},
	"card-normal":          {"card-md", ""},
	"file-input-bordered":  {"file-input", border},
	"form-control":         {"fieldset", inPlace},
	"hover":                {"hover:bg-base-300", ""},
	"input-bordered":       {"input", border},
	"label-text":           {"label", enough},
	"label-text-alt":       {"label", enough},
	"mask-parallelogram":   {},
	"mask-parallelogram-2": {},
	"mask-parallelogram-3": {},
	"mask-parallelogram-4": {},
	"mask-square":          {},
	"no-animation":         {},
	"offline":              {"avatar-offline", ""},
	"online":               {"avatar-online", ""},
	"phone-1":              {},
	"phone-2":              {},
	"phone-3":              {},
	"phone-4":              {},
	"phone-5":              {},
	"phone-6":              {},
	"placeholder":          {"avatar-placeholder", ""},
	"select-bordered":      {"select", border},
	"tabs-bordered":        {"tabs-border", ""},
	"tabs-boxed":           {"tabs-box", ""},
	"tabs-lifted":          {"tabs-lift", ""},
	"textarea-bordered":    {"textarea", border},
}

// alone are the names that can be anything by themselves, with what they were for.
var alone = map[string]string{
	"hover":       Row,
	"offline":     "avatar",
	"online":      "avatar",
	"placeholder": "avatar",
	"phone-1":     "artboard",
	"phone-2":     "artboard",
	"phone-3":     "artboard",
	"phone-4":     "artboard",
	"phone-5":     "artboard",
	"phone-6":     "artboard",
}

// cornersRe matches the two sizes of corners that have another name in version 5.
var cornersRe = lazyregexp.New(`^(rounded(?:-[a-z]{1,2})?)-(btn|badge)$`)

// daisyUI judges a class that an older daisyUI had than the one that is loaded.
// others are as for Judge. ok is false for any other class.
func (c *Checker) daisyUI(class string, others []string) (f Finding, ok bool) {
	class, hasLead := strings.CutPrefix(class, c.lead)
	variants, name := c.cut(class)
	before, name, after := c.cutImportant(name)
	sign, bare, prefixed := c.unprefix(name)
	now, ok := dropped[bare]
	if m := cornersRe.FindStringSubmatch(bare); m != nil {
		now, ok = instead{m[1] + map[string]string{"btn": "-field", "badge": "-selector"}[m[2]], ""}, true
	}
	version, always := 4, "rounded-btn" // it is in the theme, whatever options daisyUI has
	if c.version == 4 {
		version, always = 5, "rounded-selector"
	}
	if !ok || !hasLead || sign != "" || prefixed != (c.prefix != "") || !c.has(c.full("", always)) {
		return f, false
	}
	full := func(class string) string { return c.lead + c.full("", class) }
	with := alone[bare]
	if with != "" && with != Row {
		with = full(with)
	}
	if with != "" && !slices.Contains(others, with) {
		return f, false
	}

	for !c.has(c.full("", now.class)) { // version 5 can have yet another name for it
		next, ok := dropped[now.class]
		if !ok {
			break
		}
		now.class = next.class
	}
	f = Finding{Likely: true, Reason: fmt.Sprintf("is not in daisyUI %d", version), Cause: Cause{Kind: Outdated, What: "daisyUI"}}
	if now.how != "" {
		f.Reason += ", " + fmt.Sprintf(now.how, `"`+full(now.class)+`"`)
	} else if s := c.join(variants, before+c.full("", now.class)+after); c.has(s) {
		f.Suggestions = c.withLead(s)
	}
	return f, true
}
