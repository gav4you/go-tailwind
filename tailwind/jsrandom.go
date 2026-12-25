package tailwind

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// Some packages make a name out of the time or a random number when they are loaded.
// @iconify/utils does, which plugins for icons need:
//
//	const randomPrefix = "IconifyId" + Date.now().toString(16) + (Math.random() * 16777216 | 0).toString(16);
//
// Nobody can tell what Tailwind would write with that, so it needs the engine. But most
// plugins load such a package for something else. So a variable like this one has no value,
// and only code that reads it stops the build, except to write it on the console.

// declareRandom declares a variable whose first value depends on the time or a random
// number. It returns false for any other, and does nothing. bignumber.js has one of two
// functions in such a variable.
func (m *jsModule) declareRandom(s *jsScope, d *jsread.VarDecl) bool {
	if d.Target.Kind != jsread.NamePattern {
		return false
	}
	init := d.Init
	if c, ok := init.(*jsread.Cond); ok && isFunc(c.Then) && isFunc(c.Else) {
		init = c.Test
	}
	_, from := m.random(s, init)
	if from == nil {
		return false
	}
	var v *jsVar
	if d.Kind == "var" {
		v = s.find(d.Target.Name)
	} else {
		v = s.own(d.Target.Name)
	}
	*v = jsVar{constant: d.Kind == "const", random: true, get: func() any {
		if m.run.unseen == 0 {
			m.unsupported(from, describeNode(from))
		}
		return m.eval(s, d.Init)
	}}
	return true
}

func isFunc(n jsread.Node) bool {
	_, ok := n.(*jsread.Func)
	return ok
}

// consoleObject is console. Only the warnings and errors of a plugin are shown, such as
// that there is no icon with a name. The rest is thanks and advertisements mostly. So
// there a random number can be any, as in
//
//	console.log(`╰─ ${messages[Math.floor(Math.random() * messages.length)]}`)
var consoleObject = func() *jsHost {
	o := NewObj()
	for _, k := range []string{"debug", "dir", "group", "groupCollapsed", "groupEnd", "info", "log", "table", "time", "timeEnd"} {
		o.Set(k, &jsNative{name: k, call: func(*jsCall) any { return nil }})
	}
	for _, k := range []string{"error", "warn"} {
		o.Set(k, &jsNative{name: k, call: func(c *jsCall) any {
			if warn := c.m.run.warn; warn != nil {
				warn(consoleText(c.args))
			}
			return nil
		}})
	}
	return &jsHost{name: "console", props: o}
}()

// consoleText is what the console shows for values. For an error Node also has where in
// the code it is from, and for an object what is in it.
func consoleText(args []any) string {
	texts := make([]string, len(args))
	for i, a := range args {
		texts[i] = jsTypeof(a)
		switch a := a.(type) {
		case nil, jsread.Null, string, float64, bool:
			texts[i] = jsToString(a)
		case *Obj:
			if a.js != nil && a.js.isError {
				texts[i] = jsErrors[0]
				if message, _ := a.prop("message"); isText(message) && message != "" {
					texts[i] = message.(string)
				}
			}
		}
	}
	return strings.Join(texts, " ")
}

// forConsole works out what a config writes on the console.
func (m *jsModule) forConsole(s *jsScope, call *jsread.Call) (args []any) {
	for i, arg := range call.Args {
		func() {
			if s.onlyReads(arg) {
				m.run.unseen++
				defer func() { m.run.unseen-- }()
			}
			args = append(args, m.evalList(s, call, call.Args[i:i+1])...)
		}()
	}
	return args
}

// onlyReads reports whether expressions change nothing and call nothing that could keep
// a value.
func (s *jsScope) onlyReads(list ...jsread.Node) bool {
	for _, n := range list {
		ok := false
		switch x := n.(type) {
		case nil, *jsread.Ident, *jsread.Literal: // nil is what a list leaves out
			ok = true
		case *jsread.Template:
			ok = s.onlyReads(x.Exprs...)
		case *jsread.Array:
			ok = s.onlyReads(x.Elems...)
		case *jsread.Object:
			ok = !slices.ContainsFunc(x.Props, func(p jsread.Prop) bool {
				return p.Spread || p.Getter || p.Setter || p.Computed != nil || !s.onlyReads(p.Value)
			})
		case *jsread.Unary:
			ok = x.Op != "delete" && s.onlyReads(x.X)
		case *jsread.Binary:
			ok = s.onlyReads(x.L, x.R)
		case *jsread.Cond:
			ok = s.onlyReads(x.Test, x.Then, x.Else)
		case *jsread.Member:
			ok = s.onlyReads(x.X) && (x.Index == nil || s.onlyReads(x.Index))
		case *jsread.Call:
			ok = s.onlyGives(x.Fn) && s.onlyReads(x.Args...)
		}
		if !ok {
			return false
		}
	}
	return true
}

// onlyGives reports whether the name of a function is that of one of Math, Date.now() or
// one that colors a text.
func (s *jsScope) onlyGives(fn jsread.Node) bool {
	if name, ok := fn.(*jsread.Ident); ok {
		v := s.find(name.Name)
		return v != nil && slices.ContainsFunc(picocolors.keys(), func(k string) bool { return v.value == picocolors.values[k] })
	}
	f, isMember := fn.(*jsread.Member)
	if !isMember || f.Index != nil {
		return false
	}
	lib, isName := f.X.(*jsread.Ident)
	if !isName {
		return false
	}
	if v := s.find(lib.Name); v != nil {
		return v.value == any(picocolors)
	}
	return lib.Name == "Math" || lib.Name == "Date" && f.Name == "now"
}

// random finds what an expression without a value starts from, the first Date.now() or
// Math.random() in it. Nothing in it is worked out, so all the rest has to be literals,
// variables, operators and functions that can't fail and change nothing. Then typ is what it gives,
// "number" or "string". For any other expression it is "".
func (m *jsModule) random(s *jsScope, n jsread.Node) (typ string, from jsread.Node) {
	switch x := n.(type) {
	case *jsread.Literal:
		if typ := jsTypeof(x.Value); typ == "number" || typ == "string" {
			return typ, nil
		}
	case *jsread.Ident:
		if v := s.find(x.Name); v != nil && v.get == nil && !v.unready {
			if typ := jsTypeof(v.value); typ == "number" || typ == "string" {
				return typ, nil
			}
		}
	case *jsread.Template:
		for _, e := range x.Exprs {
			typ, f := m.random(s, e)
			if typ == "" {
				return "", nil
			}
			if from == nil {
				from = f
			}
		}
		return "string", from
	case *jsread.Unary:
		if typ, from = m.random(s, x.X); typ != "" && (x.Op == "-" || x.Op == "+" || x.Op == "~") {
			return "number", from
		}
	case *jsread.Binary:
		if !slices.Contains([]string{"+", "-", "*", "/", "%", "**", "|", "&", "^", "<<", ">>", ">>>"}, x.Op) {
			break
		}
		l, from := m.random(s, x.L)
		if l == "" {
			break
		}
		r, f := m.random(s, x.R)
		if r == "" {
			break
		}
		if from == nil {
			from = f
		}
		if x.Op == "+" && (l == "string" || r == "string") {
			return "string", from
		}
		return "number", from
	case *jsread.Call:
		f, ok := x.Fn.(*jsread.Member)
		if !ok || f.Index != nil {
			break
		}
		if lib, ok := f.X.(*jsread.Ident); ok {
			if _, made := m.run.made[lib.Name]; made || s.find(lib.Name) != nil {
				break // not JavaScript's own
			}
			switch lib.Name + "." + f.Name {
			case "Date.now", "Math.random":
				if len(x.Args) == 0 {
					return "number", x
				}
			case "Math.abs", "Math.ceil", "Math.floor", "Math.round", "Math.trunc":
				if len(x.Args) == 1 {
					if typ, from = m.random(s, x.Args[0]); typ != "" {
						return "number", from
					}
				}
			}
			break
		}
		typ, from := m.random(s, f.X)
		// A radix or a number of digits outside these is an error.
		least, most := 0.0, 100.0
		switch typ + "." + f.Name {
		case "number.toString":
			least, most = 2, 36
		case "number.toPrecision":
			least = 1
		case "number.toFixed", "string.slice", "string.substring", "string.substr":
		default:
			return "", nil
		}
		for _, a := range x.Args {
			if l, ok := a.(*jsread.Literal); !ok {
				return "", nil
			} else if n, ok := l.Value.(float64); !ok || n < least || n > most {
				return "", nil
			}
		}
		return "string", from
	}
	return "", nil
}
