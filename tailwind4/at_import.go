package tailwind4

import "strings"

// Port of at-import.ts: `@import` and `@reference` put other stylesheets in the
// tree.

// Stylesheet is a stylesheet that another one imports.
type Stylesheet struct {
	Content string
	// Base is the folder that the paths in the stylesheet start from.
	Base string
	// Path is the file that it is from, if any. LoadFile sets it, for programs
	// that watch the files of a project. The compiler does not use it.
	Path string
}

type loadStylesheet func(id, base string) (Stylesheet, error)

// maxImportDepth ends stylesheets that import each other.
const maxImportDepth = 100

// substituteImports replaces the imports in a tree, and those in what they
// import. It reports whether there were any.
func substituteImports(ast *[]*node, base string, load loadStylesheet, depth int) (found bool) {
	var imports []func() // so that a mistake in an `@import` shows before any in the files

	walk(ast, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != atRuleNode || n.name != "@import" && n.name != "@reference" {
			return nodeAction{}
		}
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
			if depth > maxImportDepth {
				throw("Exceeded maximum recursion depth while resolving `%s` in `%s`)", i.uri, base)
			}
			sheet, err := load(i.uri, base)
			if err != nil {
				panic(thrown{err})
			}
			imported := parseCSS(sheet.Content)
			substituteImports(&imported, sheet.Base, load, depth+1)
			place.nodes = []*node{i.wrap(context(contextValues{base: sheet.Base, hasBase: true}, imported...))}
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

// wrap puts imported nodes in the at-rules that the import asks for.
func (i *importRule) wrap(n *node) *node {
	if i.hasLayer {
		n = atRule("@layer", i.layer, n)
	}
	if i.hasMedia {
		n = atRule("@media", i.media, n)
	}
	if i.hasSupports {
		if !strings.HasPrefix(i.supports, "(") {
			i.supports = "(" + i.supports + ")"
		}
		n = atRule("@supports", i.supports, n)
	}
	return n
}
