package tailwind

// The stack of an error. Plugins look at it to find out which file calls them, with
// the function that V8, the engine of Node, lets them put into
// Error.prepareStackTrace.

import (
	"path/filepath"
	"slices"
	"strconv"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

const prepareStack = "prepareStackTrace"

// newError is what Error(message) makes, with new or without.
func newError(c *jsCall) any {
	if len(c.args) > 1 {
		c.m.unsupported(c.at, c.name+"() with options")
	}
	message := ""
	if c.arg(0) != nil {
		message = c.str(0)
	}
	m, at := c.m, c.at
	e := &jsHost{name: jsErrorName, props: NewObj("message", message), names: errorNames}
	if set := m.run.prepareStack; set != nil {
		if prepare, ok := (*set).(*jsFunc); ok {
			calls, stack := m.callSites(slices.Clone(m.run.calls)), any(nil)
			e.props.Set("stack", &jsGetter{of: func() any {
				if calls != nil {
					stack = m.call(at, prepare, []any{e, calls})
					calls = nil
				}
				return stack
			}})
		}
	}
	return e
}

// callSites is the list of the calls that run, the innermost first.
func (m *jsModule) callSites(calls []*jsModule) *jsHost {
	known := NewObj()
	for i := len(calls) - 1; i >= 0 && calls[i] != nil; i-- {
		file := filepath.FromSlash(calls[i].path)
		if calls[i].isES {
			file = jsmodule.FileURL(calls[i].path)
		}
		known.Set(strconv.Itoa(len(known.names)), &jsHost{name: "a call site", props: NewObj(
			"getFileName", &jsNative{name: "getFileName", partly: true, call: func(*jsCall) any { return file }},
		)})
	}
	return &jsHost{name: "the calls in a stack", props: known, methods: func(name string) func(*jsCall) any {
		if name != "slice" {
			return nil
		}
		return func(c *jsCall) any {
			n, ok := c.arg(0).(float64)
			if !ok || len(c.args) > 1 || n < 0 || n > float64(len(known.names)) {
				c.m.unsupported(c.at, "this part of a stack")
			}
			return m.callSites(calls[:len(calls)-int(n)])
		}
	}}
}
