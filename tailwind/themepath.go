package tailwind

// theme() and screen() with a name the theme does not have: validatePath in
// Tailwind's evaluateTailwindFunctions.js.

import "strings"

// badThemePath deals with a theme() that has no value in n: a class with it is
// not generated, with a warning, and so is a rule that would always be, such as
// one in @layer base. Elsewhere in the input CSS it is an error.
func (c *Context) badThemePath(n *Node, path string) {
	p := n.Parent
	if p == nil || p.tw == nil || p.tw.Candidate == "" {
		n.fail("%s", c.themePathError(path))
	}
	p.Remove()
	what := "utility `" + p.tw.Candidate + "`"
	if p.tw.Candidate == notOnDemand { // Tailwind leaves the name out
		what = "rule `" + p.Selector + "`"
		if p.Type == AtRuleNode {
			what = "rule `@" + p.Name + "`"
		}
	}
	message := "The " + what + " contains an invalid theme value and was not generated."
	if n.src != nil {
		message = n.where() + ": " + message
	}
	c.warn(message)
}

func (c *Context) themePathError(path string) string {
	theme, parts := c.cfg.Theme, toPath(path)
	if v, _ := lookupPath(theme, parts); v != nil {
		msg := "'" + path + "' was found but does not resolve to a string."
		if keys := themeValueKeys(v); len(keys) > 0 {
			msg += " Did you mean something like '" + pathString(append(parts, keys[0])) + "'?"
		}
		return msg
	}
	msg := "'" + path + "' does not exist in your theme config."
	for n := len(parts) - 1; n > 0; n-- {
		parent := parts[:n:n]
		v, _ := lookupPath(theme, parent)
		if v == nil {
			continue
		}
		o, isObj := v.(*Obj)
		if list, ok := v.([]any); ok {
			o, isObj = objOf(list), true
		}
		keys := themeValueKeys(o)
		switch {
		case !isObj:
			return msg + " '" + pathString(parent) + "' is not an object."
		case n == len(parts)-1:
			if s := closestName(parts[n], keys); s != "" {
				return msg + " Did you mean '" + pathString(append(parent, s)) + "'?"
			}
			if len(keys) > 0 {
				msg += " '" + pathString(parent) + "' has the following valid keys: " + quotedList(keys)
			}
			return msg
		}
		return msg + " '" + pathString(parent) + "' has the following keys: " + quotedList(o.names)
	}
	if len(parts) == 1 {
		if s := closestName(parts[0], theme.keys()); s != "" {
			return msg + " Did you mean '" + s + "'?"
		}
		return msg
	}
	return msg + " Your theme has the following top-level keys: " + quotedList(theme.names)
}

func isThemeValue(v any) bool {
	switch v.(type) {
	case string, float64, []any, ColorFunc, ConfigFunc: // the last from a plugin that changed the theme
		return true
	}
	return false
}

// themeValueKeys lists the keys of an object that theme() can give.
func themeValueKeys(v any) []string {
	var out []string
	o, _ := v.(*Obj)
	for k, e := range o.All() {
		if isThemeValue(e) {
			out = append(out, k)
		}
	}
	return out
}

func pathString(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		switch {
		case strings.Contains(p, "."):
			p = "[" + p + "]"
		case i > 0:
			p = "." + p
		}
		b.WriteString(p)
	}
	return b.String()
}

func quotedList(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return "'" + strings.Join(keys, "', '") + "'"
}

// closestName returns the name that differs from s in fewer than 40% of its
// letters, "" when there is none.
func closestName(s string, names []string) string {
	s = strings.ToLower(s)
	best, name := 0.4*float64(len(s)), ""
	for _, n := range names {
		if d := float64(editDistance(s, strings.ToLower(n))); d < best {
			best, name = d, n
		}
	}
	return name
}

// editDistance counts the letters to add, drop or replace (Levenshtein).
func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			d := diagonal
			if a[i] != b[j] {
				d++
			}
			diagonal = row[j+1]
			row[j+1] = min(d, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
