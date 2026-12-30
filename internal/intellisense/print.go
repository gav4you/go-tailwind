package intellisense

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
)

// CSS writes rules as an editor shows them, with comments that say what the values are.
// indent is what goes before each line of a block.
func (v *Values) CSS(nodes []*tailwind4.TreeNode, indent string) string {
	var b strings.Builder
	var write func(nodes []*tailwind4.TreeNode, before string)
	write = func(nodes []*tailwind4.TreeNode, before string) {
		for _, n := range nodes {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(before)
			switch n.Type {
			case "comment":
				b.WriteString("/*" + n.Text + "*/")
				continue
			case "decl":
				b.WriteString(n.Prop + ": " + v.Annotated(n.Value))
				if n.Important {
					b.WriteString(" !important")
				}
				b.WriteByte(';')
				continue
			case "rule":
				b.WriteString(n.Selector)
			case "atrule":
				b.WriteString("@" + n.Name)
				if params := n.Params; params != "" {
					if n.Name == "media" || n.Name == "container" {
						params = v.AnnotatedQuery(params)
					}
					b.WriteString(" " + params)
				}
			}
			b.WriteString(" {")
			if write(n.Nodes, before+indent); len(n.Nodes) > 0 {
				b.WriteString("\n" + before)
			}
			b.WriteByte('}')
		}
	}
	write(nodes, "")
	return b.String()
}

// setUp are at-rules with what is only there for the browsers that lack something, and
// for the variables that a class sets.
func setUp(n *tailwind4.TreeNode) bool {
	return n.Name == "property" || n.Name == "supports" &&
		(n.Params == "(-moz-orient: inline)" || n.Params == "(background-image: linear-gradient(in lab, red, red))")
}

// Declarations returns those that say what a class of Tailwind 4 does.
func Declarations(nodes []*tailwind4.TreeNode) (all []Declaration) {
	for _, n := range nodes {
		switch {
		case n.Type == "decl":
			all = append(all, Declaration{n.Prop, n.Value})
		case n.Type != "atrule" || !setUp(n):
			all = append(all, Declarations(n.Nodes)...)
		}
	}
	return all
}

// Variables that a class sets for others, besides what it is about.
var (
	forOthers = []string{
		"--tw-leading", "--tw-duration", "--tw-ease", "--tw-font-weight", "--tw-gradient-via-stops", "--tw-gradient-stops", "--tw-tracking",
	}
	reversed = []string{"--tw-space-x-reverse", "--tw-space-y-reverse", "--tw-divide-x-reverse", "--tw-divide-y-reverse"}
	combined = []string{
		"var(--tw-border-style)", "var(--tw-outline-style)",
		"var(--tw-translate-x) var(--tw-translate-y)", "var(--tw-translate-x) var(--tw-translate-y) var(--tw-translate-z)",
		"var(--tw-scale-x) var(--tw-scale-y)", "var(--tw-scale-x) var(--tw-scale-y) var(--tw-scale-z)",
	}
)

// Line writes declarations in one line, without those that only matter to other classes.
func (v *Values) Line(declarations []Declaration) string {
	declarations = slices.DeleteFunc(slices.Clone(declarations), func(d Declaration) bool { return slices.Contains(combined, d.Value) })
	isForOthers := func(d Declaration) bool {
		return slices.Contains(forOthers, d.Property) || d.Value == "0" && slices.Contains(reversed, d.Property)
	}
	if slices.ContainsFunc(declarations, func(d Declaration) bool { return !isForOthers(d) }) {
		declarations = slices.DeleteFunc(declarations, isForOthers)
	}
	parts := make([]string, len(declarations))
	for i, d := range declarations {
		parts[i] = d.Property + ": " + v.Inlined(d.Value) + ";"
	}
	return strings.Join(parts, " ")
}
