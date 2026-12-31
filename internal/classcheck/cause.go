package classcheck

import "strings"

// A Cause is what many findings can have in common. When somebody copies components
// without their theme, the same ten colours are missing in hundreds of places.
type Cause struct {
	Kind CauseKind
	// What is the part of the theme that lacks something, such as "color", or what
	// had the class in an older version, "Tailwind" or "daisyUI". For what is wrong
	// itself it is "class" or "variant".
	What string
	// Name is what differs from one finding to the next: the colour, the plugin, or
	// the class without its variants.
	Name string
}

// CauseKind says what has to be corrected.
type CauseKind int

const (
	NoCause    CauseKind = iota
	Wrong                // the class or its variant: there is none of that name
	ThemeLacks           // the theme, which has no Name
	NotLoaded            // the stylesheet or the config, which does not load the plugin
	NotRead              // the stylesheet, which does not name the config
	Outdated             // the class: only an older version of What has it
	NotUtility           // the rule for the class: with a variant it has to be a @utility
	NoAlpha              // the colour in the config: it says nowhere where an opacity goes
	LeftOut              // the class: the theme leaves it out
)

// withCause completes a finding about a class.
func (c *Checker) withCause(class string, f Finding) Finding {
	_, name := c.cut(strings.TrimPrefix(class, c.lead))
	_, name, _ = c.cutImportant(name)
	switch {
	case f.Cause.Kind != NoCause:
		if f.Cause.Name == "" {
			f.Cause.Name = name
		}
	case f.Plugin != "":
		f.Cause = Cause{Kind: NotLoaded, Name: f.Plugin}
	case f.Lacks != "":
		f.Cause = lacks(f.Lacks)
	case f.Variant != "":
		f.Cause = Cause{Wrong, "variant", f.Variant}
	default:
		f.Cause = Cause{Wrong, "class", name}
		if len(f.Suggestions) > 0 && withoutDigits(f.Suggestions[0]) == withoutDigits(class) { // text-primary-600 for text-primary-500
			_, bare, _ := c.unprefix(name)
			base, _ := cutModifier(bare)
			if lack := lacks(c.lacking(base)); lack.What == "color" {
				f.Cause = lack
			}
		}
	}
	return f
}

// lacks is the cause for what Finding.Lacks says.
func lacks(what string) Cause {
	what, name, _ := strings.Cut(what, ` "`)
	if strings.Contains(what, "color") { // or an image, or a size
		what = "color"
	}
	return Cause{ThemeLacks, what, strings.TrimSuffix(name, `"`)}
}

func withoutDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if '0' <= r && r <= '9' {
			return -1
		}
		return r
	}, s)
}
