package classcheck

import (
	"bytes"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var (
	dashRe     = lazyregexp.New(`^(-?[a-z]{2,}(?:-[a-z]+)*)(\d.*)$`)
	openRe     = lazyregexp.New(`^([^\[]*-)([({])(.*?)[)}\]]?$`)
	emptyRe    = lazyregexp.New(`^([a-z]+)\[`)
	negativeRe = lazyregexp.New(`^([a-z]+(?:-[a-z]+)*)-[-n](\d.*)$`)
)

// repair suggests the class that a class is once a slip in its form is put
// right: a comma after it, ! or a variant in the wrong place, a bracket left
// out.
func (c *Checker) repair(class string) Finding {
	f := Finding{Likely: true}
	try := func(s string) {
		if s != class && s != "" && c.exists(s) && !slices.Contains(f.Suggestions, s) && len(f.Suggestions) < maxSuggestions {
			f.Suggestions = append(f.Suggestions, s)
		}
	}
	if plain := strings.Trim(class, ",;.:'\"`"); plain != class {
		before, after, _ := strings.Cut(class, plain)
		if !strings.Contains(before+after, ":") || c.has(plain) { // kind: is a key, and :host a selector
			try(plain)
		}
		return f
	}

	// ! goes after the variants, or with Tailwind 4 behind the class
	if bare := strings.TrimSuffix(strings.Trim(class, "!"), "!important"); strings.Contains(class, "!") {
		variants, name := c.cut(bare)
		if name = strings.Trim(name, "!"); c.version == 4 {
			try(c.join(variants, name+"!"))
		} else {
			try(c.join(variants, "!"+name))
		}
		return f
	}

	// variants go before the class, with a colon
	variants, name := c.cut(class)
	if n := len(variants); n > 0 && c.IsVariant(name) {
		try(c.join(append([]string{name}, variants[:n-1]...), variants[n-1]))
	}
	for i, r := range name {
		if r != '-' && r != '/' && r != '_' && r != '=' || i == 0 || !c.IsVariant(name[:i]) {
			continue
		}
		rest := name[i+1:]
		if !c.has(rest) {
			continue // open-issues is no open:issues, whatever the project has for issues
		}
		if try(c.join(append(variants, name[:i]), rest)); len(f.Suggestions) > 0 {
			f.Likely = r != '-' || !nouns[rest] // first-block can be a name
			return f
		}
	}

	// capitals and underscores
	if fixed := strings.ReplaceAll(name, "_", "-"); strings.Contains(fixed, "-") && !strings.Contains(name, "[") && !strings.Contains(name, "__") {
		try(c.join(variants, fixed))
		try(c.join(variants, strings.ToLower(fixed)))
	}

	// brackets
	name = strings.ReplaceAll(name, "][", "-[")
	if strings.Count(name, "[") > strings.Count(name, "]") {
		try(c.join(variants, balanced(strings.Replace(name, "[[", "[", 1))))
	}
	if i := strings.LastIndexByte(name, '-'); strings.Contains(name, "[") {
		if len(f.Suggestions) == 0 {
			try(c.join(variants, balanced(name)))
		}
	} else if i > 0 && strings.HasSuffix(name, "]") {
		try(c.join(variants, name[:i+1]+"["+name[i+1:]))
	}
	if m := openRe.FindStringSubmatch(name); m != nil && c.version == 4 && (m[2] == "(" || strings.HasPrefix(m[3], "--")) {
		try(c.join(variants, m[1]+"(--"+strings.TrimLeft(m[3], "-")+")")) // bg-(brand), bg-{--brand}
	} else if m != nil {
		try(c.join(variants, m[1]+"["+m[3]+"]"))
	}
	try(c.join(variants, emptyRe.ReplaceAllString(name, "$1-["))) // content['']
	if s := c.inBrackets(name); s != "" {
		try(c.join(variants, s))
	}

	// mt--2, mt-n2 of Bootstrap, mt4
	if m := negativeRe.FindStringSubmatch(name); m != nil {
		try(c.join(variants, "-"+m[1]+"-"+m[2]))
	}
	if m := dashRe.FindStringSubmatch(name); m != nil {
		try(c.join(variants, m[1]+"-"+m[2]))
	}
	return f
}

// balanced closes the brackets in s that are open and leaves out those that
// close nothing: bg-[url(/a.png] is bg-[url(/a.png)].
func balanced(s string) string {
	var out, open []byte // open has the brackets still to come
	for i := range len(s) {
		switch b := s[i]; b {
		case '(':
			open = append(open, ')')
		case '[', '{':
			open = append(open, b+2)
		case ')', ']', '}':
			if bytes.IndexByte(open, b) < 0 {
				continue
			}
			for last := byte(0); last != b; {
				last, open = open[len(open)-1], open[:len(open)-1]
				out = append(out, last)
			}
			continue
		}
		out = append(out, s[i])
	}
	slices.Reverse(open)
	return string(append(out, open...))
}

func (c *Checker) join(variants []string, name string) string {
	return strings.Join(append(slices.Clone(variants), name), c.separator)
}
