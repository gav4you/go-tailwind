// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Typed property values: the Go side of lightningcss 1.0.0-alpha.72's value
// types (src/values, src/properties). Keyword enums come from
// data/enums.json (every enum_property! of the crate).

package lightningcss

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed data/enums.json
var enumsJSON []byte

// enumsData is data/enums.json, made by reference/export-lightningcss-tables.cjs
// from the crates' sources: every keyword list the port uses comes from it.
type enumsData struct {
	Digest      string              `json:"digest"`
	Enums       map[string][]string `json:"enums"`
	LengthUnits map[string]string   `json:"lengthUnits"`
	NamedColors map[string][3]uint8 `json:"namedColors"`
	ShortColors map[string]string   `json:"shortColorNames"`
}

// enumsFile returns what is in data/enums.json. Like the other tables in data/, it
// is read when it is first asked for: programs that minify nothing would wait for
// it longer than for all else when they start.
var enumsFile = sync.OnceValue(func() *enumsData {
	d := &enumsData{}
	if err := json.Unmarshal(enumsJSON, d); err != nil {
		panic(err)
	}
	return d
})

// enumList is one generated keyword list, in source order.
func enumList(name string) []string {
	l, ok := enumsFile().Enums[name]
	if !ok {
		panic("lightningcss: no list " + name + " in data/enums.json")
	}
	return l
}

var enumTable = sync.OnceValue(func() map[string]map[string]bool {
	t := map[string]map[string]bool{}
	for k, vs := range enumsFile().Enums {
		m := map[string]bool{}
		for _, v := range vs {
			m[v] = true
		}
		t[k] = m
	}
	return t
})

// parseEnum reads one keyword of the enum_property! enum name.
func parseEnum(p *Parser, name string) (string, error) {
	set := enumTable()[name]
	if set == nil {
		panic("lightningcss: unknown enum " + name)
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return "", err
	}
	l := toLower(id)
	if set[l] {
		return l, nil
	}
	return "", errInvalidValue
}

// enumParser is parseEnum as a parser of the enum.
func enumParser(name string) func(*Parser) (string, error) {
	return func(p *Parser) (string, error) { return parseEnum(p, name) }
}

// parseEitherOrder reads two optional values, in either order. A value that is
// not there is nil.
func parseEitherOrder[A, B any](p *Parser, parseA func(*Parser) (A, error), parseB func(*Parser) (B, error)) (a *A, b *B) {
	readA := func() {
		if v, err := TryParse(p, parseA); err == nil {
			a = &v
		}
	}
	readA()
	if v, err := TryParse(p, parseB); err == nil {
		b = &v
		if a == nil {
			readA()
		}
	}
	return a, b
}

// valueOr is *v, or def without a value.
func valueOr[T any](v *T, def T) T {
	if v == nil {
		return def
	}
	return *v
}

func isEnum(name, kw string) bool { return enumTable()[name][toLower(kw)] }

// compatValue is a Value with IsCompatible.
type compatValue interface {
	compatible(t Targets) bool
}

func valueCompatible(v Value, t Targets) bool {
	if t.Browsers == nil {
		return true
	}
	if c, ok := v.(compatValue); ok {
		return c.compatible(t)
	}
	return true
}

func valueKey(v Value) string {
	if v == nil {
		return ""
	}
	p := &Printer{Minify: true}
	v.ToCSS(p)
	return p.String()
}

// ---- simple value types ----

type kwVal string

func (k kwVal) ToCSS(p *Printer) { p.WriteString(string(k)) }

// identVal is a CustomIdent (printed with escaping).
type identVal string

func (k identVal) ToCSS(p *Printer) { p.WriteIdent(string(k)) }

// stringVal is a CSSString.
type stringVal string

func (s stringVal) ToCSS(p *Printer) { serializeString(&p.Builder, string(s)) }

type numVal struct{ N Num }

func (v numVal) ToCSS(p *Printer)              { p.WriteNum(v.N) }
func (v numVal) compatible(t Targets) bool     { return numCompatible(v.N, t) }
func (v numVal) isZero() bool                  { return v.N.isZero() }
func newNumVal(n Num) numVal                   { return numVal{N: n} }
func (v numVal) withNum(f func(Num) Num) Value { return numVal{N: f(v.N)} }

// unitFeatures: length unit -> the compat feature it needs (define_length_units!).
var unitFeatures = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	for u, f := range enumsFile().LengthUnits {
		if f != "" {
			m[u] = f
		}
	}
	return m
})

func numCompatible(n Num, t Targets) bool {
	if t.Browsers == nil {
		return true
	}
	switch n.Kind {
	case nDim:
		if f, ok := unitFeatures()[n.Unit]; ok {
			return t.IsCompatible(f)
		}
		return true
	case nCalc:
		return calcCompatible(n.Calc, t)
	}
	return true
}

// mathFnFeatures are the compat features of the MathFunctions other than
// calc().
var mathFnFeatures = map[calcKind]string{
	cMin: "MinFunction", cMax: "MaxFunction", cClamp: "ClampFunction",
	cRound: "RoundFunction", cRem: "RemFunction", cMod: "ModFunction",
	cAbs: "AbsFunction", cSign: "SignFunction", cHypot: "HypotFunction",
}

func calcCompatible(c *Calc, t Targets) bool {
	switch c.Kind {
	case cSum:
		return calcCompatible(c.A, t) && calcCompatible(c.B, t)
	case cProduct:
		return calcCompatible(c.A, t)
	case cFunction:
		return t.IsCompatible("CalcFunction") && calcCompatible(c.A, t)
	case cNumber:
		return true
	case cValue:
		return numCompatible(*c.Val, t)
	default:
		if !t.IsCompatible(mathFnFeatures[c.Kind]) {
			return false
		}
		for _, a := range c.Args {
			if !calcCompatible(a, t) {
				return false
			}
		}
		return true
	}
}

// lpaVal is LengthPercentageOrAuto.
type lpaVal struct {
	Auto bool
	N    Num
}

func (v lpaVal) ToCSS(p *Printer) {
	if v.Auto {
		p.WriteString("auto")
		return
	}
	p.WriteNum(v.N)
}

func (v lpaVal) compatible(t Targets) bool { return v.Auto || numCompatible(v.N, t) }

func parseLPA(p *Parser) (lpaVal, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto") }) == nil {
		return lpaVal{Auto: true}, nil
	}
	n, err := parseNum(p, vtLengthPct)
	return lpaVal{N: n}, err
}

// rectVal is Rect<T> (margin, padding, inset, border-color, ...).
type rectVal [4]Value

func (r rectVal) ToCSS(p *Printer) {
	r[0].ToCSS(p)
	sameV := valuesEqual(r[0], r[2])
	sameH := valuesEqual(r[1], r[3])
	if sameV && sameH && valuesEqual(r[0], r[1]) {
		return
	}
	p.WriteByte(' ')
	r[1].ToCSS(p)
	if sameV && sameH {
		return
	}
	p.WriteByte(' ')
	r[2].ToCSS(p)
	if sameH {
		return
	}
	p.WriteByte(' ')
	r[3].ToCSS(p)
}

func (r rectVal) compatible(t Targets) bool {
	for _, v := range r {
		if !valueCompatible(v, t) {
			return false
		}
	}
	return true
}

func (r rectVal) necessaryFallbacks(t Targets) colorFallback {
	var kinds colorFallback
	for _, v := range r {
		kinds |= necessaryFallbacks(v, t)
	}
	return kinds
}

func (r rectVal) fallback(kind colorFallback) Value {
	for i, v := range r {
		r[i] = withFallback(v, kind)
	}
	return r
}

func parseRect(p *Parser, f func(*Parser) (Value, error)) (rectVal, error) {
	first, err := f(p)
	if err != nil {
		return rectVal{}, err
	}
	second, err := TryParse(p, f)
	if err != nil {
		return rectVal{first, first, first, first}, nil
	}
	third, err := TryParse(p, f)
	if err != nil {
		return rectVal{first, second, first, second}, nil
	}
	fourth, err := TryParse(p, f)
	if err != nil {
		return rectVal{first, second, third, second}, nil
	}
	return rectVal{first, second, third, fourth}, nil
}

// sizeVal is Size / MaxSize.
type sizeVal struct {
	Kw string // auto, none, contain, min-content, max-content, fit-content, stretch, fit-content(), "" = length
	VP VendorPrefix
	N  Num
}

func (v sizeVal) ToCSS(p *Printer) {
	switch v.Kw {
	case "":
		p.WriteNum(v.N)
	case "fit-content()":
		p.WriteString("fit-content(")
		p.WriteNum(v.N)
		p.WriteByte(')')
	case "stretch":
		switch v.VP {
		case PrefixWebKit:
			p.WriteString("-webkit-fill-available")
		case PrefixMoz:
			p.WriteString("-moz-available")
		default:
			p.WriteString("stretch")
		}
	case "min-content", "max-content", "fit-content":
		p.WriteString(v.VP.String())
		p.WriteString(v.Kw)
	default:
		p.WriteString(v.Kw)
	}
}

func (v sizeVal) compatible(t Targets) bool {
	switch v.Kw {
	case "":
		return numCompatible(v.N, t)
	case "min-content":
		return t.IsCompatible("MinContentSize")
	case "max-content":
		return t.IsCompatible("MaxContentSize")
	case "fit-content":
		return t.IsCompatible("FitContentSize")
	case "fit-content()":
		return t.IsCompatible("FitContentFunctionSize") && numCompatible(v.N, t)
	case "stretch":
		if v.VP == PrefixNone {
			return t.IsCompatible("StretchSize")
		}
		return t.IsCompatible("WebkitFillAvailableSize")
	case "contain":
		return false
	}
	return true
}

func parseSize(p *Parser, max bool) (sizeVal, error) {
	if v, err := TryParse(p, func(p *Parser) (sizeVal, error) {
		id, err := p.ExpectIdent()
		if err != nil {
			return sizeVal{}, err
		}
		switch toLower(id) {
		case "auto":
			if max {
				return sizeVal{}, errInvalidValue
			}
			return sizeVal{Kw: "auto"}, nil
		case "none":
			if !max {
				return sizeVal{}, errInvalidValue
			}
			return sizeVal{Kw: "none"}, nil
		case "min-content":
			return sizeVal{Kw: "min-content", VP: PrefixNone}, nil
		case "-webkit-min-content":
			return sizeVal{Kw: "min-content", VP: PrefixWebKit}, nil
		case "-moz-min-content":
			return sizeVal{Kw: "min-content", VP: PrefixMoz}, nil
		case "max-content":
			return sizeVal{Kw: "max-content", VP: PrefixNone}, nil
		case "-webkit-max-content":
			return sizeVal{Kw: "max-content", VP: PrefixWebKit}, nil
		case "-moz-max-content":
			return sizeVal{Kw: "max-content", VP: PrefixMoz}, nil
		case "stretch":
			return sizeVal{Kw: "stretch", VP: PrefixNone}, nil
		case "-webkit-fill-available":
			return sizeVal{Kw: "stretch", VP: PrefixWebKit}, nil
		case "-moz-available":
			return sizeVal{Kw: "stretch", VP: PrefixMoz}, nil
		case "fit-content":
			return sizeVal{Kw: "fit-content", VP: PrefixNone}, nil
		case "-webkit-fit-content":
			return sizeVal{Kw: "fit-content", VP: PrefixWebKit}, nil
		case "-moz-fit-content":
			return sizeVal{Kw: "fit-content", VP: PrefixMoz}, nil
		case "contain":
			return sizeVal{Kw: "contain"}, nil
		}
		return sizeVal{}, errInvalidValue
	}); err == nil {
		return v, nil
	}
	if n, err := TryParse(p, func(p *Parser) (Num, error) {
		if err := p.ExpectFunctionMatching("fit-content"); err != nil {
			return Num{}, err
		}
		return ParseNestedBlock(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) })
	}); err == nil {
		return sizeVal{Kw: "fit-content()", N: n}, nil
	}
	n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) })
	return sizeVal{N: n}, err
}

// colorVal is CssColor.
type colorVal struct{ C CssColor }

func (v colorVal) ToCSS(p *Printer) { p.WriteColor(v.C) }

func (v colorVal) compatible(t Targets) bool                  { return v.C.compatible(t) }
func (v colorVal) necessaryFallbacks(t Targets) colorFallback { return v.C.necessaryFallbacks(t) }
func (v colorVal) fallback(kind colorFallback) Value          { return colorVal{v.C.fallback(kind)} }

// ---- colour fallbacks ----

// fallbackValue is a Value that can hold colours.
type fallbackValue interface {
	Value
	// necessaryFallbacks is CssColor's for all the colours together.
	necessaryFallbacks(t Targets) colorFallback
	// fallback is the value with its colours in an older syntax.
	fallback(kind colorFallback) Value
}

// necessaryFallbacks is empty for a value without colours.
func necessaryFallbacks(v Value, t Targets) colorFallback {
	switch v := v.(type) {
	case fallbackValue:
		return v.necessaryFallbacks(t)
	case imageLayer:
		return v.layerImage().necessaryFallbacks(t)
	}
	return 0
}

// withFallback leaves a value without colours as it is.
func withFallback(v Value, kind colorFallback) Value {
	switch v := v.(type) {
	case fallbackValue:
		return v.fallback(kind)
	case imageLayer:
		return v.withImage(v.layerImage().fallback(kind).(imageV))
	}
	return v
}

// valueFallbacks is FallbackValues::get_fallbacks: the values to declare
// before v for browsers that lack the syntax of its colours or want a vendor
// prefix on its gradients, and v itself in the newest syntax that the targets
// need.
func valueFallbacks(v Value, t Targets) (older []Value, newest Value) {
	kinds, prefixes := necessaryFallbacks(v, t), necessaryPrefixes(v, t)
	rgb := v
	if kinds&fallbackRGB != 0 {
		rgb = withFallback(v, fallbackRGB)
	}
	// Browsers with prefixed gradients know no newer colours.
	for _, vp := range [...]VendorPrefix{PrefixWebKit, PrefixMoz, PrefixO} {
		if prefixes.Contains(vp) {
			older = append(older, withPrefix(rgb, vp))
		}
	}
	if n := len(older); n > 0 && !prefixes.Contains(PrefixNone) {
		// Only prefixed gradients: the last copy takes the place of v.
		return older[:n-1], older[n-1]
	}
	if kinds&fallbackRGB != 0 {
		older = append(older, rgb)
	}
	if kinds&fallbackP3 != 0 {
		older = append(older, withFallback(v, fallbackP3))
	}
	if kinds&fallbackLAB != 0 {
		v = withFallback(v, fallbackLAB)
	}
	return older, v
}

// appendFallbacks declares the older values of valueFallbacks and returns the
// newest, which the caller declares after them.
func appendFallbacks(dest *[]Property, id PropertyID, v Value, t Targets) Value {
	older, newest := valueFallbacks(v, t)
	for _, f := range older {
		*dest = append(*dest, Property{ID: id, Value: f})
	}
	return newest
}

// ---- registration ----

func reg(names string, f func(p *Parser, id PropertyID) (Value, error)) {
	for _, n := range strings.Fields(names) {
		typedParsers[n] = f
	}
}

func init() {
	lpa := func(p *Parser, _ PropertyID) (Value, error) { return parseLPA(p) }
	reg("margin-top margin-bottom margin-left margin-right margin-block-start margin-block-end margin-inline-start margin-inline-end "+
		"padding-top padding-bottom padding-left padding-right padding-block-start padding-block-end padding-inline-start padding-inline-end "+
		"scroll-margin-top scroll-margin-bottom scroll-margin-left scroll-margin-right scroll-margin-block-start scroll-margin-block-end scroll-margin-inline-start scroll-margin-inline-end "+
		"scroll-padding-top scroll-padding-bottom scroll-padding-left scroll-padding-right scroll-padding-block-start scroll-padding-block-end scroll-padding-inline-start scroll-padding-inline-end "+
		"top bottom left right inset-block-start inset-block-end inset-inline-start inset-inline-end", lpa)
	rect := func(p *Parser, _ PropertyID) (Value, error) {
		return parseRect(p, func(p *Parser) (Value, error) { return parseLPA(p) })
	}
	reg("margin padding scroll-margin scroll-padding inset", rect)
	pair := func(p *Parser, _ PropertyID) (Value, error) {
		a, err := parseLPA(p)
		if err != nil {
			return nil, err
		}
		b, err := TryParse(p, parseLPA)
		if err != nil {
			b = a
		}
		return pairVal{a, b}, nil
	}
	reg("margin-block margin-inline padding-block padding-inline scroll-margin-block scroll-margin-inline scroll-padding-block scroll-padding-inline inset-block inset-inline", pair)
	reg("width height min-width min-height block-size inline-size min-block-size min-inline-size", func(p *Parser, _ PropertyID) (Value, error) { return parseSize(p, false) })
	reg("max-width max-height max-block-size max-inline-size", func(p *Parser, _ PropertyID) (Value, error) { return parseSize(p, true) })
}

// pairVal is a two-value logical shorthand (margin-block: start end).
type pairVal [2]Value

func (v pairVal) ToCSS(p *Printer) {
	v[0].ToCSS(p)
	if !valuesEqual(v[0], v[1]) {
		p.WriteByte(' ')
		v[1].ToCSS(p)
	}
}

func (v pairVal) compatible(t Targets) bool {
	return valueCompatible(v[0], t) && valueCompatible(v[1], t)
}

func (v pairVal) necessaryFallbacks(t Targets) colorFallback {
	return necessaryFallbacks(v[0], t) | necessaryFallbacks(v[1], t)
}

func (v pairVal) fallback(kind colorFallback) Value {
	return pairVal{withFallback(v[0], kind), withFallback(v[1], kind)}
}
