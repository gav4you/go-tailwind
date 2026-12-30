package tailwind

import (
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Console is where the configs and plugins of a project write with console.log() and the
// like, and nil for nowhere. What packages in node_modules write there is left out: thanks and
// advertisements mostly. Warnings and errors go the way of all warnings.
var Console io.Writer

// consoleObject is console.
var consoleObject = func() *jsHost {
	o := NewObj()
	for _, k := range []string{"group", "groupCollapsed", "groupEnd", "time", "timeEnd"} {
		o.Set(k, &jsNative{name: k, call: func(*jsCall) any { return nil }})
	}
	for _, k := range []string{"debug", "dir", "info", "log", "table"} {
		o.Set(k, &jsNative{name: k, call: func(c *jsCall) any {
			if Console != nil && !strings.Contains(filepath.ToSlash(c.m.path), "/node_modules/") {
				args := c.args
				if k == "dir" || k == "table" {
					args = args[:min(len(args), 1)]
				}
				c.m.run.say(c.inspectAll(args))
			}
			return nil
		}})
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

// say writes a line on the Console. While the config is loaded it waits for the end of that,
// because a config that can't be read here is started again, maybe in Node.
func (r *jsRun) say(line string) {
	if r.said = append(r.said, line); r.canSay {
		r.flush()
	}
}

func (r *jsRun) flush() {
	r.canSay = true
	for _, line := range r.said {
		io.WriteString(Console, line+"\n")
	}
	r.said = nil
}

// inspectAll is what Node writes for the arguments of console.log().
func (c *jsCall) inspectAll(args []any) string {
	var out strings.Builder
	if format, ok := first(args).(string); ok && len(args) > 1 && strings.Contains(format, "%") {
		args = args[1:]
		for {
			before, after, found := strings.Cut(format, "%")
			out.WriteString(before)
			if !found {
				break
			}
			kind := after[:min(len(after), 1)]
			switch {
			case kind == "%":
				out.WriteString("%")
			case kind == "" || !strings.Contains("sdifjoOc", kind) || len(args) == 0:
				out.WriteString("%" + kind)
			default:
				if text, ok := args[0].(string); ok && kind != "o" && kind != "O" {
					if kind != "c" {
						out.WriteString(text)
					}
				} else {
					out.WriteString(c.inspect(args[0], 0, 0))
				}
				args = args[1:]
			}
			format = after[len(kind):]
		}
		if len(args) > 0 {
			out.WriteString(" ")
		}
	}
	for i, a := range args {
		if i > 0 {
			out.WriteString(" ")
		}
		if text, ok := a.(string); ok {
			out.WriteString(text)
		} else {
			out.WriteString(c.inspect(a, 0, 0))
		}
	}
	return out.String()
}

func first(args []any) any {
	if len(args) == 0 {
		return nil
	}
	return args[0]
}

// inspect is what util.inspect() of Node makes of a value: one line if it is short, and only
// three levels deep. indent is that of the lines that it begins.
func (c *jsCall) inspect(v any, depth, indent int) string {
	var parts []string
	open, end := "{", "}"
	switch x := v.(type) {
	case nil, jsread.Null, float64, bool:
		return jsToString(x)
	case string:
		return quoteForConsole(x)
	case jsSymbol:
		return "Symbol()" // what it was made with isn't kept
	case jsread.BigInt:
		return jsToString(x) + "n"
	case *RegExp:
		return x.String()
	case *jsMap:
		if x.set {
			return "[Set]"
		}
		return "[Map]"
	case *jsList:
		return c.inspect(x.items, depth, indent)
	case []any:
		if open, end = "[", "]"; len(x) == 0 {
			return "[]"
		} else if depth > 2 {
			return "[Array]"
		}
		for i, item := range x {
			if i == 100 {
				parts = append(parts, "... "+strconv.Itoa(len(x)-i)+" more items")
				break
			}
			parts = append(parts, c.inspect(item, depth+1, indent+2))
		}
	case *Obj:
		if x.js != nil && x.js.isError {
			return consoleText([]any{x})
		} else if x.Len() == 0 {
			return "{}"
		} else if depth > 2 {
			return "[Object]"
		}
		for _, name := range x.keys() {
			value, _ := x.prop(name)
			text := "[Getter]"
			if _, isGetter := value.(*jsGetter); !isGetter {
				text = c.inspect(value, depth+1, indent+2)
			}
			if !plainKeyRe.MatchString(name) {
				name = quoteForConsole(name)
			}
			parts = append(parts, name+": "+text)
		}
	default:
		if !isFunction(v) {
			return "[" + jsTypeof(v) + "]"
		}
		name := ""
		if f, ok := v.(*jsFunc); ok {
			name = jsToString(c.m.functionName(c.at, f))
		} else if f, ok := v.(*jsNative); ok {
			name = f.name
		}
		if name == "" {
			return "[Function (anonymous)]"
		}
		return "[Function: " + name + "]"
	}
	size := indent + 2*len(parts) + 1 + 10
	for _, part := range parts {
		size += len(part)
	}
	if size > 80 || slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(part, "\n") }) {
		in := "\n" + strings.Repeat(" ", indent+2)
		return open + in + strings.Join(parts, ","+in) + "\n" + strings.Repeat(" ", indent) + end
	}
	return open + " " + strings.Join(parts, ", ") + " " + end
}

var plainKeyRe = lazyregexp.New(`^[a-zA-Z_][a-zA-Z_0-9]*$`)

// quoteForConsole puts the quotes around a text that it does not have in it.
func quoteForConsole(text string) string {
	quote := "'"
	if strings.Contains(text, "'") {
		if quote = `"`; strings.Contains(text, `"`) {
			if quote = "`"; strings.Contains(text, "`") {
				quote = "'"
			}
		}
	}
	return quote + strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`, quote, `\`+quote).Replace(text) + quote
}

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
