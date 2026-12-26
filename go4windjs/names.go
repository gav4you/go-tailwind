package go4windjs

// The text of a function, for one that needs nothing but its arguments.

import (
	"reflect"
	"slices"

	"github.com/gav4you/go4wind/internal/jsread"
)

// parseFunction parses the text of a function. A method becomes a function. f is nil if go4wind
// can't read it, else it has the text from the byte at on.
func parseFunction(name, text string) (as string, f *jsread.File, at int) {
	for _, as = range []string{text, "function " + text} {
		if f, err := jsread.Parse(name, "("+as+")"); err == nil {
			return as, f, 1
		}
	}
	return "", nil, 0
}

// ownNames are those that each file and function has. The others are properties of the global object.
var ownNames = []string{"__dirname", "__filename", "arguments", "exports", "module", "require"}

// lacksNames reports whether code uses a name that the new config doesn't have, besides more.
func (g *migration) lacksNames(f *jsread.File, more []string) (lacks bool) {
	global := g.e.vm.GlobalObject()
	eachNode(f, func(x any, known []*jsread.Scope) {
		n, ok := x.(jsread.Ident)
		if !ok || lacks || slices.Contains(ownNames, n.Name) || slices.Contains(more, n.Name) || global.Get(n.Name) != nil {
			return
		}
		lacks = !slices.ContainsFunc(known, func(s *jsread.Scope) bool { return s.Find(n.Name) >= 0 }) &&
			!slices.ContainsFunc(g.stmts, func(st *statement) bool { return !st.removed && slices.Contains(st.names, n.Name) })
	})
	return lacks
}

// eachNode calls visit with each struct in a tree of the parser, and the names that code there can
// use besides the global ones.
func eachNode(tree any, visit func(x any, known []*jsread.Scope)) {
	seen := map[uintptr]bool{} // the call of super() is there twice
	var walk func(v reflect.Value, known []*jsread.Scope)
	walk = func(v reflect.Value, known []*jsread.Scope) {
		switch v.Kind() {
		case reflect.Interface:
			walk(v.Elem(), known)
		case reflect.Pointer:
			if !v.IsNil() && !seen[v.Pointer()] {
				seen[v.Pointer()] = true
				walk(v.Elem(), known)
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i), known)
			}
		case reflect.Struct:
			var parts []reflect.Value
			known = slices.Clip(known)
			for i := range v.NumField() {
				if !v.Type().Field(i).IsExported() {
					continue
				}
				if s, ok := v.Field(i).Interface().(*jsread.Scope); !ok {
					parts = append(parts, v.Field(i))
				} else if s != nil {
					known = append(known, s)
				}
			}
			visit(v.Interface(), known)
			for _, part := range parts {
				walk(part, known)
			}
		}
	}
	walk(reflect.ValueOf(tree), nil)
}
