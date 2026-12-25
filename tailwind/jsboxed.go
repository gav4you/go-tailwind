package tailwind

import "github.com/gav4you/go4wind/internal/jsread"

// Object(5) makes an object of a value that is none, and new String("a") does too. Few configs
// need that, but lodash asks what is in Object(value).

// jsBoxed is what a jsHost has that is such an object.
type jsBoxed struct{ value any }

func boxed(v any) *jsHost {
	return &jsHost{name: "a " + classOf(v) + " object", node: jsBoxed{v}}
}

// inBox returns the value in such an object.
func inBox(v any) (value any, ok bool) {
	if h, isHost := v.(*jsHost); isHost {
		b, ok := h.node.(jsBoxed)
		return b.value, ok
	}
	return nil, false
}

// unboxed is the value in such an object, or v itself if it is none.
func unboxed(v any) any {
	if value, ok := inBox(v); ok {
		return value
	}
	return v
}

func (b jsBoxed) get(m *jsModule, at jsread.Stmt, name string) (any, bool) {
	return m.property(b.value, name, at), true
}

func (b jsBoxed) set(m *jsModule, at jsread.Stmt, _ string, _ any) {
	m.unsupported(at, "this assignment")
}

func (b jsBoxed) print(m *jsModule, at jsread.Stmt) string {
	return m.plainText(jsread.At(at.Offset()), b.value)
}
