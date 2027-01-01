package tailwind4

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file is for builds in Node, where PostCSS reads and writes the
// stylesheets. It is a port of @tailwindcss/postcss/src/ast.ts and
// postcss-fix-relative-paths/index.ts.

// Tree is a stylesheet as PostCSS has it.
type Tree struct {
	// Files are those that the nodes come from. In a tree for CompileTree the
	// first one is the stylesheet itself. A Path is "" when there is no file.
	Files []*File     `json:"files"`
	Nodes []*TreeNode `json:"nodes"`
}

// TreeNode is a rule, a declaration or a comment. The fields have the names that
// PostCSS gives them.
type TreeNode struct {
	Type string `json:"type"` // "rule", "atrule", "decl" or "comment"

	Selector  string      `json:"selector,omitempty"` // rule
	Name      string      `json:"name,omitempty"`     // atrule, without the @
	Params    string      `json:"params,omitempty"`   // atrule
	Nodes     []*TreeNode `json:"nodes,omitempty"`    // rule, atrule
	Prop      string      `json:"prop,omitempty"`     // decl
	Value     string      `json:"value,omitempty"`    // decl
	Important bool        `json:"important,omitempty"`
	Text      string      `json:"text,omitempty"` // comment

	// Source has the index of the file in Files, and where the node starts and
	// ends in it, as in Place. It is nil when that is not known.
	Source []int `json:"source,omitempty"`
}

// HasTailwind reports whether there is a rule in the tree that Tailwind could
// replace. npm @tailwindcss/postcss looks for the same ones before it does
// anything else. An `@IMPORT` counts only with the corrections of its mistakes.
func (t *Tree) HasTailwind() bool {
	var has func(n *TreeNode) bool
	has = func(n *TreeNode) bool {
		return n.Type == "atrule" && (slices.Contains(tailwindRules, n.Name) || strings.Contains(n.Params, corrections)) ||
			slices.ContainsFunc(n.Nodes, has)
	}
	return slices.ContainsFunc(t.Nodes, has)
}

var tailwindRules = []string{"import", "reference", "theme", "variant", "config", "plugin", "apply", "tailwind"}

// MayHaveTailwind reports whether there can be something in a stylesheet that
// Tailwind would replace, which takes less time than to parse it.
func MayHaveTailwind(css string) bool {
	return slices.ContainsFunc(tailwindWords, func(word string) bool { return strings.Contains(css, word) }) ||
		strings.Contains(css, "/*") && splitWord.MatchString(css)
}

// CheckSyntax returns the first mistake in the syntax of a stylesheet, as [Compile]
// does. from is its file.
func CheckSyntax(css, from string) (err error) {
	defer catch(&err)
	Stylesheet{Content: css, Path: from}.parse(fixes{}, nil)
	return nil
}

// Those of tailwindRules, and what is of use only next to them, but can have a
// mistake alone.
var tailwindWords = []string{
	"@import", "@reference", "@theme", "@variant", "@config", "@plugin", "@apply", "@tailwind",
	"@utility", "@custom-variant", "@source", "@slot", "theme(", "--spacing(", "--alpha(", corrections,
}

// splitWord matches a comment inside a word, such as `@tail/**/wind`. Tailwind reads that
// without the comment.
var splitWord = lazyregexp.New(`[@\w-]/\*(?s:.*?)\*/[\w(-]`)

// Rebase is for a tree that has rules of other stylesheets in it, because a
// plugin such as postcss-import put them there. The paths in the rules @source,
// @plugin and @config of those start from their own folder. It changes them to
// start from the folder of the stylesheet itself, and also the addresses in
// url(…) if urls is set.
func (t *Tree) Rebase(urls bool) {
	if len(t.Files) == 0 || t.Files[0].Path == "" {
		return
	}
	root := filepath.Dir(t.Files[0].Path)
	f := fixes{slices.ContainsFunc(t.Nodes, func(n *TreeNode) bool { return strings.Contains(n.Params, corrections) })}
	var rebaseAll func(nodes []*TreeNode)
	rebaseAll = func(nodes []*TreeNode) {
		for _, n := range nodes {
			rebaseAll(n.Nodes)
			file := t.fileOf(n)
			if file == nil || !filepath.IsAbs(file.Path) {
				continue
			}
			folder := filepath.Dir(file.Path)
			switch {
			case n.Type == "atrule":
				n.rebaseParams(folder, root)
			case n.Type == "decl" && urls && file.Path != t.Files[0].Path:
				n.Value = f.rebaseValue(n.Value, func(url string) string { return rebaseAddress(url, folder, root) })
			}
		}
	}
	rebaseAll(t.Nodes)
}

func (n *TreeNode) rebaseParams(folder, root string) {
	if !slices.ContainsFunc([]string{"source", "plugin", "config"}, func(name string) bool { return strings.Contains(n.Name, name) }) ||
		n.Params == "" || n.Params[0] != '"' && n.Params[0] != '\'' {
		return
	}
	quote := n.Params[:1]
	path, isNot := strings.CutPrefix(inner(n.Params, 1), "!")
	if !strings.HasPrefix(path, "./") && !strings.HasPrefix(path, "../") {
		return
	}
	path = rebase(path, folder, root)
	if isNot {
		path = "!" + path
	}
	n.Params = quote + path + quote
}

// fileOf returns the file that a node comes from, or nil.
func (t *Tree) fileOf(n *TreeNode) *File {
	if len(n.Source) != 3 || n.Source[0] < 0 || n.Source[0] >= len(t.Files) {
		return nil
	}
	return t.Files[n.Source[0]]
}

// parse returns the nodes for the compiler, new ones each time.
func (t *Tree) parse(f fixes) []*node {
	var parse func(parent *TreeNode, nodes []*TreeNode) []*node
	parse = func(parent *TreeNode, nodes []*TreeNode) []*node {
		var out []*node
		for _, from := range nodes {
			var n *node
			switch from.Type {
			case "rule":
				n = f.rule(from.Selector, parse(from, from.Nodes)...)
			case "atrule":
				n = atRule("@"+from.Name, from.Params, parse(from, from.Nodes)...)
				if f.corrected {
					n.name = lowerLetters(n.name)
				}
			case "decl":
				n = decl(from.Prop, from.Value)
				if parent == nil || parent.Type != "atrule" || lowerLetters(parent.Name) != "plugin" {
					n.value = f.wideKeyword(n.value)
				}
				n.important = from.Important
			case "comment":
				if !strings.HasPrefix(from.Text, "!") {
					continue
				}
				n = comment(from.Text)
			default:
				throw("There is no type of nodes %q in PostCSS", from.Type)
			}
			if file := t.fileOf(from); file != nil {
				n.src = &Place{file, from.Source[1], from.Source[2]}
			}
			out = append(out, n)
		}
		return out
	}
	return parse(nil, t.Nodes)
}

// Tree returns what Build returned last as a tree. After [CompileTree] its files
// start with those of the tree that was compiled.
func (c *Compiler) Tree() *Tree {
	t := &Tree{Files: slices.Clone(c.files)}
	index := map[*File]int{}
	for i, file := range t.Files {
		index[file] = i
	}
	t.Nodes = treeOf(c.tree, func(file *File) int {
		i, ok := index[file]
		if !ok {
			i = len(t.Files)
			index[file] = i
			t.Files = append(t.Files, file)
		}
		return i
	})
	return t
}

// treeOf returns nodes as PostCSS has them, with their places if index says which file is
// which.
func treeOf(nodes []*node, index func(*File) int) []*TreeNode {
	var out []*TreeNode
	for _, n := range nodes {
		to := &TreeNode{}
		switch n.kind {
		case ruleNode:
			to.Type, to.Selector, to.Nodes = "rule", n.selector, treeOf(n.nodes, index)
		case atRuleNode:
			to.Type, to.Name, to.Params, to.Nodes = "atrule", strings.TrimPrefix(n.name, "@"), n.params, treeOf(n.nodes, index)
		case declarationNode:
			to.Type, to.Prop, to.Value, to.Important = "decl", n.property, n.value, n.important
		case commentNode:
			to.Type, to.Text = "comment", n.value
		default: // it prints nothing either
			continue
		}
		if n.src != nil && index != nil {
			to.Source = []int{index(n.src.File), n.src.Start, n.src.End}
		}
		out = append(out, to)
	}
	return out
}
