package svgo

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// The attribute style, as csso 5 (MIT, Sergey Kryzhanovsky and Roman Dvornov)
// shortens it for svgo. What it does in a stylesheet is not here, and neither are
// some values that images rarely have: see errStyle.

// declaration is one of a style, such as "fill:red".
type declaration struct {
	name      string
	value     []value
	important bool
}

// value is a part of the value of a declaration.
type value struct {
	kind byte
	text string // the name of a function, or a number without its unit
	unit string
	args []value // of a function
}

// The kinds of a value. A number is one of three.
const (
	ident      = 'i'
	function   = 'f'
	url        = 'u'
	number     = 'n'
	percentage = '%'
	dimension  = 'd'
	hash       = '#'
	quoted     = 's'
	operator   = ','
)

// checkStyles stands in for svgo's plugins for the element style, which only
// takes out the empty ones.
func (m *image) checkStyles() {
	if m.any(func(n *node) bool {
		return n.name == "style" && slices.ContainsFunc(n.children, func(c *node) bool {
			return (c.kind == text || c.kind == cdata) && trim(c.value) != ""
		})
	}) {
		m.err = errStyle
	}
	m.walk(func(n *node) bool {
		if n.name == "style" {
			n.remove()
		}
		return n.name != "foreignObject"
	})
}

func (m *image) minifyStyles() {
	m.each(func(n *node) {
		s, ok := n.lookup("style")
		if !ok {
			return
		}
		style, ok := parseStyle(s)
		style = slices.DeleteFunc(style, func(d declaration) bool { return len(d.value) == 0 })
		for i := range style {
			ok = ok && style[i].shorten()
		}
		if ok {
			style, ok = dropRepeated(style)
		}
		if !ok {
			m.err = errStyle
			return
		}
		n.set("style", printStyle(style))
	})
}

var enableBackground = lazyregexp.New(`^new` + spaceRE + `0` + spaceRE + `0` + spaceRE + `(` + signedNumber + `)` + spaceRE + `(` + signedNumber + `)$`)

const signedNumber = `[-+]?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?`

// cleanupEnableBackground removes a property that only counts for filters.
func (m *image) cleanupEnableBackground() {
	const name = "enable-background"
	hasFilter := m.any(func(n *node) bool { return n.name == "filter" })
	m.each(func(n *node) {
		width, hasWidth := n.lookup("width")
		height, hasHeight := n.lookup("height")
		clean := hasWidth && hasHeight && (n.name == "svg" || n.name == "mask" || n.name == "pattern")
		short := func(s string) string {
			if size := enableBackground.FindStringSubmatch(s); clean && size != nil && size[1] == width && size[2] == height {
				if n.name == "svg" {
					return ""
				}
				return "new"
			}
			return s
		}
		if s := short(n.attr(name)); !hasFilter || s == "" && clean {
			n.del(name)
		} else if s != "" {
			n.set(name, s)
		}

		s, ok := n.lookup("style")
		if !ok {
			return
		}
		all, _ := parseStyle(s)
		var style []declaration
		for i, d := range all {
			if d.name == name {
				long := printValue(d.value)
				short := short(long)
				isLast := !slices.ContainsFunc(all[i+1:], func(d declaration) bool { return d.name == name })
				if !hasFilter || !isLast || short == "" {
					continue
				}
				if short != long {
					d.value = []value{{kind: ident, text: short}}
				}
			}
			style = append(style, d)
		}
		if len(style) == 0 {
			n.del("style")
		} else {
			n.set("style", printStyle(style))
		}
	})
}

// style is the value of a property for n, from its own style and attributes or
// from those of an element that it is in.
func (n *node) style(name string) (string, bool) {
	isAttr, inherited := isPresentation(name), inherits(name)
	for e := n; e.kind == element && (e == n || inherited); e = e.parent {
		if s, ok := e.lookup("style"); ok {
			if e.styleOf != s {
				e.css, _ = parseStyle(s)
				e.styleOf = s
			}
			found := -1
			for i, d := range e.css {
				if d.name == name && (found < 0 || d.important || !e.css[found].important) {
					found = i
				}
			}
			if found >= 0 {
				return printValue(e.css[found].value), true
			}
		}
		if v, ok := e.lookup(name); ok && isAttr {
			return v, true
		}
	}
	return "", false
}

func isPresentation(name string) bool { return data().AttrsGroups["presentation"][name] }

var (
	propertyRE = lazyregexp.New(`^(-?[a-z][a-z-]*)[ \t\n\f\r]*:`)
	numberRE   = lazyregexp.New(`^(` + signedNumber + `)(%|[a-zA-Z]*)`)
	wordRE     = lazyregexp.New(`^-?[a-zA-Z_][\w-]*`)
	hashRE     = lazyregexp.New(`^#[\w-]+`)
	stringRE   = lazyregexp.New(`^(?:"[^"\\\x00-\x1f\x7f]*"|'[^'"\\\x00-\x1f\x7f]*')`)
	urlRE      = lazyregexp.New(`^url\([ \t\n\f\r]*(?:"([!#-&*-\[\]-~]*)"|'([!#-&*-\[\]-~]*)'|([!#-&*-\[\]-~]*))[ \t\n\f\r]*\)`)
	joinedRE   = lazyregexp.New(`^(?:[\w\\]|[^\x00-\x7f]|-[^0-9.])`)
	mathRE     = lazyregexp.New(`^(?i:calc|min|max|clamp|var|url|expression)$`)
)

const cssSpace = " \t\n\f\r"

// parseStyle reads the attribute style. It returns false if there is something
// in it that this package doesn't know.
func parseStyle(s string) (style []declaration, ok bool) {
	for {
		s = strings.TrimLeft(s, cssSpace+";")
		if s == "" {
			return style, true
		}
		name := propertyRE.FindStringSubmatch(s)
		if name == nil {
			return nil, false
		}
		d := declaration{name: name[1]}
		if d.value, s, ok = parseValue(s[len(name[0]):], 0); !ok {
			return nil, false
		}
		if strings.HasPrefix(s, "!") {
			if s, ok = strings.CutPrefix(strings.TrimLeft(s[1:], cssSpace), "important"); !ok {
				return nil, false
			}
			d.important = true
			s = strings.TrimLeft(s, cssSpace)
		}
		if s != "" && s[0] != ';' {
			return nil, false
		}
		style = append(style, d)
	}
}

// parseValue reads up to what can't be in a value, and returns the rest.
func parseValue(s string, depth int) (values []value, rest string, ok bool) {
	for {
		s = strings.TrimLeft(s, cssSpace)
		if s == "" || strings.IndexByte(";!)", s[0]) >= 0 {
			return values, s, true
		}
		var v value
		length := 1
		if m := numberRE.FindStringSubmatch(s); m != nil {
			v = value{kind: number, text: m[1], unit: m[2]}
			if v.unit == "%" {
				v.kind = percentage
			} else if v.unit != "" {
				v.kind = dimension
			}
			length = len(m[0])
			if v.kind != percentage && joinedRE.MatchString(s[length:]) || v.kind == dimension && strings.HasPrefix(s[length:], "-") {
				return nil, "", false
			}
		} else if m := urlRE.FindStringSubmatch(s); m != nil {
			v = value{kind: url, text: "url(" + m[1] + m[2] + m[3] + ")"}
			length = len(m[0])
		} else if name := wordRE.FindString(s); name != "" {
			v = value{kind: ident, text: name}
			length = len(name)
			if strings.HasPrefix(s[length:], "(") {
				if mathRE.MatchString(name) || depth > 10 {
					return nil, "", false
				}
				v.kind = function
				var rest string
				if v.args, rest, ok = parseValue(s[length+1:], depth+1); !ok || !strings.HasPrefix(rest, ")") {
					return nil, "", false
				}
				length = len(s) - len(rest) + 1
			} else if joinedRE.MatchString(s[length:]) {
				return nil, "", false
			}
		} else if name := hashRE.FindString(s); name != "" {
			v = value{kind: hash, text: name[1:]}
			if length = len(name); joinedRE.MatchString(s[length:]) {
				return nil, "", false
			}
		} else if text := stringRE.FindString(s); text != "" {
			v = value{kind: quoted, text: `"` + text[1:len(text)-1] + `"`}
			length = len(text)
		} else if s[0] == ',' || s[0] == '/' && !strings.HasPrefix(s, "/*") {
			v = value{kind: operator, text: s[:1]}
		} else {
			return nil, "", false
		}
		values = append(values, v)
		s = s[length:]
	}
}

// shorten gives d a shorter value that is the same. It returns false if it
// can't know what the original does.
func (d *declaration) shorten() bool {
	if !d.shortenAll(d.value, "") {
		return false
	}
	switch strings.TrimPrefix(d.name, vendor(d.name)) {
	case "font":
		var font []value
		for _, v := range d.value {
			if v.kind == ident && v.text == "bold" {
				v = value{kind: number, text: "700"}
			}
			if v.kind == ident && v.text == "normal" {
				if n := len(font); n > 0 && font[n-1].text == "/" {
					font = font[:n-1]
				}
				continue
			}
			font = append(font, v)
		}
		if len(font) == 0 {
			font = []value{{kind: ident, text: "normal"}}
		}
		d.value = font
	case "font-weight":
		if v := &d.value[0]; v.kind == ident && v.text == "normal" {
			*v = value{kind: number, text: "400"}
		} else if v.kind == ident && v.text == "bold" {
			*v = value{kind: number, text: "700"}
		}
	case "background":
		var layers []value
		hasValue := false
		for i, v := range d.value {
			isComma := v.kind == operator && v.text == ","
			isDefault := v.kind == ident && (v.text == "transparent" || v.text == "none" || v.text == "repeat" || v.text == "scroll")
			if !isComma && !isDefault {
				layers = append(layers, v)
				hasValue = true
			}
			if (isComma || i == len(d.value)-1) && !hasValue {
				layers = append(layers, value{kind: number, text: "0"}, value{kind: number, text: "0"})
			}
			if isComma {
				layers = append(layers, v)
				hasValue = false
			}
		}
		d.value = layers
	case "border", "outline":
		isNone := func(v value) bool { return v.kind == ident && strings.EqualFold(v.text, "none") }
		d.value = slices.DeleteFunc(d.value, isNone)
		if len(d.value) == 0 {
			d.value = []value{{kind: number, text: "0"}}
		}
	}
	return true
}

func (d *declaration) shortenAll(values []value, in string) bool {
	alone := in == "" && len(values) == 1
	for i := range values {
		v := &values[i]
		switch v.kind {
		case number:
			v.text = packNumber(v.text)
		case dimension:
			v.text = packNumber(v.text)
			if v.text == "0" && lengthUnits[strings.ToLower(v.unit)] && d.name != "flex" && d.name != "-ms-flex" {
				*v = value{kind: number, text: "0"}
			}
		case percentage:
			v.text = packNumber(v.text)
			if v.text != "0" || keepsPercent[d.name] || strings.HasPrefix(in, "rgb") || strings.HasPrefix(in, "hsl") {
				continue
			}
			if !alone || strings.HasPrefix(d.name, "-") {
				return false
			}
			if data().StyleLengths[d.name] {
				*v = value{kind: number, text: "0"}
			}
		case hash:
			*v = shortColor(v.text)
		case ident:
			short, ok := data().StyleNames[strings.ToLower(v.text)]
			if !ok {
				continue
			}
			if !alone || strings.HasPrefix(d.name, "-") {
				return false
			}
			if data().StyleColors[d.name] {
				if name, ok := strings.CutPrefix(short, "#"); ok {
					*v = value{kind: hash, text: name}
				} else {
					v.text = short
				}
			}
		case function:
			if !d.shortenAll(v.args, v.text) {
				return false
			}
			v.shortenColor(in)
		}
	}
	return true
}

var keepsPercent = names{"width": true, "min-width": true, "max-width": true, "height": true, "min-height": true, "max-height": true, "flex": true, "-ms-flex": true}

var lengthUnits = names{"px": true, "mm": true, "cm": true, "in": true, "pt": true, "pc": true, "em": true, "ex": true, "ch": true, "rem": true, "vh": true, "vw": true, "vmin": true, "vmax": true, "vm": true}

var packedNumber = lazyregexp.New(`^(?:\+|(-))?0*([0-9]*)(?:\.0*|(\.[0-9]*?)0*)?$`)

// packNumber leaves out the zeros that a number doesn't need.
func packNumber(s string) string {
	s = packedNumber.ReplaceAllString(s, "${1}${2}${3}")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

func shortColor(hex string) value {
	hex = strings.ToLower(hex)
	if len(hex) == 6 && hex[0] == hex[1] && hex[2] == hex[3] && hex[4] == hex[5] {
		hex = string([]byte{hex[0], hex[2], hex[4]})
	}
	if name, ok := data().StyleHexNames[hex]; ok {
		return value{kind: ident, text: name}
	}
	return value{kind: hash, text: hex}
}

// shortenColor writes rgb() and its likes in a shorter way. in is the function
// around it.
func (v *value) shortenColor(in string) {
	count, isRGB := 3, v.text == "rgb" || v.text == "rgba"
	if !isRGB && v.text != "hsl" && v.text != "hsla" {
		return
	}
	if strings.HasSuffix(v.text, "a") {
		count = 4
	}
	var args []float64
	var kinds []byte
	hasValue := false
	for _, a := range v.args {
		switch {
		case (a.kind == number || a.kind == percentage) && !hasValue:
			args = append(args, max(0, jsmath.Number(a.text)))
			kinds = append(kinds, a.kind)
			hasValue = true
		case a.kind == operator && a.text == "," && hasValue:
			hasValue = false
		default:
			return
		}
	}
	if len(args) != count || count == 4 && kinds[3] != number || kinds[1] != kinds[2] ||
		isRGB && kinds[0] != kinds[1] || !isRGB && (kinds[0] != number || kinds[1] != percentage) {
		return
	}
	for i := range 3 {
		switch {
		case !isRGB && i == 0:
			args[i] = math.Mod(math.Mod(args[i], 360)+360, 360) / 360
		case !isRGB:
			args[i] = min(args[i], 100) / 100
		case kinds[i] == percentage:
			args[i] = jsmath.Round(255 * (min(args[i], 100) / 100))
		default:
			args[i] = jsmath.Round(min(args[i], 255))
		}
	}
	if !isRGB {
		copy(args, hslToRGB(args[0], args[1], args[2]))
	}
	if count == 4 {
		args[3] = min(args[3], 1)
		if args[3] == 0 && (args[0] == 0 && args[1] == 0 && args[2] == 0 || !gradientRE.MatchString(in)) {
			*v = value{kind: ident, text: "transparent"}
			return
		}
		if args[3] != 1 {
			v.text = "rgba"
			for i := range args {
				v.args[2*i] = value{kind: number, text: packNumber(jsmath.Format(args[i]))}
			}
			v.args = v.args[:7]
			return
		}
	}
	hex := ""
	for _, x := range args[:3] {
		s := strconv.FormatInt(int64(x), 16)
		hex += strings.Repeat("0", 2-len(s)) + s
	}
	*v = shortColor(hex)
}

var gradientRE = lazyregexp.New(`(?i)^(?:to|from|color-stop)$|gradient$`)

func hslToRGB(h, s, l float64) []float64 {
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - float64(l*s)
	}
	p := float64(2*l) - q
	channel := func(t float64) float64 {
		if s == 0 {
			return jsmath.Round(l * 255)
		}
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		x := p
		switch {
		case t < 1.0/6:
			x += float64(float64((q-p)*6) * t)
		case t < 1.0/2:
			x = q
		case t < 2.0/3:
			x += float64(float64((q-p)*(2.0/3-t)) * 6)
		}
		return jsmath.Round(x * 255)
	}
	return []float64{channel(h + 1.0/3), channel(h), channel(h - 1.0/3)}
}

// dropRepeated leaves out declarations that a later one replaces, but for those
// that are there for older browsers. It returns false if there are properties
// that the original may join.
func dropRepeated(style []declaration) ([]declaration, bool) {
	var hasSides, hasFont, hasPartOfFont bool
	later := map[string]int{} // the index in kept
	var kept []declaration
	for _, d := range slices.Backward(style) {
		base := strings.TrimPrefix(d.name, vendor(d.name))
		hasPartOfFont = hasPartOfFont || strings.HasPrefix(base, "font-")
		hasFont = hasFont || base == "font"
		for _, group := range []string{"margin", "padding", "border", "list-style"} {
			if rest, ok := strings.CutPrefix(base, group); ok && (rest == "" || rest[0] == '-') {
				if hasSides {
					return nil, false
				}
				hasSides = true
			}
		}
		switch d.name {
		case "margin", "padding", "border-color", "border-width", "border-style":
			d.value = shortSides(d.value)
		}

		key := d.name + ":" + printValue(d.value)
		if base != "background" {
			special, prefix := names{}, ""
			d.special(d.value, special, &prefix)
			key = d.name + "!" + strings.Join(slices.Sorted(maps.Keys(special)), ",") + "|" + prefix
		}
		i, ok := later[key]
		if ok && d.name != "src" {
			switch base {
			case "cursor", "overflow", "position", "display", "text-align":
				return nil, false // it depends on the value
			}
			if !d.important || kept[i].important {
				continue
			}
			kept[i].name = "" // out
		}
		later[key] = len(kept)
		kept = append(kept, d)
	}
	kept = slices.DeleteFunc(kept, func(d declaration) bool { return d.name == "" })
	slices.Reverse(kept)
	return kept, !(hasFont && hasPartOfFont)
}

// special collects what older browsers may not know.
func (d *declaration) special(values []value, special names, prefix *string) {
	for _, v := range values {
		if *prefix == "" && (v.kind == ident || v.kind == function) {
			*prefix = vendor(v.text)
		}
		switch v.kind {
		case function:
			name := v.text
			if name == "rect" && !slices.ContainsFunc(v.args, func(a value) bool { return a.kind == operator && a.text == "," }) {
				name = "rect-backward"
			}
			special[name+"()"] = true
			d.special(v.args, special, prefix)
		case dimension:
			switch v.unit {
			case "rem", "vw", "vh", "vmin", "vmax", "vm":
				special[v.unit] = true
			}
		}
	}
}

// shortSides leaves out the sides that are as the others are.
func shortSides(values []value) []value {
	if len(values) > 4 || slices.ContainsFunc(values, func(v value) bool { return v.kind == operator || v.kind == quoted || v.kind == url }) {
		return values
	}
	same := func(i, j int) bool { return printValue(values[i:i+1]) == printValue(values[j:j+1]) }
	if len(values) == 4 && same(3, 1) {
		values = values[:3]
	}
	if len(values) == 3 && same(2, 0) {
		values = values[:2]
	}
	if len(values) == 2 && same(1, 0) {
		values = values[:1]
	}
	return values
}

// vendor is the prefix of a name, such as "-webkit-".
func vendor(name string) string {
	if strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "--") {
		if i := strings.IndexByte(name[1:], '-'); i >= 0 {
			return name[:i+2]
		}
	}
	return ""
}

func printStyle(style []declaration) string {
	var b strings.Builder
	for i, d := range style {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(d.name + ":" + printValue(d.value))
		if d.important {
			b.WriteString("!important")
		}
	}
	return b.String()
}

func printValue(values []value) string {
	var b strings.Builder
	p := valuePrinter{b: &b}
	p.print(values)
	return b.String()
}

type valuePrinter struct {
	b    *strings.Builder
	last byte // the kind before
}

// needGap has the kinds that a space has to be before, after each kind. A "-" is
// a number that starts with it, and a ")" the end of a function.
var needGap = map[byte]string{
	ident:      "ifun%d#-",
	hash:       "ifun%d#-",
	dimension:  "ifun%d#-",
	number:     "ifun%d",
	percentage: "f%d-",
	')':        "if%d#-",
}

func (p *valuePrinter) print(values []value) {
	for _, v := range values {
		text := v.text + v.unit
		kind := v.kind
		switch {
		case kind == hash:
			text = "#" + text
		case kind == function:
			text += "("
		case kind != ident && text[0] == '-':
			kind = '-'
		case text[0] == '+':
			kind = 0
		}
		if strings.IndexByte(needGap[p.last], kind) >= 0 {
			p.b.WriteByte(' ')
		}
		p.b.WriteString(text)
		p.last = v.kind
		if v.kind == function {
			p.last = 0
			p.print(v.args)
			p.b.WriteByte(')')
			p.last = ')'
		}
	}
}
