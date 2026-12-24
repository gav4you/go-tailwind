// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's DeclarationHandler
// (src/declaration.rs) and DeclarationBlock::minify.

package lightningcss

import "slices"

type declContext uint8

const (
	contextNone declContext = iota
	contextStyleRule
	contextKeyframes
)

// handlerContext is PropertyHandlerContext.
type handlerContext struct {
	targets     Targets
	isImportant bool
	context     declContext
	mctx        *minifyContext
}

// addDarkRule is PropertyHandlerContext::add_dark_rule.
func (c *handlerContext) addDarkRule(pr Property) {
	c.mctx.extra.dark = append(c.mctx.extra.dark, pr)
}

// addConditionalProperty is PropertyHandlerContext::add_conditional_property:
// pr goes in a copy of the rule for the browsers that meet the condition.
func (c *handlerContext) addConditionalProperty(condition *SupportsCondition, pr Property) {
	if c.context != contextStyleRule {
		return
	}
	extra := &c.mctx.extra
	i := slices.IndexFunc(extra.supports, func(e supportsEntry) bool { return e.Condition.equal(condition) })
	if i < 0 {
		i = len(extra.supports)
		extra.supports = append(extra.supports, supportsEntry{Condition: condition})
	}
	decls := &extra.supports[i].Decls
	if c.isImportant {
		decls.Important = append(decls.Important, pr)
	} else {
		decls.Normal = append(decls.Normal, pr)
	}
}

// addUnparsedFallbacks is PropertyHandlerContext::add_unparsed_fallbacks: pr,
// an unparsed declaration, with its colours in the oldest syntax the targets
// need. The newer ones become conditional properties.
func (c *handlerContext) addUnparsedFallbacks(pr Property) Property {
	if c.context != contextStyleRule {
		return pr
	}
	return c.addTokenFallbacks(pr)
}

func (c *handlerContext) addTokenFallbacks(pr Property) Property {
	lowest, newer := pr.Tokens.fallbacks(c.targets)
	for _, f := range newer {
		pr.Tokens = f.Tokens
		c.addConditionalProperty(f.Condition, pr)
	}
	pr.Tokens = lowest
	return pr
}

// propertyHandler is one of the DeclarationHandler's member handlers.
type propertyHandler interface {
	handle(pr *Property, decls *[]Property, ctx *handlerContext) bool
	finalize(decls *[]Property, ctx *handlerContext)
}

// declarationHandler is DeclarationHandler.
type declarationHandler struct {
	handlers    []propertyHandler
	custom      map[string]int
	decls       []Property
	direction   *Property
	unicodeBidi *Property
}

// newHandlers builds the member handlers in DeclarationHandler's order:
// background, border, outline, flex, grid, align, size, margin, padding,
// scroll_margin, scroll_padding, font, text, list, transition, animation,
// display, position, inset, overflow, transform, box_shadow, mask,
// container, color_scheme, fallback, prefix. Handlers not ported yet are
// left out; their properties pass through in place.
func newHandlers() []propertyHandler {
	var hs []propertyHandler
	add := func(h propertyHandler) {
		if h != nil {
			hs = append(hs, h)
		}
	}
	for _, f := range handlerOrder {
		if f != nil {
			add(f())
		}
	}
	return hs
}

var handlerOrder = []func() propertyHandler{
	func() propertyHandler { return &backgroundHandler{} },
	func() propertyHandler { return &borderHandler{} },
	func() propertyHandler { return &outlineHandler{} },
	func() propertyHandler { return &flexHandler{} },
	func() propertyHandler { return &gridHandler{} },
	func() propertyHandler { return &alignHandler{} },
	func() propertyHandler { return newSizeHandler() },
	func() propertyHandler {
		return newSideHandler("margin-", catPhysical, "LogicalMargin", "LogicalMarginShorthand")
	},
	func() propertyHandler {
		return newSideHandler("padding-", catPhysical, "LogicalPadding", "LogicalPaddingShorthand")
	},
	func() propertyHandler { return newSideHandler("scroll-margin-", catPhysical, "", "") },
	func() propertyHandler { return newSideHandler("scroll-padding-", catPhysical, "", "") },
	func() propertyHandler { return &fontHandler{} },
	func() propertyHandler { return &textHandler{} },
	func() propertyHandler { return &listHandler{} },
	func() propertyHandler { return &transitionHandler{} },
	func() propertyHandler { return &animationHandler{} },
	func() propertyHandler { return &displayHandler{} },
	func() propertyHandler { return &positionHandler{} },
	func() propertyHandler { return newSideHandler("inset-", catLogical, "LogicalInset", "LogicalInset") },
	func() propertyHandler { return &overflowHandler{} },
	func() propertyHandler { return &transformHandler{} },
	func() propertyHandler { return &boxShadowHandler{} },
	func() propertyHandler { return &maskHandler{} },
	func() propertyHandler { return &containerHandler{} },
	func() propertyHandler { return colorSchemeHandler{} },
	func() propertyHandler { return &fallbackHandler{} },
	func() propertyHandler { return &prefixHandler{} },
}

func newDeclarationHandler() *declarationHandler {
	return &declarationHandler{handlers: newHandlers(), custom: map[string]int{}}
}

func (h *declarationHandler) handleProperty(pr *Property, ctx *handlerContext) bool {
	for _, x := range h.handlers {
		if x.handle(pr, &h.decls, ctx) {
			return true
		}
	}
	return h.handleAll(pr) || h.handleCustomProperty(pr, ctx)
}

// handleAll is DeclarationHandler::handle_all.
func (h *declarationHandler) handleAll(pr *Property) bool {
	switch {
	case pr.typed("unicode-bidi"):
		c := *pr
		h.unicodeBidi = &c
		return true
	case pr.typed("direction"):
		c := *pr
		h.direction = &c
		return true
	case pr.ID.All:
		nh := &declarationHandler{handlers: newHandlers(), custom: map[string]int{}, unicodeBidi: h.unicodeBidi, direction: h.direction}
		// custom_properties is an IndexMap: insertion order.
		for _, i := range h.customOrder() {
			nh.custom[h.decls[i].ID.Name] = len(nh.decls)
			nh.decls = append(nh.decls, h.decls[i])
		}
		nh.decls = append(nh.decls, *pr)
		*h = *nh
		return true
	}
	return false
}

func (h *declarationHandler) customOrder() []int {
	idx := make([]int, 0, len(h.custom))
	for _, i := range h.custom {
		idx = append(idx, i)
	}
	for a := 1; a < len(idx); a++ {
		for b := a; b > 0 && idx[b] < idx[b-1]; b-- {
			idx[b], idx[b-1] = idx[b-1], idx[b]
		}
	}
	return idx
}

func (h *declarationHandler) handleCustomProperty(pr *Property, ctx *handlerContext) bool {
	if !pr.Custom() || !pr.ID.isCustomDashed() {
		return false
	}
	i, seen := h.custom[pr.ID.Name]
	if seen && propertyEqual(&h.decls[i], pr) {
		return true
	}
	np := *pr
	if ctx.context != contextKeyframes {
		// KeyframesRule adds its own.
		np = ctx.addTokenFallbacks(np)
	}
	if seen {
		h.decls[i] = np
	} else {
		h.custom[np.ID.Name] = len(h.decls)
		h.decls = append(h.decls, np)
	}
	return true
}

func (h *declarationHandler) finalize(ctx *handlerContext) {
	if h.direction != nil {
		h.decls = append(h.decls, *h.direction)
		h.direction = nil
	}
	if h.unicodeBidi != nil {
		h.decls = append(h.decls, *h.unicodeBidi)
		h.unicodeBidi = nil
	}
	for _, x := range h.handlers {
		x.finalize(&h.decls, ctx)
	}
	h.custom = map[string]int{}
}

func propertyEqual(a, b *Property) bool {
	if !a.ID.Equal(b.ID) || a.Unparsed != b.Unparsed {
		return false
	}
	pa, pb := keyPrinter(), keyPrinter()
	pa.writeValueKey(a)
	pb.writeValueKey(b)
	return pa.equalKey(pb)
}

// writeValueKey prints a value for equality checks.
func (p *Printer) writeValueKey(pr *Property) {
	if pr.Value != nil {
		p.WriteByte('T')
		pr.Value.ToCSS(p)
		return
	}
	p.WriteTokenList(pr.Tokens, pr.Custom())
}

// minifyDeclarations is DeclarationBlock::minify.
func minifyDeclarations(d *DeclarationBlock, mctx *minifyContext, dctx declContext) {
	ctx := &handlerContext{targets: mctx.targets, context: dctx, mctx: mctx}
	if mctx.normal == nil {
		mctx.normal, mctx.important = newDeclarationHandler(), newDeclarationHandler()
	}
	normal, important := mctx.normal, mctx.important
	for i := range d.Important {
		ctx.isImportant = true
		if !important.handleProperty(&d.Important[i], ctx) {
			important.decls = append(important.decls, d.Important[i])
		}
	}
	for i := range d.Normal {
		ctx.isImportant = false
		if !normal.handleProperty(&d.Normal[i], ctx) {
			normal.decls = append(normal.decls, d.Normal[i])
		}
	}
	ctx.isImportant = false
	normal.finalize(ctx)
	ctx.isImportant = true
	important.finalize(ctx)
	d.Important, important.decls = important.decls, nil
	d.Normal, normal.decls = normal.decls, nil
}
