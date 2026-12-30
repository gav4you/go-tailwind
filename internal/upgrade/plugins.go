package upgrade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of utils/extract-static-plugins.ts: which plugins a config has, from its text.

// imported is what a name in a config stands for: what a module exports under a name. That is
// empty for its default, and "*" for all of it.
type imported struct{ module, export string }

// staticPlugins returns the plugins that a config names in a way that `@plugin` can take over:
// those of modules, with options that are nothing but values. ok is false if there is another
// one, or if the text doesn't show what the plugins are.
//
// The tool takes a config for one without plugins if it can't find them, and then they are
// lost: `const config = {…}; export default config` is enough for that.
func staticPlugins(name, text string) (plugins []plugin, ok bool) {
	file, err := jsread.Parse(name, text)
	if err != nil {
		return nil, false
	}
	f := configFile{file.Body, importsOf(file)}
	config, ok := f.exported().(*jsread.Object)
	if !ok {
		return nil, false
	}
	for _, prop := range config.Props {
		if prop.Spread || prop.Computed != nil && !prop.Number {
			return nil, false // it can have plugins
		}
		if prop.Name != "plugins" {
			continue
		}
		list, ok := f.value(prop.Value).(*jsread.Array)
		if !ok {
			return nil, false
		}
		plugins = nil
		for _, x := range list.Elems {
			p, ok := f.plugin(x)
			if !ok {
				return nil, false
			}
			plugins = append(plugins, p)
		}
	}
	return plugins, true
}

// configFile is a config in JavaScript.
type configFile struct {
	body    []jsread.Stmt
	imports map[string]imported
}

// exported returns what the file exports as the config, or nil.
func (f configFile) exported() (config jsread.Node) {
	for _, stmt := range f.body {
		switch stmt := stmt.(type) {
		case *jsread.ExportDefault:
			config = f.value(stmt.X)
		case *jsread.ExprStmt:
			assign, ok := stmt.X.(*jsread.Assign)
			if !ok || assign.Op != "=" {
				continue
			}
			if target, ok := assign.Target.(*jsread.Member); ok && target.Index == nil && target.Name == "exports" {
				if x, ok := target.X.(*jsread.Ident); ok && x.Name == "module" {
					config = f.value(assign.Value)
				}
			}
		}
	}
	return config
}

// value returns x, or if that is the name of a constant, its value.
func (f configFile) value(x jsread.Node) jsread.Node {
	name, ok := x.(*jsread.Ident)
	if !ok {
		return x
	}
	for _, stmt := range f.body {
		if d, ok := stmt.(*jsread.VarDecl); ok && d.Kind == "const" && d.Target.Kind == jsread.NamePattern && d.Target.Name == name.Name && d.Init != nil {
			if _, ok := d.Init.(*jsread.Ident); !ok && !f.changes(name.Name) {
				return d.Init
			}
		}
	}
	return x
}

// changes reports whether something at the top level of the file can change what a constant
// has in it: `config.plugins.push(…)`.
func (f configFile) changes(name string) bool {
	return slices.ContainsFunc(f.body, func(stmt jsread.Stmt) bool {
		switch stmt := stmt.(type) {
		case *jsread.Import, *jsread.VarDecl, *jsread.FuncDecl, *jsread.ExportDefault, *jsread.ExportNames:
			return false
		case *jsread.ExprStmt:
			if _, ok := stmt.X.(*jsread.Literal); ok {
				return false // "use strict"
			}
			assign, ok := stmt.X.(*jsread.Assign)
			return !ok || startsWith(assign.Target, name)
		}
		return true
	})
}

// startsWith reports whether x is a property of a variable, or one of such a property.
func startsWith(x jsread.Node, name string) bool {
	for {
		switch member := x.(type) {
		case *jsread.Member:
			x = member.X
		case *jsread.Ident:
			return member.Name == name
		default:
			return false
		}
	}
}

// plugin reads one entry of the list.
func (f configFile) plugin(x jsread.Node) (p plugin, ok bool) {
	if text, ok := x.(*jsread.Literal); ok {
		p.path, ok = text.Value.(string)
		return p, ok
	}
	if p.path, ok = f.module(x, false); ok {
		return p, true
	}
	call, isCall := x.(*jsread.Call)
	if !isCall || call.Optional {
		return p, false
	}
	if p.path, ok = f.module(call.Fn, true); !ok || len(call.Args) > 1 {
		return p, false
	}
	if len(call.Args) == 0 {
		return p, true
	}
	options, ok := call.Args[0].(*jsread.Object)
	if !ok {
		return p, false
	}
	for _, prop := range options.Props {
		value, ok := valueOf(prop.Value, true)
		if !ok || prop.Spread || prop.Computed != nil || prop.Getter || prop.Setter || prop.Proto {
			return p, false
		}
		p.options = append(p.options, option{prop.Name, value})
	}
	return p, true
}

// module returns the module that x is the default export of: `require("x")` or a name. A name
// for all that the module exports is only the plugin itself if it gets called.
func (f configFile) module(x jsread.Node, called bool) (string, bool) {
	switch x := x.(type) {
	case *jsread.Ident:
		from, ok := f.imports[x.Name]
		return from.module, ok && (from.export == "" || from.export == "default" || from.export == "*" && called)
	case *jsread.Member:
		if x.Name == "default" && x.Index == nil && !x.Optional {
			return required(x.X)
		}
	}
	return required(x)
}

// required returns the "x" of `require("x")`.
func required(x jsread.Node) (string, bool) {
	call, ok := x.(*jsread.Call)
	if !ok || call.Optional || len(call.Args) != 1 {
		return "", false
	}
	if fn, ok := call.Fn.(*jsread.Ident); !ok || fn.Name != "require" {
		return "", false
	}
	text, ok := call.Args[0].(*jsread.Literal)
	if !ok {
		return "", false
	}
	name, ok := text.Value.(string)
	return name, ok
}

// valueOf returns the value of an option that can be written in CSS.
func valueOf(x jsread.Node, lists bool) (value any, ok bool) {
	switch x := x.(type) {
	case *jsread.Literal:
		switch v := x.Value.(type) {
		case jsread.Null:
			return tailwind.Null{}, true
		case string, float64, bool:
			return v, true
		}
	case *jsread.Unary:
		if n, ok := x.X.(*jsread.Literal); ok && x.Op == "-" {
			if n, ok := n.Value.(float64); ok {
				return -n, true
			}
		}
	case *jsread.Template:
		return strings.Join(x.Strings, ""), len(x.Exprs) == 0
	case *jsread.Array:
		values := make([]any, len(x.Elems))
		for i, elem := range x.Elems {
			if values[i], ok = valueOf(elem, false); !ok {
				return nil, false
			}
		}
		return values, lists && len(values) > 0
	}
	return nil, false
}

// importsOf returns the names in a file that come from modules, in `import` as well as in
// `const x = require("x")`. Port of extractStaticImportMap.
func importsOf(file *jsread.File) map[string]imported {
	names := map[string]imported{}
	for _, stmt := range file.Body {
		switch stmt := stmt.(type) {
		case *jsread.Import:
			if stmt.Default != "" {
				names[stmt.Default] = imported{module: stmt.From}
			}
			if stmt.Namespace != "" {
				names[stmt.Namespace] = imported{stmt.From, "*"}
			}
			for _, name := range stmt.Names {
				names[name.Local] = imported{stmt.From, name.Name}
			}
		case *jsread.VarDecl:
			from, ok := required(stmt.Init)
			if !ok {
				continue
			}
			switch target := stmt.Target; target.Kind {
			case jsread.NamePattern:
				names[target.Name] = imported{module: from}
			case jsread.ObjectPattern:
				for _, prop := range target.Props {
					if prop.Target.Kind == jsread.NamePattern && prop.Computed == nil {
						names[prop.Target.Name] = imported{from, prop.Name}
					}
				}
				if target.Rest != nil {
					names[target.Rest.Name] = imported{from, "*"}
				}
			}
		}
	}
	return names
}
