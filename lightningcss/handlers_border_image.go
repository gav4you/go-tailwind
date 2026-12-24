// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/border_image.rs:
// border-image and its longhands, and BorderImageHandler, which
// BorderHandler runs. The same values serve mask-border and
// -webkit-mask-box-image (masking.rs).

package lightningcss

// borderImageRepeat is BorderImageRepeat.
type borderImageRepeat struct{ H, V string }

func (r borderImageRepeat) ToCSS(p *Printer) {
	p.WriteString(r.H)
	if r.H != r.V {
		p.WriteByte(' ')
		p.WriteString(r.V)
	}
}

func (r borderImageRepeat) compatible(t Targets) bool {
	ok := func(k string) bool {
		switch k {
		case "round":
			return t.IsCompatible("BorderImageRepeatRound")
		case "space":
			return t.IsCompatible("BorderImageRepeatSpace")
		}
		return true
	}
	return ok(r.H) && ok(r.V)
}

func parseBorderImageRepeat(p *Parser) (borderImageRepeat, error) {
	kw := func(p *Parser) (string, error) { return parseEnum(p, "BorderImageRepeatKeyword") }
	h, err := kw(p)
	if err != nil {
		return borderImageRepeat{}, err
	}
	v, err := TryParse(p, kw)
	if err != nil {
		v = h
	}
	return borderImageRepeat{h, v}, nil
}

// parseBorderImageSideWidth is BorderImageSideWidth: a number, a
// <length-percentage>, or auto.
func parseBorderImageSideWidth(p *Parser) (Value, error) {
	if n, err := TryParse(p, parseCSSNumber); err == nil {
		return n, nil
	}
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		return numVal{N: n}, nil
	}
	if err := p.ExpectIdentMatching("auto"); err != nil {
		return nil, err
	}
	return kwVal("auto"), nil
}

// parseNumberOrPercentage is NumberOrPercentage.
func parseNumberOrPercentage(p *Parser) (Value, error) {
	if n, err := TryParse(p, parseCSSNumber); err == nil {
		return n, nil
	}
	n, err := parseNum(p, vtPercentage)
	return numVal{N: n}, err
}

// borderImageSlice is BorderImageSlice.
type borderImageSlice struct {
	Offsets rectVal
	Fill    bool
}

func (s borderImageSlice) ToCSS(p *Printer) {
	s.Offsets.ToCSS(p)
	if s.Fill {
		p.WriteString(" fill")
	}
}

func parseBorderImageSlice(p *Parser) (borderImageSlice, error) {
	fillKw := func() bool { return p.Try(func(p *Parser) error { return p.ExpectIdentMatching("fill") }) == nil }
	fill := fillKw()
	r, err := parseRect(p, parseNumberOrPercentage)
	if err != nil {
		return borderImageSlice{}, err
	}
	if !fill {
		fill = fillKw()
	}
	return borderImageSlice{r, fill}, nil
}

func rectAll(v Value) rectVal { return rectVal{v, v, v, v} }

var (
	defaultBISlice  = borderImageSlice{Offsets: rectAll(numVal{N: Num{Kind: nPct, V: 1}})}
	defaultBIWidth  = rectAll(numberVal(1))
	defaultBIOutset = rectAll(numberVal(0))
	defaultBIRepeat = borderImageRepeat{"stretch", "stretch"}
)

// borderImageVal is BorderImage (and MaskBorder without its mode).
type borderImageVal struct {
	Source imageV
	Slice  borderImageSlice
	Width  rectVal
	Outset rectVal
	Repeat borderImageRepeat
}

func (b borderImageVal) ToCSS(p *Printer) {
	if !b.Source.None {
		b.Source.ToCSS(p)
	}
	hasSlice := !valuesEqual(b.Slice, defaultBISlice)
	hasWidth := !valuesEqual(b.Width, defaultBIWidth)
	hasOutset := !valuesEqual(b.Outset, defaultBIOutset)
	if hasSlice || hasWidth || hasOutset {
		p.WriteString(" ")
		b.Slice.ToCSS(p)
		if hasWidth || hasOutset {
			p.Delim('/', true)
		}
		if hasWidth {
			b.Width.ToCSS(p)
		}
		if hasOutset {
			p.Delim('/', true)
			b.Outset.ToCSS(p)
		}
	}
	if b.Repeat != defaultBIRepeat {
		p.WriteString(" ")
		b.Repeat.ToCSS(p)
	}
}

func (b borderImageVal) compatible(t Targets) bool {
	return b.Source.compatible(t) && b.Width.compatible(t) && b.Outset.compatible(t) && b.Repeat.compatible(t)
}

func (b borderImageVal) layerImage() imageV { return b.Source }

func (b borderImageVal) withImage(im imageV) Value {
	b.Source = im
	return b
}

// parseBorderImageWith is BorderImage::parse_with_callback.
func parseBorderImageWith(p *Parser, callback func(p *Parser) bool) (borderImageVal, error) {
	var source *imageV
	var slice *borderImageSlice
	var width, outset *rectVal
	var repeat *borderImageRepeat
	for {
		if slice == nil {
			if s, err := TryParse(p, parseBorderImageSlice); err == nil {
				slice = &s
				type wo struct{ w, o *rectVal }
				if r, err := TryParse(p, func(p *Parser) (wo, error) {
					if err := p.ExpectDelim('/'); err != nil {
						return wo{}, err
					}
					var res wo
					if w, err := TryParse(p, func(p *Parser) (rectVal, error) { return parseRect(p, parseBorderImageSideWidth) }); err == nil {
						res.w = &w
					}
					if o, err := TryParse(p, func(p *Parser) (rectVal, error) {
						if err := p.ExpectDelim('/'); err != nil {
							return rectVal{}, err
						}
						return parseRect(p, parseLengthOrNumber)
					}); err == nil {
						res.o = &o
					}
					if res.w == nil && res.o == nil {
						return res, errInvalidValue
					}
					return res, nil
				}); err == nil {
					width, outset = r.w, r.o
				}
				continue
			}
		}
		if source == nil {
			if im, err := TryParse(p, parseImage); err == nil {
				source = &im
				continue
			}
		}
		if repeat == nil {
			if r, err := TryParse(p, parseBorderImageRepeat); err == nil {
				repeat = &r
				continue
			}
		}
		if callback != nil && callback(p) {
			continue
		}
		break
	}
	if source == nil && slice == nil && width == nil && outset == nil && repeat == nil {
		return borderImageVal{}, errInvalidValue
	}
	b := borderImageVal{Source: imageV{None: true}, Slice: defaultBISlice, Width: defaultBIWidth, Outset: defaultBIOutset, Repeat: defaultBIRepeat}
	if source != nil {
		b.Source = *source
	}
	if slice != nil {
		b.Slice = *slice
	}
	if width != nil {
		b.Width = *width
	}
	if outset != nil {
		b.Outset = *outset
	}
	if repeat != nil {
		b.Repeat = *repeat
	}
	return b, nil
}

// borderImageHandler is BorderImageHandler.
type borderImageHandler struct {
	source, slice, width, outset, repeat Value
	vp                                   VendorPrefix
	flushed                              uint8 // borderImageBits of the longhands declared so far
	hasAny                               bool
}

// borderImageBits gives each border-image property its longhands, one bit
// each (BorderImageProperty).
var borderImageBits = map[string]uint8{
	"border-image-source": 1 << 0, "border-image-slice": 1 << 1, "border-image-width": 1 << 2,
	"border-image-outset": 1 << 3, "border-image-repeat": 1 << 4, "border-image": 1<<5 - 1,
}

func isBorderImageProp(n string) bool { return borderImageBits[n] != 0 }

func (h *borderImageHandler) reset() {
	h.source, h.slice, h.width, h.outset, h.repeat = nil, nil, nil, nil, nil
}

// willFlush is BorderImageHandler::will_flush.
func (h *borderImageHandler) willFlush(pr *Property) bool {
	name := pr.propName()
	if pr.Unparsed {
		return isBorderImageProp(name)
	}
	if pr.Value == nil || name == "border-image" || !isBorderImageProp(name) {
		return false
	}
	return h.vp != PrefixNone
}

func (h *borderImageHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !isBorderImageProp(name) {
		return false
	}
	if pr.Unparsed {
		h.flush(dest, ctx)
		np := *pr
		if name == "border-image" {
			vp := np.ID.Prefix
			if vp == 0 {
				vp = PrefixNone
			}
			np.ID.Prefix = ctx.targets.Prefixes(vp, "BorderImage")
		}
		h.flushed |= borderImageBits[name]
		*dest = append(*dest, ctx.addUnparsedFallbacks(np))
		return true
	}
	if pr.Value == nil {
		return false
	}
	flush := func(slot Value, v Value) {
		if slot != nil && !valuesEqual(slot, v) && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
	}
	property := func(slot *Value, v Value) {
		if h.vp != PrefixNone {
			h.flush(dest, ctx)
		}
		flush(*slot, v)
		h.vp = PrefixNone
		*slot = v
		h.hasAny = true
	}
	switch name {
	case "border-image-source":
		property(&h.source, pr.Value)
	case "border-image-slice":
		property(&h.slice, pr.Value)
	case "border-image-width":
		property(&h.width, pr.Value)
	case "border-image-outset":
		property(&h.outset, pr.Value)
	case "border-image-repeat":
		property(&h.repeat, pr.Value)
	case "border-image":
		b := pr.Value.(borderImageVal)
		flush(h.source, b.Source)
		flush(h.slice, b.Slice)
		flush(h.width, b.Width)
		flush(h.outset, b.Outset)
		flush(h.repeat, b.Repeat)
		h.source, h.slice, h.width, h.outset, h.repeat = b.Source, b.Slice, b.Width, b.Outset, b.Repeat
		vp := pr.ID.Prefix
		if vp == 0 {
			vp = PrefixNone
		}
		h.vp |= vp
		h.hasAny = true
	}
	return true
}

func (h *borderImageHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = 0
}

func (h *borderImageHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	source, slice, width, outset, repeat := h.source, h.slice, h.width, h.outset, h.repeat
	h.reset()
	if source != nil && slice != nil && width != nil && outset != nil && repeat != nil {
		b := borderImageVal{source.(imageV), slice.(borderImageSlice), width.(rectVal), outset.(rectVal), repeat.(borderImageRepeat)}
		prefix := h.vp
		push := func(b borderImageVal) {
			// A prefixed gradient works only under the same prefix of
			// border-image, if there is one.
			vp := prefix
			if p := b.Source.vendorPrefix() & prefix; p != 0 {
				vp = p
			}
			*dest = append(*dest, newPrefixedProp("border-image", b, vp))
		}
		if prefix.Contains(PrefixNone) && !b.Slice.Fill {
			prefix = ctx.targets.Prefixes(h.vp, "BorderImage")
			if h.flushed == 0 {
				older, newest := valueFallbacks(b, ctx.targets)
				for _, f := range older {
					push(f.(borderImageVal))
				}
				b = newest.(borderImageVal)
			}
		}
		push(b)
		h.flushed |= borderImageBits["border-image"]
	} else {
		for _, x := range []struct {
			n string
			v Value
		}{{"border-image-source", source}, {"border-image-slice", slice}, {"border-image-width", width},
			{"border-image-outset", outset}, {"border-image-repeat", repeat}} {
			if x.v == nil {
				continue
			}
			pr := newProp(x.n, x.v)
			if h.flushed&borderImageBits[x.n] == 0 {
				pr.Value = appendFallbacks(dest, pr.ID, x.v, ctx.targets)
			}
			h.flushed |= borderImageBits[x.n]
			*dest = append(*dest, pr)
		}
	}
	h.vp = 0
}

func init() {
	reg("border-image-source mask-border-source mask-box-image-source", func(p *Parser, _ PropertyID) (Value, error) { return parseImage(p) })
	reg("border-image-slice mask-border-slice mask-box-image-slice", func(p *Parser, _ PropertyID) (Value, error) { return parseBorderImageSlice(p) })
	reg("border-image-width mask-border-width mask-box-image-width", func(p *Parser, _ PropertyID) (Value, error) {
		return parseRect(p, parseBorderImageSideWidth)
	})
	reg("border-image-outset mask-border-outset mask-box-image-outset", func(p *Parser, _ PropertyID) (Value, error) {
		return parseRect(p, parseLengthOrNumber)
	})
	reg("border-image-repeat mask-border-repeat mask-box-image-repeat", func(p *Parser, _ PropertyID) (Value, error) { return parseBorderImageRepeat(p) })
	reg("border-image mask-box-image", func(p *Parser, _ PropertyID) (Value, error) { return parseBorderImageWith(p, nil) })
}
