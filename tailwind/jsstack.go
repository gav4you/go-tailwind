package tailwind

// Errors. Plugins look at the stack of one to find out which file calls them, with
// the function that V8, the engine of Node, lets them put into
// Error.prepareStackTrace.

import (
	"path/filepath"
	"slices"
	"strconv"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

const prepareStack = "prepareStackTrace"

// jsErrorName is the name of the jsHost that is an error which Node has and this reader
// does not know in full: what a try statement catches of a mistake in the config.
const jsErrorName = "the error"

// jsErrors are JavaScript's classes for errors.
var jsErrors = []string{"Error", "EvalError", "RangeError", "ReferenceError", "SyntaxError", "TypeError", "URIError"}

// errorPrototype is the property prototype of one of these classes.
func (m *jsModule) errorPrototype(class string) *Obj {
	r := m.run
	if p := r.errors[class]; p != nil {
		return p
	}
	if r.errors == nil {
		r.errors = map[string]*Obj{}
	}
	p := NewObj()
	r.errors[class] = p
	f, _ := m.global(&jsread.Ident{Name: class})
	p.put("constructor", f, hidden)
	p.put("name", class, hidden)
	p.put("message", "", hidden)
	if class != jsErrors[0] {
		p.js.proto = m.errorPrototype(jsErrors[0])
		return p
	}
	p.put("toString", m.method(f, p, "toString", func(c *jsCall) any {
		if !isAnyObject(c.this) {
			c.m.fail(c.at, "toString() needs an error")
		}
		text := func(name, without string) string {
			if v := c.m.property(c.this, name, c.at); v != nil {
				return c.m.str(c.at, v)
			}
			return without
		}
		name, message := text("name", class), text("message", "")
		if name != "" && message != "" {
			name += ": "
		}
		return name + message
	}, isAny), hidden)
	return p
}

// newError is what Error(message) makes, with new or without.
func newError(c *jsCall) any {
	e := ownObj()
	e.js = &jsShape{proto: c.m.errorPrototype(c.name), from: jsPlace{c.m, c.at}}
	return c.m.newError(c.at, e, c.args)
}

// newError makes an error of the object e.
func (m *jsModule) newError(at jsread.Node, e *Obj, args []any) *Obj {
	e.light().isError = true
	m.captureStack(at, e)
	c := &jsCall{m: m, at: at, args: args}
	if c.arg(0) != nil {
		e.put("message", c.str(0), hidden)
	}
	if options, ok := c.arg(1).(*Obj); ok {
		if cause, ok := m.run.find(options, "cause"); ok {
			e.put("cause", m.run.read(options, cause), hidden)
		}
	} else if isAnyObject(c.arg(1)) {
		m.unsupported(at, "an error with these options")
	}
	return e
}

// captureStack gives an object a stack, as Error.captureStackTrace() does.
func (m *jsModule) captureStack(at jsread.Node, e *Obj) {
	stack := &jsGetter{m: m, at: at, no: "the stack of an error"}
	if set := m.run.prepareStack; set != nil {
		if prepare, ok := (*set).(*jsFunc); ok {
			calls, value := m.callSites(slices.Clone(m.run.calls)), any(nil)
			stack = &jsGetter{of: func() any {
				if calls != nil {
					value = m.call(at, prepare, []any{e, calls})
					calls = nil
				}
				return value
			}}
		}
	}
	e.put("stack", stack, hidden)
}

// thrownText is what an error for the user says about a value that the config throws.
func (m *jsModule) thrownText(at jsread.Node, v any) string {
	e, ok := v.(*Obj)
	if ok && m.inheritsFrom(at, e, m.errorPrototype(jsErrors[0])) {
		if v = m.property(e, "message", at); isText(v) {
			return v.(string)
		}
	}
	if isAnyObject(v) {
		return "the config throws " + describeNode(at)
	}
	return m.str(at, v)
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
