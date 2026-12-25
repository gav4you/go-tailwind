// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the selector parser of parcel_selectors 0.28.3 (parser.rs,
// builder.rs specificity) and of lightningcss 1.0.0-alpha.72's selector.rs
// (pseudo-class and pseudo-element tables, serialization, is_compatible,
// get_prefix, downlevel_selectors, is_equivalent). What CSS modules add to
// selectors is not ported.

package lightningcss

import (
	"strconv"
	"strings"
)

type compKind uint8

const (
	cCombinator compKind = iota
	cNamespace           // before a type selector: svg|, *| or |
	cLocalName
	cUniversal // ExplicitUniversalType
	cID
	cClass
	cAttrExists
	cAttr
	cRoot
	cEmpty
	cScope
	cHost
	cNth
	cNthOf
	cIs
	cWhere
	cNot
	cHas
	cAny
	cPseudoClass
	cPseudoElement
	cPart
	cSlotted
	cNesting
)

type combinator uint8

const (
	combDescendant combinator = iota
	combChild
	combNextSibling
	combLaterSibling
	// These stand before a pseudo-element and print as nothing.
	combPseudoElement
	combPart
	combSlotAssignment
	// These are not CSS: see flagDeepCombinator.
	combDeepDescendant // >>>
	combDeep           // /deep/
)

type nthType uint8

const (
	nthChild nthType = iota
	nthLastChild
	nthOfType
	nthLastOfType
	nthOnlyChild
	nthOnlyOfType
	nthCol
	nthLastCol
)

type nthData struct {
	ty         nthType
	isFunction bool
	a, b       int32
}

const (
	caseSensitive uint8 = iota
	caseInsensitiveIfHTML
	caseAsciiInsensitive
	caseExplicitSensitive
)

// component is one parcel_selectors Component.
type component struct {
	kind   compKind
	comb   combinator
	name   string // local name, class, id, attribute name, pseudo name; namespace prefix as printed
	ns     string // attribute namespace prefix as printed: svg| or *|
	value  string // attribute value
	op     string // attribute operator
	cs     uint8  // attribute case sensitivity
	nth    nthData
	list   []Selector // :is :where :not :has :-webkit-any :nth-*(of) :host ::slotted ::cue
	prefix VendorPrefix
	args   []Token // functional pseudo arguments; a list of names as idents
	fn     bool    // functional pseudo
	custom bool    // unknown pseudo-class or -element
}

// Selector holds components in source order, combinators in between.
type Selector []component

// SelectorList is a comma-separated list of selectors.
type SelectorList []Selector

func (s Selector) clone() Selector {
	out := make(Selector, len(s))
	for i, c := range s {
		out[i] = c
		if c.list != nil {
			out[i].list = cloneList(c.list)
		}
	}
	return out
}

// countParts is how many components the selectors have, with those in functions.
func countParts(list []Selector) int {
	n := 0
	for _, s := range list {
		n += len(s)
		for i := range s {
			n += countParts(s[i].list)
		}
	}
	return n
}

func cloneList(l []Selector) []Selector {
	out := make([]Selector, len(l))
	for i, s := range l {
		out[i] = s.clone()
	}
	return out
}

// ---- parsing ----

const (
	stSkipDefaultNS uint16 = 1 << iota
	stAfterSlotted
	stAfterPart
	stAfterPseudoElement
	stAfterNonStatefulPseudoElement
	stDisallowCombinators
	stDisallowPseudos
	stAfterNesting
	stAfterWebkitScrollbar
	stAfterViewTransition
	stAfterUnknownPseudoElement

	stAfterPseudo = stAfterPart | stAfterSlotted | stAfterPseudoElement
)

var errSelector = errCustom("invalid selector")

// selectorParser is parseSelector or a form of parse_relative_selector.
type selectorParser func(p *Parser, state *uint16) (Selector, error)

// parseSelectorList is SelectorList::parse_with_state, with parse for each
// selector. With recovery (ParseErrorRecovery::IgnoreInvalidSelector) an
// invalid selector is dropped and the rest kept, even none: :is().
func parseSelectorList(p *Parser, state *uint16, recovery bool, parse selectorParser) (SelectorList, error) {
	original := *state
	var list SelectorList
	for {
		s, err := ParseUntilBefore(p, DelimComma, func(p *Parser) (Selector, error) {
			st := original
			s, err := parse(p, &st)
			*state |= st & stAfterNesting
			return s, err
		})
		if err == nil {
			list = append(list, s)
		} else if !recovery {
			return nil, err
		}
		for {
			tok, err := p.Next()
			if err != nil {
				return list, nil
			}
			if tok.Type == TComma {
				break
			}
		}
	}
}

// parseRelativeSelector is parcel_selectors' parse_relative_selector with
// NestingRequirement::Implicit (a style rule nested in a style rule): a
// leading combinator is relative to the parent (& > .b), and a selector
// without & is a descendant of it (& .b), as add_nesting_prefix does.
func parseRelativeSelector(p *Parser, state *uint16) (Selector, error) {
	return parseRelative(p, state, true)
}

// parseRelative is parse_relative_selector; implicit selects
// NestingRequirement::Implicit (& is the anchor) over None (:scope).
func parseRelative(p *Parser, state *uint16, implicit bool) (Selector, error) {
	st := p.State()
	var comb combinator
	found := false
	if tok, err := p.Next(); err == nil && tok.Type == TDelim {
		switch tok.Delim {
		case '>':
			comb, found = combChild, true
		case '+':
			comb, found = combNextSibling, true
		case '~':
			comb, found = combLaterSibling, true
		}
	}
	if !found {
		p.Reset(st)
	}
	sel, err := parseSelector(p, state)
	if err != nil {
		return nil, err
	}
	if found {
		anchor := component{kind: cScope}
		if implicit {
			anchor = component{kind: cNesting}
		}
		return append(Selector{anchor, {kind: cCombinator, comb: comb}}, sel...), nil
	}
	if implicit && *state&stAfterNesting == 0 {
		return append(Selector{{kind: cNesting}, {kind: cCombinator, comb: combDescendant}}, sel...), nil
	}
	return sel, nil
}

func parseSelector(p *Parser, state *uint16) (Selector, error) {
	deep := p.t.flags&flagDeepCombinator != 0
	var sel Selector
	for {
		var empty bool
		var err error
		sel, empty, err = parseCompound(p, state, sel)
		if err != nil {
			return nil, err
		}
		if empty {
			return nil, errSelector
		}
		if *state&stAfterPseudo != 0 {
			if _, err := p.Next(); err == nil {
				return nil, errSelector
			}
			break
		}
		var comb combinator
		anyWS, found := false, false
	inner:
		for {
			before := p.State()
			tok, err := p.NextIncludingWhitespace()
			if err != nil {
				break
			}
			switch {
			case tok.Type == TWhiteSpace:
				anyWS = true
				continue
			case tok.Type == TDelim && tok.Delim == '>':
				comb, found = combChild, true
				if deep && p.Try(func(p *Parser) error {
					if err := p.ExpectDelim('>'); err != nil {
						return err
					}
					return p.ExpectDelim('>')
				}) == nil {
					comb = combDeepDescendant
				}
			case tok.Type == TDelim && tok.Delim == '+':
				comb, found = combNextSibling, true
			case tok.Type == TDelim && tok.Delim == '~':
				comb, found = combLaterSibling, true
			case tok.Type == TDelim && tok.Delim == '/' && deep:
				// Upstream leaves out any other slash at the end of a selector.
				if p.Try(func(p *Parser) error {
					if err := p.ExpectIdentMatching("deep"); err != nil {
						return err
					}
					return p.ExpectDelim('/')
				}) == nil {
					comb, found = combDeep, true
				}
			default:
				p.Reset(before)
				if anyWS {
					comb, found = combDescendant, true
				}
			}
			break inner
		}
		if !found {
			break
		}
		if *state&stDisallowCombinators != 0 {
			return nil, errSelector
		}
		sel = append(sel, component{kind: cCombinator, comb: comb})
	}
	return sel, nil
}

func parseCompound(p *Parser, state *uint16, sel Selector) (Selector, bool, error) {
	p.SkipWhitespace()
	empty := true
	if p.Try(func(p *Parser) error { return p.ExpectDelim('&') }) == nil {
		*state |= stAfterNesting
		sel = append(sel, component{kind: cNesting})
		empty = false
	}
	// type selector
	ns, name, found, err := parseQualifiedName(p, false)
	if err != nil {
		return nil, false, err
	}
	if found {
		if *state&stAfterPseudo != 0 {
			return nil, false, errSelector
		}
		if ns != "" {
			sel = append(sel, component{kind: cNamespace, name: ns})
		}
		if name != "" {
			sel = append(sel, component{kind: cLocalName, name: name})
		} else {
			sel = append(sel, component{kind: cUniversal})
		}
		empty = false
	}
	for {
		if p.t.parts++; p.t.parts > maxParts(len(p.t.input)) {
			panic(tooMuch{tooManyParts, p.t.place()})
		}
		c, ok, err := parseSimple(p, state)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			break
		}
		empty = false
		switch {
		case c.kind == cPart:
			*state |= stAfterPart
			sel = append(sel, component{kind: cCombinator, comb: combPart})
		case c.kind == cSlotted:
			*state |= stAfterSlotted
			sel = append(sel, component{kind: cCombinator, comb: combSlotAssignment})
		case c.kind == cPseudoElement && c.custom:
			*state |= stAfterUnknownPseudoElement
		case c.kind == cPseudoElement:
			*state |= stAfterPseudoElement
			sel = append(sel, component{kind: cCombinator, comb: combPseudoElement})
			if strings.HasPrefix(c.name, "-webkit-") {
				*state |= stAfterWebkitScrollbar
			}
			if strings.HasPrefix(c.name, "view-transition-") {
				*state |= stAfterViewTransition
			}
		}
		sel = append(sel, c)
	}
	return sel, empty, nil
}

// parseQualifiedName is parse_qualified_name: a type selector or, with
// inAttr, an attribute's name. ns is the namespace prefix as it prints, with
// its bar (svg|, *| or |), empty without one; name is empty for *. found is
// false when no name starts here.
func parseQualifiedName(p *Parser, inAttr bool) (ns, name string, found bool, err error) {
	// next reads a token: kind is 'i' for an identifier, '*', '|', 'e' at the
	// end, or 0.
	next := func() (name string, kind rune) {
		tok, err := p.NextIncludingWhitespace()
		switch {
		case err != nil:
			return "", 'e'
		case tok.Type == TIdent:
			return tok.Value, 'i'
		case tok.Type == TDelim && (tok.Delim == '*' || tok.Delim == '|'):
			return "", tok.Delim
		}
		return "", 0
	}
	start := p.State()
	name, kind := next()
	if kind == 0 || kind == 'e' {
		p.Reset(start)
		return "", "", false, nil
	}
	if kind != '|' {
		after := p.State()
		if _, bar := next(); bar != '|' {
			p.Reset(after)
			if inAttr && kind == '*' {
				return "", "", false, errSelector
			}
			return "", name, true, nil
		}
		ns = "*"
		if kind == 'i' {
			var b strings.Builder
			serializeIdentifier(&b, name)
			ns = b.String()
		}
	}
	name, kind = next()
	switch {
	case kind == 'i', kind == '*' && !inAttr:
		return ns + "|", name, true, nil
	case kind == 'e' && !inAttr:
		return "", "", false, nil // upstream takes the bar at the end of "&|" for nothing
	}
	return "", "", false, errSelector
}

func isCSS2PseudoElement(name string) bool {
	switch toLower(name) {
	case "before", "after", "first-line", "first-letter":
		return true
	}
	return false
}

// parseSimple is parse_one_simple_selector; ok is false when none starts here.
func parseSimple(p *Parser, state *uint16) (c component, ok bool, err error) {
	start := p.State()
	tok, err := p.NextIncludingWhitespace()
	if err != nil {
		p.Reset(start)
		return c, false, nil
	}
	switch {
	case tok.Type == TIDHash:
		if *state&stAfterPseudo != 0 {
			return c, false, errSelector
		}
		return component{kind: cID, name: tok.Value}, true, nil
	case tok.Type == TDelim && tok.Delim == '.':
		if *state&stAfterPseudo != 0 {
			return c, false, errSelector
		}
		t, err := p.NextIncludingWhitespace()
		if err != nil || t.Type != TIdent {
			return c, false, errSelector
		}
		return component{kind: cClass, name: t.Value}, true, nil
	case tok.Type == TSquareBracketBlock:
		if *state&stAfterPseudo != 0 {
			return c, false, errSelector
		}
		c, err := ParseNestedBlock(p, parseAttribute)
		return c, err == nil, err
	case tok.Type == TColon:
		t, err := p.NextIncludingWhitespace()
		if err != nil {
			return c, false, err
		}
		single := true
		if t.Type == TColon {
			single = false
			if t, err = p.NextIncludingWhitespace(); err != nil {
				return c, false, err
			}
		}
		if t.Type != TIdent && t.Type != TFunction {
			return c, false, errSelector
		}
		name, functional := t.Value, t.Type == TFunction
		switch {
		case !single || isCSS2PseudoElement(name):
			if *state&(stAfterPseudoElement|stDisallowPseudos) != 0 {
				return c, false, errSelector
			}
			if functional {
				c, err = ParseNestedBlock(p, func(p *Parser) (component, error) {
					return parseFunctionalPseudoElement(p, name, state)
				})
			} else {
				c = parsePseudoElement(name)
			}
			if err == nil && *state&stAfterSlotted != 0 && !validAfterSlotted(&c) {
				err = errSelector
			}
		case functional:
			c, err = ParseNestedBlock(p, func(p *Parser) (component, error) {
				return parseFunctionalPseudoClass(p, name, state)
			})
		default:
			c, err = parseSimplePseudoClass(name, *state)
		}
		return c, err == nil, err
	case tok.Type == TDelim && tok.Delim == '&':
		*state |= stAfterNesting
		return component{kind: cNesting}, true, nil
	}
	p.Reset(start)
	return c, false, nil
}

// parseInnerCompound is parse_inner_compound_selector: the selector in
// :host() and ::slotted().
func parseInnerCompound(p *Parser, state *uint16) ([]Selector, error) {
	child := *state | stDisallowPseudos | stDisallowCombinators
	sel, err := parseSelector(p, &child)
	if err != nil {
		return nil, err
	}
	*state |= child & stAfterNesting
	return []Selector{sel}, nil
}

func parseAttribute(p *Parser) (component, error) {
	p.SkipWhitespace()
	ns, name, found, err := parseQualifiedName(p, true)
	if err != nil || !found {
		return component{}, errSelector
	}
	if ns == "|" { // the same as no prefix, for an attribute
		ns = ""
	}
	tok, err := p.Next()
	if err != nil {
		return component{kind: cAttrExists, ns: ns, name: name}, nil
	}
	var op string
	switch {
	case tok.Type == TDelim && tok.Delim == '=':
		op = "="
	case tok.Type == TIncludeMatch:
		op = "~="
	case tok.Type == TDashMatch:
		op = "|="
	case tok.Type == TPrefixMatch:
		op = "^="
	case tok.Type == TSubstringMatch:
		op = "*="
	case tok.Type == TSuffixMatch:
		op = "$="
	default:
		return component{}, errSelector
	}
	val, err := p.ExpectIdentOrString()
	if err != nil {
		return component{}, errSelector
	}
	cs := caseSensitive
	if ftok, err := p.Next(); err == nil {
		if ftok.Type != TIdent {
			return component{}, errSelector
		}
		switch toLower(ftok.Value) {
		case "i":
			cs = caseAsciiInsensitive
		case "s":
			cs = caseExplicitSensitive
		default:
			return component{}, errSelector
		}
	} else if ns == "" && htmlCaseInsensitiveAttrs[toLower(name)] {
		cs = caseInsensitiveIfHTML
	}
	return component{kind: cAttr, ns: ns, name: name, op: op, value: val, cs: cs}, nil
}

var htmlCaseInsensitiveAttrs = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Fields(`accept accept-charset align alink axis bgcolor charset checked clear codetype color compact declare defer dir direction disabled enctype face frame hreflang http-equiv lang language link media method multiple nohref noresize noshade nowrap readonly rel rev rules scope scrolling selected shape target text type valign valuetype vlink`) {
		m[s] = true
	}
	return m
}()

// parseRawTokens is TokenList::parse_raw (for custom functional pseudos).
func parseRawTokens(p *Parser) ([]Token, error) {
	var out []Token
	var rec func(p *Parser, depth int) error
	rec = func(p *Parser, depth int) error {
		if depth > 500 {
			return errCustom("maximum nesting depth")
		}
		for {
			tok, err := p.NextIncludingWhitespaceAndComments()
			if err != nil {
				return nil
			}
			switch tok.Type {
			case TParenthesisBlock, TSquareBracketBlock, TCurlyBracketBlock, TFunction:
				out = append(out, tok)
				if _, err := ParseNestedBlock(p, func(p *Parser) (struct{}, error) { return struct{}{}, rec(p, depth+1) }); err != nil {
					return err
				}
				switch tok.Type {
				case TSquareBracketBlock:
					out = append(out, Token{Type: TCloseSquareBracket})
				case TCurlyBracketBlock:
					out = append(out, Token{Type: TCloseCurlyBracket})
				default:
					out = append(out, Token{Type: TCloseParenthesis})
				}
			default:
				if tok.isParseError() {
					return errUnexpected(tok)
				}
				out = append(out, tok)
			}
		}
	}
	err := rec(p, 0)
	return out, err
}

// writeRawTokens is TokenList::to_css_raw.
func (p *Printer) writeRawTokens(tokens []Token) {
	for _, t := range tokens {
		switch {
		case p.Minify && t.Type == TWhiteSpace:
			p.WriteByte(' ')
		case p.Minify && t.Type == TComment:
		default:
			writeToken(&p.Builder, t)
		}
	}
}

var prefixedPseudoClasses = map[string]struct {
	key    string
	prefix VendorPrefix
}{
	"fullscreen": {"fullscreen", PrefixNone}, "-webkit-full-screen": {"fullscreen", PrefixWebKit},
	"-moz-full-screen": {"fullscreen", PrefixMoz}, "-ms-fullscreen": {"fullscreen", PrefixMs},
	"any-link": {"any-link", PrefixNone}, "-webkit-any-link": {"any-link", PrefixWebKit}, "-moz-any-link": {"any-link", PrefixMoz},
	"read-only": {"read-only", PrefixNone}, "-moz-read-only": {"read-only", PrefixMoz},
	"read-write": {"read-write", PrefixNone}, "-moz-read-write": {"read-write", PrefixMoz},
	"placeholder-shown": {"placeholder-shown", PrefixNone}, "-moz-placeholder": {"placeholder-shown", PrefixMoz},
	"-ms-input-placeholder": {"placeholder-shown", PrefixMs},
	"autofill":              {"autofill", PrefixNone}, "-webkit-autofill": {"autofill", PrefixWebKit}, "-o-autofill": {"autofill", PrefixO},
}

var simplePseudoClasses = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`hover active focus focus-visible focus-within current past future playing paused seeking buffering stalled muted volume-locked open closed modal picture-in-picture popover-open defined link local-link target target-within visited enabled disabled default checked indeterminate blank valid invalid in-range out-of-range required optional user-valid user-invalid active-view-transition`) {
		simplePseudoClasses[s] = true
	}
}

var webkitScrollbarPseudoClasses = map[string]bool{"horizontal": true, "vertical": true, "decrement": true, "increment": true, "start": true, "end": true, "double-button": true, "single-button": true, "no-button": true, "corner-present": true, "window-inactive": true}

func parseSimplePseudoClass(name string, state uint16) (component, error) {
	if state&(stAfterSlotted|stAfterNonStatefulPseudoElement) != 0 {
		return component{}, errSelector
	}
	lower := toLower(name)
	if state&stAfterPseudo == 0 {
		switch lower {
		case "first-child":
			return component{kind: cNth, nth: nthData{ty: nthChild, a: 0, b: 1}}, nil
		case "last-child":
			return component{kind: cNth, nth: nthData{ty: nthLastChild, a: 0, b: 1}}, nil
		case "only-child":
			return component{kind: cNth, nth: nthData{ty: nthOnlyChild, a: 0, b: 1}}, nil
		case "root":
			return component{kind: cRoot}, nil
		case "empty":
			return component{kind: cEmpty}, nil
		case "scope":
			return component{kind: cScope}, nil
		case "host":
			return component{kind: cHost}, nil
		case "first-of-type":
			return component{kind: cNth, nth: nthData{ty: nthOfType, a: 0, b: 1}}, nil
		case "last-of-type":
			return component{kind: cNth, nth: nthData{ty: nthLastOfType, a: 0, b: 1}}, nil
		case "only-of-type":
			return component{kind: cNth, nth: nthData{ty: nthOnlyOfType, a: 0, b: 1}}, nil
		}
	}
	if state&stAfterViewTransition != 0 && lower == "only-child" {
		return component{kind: cNth, nth: nthData{ty: nthOnlyChild, a: 0, b: 1}}, nil
	}
	c := component{kind: cPseudoClass}
	if pp, ok := prefixedPseudoClasses[lower]; ok {
		c.name, c.prefix = pp.key, pp.prefix
	} else if simplePseudoClasses[lower] || webkitScrollbarPseudoClasses[lower] {
		c.name = lower
	} else {
		c.name, c.custom = name, true
	}
	switch {
	case state&stAfterWebkitScrollbar != 0:
		if !(webkitScrollbarPseudoClasses[c.name] && !c.custom) && !(!c.custom && (c.name == "enabled" || c.name == "disabled" || c.name == "hover" || c.name == "active")) {
			return component{}, errSelector
		}
	case state&stAfterPseudoElement != 0:
		if c.custom || !(c.name == "active" || c.name == "hover" || c.name == "focus" || c.name == "focus-within" || c.name == "focus-visible") {
			return component{}, errSelector
		}
	default:
		if !c.custom && webkitScrollbarPseudoClasses[c.name] {
			return component{}, errSelector
		}
	}
	return c, nil
}

func parseFunctionalPseudoClass(p *Parser, name string, state *uint16) (component, error) {
	lower := toLower(name)
	// list parses the selectors in the parentheses. An & among them makes
	// the whole selector a nested one.
	list := func(kind compKind, flags uint16, recovery bool, parse selectorParser) (component, error) {
		child := *state | flags
		l, err := parseSelectorList(p, &child, recovery, parse)
		if err != nil {
			return component{}, err
		}
		*state |= child & stAfterNesting
		return component{kind: kind, list: l}, nil
	}
	const inner = stSkipDefaultNS | stDisallowPseudos
	nthTypes := map[string]nthType{"nth-child": nthChild, "nth-of-type": nthOfType, "nth-last-child": nthLastChild, "nth-last-of-type": nthLastOfType, "nth-col": nthCol, "nth-last-col": nthLastCol}
	if ty, ok := nthTypes[lower]; ok {
		if *state&stAfterPseudo != 0 {
			return component{}, errSelector
		}
		a, b, err := parseNth(p)
		if err != nil {
			return component{}, err
		}
		c := component{kind: cNth, nth: nthData{ty: ty, isFunction: true, a: a, b: b}}
		if ty != nthChild && ty != nthLastChild {
			return c, nil
		}
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("of") }) != nil {
			return c, nil
		}
		// Here an & does not.
		child := *state | inner
		c.kind = cNthOf
		c.list, err = parseSelectorList(p, &child, true, parseSelector)
		return c, err
	}
	switch lower {
	case "is":
		return list(cIs, inner, true, parseSelector)
	case "where":
		return list(cWhere, inner, true, parseSelector)
	case "not":
		return list(cNot, inner, false, parseSelector)
	case "host":
		if *state&stAfterPseudo != 0 {
			return component{}, errSelector
		}
		sel, err := parseInnerCompound(p, state)
		return component{kind: cHost, list: sel}, err
	case "has":
		// parse_has: a forgiving relative selector list
		// (NestingRequirement::None); a leading combinator is relative to an
		// implicit :scope.
		return list(cHas, 0, true, func(p *Parser, state *uint16) (Selector, error) { return parseRelative(p, state, false) })
	case "-webkit-any", "-moz-any":
		c, err := list(cAny, inner, true, parseSelector)
		if lower == "-webkit-any" {
			c.prefix = PrefixWebKit
		} else {
			c.prefix = PrefixMoz
		}
		return c, err
	}
	if *state&stAfterPseudo != 0 {
		return component{}, errSelector
	}
	switch lower {
	case "lang", "active-view-transition-type":
		parse := parseCustomIdentStr
		if lower == "lang" {
			parse = (*Parser).ExpectIdentOrString
		}
		names, err := ParseCommaSeparated(p, func(p *Parser) (Token, error) {
			s, err := parse(p)
			return Token{Type: TIdent, Value: s}, err
		})
		return component{kind: cPseudoClass, name: lower, fn: true, args: names}, err
	case "state":
		s, err := parseCustomIdentStr(p)
		return component{kind: cPseudoClass, name: lower, fn: true, args: []Token{{Type: TIdent, Value: s}}}, err
	case "dir":
		d, err := p.ExpectIdent()
		if err != nil {
			return component{}, err
		}
		d = toLower(d)
		if d != "ltr" && d != "rtl" {
			return component{}, errSelector
		}
		return component{kind: cPseudoClass, name: "dir", value: d}, nil
	}
	args, err := parseRawTokens(p)
	return component{kind: cPseudoClass, name: name, custom: true, fn: true, args: args}, err
}

// parseNth is cssparser's parse_nth.
func parseNth(p *Parser) (int32, int32, error) {
	tok, err := p.Next()
	if err != nil {
		return 0, 0, err
	}
	parseSignlessB := func(a, sign int32) (int32, int32, error) {
		t, err := p.Next()
		if err != nil {
			return 0, 0, err
		}
		if t.Type == TNumber && !t.HasSign && t.HasInt {
			return a, sign * t.IntValue, nil
		}
		return 0, 0, errUnexpected(t)
	}
	parseB := func(a int32) (int32, int32, error) {
		st := p.State()
		t, err := p.Next()
		if err == nil {
			switch {
			case t.Type == TDelim && t.Delim == '+':
				return parseSignlessB(a, 1)
			case t.Type == TDelim && t.Delim == '-':
				return parseSignlessB(a, -1)
			case t.Type == TNumber && t.HasSign && t.HasInt:
				return a, t.IntValue, nil
			}
		}
		p.Reset(st)
		return a, 0, nil
	}
	nDashDigits := func(s string) (int32, bool) {
		if len(s) >= 3 && equalFold(s[:2], "n-") {
			for _, c := range s[2:] {
				if c < '0' || c > '9' {
					return 0, false
				}
			}
			v, err := strconv.ParseInt(s[1:], 10, 32)
			if err != nil {
				return 0, false
			}
			return int32(v), true
		}
		return 0, false
	}
	switch {
	case tok.Type == TNumber && tok.HasInt:
		return 0, tok.IntValue, nil
	case tok.Type == TDimension && tok.HasInt:
		a := tok.IntValue
		switch toLower(tok.Unit) {
		case "n":
			return parseB(a)
		case "n-":
			return parseSignlessB(a, -1)
		}
		if b, ok := nDashDigits(tok.Unit); ok {
			return a, b, nil
		}
		return 0, 0, errUnexpected(tok)
	case tok.Type == TIdent:
		switch toLower(tok.Value) {
		case "even":
			return 2, 0, nil
		case "odd":
			return 2, 1, nil
		case "n":
			return parseB(1)
		case "-n":
			return parseB(-1)
		case "n-":
			return parseSignlessB(1, -1)
		case "-n-":
			return parseSignlessB(-1, -1)
		}
		s, a := tok.Value, int32(1)
		if strings.HasPrefix(s, "-") {
			s, a = s[1:], -1
		}
		if b, ok := nDashDigits(s); ok {
			return a, b, nil
		}
		return 0, 0, errUnexpected(tok)
	case tok.Type == TDelim && tok.Delim == '+':
		t, err := p.NextIncludingWhitespace()
		if err != nil {
			return 0, 0, err
		}
		if t.Type == TIdent {
			switch toLower(t.Value) {
			case "n":
				return parseB(1)
			case "n-":
				return parseSignlessB(1, -1)
			}
			if b, ok := nDashDigits(t.Value); ok {
				return 1, b, nil
			}
		}
		return 0, 0, errUnexpected(t)
	}
	return 0, 0, errUnexpected(tok)
}

var pseudoElementPrefixed = map[string]struct {
	key    string
	prefix VendorPrefix
}{
	"selection": {"selection", PrefixNone}, "-moz-selection": {"selection", PrefixMoz},
	"placeholder": {"placeholder", PrefixNone}, "-webkit-input-placeholder": {"placeholder", PrefixWebKit},
	"-moz-placeholder": {"placeholder", PrefixMoz}, "-ms-input-placeholder": {"placeholder", PrefixMoz},
	"backdrop": {"backdrop", PrefixNone}, "-webkit-backdrop": {"backdrop", PrefixWebKit},
	"file-selector-button": {"file-selector-button", PrefixNone}, "-webkit-file-upload-button": {"file-selector-button", PrefixWebKit},
	"-ms-browse": {"file-selector-button", PrefixMs},
}

var simplePseudoElements = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`before after first-line first-letter details-content target-text search-text cue cue-region marker -webkit-scrollbar -webkit-scrollbar-button -webkit-scrollbar-track -webkit-scrollbar-track-piece -webkit-scrollbar-thumb -webkit-scrollbar-corner -webkit-resizer picker-icon checkmark view-transition grammar-error spelling-error`) {
		simplePseudoElements[s] = true
	}
}

func parsePseudoElement(name string) component {
	lower := toLower(name)
	if pp, ok := pseudoElementPrefixed[lower]; ok {
		return component{kind: cPseudoElement, name: pp.key, prefix: pp.prefix}
	}
	if simplePseudoElements[lower] {
		return component{kind: cPseudoElement, name: lower}
	}
	return component{kind: cPseudoElement, name: name, custom: true}
}

func parseFunctionalPseudoElement(p *Parser, name string, state *uint16) (component, error) {
	lower := toLower(name)
	c := component{kind: cPseudoElement, name: lower, fn: true}
	var err error
	switch lower {
	case "part":
		if *state&stAfterPseudo != 0 {
			return c, errSelector
		}
		c = component{kind: cPart}
		for {
			s, err := p.ExpectIdent()
			if err != nil {
				return c, err
			}
			c.args = append(c.args, Token{Type: TIdent, Value: s})
			if p.IsExhausted() {
				return c, nil
			}
		}
	case "slotted":
		if *state&stAfterPseudo != 0 {
			return c, errSelector
		}
		c = component{kind: cSlotted}
		c.list, err = parseInnerCompound(p, state)
	case "cue", "cue-region":
		var sel Selector
		sel, err = parseSelector(p, new(uint16))
		c.list = []Selector{sel}
	case "highlight", "picker":
		parse := (*Parser).ExpectIdent
		if lower == "highlight" {
			parse = parseCustomIdentStr
		}
		var s string
		s, err = parse(p)
		c.args = []Token{{Type: TIdent, Value: s}}
	case "view-transition-group", "view-transition-image-pair", "view-transition-old", "view-transition-new":
		c.args, err = parseViewTransitionPart(p)
	default:
		c.name, c.custom = name, true
		c.args, err = parseRawTokens(p)
	}
	return c, err
}

// parseViewTransitionPart is ViewTransitionPartSelector: * or a name, then
// classes. Like upstream, it lets one other token follow them.
func parseViewTransitionPart(p *Parser) ([]Token, error) {
	var part []Token
	p.SkipWhitespace()
	if p.Try(func(p *Parser) error { return p.ExpectDelim('*') }) == nil {
		part = append(part, Token{Type: TDelim, Delim: '*'})
	} else if s, err := TryParse(p, parseCustomIdentStr); err == nil {
		part = append(part, Token{Type: TIdent, Value: s})
	}
	for {
		dot, err := p.NextIncludingWhitespace()
		if err != nil || dot.Type != TDelim || dot.Delim != '.' {
			break
		}
		class, err := p.NextIncludingWhitespace()
		if err != nil || class.Type != TIdent {
			return nil, errSelector
		}
		part = append(part, dot, class)
	}
	if !p.IsExhausted() || part == nil {
		return nil, errSelector
	}
	return part, nil
}

// validAfterSlotted is valid_after_slotted: the pseudo-elements that
// ::slotted() can have.
func validAfterSlotted(c *component) bool {
	if c.kind != cPseudoElement || c.custom {
		return false
	}
	switch c.name {
	case "before", "after", "marker", "placeholder", "file-selector-button":
		return true
	}
	return false
}

// ---- queries ----

func (c *component) isCombinator() bool { return c.kind == cCombinator }

// hasCombinator is has_combinator: whether s has one that people write.
func hasCombinator(s Selector) bool {
	for i := range s {
		if s[i].kind == cCombinator && s[i].comb < combPseudoElement {
			return true
		}
	}
	return false
}

// lastCompound returns the rightmost compound (raw match order starts there).
func lastCompound(s Selector) Selector {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i].kind == cCombinator {
			return s[i+1:]
		}
	}
	return s
}

func isTypeComp(c *component) bool {
	return c != nil && (c.kind == cLocalName || c.kind == cUniversal)
}

// hasTypeSelector looks at the first component in raw match order: the
// first of the rightmost compound.
func hasTypeSelector(s Selector) bool {
	lc := lastCompound(s)
	if len(lc) > 0 && lc[0].kind == cNamespace {
		lc = lc[1:]
	}
	if len(lc) == 0 {
		return false
	}
	return isTypeComp(&lc[0])
}

func isSimple(s Selector) bool {
	for i := range s {
		if s[i].isCombinator() {
			return false
		}
	}
	return true
}

func shouldUnwrapIs(list []Selector) bool {
	return len(list) == 1 && !hasTypeSelector(list[0]) && isSimple(list[0])
}

// hasPseudoElement is has_pseudo_element, which leaves out ::part() and
// ::slotted().
func hasPseudoElement(s Selector) bool {
	for i := range s {
		if s[i].kind == cPseudoElement {
			return true
		}
	}
	return false
}

type specificity struct{ a, b, c uint32 }

func (s specificity) pack() uint32 {
	m := func(v uint32) uint32 {
		if v > 1023 {
			return 1023
		}
		return v
	}
	return m(s.a)<<20 | m(s.b)<<10 | m(s.c)
}

func unpack(v uint32) specificity { return specificity{v >> 20, (v >> 10) & 1023, v & 1023} }

func selectorSpecificity(s Selector) uint32 {
	var sp specificity
	maxOf := func(list []Selector) specificity {
		var m uint32
		for _, x := range list {
			if v := selectorSpecificity(x); v > m {
				m = v
			}
		}
		return unpack(m)
	}
	add := func(o specificity) { sp.a += o.a; sp.b += o.b; sp.c += o.c }
	for i := range s {
		c := &s[i]
		switch c.kind {
		case cCombinator:
		case cPseudoElement, cPart, cLocalName:
			sp.c++
		case cHost, cSlotted:
			if c.kind == cHost {
				sp.b++
			} else {
				sp.c++
			}
			for _, x := range c.list {
				add(unpack(selectorSpecificity(x)))
			}
		case cID:
			sp.a++
		case cClass, cAttr, cAttrExists, cRoot, cEmpty, cScope, cNth, cPseudoClass:
			sp.b++
		case cNthOf:
			sp.b++
			add(maxOf(c.list))
		case cNot, cIs, cAny:
			add(maxOf(c.list))
		}
	}
	return sp.pack()
}

// ---- equality ----

func compEqual(a, b *component) bool {
	if a.kind != b.kind || a.comb != b.comb || a.ns != b.ns || a.name != b.name || a.value != b.value || a.op != b.op ||
		a.cs != b.cs || a.nth != b.nth || a.prefix != b.prefix || a.fn != b.fn || a.custom != b.custom || len(a.list) != len(b.list) || len(a.args) != len(b.args) {
		return false
	}
	for i := range a.list {
		if !selectorEqual(a.list[i], b.list[i]) {
			return false
		}
	}
	for i := range a.args {
		if a.args[i] != b.args[i] {
			return false
		}
	}
	return true
}

func selectorEqual(a, b Selector) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !compEqual(&a[i], &b[i]) {
			return false
		}
	}
	return true
}

func listEqual(a, b SelectorList) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !selectorEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func isEquivalentPseudo(a, b *component) bool {
	if a.kind == b.kind && (a.kind == cPseudoClass || a.kind == cPseudoElement) && !a.custom && !b.custom && a.name == b.name {
		switch a.name {
		case "fullscreen", "any-link", "read-only", "read-write", "placeholder-shown", "autofill",
			"selection", "placeholder", "backdrop", "file-selector-button":
			return true
		}
	}
	return compEqual(a, b)
}

// isEquivalent is lightningcss's is_equivalent.
func isEquivalent(a, b []Selector) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if len(x) != len(y) {
			return false
		}
		for j := range x {
			cx, cy := &x[j], &y[j]
			var eq bool
			switch {
			case (cx.kind == cAny || cx.kind == cIs) && (cy.kind == cAny || cy.kind == cIs):
				eq = isEquivalent(cx.list, cy.list)
			case cx.kind == cPseudoClass || cx.kind == cPseudoElement:
				eq = isEquivalentPseudo(cx, cy)
			default:
				eq = compEqual(cx, cy)
			}
			if !eq {
				return false
			}
		}
	}
	return true
}

// ---- compatibility and prefixes ----

func selectorsCompatible(list []Selector, t Targets) bool {
	for _, s := range list {
		for i := range s {
			c := &s[i]
			var feature string
			switch c.kind {
			case cID, cClass, cLocalName:
				continue
			case cNamespace:
				feature = "Namespaces"
			case cUniversal, cAttrExists:
				feature = "Selectors2"
			case cAttr:
				if c.cs != caseSensitive {
					feature = "CaseInsensitive"
				} else if c.op == "=" || c.op == "~=" || c.op == "|=" {
					feature = "Selectors2"
				} else {
					feature = "Selectors3"
				}
			case cEmpty, cRoot:
				feature = "Selectors3"
			case cNot:
				if !t.IsCompatible("Selectors3") || !selectorsCompatible(c.list, t) {
					return false
				}
				continue
			case cNth:
				switch {
				case c.nth.ty == nthChild && c.nth.a == 0 && c.nth.b == 1:
					feature = "Selectors2"
				case c.nth.ty == nthCol || c.nth.ty == nthLastCol:
					return false
				default:
					feature = "Selectors3"
				}
			case cNthOf:
				if !t.IsCompatible("NthChildOf") || !selectorsCompatible(c.list, t) {
					return false
				}
				continue
			case cIs:
				if shouldUnwrapIs(c.list) && selectorsCompatible(c.list, t) {
					continue
				}
				feature = "IsSelector"
			case cWhere, cNesting:
				feature = "IsSelector"
			case cAny:
				return false
			case cHas:
				if !t.IsCompatible("HasSelector") || !selectorsCompatible(c.list, t) {
					return false
				}
				continue
			case cScope, cHost, cSlotted:
				feature = "Shadowdomv1"
			case cPart:
				feature = "PartPseudo"
			case cPseudoClass:
				if c.custom {
					return false
				}
				switch c.name {
				case "link", "visited", "active", "hover", "focus", "lang":
					feature = "Selectors2"
				case "checked", "disabled", "enabled", "target":
					feature = "Selectors3"
				case "any-link":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "AnyLink"
				case "indeterminate":
					feature = "IndeterminatePseudo"
				case "fullscreen":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "Fullscreen"
				case "focus-visible":
					feature = "FocusVisible"
				case "focus-within":
					feature = "FocusWithin"
				case "default":
					feature = "DefaultPseudo"
				case "dir":
					feature = "DirSelector"
				case "optional":
					feature = "OptionalPseudo"
				case "placeholder-shown":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "PlaceholderShown"
				case "read-only", "read-write":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "ReadOnlyWrite"
				case "valid", "invalid", "required":
					feature = "FormValidation"
				case "in-range", "out-of-range":
					feature = "InOutOfRange"
				case "state":
					feature = "StatePseudoClass"
				case "autofill":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "Autofill"
				default:
					return false
				}
			case cPseudoElement:
				if c.custom {
					return false
				}
				switch c.name {
				case "after", "before":
					feature = "Gencontent"
				case "first-line":
					feature = "FirstLine"
				case "first-letter":
					feature = "FirstLetter"
				case "details-content":
					feature = "DetailsContent"
				case "target-text":
					feature = "TargetText"
				case "search-text":
					feature = "SearchText"
				case "selection":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "Selection"
				case "placeholder":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "Placeholder"
				case "marker":
					feature = "MarkerPseudo"
				case "backdrop":
					if c.prefix != PrefixNone {
						return false
					}
					feature = "Dialog"
				case "highlight":
					feature = "Highlight"
				case "cue":
					feature = ternary(c.fn, "CueFunction", "Cue")
				case "view-transition", "view-transition-group", "view-transition-image-pair", "view-transition-old", "view-transition-new":
					feature = "ViewTransition"
				case "picker":
					feature = "Picker"
				case "picker-icon":
					feature = "PickerIcon"
				case "checkmark":
					feature = "Checkmark"
				case "grammar-error":
					feature = "GrammarError"
				case "spelling-error":
					feature = "SpellingError"
				default:
					return false
				}
			case cCombinator:
				switch c.comb {
				case combChild, combNextSibling:
					feature = "Selectors2"
				case combLaterSibling:
					feature = "Selectors3"
				default:
					continue
				}
			}
			if !t.IsCompatible(feature) {
				return false
			}
		}
	}
	return true
}

func compPrefix(c *component) VendorPrefix {
	switch c.kind {
	case cPseudoClass:
		if c.name == "lang" || c.name == "dir" {
			return PrefixNone
		}
		if !c.custom {
			switch c.name {
			case "fullscreen", "any-link", "read-only", "read-write", "placeholder-shown", "autofill":
				return c.prefix
			}
		}
	case cPseudoElement:
		if !c.custom {
			switch c.name {
			case "selection", "placeholder", "backdrop", "file-selector-button":
				return c.prefix
			}
		}
	case cIs, cWhere, cHas, cNot:
		return PrefixNone
	case cAny:
		return c.prefix
	}
	return 0
}

// getPrefix is lightningcss's get_prefix (components in raw match order;
// the result does not depend on the order within the checks it makes).
func getPrefix(list SelectorList) VendorPrefix {
	var prefix VendorPrefix
	for _, s := range list {
		for _, c := range rawMatchOrder(s) {
			p := compPrefix(c)
			if p != 0 {
				without := prefix &^ PrefixNone
				if without == 0 || without == p {
					prefix |= p
				} else {
					return 0
				}
			}
		}
	}
	return prefix
}

// rawMatchOrder lists a selector's components the way parcel_selectors
// stores them: rightmost compound first, combinators between, each
// compound in source order.
func rawMatchOrder(s Selector) []*component {
	var out []*component
	end := len(s)
	for i := len(s) - 1; i >= -1; i-- {
		if i == -1 || s[i].kind == cCombinator {
			for j := i + 1; j < end; j++ {
				out = append(out, &s[j])
			}
			if i >= 0 {
				out = append(out, &s[i])
			}
			end = i
		}
	}
	return out
}

func downlevelSelectors(list []Selector, t Targets) VendorPrefix {
	var necessary VendorPrefix
	for _, s := range list {
		for _, c := range rawMatchOrder(s) {
			necessary |= downlevelComponent(c, t)
		}
	}
	return necessary
}

// rtlLangs is RTL_LANGS (selector.rs).
var rtlLangs = []string{"ae", "ar", "arc", "bcc", "bqi", "ckb", "dv", "fa", "glk", "he", "ku", "mzn", "nqo", "pnb", "ps", "sd", "ug", "ur", "yi"}

func langListToSelectors(langs []Token) []Selector {
	out := make([]Selector, len(langs))
	for i, l := range langs {
		out[i] = Selector{{kind: cPseudoClass, name: "lang", fn: true, args: []Token{l}}}
	}
	return out
}

// downlevelDir is downlevel_dir: :dir() becomes :lang() of the
// right-to-left languages (or its negation), as a list in one :lang() when
// the targets support that, else through :is()/:not().
func downlevelDir(dir string, t Targets) component {
	langs := make([]Token, len(rtlLangs))
	for i, l := range rtlLangs {
		langs[i] = Token{Type: TIdent, Value: l}
	}
	if !t.ShouldCompile("LangSelectorList", FeatLangSelectorList) {
		c := component{kind: cPseudoClass, name: "lang", fn: true, args: langs}
		if dir == "ltr" {
			return component{kind: cNot, list: []Selector{{c}}}
		}
		return c
	}
	if dir == "ltr" {
		return component{kind: cNot, list: langListToSelectors(langs)}
	}
	return component{kind: cIs, list: langListToSelectors(langs)}
}

func downlevelComponent(c *component, t Targets) VendorPrefix {
	switch c.kind {
	case cPseudoClass:
		if c.custom {
			return 0
		}
		feature := map[string]string{"fullscreen": "PseudoClassFullscreen", "any-link": "PseudoClassAnyLink", "read-only": "PseudoClassReadOnly",
			"read-write": "PseudoClassReadWrite", "placeholder-shown": "PseudoClassPlaceholderShown", "autofill": "PseudoClassAutofill"}[c.name]
		switch c.name {
		case "dir":
			if t.ShouldCompile("DirSelector", FeatDirSelector) {
				*c = downlevelDir(c.value, t)
				return downlevelComponent(c, t)
			}
			return 0
		case "lang":
			// :lang() with several languages is not supported everywhere:
			// :is(:lang(a), :lang(b)).
			if len(c.args) > 1 && t.ShouldCompile("LangSelectorList", FeatLangSelectorList) {
				*c = component{kind: cIs, list: langListToSelectors(c.args)}
				return downlevelComponent(c, t)
			}
			return 0
		}
		if feature == "" {
			return 0
		}
		c.prefix = t.Prefixes(c.prefix, feature)
		return c.prefix
	case cPseudoElement:
		if c.custom {
			return 0
		}
		feature := map[string]string{"selection": "PseudoElementSelection", "placeholder": "PseudoElementPlaceholder",
			"backdrop": "PseudoElementBackdrop", "file-selector-button": "PseudoElementFileSelectorButton"}[c.name]
		if feature == "" {
			return 0
		}
		c.prefix = t.Prefixes(c.prefix, feature)
		return c.prefix
	case cIs:
		n := downlevelSelectors(c.list, t)
		allSimple := true
		for _, s := range c.list {
			if hasCombinator(s) {
				allSimple = false
			}
		}
		if t.ShouldCompile("IsSelector", FeatIsSelector) && !shouldUnwrapIs(c.list) && allSimple {
			n |= t.Prefixes(PrefixNone, "AnyPseudo")
		} else {
			n |= PrefixNone
		}
		return n
	case cNot:
		n := downlevelSelectors(c.list, t)
		if len(c.list) > 1 && t.ShouldCompile("NotSelectorList", FeatNotSelectorList) {
			inner := c.list
			c.list = []Selector{{component{kind: cIs, list: inner}}}
			if t.ShouldCompile("IsSelector", FeatIsSelector) {
				n |= t.Prefixes(PrefixNone, "AnyPseudo")
			} else {
				n |= PrefixNone
			}
		}
		return n
	case cWhere, cAny, cHas:
		return downlevelSelectors(c.list, t)
	}
	return 0
}

// ---- serialization ----

func (p *Printer) writeCombinator(c combinator) {
	switch c {
	case combChild:
		p.Delim('>', true)
	case combDescendant:
		p.WriteByte(' ')
	case combNextSibling:
		p.Delim('+', true)
	case combLaterSibling:
		p.Delim('~', true)
	case combDeepDescendant:
		p.Whitespace()
		p.WriteString(">>>")
		p.Whitespace()
	case combDeep:
		p.WriteString(" /deep/ ")
	}
}

func splitCompounds(s Selector) (compounds []Selector, combs []combinator) {
	start := 0
	for i := range s {
		if s[i].kind == cCombinator {
			compounds = append(compounds, s[start:i])
			combs = append(combs, s[i].comb)
			start = i + 1
		}
	}
	compounds = append(compounds, s[start:])
	return
}

func serializeSelector(p *Printer, s Selector, ctx *styleContext, isRelative bool) {
	compounds, combs := splitCompounds(s)
	compileNesting := p.Targets.ShouldCompile("Nesting", FeatNesting)
	first := true
	ci := 0
	for _, compound := range compounds {
		if isRelative && len(compound) > 0 && compound[0].kind == cScope {
			if ci < len(combs) {
				p.writeCombinator(combs[ci])
				ci++
			}
			compound = compound[1:]
			isRelative = false
		}
		if len(compound) == 0 {
			continue
		}
		hasLeadingNesting := first && compound[0].kind == cNesting
		firstIndex := 0
		if hasLeadingNesting {
			firstIndex = 1
		}
		first = false
		canElideNamespace, firstNonNamespace := true, firstIndex
		if firstIndex < len(compound) && compound[firstIndex].kind == cNamespace {
			canElideNamespace, firstNonNamespace = false, firstIndex+1
		}
		var next *combinator
		if ci < len(combs) {
			next = &combs[ci]
			ci++
		}
		step2 := true
		if firstNonNamespace == len(compound)-1 {
			if next != nil && (*next == combPseudoElement || *next == combSlotAssignment) {
			} else if compound[firstNonNamespace].kind == cUniversal {
				comps := compound
				swap := hasLeadingNesting && compileNesting
				if swap {
					comps = comps[1:]
				}
				for i := range comps {
					serializeComponent(p, &comps[i], ctx)
				}
				if swap {
					serializeNesting(p, ctx, false)
				}
				step2 = false
			}
		}
		if step2 {
			comps := compound
			if hasLeadingNesting && compileNesting && firstNonNamespace < len(compound) && isTypeComp(&compound[firstNonNamespace]) {
				for i := firstIndex; i <= firstNonNamespace; i++ {
					serializeComponent(p, &compound[i], ctx)
				}
				serializeComponent(p, &compound[0], ctx)
				comps = compound[firstNonNamespace+1:]
			} else if hasLeadingNesting && compileNesting {
				comps = compound[1:]
				serializeNesting(p, ctx, true)
			}
			for i := range comps {
				if comps[i].kind == cUniversal && canElideNamespace {
					continue
				}
				serializeComponent(p, &comps[i], ctx)
			}
		}
		if next != nil {
			p.writeCombinator(*next)
		}
	}
}

func serializeSelectorList(p *Printer, list []Selector, ctx *styleContext, isRelative bool) {
	for i, s := range list {
		if i > 0 {
			p.Delim(',', false)
		}
		serializeSelector(p, s, ctx, isRelative)
	}
}

func serializeNesting(p *Printer, ctx *styleContext, first bool) {
	p.checkLimit()
	if ctx != nil {
		if len(ctx.selectors) == 1 && (first || (!hasTypeSelector(ctx.selectors[0]) && isSimple(ctx.selectors[0]))) {
			serializeSelector(p, ctx.selectors[0], ctx.parent, false)
		} else {
			p.WriteString(":is(")
			serializeSelectorList(p, ctx.selectors, ctx.parent, false)
			p.WriteByte(')')
		}
		return
	}
	if p.Targets.ShouldCompile("Nesting", FeatNesting) {
		p.WriteString(":scope")
	} else {
		p.WriteByte('&')
	}
}

func serializeComponent(p *Printer, c *component, ctx *styleContext) {
	switch c.kind {
	case cAttr:
		p.WriteByte('[')
		p.WriteString(c.ns)
		serializeIdentifier(&p.Builder, c.name)
		p.WriteString(c.op)
		// AttributeOther, which upstream also uses for a name with capitals,
		// keeps the quotes.
		if p.Minify && c.ns == "" && !strings.ContainsAny(c.name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			var id, s strings.Builder
			serializeIdentifier(&id, c.value)
			serializeString(&s, c.value)
			if id.Len() > 0 && id.Len() < s.Len() {
				p.WriteString(id.String())
			} else {
				p.WriteString(s.String())
			}
		} else {
			serializeString(&p.Builder, c.value)
		}
		switch c.cs {
		case caseAsciiInsensitive:
			p.WriteString(" i")
		case caseExplicitSensitive:
			p.WriteString(" s")
		}
		p.WriteByte(']')
	case cAttrExists:
		p.WriteByte('[')
		p.WriteString(c.ns)
		serializeIdentifier(&p.Builder, c.name)
		p.WriteByte(']')
	case cIs, cWhere, cNot, cAny:
		switch c.kind {
		case cWhere:
			p.WriteString(":where(")
		case cIs:
			if shouldUnwrapIs(c.list) {
				serializeSelector(p, c.list[0], ctx, false)
				return
			}
			if vp := p.vendorPrefix; vp&(PrefixWebKit|PrefixMoz) != 0 {
				p.WriteByte(':')
				p.WriteString(vp.String())
				p.WriteString("any(")
			} else {
				p.WriteString(":is(")
			}
		case cNot:
			p.WriteString(":not(")
		case cAny:
			if vp := p.vendorPrefix.Or(c.prefix); vp&(PrefixWebKit|PrefixMoz) != 0 {
				p.WriteByte(':')
				p.WriteString(vp.String())
				p.WriteString("any(")
			} else {
				p.WriteString(":is(")
			}
		}
		serializeSelectorList(p, c.list, ctx, false)
		p.WriteByte(')')
	case cHas:
		p.WriteString(":has(")
		serializeSelectorList(p, c.list, ctx, true)
		p.WriteByte(')')
	case cPseudoClass:
		serializePseudoClass(p, c)
	case cPseudoElement:
		serializePseudoElement(p, c, ctx)
	case cPart:
		p.WriteString("::part(")
		for i, t := range c.args {
			if i > 0 {
				p.WriteByte(' ')
			}
			serializeIdentifier(&p.Builder, t.Value)
		}
		p.WriteByte(')')
	case cSlotted:
		p.WriteString("::slotted(")
		serializeSelector(p, c.list[0], ctx, false)
		p.WriteByte(')')
	case cNesting:
		serializeNesting(p, ctx, false)
	case cClass:
		p.WriteByte('.')
		p.WriteIdent(c.name)
	case cID:
		p.WriteByte('#')
		p.WriteIdent(c.name)
	case cHost:
		p.WriteString(":host")
		if len(c.list) == 1 {
			p.WriteByte('(')
			serializeSelector(p, c.list[0], ctx, false)
			p.WriteByte(')')
		}
	case cNthOf:
		writeNthStart(p, c.nth, true)
		writeNthAffine(p, c.nth)
		p.WriteString(" of ")
		serializeSelectorList(p, c.list, ctx, true)
		p.WriteByte(')')
	case cNth:
		fn := c.nth.a != 0 || c.nth.b != 1
		writeNthStart(p, c.nth, fn)
		if fn {
			writeNthAffine(p, c.nth)
			p.WriteByte(')')
		}
	case cNamespace:
		p.WriteString(c.name)
	case cLocalName:
		serializeIdentifier(&p.Builder, c.name)
	case cUniversal:
		p.WriteByte('*')
	case cRoot:
		p.WriteString(":root")
	case cEmpty:
		p.WriteString(":empty")
	case cScope:
		p.WriteString(":scope")
	case cCombinator:
		p.writeCombinator(c.comb)
	}
}

func writeNthStart(p *Printer, n nthData, fn bool) {
	var s string
	switch n.ty {
	case nthChild:
		s = ternary(fn, ":nth-child(", ":first-child")
	case nthLastChild:
		s = ternary(fn, ":nth-last-child(", ":last-child")
	case nthOfType:
		s = ternary(fn, ":nth-of-type(", ":first-of-type")
	case nthLastOfType:
		s = ternary(fn, ":nth-last-of-type(", ":last-of-type")
	case nthOnlyChild:
		s = ":only-child"
	case nthOnlyOfType:
		s = ":only-of-type"
	case nthCol:
		s = ":nth-col("
	case nthLastCol:
		s = ":nth-last-col("
	}
	p.WriteString(s)
}

func ternary(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

func signed(v int32) string {
	if v >= 0 {
		return "+" + strconv.Itoa(int(v))
	}
	return strconv.Itoa(int(v))
}

func writeNthAffine(p *Printer, n nthData) {
	a, b := n.a, n.b
	switch {
	case a == 0 && b == 0:
		p.WriteByte('0')
	case a == 1 && b == 0:
		p.WriteByte('n')
	case a == -1 && b == 0:
		p.WriteString("-n")
	case b == 0:
		p.WriteString(strconv.Itoa(int(a)) + "n")
	case a == 2 && b == 1:
		p.WriteString("odd")
	case a == 0:
		p.WriteString(strconv.Itoa(int(b)))
	case a == 1:
		p.WriteString("n" + signed(b))
	case a == -1:
		p.WriteString("-n" + signed(b))
	default:
		p.WriteString(strconv.Itoa(int(a)) + "n" + signed(b))
	}
}

func (p *Printer) effectivePrefix(own VendorPrefix) VendorPrefix {
	if p.vendorPrefix != 0 {
		return (p.vendorPrefix & own).OrNone()
	}
	return own
}

func serializePseudoClass(p *Printer, c *component) {
	if c.custom {
		p.WriteByte(':')
		p.WriteString(c.name)
		if c.fn {
			p.WriteByte('(')
			p.writeRawTokens(c.args)
			p.WriteByte(')')
		}
		return
	}
	if c.fn { // a list of names
		p.WriteString(":" + c.name + "(")
		for i, l := range c.args {
			if i > 0 {
				p.Delim(',', false)
			}
			serializeIdentifier(&p.Builder, l.Value)
		}
		p.WriteByte(')')
		return
	}
	switch c.name {
	case "dir":
		p.WriteString(":dir(" + c.value + ")")
		return
	case "fullscreen":
		p.WriteByte(':')
		vp := p.effectivePrefix(c.prefix)
		p.WriteString(vp.String())
		if vp == PrefixWebKit || vp == PrefixMoz {
			p.WriteString("full-screen")
		} else {
			p.WriteString("fullscreen")
		}
		return
	case "any-link", "read-only", "read-write", "placeholder-shown", "autofill":
		p.WriteByte(':')
		p.WriteString(p.effectivePrefix(c.prefix).String())
		p.WriteString(c.name)
		return
	}
	p.WriteByte(':')
	p.WriteString(c.name)
}

func serializePseudoElement(p *Printer, c *component, ctx *styleContext) {
	if c.custom || c.fn {
		p.WriteString("::")
		p.WriteString(c.name)
		if c.fn {
			p.WriteByte('(')
			if c.list != nil { // ::cue()
				serializeSelector(p, c.list[0], ctx, false)
			} else {
				p.writeRawTokens(c.args)
			}
			p.WriteByte(')')
		}
		return
	}
	switch c.name {
	case "after", "before", "first-line", "first-letter":
		p.WriteByte(':')
		p.WriteString(c.name)
	case "selection", "backdrop":
		p.WriteString("::")
		p.WriteString(p.effectivePrefix(c.prefix).String())
		p.WriteString(c.name)
	case "placeholder":
		p.WriteString("::")
		vp := p.effectivePrefix(c.prefix)
		p.WriteString(vp.String())
		if vp == PrefixWebKit || vp == PrefixMs {
			p.WriteString("input-placeholder")
		} else {
			p.WriteString("placeholder")
		}
	case "file-selector-button":
		p.WriteString("::")
		vp := p.effectivePrefix(c.prefix)
		p.WriteString(vp.String())
		switch vp {
		case PrefixWebKit:
			p.WriteString("file-upload-button")
		case PrefixMs:
			p.WriteString("browse")
		default:
			p.WriteString("file-selector-button")
		}
	default:
		p.WriteString("::")
		p.WriteString(c.name)
	}
}
