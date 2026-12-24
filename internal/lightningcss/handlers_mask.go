// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/masking.rs: mask
// and its longhands, mask-border, the -webkit- mask additions, and
// MaskHandler.

package lightningcss

// maskVal is Mask, one layer of the mask shorthand.
type maskVal struct {
	Image     imageV
	Position  positionV
	Size      bgSize
	Repeat    bgRepeat
	Clip      string // a GeometryBox keyword or no-clip
	Origin    string
	Composite string
	Mode      string
}

var (
	defaultBgSize   = bgSize{W: lpaVal{Auto: true}, H: lpaVal{Auto: true}}
	defaultBgRepeat = bgRepeat{"repeat", "repeat"}
)

func (m maskVal) ToCSS(p *Printer) {
	m.Image.ToCSS(p)
	sizeDef := valuesEqual(m.Size, defaultBgSize)
	if !valuesEqual(m.Position, defaultPosition()) || !sizeDef {
		p.WriteByte(' ')
		m.Position.ToCSS(p)
		if !sizeDef {
			p.Delim('/', true)
			m.Size.ToCSS(p)
		}
	}
	if m.Repeat != defaultBgRepeat {
		p.WriteByte(' ')
		m.Repeat.ToCSS(p)
	}
	if m.Origin != "border-box" || m.Clip != "border-box" {
		p.WriteByte(' ')
		p.WriteString(m.Origin)
		if m.Clip != m.Origin {
			p.WriteByte(' ')
			p.WriteString(m.Clip)
		}
	}
	if m.Composite != "add" {
		p.WriteByte(' ')
		p.WriteString(m.Composite)
	}
	if m.Mode != "match-source" {
		p.WriteByte(' ')
		p.WriteString(m.Mode)
	}
}

func (m maskVal) compatible(t Targets) bool { return m.Image.compatible(t) }

func (m maskVal) layerImage() imageV { return m.Image }

func (m maskVal) withImage(im imageV) Value {
	m.Image = im
	return m
}

func parseMaskClip(p *Parser) (string, error) {
	if g, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "GeometryBox") }); err == nil {
		return g, nil
	}
	if err := p.ExpectIdentMatching("no-clip"); err != nil {
		return "", err
	}
	return "no-clip", nil
}

func parseMask(p *Parser) (maskVal, error) {
	var image *imageV
	var pos *positionV
	var size *bgSize
	var repeat *bgRepeat
	var clip, origin, composite, mode string
	enum := func(name string) func(p *Parser) (string, error) {
		return func(p *Parser) (string, error) { return parseEnum(p, name) }
	}
	for {
		if image == nil {
			if v, err := TryParse(p, parseImage); err == nil {
				image = &v
				continue
			}
		}
		if pos == nil {
			if v, err := TryParse(p, parsePositionV); err == nil {
				pos = &v
				if s, err := TryParse(p, func(p *Parser) (bgSize, error) {
					if err := p.ExpectDelim('/'); err != nil {
						return bgSize{}, err
					}
					return parseBgSize(p)
				}); err == nil {
					size = &s
				}
				continue
			}
		}
		if repeat == nil {
			if v, err := TryParse(p, parseBgRepeat); err == nil {
				repeat = &v
				continue
			}
		}
		if origin == "" {
			if v, err := TryParse(p, enum("GeometryBox")); err == nil {
				origin = v
				continue
			}
		}
		if clip == "" {
			if v, err := TryParse(p, parseMaskClip); err == nil {
				clip = v
				continue
			}
		}
		if composite == "" {
			if v, err := TryParse(p, enum("MaskComposite")); err == nil {
				composite = v
				continue
			}
		}
		if mode == "" {
			if v, err := TryParse(p, enum("MaskMode")); err == nil {
				mode = v
				continue
			}
		}
		break
	}
	if clip == "" && origin != "" {
		clip = origin
	}
	m := maskVal{Image: imageV{None: true}, Position: defaultPosition(), Size: defaultBgSize, Repeat: defaultBgRepeat,
		Clip: "border-box", Origin: "border-box", Composite: "add", Mode: "match-source"}
	if image != nil {
		m.Image = *image
	}
	if pos != nil {
		m.Position = *pos
	}
	if size != nil {
		m.Size = *size
	}
	if repeat != nil {
		m.Repeat = *repeat
	}
	if clip != "" {
		m.Clip = clip
	}
	if origin != "" {
		m.Origin = origin
	}
	if composite != "" {
		m.Composite = composite
	}
	if mode != "" {
		m.Mode = mode
	}
	return m, nil
}

// maskBorderVal is MaskBorder: a border-image and a mode.
type maskBorderVal struct {
	B    borderImageVal
	Mode string
}

func (m maskBorderVal) ToCSS(p *Printer) {
	m.B.ToCSS(p)
	if m.Mode != "alpha" {
		p.WriteByte(' ')
		p.WriteString(m.Mode)
	}
}

func (m maskBorderVal) compatible(t Targets) bool { return m.B.compatible(t) }

func (m maskBorderVal) layerImage() imageV { return m.B.Source }

func (m maskBorderVal) withImage(im imageV) Value {
	m.B.Source = im
	return m
}

func parseMaskBorder(p *Parser) (maskBorderVal, error) {
	mode := ""
	b, err := parseBorderImageWith(p, func(p *Parser) bool {
		if mode == "" {
			if v, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "MaskBorderMode") }); err == nil {
				mode = v
				return true
			}
		}
		return false
	})
	if err != nil && mode == "" {
		return maskBorderVal{}, errInvalidValue
	}
	if err != nil {
		b = borderImageVal{Source: imageV{None: true}, Slice: defaultBISlice, Width: defaultBIWidth, Outset: defaultBIOutset, Repeat: defaultBIRepeat}
	}
	if mode == "" {
		mode = "alpha"
	}
	return maskBorderVal{b, mode}, nil
}

// MaskProperty bits, with upstream's values (MaskBorderSource shares
// MaskMode's bit).
const (
	mpImage uint16 = 1 << iota
	mpPosition
	mpSize
	mpRepeat
	mpClip
	mpOrigin
	mpComposite
	mpMode
	mpBorderMode
	mpBorderSlice
	mpBorderWidth
	mpBorderOutset
	mpBorderRepeat

	mpMask         = mpImage | mpPosition | mpSize | mpRepeat | mpClip | mpOrigin | mpComposite | mpMode
	mpBorderSource = mpMode
	mpBorder       = mpBorderSource | mpBorderMode | mpBorderSlice | mpBorderWidth | mpBorderOutset | mpBorderRepeat
)

var maskPropBits = map[string]uint16{
	"mask-image": mpImage, "mask-position": mpPosition, "mask-size": mpSize, "mask-repeat": mpRepeat,
	"mask-clip": mpClip, "mask-origin": mpOrigin, "mask-composite": mpComposite, "mask-mode": mpMode, "mask": mpMask,
	"mask-border-source": mpBorderSource, "mask-border-mode": mpBorderMode, "mask-border-slice": mpBorderSlice,
	"mask-border-width": mpBorderWidth, "mask-border-outset": mpBorderOutset, "mask-border-repeat": mpBorderRepeat,
	"mask-border": mpBorder,
}

func isMaskProp(n string) bool {
	switch n {
	case "mask-image", "mask-position", "mask-size", "mask-repeat", "mask-clip", "mask-origin", "mask-composite", "mask-mode", "mask":
		return true
	}
	return false
}

// webkitMaskProperty is get_webkit_mask_property for the mask-border
// properties.
var webkitMaskProperty = map[string]string{
	"mask-border-source": "mask-box-image-source", "mask-border-slice": "mask-box-image-slice",
	"mask-border-width": "mask-box-image-width", "mask-border-outset": "mask-box-image-outset",
	"mask-border-repeat": "mask-box-image-repeat", "mask-border": "mask-box-image",
}

// webkitMaskPropertyID is get_webkit_mask_property in full.
func webkitMaskPropertyID(n string) string {
	switch n {
	case "mask-composite":
		return "-webkit-mask-composite"
	case "mask-mode":
		return "mask-source-type"
	}
	return webkitMaskProperty[n]
}

func isMaskBorderProp(n string) bool {
	return n == "mask-border-mode" || webkitMaskProperty[n] != ""
}

type vpSlot struct {
	v   Value
	vp  VendorPrefix
	set bool
}

// maskHandler is MaskHandler.
type maskHandler struct {
	images, positions, sizes, repeats, clips, origins vpSlot
	composites, modes                                 Value
	bSource, bSlice, bWidth, bOutset, bRepeat         vpSlot
	bMode                                             Value
	flushed                                           uint16
	hasAny                                            bool
}

func orNone(vp VendorPrefix) VendorPrefix {
	if vp == 0 {
		return PrefixNone
	}
	return vp
}

func (h *maskHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if pr.Unparsed {
		switch {
		case isMaskProp(name):
			h.flush(dest, ctx)
			np := *pr
			if np.ID.Info != nil && np.ID.Info.Prefixed {
				np.ID.Prefix = ctx.targets.Prefixes(orNone(np.ID.Prefix), "Mask")
			}
			h.flushed |= maskPropBits[name]
			*dest = append(*dest, ctx.addUnparsedFallbacks(np))
		case isMaskBorderProp(name):
			h.flush(dest, ctx)
			prefix := ctx.targets.Prefixes(orNone(pr.ID.Prefix), "MaskBorder")
			if prefix.Contains(PrefixWebKit) {
				if wk := webkitMaskProperty[name]; wk != "" {
					c := pr.withName(wk)
					c.ID.Prefix = PrefixWebKit
					*dest = append(*dest, ctx.addUnparsedFallbacks(c))
				}
			}
			h.flushed |= maskPropBits[name]
			*dest = append(*dest, ctx.addUnparsedFallbacks(*pr))
		default:
			return false
		}
		h.hasAny = true
		return true
	}
	if pr.Value == nil {
		return false
	}
	vp := orNone(pr.ID.Prefix)
	maybeFlush := func(s *vpSlot, v Value, vp VendorPrefix) {
		if s.set && !valuesEqual(s.v, v) && !s.vp.Contains(vp) {
			h.flush(dest, ctx)
		}
		if s.set && ctx.targets.Browsers != nil && !valueCompatible(v, ctx.targets) {
			h.flush(dest, ctx)
		}
	}
	property := func(s *vpSlot, v Value, vp VendorPrefix) {
		maybeFlush(s, v, vp)
		if s.set {
			s.v = v
			s.vp |= vp
		} else {
			*s = vpSlot{v, vp, true}
			h.hasAny = true
		}
	}
	borderShorthand := func(b borderImageVal, vp VendorPrefix) {
		maybeFlush(&h.bSource, b.Source, vp)
		maybeFlush(&h.bSlice, b.Slice, vp)
		maybeFlush(&h.bWidth, b.Width, vp)
		maybeFlush(&h.bOutset, b.Outset, vp)
		maybeFlush(&h.bRepeat, b.Repeat, vp)
		property(&h.bSource, b.Source, vp)
		property(&h.bSlice, b.Slice, vp)
		property(&h.bWidth, b.Width, vp)
		property(&h.bOutset, b.Outset, vp)
		property(&h.bRepeat, b.Repeat, vp)
	}
	switch name {
	case "mask-image":
		property(&h.images, pr.Value, vp)
	case "mask-position":
		property(&h.positions, pr.Value, vp)
	case "mask-size":
		property(&h.sizes, pr.Value, vp)
	case "mask-repeat":
		property(&h.repeats, pr.Value, vp)
	case "mask-clip":
		property(&h.clips, pr.Value, vp)
	case "mask-origin":
		property(&h.origins, pr.Value, vp)
	case "mask-composite":
		h.composites = pr.Value
	case "mask-mode":
		h.modes = pr.Value
	case "mask":
		masks := pr.Value.(listVal)
		col := func(f func(m maskVal) Value) listVal {
			out := make(listVal, len(masks))
			for i, m := range masks {
				out[i] = f(m.(maskVal))
			}
			return out
		}
		images := col(func(m maskVal) Value { return m.Image })
		positions := col(func(m maskVal) Value { return m.Position })
		sizes := col(func(m maskVal) Value { return m.Size })
		repeats := col(func(m maskVal) Value { return m.Repeat })
		clips := col(func(m maskVal) Value { return kwVal(m.Clip) })
		origins := col(func(m maskVal) Value { return kwVal(m.Origin) })
		maybeFlush(&h.images, images, vp)
		maybeFlush(&h.positions, positions, vp)
		maybeFlush(&h.sizes, sizes, vp)
		maybeFlush(&h.repeats, repeats, vp)
		maybeFlush(&h.clips, clips, vp)
		maybeFlush(&h.origins, origins, vp)
		h.composites = col(func(m maskVal) Value { return kwVal(m.Composite) })
		h.modes = col(func(m maskVal) Value { return kwVal(m.Mode) })
		property(&h.images, images, vp)
		property(&h.positions, positions, vp)
		property(&h.sizes, sizes, vp)
		property(&h.repeats, repeats, vp)
		property(&h.clips, clips, vp)
		property(&h.origins, origins, vp)
	case "mask-border-source":
		property(&h.bSource, pr.Value, PrefixNone)
	case "mask-box-image-source":
		property(&h.bSource, pr.Value, PrefixWebKit)
	case "mask-border-mode":
		h.bMode = pr.Value
	case "mask-border-slice":
		property(&h.bSlice, pr.Value, PrefixNone)
	case "mask-box-image-slice":
		property(&h.bSlice, pr.Value, PrefixWebKit)
	case "mask-border-width":
		property(&h.bWidth, pr.Value, PrefixNone)
	case "mask-box-image-width":
		property(&h.bWidth, pr.Value, PrefixWebKit)
	case "mask-border-outset":
		property(&h.bOutset, pr.Value, PrefixNone)
	case "mask-box-image-outset":
		property(&h.bOutset, pr.Value, PrefixWebKit)
	case "mask-border-repeat":
		property(&h.bRepeat, pr.Value, PrefixNone)
	case "mask-box-image-repeat":
		property(&h.bRepeat, pr.Value, PrefixWebKit)
	case "mask-border":
		mb := pr.Value.(maskBorderVal)
		borderShorthand(mb.B, PrefixNone)
		h.bMode = kwVal(mb.Mode)
	case "mask-box-image":
		borderShorthand(pr.Value.(borderImageVal), PrefixWebKit)
	default:
		return false
	}
	h.hasAny = true
	return true
}

func (h *maskHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = 0
}

func (h *maskHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	h.flushMask(dest, ctx)
	h.flushMaskBorder(dest, ctx)
}

// maskImagePrefix is the vendor prefixes out of prefix for a mask property
// whose images are those of layers. A prefixed gradient works only under the
// same prefix of the property, if there is one.
func maskImagePrefix(prefix VendorPrefix, layers ...Value) VendorPrefix {
	var p VendorPrefix
	for _, l := range layers {
		p |= l.(imageLayer).layerImage().vendorPrefix()
	}
	if p = p &^ PrefixNone & prefix; p != 0 {
		return p
	}
	return prefix
}

var webkitMaskCompositeOf = map[string]string{"add": "source-over", "subtract": "source-out", "intersect": "source-in", "exclude": "xor"}
var webkitMaskSourceTypeOf = map[string]string{"luminance": "luminance", "alpha": "alpha", "match-source": "auto"}

func mapKw(l listVal, m map[string]string) listVal {
	out := make(listVal, len(l))
	for i, v := range l {
		out[i] = kwVal(m[valueKey(v)])
	}
	return out
}

func (h *maskHandler) flushMask(dest *[]Property, ctx *handlerContext) {
	images, positions, sizes, repeats, clips, origins := h.images, h.positions, h.sizes, h.repeats, h.clips, h.origins
	composites, modes := h.composites, h.modes
	h.images, h.positions, h.sizes, h.repeats, h.clips, h.origins = vpSlot{}, vpSlot{}, vpSlot{}, vpSlot{}, vpSlot{}, vpSlot{}
	h.composites, h.modes = nil, nil
	if images.set && positions.set && sizes.set && repeats.set && clips.set && origins.set && composites != nil && modes != nil {
		il := images.v.(listVal)
		n := len(il)
		inter := images.vp & positions.vp & sizes.vp & repeats.vp & clips.vp & origins.vp
		lists := []listVal{positions.v.(listVal), sizes.v.(listVal), repeats.v.(listVal), clips.v.(listVal),
			origins.v.(listVal), composites.(listVal), modes.(listVal)}
		same := true
		for _, l := range lists {
			same = same && len(l) == n
		}
		if inter != 0 && same {
			masks := make(listVal, n)
			for i := range il {
				masks[i] = maskVal{Image: il[i].(imageV), Position: lists[0][i].(positionV), Size: lists[1][i].(bgSize),
					Repeat: lists[2][i].(bgRepeat), Clip: valueKey(lists[3][i]), Origin: valueKey(lists[4][i]),
					Composite: valueKey(lists[5][i]), Mode: valueKey(lists[6][i])}
			}
			prefix := ctx.targets.Prefixes(inter, "Mask")
			if h.flushed&mpMask == 0 {
				older, newest := valueFallbacks(masks, ctx.targets)
				for _, f := range older {
					l := f.(listVal)
					h.flushMaskShorthand(l, maskImagePrefix(prefix, l...), dest)
				}
				masks = newest.(listVal)
				prefix = maskImagePrefix(prefix, masks...)
			}
			h.flushMaskShorthand(masks, prefix, dest)
			h.flushed |= mpMask
			// Upstream empties the lists, even if another prefix still needs them.
			for _, s := range []*vpSlot{&images, &positions, &sizes, &repeats, &clips, &origins} {
				*s = vpSlot{v: listVal(nil), vp: s.vp &^ inter, set: true}
			}
			composites, modes = nil, nil
		}
	}
	if images.set && images.vp != 0 {
		l, prefix := images.v.(listVal), images.vp
		if h.flushed&mpImage == 0 {
			prefix = ctx.targets.Prefixes(prefix, "MaskImage")
			older, newest := valueFallbacks(l, ctx.targets)
			for _, f := range older {
				*dest = append(*dest, newPrefixedProp("mask-image", f, maskImagePrefix(prefix, f.(listVal)...)))
			}
			l = newest.(listVal)
			prefix = maskImagePrefix(prefix, l...)
		}
		*dest = append(*dest, newPrefixedProp("mask-image", l, prefix))
		h.flushed |= mpImage
	}
	for _, x := range []struct {
		s       vpSlot
		name    string
		feature string
		bit     uint16
	}{{positions, "mask-position", "MaskPosition", mpPosition}, {sizes, "mask-size", "MaskSize", mpSize},
		{repeats, "mask-repeat", "MaskRepeat", mpRepeat}, {clips, "mask-clip", "MaskClip", mpClip},
		{origins, "mask-origin", "MaskOrigin", mpOrigin}} {
		if x.s.set && x.s.vp != 0 {
			*dest = append(*dest, newPrefixedProp(x.name, x.s.v, ctx.targets.Prefixes(x.s.vp, x.feature)))
			h.flushed |= x.bit
		}
	}
	if composites != nil {
		if ctx.targets.Prefixes(PrefixNone, "MaskComposite").Contains(PrefixWebKit) {
			*dest = append(*dest, newProp("-webkit-mask-composite", mapKw(composites.(listVal), webkitMaskCompositeOf)))
		}
		*dest = append(*dest, newProp("mask-composite", composites))
		h.flushed |= mpComposite
	}
	if modes != nil {
		if ctx.targets.Prefixes(PrefixNone, "Mask").Contains(PrefixWebKit) {
			*dest = append(*dest, newPrefixedProp("mask-source-type", mapKw(modes.(listVal), webkitMaskSourceTypeOf), PrefixWebKit))
		}
		*dest = append(*dest, newProp("mask-mode", modes))
		h.flushed |= mpMode
	}
}

func (h *maskHandler) flushMaskShorthand(masks listVal, prefix VendorPrefix, dest *[]Property) {
	special := false
	for _, m := range masks {
		mv := m.(maskVal)
		if mv.Composite != "add" || mv.Mode != "match-source" {
			special = true
		}
	}
	if !prefix.Contains(PrefixWebKit) || !special {
		*dest = append(*dest, newPrefixedProp("mask", masks, prefix))
		return
	}
	webkit := make(listVal, len(masks))
	var composites, modes listVal
	needC, needM := false, false
	for i, m := range masks {
		mv := m.(maskVal)
		if mv.Composite != "add" {
			needC = true
		}
		composites = append(composites, kwVal(webkitMaskCompositeOf[mv.Composite]))
		if mv.Mode != "match-source" {
			needM = true
		}
		modes = append(modes, kwVal(webkitMaskSourceTypeOf[mv.Mode]))
		mv.Composite, mv.Mode = "add", "match-source"
		webkit[i] = mv
	}
	*dest = append(*dest, newPrefixedProp("mask", webkit, PrefixWebKit))
	if needC {
		*dest = append(*dest, newProp("-webkit-mask-composite", composites))
	}
	if needM {
		*dest = append(*dest, newPrefixedProp("mask-source-type", modes, PrefixWebKit))
	}
	if rest := prefix &^ PrefixWebKit; rest != 0 {
		*dest = append(*dest, newPrefixedProp("mask", masks, rest))
	}
}

func (h *maskHandler) flushMaskBorder(dest *[]Property, ctx *handlerContext) {
	source, slice, width, outset, repeat, mode := h.bSource, h.bSlice, h.bWidth, h.bOutset, h.bRepeat, h.bMode
	h.bSource, h.bSlice, h.bWidth, h.bOutset, h.bRepeat, h.bMode = vpSlot{}, vpSlot{}, vpSlot{}, vpSlot{}, vpSlot{}, nil
	if source.set && slice.set && width.set && outset.set && repeat.set {
		inter := source.vp & slice.vp & width.vp & outset.vp & repeat.vp
		if inter != 0 && (!inter.Contains(PrefixNone) || mode != nil) {
			m := maskBorderVal{
				B:    borderImageVal{source.v.(imageV), slice.v.(borderImageSlice), width.v.(rectVal), outset.v.(rectVal), repeat.v.(borderImageRepeat)},
				Mode: "alpha",
			}
			if mode != nil {
				m.Mode = valueKey(mode)
			}
			prefix := ctx.targets.Prefixes(inter, "MaskBorder")
			push := func(m maskBorderVal, vp VendorPrefix) {
				if vp.Contains(PrefixWebKit) {
					*dest = append(*dest, newPrefixedProp("mask-box-image", m.B, PrefixWebKit))
				}
				if vp.Contains(PrefixNone) {
					*dest = append(*dest, newProp("mask-border", m))
				}
			}
			if h.flushed&mpBorder == 0 {
				older, newest := valueFallbacks(m, ctx.targets)
				for _, f := range older {
					push(f.(maskBorderVal), maskImagePrefix(prefix, f))
				}
				m = newest.(maskBorderVal)
			}
			prefix = maskImagePrefix(prefix, m)
			push(m, prefix)
			if prefix.Contains(PrefixNone) {
				h.flushed |= mpBorder
				mode = nil
			}
			source.vp &^= inter
			slice.vp &^= inter
			width.vp &^= inter
			outset.vp &^= inter
			repeat.vp &^= inter
		}
	}
	for _, x := range []struct {
		s            vpSlot
		name, webkit string
		feature      string
		bit          uint16
	}{{source, "mask-border-source", "mask-box-image-source", "MaskBorderSource", mpBorderSource},
		{slice, "mask-border-slice", "mask-box-image-slice", "MaskBorderSlice", mpBorderSlice},
		{width, "mask-border-width", "mask-box-image-width", "MaskBorderWidth", mpBorderWidth},
		{outset, "mask-border-outset", "mask-box-image-outset", "MaskBorderOutset", mpBorderOutset},
		{repeat, "mask-border-repeat", "mask-box-image-repeat", "MaskBorderRepeat", mpBorderRepeat}} {
		if !x.s.set {
			continue
		}
		prefix := ctx.targets.Prefixes(x.s.vp, x.feature)
		values := []Value{x.s.v}
		if h.flushed&x.bit == 0 {
			older, newest := valueFallbacks(x.s.v, ctx.targets)
			values = append(older, newest)
		}
		for _, v := range values {
			if prefix.Contains(PrefixWebKit) {
				*dest = append(*dest, newPrefixedProp(x.webkit, v, PrefixWebKit))
			}
			if prefix.Contains(PrefixNone) {
				*dest = append(*dest, newProp(x.name, v))
			}
		}
		if prefix.Contains(PrefixNone) || x.name != "mask-border-source" {
			h.flushed |= x.bit
		}
	}
	if mode != nil {
		*dest = append(*dest, newProp("mask-border-mode", mode))
		h.flushed |= mpBorderMode
	}
}

func init() {
	enumList := func(enum string) func(p *Parser, _ PropertyID) (Value, error) {
		return func(p *Parser, _ PropertyID) (Value, error) {
			return parseList(p, func(p *Parser) (kwVal, error) {
				s, err := parseEnum(p, enum)
				return kwVal(s), err
			})
		}
	}
	reg("mask-image", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseImage) })
	reg("mask-mode", enumList("MaskMode"))
	reg("mask-repeat", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseBgRepeat) })
	reg("mask-position-x", func(p *Parser, _ PropertyID) (Value, error) {
		return parseList(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "HorizontalPositionKeyword") })
	})
	reg("mask-position-y", func(p *Parser, _ PropertyID) (Value, error) {
		return parseList(p, func(p *Parser) (posComp, error) { return parsePosComp(p, "VerticalPositionKeyword") })
	})
	reg("mask-position", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parsePositionV) })
	reg("mask-clip", func(p *Parser, _ PropertyID) (Value, error) {
		return parseList(p, func(p *Parser) (kwVal, error) { s, err := parseMaskClip(p); return kwVal(s), err })
	})
	reg("mask-origin", enumList("GeometryBox"))
	reg("mask-size", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseBgSize) })
	reg("mask-composite", enumList("MaskComposite"))
	reg("mask", func(p *Parser, _ PropertyID) (Value, error) { return parseList(p, parseMask) })
	reg("mask-border", func(p *Parser, _ PropertyID) (Value, error) { return parseMaskBorder(p) })
	reg("-webkit-mask-composite", enumList("WebKitMaskComposite"))
	reg("mask-source-type", enumList("WebKitMaskSourceType"))
}
