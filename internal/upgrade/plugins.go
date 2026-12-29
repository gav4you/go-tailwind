package upgrade

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// Plugin is an entry in the `plugins` of a config.
type Plugin struct {
	// Name is what `require()` or an import has, such as "@tailwindcss/forms". It is "" for
	// a plugin that is written in the config itself.
	Name    string
	Options []Option
	// IsOther says that it can't be written in a stylesheet: a function in the config, or one
	// with options that aren't plain values.
	IsOther bool
	// IsCalled says that the config calls what the module has, as in `require("x")({ a: 1 })`.
	IsCalled bool
	// IsText says that it is only a text, such as the name of a plugin for Prettier, which
	// Tailwind 3 passed over.
	IsText bool
}

// Option is an option of a plugin.
type Option struct {
	Name  string
	Value any // a string, a Word, a float64, a bool, jsread.Null or a list of those
}

// Word is the value of an option that is written without quotes.
type Word string

// ConfigSource is what the text of a config says about it.
type ConfigSource struct {
	Plugins []Plugin
	// IsPlain says that the config is one object, and its plugins one list in it.
	IsPlain bool
}

// ReadSource is findStaticPlugins: it finds the plugins in the text of a config.
func ReadSource(file, src string) (c ConfigSource) {
	f, err := jsread.Parse(file, src)
	if err != nil {
		return c
	}
	modules := map[string]string{}
	values := map[string]jsread.Node{}
	var config jsread.Node
	for _, stmt := range f.Body {
		switch s := stmt.(type) {
		case *jsread.Import:
			for _, name := range append([]string{s.Default, s.Namespace}, defaultNames(s)...) {
				if name != "" {
					modules[name] = s.From
				}
			}
		case *jsread.VarDecl:
			if s.Target.Kind == jsread.NamePattern {
				if name := required(s.Init); name != "" {
					modules[s.Target.Name] = name
				} else {
					values[s.Target.Name] = s.Init
				}
			}
		case *jsread.ExportDefault:
			config = s.X
		case *jsread.ExprStmt:
			if a, ok := s.X.(*jsread.Assign); ok && a.Op == "=" {
				if m, ok := a.Target.(*jsread.Member); ok && m.Name == "exports" {
					if x, ok := m.X.(*jsread.Ident); ok && x.Name == "module" {
						config = a.Value
					}
				}
			}
		}
	}
	resolve := func(n jsread.Node) jsread.Node {
		for range 10 {
			id, ok := n.(*jsread.Ident)
			if !ok || values[id.Name] == nil {
				break
			}
			n = values[id.Name]
		}
		return n
	}
	if config == nil { // `export const plugins = […]`
		config = namedExports(f)
	}
	object, ok := resolve(config).(*jsread.Object)
	if !ok {
		return c
	}
	c.IsPlain = !slices.ContainsFunc(object.Props, func(p jsread.Prop) bool { return p.Spread })
	for _, p := range object.Props {
		if p.Name != "plugins" {
			continue
		}
		list, ok := resolve(p.Value).(*jsread.Array)
		if !ok {
			c.IsPlain = false
			return c
		}
		for _, entry := range list.Elems {
			if entry != nil {
				c.Plugins = append(c.Plugins, readPlugin(entry, modules))
			}
		}
	}
	return c
}

// namedExports returns the variables of a file as an object.
func namedExports(f *jsread.File) jsread.Node {
	o := &jsread.Object{}
	for _, stmt := range f.Body {
		if d, ok := stmt.(*jsread.VarDecl); ok && d.Target.Kind == jsread.NamePattern {
			o.Props = append(o.Props, jsread.Prop{Name: d.Target.Name, Value: d.Init})
		}
	}
	return o
}

// WithoutPlugins returns the text of a config without some of its plugins, and without the
// settings that have their names. ok is false when none can be cut out.
func WithoutPlugins(file, src string, isGone func(i int, p Plugin) bool) (text string, ok bool) {
	f, layout, err := jsread.ParseLayout(file, src)
	if err != nil {
		return src, false
	}
	config := ReadSource(file, src)
	var gone []string
	for i, p := range config.Plugins {
		if p.Name != "" && isGone(i, p) {
			gone = append(gone, p.Name)
		}
	}
	var cuts []jsread.Range
	var visit func(n jsread.Node)
	visit = func(n jsread.Node) {
		o, isObject := n.(*jsread.Object)
		if !isObject {
			return
		}
		for _, p := range o.Props {
			r, known := layout.Exprs[p.Value]
			if known && slices.Contains(gone, p.Name) {
				cuts = append(cuts, jsread.Range{Start: r.Prop, End: r.End})
			}
			if list, isList := p.Value.(*jsread.Array); isList && p.Name == "plugins" && len(list.Elems) == len(config.Plugins) {
				for i, e := range list.Elems {
					if r, known := layout.Exprs[e]; known && isGone(i, config.Plugins[i]) {
						cuts = append(cuts, r)
						ok = true
					}
				}
			}
		}
	}
	hasDefault := false
	for _, stmt := range f.Body {
		switch s := stmt.(type) {
		case *jsread.VarDecl:
			visit(s.Init)
		case *jsread.ExportDefault:
			hasDefault = true
			visit(s.X)
		case *jsread.ExprStmt:
			if a, isAssign := s.X.(*jsread.Assign); isAssign {
				hasDefault = true
				visit(a.Value)
			}
		}
	}
	if !hasDefault {
		only := namedExports(f).(*jsread.Object)
		only.Props = slices.DeleteFunc(only.Props, func(p jsread.Prop) bool { return p.Name != "plugins" })
		visit(only)
	}
	slices.SortFunc(cuts, func(a, b jsread.Range) int { return b.Start - a.Start })
	for _, r := range cuts {
		src = cut(src, r.Start, r.End)
	}
	return src, ok
}

// cut takes an item out of a list, with the comma and the empty line that it leaves.
func cut(src string, start, end int) string {
	rest := strings.TrimLeft(src[end:], " \t")
	if after, has := strings.CutPrefix(rest, ","); has {
		rest = after
	} else if before := strings.TrimRight(src[:start], " \t\r\n"); strings.HasSuffix(before, ",") {
		start = len(before) - 1
	}
	line := strings.TrimRight(src[:start], " \t")
	if comment := strings.TrimLeft(rest, " \t"); strings.HasPrefix(comment, "//") && strings.HasSuffix(line, "\n") {
		rest = comment[max(strings.IndexByte(comment, '\n'), 0):] // it was about the item
	}
	if after := strings.TrimLeft(rest, " \t\r"); strings.HasSuffix(line, "\n") && strings.HasPrefix(after, "\n") {
		return line + after[1:]
	}
	return src[:start] + strings.TrimLeft(rest, " \t")
}

func defaultNames(s *jsread.Import) (names []string) {
	for _, n := range s.Names {
		if n.Name == "default" {
			names = append(names, n.Local)
		}
	}
	return names
}

// required returns the module of `require('x')`, or of `require('x').default`.
func required(n jsread.Node) string {
	if m, ok := n.(*jsread.Member); ok && m.Name == "default" {
		n = m.X
	}
	call, ok := n.(*jsread.Call)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	fn, ok := call.Fn.(*jsread.Ident)
	arg, isLiteral := call.Args[0].(*jsread.Literal)
	if !ok || fn.Name != "require" || !isLiteral {
		return ""
	}
	name, _ := arg.Value.(string)
	return name
}

func readPlugin(n jsread.Node, modules map[string]string) Plugin {
	module := func(n jsread.Node) string {
		if id, ok := n.(*jsread.Ident); ok {
			return modules[id.Name]
		}
		return required(n)
	}
	if name := module(n); name != "" {
		return Plugin{Name: name}
	}
	if text, ok := literal(n); ok {
		_, isText := text.(string)
		return Plugin{IsText: isText, IsOther: !isText}
	}
	call, ok := n.(*jsread.Call)
	if !ok {
		return Plugin{IsOther: true}
	}
	p := Plugin{Name: module(call.Fn), IsCalled: true}
	if p.Name == "" || len(call.Args) > 1 {
		return Plugin{Name: p.Name, IsOther: true}
	}
	if len(call.Args) == 0 {
		return p
	}
	options, ok := call.Args[0].(*jsread.Object)
	if !ok {
		p.IsOther = true
		return p
	}
	for _, o := range options.Props {
		value, ok := literal(o.Value)
		if !ok || o.Spread || o.Computed != nil {
			p.IsOther = true
			return p
		}
		p.Options = append(p.Options, Option{o.Name, value})
	}
	return p
}

// literal returns the value of a literal or of a list of them.
func literal(n jsread.Node) (any, bool) {
	switch n := n.(type) {
	case *jsread.Literal:
		return n.Value, true
	case *jsread.Template:
		if len(n.Exprs) == 0 {
			return n.Strings[0], true
		}
	case *jsread.Unary:
		if x, ok := n.X.(*jsread.Literal); ok && n.Op == "-" {
			if x, ok := x.Value.(float64); ok {
				return -x, true
			}
		}
	case *jsread.Array:
		list := []any{}
		for _, e := range n.Elems {
			value, ok := literal(e)
			if _, isList := value.([]any); !ok || isList {
				return nil, false
			}
			list = append(list, value)
		}
		return list, true
	}
	return nil, false
}

// Rule writes the plugin as a rule in a stylesheet in dir. from is the folder of the config.
func (p *Plugin) Rule(dir, from, quote string) string {
	name := p.Name
	if strings.HasPrefix(name, ".") {
		name = Relative(dir, filepath.Join(from, filepath.FromSlash(name)))
	}
	b := "@plugin " + quoted(name, quote)
	if len(p.Options) == 0 {
		return b + ";"
	}
	b += " {\n"
	for _, o := range p.Options {
		values, isList := o.Value.([]any)
		if !isList {
			values = []any{o.Value}
		}
		var texts []string
		for _, value := range values {
			switch v := value.(type) {
			case string:
				texts = append(texts, quoted(v, quote))
			case Word:
				texts = append(texts, string(v))
			case float64:
				texts = append(texts, strconv.FormatFloat(v, 'f', -1, 64))
			case bool:
				texts = append(texts, strconv.FormatBool(v))
			default:
				texts = append(texts, "null")
			}
		}
		b += "  " + o.Name + ": " + strings.Join(texts, ", ") + ";\n"
	}
	return b + "}"
}

func quoted(text, quote string) string {
	return quote + strings.NewReplacer(`\`, `\\`, quote, `\`+quote).Replace(text) + quote
}

// Relative returns the path of a file from a folder as a stylesheet can have it.
func Relative(dir, file string) string {
	path, err := filepath.Rel(dir, file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, ".") {
		path = "./" + path
	}
	return path
}
