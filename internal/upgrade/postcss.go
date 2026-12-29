package upgrade

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// PostCSS is a file with a list of plugins for PostCSS after the upgrade: a PostCSS config, or
// one of a program that has such a list in it, such as Vite.
type PostCSS struct {
	Text string
	// Added and Removed are npm packages.
	Added, Removed []string
	// Config is the Tailwind config that the options of the plugin name.
	Config string
	Notes  []Note
}

const (
	tailwindPlugin = "tailwindcss"
	nestingPlugin  = "tailwindcss/nesting"
	importPlugin   = "postcss-import"
	prefixPlugin   = "autoprefixer"
	newPlugin      = "@tailwindcss/postcss"
)

// PostCSSConfig changes the plugins for PostCSS in a file. Tailwind 4 has one of its own name for
// it, and does by itself what the plugins for imports, nesting and vendor prefixes were for. ok
// is false for a file without Tailwind 3 among such plugins.
func PostCSSConfig(file, src string) (p PostCSS, ok bool) {
	p.Text = src
	lead := ""
	if IsJSON(file) {
		lead, file = "module.exports = ", file+".js"
	}
	text := lead + src
	f, layout, err := jsread.ParseLayout(file, text)
	if err != nil {
		return p, false
	}
	e := &postCSSEditor{src: text, layout: layout, modules: map[string]string{}, from: map[string]jsread.StmtRange{}}
	e.readModules()
	_ = f
	for _, n := range slices.SortedFunc(mapKeys(layout.Exprs), func(a, b jsread.Node) int { return layout.Exprs[a].Start - layout.Exprs[b].Start }) {
		if list := e.entries(n); hasTailwind(list) {
			e.upgrade(list)
		}
	}
	if len(e.edits) == 0 {
		return p, false
	}
	e.removeUnused()
	p.Added, p.Removed, p.Config = e.added, e.removed, e.config
	p.Text = strings.TrimPrefix(e.apply(), lead)
	if at := strings.Index(p.Text, nestingPlugin); at >= 0 && !isInComment(p.Text, at) {
		p.Notes = append(p.Notes, Note{at, "names " + nestingPlugin + ", which Tailwind 4 doesn't have and doesn't need"})
	}
	return p, true
}

// IsJSON reports whether a config is JSON by its name.
func IsJSON(file string) bool {
	return strings.EqualFold(filepath.Ext(file), ".json") || filepath.Base(file) == ".postcssrc"
}

func mapKeys[K comparable, V any](m map[K]V) func(yield func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

type textEdit struct {
	start, end int
	text       string
	isCut      bool // of an item in a list, with its comma
}

type postCSSEditor struct {
	src     string
	layout  *jsread.Layout
	modules map[string]string           // by the names of variables
	from    map[string]jsread.StmtRange // where these are declared

	edits          []textEdit
	added, removed []string
	config         string
}

// pluginEntry is an item in a list of plugins.
type pluginEntry struct {
	module      string // "" for one that isn't known
	local       string // the variable with it
	item        jsread.Range
	key         bool        // the item is a property, with the module as its name
	name        jsread.Node // the text with the module, nil for one in a variable
	options     jsread.Node // nil without
	hasOptions  bool        // others than an empty object
	optionsFrom int         // for the options of a call: where its parentheses are
}

func (e *postCSSEditor) readModules() {
	for _, s := range e.layout.Stmts {
		for _, stmt := range s.Stmts {
			switch stmt := stmt.(type) {
			case *jsread.Import:
				for _, name := range append([]string{stmt.Default, stmt.Namespace}, defaultNames(stmt)...) {
					if name != "" {
						e.modules[name], e.from[name] = stmt.From, s
					}
				}
			case *jsread.VarDecl:
				if name := required(stmt.Init); name != "" && stmt.Target.Kind == jsread.NamePattern {
					e.modules[stmt.Target.Name], e.from[stmt.Target.Name] = name, s
				}
			}
		}
	}
}

// entries reads a list or an object as plugins.
func (e *postCSSEditor) entries(n jsread.Node) (all []pluginEntry) {
	switch n := n.(type) {
	case *jsread.Object:
		for _, p := range n.Props {
			entry := pluginEntry{module: p.Name, key: true, options: p.Value}
			entry.item = e.layout.Exprs[p.Value]
			entry.item.Start = entry.item.Prop
			if p.Spread || p.Computed != nil || entry.item.End == 0 || entry.item.Key != "" {
				entry.module = ""
			}
			entry.hasOptions = !isEmptyOptions(p.Value)
			if text, ok := literal(p.Value); ok && p.Name == nestingPlugin && text == "postcss-nesting" {
				entry.hasOptions = false
			}
			all = append(all, entry)
		}
	case *jsread.Array:
		for _, x := range n.Elems {
			if x == nil {
				continue
			}
			entry := e.entry(x)
			entry.item = e.layout.Exprs[x]
			all = append(all, entry)
		}
	}
	return all
}

// entry reads an item of a list: a name, a module, one that is called, or a name with options.
func (e *postCSSEditor) entry(n jsread.Node) (p pluginEntry) {
	switch x := n.(type) {
	case *jsread.Literal:
		p.module, _ = x.Value.(string)
		p.name = x
	case *jsread.Ident:
		p.module, p.local = e.modules[x.Name], x.Name
	case *jsread.Array: // as Next.js has them
		if len(x.Elems) == 0 || len(x.Elems) > 2 {
			return p
		}
		if first, ok := x.Elems[0].(*jsread.Literal); ok {
			p.module, _ = first.Value.(string)
			p.name = first
		}
		if len(x.Elems) == 2 {
			p.options, p.hasOptions = x.Elems[1], !isEmptyOptions(x.Elems[1])
		}
	case *jsread.Member:
		if x.Name == "default" {
			return e.entry(x.X)
		}
	case *jsread.Call:
		if name := required(x); name != "" {
			p.module, p.name = name, x.Args[0]
			return p
		}
		p = e.entry(x.Fn)
		if p.module == "" || p.options != nil || len(x.Args) > 1 {
			return pluginEntry{}
		}
		if len(x.Args) == 1 {
			p.options, p.hasOptions = x.Args[0], !isEmptyOptions(x.Args[0])
			if required(x.Args[0]) == "postcss-nesting" || e.moduleOf(x.Args[0]) == "postcss-nesting" {
				p.hasOptions = false
			}
		}
	}
	return p
}

func (e *postCSSEditor) moduleOf(n jsread.Node) string {
	if id, ok := n.(*jsread.Ident); ok {
		return e.modules[id.Name]
	}
	return ""
}

func isEmptyOptions(n jsread.Node) bool {
	o, ok := n.(*jsread.Object)
	return ok && len(o.Props) == 0
}

func hasTailwind(list []pluginEntry) bool {
	return slices.ContainsFunc(list, func(p pluginEntry) bool {
		_, isText := p.options.(*jsread.Literal)
		// { "tailwindcss": "^3.4.1" } is a list of packages
		return p.module == tailwindPlugin && !(p.key && isText)
	})
}

func (e *postCSSEditor) upgrade(list []pluginEntry) {
	for i, p := range list {
		switch {
		case p.module == tailwindPlugin:
			e.rename(p)
			e.dropConfig(p)
			e.added = appendNew(e.added, newPlugin)
		case p.module == nestingPlugin:
			e.cut(p)
		case p.module == prefixPlugin && !p.hasOptions:
			e.cut(p)
			e.removed = appendNew(e.removed, prefixPlugin)
		case p.module == importPlugin && !p.hasOptions:
			// Another plugin before Tailwind can need the files that it brings in
			rest := list[i+1:]
			for len(rest) > 0 && rest[0].module == nestingPlugin {
				rest = rest[1:]
			}
			if len(rest) > 0 && rest[0].module == tailwindPlugin {
				e.cut(p)
				e.removed = appendNew(e.removed, importPlugin)
			}
		}
	}
}

func appendNew(list []string, item string) []string {
	if slices.Contains(list, item) {
		return list
	}
	return append(list, item)
}

func (e *postCSSEditor) add(edit textEdit) {
	if !slices.Contains(e.edits, edit) {
		e.edits = append(e.edits, edit)
	}
}

func (e *postCSSEditor) cut(p pluginEntry) {
	e.add(textEdit{start: p.item.Start, end: p.item.End, isCut: true})
}

// rename gives the plugin its new name, where that is written.
func (e *postCSSEditor) rename(p pluginEntry) {
	start, end := 0, 0
	switch {
	case p.key:
		start = p.item.Prop
		end = start + len(tailwindPlugin)
		if c := e.src[start]; c == '"' || c == '\'' {
			end += 2
		}
	case p.name != nil:
		r := e.layout.Exprs[p.name]
		start, end = r.Start, r.End
	default:
		s := e.from[p.local]
		for _, quote := range []string{`'`, `"`, "`"} {
			if at := strings.Index(e.src[s.Start:s.End], quote+tailwindPlugin+quote); at >= 0 {
				start = s.Start + at
				end = start + len(tailwindPlugin) + 2
			}
		}
	}
	if end == 0 {
		return
	}
	quote := e.src[start : start+1]
	if !strings.Contains("'\"`", quote) {
		quote = "'"
		if strings.Count(e.src, `"`) > strings.Count(e.src, `'`) {
			quote = `"`
		}
	}
	e.add(textEdit{start: start, end: end, text: quote + newPlugin + quote})
}

// dropConfig takes the path of the config out of the options of Tailwind.
func (e *postCSSEditor) dropConfig(p pluginEntry) {
	if p.options == nil {
		return
	}
	r := e.layout.Exprs[p.options]
	o, isObject := p.options.(*jsread.Object)
	if !isObject {
		if name := e.lastText(p.options); name != "" || !p.key {
			e.config = cmp.Or(e.config, name)
			text := ""
			if p.key {
				text = "{}"
			}
			e.add(textEdit{start: r.Start, end: r.End, text: text})
		}
		return
	}
	for _, prop := range o.Props {
		if prop.Name != "config" || prop.Spread || prop.Computed != nil {
			continue
		}
		e.config = cmp.Or(e.config, e.lastText(prop.Value))
		value := e.layout.Exprs[prop.Value]
		if len(o.Props) == 1 {
			e.add(textEdit{start: r.Start, end: r.End, text: "{}"})
		} else if value.End > 0 {
			e.add(textEdit{start: value.Prop, end: value.End, isCut: true})
		}
	}
}

// lastText returns a text, or the last argument of something like path.join(__dirname, "a.js").
func (e *postCSSEditor) lastText(n jsread.Node) string {
	if call, ok := n.(*jsread.Call); ok && len(call.Args) > 0 {
		return e.lastText(call.Args[len(call.Args)-1])
	}
	value, _ := literal(n)
	text, _ := value.(string)
	return text
}

// removeUnused takes away what loads the modules whose plugins are gone.
func (e *postCSSEditor) removeUnused() {
	for name, module := range e.modules {
		s := e.from[name]
		if !slices.Contains([]string{nestingPlugin, prefixPlugin, importPlugin, "postcss-nesting"}, module) || len(s.Stmts) != 1 {
			continue
		}
		isUsed, wasUsed := false, false
		for at, used := range e.layout.Names {
			if used != name || at >= s.Start && at < s.End {
				continue
			}
			if slices.ContainsFunc(e.edits, func(edit textEdit) bool { return edit.isCut && at >= edit.start && at < edit.end }) {
				wasUsed = true
			} else {
				isUsed = true
			}
		}
		if isUsed || !wasUsed && module != nestingPlugin {
			continue
		}
		end := s.End
		for end < len(e.src) && (e.src[end] == ' ' || e.src[end] == '\t' || e.src[end] == '\r') {
			end++
		}
		if end < len(e.src) && e.src[end] == '\n' {
			end++
		}
		e.add(textEdit{start: s.Start, end: end})
	}
}

func (e *postCSSEditor) apply() string {
	slices.SortFunc(e.edits, func(a, b textEdit) int { return cmp.Or(b.start-a.start, b.end-a.end) })
	src, last := e.src, len(e.src)
	for _, edit := range e.edits {
		if edit.end > last {
			continue // in something that is gone
		}
		if edit.isCut {
			src = cut(src, edit.start, edit.end)
		} else {
			src = src[:edit.start] + edit.text + src[edit.end:]
		}
		last = edit.start
	}
	return src
}

// isInComment reports whether a place is after // or * in its line.
func isInComment(text string, at int) bool {
	line := text[strings.LastIndexByte(text[:at], '\n')+1 : at]
	return strings.Contains(line, "//") || strings.HasPrefix(strings.TrimSpace(line), "*") || strings.Contains(line, "/*")
}
