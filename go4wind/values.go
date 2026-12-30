package go4wind

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file compares what classes of Tailwind set with what other rules do. A rule
// that sets the same takes nothing away from a class.

type values struct {
	page        map[string]string // the variables for all elements: the theme, and what Tailwind's own start with
	theme       map[string]bool   // those of the theme. With the prefix tw they start with --tw- too
	classes     map[string]*classRule
	words       []string // one of these is in each rule for the classes, or nil when there are many
	isComponent bool     // what it reads now is in the layer for components, see hasComponents
}

// hasComponents reports whether the components of plugins are in the layer of that name, and
// not among the utilities. They are with `@import "go4wind/fixes.css"`, and the first comment in
// the stylesheet says that it has that.
func hasComponents(sheet []*tailwind4.TreeNode) bool {
	return len(sheet) > 0 && sheet[0].Type == "comment" && strings.Contains(sheet[0].Text, "| go4wind/fixes.css")
}

// newValues returns the values for these classes, before read.
func newValues(names []string) *values {
	v := &values{page: map[string]string{}, theme: map[string]bool{}, classes: map[string]*classRule{}}
	for i, name := range names {
		if v.classes[name] == nil {
			v.classes[name] = &classRule{number: "c" + strconv.Itoa(i), isPlain: true}
		}
	}
	if len(v.classes) <= 10 {
		for name := range v.classes {
			name = strings.TrimLeft(name, "-0123456789") // a digit at the start is escaped
			word := ""
			for start, end := run(name, 0); start < end; start, end = run(name, end) {
				if end-start > len(word) {
					word = name[start:end]
				}
			}
			v.words = append(v.words, word)
		}
	}
	return v
}

// canHave reports whether a selector can have one of the classes. To take all selectors
// apart takes much longer.
func (v *values) canHave(selector string) bool {
	return v.words == nil || slices.ContainsFunc(v.words, func(word string) bool { return strings.Contains(selector, word) })
}

// classRule is what a class sets for the element that it is on.
type classRule struct {
	number      string // a short name for it
	sets        []*tailwind4.TreeNode
	variables   map[string]string // those of the declarations that are variables
	parts       []string          // of the values of the others, once isSame needs them
	isPlain     bool              // it has no variants
	isImportant bool
	isNested    bool // it is in a layer inside of Tailwind's, as those of daisyUI are
	isForMore   bool // it has something for other elements too, as prose-sm has
	isComponent bool // it is in the layer for components, see hasComponents
}

// readSheet finds the variables and, in the layer for utilities, the rules for the classes.
func (v *values) readSheet(sheet []*tailwind4.TreeNode) {
	v.read(sheet, 0, true)
	if hasComponents(sheet) {
		v.isComponent = true
		for _, n := range sheet {
			if n.Type == "atrule" && n.Name == "layer" && n.Params == "components" {
				v.read(n.Nodes, 1, true)
			}
		}
		v.isComponent = false
	}
}

// read is readSheet for a part of it. depth is 0 outside of that layer, 1 in it, and more in a
// layer inside of it. isPlain is false in a condition such as @media.
func (v *values) read(nodes []*tailwind4.TreeNode, depth int, isPlain bool) {
	for _, n := range nodes {
		switch {
		case n.Type == "atrule" && n.Name == "property":
			for _, d := range n.Nodes {
				if d.Prop == "initial-value" {
					v.page[n.Params] = d.Value
				}
			}
		case n.Type == "atrule" && n.Name == "layer" && (depth > 0 || n.Params == "utilities"):
			v.read(n.Nodes, depth+1, isPlain)
		case n.Type == "atrule":
			v.read(n.Nodes, depth, false)
		case n.Type != "rule":
		case strings.HasPrefix(n.Selector, ":root"):
			for _, d := range n.Nodes {
				if strings.HasPrefix(d.Prop, "--") {
					v.page[d.Prop], v.theme[d.Prop] = d.Value, true
				}
			}
		case depth > 0 && v.canHave(n.Selector):
			for _, selector := range splitOutside(n.Selector, ",") {
				own, isAlone := ownClass(selector)
				if class := v.classes[own]; class != nil {
					class.isNested = class.isNested || depth > 1
					class.isComponent = class.isComponent || v.isComponent
					class.add(n.Nodes, isPlain && isAlone)
				}
				for _, name := range oneClassRe.FindAllStringSubmatch(selector, -1) {
					if class := v.classes[classfind.Unescape(name[1])]; class != nil && class != v.classes[own] {
						class.isForMore = true
					}
				}
			}
		}
	}
}

// add adds the declarations that are for the element itself.
func (c *classRule) add(nodes []*tailwind4.TreeNode, isPlain bool) {
	for _, n := range nodes {
		switch n.Type {
		case "decl":
			c.sets = append(c.sets, n)
			c.isPlain = c.isPlain && isPlain
			c.isImportant = c.isImportant || n.Important
		case "atrule":
			c.isNested = c.isNested || n.Name == "layer"
			c.add(n.Nodes, isPlain && n.Name == "layer")
		case "rule":
			c.isForMore = true
		}
	}
}

func (c *classRule) findVariables() {
	c.variables = map[string]string{}
	for _, d := range c.sets {
		if strings.HasPrefix(d.Prop, "--") {
			c.variables[d.Prop] = d.Value
		}
	}
}

// settle leaves out what a class only sets for others to change it, as border-2 has
// border-style: var(--tw-border-style) and text-lg has a line height. theme has the variables that
// no class sets.
func (c *classRule) settle(theme map[string]bool) {
	c.findVariables()
	c.sets = slices.DeleteFunc(c.sets, func(d *tailwind4.TreeNode) bool {
		m := slotRe.FindStringSubmatch(d.Value)
		return m != nil && !theme[m[1]] && c.variables[m[1]] == "" && len(splitOutside(d.Value, " ,")) == 1
	})
}

var slotRe = lazyregexp.New(`^var\((--tw-[\w-]+)`)

// escape is an escape in a selector. 2xl:p-4 has two: .\32 xl\:p-4
const escape = `\\[0-9a-fA-F]{1,6} ?|\\.`

var firstClassRe = lazyregexp.New(`^\.((?:` + escape + `|[^\\.:\[])+)(.*)$`)

// ownClass returns the class of the element that a rule of Tailwind is for: hover:p-4 of
// ".hover\:p-4:hover" and dark:p-4 of ":is(.dark .dark\:p-4)". It is empty when the rule
// is for others, as with "> *" or "::before" behind it. isAlone is false when it says more
// about the element, or about those around it.
func ownClass(selector string) (class string, isAlone bool) {
	selector = strings.TrimSpace(selector)
	if inner, ok := strings.CutPrefix(selector, ":is("); ok {
		selector = strings.TrimSuffix(inner, ")")
	}
	parts := splitOutside(selector, " >+~")
	last := firstClassRe.FindStringSubmatch(parts[len(parts)-1])
	if last == nil || strings.Contains(last[2], "::") {
		return "", false
	}
	return classfind.Unescape(last[1]), len(parts) == 1 && last[2] == ""
}

// isSame reports whether a class sets the same as the declaration of a rule, or a part
// of that: 8px and "4px 8px".
func (v *values) isSame(class *classRule, rule *tailwind4.TreeNode) bool {
	if rule.Prop == "background" && (strings.Contains(rule.Value, "gradient(") || strings.Contains(rule.Value, "url(")) &&
		slices.ContainsFunc(class.sets, func(d *tailwind4.TreeNode) bool { return d.Prop == "background-color" }) {
		return true // nobody sees the color below the image
	}
	if class.parts == nil {
		for _, d := range class.sets {
			if !strings.HasPrefix(d.Prop, "--") {
				class.parts = append(class.parts, parts(d.Prop, resolve(d.Value, class.variables, v.page))...)
			}
		}
	}
	others := parts(rule.Prop, resolve(rule.Value, v.page))
	return slices.ContainsFunc(class.parts, func(part string) bool { return slices.Contains(others, part) })
}

var remRe = lazyregexp.New(`(\d*\.?\d+)rem\b`)

// parts returns the parts of a value, each written the shortest way.
func parts(property, value string) (out []string) {
	// For Chrome 110 it writes colors in hex too, and first
	css, err := lightningcss.Optimize("a{"+property+":"+value+"}", true, lightningcss.Browsers{Chrome: 110 << 16})
	if _, first, ok := strings.Cut(css, ":"); ok && err == nil {
		value, _, _ = strings.Cut(strings.TrimSuffix(first, "}"), ";")
	}
	value = remRe.ReplaceAllStringFunc(strings.ToLower(value), func(s string) string {
		n, _ := strconv.ParseFloat(strings.TrimSuffix(s, "rem"), 64)
		return strconv.FormatFloat(n*16, 'f', -1, 64) + "px"
	})
	at := " ,/"
	if property == "box-shadow" {
		at = ","
	}
	for _, part := range splitOutside(value, at) {
		switch part = strings.Trim(part, `"' `); part {
		case "", "0 0 #0000": // one that is not there
		case "none", "0px":
			out = append(out, "0")
		default:
			out = append(out, part)
		}
	}
	if out == nil {
		return []string{"0"}
	}
	return out
}

const unknownVariable = "unknown"

// resolve puts the values of variables in a value.
func resolve(value string, variables ...map[string]string) string {
	for range 50 { // a variable can have others in it, or itself
		i := strings.LastIndex(value, "var(--")
		if i < 0 {
			break
		}
		n := strings.IndexByte(value[i:], ')')
		if n < 0 {
			break
		}
		name, with, _ := strings.Cut(value[i+len("var("):i+n], ",")
		name = strings.TrimSpace(name)
		for _, all := range slices.Backward(variables) {
			if v, ok := all[name]; ok {
				with = v
			}
		}
		value = value[:i] + cmp.Or(strings.TrimSpace(with), unknownVariable+name) + value[i+n+1:]
	}
	return value
}

var escapeRe = lazyregexp.New(`^(?:` + escape + `)`)

// splitOutside splits a text at these characters, where they are in no brackets and no
// quotes.
func splitOutside(text, at string) (out []string) {
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\\':
			i += max(1, len(escapeRe.FindString(text[i:min(i+8, len(text))]))-1)
		case c == '"' || c == '\'':
			if n := strings.IndexByte(text[i+1:], c); n >= 0 {
				i += n + 1
			}
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case depth == 0 && strings.IndexByte(at, c) >= 0:
			out = append(out, text[start:i])
			start = i + 1
		}
	}
	return append(out, text[start:])
}
