// Package nodejs runs the configs and plugins of a project that are programs in Node, for
// people who have that. go4wind itself reads the configs that hold data and short functions.
//
// JavaScript has only the values and functions of the project. All that Tailwind does with
// them is in Go: package tailwind and tailwind4 call the functions over a [Link].
package nodejs

import (
	_ "embed"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"weak"

	"github.com/gav4you/go4wind/internal/jscompile"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Script is link.cjs, the other side of a Link.
//
//go:embed link.cjs
var Script string

// Message is what one side tells the other. After each, it waits for the one that comes back.
type Message struct {
	// Call has the number of a function of the other side to call, with Args. Like says
	// what the default value for a call of theme() or config() is, if it is an object.
	Call *int   `json:"call,omitempty"`
	Args []any  `json:"args,omitempty"`
	Like string `json:"like,omitempty"`
	// Spread says that the result can be anything that has values, such as a Set.
	Spread bool `json:"spread,omitempty"`
	// Drop has the numbers of objects in JavaScript that Go doesn't need any more.
	Drop []int `json:"drop,omitempty"`

	// Value is the result of a call. Own says that it is the default value that the
	// other side has.
	Value any      `json:"value,omitempty"`
	Own   bool     `json:"own,omitempty"`
	Error *problem `json:"error,omitempty"`
	// Containers are the rules that a variant got and may have changed.
	Containers []container `json:"containers,omitempty"`

	// Load is a file to run, and Kind is "plugin" or "config" for Tailwind 4. Files are those
	// that Node has read for it, and Missing says that a package is not installed.
	Load    string   `json:"load,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Files   []string `json:"files,omitempty"`
	Missing bool     `json:"missing,omitempty"`
	// MissesImports says that this Node can't tell which files were imported.
	MissesImports bool `json:"missesImports,omitempty"`
	// Variables are environment variables that the project's code has asked for.
	Variables []string `json:"variables,omitempty"`

	// PostCSS asks for what the plugins around Tailwind make of a stylesheet. That is Tree, and
	// its nodes come from the Inputs. Needs has the files that it depends on. Tailwind asks for
	// what Tailwind makes of a Tree, before the answer comes.
	PostCSS  *Around  `json:"postcss,omitempty"`
	Tailwind bool     `json:"tailwind,omitempty"`
	Tree     *cssNode `json:"tree,omitempty"`
	Inputs   []Input  `json:"inputs,omitempty"`
	Needs    []string `json:"needs,omitempty"`

	// Find and Compile (a file) are questions of load.cjs. The answers are the File, and its
	// Code. Node is set if the loader lets Node run the file first, ES if it is an ES module
	// for Node, and SaysES if Node knows that a compiler made it of one.
	Find    *Find           `json:"find,omitempty"`
	Compile string          `json:"compile,omitempty"`
	File    string          `json:"file,omitempty"`
	Node    bool            `json:"node,omitempty"`
	ES      bool            `json:"es,omitempty"`
	SaysES  bool            `json:"saysES,omitempty"`
	Code    *jscompile.Code `json:"code,omitempty"`
}

type container struct {
	Node int `json:"node"` // the number of the node in Go
	CSS  any `json:"css"`
}

// problem is an error in JavaScript, and where.
type problem struct {
	Reason string `json:"reason"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
}

func (p *problem) err() error {
	if p.File == "" {
		return &tailwind.BuildError{Msg: p.Reason}
	}
	return &jsread.Error{File: jsmodule.RelPath(p.File), Line: p.Line, Col: p.Column, Msg: p.Reason}
}

// Link is the link to one part of JavaScript, such as a config with all that it imports.
// Only one build at a time can use what comes from it.
//
// In a Message, and wherever the type of something is any here, a value is as in JSON, but
// what JSON does not have is an object with one key that says what it is:
//
//	{"o": [key, value, ...]}       an object, whose order counts
//	{"u": 1}, {"n": "NaN"}         undefined, and a number
//	{"r": [source, flags]}         a regular expression
//	{"f": number, "o": [...]}      a function in JavaScript, with some of its properties
//	{"g": number, "o": [...]}      a function in Go
//	{"held": number}               an object in JavaScript that Go never looks into
//	{"css": {...}}                 a node of PostCSS, with the number of "node" if it is in Go
type Link struct {
	exchange  func(Message) (Message, error)
	v4        bool
	functions []goFunction // by number
	nodes     []*tailwind.Node
	asking    bool // see origin
	answer    any
	plugins   map[*tailwind.PluginDef]any // as they are in JavaScript
	held      held
}

// held are the objects in JavaScript that Go only passes on. Each is an empty object here.
type held struct {
	sync.Mutex
	numbers map[weak.Pointer[tailwind.Obj]]int
	dropped []int // those that are gone here since the last message
}

func (h *held) add(number int) *tailwind.Obj {
	o := tailwind.NewObj()
	h.Lock()
	defer h.Unlock()
	if h.numbers == nil {
		h.numbers = map[weak.Pointer[tailwind.Obj]]int{}
	}
	key := weak.Make(o)
	h.numbers[key] = number
	runtime.AddCleanup(o, func(key weak.Pointer[tailwind.Obj]) {
		h.Lock()
		defer h.Unlock()
		h.dropped = append(h.dropped, h.numbers[key])
		delete(h.numbers, key)
	}, key)
	return o
}

func (h *held) number(o *tailwind.Obj) (number int, ok bool) {
	if o.Len() > 0 {
		return 0, false
	}
	h.Lock()
	defer h.Unlock()
	number, ok = h.numbers[weak.Make(o)]
	return number, ok
}

func (h *held) drop() (numbers []int) {
	h.Lock()
	defer h.Unlock()
	numbers, h.dropped = h.dropped, nil
	return numbers
}

type goFunction struct {
	value any // what it is in package tailwind
	call  func(Message) (value any, own bool)
}

// NewLink returns a link that sends messages with exchange, which returns the next one from the
// other side.
func NewLink(v4 bool, exchange func(Message) (Message, error)) *Link {
	return &Link{v4: v4, exchange: exchange}
}

func fail(format string, args ...any) {
	panic(&tailwind.BuildError{Msg: fmt.Sprintf(format, args...)})
}

func (l *Link) send(m Message) Message {
	next, err := l.exchange(m)
	for err == nil {
		jsmodule.AskFor(next.Variables...)
		answer, ok := l.asked(next)
		if !ok {
			return next
		}
		next, err = l.exchange(answer)
	}
	panic(err)
}

// call calls a function in JavaScript.
func (l *Link) call(number int, args ...any) Message {
	if args == nil {
		args = []any{}
	}
	return l.exchangeCalls(Message{Call: &number, Args: args, Drop: l.held.drop()})
}

func (l *Link) exchangeCalls(m Message) Message {
	next := l.send(m)
	for next.Call != nil {
		next = l.send(l.Run(next))
	}
	if next.Error != nil {
		panic(next.Error.err())
	}
	return next
}

// Run does what a message from JavaScript asks for: it calls a function in Go.
func (l *Link) Run(m Message) (result Message) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case *tailwind.BuildError:
			result = Message{Error: &problem{Reason: r.Msg}}
		case *jsread.Error:
			result = Message{Error: &problem{r.Msg, r.File, r.Line, r.Col}}
		default:
			panic(r)
		}
	}()
	if *m.Call < 0 || *m.Call >= len(l.functions) {
		fail("go4wind has no function %d", *m.Call)
	}
	value, own := l.functions[*m.Call].call(m)
	if own {
		return Message{Own: true}
	}
	return Message{Value: value}
}

// ---- From JavaScript ----

var undefined = map[string]any{"u": 1}

// part returns what is behind a key of a value.
func part(v any, key string) any {
	o, _ := v.(map[string]any)
	return o[key]
}

// function returns the number of a function in JavaScript.
func function(v any) (number int, ok bool) {
	n, ok := part(v, "f").(float64)
	return int(n), ok
}

// properties goes through those of an object or a function.
func properties(v any) func(yield func(string, any) bool) {
	return func(yield func(string, any) bool) {
		list, _ := part(v, "o").([]any)
		for i := 0; i+1 < len(list); i += 2 {
			if key, _ := list[i].(string); !yield(key, list[i+1]) {
				return
			}
		}
	}
}

func property(v any, name string) any {
	for key, value := range properties(v) {
		if key == name {
			return value
		}
	}
	return undefined
}

func isObject(v any) bool { return part(v, "o") != nil && part(v, "f") == nil }

func isUndefined(v any) bool { return part(v, "u") != nil }

// toGo converts a value. isAPI is for the arguments and results of the plugin API, and for
// all of Tailwind 4: functions become a JSFunc, and null is Null. In a config functions become
// a ConfigFunc, and null is nil.
func (l *Link) toGo(v any, isAPI bool) any {
	switch v := v.(type) {
	case nil:
		if isAPI {
			return tailwind.Null{}
		}
		return nil
	case []any:
		list := make([]any, len(v))
		for i := range v {
			list[i] = l.toGo(v[i], isAPI)
		}
		return list
	case map[string]any:
		if number, ok := function(v); ok {
			return l.function(v, number, isAPI)
		}
		if text, ok := v["n"].(string); ok {
			switch text {
			case "Infinity":
				return math.Inf(1)
			case "-Infinity":
				return math.Inf(-1)
			}
			return math.NaN()
		}
		if r, ok := v["r"].([]any); ok && len(r) == 2 {
			return &tailwind.RegExp{Source: r[0].(string), Flags: r[1].(string)}
		}
		if css := v["css"]; css != nil {
			return l.css(css)
		}
		if number, ok := v["held"].(float64); ok {
			return l.held.add(int(number))
		}
		if v["o"] == nil {
			return nil
		}
		out := tailwind.NewObj()
		for key, value := range properties(v) {
			out.Set(key, l.toGo(value, isAPI))
		}
		return out
	}
	return v
}

func (l *Link) function(v any, number int, isAPI bool) any {
	if section, ok := property(v, "bareValueOf").(string); ok {
		return BareValueOf(section)
	}
	if g, ok := part(v, "g").(float64); ok && int(g) < len(l.functions) { // one that is in Go
		value := l.functions[int(g)].value
		switch value.(type) {
		case tailwind.JSFunc:
			if isAPI {
				return value
			}
		case tailwind.ConfigFunc, tailwind.ColorFunc:
			if !isAPI {
				return value
			}
		}
	}
	if isAPI {
		return l.jsFunc(number)
	}
	return l.configFunc(number)
}

// BareValueOf is Tailwind's own function for a section of the default theme that makes a value
// for a class such as border-7. The package for npm only says there which one it is.
func BareValueOf(section string) tailwind.JSFunc {
	exports, _ := tailwind4.JSModule("tailwindcss/defaultTheme")
	theme, _ := exports.(*tailwind.Obj)
	values, _ := theme.Get(section)
	if make, ok := values.(tailwind.JSFunc); ok {
		values = make(&tailwind.FuncArgs{Theme: func(string, any) any { return tailwind.NewObj() }})
	}
	if o, ok := values.(*tailwind.Obj); ok {
		f, _ := o.Get("__BARE_VALUE__")
		own, _ := f.(tailwind.JSFunc)
		return own
	}
	return nil
}

// configFunc is a function in a config: a section of the theme or a color.
func (l *Link) configFunc(number int) tailwind.ConfigFunc {
	return func(a *tailwind.FuncArgs) any {
		if l.answers(number) {
			return nil
		}
		return l.toGo(l.call(number, l.sectionArgs(a)...).Value, l.v4)
	}
}

// jsFunc is a function given to the plugin API.
func (l *Link) jsFunc(number int) tailwind.JSFunc {
	return func(args ...any) any {
		if l.answers(number) {
			return nil
		}
		open := len(l.nodes)
		defer func() { l.nodes = l.nodes[:open] }()
		list := make([]any, len(args))
		for i, arg := range args {
			list[i] = l.toJS(arg)
		}
		result := l.call(number, list...)
		for _, c := range result.Containers {
			if c.Node < len(l.nodes) {
				replaceRules(l.nodes[c.Node], l.css(c.CSS))
			}
		}
		return l.toGo(result.Value, true)
	}
}

// Config converts a config object, whose plugins, presets and content hold other things than
// values.
func (l *Link) Config(v any) *tailwind.Obj {
	out := tailwind.NewObj()
	for key, value := range properties(v) {
		switch key {
		case "plugins":
			out.Set(key, l.list(value, l.plugin))
		case "presets":
			out.Set(key, l.list(value, l.preset))
		case "content", "purge":
			out.Set(key, l.content(value))
		case "darkMode": // a function in it is one for addVariant()
			out.Set(key, l.toGo(value, true))
		default:
			out.Set(key, l.toGo(value, l.v4))
		}
	}
	return out
}

// list converts the items of a list. Anything else is left for ResolveConfig to refuse.
func (l *Link) list(v any, convert func(any) any) any {
	items, ok := v.([]any)
	if !ok {
		return l.toGo(v, l.v4)
	}
	list := make([]any, len(items))
	for i := range items {
		list[i] = convert(items[i])
	}
	return list
}

func (l *Link) preset(v any) any {
	if number, ok := function(v); ok && !l.v4 { // Tailwind 4 reads its properties
		return tailwind.ConfigFunc(func(*tailwind.FuncArgs) any {
			if made := l.call(number).Value; isObject(made) {
				return l.Config(made)
			}
			return nil
		})
	}
	if part(v, "o") == nil {
		return l.toGo(v, l.v4)
	}
	return l.Config(v)
}

// content converts the content setting, or its options. In them are functions of text.
func (l *Link) content(v any) any {
	if !isObject(v) {
		return l.toGo(v, l.v4)
	}
	out := tailwind.NewObj()
	for key, value := range properties(v) {
		switch key {
		case "extract", "extractors", "defaultExtractor":
			out.Set(key, l.contentFuncs(value, l.extractor))
		case "transform":
			out.Set(key, l.contentFuncs(value, l.transformer))
		case "options":
			out.Set(key, l.content(value))
		default:
			out.Set(key, l.toGo(value, l.v4))
		}
	}
	return out
}

// contentFuncs converts a function of text, an object of them by file extension, or a list
// of { extractor, extensions }.
func (l *Link) contentFuncs(v any, convert func(number int) any) any {
	one := func(v any) any {
		if number, ok := function(v); ok {
			return convert(number)
		}
		return l.toGo(v, l.v4)
	}
	if _, ok := v.([]any); ok {
		return l.list(v, func(v any) any {
			if !isObject(v) {
				return l.toGo(v, l.v4)
			}
			return tailwind.NewObj("extensions", l.toGo(property(v, "extensions"), l.v4), "extractor", one(property(v, "extractor")))
		})
	}
	if !isObject(v) {
		return one(v)
	}
	out := tailwind.NewObj()
	for ext, value := range properties(v) {
		out.Set(ext, one(value))
	}
	return out
}

func (l *Link) extractor(number int) any {
	return func(content string) (found []string) {
		if l.answers(number) {
			return nil
		}
		list, _ := l.exchangeCalls(Message{Call: &number, Args: []any{content}, Spread: true}).Value.([]any)
		for _, name := range list {
			found = append(found, text(name, "a content extractor"))
		}
		return found
	}
}

func (l *Link) transformer(number int) any {
	return func(content string) string {
		if l.answers(number) {
			return ""
		}
		return text(l.call(number, content).Value, "a function of content.transform")
	}
}

func text(v any, from string) string {
	s, ok := v.(string)
	if !ok {
		fail("%s returned something else than a text", from)
	}
	return s
}

// plugin converts an entry of plugins: a function, what plugin() returns, or what
// plugin.withOptions() returns, called or not. Tailwind 3 passes over anything else, but
// undefined and null are errors.
func (l *Link) plugin(v any) (plugin any) {
	original := v
	defer func() {
		if d, ok := plugin.(*tailwind.PluginDef); ok {
			if l.plugins == nil {
				l.plugins = map[*tailwind.PluginDef]any{}
			}
			l.plugins[d] = original
		}
	}()
	number, isFunction := function(v)
	if isFunction && property(v, "__isOptionsFunction") == true {
		v = l.call(number).Value
		number, isFunction = function(v)
	}
	switch {
	case part(v, "promise") != nil:
		if l.v4 {
			fail("%s", jsread.PluginPromise)
		}
		return &tailwind.PluginDef{Warning: jsread.PluginPromise}
	case part(v, "o") == nil && !isFunction:
		if name, ok := v.(string); ok {
			return jsread.PluginName(name)
		}
		if l.v4 || v == nil || v == false || isUndefined(v) { // `condition && plugin`
			return l.toGo(v, l.v4)
		}
		return &tailwind.PluginDef{}
	}
	d := &tailwind.PluginDef{}
	if config := property(v, "config"); isObject(config) {
		d.Config = l.Config(config)
	}
	if !isFunction {
		number, isFunction = function(property(v, "handler"))
	}
	if isFunction {
		d.Handler = func(api *tailwind.PluginAPI) { l.call(number, l.api(api)) }
	} else if l.v4 {
		fail("a plugin is not a function, and not what plugin() returns")
	}
	return d
}

// ---- To JavaScript ----

// goFunction gives JavaScript a function that is in Go. name is what it is called in its object.
func (l *Link) goFunction(name string, value any, call func(Message) (any, bool)) map[string]any {
	l.functions = append(l.functions, goFunction{value, call})
	return map[string]any{"g": len(l.functions) - 1, "name": name}
}

func object(list ...any) map[string]any {
	if list == nil {
		list = []any{}
	}
	return map[string]any{"o": list}
}

// Arguments converts the arguments of a call of a function in Go.
func (l *Link) Arguments(v any) []any {
	list, _ := l.toGo(v, true).([]any)
	return list
}

// ToJS converts a value for JavaScript.
func (l *Link) ToJS(v any) any { return l.toJS(v) }

func (l *Link) toJS(v any) any {
	switch v := v.(type) {
	case nil:
		return undefined
	case tailwind.Null:
		return nil
	case string, bool, int:
		return v
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			text := strconv.FormatFloat(v, 'g', -1, 64)
			return map[string]any{"n": map[string]string{"+Inf": "Infinity", "-Inf": "-Infinity", "NaN": "NaN"}[text]}
		}
		return v
	case []string:
		return append([]string{}, v...)
	case []any:
		list := make([]any, len(v))
		for i := range v {
			list[i] = l.toJS(v[i])
		}
		return list
	case *tailwind.Obj:
		if v == nil {
			return undefined
		}
		if number, ok := l.held.number(v); ok {
			return map[string]any{"held": number}
		}
		list := make([]any, 0, 2*v.Len())
		for key, value := range v.All() {
			list = append(list, key, l.named(key, value))
		}
		return object(list...)
	case *tailwind.RegExp:
		return map[string]any{"r": []string{v.Source, v.Flags}}
	case tailwind.SafelistPattern:
		list := []any{"pattern", l.toJS(&tailwind.RegExp{Source: v.Pattern, Flags: v.Flags})}
		if v.Variants != nil {
			list = append(list, "variants", l.toJS(v.Variants))
		}
		return object(list...)
	case *tailwind.VariantCtx:
		classOf := l.goFunction("", nil, func(m Message) (any, bool) {
			selector, _ := m.Args[0].(string)
			return tailwind.ClassOf(selector), false
		})
		rules := l.goFunction("", nil, func(Message) (any, bool) { return l.toJS(v.Container()), false })
		return map[string]any{"variant": map[string]any{"rules": rules["g"], "separator": v.Separator(), "classOf": classOf["g"]}}
	case *tailwind.Node:
		number := len(l.nodes)
		return map[string]any{"css": l.cssToJS(v), "node": number}
	case *tailwind.FuncArgs:
		return l.themeArgument(v)
	case tailwind.JSFunc:
		return l.named("", v)
	case tailwind.JSLazy:
		return l.toJS(v())
	case *tailwind.PluginDef:
		return orUndefined(l.plugins[v])
	case tailwind.ConfigFunc:
		if f := l.origin(func() { v(&tailwind.FuncArgs{Theme: noTheme}) }); f != nil {
			return f
		}
		return l.goFunction("", v, func(m Message) (any, bool) { return l.toJS(v(l.funcArgs(m.Args))), false })
	case tailwind.ColorFunc:
		if f := l.origin(func() { _, _ = v(tailwind.ColorOptions{}) }); f != nil {
			return f
		}
		return l.goFunction("", v, func(m Message) (any, bool) {
			color, err := v(l.funcArgs(m.Args).ColorOptions)
			if err != nil {
				panic(err)
			}
			return l.toJS(color), false
		})
	case func(string) []string: // of content.extract
		return orUndefined(l.origin(func() { v("") }))
	case func(string) string: // of content.transform
		return orUndefined(l.origin(func() { v("") }))
	}
	return undefined
}

func orUndefined(v any) any {
	if v == nil {
		return undefined
	}
	return v
}

// noTheme is the theme of a function that origin calls.
func noTheme(string, any) any { panic("go4wind: this function gets no theme") }

// named converts the value that an object has with a name.
func (l *Link) named(name string, v any) any {
	switch f := v.(type) {
	case tailwind.JSLazy:
		lazy := l.goFunction(name, nil, func(Message) (any, bool) { return l.toJS(f()), false })
		return map[string]any{"lazy": lazy["g"]}
	case tailwind.JSFunc:
		if own := l.origin(func() { f() }); own != nil {
			return own
		}
		out := l.apiFunction(name, f)
		if name == "__BARE_VALUE__" {
			if text := tailwind.BareValueText(f); text != "" {
				out["text"] = text
			}
		}
		return out
	}
	return l.toJS(v)
}

// origin returns the function of JavaScript behind one of Go that call calls. A plugin gets
// that same function.
func (l *Link) origin(call func()) (own any) {
	l.asking, l.answer = true, nil
	defer func() {
		l.asking = false
		if recover() != nil { // it is one of Tailwind that wants an argument
			own = nil
		}
	}()
	call()
	return l.answer
}

// answers reports whether origin wants to know which function this is.
func (l *Link) answers(number int) bool {
	if !l.asking {
		return false
	}
	l.asking, l.answer = false, map[string]any{"f": number}
	return true
}

// apiFunction is a function of the plugin API.
func (l *Link) apiFunction(name string, f tailwind.JSFunc) map[string]any {
	return l.goFunction(name, f, func(m Message) (any, bool) {
		if m.Like != "" {
			return l.withDefault(f, l.toGo(m.Args[0], true), m)
		}
		args := make([]any, len(m.Args))
		for i, arg := range m.Args {
			args[i] = l.toGo(arg, true)
		}
		return l.toJS(f(args...)), false
	})
}

// withDefault calls theme() or config() with a default value that is an object.
func (l *Link) withDefault(f tailwind.JSFunc, path any, m Message) (value any, own bool) {
	like := map[string]any{"list": []any(nil), "function": tailwind.JSFunc(nil)}[m.Like]
	v, own := tailwind.WithDefault(f, path, like, func() any { return l.toGo(m.Args[1], true) })
	if own {
		return nil, true
	}
	return l.toJS(v), false
}

// api is the object that a plugin is called with.
func (l *Link) api(api *tailwind.PluginAPI) any {
	var list []any
	for name, f := range api.JS().All() {
		f, ok := f.(tailwind.JSFunc)
		if !ok {
			continue
		}
		list = append(list, name, l.apiFunction(name, f))
	}
	if !l.v4 {
		list = append(list, "postcss", map[string]any{"package": "postcss"})
	}
	return object(list...)
}

// ---- The arguments of functions in a config ----

// sectionArgs is what Tailwind calls a function in a config with: a section of the theme
// gets theme() and helpers, a color its opacity.
func (l *Link) sectionArgs(a *tailwind.FuncArgs) []any {
	if a.Theme == nil {
		var list []any
		if a.OpacityVariable != "" {
			list = append(list, "opacityVariable", a.OpacityVariable)
		}
		if a.OpacityValue != nil {
			list = append(list, "opacityValue", l.toJS(a.OpacityValue))
		}
		return []any{object(list...)}
	}
	helper := func(f func(any) *tailwind.Obj) any {
		return l.goFunction("", nil, func(m Message) (any, bool) {
			if len(m.Args) == 0 {
				return undefined, false
			}
			return l.toJS(f(l.toGo(m.Args[0], false))), false
		})
	}
	colors := l.goFunction("", nil, func(Message) (any, bool) { return l.toJS(tailwind.Colors()), false })
	helpers := []any{"colors", map[string]any{"lazy": colors["g"]}, "negative", helper(tailwind.Negative), "breakpoints", helper(tailwind.Breakpoints)}
	theme := l.themeFunction(a)
	self := l.goFunction("", nil, func(Message) (any, bool) { return l.themeFunction(a), false })
	theme["o"] = append([]any{"theme", map[string]any{"lazy": self["g"]}}, helpers...)
	return []any{theme, object(helpers...)}
}

// themeArgument is what a function in the theme of a config is called with in Tailwind 4: the
// function theme(), which has itself and the colors as properties.
func (l *Link) themeArgument(a *tailwind.FuncArgs) any {
	theme := l.themeFunction(a)
	self := l.goFunction("", nil, func(Message) (any, bool) { return l.themeFunction(a), false })
	colors := l.goFunction("", nil, func(Message) (any, bool) { return l.toJS(colors4()), false })
	theme["o"] = []any{"theme", map[string]any{"lazy": self["g"]}, "colors", map[string]any{"lazy": colors["g"]}}
	return theme
}

// colors4 is tailwindcss/colors of Tailwind 4.
func colors4() any {
	colors, _ := tailwind4.JSModule("tailwindcss/colors")
	return colors
}

// themeFunction is theme() for a function in a config.
func (l *Link) themeFunction(a *tailwind.FuncArgs) map[string]any {
	f := tailwind.JSFunc(func(args ...any) any { return a.Theme(args[0].(string), args[1]) })
	return l.goFunction("theme", nil, func(m Message) (any, bool) {
		var path string
		if len(m.Args) > 0 {
			path = l.path(m.Args[0])
		}
		if m.Like != "" {
			return l.withDefault(f, path, m)
		}
		var def any
		if len(m.Args) > 1 {
			def = l.toGo(m.Args[1], l.v4)
		}
		return l.toJS(a.Theme(path, def)), false
	})
}

// path returns the path of a call of theme(). With Tailwind 3 it can be a list.
func (l *Link) path(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		path := ""
		for i, key := range v {
			switch {
			case !l.v4:
				path += "[" + l.path(key) + "]"
			case i > 0:
				path += "," + l.path(key)
			default:
				path = l.path(key)
			}
		}
		return path
	}
	return ""
}

// funcArgs is the reverse: the arguments with which JavaScript calls a function that is one
// of the default theme's, or a color.
func (l *Link) funcArgs(args []any) *tailwind.FuncArgs {
	a := &tailwind.FuncArgs{}
	if len(args) == 0 {
		return a
	}
	if v := property(args[0], "opacityValue"); v != nil && !isUndefined(v) {
		a.OpacityValue = l.toGo(v, false)
	}
	a.OpacityVariable, _ = property(args[0], "opacityVariable").(string)
	number, ok := function(property(args[0], "theme"))
	if !ok {
		number, ok = function(args[0])
	}
	if ok {
		a.Theme = func(path string, def any) any {
			return l.toGo(l.call(number, path, l.toJS(def)).Value, l.v4)
		}
	}
	return a
}

// Catch, deferred, returns an error that was raised for a file, or for none if that is "".
func Catch(file string, err *error) {
	switch r := recover().(type) {
	case nil:
	case *tailwind.BuildError:
		*err = r
		if file != "" {
			*err = fmt.Errorf("%s: %w", jsmodule.RelPath(filepath.Clean(file)), r)
		}
	case error:
		*err = r
	default:
		panic(r)
	}
}
