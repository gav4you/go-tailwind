package tailwind

// Ports of util/normalizeScreens.js and util/buildMediaQuery.js.

import (
	"math"
	"strconv"
	"strings"
)

type screenValue struct {
	min, max, raw          string
	hasMin, hasMax, hasRaw bool
}

type screen struct {
	name   string
	not    bool
	values []screenValue
}

func resolveScreenValue(v any) screenValue {
	o, _ := v.(*Obj)
	var sv screenValue
	if o == nil {
		return sv
	}
	if x, ok := o.Get("min-width"); ok && x != nil {
		sv.min, sv.hasMin = jsString(x), true
	}
	if x, ok := o.Get("min"); ok && x != nil {
		sv.min, sv.hasMin = jsString(x), true
	}
	if x, ok := o.Get("max"); ok && x != nil {
		sv.max, sv.hasMax = jsString(x), true
	}
	if x, ok := o.Get("raw"); ok && x != nil {
		sv.raw, sv.hasRaw = jsString(x), true
	}
	return sv
}

// normalizeScreens reads theme.screens: an object, or a list of widths that are
// their own names.
func normalizeScreens(v any) []*screen {
	list, isList := v.([]any)
	var out []*screen
	for _, e := range list {
		switch x := e.(type) {
		case string:
			out = append(out, &screen{name: x, values: []screenValue{{min: x, hasMin: true}}})
		case []any:
			fail("The tuple syntax is not supported for `screens`.")
		default:
			fail("A list of `screens` can only have widths in it, such as '640px'.")
		}
	}
	if isList {
		return out
	}
	o, _ := v.(*Obj)
	for _, name := range o.keys() {
		s := &screen{name: name}
		switch x := o.M[name].(type) {
		case string:
			s.values = []screenValue{{min: x, hasMin: true}}
		case []any:
			for _, e := range x {
				s.values = append(s.values, resolveScreenValue(e))
			}
		default:
			s.values = []screenValue{resolveScreenValue(x)}
		}
		out = append(out, s)
	}
	return out
}

func buildMediaQuery(screens []*screen) string {
	var parts []string
	for _, s := range screens {
		var values []string
		for _, v := range s.values {
			if v.hasRaw {
				values = append(values, v.raw)
				continue
			}
			var q []string
			if v.hasMin && v.min != "" {
				q = append(q, "(min-width: "+v.min+")")
			}
			if v.hasMax && v.max != "" {
				q = append(q, "(max-width: "+v.max+")")
			}
			values = append(values, strings.Join(q, " and "))
		}
		joined := strings.Join(values, ",")
		if s.not {
			parts = append(parts, "not all and "+joined)
		} else {
			parts = append(parts, joined)
		}
	}
	return strings.Join(parts, ", ")
}

func isScreenSortable(s *screen) (bool, string) {
	if len(s.values) != 1 {
		return false, "multiple-values"
	}
	if s.values[0].hasRaw {
		return false, "raw-values"
	}
	if s.values[0].hasMin && s.values[0].hasMax {
		return false, "min-and-max"
	}
	return true, ""
}

// sortNaN is what a variant sort returns where JavaScript's comparator
// gives NaN (a missing bound): offsets.sort stops there, and V8's sort reads
// it as equal.
const sortNaN = math.MinInt32

// toScreen is normalizeScreens.toScreen: an arbitrary value is a screen with
// that one bound.
func toScreen(value any, typ string) (*screen, bool) {
	switch v := value.(type) {
	case *screen:
		return v, true
	case screen:
		return &v, true
	case string:
		sv := screenValue{}
		if typ == "min" {
			sv.min, sv.hasMin = v, true
		} else {
			sv.max, sv.hasMax = v, true
		}
		return &screen{name: "arbitrary-screen", values: []screenValue{sv}}, true
	}
	return nil, false
}

// compareScreens is normalizeScreens.compareScreens, the sort of the min-*,
// max-* and screen variants: min ascending, max descending.
func compareScreens(typ string, a, z any) int {
	as, ok1 := toScreen(a, typ)
	zs, ok2 := toScreen(z, typ)
	if !ok1 || !ok2 || len(as.values) == 0 || len(zs.values) == 0 {
		return sortNaN
	}
	type bound struct {
		v  float64
		ok bool
	}
	get := func(s *screen) (min, max bound) {
		v := s.values[0]
		if v.hasMin {
			min = bound{parseFloatJS(v.min), jsParseFloatOK(v.min)}
		}
		if v.hasMax {
			max = bound{parseFloatJS(v.max), jsParseFloatOK(v.max)}
		}
		// Negating screens flip their behavior: not min-width is max-width.
		if s.not {
			min, max = max, min
		}
		return
	}
	aMin, aMax := get(as)
	zMin, zMax := get(zs)
	av, zv := aMin, zMin
	if typ != "min" {
		av, zv = zMax, aMax
	}
	if !av.ok || !zv.ok {
		return sortNaN
	}
	switch d := av.v - zv.v; {
	case d < 0:
		return -1
	case d > 0:
		return 1
	}
	return 0
}

// jsParseFloatOK reports whether parseFloat(s) is a number (not NaN).
func jsParseFloatOK(s string) bool {
	s = strings.TrimLeft(s, " \t\n\r\f\v")
	if s == "" {
		return false
	}
	c := s[0]
	if c == '+' || c == '-' {
		s = s[1:]
		if s == "" {
			return false
		}
		c = s[0]
	}
	return (c >= '0' && c <= '9') || (c == '.' && len(s) > 1 && s[1] >= '0' && s[1] <= '9') || strings.HasPrefix(s, "Infinity")
}

func parseFloatJS(s string) float64 {
	// parseFloat: longest numeric prefix
	end := 0
	for end < len(s) && (s[end] == '-' || s[end] == '+' || s[end] == '.' || (s[end] >= '0' && s[end] <= '9') || s[end] == 'e' || s[end] == 'E') {
		end++
	}
	for end > 0 {
		if f, err := strconv.ParseFloat(s[:end], 64); err == nil {
			return f
		}
		end--
	}
	return 0
}
