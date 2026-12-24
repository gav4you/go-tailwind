// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's side_handler! (src/properties/
// margin_padding.rs: margin, padding, scroll-margin, scroll-padding, inset)
// and SizeHandler (src/properties/size.rs).

package lightningcss

// propName is the property's canonical name ("" for custom properties).
func (pr *Property) propName() string {
	if pr.ID.Info == nil {
		return ""
	}
	return pr.ID.Info.Name
}

// typed reports whether pr is the typed form of property name.
func (pr *Property) typed(name string) bool {
	return pr.Value != nil && pr.ID.Info != nil && pr.ID.Info.Name == name
}

func (pr *Property) unparsedOf(names ...string) bool {
	if !pr.Unparsed || pr.ID.Info == nil {
		return false
	}
	for _, n := range names {
		if pr.ID.Info.Name == n {
			return true
		}
	}
	return false
}

// newProp builds a typed property of the given name.
func newProp(name string, v Value) Property {
	info := propTable()[name]
	if info == nil {
		panic("lightningcss: no property " + name)
	}
	return Property{ID: PropertyID{Info: info, Prefix: PrefixNone}, Value: v}
}

func newPrefixedProp(name string, v Value, vp VendorPrefix) Property {
	pr := newProp(name, v)
	if pr.ID.Info.Prefixed {
		pr.ID.Prefix = vp
	}
	return pr
}

// withName is UnparsedProperty::with_property_id.
func (pr Property) withName(name string) Property {
	pr.ID = PropertyID{Info: propTable()[name], Prefix: PrefixNone}
	return pr
}

type category uint8

const (
	catPhysical category = iota // Default
	catLogical
)

// lastCategory is that of the last property that a handler got. Upstream doesn't
// reset it, so it can matter in the next rule, after a shorthand such as margin,
// which has none.
type lastCategory struct {
	category
	changed bool // since the last call of changedCategories
}

func (c *lastCategory) change(to category) { *c = lastCategory{to, true} }

type sideNames struct {
	top, bottom, left, right                     string
	blockStart, blockEnd, inlineStart, inlineEnd string
	shorthand, blockShorthand, inlineShorthand   string
	shorthandCategory                            category
	feature, shorthandFeature                    string // "" = always supported
}

type sideHandler struct {
	n                                            sideNames
	top, bottom, left, right                     Value
	blockStart, blockEnd, inlineStart, inlineEnd *Property
	hasAny                                       bool
	cat                                          lastCategory
}

func (h *sideHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	n := &h.n
	flush := func(cur Value, has bool, v Value, c category) {
		if c != h.cat.category || (has && !valueCompatible(v, ctx.targets)) {
			h.flush(dest, ctx)
		}
	}
	physical := func(slot *Value, v Value) {
		flush(*slot, *slot != nil, v, catPhysical)
		*slot = v
		h.cat.change(catPhysical)
		h.hasAny = true
	}
	logical := func(slot **Property, v Property) {
		if h.cat.category != catLogical || (*slot != nil && v.Unparsed) {
			h.flush(dest, ctx)
		}
		c := v
		*slot = &c
		h.cat.change(catLogical)
		h.hasAny = true
	}
	name := pr.propName()
	if pr.Value != nil {
		switch name {
		case n.top:
			physical(&h.top, pr.Value)
		case n.bottom:
			physical(&h.bottom, pr.Value)
		case n.left:
			physical(&h.left, pr.Value)
		case n.right:
			physical(&h.right, pr.Value)
		case n.blockStart:
			flush(nil, h.blockStart != nil, pr.Value, catLogical)
			logical(&h.blockStart, *pr)
		case n.blockEnd:
			flush(nil, h.blockEnd != nil, pr.Value, catLogical)
			logical(&h.blockEnd, *pr)
		case n.inlineStart:
			flush(nil, h.inlineStart != nil, pr.Value, catLogical)
			logical(&h.inlineStart, *pr)
		case n.inlineEnd:
			flush(nil, h.inlineEnd != nil, pr.Value, catLogical)
			logical(&h.inlineEnd, *pr)
		case n.blockShorthand:
			v := pr.Value.(pairVal)
			flush(nil, h.blockStart != nil, v[0], catLogical)
			flush(nil, h.blockEnd != nil, v[1], catLogical)
			logical(&h.blockStart, newProp(n.blockStart, v[0]))
			logical(&h.blockEnd, newProp(n.blockEnd, v[1]))
		case n.inlineShorthand:
			v := pr.Value.(pairVal)
			flush(nil, h.inlineStart != nil, v[0], catLogical)
			flush(nil, h.inlineEnd != nil, v[1], catLogical)
			logical(&h.inlineStart, newProp(n.inlineStart, v[0]))
			logical(&h.inlineEnd, newProp(n.inlineEnd, v[1]))
		case n.shorthand:
			v := pr.Value.(rectVal)
			flush(nil, h.top != nil, v[0], n.shorthandCategory)
			flush(nil, h.right != nil, v[1], n.shorthandCategory)
			flush(nil, h.bottom != nil, v[2], n.shorthandCategory)
			flush(nil, h.left != nil, v[3], n.shorthandCategory)
			h.top, h.right, h.bottom, h.left = v[0], v[1], v[2], v[3]
			h.blockStart, h.blockEnd, h.inlineStart, h.inlineEnd = nil, nil, nil, nil
			h.hasAny = true
		default:
			return false
		}
		return true
	}
	if pr.Unparsed {
		switch name {
		case n.blockStart:
			logical(&h.blockStart, *pr)
		case n.blockEnd:
			logical(&h.blockEnd, *pr)
		case n.inlineStart:
			logical(&h.inlineStart, *pr)
		case n.inlineEnd:
			logical(&h.inlineEnd, *pr)
		case n.top, n.bottom, n.left, n.right, n.blockShorthand, n.inlineShorthand, n.shorthand:
			h.flush(dest, ctx)
			*dest = append(*dest, *pr)
		default:
			return false
		}
		return true
	}
	return false
}

func (h *sideHandler) finalize(dest *[]Property, ctx *handlerContext) { h.flush(dest, ctx) }

func (h *sideHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	n := &h.n
	top, bottom, left, right := h.top, h.bottom, h.left, h.right
	h.top, h.bottom, h.left, h.right = nil, nil, nil, nil
	logicalSupported := n.feature == "" || !ctx.targets.ShouldCompileLogical(n.feature)
	if (n.shorthandCategory != catLogical || logicalSupported) && top != nil && bottom != nil && left != nil && right != nil {
		*dest = append(*dest, newProp(n.shorthand, rectVal{top, right, bottom, left}))
	} else {
		if top != nil {
			*dest = append(*dest, newProp(n.top, top))
		}
		if bottom != nil {
			*dest = append(*dest, newProp(n.bottom, bottom))
		}
		if left != nil {
			*dest = append(*dest, newProp(n.left, left))
		}
		if right != nil {
			*dest = append(*dest, newProp(n.right, right))
		}
	}
	bs, be, is, ie := h.blockStart, h.blockEnd, h.inlineStart, h.inlineEnd
	h.blockStart, h.blockEnd, h.inlineStart, h.inlineEnd = nil, nil, nil, nil
	logicalSide := func(start, end *Property, short, startName, endName string) {
		shorthandSupported := logicalSupported && (n.shorthandFeature == "" || !ctx.targets.ShouldCompileLogical(n.shorthandFeature))
		if start != nil && end != nil && start.typed(startName) && end.typed(endName) && shorthandSupported {
			*dest = append(*dest, newProp(short, pairVal{start.Value, end.Value}))
			return
		}
		if start != nil {
			*dest = append(*dest, *start)
		}
		if end != nil {
			*dest = append(*dest, *end)
		}
	}
	prop := func(v *Property, physical string) {
		if v == nil {
			return
		}
		if v.Unparsed {
			*dest = append(*dest, v.withName(physical))
		} else {
			*dest = append(*dest, newProp(physical, v.Value))
		}
	}
	if logicalSupported {
		logicalSide(bs, be, n.blockShorthand, n.blockStart, n.blockEnd)
	} else {
		prop(bs, n.top)
		prop(be, n.bottom)
	}
	if logicalSupported {
		logicalSide(is, ie, n.inlineShorthand, n.inlineStart, n.inlineEnd)
	} else if is != nil || ie != nil {
		if is != nil && ie != nil && is.Value != nil && ie.Value != nil && valuesEqual(is.Value, ie.Value) {
			prop(is, n.left)
			prop(ie, n.right)
		} else {
			// add_logical_rule (:dir() fallbacks) is not needed by the targets
			// this port serves; refuse loudly rather than print something wrong.
			panic("lightningcss: logical inline fallback rules are not ported")
		}
	}
}

func newSideHandler(prefix string, shortCat category, feature, shortFeature string) *sideHandler {
	names := sideNames{
		top: prefix + "top", bottom: prefix + "bottom", left: prefix + "left", right: prefix + "right",
		blockStart: prefix + "block-start", blockEnd: prefix + "block-end",
		inlineStart: prefix + "inline-start", inlineEnd: prefix + "inline-end",
		shorthand: prefix[:len(prefix)-1], blockShorthand: prefix + "block", inlineShorthand: prefix + "inline",
		shorthandCategory: shortCat, feature: feature, shorthandFeature: shortFeature,
	}
	if prefix == "inset-" {
		names.top, names.bottom, names.left, names.right = "top", "bottom", "left", "right"
	}
	return &sideHandler{n: names}
}

// ---- size ----

var sizePhysical = map[string]string{
	"block-size": "height", "min-block-size": "min-height", "max-block-size": "max-height",
	"inline-size": "width", "min-inline-size": "min-width", "max-inline-size": "max-width",
}

type sizeHandler struct {
	vals    map[string]Value
	hasAny  bool
	flushed map[string]bool
	cat     category
}

func newSizeHandler() *sizeHandler {
	return &sizeHandler{vals: map[string]Value{}, flushed: map[string]bool{}}
}

func (h *sizeHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	logicalSupported := !ctx.targets.ShouldCompileLogical("LogicalSize")
	name := pr.propName()
	if pr.Value != nil {
		cat := catPhysical
		switch name {
		case "width", "height", "min-width", "min-height", "max-width", "max-height":
		case "block-size", "min-block-size", "max-block-size", "inline-size", "min-inline-size", "max-inline-size":
			cat = catLogical
		default:
			return false
		}
		if cat != h.cat || (h.vals[name] != nil && !valueCompatible(pr.Value, ctx.targets)) {
			h.flush(dest, ctx)
		}
		h.vals[name] = pr.Value
		h.cat = cat
		h.hasAny = true
		return true
	}
	if !pr.Unparsed {
		return false
	}
	// Upstream flushes on any Property::Unparsed that reaches this handler,
	// before looking at its id.
	if pr.upstreamUnparsed() {
		h.flush(dest, ctx)
	}
	switch name {
	case "width", "height", "min-width", "max-width", "min-height", "max-height":
		h.flush(dest, ctx)
		h.flushed[name] = true
		*dest = append(*dest, *pr)
	case "block-size", "min-block-size", "max-block-size", "inline-size", "min-inline-size", "max-inline-size":
		h.flush(dest, ctx)
		if logicalSupported {
			h.flushed[name] = true
			*dest = append(*dest, *pr)
		} else {
			*dest = append(*dest, pr.withName(sizePhysical[name]))
			h.flushed[sizePhysical[name]] = true
		}
	default:
		return false
	}
	return true
}

func (h *sizeHandler) finalize(dest *[]Property, ctx *handlerContext) {
	h.flush(dest, ctx)
	h.flushed = map[string]bool{}
}

var sizePrefixFeature = map[string]string{"stretch": "Stretch", "min-content": "MinContent", "max-content": "MaxContent", "fit-content": "FitContent"}

func (h *sizeHandler) flush(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	logicalSupported := !ctx.targets.ShouldCompileLogical("LogicalSize")
	property := func(prop, key string) {
		v := h.vals[key]
		if v == nil {
			return
		}
		delete(h.vals, key)
		if s, ok := v.(sizeVal); ok && s.VP == PrefixNone {
			if f, ok := sizePrefixFeature[s.Kw]; ok && !h.flushed[prop] {
				prefixes := ctx.targets.Prefixes(PrefixNone, f) &^ PrefixNone
				prefixes.each(func(vp VendorPrefix) {
					*dest = append(*dest, newProp(prop, sizeVal{Kw: s.Kw, VP: vp}))
				})
			}
		}
		*dest = append(*dest, newProp(prop, v))
		h.flushed[prop] = true
	}
	logical := func(prop, key string) {
		if logicalSupported {
			property(prop, key)
		} else {
			property(sizePhysical[prop], key)
		}
	}
	property("width", "width")
	property("min-width", "min-width")
	property("max-width", "max-width")
	property("height", "height")
	property("min-height", "min-height")
	property("max-height", "max-height")
	logical("block-size", "block-size")
	logical("min-block-size", "min-block-size")
	logical("max-block-size", "max-block-size")
	logical("inline-size", "inline-size")
	logical("min-inline-size", "min-inline-size")
	logical("max-inline-size", "max-inline-size")
}
