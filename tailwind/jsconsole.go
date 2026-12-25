package tailwind

import (
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// consoleObject is console. Only the warnings and errors of a plugin are shown, such as
// that there is no icon with a name. The rest is thanks and advertisements mostly.
var consoleObject = func() *jsHost {
	o := NewObj()
	for _, k := range []string{"debug", "dir", "group", "groupCollapsed", "groupEnd", "info", "log", "table", "time", "timeEnd"} {
		o.Set(k, &jsNative{name: k, call: func(*jsCall) any { return nil }})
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
