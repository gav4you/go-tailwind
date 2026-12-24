package tailwind

// Ports of util/normalizeScreens.js and util/buildMediaQuery.js.

import (
	"math"
	"strconv"
	"strings"
)

// A screenValue is a range of widths, or a media query as raw. What is not set
// is nil.
type screenValue struct{ min, max, raw any }

type screen struct {
	name   string
	not    bool
	values []screenValue
}

func resolveScreenValue(v any) screenValue {
	o, _ := v.(*Obj)
	get := func(key string) any {
		switch v := o.lookup(key).(type) {
		case nil, string, float64, bool:
			return v
		default:
			return jsString(v)
		}
	}
	min := get("min")
	if min == nil {
		min = get("min-width")
	}
	return screenValue{min, get("max"), get("raw")}
}

// normalizeScreens reads the forms that screens have: a list of widths, or an
// object with a width, a range or a list of ranges for each name.
func normalizeScreens(v any) []*screen {
	list, isList := v.([]any)
	for _, e := range list {
		switch e.(type) {
		case string:
		case []any:
			fail("The tuple syntax is not supported for `screens`.")
		default:
			fail("config: a list of screens can only have widths, such as \"640px\"")
		}
	}
	var out []*screen
	for _, kv := range forIn(v) {
		s := &screen{name: kv.k}
		switch x := kv.v.(type) {
		case string:
			if isList {
				s.name = x
			}
			s.values = []screenValue{{min: x}}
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
			if v.raw != nil {
				values = append(values, jsString(v.raw))
				continue
			}
			var q []string
			if truthy(v.min) {
				q = append(q, "(min-width: "+jsString(v.min)+")")
			}
			if truthy(v.max) {
				q = append(q, "(max-width: "+jsString(v.max)+")")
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
	if s.values[0].raw != nil {
		return false, "raw-values"
	}
	if s.values[0].min != nil && s.values[0].max != nil {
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
		sv := screenValue{min: v}
		if typ == "max" {
			sv = screenValue{max: v}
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
	boundOf := func(v any) bound {
		if v == nil {
			return bound{}
		}
		s := jsString(v)
		return bound{parseFloatJS(s), jsParseFloatOK(s)}
	}
	get := func(s *screen) (min, max bound) {
		min, max = boundOf(s.values[0].min), boundOf(s.values[0].max)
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
