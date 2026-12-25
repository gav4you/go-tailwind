// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/font.rs.

package lightningcss

import "strings"

// fontWeight: Weight(number) | normal | bold | bolder | lighter.
type fontWeight struct {
	Kw string // "" when numeric
	N  float32
}

func (w fontWeight) ToCSS(p *Printer) {
	switch w.Kw {
	case "":
		p.WriteNumber(w.N)
	case "normal":
		if p.Minify {
			p.WriteString("400")
		} else {
			p.WriteString("normal")
		}
	case "bold":
		if p.Minify {
			p.WriteString("700")
		} else {
			p.WriteString("bold")
		}
	default:
		p.WriteString(w.Kw)
	}
}

func (w fontWeight) compatible(t Targets) bool {
	if w.Kw == "" && !(w.N >= 100 && w.N <= 900 && float32(int(w.N/100))*100 == w.N) {
		return t.IsCompatible("FontWeightNumber")
	}
	return true
}

func parseFontWeight(p *Parser) (fontWeight, error) {
	if n, err := TryParse(p, parseCSSNumber); err == nil {
		return fontWeight{N: float32(n)}, nil
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return fontWeight{}, err
	}
	switch l := toLower(id); l {
	case "normal", "bold", "bolder", "lighter":
		return fontWeight{Kw: l}, nil
	}
	return fontWeight{}, errInvalidValue
}

// fontSize: Length(LengthPercentage) | absolute keyword | relative keyword.
type fontSize struct {
	Kw string
	N  Num
}

func (s fontSize) ToCSS(p *Printer) {
	if s.Kw != "" {
		p.WriteString(s.Kw)
		return
	}
	p.WriteNum(s.N)
}

func (s fontSize) compatible(t Targets) bool {
	switch {
	case s.Kw == "xxx-large":
		return t.IsCompatible("FontSizeXXXLarge")
	case s.Kw != "":
		return true
	case s.N.Kind == nDim && s.N.Unit == "rem":
		return t.IsCompatible("FontSizeRem")
	}
	return numCompatible(s.N, t)
}

func parseFontSize(p *Parser) (fontSize, error) {
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		return fontSize{N: n}, nil
	}
	if k, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "AbsoluteFontSize") }); err == nil {
		return fontSize{Kw: k}, nil
	}
	k, err := parseEnum(p, "RelativeFontSize")
	return fontSize{Kw: k}, err
}

// fontStretch: keyword | percentage. Minified output is always a percentage.
type fontStretch struct {
	Kw  string
	Pct float32
}

var stretchPct = map[string]float32{"ultra-condensed": 0.5, "extra-condensed": 0.625, "condensed": 0.75, "semi-condensed": 0.875,
	"normal": 1, "semi-expanded": 1.125, "expanded": 1.25, "extra-expanded": 1.5, "ultra-expanded": 2}

func (s fontStretch) ToCSS(p *Printer) {
	if p.Minify {
		v := s.Pct
		if s.Kw != "" {
			v = stretchPct[s.Kw]
		}
		p.WriteNum(Num{Kind: nPct, V: v})
		return
	}
	if s.Kw != "" {
		p.WriteString(s.Kw)
	} else {
		p.WriteNum(Num{Kind: nPct, V: s.Pct})
	}
}

func (s fontStretch) compatible(t Targets) bool {
	return s.Kw != "" || t.IsCompatible("FontStretchPercentage")
}

func (s fontStretch) isDefault() bool { return s.Kw == "normal" }

func parseFontStretch(p *Parser) (fontStretch, error) {
	if k, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "FontStretchKeyword") }); err == nil {
		return fontStretch{Kw: k}, nil
	}
	n, err := parseNum(p, vtPercentage)
	return fontStretch{Pct: n.V}, err
}

// fontStyle: normal | italic | oblique [angle].
type fontStyle struct {
	Kw    string
	Angle *angleVal
}

func (s fontStyle) ToCSS(p *Printer) {
	p.WriteString(s.Kw)
	if s.Kw == "oblique" && s.Angle != nil && !s.Angle.isDefaultOblique() {
		p.WriteByte(' ')
		s.Angle.ToCSS(p)
	}
}

func (a angleVal) isDefaultOblique() bool { return a.Unit == "deg" && a.V == 14 }

func (s fontStyle) compatible(t Targets) bool {
	if s.Kw == "oblique" && s.Angle != nil && !s.Angle.isDefaultOblique() {
		return t.IsCompatible("FontStyleObliqueAngle")
	}
	return true
}

func (s fontStyle) isDefault() bool { return s.Kw == "normal" }

func parseFontStyle(p *Parser) (fontStyle, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return fontStyle{}, err
	}
	switch l := toLower(id); l {
	case "normal", "italic":
		return fontStyle{Kw: l}, nil
	case "oblique":
		a, err := TryParse(p, func(p *Parser) (angleVal, error) { return parseAngle(p, false) })
		if err != nil {
			a = angleVal{V: 14, Unit: "deg"}
		}
		return fontStyle{Kw: l, Angle: &a}, nil
	}
	return fontStyle{}, errInvalidValue
}

// lineHeight: normal | number | length-percentage.
type lineHeight struct {
	Kind uint8 // 0 normal, 1 number, 2 length
	V    float32
	N    Num
}

func (l lineHeight) ToCSS(p *Printer) {
	switch l.Kind {
	case 0:
		p.WriteString("normal")
	case 1:
		p.WriteNumber(l.V)
	default:
		p.WriteNum(l.N)
	}
}

func (l lineHeight) compatible(t Targets) bool { return l.Kind != 2 || numCompatible(l.N, t) }

func parseLineHeight(p *Parser) (lineHeight, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("normal") }) == nil {
		return lineHeight{}, nil
	}
	if n, err := TryParse(p, parseCSSNumber); err == nil {
		return lineHeight{Kind: 1, V: float32(n)}, nil
	}
	n, err := parseNum(p, vtLengthPct)
	return lineHeight{Kind: 2, N: n}, err
}

// fontFamily: a generic keyword or a family name.
type fontFamily struct {
	Generic string
	Name    string
}

func (f fontFamily) ToCSS(p *Printer) {
	if f.Generic != "" {
		p.WriteString(f.Generic)
		return
	}
	val := f.Name
	if val != "" && !isEnum("GenericFontFamily", keywordIn(val)) {
		if strings.Contains(val, "  ") {
			serializeString(&p.Builder, val)
			return
		}
		var id strings.Builder
		for i, s := range strings.Split(val, " ") {
			if i > 0 {
				id.WriteByte(' ')
			}
			serializeIdentifier(&id, s)
		}
		if id.Len() < len(val)+2 {
			p.WriteString(id.String())
			return
		}
	}
	serializeString(&p.Builder, val)
}

func (f fontFamily) compatible(t Targets) bool {
	switch f.Generic {
	case "system-ui":
		return t.IsCompatible("FontFamilySystemUi")
	case "ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded":
		return t.IsCompatible("ExtendedSystemFonts")
	}
	return true
}

func parseFontFamily(p *Parser) (fontFamily, error) {
	if g, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "GenericFontFamily") }); err == nil {
		return fontFamily{Generic: g}, nil
	}
	return parseFamilyName(p)
}

// parseFamilyName is FamilyName::parse: a string, or identifiers.
func parseFamilyName(p *Parser) (fontFamily, error) {
	if s, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectString() }); err == nil {
		return fontFamily{Name: s}, nil
	}
	first, err := p.ExpectIdent()
	if err != nil {
		return fontFamily{}, err
	}
	names := []string{first}
	for {
		id, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectIdent() })
		if err != nil {
			break
		}
		names = append(names, id)
	}
	return fontFamily{Name: strings.Join(names, " ")}, nil
}

type fontFamilyList []fontFamily

func (l fontFamilyList) ToCSS(p *Printer) {
	for i, f := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		f.ToCSS(p)
	}
}

func (l fontFamilyList) compatible(t Targets) bool {
	for _, f := range l {
		if !f.compatible(t) {
			return false
		}
	}
	return true
}

// variantCaps is FontVariantCaps; the font shorthand only takes the CSS2 values.
func isCSS2Caps(s string) bool { return s == "normal" || s == "small-caps" }

type fontShorthand struct {
	Family  fontFamilyList
	Size    fontSize
	Style   fontStyle
	Weight  fontWeight
	Stretch fontStretch
	LH      lineHeight
	Caps    kwVal
}

func (f fontShorthand) ToCSS(p *Printer) {
	if !f.Style.isDefault() {
		f.Style.ToCSS(p)
		p.WriteByte(' ')
	}
	if f.Caps != "normal" {
		p.WriteString(string(f.Caps))
		p.WriteByte(' ')
	}
	if f.Weight.Kw != "normal" {
		f.Weight.ToCSS(p)
		p.WriteByte(' ')
	}
	if !f.Stretch.isDefault() {
		f.Stretch.ToCSS(p)
		p.WriteByte(' ')
	}
	f.Size.ToCSS(p)
	if f.LH.Kind != 0 {
		p.Delim('/', true)
		f.LH.ToCSS(p)
	}
	p.WriteByte(' ')
	f.Family.ToCSS(p)
}

func parseFontShorthand(p *Parser) (fontShorthand, error) {
	var style *fontStyle
	var weight *fontWeight
	var stretch *fontStretch
	var caps *kwVal
	var size *fontSize
	count := 0
	for {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("normal") }) == nil {
			count++
			continue
		}
		if style == nil {
			if v, err := TryParse(p, parseFontStyle); err == nil {
				style = &v
				count++
				continue
			}
		}
		if weight == nil {
			if v, err := TryParse(p, parseFontWeight); err == nil {
				weight = &v
				count++
				continue
			}
		}
		if caps == nil {
			if v, err := TryParse(p, func(p *Parser) (string, error) {
				s, err := parseEnum(p, "FontVariantCaps")
				if err == nil && !isCSS2Caps(s) {
					return "", errInvalidValue
				}
				return s, err
			}); err == nil {
				k := kwVal(v)
				caps = &k
				count++
				continue
			}
		}
		if stretch == nil {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "FontStretchKeyword") }); err == nil {
				stretch = &fontStretch{Kw: v}
				count++
				continue
			}
		}
		s, err := parseFontSize(p)
		if err != nil {
			return fontShorthand{}, err
		}
		size = &s
		break
	}
	if count > 4 || size == nil {
		return fontShorthand{}, errInvalidValue
	}
	f := fontShorthand{Size: *size, Style: fontStyle{Kw: "normal"}, Weight: fontWeight{Kw: "normal"}, Stretch: fontStretch{Kw: "normal"}, Caps: "normal"}
	if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
		lh, err := parseLineHeight(p)
		if err != nil {
			return f, err
		}
		f.LH = lh
	}
	fam, err := ParseCommaSeparated(p, parseFontFamily)
	if err != nil {
		return f, err
	}
	f.Family = fam
	if style != nil {
		f.Style = *style
	}
	if weight != nil {
		f.Weight = *weight
	}
	if stretch != nil {
		f.Stretch = *stretch
	}
	if caps != nil {
		f.Caps = *caps
	}
	return f, nil
}

// ---- handler ----

var fontLonghands = []string{"font-family", "font-size", "font-style", "font-weight", "font-stretch", "line-height", "font-variant-caps"}

var fontProps = map[string]bool{"font-family": true, "font-size": true, "font-style": true, "font-weight": true,
	"font-stretch": true, "font-variant-caps": true, "line-height": true, "font": true}

type fontHandler struct {
	vals    map[string]Value
	flushed map[string]bool
	hasAny  bool
}

var defaultSystemFonts = []string{"-apple-system", "BlinkMacSystemFont", "Segoe UI", "Roboto", "Noto Sans", "Ubuntu", "Cantarell", "Helvetica Neue"}

func (h *fontHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !fontProps[name] {
		return false
	}
	if h.vals == nil {
		h.vals, h.flushed = map[string]Value{}, map[string]bool{}
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		h.markFlushed(name)
		*dest = append(*dest, *pr)
		return true
	}
	if pr.Value == nil {
		return false
	}
	set := func(n string, v Value) {
		if cur, ok := h.vals[n]; ok && !valuesEqual(cur, v) && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
	}
	if name == "font" {
		f := pr.Value.(fontShorthand)
		vals := map[string]Value{"font-family": f.Family, "font-size": f.Size, "font-style": f.Style, "font-weight": f.Weight,
			"font-stretch": f.Stretch, "line-height": f.LH, "font-variant-caps": f.Caps}
		for _, n := range fontLonghands {
			set(n, vals[n])
		}
		for n, v := range vals {
			h.vals[n] = v
		}
	} else {
		set(name, pr.Value)
		h.vals[name] = pr.Value
	}
	h.hasAny = true
	return true
}

// markFlushed remembers that a property is in the output.
func (h *fontHandler) markFlushed(name string) {
	if name != "font" {
		h.flushed[name] = true
		return
	}
	for _, n := range fontLonghands {
		h.flushed[n] = true
	}
}

func (h *fontHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = map[string]bool{}
}

func (h *fontHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	vals := h.vals
	h.vals = map[string]Value{}
	if fam, ok := vals["font-family"]; ok {
		l := append(fontFamilyList(nil), fam.(fontFamilyList)...)
		if !h.flushed["font-family"] && ctx.targets.ShouldCompile("FontFamilySystemUi", FeatFontFamilySystemUi) {
			for i, f := range l {
				if f.Generic == "system-ui" {
					var ins fontFamilyList
					for _, n := range defaultSystemFonts {
						ins = append(ins, fontFamily{Name: n})
					}
					l = append(l[:i+1], append(ins, l[i+1:]...)...)
					break
				}
			}
		}
		if len(l) > 1 {
			seen := map[fontFamily]bool{}
			out := l[:0]
			for _, f := range l {
				if !seen[f] {
					seen[f] = true
					out = append(out, f)
				}
			}
			l = out
		}
		vals["font-family"] = l
	}
	push := func(n string, v Value) {
		*dest = append(*dest, newProp(n, v))
		h.markFlushed(n)
	}
	all := true
	for _, n := range fontLonghands {
		if _, ok := vals[n]; !ok {
			all = false
		}
	}
	if all {
		caps := vals["font-variant-caps"].(kwVal)
		f := fontShorthand{Family: vals["font-family"].(fontFamilyList), Size: vals["font-size"].(fontSize), Style: vals["font-style"].(fontStyle),
			Weight: vals["font-weight"].(fontWeight), Stretch: vals["font-stretch"].(fontStretch), LH: vals["line-height"].(lineHeight), Caps: caps}
		if !isCSS2Caps(string(caps)) {
			f.Caps = "normal"
		}
		push("font", f)
		if !isCSS2Caps(string(caps)) {
			push("font-variant-caps", caps)
		}
		return
	}
	for _, n := range []string{"font-family", "font-size", "font-style", "font-variant-caps", "font-weight", "font-stretch", "line-height"} {
		if v, ok := vals[n]; ok {
			push(n, v)
		}
	}
}

func init() {
	reg("font-weight", func(p *Parser, _ PropertyID) (Value, error) { return parseFontWeight(p) })
	reg("font-size", func(p *Parser, _ PropertyID) (Value, error) { return parseFontSize(p) })
	reg("font-stretch", func(p *Parser, _ PropertyID) (Value, error) { return parseFontStretch(p) })
	reg("font-style", func(p *Parser, _ PropertyID) (Value, error) { return parseFontStyle(p) })
	reg("line-height", func(p *Parser, _ PropertyID) (Value, error) { return parseLineHeight(p) })
	reg("font-variant-caps", func(p *Parser, _ PropertyID) (Value, error) {
		s, err := parseEnum(p, "FontVariantCaps")
		return kwVal(s), err
	})
	reg("font-family", func(p *Parser, _ PropertyID) (Value, error) {
		l, err := ParseCommaSeparated(p, parseFontFamily)
		return fontFamilyList(l), err
	})
	reg("font", func(p *Parser, _ PropertyID) (Value, error) { return parseFontShorthand(p) })
}
