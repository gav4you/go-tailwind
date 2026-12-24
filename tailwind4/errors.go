package tailwind4

import (
	"fmt"
	"runtime"
)

// Error is a mistake in a stylesheet, worded as Tailwind words it.
type Error struct {
	Message string
	Place   *Place // nil when it is not known
}

// Error starts with the place of the mistake: "app.css:3:5: Missing opening (".
func (e *Error) Error() string {
	if e.Place == nil {
		return e.Message
	}
	line, column := e.Place.Position()
	return fmt.Sprintf("%s:%d:%d: %s", e.Place.File.Path, line, column, e.Message)
}

// thrown is what a panic carries when it stands for JavaScript's throw.
type thrown struct{ err error }

// throw ends the compilation the way `throw new Error(…)` does: the exported
// functions return the error.
func throw(format string, args ...any) {
	panic(thrown{&Error{Message: fmt.Sprintf(format, args...)}})
}

// locate gives a mistake that ends the function which defers it a place, unless
// it has one. Tailwind itself has a place only for mistakes in the syntax.
func locate(src *Place) {
	r := recover()
	if r == nil {
		return
	}
	if t, ok := r.(thrown); ok {
		if e, ok := t.err.(*Error); ok && e.Place == nil {
			for src != nil && src.File.imported != nil {
				src = src.File.imported
			}
			e.Place = src
		}
	}
	panic(r)
}

// catch turns a thrown error into a returned one. Any other panic is a bug and
// goes on.
func catch(err *error) {
	switch r := recover().(type) {
	case nil:
	case thrown:
		*err = r.err
	case runtime.Error:
		panic(r)
	case error: // of a function in a config or a plugin
		*err = r
	default:
		panic(r)
	}
}
