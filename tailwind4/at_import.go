package tailwind4

import "strings"

// Port of at-import.ts: `@import` and `@reference` put other stylesheets in the
// tree.

// Stylesheet is a stylesheet that another one imports.
type Stylesheet struct {
	Content string
	// Base is the folder that the paths in the stylesheet start from.
	Base string
	// Path is the file that it is from, if any. LoadFile sets it. The compiler
	// needs it only to say where something comes from, such as a mistake.
	Path string

	isBuiltIn bool   // it is one of Tailwind itself
	rebaseTo  string // the folder that addresses in url(…) have to start from, or ""
}

// parse reads the stylesheet. imported is the `@import` that names it.
func (s Stylesheet) parse(imported *Place) []*node {
	var file *File
	if s.Path != "" {
		file = &File{Path: s.Path, Text: s.Content}
		if s.isBuiltIn {
			file.imported = imported
		}
	}
	nodes := newCSSText(s.Content, file).parse()
	if s.rebaseTo != "" {
		rebaseURLs(nodes, s.Base, s.rebaseTo)
	}
	return nodes
}

type loadStylesheet func(id, base string) (Stylesheet, error)

// maxImportDepth ends stylesheets that import each other.
const maxImportDepth = 100

// substituteImports replaces the imports in a tree, and those in what they
// import. It reports whether there were any.
func substituteImports(ast *[]*node, base string, load loaders, depth int) (found bool) {
	var imports []func() // so that a mistake in an `@import` shows before any in the files

	walk(ast, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != atRuleNode || n.name != "@import" && n.name != "@reference" {
			return nodeAction{}
		}
		defer locate(n.src)
		i := parseImport(parseValue(n.params))
		if i == nil {
			return nodeAction{}
		}
		if n.name == "@reference" {
			i.media, i.hasMedia = "reference", true
		}
		found = true

		// Imports for the browser stay
		for _, scheme := range []string{"data:", "http://", "https://"} {
			if strings.HasPrefix(i.uri, scheme) {
				return nodeAction{}
			}
		}

		place := context(contextValues{})
		imports = append(imports, func() {
			defer locate(n.src)
			if depth > maxImportDepth {
				throw("Exceeded maximum recursion depth while resolving `%s` in `%s`)", i.uri, base)
			}
			sheet, err := load.stylesheet(i.uri, base)
			if err != nil {
				panic(thrown{err})
			}
			imported := sheet.parse(n.src)
			load.budget.spendTree(imported) // the same one can be imported many times
			substituteImports(&imported, sheet.Base, load, depth+1)
			place.nodes = []*node{i.wrap(context(contextValues{base: sheet.Base, hasBase: true}, imported...), n.src)}
		})
		return nodeAction{kind: walkReplaceSkip, nodes: []*node{place}}
	}, nil)

	for _, add := range imports {
		add()
	}
	return found
}

// importRule is what the params of an `@import` say.
type importRule struct {
	uri                             string
	layer, supports, media          string
	hasLayer, hasSupports, hasMedia bool
}

// parseImport returns nil when the import is not one that Tailwind replaces.
//
// Modified version of `parse-statements` from postcss-import
// <https://github.com/postcss/postcss-import>
// Copyright (c) 2014 Maxime Thirouin, Jason Campbell & Kevin Mårtensson
// Released under the MIT License.
func parseImport(params []*valueNode) *importRule {
	var i importRule
	for at, n := range params {
		if n.kind == separatorValue {
			continue
		}
		if n.kind == wordValue && i.uri == "" {
			if n.value[0] != '"' && n.value[0] != '\'' {
				return nil
			}
			i.uri = slice(n.value, 1, len(n.value)-1)
			continue
		}
		name := asciiLower(n.value)
		if i.uri == "" || n.kind == functionValue && name == "url" {
			return nil
		}
		switch {
		case name == "layer":
			if i.layer != "" {
				return nil
			}
			if i.supports != "" {
				throw("`layer(…)` in an `@import` should come before any other functions or conditions")
			}
			i.layer, i.hasLayer = valueToCSS(n.nodes), true
			continue
		case name == "supports" && n.kind == functionValue:
			if i.supports != "" {
				return nil
			}
			i.supports, i.hasSupports = valueToCSS(n.nodes), true
			continue
		}
		i.media, i.hasMedia = valueToCSS(params[at:]), true
		break
	}
	if i.uri == "" {
		return nil
	}
	return &i
}

// wrap puts imported nodes in the at-rules that the import, which is at src, asks
// for.
func (i *importRule) wrap(n *node, src *Place) *node {
	in := func(name, params string) {
		n = atRule(name, params, n)
		n.src = src
	}
	if i.hasLayer {
		in("@layer", i.layer)
	}
	if i.hasMedia {
		in("@media", i.media)
	}
	if i.hasSupports {
		if !strings.HasPrefix(i.supports, "(") {
			i.supports = "(" + i.supports + ")"
		}
		in("@supports", i.supports)
	}
	return n
}
