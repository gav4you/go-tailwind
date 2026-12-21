// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's FallbackHandler and
// PrefixHandler (src/properties/prefix_handler.rs) and the values they
// carry: filters (effects.rs), SVG paint (svg.rs), text-shadow (text.rs),
// angles (values/angle.rs), AlphaValue (values/alpha.rs).

package lightningcss

import "strings"

// ---- angles and numbers ----

type angleVal struct {
	V    float32
	Unit string // deg, grad, turn, rad
}

func (a angleVal) ToCSS(p *Printer) { p.WriteAngle(a.V, a.Unit) }
func (a angleVal) isZero() bool     { return a.V == 0 }

// toDeg is Angle::to_degrees.
func (a angleVal) toDeg() float32 {
	switch a.Unit {
	case "grad":
		return a.V * 180 / 200
	case "turn":
		return a.V * 360
	case "rad":
		return a.V * 180 / 3.14159265358979323846
	}
	return a.V
}

func parseAngle(p *Parser, unitlessZero bool) (angleVal, error) {
	if _, err := TryParse(p, func(p *Parser) (*Calc, error) { return parseCalc(p, vtLength) }); err == nil {
		// calc() of angles is not ported (Postiz has none).
		return angleVal{}, errInvalidValue
	}
	tok, err := p.Next()
	if err != nil {
		return angleVal{}, err
	}
	switch tok.Type {
	case TDimension:
		switch u := strings.ToLower(tok.Unit); u {
		case "deg", "grad", "turn", "rad":
			return angleVal{V: tok.Num, Unit: u}, nil
		}
	case TNumber:
		if tok.Num == 0 && unitlessZero {
			return angleVal{V: 0, Unit: "deg"}, nil
		}
	}
	return angleVal{}, errUnexpected(tok)
}

// nopVal is NumberOrPercentage.
type nopVal struct {
	V   float32
	Pct bool
}

func (v nopVal) ToCSS(p *Printer) {
	if v.Pct {
		p.WritePercentage(v.V)
	} else {
		p.WriteNumber(v.V)
	}
}

func parseNOP(p *Parser) (nopVal, error) {
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtNumber) }); err == nil {
		if n.Kind == nCalc {
			return nopVal{}, errInvalidValue
		}
		return nopVal{V: n.V}, nil
	}
	v, err := p.ExpectPercentage()
	return nopVal{V: v, Pct: true}, err
}

// numberVal is CSSNumber.
type numberVal float32

func (v numberVal) ToCSS(p *Printer) { p.WriteNumber(float32(v)) }

func parseCSSNumber(p *Parser) (numberVal, error) {
	n, err := parseNum(p, vtNumber)
	if err != nil {
		return 0, err
	}
	if n.Kind == nCalc {
		return 0, errInvalidValue
	}
	return numberVal(n.V), nil
}

// ---- filters ----

type filterFn struct {
	Name  string // blur, brightness, ..., drop-shadow, url
	Len   Num
	NOP   nopVal
	Angle angleVal
	Drop  dropShadow
	URL   string
}

type dropShadow struct {
	Color      CssColor
	X, Y, Blur Num
}

var zeroPx = Num{Kind: nDim, V: 0, Unit: "px"}

func numEqual(a, b Num) bool {
	pa, pb := &Printer{Minify: true}, &Printer{Minify: true}
	pa.inCalc, pb.inCalc = true, true // compare 0px and 0em as different
	pa.WriteNum(a)
	pb.WriteNum(b)
	return pa.String() == pb.String()
}

func (p *Printer) writeDropShadow(d dropShadow) {
	p.WriteNum(d.X)
	p.WriteByte(' ')
	p.WriteNum(d.Y)
	if !numEqual(d.Blur, zeroPx) {
		p.WriteByte(' ')
		p.WriteNum(d.Blur)
	}
	if d.Color.Kind != colorCurrent {
		p.WriteByte(' ')
		p.WriteColor(d.Color)
	}
}

func parseShadowLengths(p *Parser, n int) ([]Num, error) {
	h, err := parseNum(p, vtLength)
	if err != nil {
		return nil, err
	}
	v, err := parseNum(p, vtLength)
	if err != nil {
		return nil, err
	}
	out := []Num{h, v}
	for len(out) < n {
		x, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLength) })
		if err != nil {
			x = zeroPx
		}
		out = append(out, x)
	}
	return out, nil
}

// parseColorAndLengths is the shared loop of DropShadow/TextShadow::parse.
func parseColorAndLengths(p *Parser, n int) (CssColor, []Num, error) {
	var color *CssColor
	var lengths []Num
	for {
		if lengths == nil {
			if l, err := TryParse(p, func(p *Parser) ([]Num, error) { return parseShadowLengths(p, n) }); err == nil {
				lengths = l
				continue
			}
		}
		if color == nil {
			if c, err := TryParse(p, ParseColor); err == nil {
				color = &c
				continue
			}
		}
		break
	}
	if lengths == nil {
		return CssColor{}, nil, errInvalidValue
	}
	if color == nil {
		return CssColor{Kind: colorCurrent}, lengths, nil
	}
	return *color, lengths, nil
}

func parseFilter(p *Parser) (filterFn, error) {
	if u, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectURL() }); err == nil {
		return filterFn{Name: "url", URL: u}, nil
	}
	f, err := p.ExpectFunction()
	if err != nil {
		return filterFn{}, err
	}
	name := strings.ToLower(f)
	return ParseNestedBlock(p, func(p *Parser) (filterFn, error) {
		switch name {
		case "blur":
			l, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLength) })
			if err != nil {
				l = zeroPx
			}
			return filterFn{Name: name, Len: l}, nil
		case "brightness", "contrast", "grayscale", "invert", "opacity", "saturate", "sepia":
			v, err := TryParse(p, parseNOP)
			if err != nil {
				v = nopVal{V: 1}
			}
			return filterFn{Name: name, NOP: v}, nil
		case "hue-rotate":
			a, err := TryParse(p, func(p *Parser) (angleVal, error) { return parseAngle(p, true) })
			if err != nil {
				a = angleVal{Unit: "deg"}
			}
			return filterFn{Name: name, Angle: a}, nil
		case "drop-shadow":
			c, l, err := parseColorAndLengths(p, 3)
			if err != nil {
				return filterFn{}, err
			}
			return filterFn{Name: name, Drop: dropShadow{Color: c, X: l[0], Y: l[1], Blur: l[2]}}, nil
		}
		return filterFn{}, errInvalidValue
	})
}

type filterList struct {
	None    bool
	Filters []filterFn
}

func (v filterList) ToCSS(p *Printer) {
	if v.None {
		p.WriteString("none")
		return
	}
	for i, f := range v.Filters {
		if i > 0 {
			p.Whitespace()
		}
		switch f.Name {
		case "url":
			p.WriteURL(f.URL)
			continue
		case "blur":
			p.WriteString("blur(")
			if !numEqual(f.Len, zeroPx) {
				p.WriteNum(f.Len)
			}
		case "hue-rotate":
			p.WriteString("hue-rotate(")
			if !f.Angle.isZero() {
				f.Angle.ToCSS(p)
			}
		case "drop-shadow":
			p.WriteString("drop-shadow(")
			p.writeDropShadow(f.Drop)
		default:
			p.WriteString(f.Name)
			p.WriteByte('(')
			if f.NOP.V != 1 {
				f.NOP.ToCSS(p)
			}
		}
		p.WriteByte(')')
	}
}

func parseFilterList(p *Parser) (filterList, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return filterList{None: true}, nil
	}
	var fs []filterFn
	for {
		f, err := TryParse(p, parseFilter)
		if err != nil {
			break
		}
		fs = append(fs, f)
	}
	return filterList{Filters: fs}, nil
}

// ---- SVG paint ----

type svgPaint struct {
	Kind     string // url, color, context-fill, context-stroke, none
	URL      string
	Fallback *Value // nil, kwVal("none") or colorVal
	Color    CssColor
}

func (v svgPaint) ToCSS(p *Printer) {
	switch v.Kind {
	case "url":
		p.WriteURL(v.URL)
		if v.Fallback != nil {
			p.WriteByte(' ')
			(*v.Fallback).ToCSS(p)
		}
	case "color":
		p.WriteColor(v.Color)
	default:
		p.WriteString(v.Kind)
	}
}

func parseSVGPaint(p *Parser) (svgPaint, error) {
	if u, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectURL() }); err == nil {
		v := svgPaint{Kind: "url", URL: u}
		if fb, err := TryParse(p, func(p *Parser) (Value, error) {
			if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
				return kwVal("none"), nil
			}
			c, err := ParseColor(p)
			return colorVal{c}, err
		}); err == nil {
			v.Fallback = &fb
		}
		return v, nil
	}
	if c, err := TryParse(p, ParseColor); err == nil {
		return svgPaint{Kind: "color", Color: c}, nil
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return svgPaint{}, err
	}
	switch l := strings.ToLower(id); l {
	case "context-fill", "context-stroke", "none":
		return svgPaint{Kind: l}, nil
	}
	return svgPaint{}, errInvalidValue
}

// ---- text-shadow ----

type textShadow struct {
	Color              CssColor
	X, Y, Blur, Spread Num
}

type textShadowList []textShadow

func (l textShadowList) ToCSS(p *Printer) {
	for i, s := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		p.WriteNum(s.X)
		p.WriteByte(' ')
		p.WriteNum(s.Y)
		if !numEqual(s.Blur, zeroPx) || !numEqual(s.Spread, zeroPx) {
			p.WriteByte(' ')
			p.WriteNum(s.Blur)
			if !numEqual(s.Spread, zeroPx) {
				p.WriteByte(' ')
				p.WriteNum(s.Spread)
			}
		}
		if s.Color.Kind != colorCurrent {
			p.WriteByte(' ')
			p.WriteColor(s.Color)
		}
	}
}

func parseTextShadow(p *Parser) (textShadow, error) {
	c, l, err := parseColorAndLengths(p, 4)
	if err != nil {
		return textShadow{}, err
	}
	return textShadow{Color: c, X: l[0], Y: l[1], Blur: l[2], Spread: l[3]}, nil
}

// ---- fallback handler ----

var fallbackProps = map[string]bool{
	"color": true, "text-shadow": true, "filter": true, "backdrop-filter": true,
	"fill": true, "stroke": true, "caret-color": true, "caret": true,
}

var fallbackFeature = map[string]string{"filter": "Filter", "backdrop-filter": "BackdropFilter"}

type fallbackHandler struct{ index map[string]int }

func (h *fallbackHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !fallbackProps[name] {
		return false
	}
	if h.index == nil {
		h.index = map[string]int{}
	}
	if pr.Value != nil {
		np := *pr
		if f, ok := fallbackFeature[name]; ok {
			np.ID.Prefix = ctx.targets.Prefixes(np.ID.Prefix, f)
		}
		// get_fallbacks: only needed for colours the targets lack (lab(),
		// color(), ...), which Postiz does not use.
		i, seen := h.index[name]
		if !seen || !valueCompatible(np.Value, ctx.targets) {
			h.index[name] = len(*dest)
			*dest = append(*dest, np)
		} else {
			(*dest)[i] = np
		}
		return true
	}
	if pr.Unparsed {
		np := *pr
		if f, ok := fallbackFeature[name]; ok && np.ID.Prefix.Contains(PrefixNone) {
			np.ID.Prefix = ctx.targets.Prefixes(np.ID.Prefix.OrNone(), f)
		}
		if i, seen := h.index[name]; seen {
			(*dest)[i] = np
		} else {
			h.index[name] = len(*dest)
			*dest = append(*dest, np)
		}
		return true
	}
	return false
}

func (h *fallbackHandler) finalize(dest *[]Property, ctx *handlerContext) { h.index = nil }

// ---- prefix handler ----

var prefixHandlerFeature = map[string]string{
	"transform-origin": "TransformOrigin", "transform-style": "TransformStyle", "backface-visibility": "BackfaceVisibility",
	"perspective": "Perspective", "perspective-origin": "PerspectiveOrigin", "box-sizing": "BoxSizing", "tab-size": "TabSize",
	"hyphens": "Hyphens", "text-align-last": "TextAlignLast", "text-decoration-skip-ink": "TextDecorationSkipInk",
	"text-overflow": "TextOverflow", "user-select": "UserSelect", "appearance": "Appearance", "clip-path": "ClipPath",
	"box-decoration-break": "BoxDecorationBreak", "text-size-adjust": "TextSizeAdjust", "print-color-adjust": "PrintColorAdjust",
}

type prefixHandler struct{ index map[string]int }

func (h *prefixHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	feature, ok := prefixHandlerFeature[name]
	if !ok || pr.Value == nil {
		return false
	}
	if h.index == nil {
		h.index = map[string]int{}
	}
	prefix := pr.ID.Prefix
	if i, seen := h.index[name]; seen && i < len(*dest) {
		cur := &(*dest)[i]
		if cur.typed(name) && (valuesEqual(cur.Value, pr.Value) || cur.ID.Prefix.Contains(prefix)) {
			cur.Value = pr.Value
			cur.ID.Prefix = ctx.targets.Prefixes(cur.ID.Prefix|prefix, feature)
			return true
		}
	}
	np := *pr
	np.ID.Prefix = ctx.targets.Prefixes(prefix, feature)
	h.index[name] = len(*dest)
	*dest = append(*dest, np)
	return true
}

func (h *prefixHandler) finalize(dest *[]Property, ctx *handlerContext) {}

func init() {
	color := func(p *Parser, _ PropertyID) (Value, error) {
		c, err := ParseColor(p)
		return colorVal{c}, err
	}
	reg("color background-color border-top-color border-bottom-color border-left-color border-right-color "+
		"border-block-start-color border-block-end-color border-inline-start-color border-inline-end-color "+
		"outline-color text-decoration-color text-emphasis-color", color)
	reg("caret-color accent-color", func(p *Parser, _ PropertyID) (Value, error) {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto") }) == nil {
			return kwVal("auto"), nil
		}
		return color(p, PropertyID{})
	})
	reg("fill stroke", func(p *Parser, _ PropertyID) (Value, error) { return parseSVGPaint(p) })
	reg("filter backdrop-filter", func(p *Parser, _ PropertyID) (Value, error) { return parseFilterList(p) })
	reg("text-shadow", func(p *Parser, _ PropertyID) (Value, error) {
		l, err := ParseCommaSeparated(p, parseTextShadow)
		return textShadowList(l), err
	})
	reg("opacity fill-opacity stroke-opacity", func(p *Parser, _ PropertyID) (Value, error) {
		v, err := parseNOP(p)
		return numberVal(v.V), err
	})
	reg("flex-grow flex-shrink", func(p *Parser, _ PropertyID) (Value, error) { return parseCSSNumber(p) })
	reg("order", func(p *Parser, _ PropertyID) (Value, error) { return parseInteger(p) })
	// Keyword-only properties: the value is one enum_property! keyword.
	for name, enum := range map[string]string{
		"visibility": "Visibility", "box-sizing": "BoxSizing", "text-overflow": "TextOverflow", "white-space": "WhiteSpace",
		"word-break": "WordBreak", "overflow-wrap": "OverflowWrap", "word-wrap": "OverflowWrap", "text-align": "TextAlign",
		"resize": "Resize", "backface-visibility": "BackfaceVisibility", "direction": "Direction", "unicode-bidi": "UnicodeBidi",
		"stroke-linecap": "StrokeLinecap", "stroke-linejoin": "StrokeLinejoin", "box-decoration-break": "BoxDecorationBreak",
		"user-select": "UserSelect", "mix-blend-mode": "BlendMode", "transform-style": "TransformStyle",
		"hyphens": "Hyphens", "print-color-adjust": "PrintColorAdjust", "text-align-last": "TextAlignLast",
		"line-break": "LineBreak", "text-justify": "TextJustify", "caret-shape": "CaretShape", "fill-rule": "FillRule", "clip-rule": "FillRule",
		"text-decoration-skip-ink": "TextDecorationSkipInk",
	} {
		enum := enum
		if _, ok := propTable[name]; !ok {
			continue
		}
		reg(name, func(p *Parser, _ PropertyID) (Value, error) {
			s, err := parseEnum(p, enum)
			return kwVal(s), err
		})
	}
}

// ---- color-scheme (src/properties/ui.rs ColorSchemeHandler) ----

const (
	csLight = 1 << iota
	csDark
	csOnly
)

type colorSchemeVal uint8

func (c colorSchemeVal) ToCSS(p *Printer) {
	if c == 0 {
		p.WriteString("normal")
		return
	}
	if c&csLight != 0 {
		p.WriteString("light")
		if c&csDark != 0 {
			p.WriteByte(' ')
		}
	}
	if c&csDark != 0 {
		p.WriteString("dark")
	}
	if c&csOnly != 0 {
		if c&(csLight|csDark) == 0 {
			p.WriteString("only")
			return
		}
		p.WriteString(" only")
	}
}

func parseColorScheme(p *Parser) (colorSchemeVal, error) {
	kw := func(s string) bool { return p.Try(func(p *Parser) error { return p.ExpectIdentMatching(s) }) == nil }
	if kw("normal") {
		return 0, nil
	}
	var r colorSchemeVal
	if kw("only") {
		r |= csOnly
	}
	for {
		if kw("light") {
			r |= csLight
			continue
		}
		if kw("dark") {
			r |= csDark
			continue
		}
		break
	}
	if r&csOnly == 0 && kw("only") {
		r |= csOnly
	}
	if r == 0 {
		return 0, errInvalidValue
	}
	return r, nil
}

func defineVar(name string, tok Token) Property {
	return Property{ID: PropertyID{Name: name}, Tokens: TokenList{{Kind: tovToken, Tok: tok}}}
}

type colorSchemeHandler struct{}

func (colorSchemeHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	if pr.propName() != "color-scheme" || pr.Value == nil {
		return false
	}
	c := pr.Value.(colorSchemeVal)
	if ctx.targets.ShouldCompile("LightDark", FeatLightDark) {
		ws, initial := Token{Type: TWhiteSpace, Value: " "}, Token{Type: TIdent, Value: "initial"}
		switch {
		case c&csLight != 0:
			*dest = append(*dest, defineVar("--lightningcss-light", initial), defineVar("--lightningcss-dark", ws))
			if c&csDark != 0 {
				// context.add_dark_rule (a prefers-color-scheme:dark rule) is not ported.
				panic("lightningcss: color-scheme: light dark needs add_dark_rule, which is not ported")
			}
		case c&csDark != 0:
			*dest = append(*dest, defineVar("--lightningcss-light", ws), defineVar("--lightningcss-dark", initial))
		}
	}
	*dest = append(*dest, *pr)
	return true
}

func (colorSchemeHandler) finalize(dest *[]Property, ctx *handlerContext) {}

// aspectRatioVal is AspectRatio (src/properties/size.rs) with Ratio
// (src/values/ratio.rs).
type aspectRatioVal struct {
	Auto     bool
	HasRatio bool
	A, B     float32
}

func (v aspectRatioVal) ToCSS(p *Printer) {
	if v.Auto {
		p.WriteString("auto")
	}
	if v.HasRatio {
		if v.Auto {
			p.WriteByte(' ')
		}
		p.WriteNumber(v.A)
		if v.B != 1 {
			p.Delim('/', true)
			p.WriteNumber(v.B)
		}
	}
}

func parseAspectRatio(p *Parser) (aspectRatioVal, error) {
	kw := func() bool { return p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto") }) == nil }
	v := aspectRatioVal{Auto: kw()}
	type ratio [2]float32
	if r, err := TryParse(p, func(p *Parser) (ratio, error) {
		a, err := parseCSSNumber(p)
		if err != nil {
			return ratio{}, err
		}
		b := numberVal(1)
		if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
			if b, err = parseCSSNumber(p); err != nil {
				return ratio{}, err
			}
		}
		return ratio{float32(a), float32(b)}, nil
	}); err == nil {
		v.HasRatio, v.A, v.B = true, r[0], r[1]
	}
	if !v.Auto {
		v.Auto = kw()
	}
	if !v.Auto && !v.HasRatio {
		return v, errInvalidValue
	}
	return v, nil
}

func init() {
	reg("color-scheme", func(p *Parser, _ PropertyID) (Value, error) { return parseColorScheme(p) })
	reg("aspect-ratio", func(p *Parser, _ PropertyID) (Value, error) { return parseAspectRatio(p) })
}

// appearanceVal is Appearance (src/properties/ui.rs): a known keyword,
// lower-cased, or a non-standard ident written as given.
type appearanceVal string

func (v appearanceVal) ToCSS(p *Printer) { p.WriteString(string(v)) }

func init() {
	known := map[string]bool{}
	for _, k := range strings.Fields("none auto textfield menulist-button button checkbox listbox menulist meter " +
		"progress-bar push-button radio searchfield slider-horizontal square-button textarea") {
		known[k] = true
	}
	reg("appearance", func(p *Parser, _ PropertyID) (Value, error) {
		id, err := p.ExpectIdent()
		if err != nil {
			return nil, err
		}
		if l := strings.ToLower(id); known[l] {
			return appearanceVal(l), nil
		}
		return appearanceVal(id), nil
	})
}

// clipPathVal is ClipPath (src/properties/masking.rs) with the polygon()
// basic shape (src/values/shape.rs). inset(), circle() and ellipse() are
// not ported; they stay unparsed.
type clipPathVal struct {
	Kind     string // none, url, shape, box
	URL      string
	FillRule string
	Points   [][2]Num
	Box      string
}

func (v clipPathVal) ToCSS(p *Printer) {
	switch v.Kind {
	case "none":
		p.WriteString("none")
	case "url":
		p.WriteURL(v.URL)
	case "box":
		p.WriteString(v.Box)
	default:
		p.WriteString("polygon(")
		if v.FillRule != "nonzero" {
			p.WriteString(v.FillRule)
			p.Delim(',', false)
		}
		for i, pt := range v.Points {
			if i > 0 {
				p.Delim(',', false)
			}
			p.WriteNum(pt[0])
			p.WriteByte(' ')
			p.WriteNum(pt[1])
		}
		p.WriteByte(')')
		if v.Box != "border-box" {
			p.WriteByte(' ')
			p.WriteString(v.Box)
		}
	}
}

func parsePolygon(p *Parser) (clipPathVal, error) {
	if err := p.ExpectFunctionMatching("polygon"); err != nil {
		return clipPathVal{}, err
	}
	return ParseNestedBlock(p, func(p *Parser) (clipPathVal, error) {
		v := clipPathVal{Kind: "shape", FillRule: "nonzero"}
		if fr, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "FillRule") }); err == nil {
			v.FillRule = fr
			if err := p.ExpectComma(); err != nil {
				return v, err
			}
		}
		pts, err := ParseCommaSeparated(p, func(p *Parser) ([2]Num, error) {
			x, err := parseNum(p, vtLengthPct)
			if err != nil {
				return [2]Num{}, err
			}
			y, err := parseNum(p, vtLengthPct)
			return [2]Num{x, y}, err
		})
		v.Points = pts
		return v, err
	})
}

func parseClipPath(p *Parser) (clipPathVal, error) {
	geom := func(p *Parser) (string, error) { return parseEnum(p, "GeometryBox") }
	if u, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectURL() }); err == nil {
		return clipPathVal{Kind: "url", URL: u}, nil
	}
	if v, err := TryParse(p, parsePolygon); err == nil {
		v.Box = "border-box"
		if b, err := TryParse(p, geom); err == nil {
			v.Box = b
		}
		return v, nil
	}
	if b, err := TryParse(p, geom); err == nil {
		if v, err := TryParse(p, parsePolygon); err == nil {
			v.Box = b
			return v, nil
		}
		return clipPathVal{Kind: "box", Box: b}, nil
	}
	if err := p.ExpectIdentMatching("none"); err != nil {
		return clipPathVal{}, err
	}
	return clipPathVal{Kind: "none"}, nil
}

// lengthOrNumber is LengthOrNumber (tab-size): a number first, then a length.
func parseLengthOrNumber(p *Parser) (Value, error) {
	if n, err := TryParse(p, parseCSSNumber); err == nil {
		return n, nil
	}
	n, err := parseNum(p, vtLength)
	return numVal{N: n}, err
}

func init() {
	reg("clip-path", func(p *Parser, _ PropertyID) (Value, error) { return parseClipPath(p) })
	reg("tab-size", func(p *Parser, _ PropertyID) (Value, error) { return parseLengthOrNumber(p) })
}

// cursorVal is Cursor (src/properties/ui.rs): url() images with optional
// hotspots, then a keyword.
type cursorImage struct {
	URL  string
	Hot  bool
	X, Y float32
}

type cursorVal struct {
	Images  []cursorImage
	Keyword string
}

func (v cursorVal) ToCSS(p *Printer) {
	for _, im := range v.Images {
		p.WriteURL(im.URL)
		if im.Hot {
			p.WriteByte(' ')
			p.WriteNumber(im.X)
			p.WriteByte(' ')
			p.WriteNumber(im.Y)
		}
		p.Delim(',', false)
	}
	p.WriteString(v.Keyword)
}

func parseCursor(p *Parser) (cursorVal, error) {
	var v cursorVal
	for {
		im, err := TryParse(p, func(p *Parser) (cursorImage, error) {
			u, err := p.ExpectURL()
			if err != nil {
				return cursorImage{}, err
			}
			im := cursorImage{URL: u}
			if x, err := TryParse(p, parseCSSNumber); err == nil {
				y, err := parseCSSNumber(p)
				if err != nil {
					return im, err
				}
				im.Hot, im.X, im.Y = true, float32(x), float32(y)
			}
			return im, nil
		})
		if err != nil {
			break
		}
		v.Images = append(v.Images, im)
		if err := p.ExpectComma(); err != nil {
			return v, err
		}
	}
	kw, err := parseEnum(p, "CursorKeyword")
	v.Keyword = kw
	return v, err
}

func init() {
	reg("cursor", func(p *Parser, _ PropertyID) (Value, error) { return parseCursor(p) })
}
