package tailwind4

import (
	"slices"
	"strings"
)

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

	isBuiltIn bool   // it is a part of this package
	rebaseTo  string // the folder that addresses in url(…) have to start from, or ""
	goesOn    bool   // see cssText
}

// IsBuiltIn reports whether the stylesheet is a part of this package. Then Path is only
// a name for it, and not a file.
func (s Stylesheet) IsBuiltIn() bool { return s.isBuiltIn }

// parse reads the stylesheet. imported is the `@import` that names it. See
// Compiler.Unclosed for the other result.
func (s Stylesheet) parse(f fixes, imported *Place) ([]*node, *Place) {
	var file *File
	if s.Path != "" {
		file = newFile(s.Path, s.Content)
		if s.isBuiltIn {
			file.imported = imported
		}
	}
	text := newCSSText(s.Content, file)
	text.fixes, text.goesOn = f, s.goesOn
	nodes, unclosed := text.parse()
	if s.rebaseTo != "" {
		f.rebaseURLs(nodes, s.Base, s.rebaseTo)
	}
	return nodes, unclosed
}

type loadStylesheet func(id, base string) (Stylesheet, error)

// once keeps what load returns, as throwNearest goes through the stylesheets again.
func (load loadStylesheet) once() loadStylesheet {
	type result struct {
		sheet Stylesheet
		err   error
	}
	results := map[[2]string]result{}
	return func(id, base string) (Stylesheet, error) {
		key := [2]string{id, base}
		r, ok := results[key]
		if !ok {
			r.sheet, r.err = load(id, base)
			results[key] = r
		}
		return r.sheet, r.err
	}
}

// maxImportDepth ends stylesheets that import each other.
const maxImportDepth = 100

// substituteImports replaces the imports in a tree, and those in what they
// import. It reports whether there were any.
func substituteImports(ast *[]*node, base string, load loaders) (found bool) {
	imports, found := load.fixes.findImports(ast, base, load.open)
	load.stylesheet = load.stylesheet.once()
	if load.on == nil {
		load.on = &switches{}
	}
	defer func() {
		r := recover()
		if _, ok := r.(thrown); ok {
			throwNearest(imports, load)
		}
		if r != nil {
			panic(r)
		}
	}()
	for _, i := range imports {
		i.resolve(load, 0)
	}
	if load.on.scopedBase {
		for _, i := range load.on.bases {
			i.takeOutBase()
		}
	}
	return found
}

// foundImport is an import that has to be replaced.
type foundImport struct {
	rule  *importRule
	src   *Place
	base  string // the folder of the stylesheet that it is in
	place *node  // what is there instead: a context, still without nodes
	scope *scope // for the base styles of a part of the page, see fixes.scopedImport
}

// findImports takes the imports out of a tree, but for those that are for the
// browser. found is also set when there are only such. open gets the places of
// those without a semicolon at the end, if it is not nil.
func (f fixes) findImports(ast *[]*node, base string, open *[]*Place) (imports []*foundImport, found bool) {
	walk(ast, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind == atRuleNode && n.name == "@scope" {
			if i, rest := f.scopedImport(n, base); i != nil {
				imports, found = append(imports, i), true
				return nodeAction{kind: walkReplace, nodes: append([]*node{i.place}, rest...)}
			}
		}
		if n.kind != atRuleNode || n.name != "@import" && n.name != "@reference" {
			return nodeAction{}
		}
		defer locate(n.src)
		params := f.parseValue(n.params)
		if open != nil && isOpen(n, params) {
			*open = append(*open, n.src)
		}
		i := f.parseImport(params)
		if i == nil {
			return nodeAction{}
		}
		i.uri = f.urlScheme(i.uri)
		if n.name == "@reference" {
			i.media, i.hasMedia = "reference", true
		}
		found = true
		for _, scheme := range []string{"data:", "http://", "https://"} {
			if strings.HasPrefix(i.uri, scheme) {
				return nodeAction{}
			}
		}
		place := context(contextValues{})
		imports = append(imports, &foundImport{rule: i, src: n.src, base: base, place: place})
		return nodeAction{kind: walkReplaceSkip, nodes: []*node{place}}
	}, nil)
	return imports, found
}

// isOpen reports whether an import has no semicolon at the end, so that it goes on
// with the rule after it: `@import "tailwindcss" @theme { … }`.
func isOpen(n *node, params []*valueNode) bool {
	return len(n.nodes) > 0 || slices.ContainsFunc(params, func(v *valueNode) bool { return v.kind == wordValue && v.value[0] == '@' })
}

// read returns what is imported, the folder it is in, and how much that takes from
// a budget that has left.
func (i *foundImport) read(load loaders, left int64) (ast []*node, base string, size int64) {
	defer locate(i.src)
	sheet, err := load.stylesheet(i.rule.uri, i.base)
	if err != nil {
		panic(thrown{err: err})
	}
	ast, unclosed := sheet.parse(load.fixes, i.src)
	if unclosed != nil {
		*load.unclosed = append(*load.unclosed, unclosed)
	}
	return ast, sheet.Base, int64(len(sheet.Content)) + treeSize(ast, left)
}

// resolve puts what is imported in its place, with what that imports.
func (i *foundImport) resolve(load loaders, depth int) {
	defer locate(i.src)
	if depth > maxImportDepth {
		throw("Exceeded maximum recursion depth while resolving `%s` in `%s`)", i.rule.uri, i.base)
	}
	ast, base, size := i.read(load, load.budget.left())
	load.budget.spend(size) // the same one can be imported many times
	imports, _ := load.fixes.findImports(&ast, base, load.open)
	for _, i := range imports {
		i.resolve(load, depth+1)
	}
	if i.scope != nil {
		i.scope.limit(ast)
		load.on.scopedBase = true
	} else if i.isPageBase() {
		load.on.bases = append(load.on.bases, i)
	}
	i.place.nodes = []*node{i.rule.wrap(context(contextValues{base: base, hasBase: true}, ast...), i.src)}
}

// throwNearest throws the mistake that is the fewest imports away. The original
// reads all stylesheets at the same time, so of several mistakes it shows this
// one. It returns if there is none within the limits.
func throwNearest(imports []*foundImport, load loaders) {
	type stylesheet struct {
		ast  []*node
		base string
	}
	seen := map[[2]string]bool{}
	left := load.budget.max
	for depth := 0; len(imports) > 0 && depth <= maxImportDepth; depth++ {
		var sheets []stylesheet
		for _, i := range imports {
			key := [2]string{i.rule.uri, i.base}
			if seen[key] {
				continue
			}
			seen[key] = true
			ast, base, size := i.read(load, left)
			if left -= size; left < 0 {
				return
			}
			sheets = append(sheets, stylesheet{ast, base})
		}
		imports = nil
		for _, s := range sheets {
			inner, _ := load.fixes.findImports(&s.ast, s.base, nil)
			imports = append(imports, inner...)
		}
	}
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
func (f fixes) parseImport(params []*valueNode) *importRule {
	var i importRule
	// No browser loads a stylesheet with two of them. An empty one, such as `layer`, counts
	// too: #20732
	onlyOne := func(name string, isThere bool) {
		if f.corrected && isThere {
			throw("An `@import` can only have one `%s(…)`", name)
		}
	}
	for at, n := range params {
		if n.kind == separatorValue {
			continue
		}
		if n.kind == wordValue && i.uri == "" {
			if n.value[0] != '"' && n.value[0] != '\'' {
				return nil
			}
			i.uri = inner(n.value, 1)
			continue
		}
		name := asciiLower(n.value)
		if i.uri == "" || n.kind == functionValue && name == "url" {
			return nil
		}
		switch {
		case name == "layer":
			onlyOne(name, i.hasLayer)
			if i.layer != "" {
				return nil
			}
			if i.supports != "" || f.corrected && i.hasSupports {
				throw("`layer(…)` in an `@import` should come before any other functions or conditions")
			}
			i.layer, i.hasLayer = valueToCSS(n.nodes), true
			continue
		case name == "supports" && n.kind == functionValue:
			onlyOne(name, i.hasSupports)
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
