package tailwind

// @import: a port of postcss-import 15.1.0 (MIT) index.js and lib/, of the
// parts of resolve 1.22.14 (MIT) lib/async.js that its resolve-id.js uses, and
// of how the Tailwind 3 CLI runs it (src/cli/build/plugin.js).

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// importStmt is a statement of a stylesheet (parse-statements.js).
type importStmt struct {
	kind        string // charset, import, media or nodes
	node        *Node
	nodes       []*Node // kind nodes
	uri         string  // kind import
	fullURI     string
	media       []string
	layer       []string
	parentMedia []string
	parent      *importStmt   // the @import whose sheet starts with this statement
	children    []*importStmt // the statements of the imported sheet
	loaded      bool          // children is set
}

// importScope is a sheet (its path or its content) under a media and layer list.
type importScope struct{ sheet, media, layer string }

type importer struct {
	find   cssResolver
	warn   func(n *Node, format string, a ...any)
	files  map[importScope]bool
	hashes map[importScope]bool
	chain  []string // the sheets around the one being read

	postcss postcssVersion
}

// inlineImports puts the sheets the root's @imports name in their place.
// Remote sheets stay as @import rules, first in the root.
func (c *Context) inlineImports(root *Node) {
	im := &importer{
		find: cssResolver{read: c.opts.ReadFile},
		warn: func(n *Node, format string, a ...any) {
			c.warnAt(n, "postcss-import: "+format, a...)
		},
		files:   map[importScope]bool{},
		hashes:  map[importScope]bool{},
		postcss: c.postcss(),
	}
	if im.find.read == nil {
		im.find.read = jsmodule.FromDisk
	}
	bundle := im.parseStyles(root, nil, nil)
	applyImportRaws(bundle)
	applyImportMedia(bundle)

	root.Nodes = nil
	for _, s := range bundle {
		nodes := s.nodes
		if s.kind != "nodes" {
			nodes = []*Node{s.node}
		}
		for _, n := range nodes {
			n.Parent = nil
			root.Append(n)
		}
	}
}

// inlineImportsCLI is inlineImports as the Tailwind CLI runs it: the input's
// own @import "tailwindcss/..." rules are kept from it, for Tailwind to read.
func (c *Context) inlineImportsCLI(root *Node) {
	kept := map[*Node]string{}
	root.WalkAtRules(func(n *Node) {
		if n.Name == "import" && len(n.Params) > 0 && strings.HasPrefix(n.Params[1:], "tailwindcss/") {
			comment := &Node{Type: CommentNode, NoRaws: true, src: n.src, pos: n.pos}
			kept[comment] = n.Params
			n.Parent.InsertAfter(n, comment)
			n.Remove()
		}
	})
	c.inlineImports(root)
	root.Walk(func(n *Node) bool {
		if params, ok := kept[n]; ok {
			n.Parent.InsertAfter(n, &Node{Type: AtRuleNode, Name: "import", Params: params, src: n.src, pos: n.pos})
			n.Remove()
		}
		return true
	})
}

// warnOpen reports the @tailwind and @import rules without a semicolon at the
// end. Each goes on with the rule after it, as in "@tailwind base @tailwind
// components;", and is no rule that Tailwind or a browser knows. Tailwind says
// nothing.
func (c *Context) warnOpen(root *Node) {
	root.WalkAtRules(func(n *Node) {
		if n.Name != "tailwind" && n.Name != "import" {
			return
		}
		if n.HasBody || slices.ContainsFunc(vpParse(n.Params), func(v *vpNode) bool { return v.typ == "word" && v.value[0] == '@' }) {
			c.warnAt(n, "a semicolon is missing at the end of this `@%s`, so browsers pass over it and over the rule after it.", n.Name)
		}
	})
}

// warnImports reports the @import rules of local sheets that are still there:
// Tailwind leaves them as they are and says nothing.
func (c *Context) warnImports(root *Node) {
	if c.opts.Bundled {
		return
	}
	root.WalkAtRules(func(n *Node) {
		if n.Name != "import" {
			return
		}
		uri := importURI(vpParse(n.Params))
		if uri == "" || remoteURIRe.MatchString(uri) || strings.HasPrefix(uri, "data:") {
			return
		}
		hint := "Move it to the top level of the file to include them."
		switch {
		case uri == "tailwindcss" || strings.HasPrefix(uri, "tailwindcss/"):
			hint = "Use the `@tailwind` directives to include them."
		case c.opts.PostCSS && !c.opts.InlineImports:
			hint = "Set InlineImports (go4wind -inline-imports) to include them."
		case c.opts.Around != nil && c.opts.Around.All != nil:
			hint = "Put postcss-import before tailwindcss in the PostCSS config to include them."
		}
		c.warnAt(n, "`@import %s` is not inlined, so the output lacks the styles of that file. %s", n.Params, hint)
	})
}

// absPath is filepath.Abs, for a build that cannot go on without it.
func absPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		fail("%v", err)
	}
	return abs
}

var remoteURIRe = lazyregexp.New(`(?i)^(?:[a-z]+:)?//`)

func (im *importer) parseStyles(styles *Node, media, layer []string) []*importStmt {
	stmts := im.parseStatements(styles)
	for _, s := range stmts {
		s.media = joinImportMedia(media, s.media)
		s.parentMedia = media
		s.layer = append(append([]string{}, layer...), s.layer...)
		if s.kind == "import" && !remoteURIRe.MatchString(s.uri) {
			im.resolveImport(s)
		}
	}

	var charset *importStmt
	setCharset := func(s *importStmt) {
		if charset == nil {
			charset = s
		} else if !strings.EqualFold(s.node.Params, charset.node.Params) {
			fail("Incompatable @charset statements:\n  %s specified in %s\n  %s specified in %s",
				s.node.Params, s.node.src.file, charset.node.Params, charset.node.src.file)
		}
	}
	var imports, bundle []*importStmt
	for _, s := range stmts {
		switch {
		case s.kind == "charset":
			setCharset(s)
		case s.kind != "import":
			bundle = append(bundle, s)
		case !s.loaded:
			imports = append(imports, s)
		default:
			for i, child := range s.children {
				switch child.kind {
				case "import":
					imports = append(imports, child)
				case "charset":
					setCharset(child)
				default:
					bundle = append(bundle, child)
				}
				if i == 0 {
					child.parent = s
				}
			}
		}
	}
	if charset != nil {
		imports = append([]*importStmt{charset}, imports...)
	}
	return append(imports, bundle...)
}

// ---- lib/parse-statements.js ----

// parseStatements splits a sheet into its @charset, @import and @media rules
// and the runs of nodes between them. A misplaced or malformed @import or
// @charset is dropped with a warning.
func (im *importer) parseStatements(styles *Node) []*importStmt {
	var stmts []*importStmt
	var nodes []*Node
	flush := func() {
		if len(nodes) > 0 {
			stmts = append(stmts, &importStmt{kind: "nodes", nodes: nodes})
			nodes = nil
		}
	}
	for i, n := range styles.Nodes {
		var stmt *importStmt
		switch {
		case n.Type == AtRuleNode && n.Name == "import":
			stmt = im.parseImport(n, styles.Nodes[:i])
		case n.Type == AtRuleNode && n.Name == "media":
			stmt = &importStmt{kind: "media", node: n, media: splitImportMedia(vpParse(n.Params))}
		case n.Type == AtRuleNode && n.Name == "charset":
			if i > 0 {
				im.warn(n, "@charset must precede all other statements")
			} else {
				stmt = &importStmt{kind: "charset", node: n}
			}
		default:
			nodes = append(nodes, n)
			continue
		}
		flush()
		if stmt != nil {
			stmts = append(stmts, stmt)
		}
	}
	flush()
	return stmts
}

// parseImport reads the @import rule n, which comes after the nodes before.
func (im *importer) parseImport(n *Node, before []*Node) *importStmt {
	for _, p := range before {
		ok := p.Type == CommentNode
		if p.Type == AtRuleNode {
			ok = p.Name == "import" || p.Name == "charset" || (p.Name == "layer" && !p.HasBody)
		}
		if !ok {
			im.warn(n, "@import must precede all other statements (besides @charset or empty @layer)")
			return nil
		}
	}
	if n.HasBody {
		im.warn(n, "It looks like you didn't end your @import statement correctly. Child nodes are attached to it.")
		return nil
	}
	params := vpParse(n.Params)
	uri := importURI(params)
	if uri == "" {
		im.warn(n, "Unable to find uri in '%s'", n)
		return nil
	}
	s := &importStmt{kind: "import", node: n, uri: uri, fullURI: vpStringifyNode(params[0])}
	if len(params) > 2 && (params[2].typ == "word" || params[2].typ == "function") && params[2].value == "layer" {
		if params[1].typ != "space" {
			im.warn(n, "Invalid import layer statement")
			return nil
		}
		s.layer = []string{vpStringify(params[2].nodes)}
		params = params[2:]
	}
	if len(params) > 2 {
		if params[1].typ != "space" {
			im.warn(n, "Invalid import media statement")
			return nil
		}
		s.media = splitImportMedia(params[2:])
	}
	return s
}

// importURI is the sheet @import params name, "" when there is none.
func importURI(params []*vpNode) string {
	if len(params) == 0 {
		return ""
	}
	p := params[0]
	if p.typ == "function" && p.value == "url" && len(p.nodes) > 0 {
		return p.nodes[0].value
	}
	if p.typ == "string" {
		return p.value
	}
	return ""
}

func splitImportMedia(params []*vpNode) []string {
	var list []string
	var item strings.Builder
	for _, v := range params {
		if v.typ == "div" && v.value == "," {
			list = append(list, item.String())
			item.Reset()
			continue
		}
		item.WriteString(vpStringifyNode(v))
	}
	return append(list, item.String())
}

// ---- lib/join-media.js ----

var mediaKeywordRe = lazyregexp.New(`(?i)^(all|not|only|print|screen)`)

func joinImportMedia(parent, child []string) []string {
	if len(parent) == 0 {
		return child
	}
	if len(child) == 0 {
		return parent
	}
	var media []string
	for _, p := range parent {
		for _, c := range child {
			switch {
			case p == c:
			case mediaKeywordRe.MatchString(c) && !mediaKeywordRe.MatchString(p):
				media = append(media, c+" and "+p)
			default:
				media = append(media, p+" and "+c)
			}
		}
	}
	return media
}

// ---- loading ----

var dataURIRe = lazyregexp.New(`(?i)^data:text/css;base64,`)

func (im *importer) resolveImport(s *importStmt) {
	if dataURIRe.MatchString(s.uri) {
		// This @import stays when there is nothing to put in its place.
		css := decodeBase64(s.uri[len("data:text/css;base64,"):])
		s.children, s.loaded = im.load(s, s.uri, css)
		return
	}
	base := absPath(".")
	if s.node.src.file != "" {
		base = filepath.Dir(s.node.src.file)
	}
	file, css, ok := im.find.resolve("./"+s.uri, base)
	if !ok {
		file, css, ok = im.find.resolve(s.uri, base)
	}
	if !ok {
		file = strings.TrimSuffix(s.uri, ".css")
		if css, ok = tailwindSheets[file]; !ok {
			fail("Failed to find '%s'\n  in [\n    %s\n  ]", s.uri, base)
		}
	}
	s.children, _ = im.load(s, file, css)
	s.loaded = true
}

// tailwindSheets are the stylesheets of the tailwindcss package, for a project
// that has no node_modules.
var tailwindSheets = map[string]string{
	"tailwindcss/base":       "@tailwind base;\n",
	"tailwindcss/components": "@tailwind components;\n",
	"tailwindcss/utilities":  "@tailwind utilities;\n",
	"tailwindcss/variants":   "@tailwind variants;\n",
	"tailwindcss/screens":    "@tailwind screens;\n",
	"tailwindcss/tailwind":   "@tailwind base;\n\n@tailwind components;\n\n@tailwind utilities;\n",
}

// load returns the statements of the sheet css at file. There are none when s
// is not the first to import file under its media and layers. The result is
// false when css is empty or came from another file before.
func (im *importer) load(s *importStmt, file, css string) ([]*importStmt, bool) {
	checkLayerNames(s)
	scope := importScope{file, strings.Join(s.media, ","), strings.Join(s.layer, ",")}
	if im.files[scope] {
		return nil, true
	}
	im.files[scope] = true
	if jsTrim(css) == "" {
		im.warn(s.node, "%s is empty", file)
		return nil, false
	}
	scope.sheet = css
	if im.hashes[scope] {
		return nil, false
	}

	// A circle of imports ends when a sheet comes back under the same media
	// and layers. postcss-import never ends when these grow each time around;
	// in a circle that ends, a sheet comes back three times at most.
	around := 0
	for _, f := range im.chain {
		if f == file {
			around++
		}
	}
	if around > 4 {
		fail("Circular `@import` of %s: it comes back under more media queries or layers each time.", file)
	}
	im.chain = append(im.chain, file)
	defer func() { im.chain = im.chain[:len(im.chain)-1] }()

	styles := im.postcss.parse(css, absPath(file))
	hasImport := false
	for _, n := range styles.Nodes {
		hasImport = hasImport || (n.Type == AtRuleNode && n.Name == "import")
	}
	if !hasImport {
		im.hashes[scope] = true
	}
	return im.parseStyles(styles, s.media, s.layer), true
}

// decodeBase64 decodes like Node's Buffer: either alphabet, up to the first "=",
// and without the characters that are not base64.
func decodeBase64(s string) string {
	s, _, _ = strings.Cut(s, "=")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '-':
			return '+'
		case r == '_':
			return '/'
		case r == '+' || r == '/' || r >= '0' && r <= '9' || r|0x20 >= 'a' && r|0x20 <= 'z':
			return r
		}
		return -1
	}, s)
	b, _ := base64.RawStdEncoding.DecodeString(s)
	return jsmodule.Decode(string(b))
}

// checkLayerNames is assign-layer-names.js without the nameLayer option.
func checkLayerNames(s *importStmt) {
	for _, l := range s.layer {
		if jsTrim(l) == "" {
			s.node.fail(`When using anonymous layers in @import you must also set the "nameLayer" plugin option`)
		}
	}
}

// ---- output ----

func applyImportRaws(bundle []*importStmt) {
	for i, s := range bundle {
		if i == 0 {
			continue
		}
		first := s.node
		if s.kind == "nodes" {
			first = s.nodes[0]
		}
		if s.parent != nil {
			first.Before, first.BeforeSet = s.parent.node.Before, s.parent.node.BeforeSet
		} else if s.kind == "nodes" && first.Before == "" {
			first.Before, first.BeforeSet = "\n", true
		}
	}
}

// applyImportMedia writes each statement's media and layers: into the params of
// an @import or @media rule, or as rules around the statement.
func applyImportMedia(bundle []*importStmt) {
	// from is what the rule comes from in messages
	wrap := func(from *Node, name, params string) *Node {
		return &Node{Type: AtRuleNode, Name: name, Params: params, src: from.src, pos: from.pos}
	}
	for _, s := range bundle {
		if (len(s.media) == 0 && len(s.layer) == 0) || s.kind == "charset" {
			continue
		}
		if len(s.layer) > 1 {
			checkLayerNames(s)
		}
		media, layer := strings.Join(s.media, ", "), strings.Join(s.layer, ".")
		switch s.kind {
		case "import":
			params := s.fullURI
			if len(s.layer) > 0 {
				params += " layer"
				if layer != "" {
					params += "(" + layer + ")"
				}
			}
			if media != "" {
				params += " " + media
			}
			s.node.Params = params
		case "media":
			if len(s.layer) == 0 {
				s.node.Params = media
				continue
			}
			outer := wrap(s.node, "layer", layer)
			inner := outer
			if len(s.parentMedia) > 0 {
				outer = wrap(s.node, "media", strings.Join(s.parentMedia, ", "))
				outer.Append(inner)
			}
			inner.Append(s.node)
			s.node = outer
		default:
			first := s.nodes[0]
			var outer, inner *Node
			if len(s.layer) > 0 {
				inner = wrap(first.Parent, "layer", layer)
				outer = inner
			}
			if len(s.media) > 0 {
				outer = wrap(first.Parent, "media", media)
				if inner == nil {
					inner = outer
				} else {
					outer.Append(inner)
				}
			}
			first.Parent.InsertBefore(first, outer)
			for _, n := range s.nodes {
				n.Parent = nil
			}
			if first.Before == "" {
				first.Before, first.BeforeSet = "\n", true
			}
			inner.Append(s.nodes...)
			s.kind, s.node, s.nodes = "media", outer, nil
		}
	}
}

// ---- resolve ----

// cssResolver is resolve with postcss-import's options: .css files, packages
// in web_modules and node_modules or from Yarn's Plug'n'Play, symlinks followed. It
// looks for a file by reading it, so that Options.ReadFile hears of each place.
type cssResolver struct {
	read func(path string) ([]byte, error)
}

var relativeIDRe = lazyregexp.New(`^(?:\.\.?(?:/|$)|/|([A-Za-z]:)?[/\\])`)

// resolve returns the path and the content of the sheet that @import id names
// in a sheet of the directory base.
func (r cssResolver) resolve(id, base string) (file, css string, ok bool) {
	base = jsmodule.RealPath(base)
	if relativeIDRe.MatchString(id) {
		path := jsmodule.From(base, id)
		if file, css, ok = r.named(id, path); ok {
			return file, css, true
		}
		file, css, _ = r.asDirectory(path, 0)
		return jsmodule.RealPath(file), css, file != ""
	}
	for dir := base; ; dir = filepath.Dir(dir) {
		for _, modules := range []string{"web_modules", "node_modules"} {
			path := filepath.Join(dir, modules, filepath.FromSlash(id))
			if file, css, ok = r.named(id, path); !ok {
				file, css, ok = r.asDirectory(path, 0)
			}
			if ok {
				return jsmodule.RealPath(file), css, file != ""
			}
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	path := jsmodule.ReadFile(r.read).FromYarn(base, id)
	if path == "" {
		return "", "", false
	}
	if file, css, ok = r.named(id, path); !ok {
		file, css, _ = r.asDirectory(path, 0)
	}
	return file, css, file != ""
}

// named looks for the file with this id and path. A slash at the end of an id says that it
// is a folder, but Node on Windows finds a file with it too.
func (r cssResolver) named(id, path string) (file, css string, ok bool) {
	switch {
	case !strings.HasSuffix(id, "/"):
		return r.asFile(path)
	case filepath.Separator == '\\':
		css, ok = r.file(path)
	}
	return path, css, ok
}

// file reads the file at path, if there is one.
func (r cssResolver) file(path string) (string, bool) {
	if st, err := os.Stat(path); err == nil && st.Mode()&(fs.ModeDevice|fs.ModeSocket) != 0 {
		return "", false
	}
	b, err := r.read(path)
	if err == nil {
		return jsmodule.Text(b), true
	}
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
		if st, e := os.Stat(path); e != nil || !st.IsDir() {
			fail("%v", err)
		}
	}
	return "", false
}

func (r cssResolver) asFile(path string) (file, css string, ok bool) {
	for _, file := range []string{path, path + ".css"} {
		if css, ok := r.file(file); ok {
			return file, css, true
		}
	}
	return "", "", false
}

// asDirectory finds the stylesheet of a directory: what its package.json
// names (style, or a main that is CSS), or index.css. done is also set without a
// file, if the name is no text: then nobody looks further. depth is the number of
// package.json files on the way here.
func (r cssResolver) asDirectory(path string, depth int) (file, css string, done bool) {
	index := filepath.Join(path, "index")
	var pkg map[string]any
	b, _ := r.file(filepath.Join(jsmodule.RealPath(path), "package.json"))
	if json.Unmarshal([]byte(b), &pkg) != nil || pkg == nil {
		return r.asFile(index)
	}
	name := pkg["style"]
	if !truthy(name) {
		if name = pkg["main"]; !isCSS(name) {
			name = "index.css"
		}
	}
	main, isText := name.(string)
	if !isText || depth > 32 { // 32: they name each other
		return "", "", true
	}
	if main == "." || main == "./" {
		main = "index"
	}
	target := jsmodule.From(path, main)
	if file, css, done = r.asFile(target); !done {
		file, css, done = r.asDirectory(target, depth+1)
	}
	if !done {
		file, css, done = r.asFile(index)
	}
	return file, css, done
}

// isCSS reports whether a value in a package.json ends in .css as a text. A list does
// if its last item does.
func isCSS(v any) bool {
	if list, ok := v.([]any); ok && len(list) > 0 {
		return isCSS(list[len(list)-1])
	}
	name, _ := v.(string)
	return strings.HasSuffix(name, ".css")
}
