package intellisense

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/tailwind4"
)

// maxRules is how many rules for a class an editor shows.
const maxRules = 20

// RulesFor returns the rules for a class in a stylesheet that Tailwind knows nothing of, each
// in the rules around it, but not in its layer. There are none if the stylesheet has a mistake,
// or is in another language than CSS.
func RulesFor(class, css string) []*tailwind4.TreeNode {
	nodes, err := tailwind4.ParseNodes(css)
	if err != nil {
		return nil
	}
	found := rulesFor(class, nodes)
	return found[:min(len(found), maxRules)]
}

func rulesFor(class string, nodes []*tailwind4.TreeNode) (found []*tailwind4.TreeNode) {
	for _, n := range nodes {
		if n.Type == "rule" && strings.Contains(n.Selector, class) && slices.Contains(classfind.Styled("", n.Selector+"{}").Classes, class) {
			found = append(found, n)
			continue
		}
		inside := rulesFor(class, n.Nodes)
		switch {
		case len(inside) == 0:
		case n.Type == "atrule" && n.Name == "layer":
			found = append(found, inside...)
		default:
			around := *n
			around.Nodes = inside
			found = append(found, &around)
		}
	}
	return found
}
