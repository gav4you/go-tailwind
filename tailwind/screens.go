package tailwind

// Ports of util/normalizeScreens.js and util/buildMediaQuery.js.

import (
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

func normalizeScreens(v any) []*screen {
	o, _ := v.(*Obj)
	var out []*screen
	for _, name := range o.keys() {
		opt := o.M[name]
		switch x := opt.(type) {
		case string:
			out = append(out, &screen{name: name, values: []screenValue{{min: x, hasMin: true}}})
		case float64:
			out = append(out, &screen{name: name, values: []screenValue{{min: jsString(x), hasMin: true}}})
		case []any:
			s := &screen{name: name}
			for _, e := range x {
				s.values = append(s.values, resolveScreenValue(e))
			}
			out = append(out, s)
		default:
			out = append(out, &screen{name: name, values: []screenValue{resolveScreenValue(opt)}})
		}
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
