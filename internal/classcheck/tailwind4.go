package classcheck

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// The classes of Tailwind 3 that Tailwind 4 does not have, or reads in another
// way. A project that moved from one to the other can still have them.

var (
	variableRe = lazyregexp.New(`^-?([a-z][a-z-]*)-\[((?:[a-z-]+:)?--[\w-]+(?:,.*)?)\](/.*)?$`)
	commasRe   = lazyregexp.New(`^(?:grid-cols|grid-rows|object)-\[(.*)\]$`)
	opacityRe  = lazyregexp.New(`^(bg|text|border|divide|ring|placeholder)-opacity-(\[.+\]|[\w.]+)$`)
)

// unlisted returns classes that Tailwind 4 may have, but does not list any more.
func (c *Checker) unlisted() []string {
	classes := strings.Fields(unlisted4)
	for _, class := range c.classes {
		for _, r := range [...]rename{{"inset-s-", "start-"}, {"inset-e-", "end-"}} {
			sign, bare := cutSign(class)
			if value, ok := strings.CutPrefix(bare, r.from); ok {
				classes = append(classes, sign+r.to+value)
			}
		}
	}
	for _, v := range c.variants {
		if name, ok := strings.CutPrefix(v, "max-"); ok {
			classes = append(classes, "max-w-screen-"+name)
		}
	}
	return classes
}

// outdated returns what to write in place of a class that Tailwind 4 makes CSS
// for that browsers ignore, "" for any other class:
//
//	w-[--width]           w-(--width)           without the var() of Tailwind 3
//	grid-cols-[1fr,auto]  grid-cols-[1fr_auto]  Tailwind 3 took the comma for a space
func (c *Checker) outdated(class string) string {
	if c.version != 4 || !strings.Contains(class, "-[") {
		return ""
	}
	variants, name := c.cut(class)
	before, name, after := c.cutImportant(name)
	if m := variableRe.FindStringSubmatch(name); m != nil && takesVariable[m[1]] {
		name = strings.TrimSuffix(name, "["+m[2]+"]"+m[3]) + "(" + m[2] + ")" + m[3]
	} else if m := commasRe.FindStringSubmatch(name); m != nil {
		name = strings.TrimSuffix(name, m[1]+"]") + withoutCommas(m[1]) + "]"
	}
	if fixed := c.join(variants, before+name+after); fixed != class && c.has(fixed) {
		return fixed
	}
	return ""
}

// withoutCommas puts a _ in place of the commas that are not in parentheses.
func withoutCommas(value string) string {
	var out strings.Builder
	depth := 0
	for i := range len(value) {
		switch value[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth > 0 {
				break
			}
			if !strings.HasPrefix(value[i+1:], "_") {
				out.WriteByte('_')
			}
			continue
		}
		out.WriteByte(value[i])
	}
	return out.String()
}

// opacity judges bg-opacity-50 and the like, which became a part of the colour:
// bg-black/50 next to bg-black. others are the classes that it is written with.
// ok is false for all other classes.
func (c *Checker) opacity(class string, others []string) (f Finding, ok bool) {
	if c.version != 4 || !strings.Contains(class, "-opacity-") {
		return f, false
	}
	variants, name := c.cut(strings.TrimPrefix(class, c.lead))
	before, name, after := c.cutImportant(name)
	m := opacityRe.FindStringSubmatch(name)
	if m == nil {
		return f, false
	}
	f = Finding{Likely: true, Reason: `is not in Tailwind 4, where opacities are written as in "` + c.lead + m[1] + `-black/50"`, Cause: Cause{Kind: Outdated, What: "Tailwind"}}
	for _, other := range others {
		with, colour := c.cut(strings.TrimPrefix(other, c.lead))
		_, colour, _ = c.cutImportant(colour)
		colour, ok := strings.CutPrefix(colour, m[1]+"-")
		if !ok || !c.has("fill-"+colour) || len(with) > 0 && !slices.Equal(with, variants) {
			continue
		}
		if s := c.join(variants, before+m[1]+"-"+colour+"/"+m[2]+after); c.has(s) {
			f.Reason, f.Suggestions = "is not in Tailwind 4", c.withLead(s)
			if len(with) == len(variants) {
				break // not dark:bg-white/50 when there is a dark:bg-black
			}
		}
	}
	return f, true
}
