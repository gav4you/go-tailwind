// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's DeclarationHandler
// (src/declaration.rs) and DeclarationBlock::minify.

package lightningcss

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
}

// propertyHandler is one of the DeclarationHandler's member handlers.
type propertyHandler interface {
	handle(pr *Property, decls *[]Property, ctx *handlerContext) bool
	finalize(decls *[]Property, ctx *handlerContext)
}

// declarationHandler is DeclarationHandler.
type declarationHandler struct {
	handlers []propertyHandler
	custom   map[string]int
	decls    []Property
}

// newHandlers builds the member handlers in DeclarationHandler's order.
var newHandlers = func() []propertyHandler { return nil }

func newDeclarationHandler() *declarationHandler {
	return &declarationHandler{handlers: newHandlers(), custom: map[string]int{}}
}

func (h *declarationHandler) handleProperty(pr *Property, ctx *handlerContext) bool {
	for _, x := range h.handlers {
		if x.handle(pr, &h.decls, ctx) {
			return true
		}
	}
	return h.handleCustomProperty(pr)
}

func (h *declarationHandler) handleCustomProperty(pr *Property) bool {
	if !pr.Custom() || !pr.ID.isCustomDashed() {
		return false
	}
	if i, ok := h.custom[pr.ID.Name]; ok {
		if propertyEqual(&h.decls[i], pr) {
			return true
		}
		h.decls[i] = *pr
	} else {
		h.custom[pr.ID.Name] = len(h.decls)
		h.decls = append(h.decls, *pr)
	}
	return true
}

func (h *declarationHandler) finalize(ctx *handlerContext) {
	for _, x := range h.handlers {
		x.finalize(&h.decls, ctx)
	}
	h.custom = map[string]int{}
}

func propertyEqual(a, b *Property) bool {
	if !a.ID.Equal(b.ID) || a.Unparsed != b.Unparsed {
		return false
	}
	pa, pb := &Printer{Minify: true}, &Printer{Minify: true}
	pa.writeValueKey(a)
	pb.writeValueKey(b)
	return pa.String() == pb.String()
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
	ctx := &handlerContext{targets: mctx.targets, context: dctx}
	normal, important := newDeclarationHandler(), newDeclarationHandler()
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
	d.Important = important.decls
	d.Normal = normal.decls
}
