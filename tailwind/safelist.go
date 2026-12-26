package tailwind

// Port of the safelist part of registerPlugins (src/lib/setupContextUtils.js)
// and of raw content (src/lib/content.js, resolvedChangedContent).

import (
	"cmp"
	"strings"
)

// classEntry is a class or utility a plugin registered (JS classList): a
// class name, or the name of a matchUtilities entry with its options.
type classEntry struct {
	name string
	opts *UtilOptions // nil for a class name
}

// configCandidates returns the candidates the config brings itself: those
// found in its raw content, its safelisted classes and every class its
// safelist patterns match. All of them are read as content (HTML, unless a
// raw entry says otherwise), so one safelist string can hold several classes.
//
// User classes in the input's @layer blocks can match a pattern too, so this
// runs after they are registered.
func (c *Context) configCandidates() []string {
	if c.changed != nil {
		c.changed.readSafelist(c.cfg)
	}
	if len(c.cfg.RawContent)+len(c.cfg.Safelist)+len(c.cfg.SafelistPatterns) == 0 {
		return nil
	}
	if c.builder != nil && c.builder.kept.config != nil {
		return *c.builder.kept.config // the same config and @layer rules
	}
	e := NewExtractor(c.cfg)
	set := map[string]bool{}
	for _, r := range c.cfg.RawContent {
		e.AddFile(cmp.Or(r.Extension, "html"), r.Raw, set)
	}
	for _, s := range c.cfg.Safelist {
		e.AddFile("html", s, set)
	}
	c.matchSafelistPatterns(func(class string) { e.AddFile("html", class, set) })
	out := make([]string, 0, len(set))
	for cand := range set {
		out = append(out, cand)
	}
	if c.builder != nil {
		c.builder.kept.config = &out
	}
	return out
}

// matchSafelistPatterns calls add with every class a safelist pattern
// matches, and again with each of the pattern's variants in front.
func (c *Context) matchSafelistPatterns(add func(class string)) {
	if len(c.cfg.SafelistPatterns) == 0 {
		return
	}
	tests := make([]func(class string) bool, len(c.cfg.SafelistPatterns))
	withImportant := false
	for i, p := range c.cfg.SafelistPatterns {
		re, err := compileJSRegexFlags(p.Pattern, p.Flags)
		if err != nil {
			fail("go4wind: safelist pattern /%s/%s: %v", p.Pattern, p.Flags, err)
		}
		tests[i] = re.tester()
		withImportant = withImportant || strings.Contains(p.Pattern, "!")
	}
	for _, entry := range c.classList {
		for _, class := range c.classesOf(entry, withImportant) {
			for i, p := range c.cfg.SafelistPatterns {
				if !tests[i](class) {
					continue
				}
				add(class)
				for _, v := range p.Variants {
					add(v + c.cfg.Separator + class)
				}
			}
		}
	}
}

// classesOf lists the classes of an entry that a safelist pattern is tried
// on. A utility with values has one for each of them, then the negative
// forms, the colours with each opacity, and with withImportant the "!" ones.
func (c *Context) classesOf(entry classEntry, withImportant bool) []string {
	if entry.opts == nil {
		if entry.name == notOnDemand {
			return []string{"*"}
		}
		return []string{entry.name}
	}
	var classes []string
	for k := range entry.opts.values().All() {
		classes = append(classes, formatClass(entry.name, k))
	}
	// Each loop below adds to the classes there were when it started.
	if entry.opts.supportsNegativeValues {
		for _, cl := range classes {
			classes = append(classes, "-"+cl) // "-inset-1" or "-tw-inset-1"
		}
		for _, cl := range classes {
			n := min(len(c.cfg.Prefix), len(cl))
			classes = append(classes, cl[:n]+"-"+cl[n:]) // "tw--inset-1"
		}
	}
	for _, t := range entry.opts.types {
		if t.Type != "color" {
			continue
		}
		opacity, _ := lookupPath(c.cfg.Theme, []string{"opacity"})
		if o, ok := opacity.(*Obj); ok {
			for _, cl := range classes {
				for _, k := range o.names {
					classes = append(classes, cl+"/"+k)
				}
			}
		}
		break
	}
	if withImportant && entry.opts.RespectImportant {
		for _, cl := range classes {
			classes = append(classes, "!"+cl)
		}
	}
	return classes
}
