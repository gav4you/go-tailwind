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
	custom      map[string]int // the places of custom properties in decls
	decls       []Property
	kept        int // how many custom properties are at the front since the last "all"
	direction   *Property
	unicodeBidi *Property
}

// newHandlers builds the member handlers, in DeclarationHandler's order.
func newHandlers() []propertyHandler {
	return []propertyHandler{
		&backgroundHandler{},
		&borderHandler{},
		&outlineHandler{},
		&flexHandler{},
		&gridHandler{},
		&alignHandler{},
		newSizeHandler(),
		newSideHandler("margin-", catPhysical, "LogicalMargin", "LogicalMarginShorthand"),
		newSideHandler("padding-", catPhysical, "LogicalPadding", "LogicalPaddingShorthand"),
		newSideHandler("scroll-margin-", catPhysical, "", ""),
		newSideHandler("scroll-padding-", catPhysical, "", ""),
		&fontHandler{},
		&textHandler{},
		&listHandler{},
		&transitionHandler{},
		&animationHandler{},
		&displayHandler{},
		&positionHandler{},
		newSideHandler("inset-", catLogical, "LogicalInset", "LogicalInset"),
		&overflowHandler{},
		&transformHandler{},
		&boxShadowHandler{},
		&maskHandler{},
		&containerHandler{},
		colorSchemeHandler{},
		&fallbackHandler{},
		&prefixHandler{},
	}
}

// categories returns those that can matter in the next rule. Handlers for
// properties without a shorthand that keeps the last category have one too.
func (h *declarationHandler) categories() (all [6]*lastCategory) {
	n := 0
	for _, x := range h.handlers {
		switch x := x.(type) {
		case *borderHandler:
			all[n] = &x.cat
			n++
		case *sideHandler:
			all[n] = &x.cat
			n++
		}
	}
	return all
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
		// It resets everything but custom properties and those two. More than one
		// is a mistake, so those that stay from the one before are not moved.
		kept := h.decls[:h.kept]
		for i := h.kept; i < len(h.decls); i++ {
			d := h.decls[i]
			if place, ok := h.custom[d.ID.Name]; ok && place == i {
				h.custom[d.ID.Name] = len(kept)
				kept = append(kept, d)
			}
		}
		h.kept = len(kept)
		h.decls = append(kept, *pr)
		h.handlers = newHandlers()
		for _, c := range h.categories() {
			c.changed = true
		}
		return true
	}
	return false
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
	h.custom, h.kept = map[string]int{}, 0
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
