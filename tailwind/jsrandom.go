package tailwind

import (
	"slices"

	"github.com/gav4you/go4wind/internal/jsread"
)

// Some packages make a name out of the time or a random number when they are loaded.
// @iconify/utils does, which plugins for icons need:
//
//	const randomPrefix = "IconifyId" + Date.now().toString(16) + (Math.random() * 16777216 | 0).toString(16);
//
// Nobody can tell what Tailwind would write with that, so it needs the engine. But most
// plugins load such a package for something else. So a variable like this one has no value,
// and only code that reads it stops the build.

// declareRandom declares a variable whose first value depends on the time or a random
// number. It returns false for any other, and does nothing.
func (m *jsModule) declareRandom(s *jsScope, d *jsread.VarDecl) bool {
	if d.Target.Kind != jsread.NamePattern {
		return false
	}
	_, from := m.random(s, d.Init)
	if from == nil {
		return false
	}
	if d.Kind == "var" {
		s = s.fn
	}
	s.vars.set(d.Target.Name, &jsVar{constant: d.Kind == "const", get: func() any {
		m.unsupported(from, describeNode(from))
		return nil
	}})
	return true
}

// random finds what an expression without a value starts from, the first Date.now() or
// Math.random() in it. Nothing in it is worked out, so all the rest has to be literals,
// operators and functions that can't fail and change nothing. Then typ is what it gives,
// "number" or "string". For any other expression it is "".
func (m *jsModule) random(s *jsScope, n jsread.Node) (typ string, from jsread.Node) {
	switch x := n.(type) {
	case *jsread.Literal:
		if typ := jsTypeof(x.Value); typ == "number" || typ == "string" {
			return typ, nil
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
