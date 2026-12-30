package tailwind4

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// Error is a mistake in a stylesheet, worded as Tailwind words it.
type Error struct {
	Message string
	Place   *Place // nil when it is not known
	// Err is the reason when a file that the stylesheet names can't be used, or can't
	// be found. Place is that of the name then.
	Err error
	// NotFound is set when there is no file for a name in the stylesheet.
	NotFound bool

	inDeclaration bool // the parser can go on after it
}

func isNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.NotFound
}

func (e *Error) Unwrap() error { return e.Err }

// Error starts with the place of the mistake: "app.css:3:5: Missing opening (".
// If that is in another file, Err says where.
func (e *Error) Error() string {
	_, isLost := e.Err.(*jsmodule.Tried)
	if e.Place == nil || e.Err != nil && !isLost {
		return e.Message
	}
	line, column := e.Place.Position()
	return fmt.Sprintf("%s:%d:%d: %s", e.Place.File.Path, line, column, e.Message)
}

// thrown is what a panic carries when it stands for JavaScript's throw.
type thrown struct {
	err       error
	catchable bool // see throwToPlugin
}

// throw ends the compilation the way `throw new Error(…)` does: the exported
// functions return the error.
func throw(format string, args ...any) {
	panic(thrown{err: &Error{Message: fmt.Sprintf(format, args...)}})
}

// throwToPlugin is throw in a function for plugins, for what Tailwind throws there too: a
// plugin can catch that.
func throwToPlugin(format string, args ...any) {
	panic(thrown{&Error{Message: fmt.Sprintf(format, args...)}, true})
}

// locate gives a mistake that ends the function which defers it a place, unless
// it has one. Tailwind itself has a place only for mistakes in the syntax.
func locate(src *Place) {
	r := recover()
	if r == nil {
		return
	}
	t, ok := r.(thrown)
	if !ok {
		panic(r)
	}
	e, ok := t.err.(*Error)
	if !ok {
		e = &Error{Message: t.err.Error(), Err: t.err}
	}
	if e.Place == nil {
		e.Place = src.ofUser()
	}
	panic(thrown{err: e})
}

// mistakes are those in single rules of a stylesheet, such as an `@apply` of an unknown class.
// Tailwind stops at the first one. What the stylesheet defines is known by then, so an editor can
// go on with that rule as it is written. With a nil one the first mistake ends the compilation.
type mistakes struct {
	first  error
	budget *budget // once it is spent, there is no going on
}

// note has a compilation go on after the function that defers it has thrown. A visit of a walk then
// leaves the node as it is. It is to be deferred before locate, so that it runs after it.
func (m *mistakes) note() {
	if m == nil {
		return
	}
	r := recover()
	if r == nil {
		return
	}
	t, ok := r.(thrown)
	if !ok || m.budget.isSpent() {
		panic(r)
	}
	if m.first == nil {
		m.first = t.err
	}
}

// end is to be deferred by what goes on after mistakes. If that has to stop all the same, it is the
// first one that people get to know, as when nothing had gone on.
func (m *mistakes) end() {
	if m.first == nil {
		return
	}
	if r := recover(); r != nil {
		if _, ok := r.(thrown); ok {
			r = thrown{err: m.first}
		}
		panic(r)
	}
}

// try calls a function that can throw, and says whether it did not.
func (m *mistakes) try(f func()) (ok bool) {
	defer m.note()
	f()
	return true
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
