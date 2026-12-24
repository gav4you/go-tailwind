package tailwind4

import (
	"fmt"
	"runtime"
)

// Error is a mistake in the stylesheet, worded as Tailwind words it.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

// thrown is what a panic carries when it stands for JavaScript's throw.
type thrown struct{ err error }

// throw ends the compilation the way `throw new Error(…)` does: the exported
// functions return the error.
func throw(format string, args ...any) {
	panic(thrown{&Error{fmt.Sprintf(format, args...)}})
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
