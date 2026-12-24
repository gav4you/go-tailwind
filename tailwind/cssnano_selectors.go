package tailwind

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ---- postcss-minify-selectors ----

func (m *cssnano) minifySelectors(root *Node) {
	minified := map[string]string{}
	root.walkLive(func(n *Node) bool {
		if n.Type != RuleNode {
			return true
		}
		selector := n.source(n.Selector)
		if strings.HasSuffix(selector, ":") { // a mixin
			return true
		}
		short, ok := minified[selector]
		if !ok {
			short = minifiedSelector(selector)
			minified[selector] = short
		}
		n.Selector = short
		return true
	})
}

func minifiedSelector(selector string) string {
	root, ok := spParse(selector)
	if !ok {
		return selector
	}
	seen := map[string]bool{}
	removed := 0
	root.walk(func(n *spNode) bool {
		n.before, n.after = "", ""
		switch n.kind {
		case spSelector:
			if n.parent == root {
				if text := n.String(); seen[text] {
					n.parent = nil
				} else {
					seen[text] = true
				}
			}
		case spAttribute:
			n.minifyAttribute()
		case spCombinator:
			n.rawBefore, n.rawAfter = spRaw{set: true}, spRaw{set: true}
			if n.value = jsTrim(n.value); n.value == "" {
				n.value = " "
			}
		case spPseudo:
			n.minifyPseudo(&removed)
		case spTag:
			if len(n.parent.nodes) == 1 {
				switch strings.ToLower(n.value) {
				case "from":
					n.value = "0%"
				case "100%":
					n.value = "to"
				}
			}
		case spUniversal:
			if next := n.next(); next != nil && next.kind != spCombinator {
				n.remove()
			}
		}
		return true
	})
	var list []string
	for _, n := range root.nodes {
		if n.parent == root { // the others are there twice
			list = append(list, n.String())
		}
	}
	slices.SortStableFunc(list, compareUTF16)
	short := strings.Join(list, ",")
	if root.comma {
		short += ","
	}
	return short
}

func (n *spNode) minifyAttribute() {
	a, none := n.attr, spRaw{set: true}
	if n.value != "" {
		n.raw = jsTrim(strings.ReplaceAll(n.raw, "\\\n", ""))
		if canUnquote(n.value) {
			n.unquote()
		}
	}
	n.rawBefore, n.rawAfter = none, none
	for _, at := range []int{spName, spOperator, spValue} {
		a.spaces[at].before, a.spaces[at].after = "", ""
		a.rawSpaces[at].before, a.rawSpaces[at].after = none, none
	}
	if a.insensitive {
		a.spaces[spValue].after, a.rawSpaces[spValue].after.text = " ", " "
		a.rawSpaces[spFlag].before, a.rawSpaces[spFlag].after = none, none
	}
	n.setName(jsTrim(a.name))
}

var (
	hexEscapes   = lazyregexp.New(`\\[0-9A-Fa-f]{1,6}[ \t\n\f\r]?`)
	otherEscapes = lazyregexp.New(`\\[^\n\r\x{2028}\x{2029}]`)
	quotedChars  = lazyregexp.New(`[\x00-,./:-@[-^` + "`" + `{-\x{9f}]|^-?[0-9]|^--`)
)

// canUnquote reports whether an attribute's value can stand without quotation
// marks.
func canUnquote(value string) bool {
	if value == "" || value == "-" {
		return false
	}
	value = hexEscapes.ReplaceAllString(value, "a")
	return !quotedChars.MatchString(otherEscapes.ReplaceAllString(value, "a"))
}

var firstAndLast = map[string]string{
	":nth-child":        ":first-child",
	":nth-of-type":      ":first-of-type",
	":nth-last-child":   ":last-child",
	":nth-last-of-type": ":last-of-type",
}

// minifyPseudo also takes selectors out of lists that have them twice, and
// counts them in removed. The original goes through all lists in a pseudo-class
// again for each one in it. That only changes something if one of the selectors
// got shorter in the meantime.
func (n *spNode) minifyPseudo(removed *int) {
	name := strings.ToLower(n.value)
	if one := firstAndLast[name]; one != "" && len(n.nodes) == 1 {
		switch arg := n.nodes[0].nodes; len(arg) {
		case 1:
			if arg[0].value == "1" {
				n.replaceWith(&spNode{kind: spPseudo, value: one})
			}
			if strings.ToLower(arg[0].value) == "even" {
				arg[0].value = "2n"
			}
		case 3:
			if strings.ToLower(arg[0].value) == "2n" && arg[1].value == "+" && arg[2].value == "1" {
				arg[0].value = "odd"
				n.nodes[0].nodes = arg[:1]
			}
		}
		return
	}
	n.walk(func(c *spNode) bool {
		if list := c.parent; c.kind == spSelector && list != nil && len(list.nodes) > 1 && list.distinctAt != *removed+1 {
			seen := map[string]bool{}
			list.each(func(c *spNode) bool {
				if text := c.String(); seen[text] {
					c.remove()
					*removed++
				} else {
					seen[text] = true
				}
				return true
			})
			list.distinctAt = *removed + 1
		}
		return true
	})
	switch name {
	case "::before", "::after", "::first-letter", "::first-line":
		n.value = n.value[1:]
	}
}
