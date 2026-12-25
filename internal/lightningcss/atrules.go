// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the at-rule half of lightningcss 1.0.0-alpha.72's src/parser.rs
// (TopLevelRuleParser and NestedRuleParser), and of its small rules
// (src/rules/): counter_style.rs, namespace.rs, nesting.rs (@nest),
// position_try.rs, scope.rs, view_transition.rs and viewport.rs.

package lightningcss

import "strings"

// NamespaceRule is @namespace; Prefix is empty for the default namespace.
type NamespaceRule struct {
	loc
	Prefix, URL string
}

// DescriptorsRule is a rule that upstream keeps as a head and a block of
// declarations, which it does not minify: @counter-style, @position-try,
// @viewport and @-ms-viewport.
type DescriptorsRule struct {
	loc
	Name  string // without the @
	Ident string // the name it declares, if any
	Decls DeclarationBlock
}

// NestRule is @nest, a nested style rule in an older syntax.
type NestRule struct {
	loc
	Style *StyleRule
}

// ScopeRule is @scope; Start and End are nil when it does not have them.
type ScopeRule struct {
	loc
	Start, End *SelectorList
	Rules      []Rule
}

// ViewTransitionRule is @view-transition.
type ViewTransitionRule struct {
	loc
	Props []descriptor
}

func (*NamespaceRule) isRule()      {}
func (*DescriptorsRule) isRule()    {}
func (*NestRule) isRule()           {}
func (*ScopeRule) isRule()          {}
func (*ViewTransitionRule) isRule() {}

// atRulePrelude is AtRulePrelude: what the text between an at-rule's name
// and its block or semicolon leaves to do.
type atRulePrelude struct {
	// block parses the block; nil for a rule that takes none.
	block func(*Parser) (Rule, error)
	// statement makes the rule that a semicolon ends; nil for a rule that
	// needs a block. Its rule is nil when nothing is kept.
	statement func() (Rule, error)
	// inStyle: the rule may be nested in a style rule.
	inStyle bool
}

// parseAtRule is cssparser's parse_at_rule, after the name of the rule.
func parseAtRule(p *Parser, prelude func(*Parser) (atRulePrelude, error)) (Rule, error) {
	pre, err := ParseUntilBefore(p, DelimSemicolon|DelimCurlyBracketBlock, prelude)
	hasBlock := p.ExpectCurlyBracketBlock() == nil
	switch {
	case err != nil:
		return nil, err
	case hasBlock && pre.block != nil:
		return ParseNestedBlock(p, pre.block)
	case !hasBlock && pre.statement != nil:
		return pre.statement()
	}
	return nil, errInvalidValue
}

// topState is TopLevelRuleParser's State: what a style sheet has had so
// far, which decides whether @import and @namespace are still valid.
type topState uint8

const (
	topStart topState = iota
	topLayers
	topImports
	topNamespaces
	topBody
)

// parseTopLevelAtRule parses an at-rule that is not in another rule.
func parseTopLevelAtRule(p *Parser, name string, at loc, top *topState) (Rule, error) {
	r, err := parseAtRule(p, func(p *Parser) (atRulePrelude, error) {
		lower := toLower(name)
		pre, err := parseTopLevelPrelude(p, lower, *top)
		if pre.statement == nil && err == nil {
			pre, err = parseNestedPrelude(p, name, at, false)
		}
		if err != nil {
			return pre, err
		}
		state := *top // for @charset, and a statement that upstream does not know
		switch lower {
		case "import":
			state = topImports
		case "namespace":
			state = topNamespaces
		case "layer":
			// These statements may come before @import, not between two.
			state = topBody
			if *top <= topLayers {
				state = topLayers
			}
		case "custom-media":
			if p.t.flags&flagCustomMedia != 0 {
				state = topBody
			}
		}
		block, statement := pre.block, pre.statement
		pre.block = func(p *Parser) (Rule, error) {
			*top = topBody
			if block == nil {
				return nil, errInvalidValue
			}
			return block(p)
		}
		if statement != nil {
			pre.statement = func() (Rule, error) {
				*top = state
				return statement()
			}
		}
		return pre, nil
	})
	if r != nil {
		r.setLoc(at)
	}
	return r, err
}

// parseTopLevelPrelude parses the prelude of the rules that are known only
// at the top level. It returns nothing for any other rule.
func parseTopLevelPrelude(p *Parser, name string, top topState) (atRulePrelude, error) {
	rule := func(r Rule, err error) (atRulePrelude, error) {
		return atRulePrelude{statement: func() (Rule, error) { return r, nil }}, err
	}
	switch name {
	case "import":
		if top > topImports {
			return atRulePrelude{}, errLateImport
		}
		return rule(parseImport(p))
	case "namespace":
		if top > topNamespaces {
			return atRulePrelude{}, errInvalidValue
		}
		var r NamespaceRule
		r.Prefix, _ = TryParse(p, (*Parser).ExpectIdent)
		var err error
		r.URL, err = p.ExpectURLOrString()
		return rule(&r, err)
	case "charset":
		// Only the first rule of a style sheet can be one, and that is gone
		// already. Upstream ignores the others, which come from style sheets
		// that were put together.
		_, err := p.ExpectString()
		return rule(nil, err)
	case "custom-media":
		if p.t.flags&flagCustomMedia == 0 {
			break
		}
		name, err := parseDashedIdent(p)
		if err != nil {
			return atRulePrelude{}, err
		}
		q, err := parseMediaList(p)
		return rule(&CustomMediaRule{Name: name, Query: q}, err)
	}
	return atRulePrelude{}, nil
}

// parseNestedAtRule parses an at-rule in another rule; inStyle says that a
// style rule is among those around it.
func parseNestedAtRule(p *Parser, name string, at loc, inStyle bool) (Rule, error) {
	r, err := parseAtRule(p, func(p *Parser) (atRulePrelude, error) {
		pre, err := parseNestedPrelude(p, name, at, inStyle)
		if err == nil && inStyle && !pre.inStyle {
			err = errInvalidValue
		}
		return pre, err
	})
	if r != nil {
		r.setLoc(at)
	}
	return r, err
}

// parseNestedPrelude is NestedRuleParser's parse_prelude.
func parseNestedPrelude(p *Parser, name string, at loc, inStyle bool) (atRulePrelude, error) {
	// group is a rule that holds the kinds of rules that are around it.
	group := func(rule func([]Rule) Rule) atRulePrelude {
		return atRulePrelude{inStyle: true, block: func(p *Parser) (Rule, error) {
			return rule(parseGroupBody(p, inStyle)), nil
		}}
	}
	block := func(f func(*Parser) Rule) atRulePrelude {
		return atRulePrelude{block: func(p *Parser) (Rule, error) { return f(p), nil }}
	}
	descriptors := func(name, ident string) atRulePrelude {
		return block(func(p *Parser) Rule {
			decls, _ := parseDeclarationBlock(p)
			return &DescriptorsRule{Name: name, Ident: ident, Decls: decls}
		})
	}
	switch lower := toLower(name); lower {
	case "media":
		q, err := parseMediaList(p)
		return group(func(rules []Rule) Rule { return &MediaRule{Query: q, Rules: rules} }), err
	case "supports":
		c, err := parseSupportsCondition(p)
		return group(func(rules []Rule) Rule { return &SupportsRule{Condition: c, Rules: rules} }), err
	case "font-face":
		return block(func(p *Parser) Rule { return &FontFaceRule{Props: parseDescriptors(p, parseFontFaceValue)} }), nil
	case "font-feature-values":
		families, err := ParseCommaSeparated(p, parseFamilyName)
		return block(func(p *Parser) Rule { return parseFontFeatureValues(p, families) }), err
	case "font-palette-values":
		id, err := parseDashedIdent(p)
		return block(func(p *Parser) Rule {
			return &FontPaletteValuesRule{Name: id, Props: parseDescriptors(p, parseFontPaletteValue)}
		}), err
	case "counter-style":
		id, err := parseCustomIdentStr(p)
		return descriptors(lower, id), err
	case "viewport", "-ms-viewport":
		return descriptors(lower, ""), nil
	case "keyframes", "-webkit-keyframes", "-moz-keyframes", "-o-keyframes", "-ms-keyframes":
		r, err := parseKeyframesPrelude(p, lower)
		return block(func(p *Parser) Rule {
			r.Keyframes = parseKeyframes(p)
			return r
		}), err
	case "page":
		sels := parsePagePrelude(p)
		return block(func(p *Parser) Rule {
			r := &PageRule{Selectors: sels}
			parsePageBody(p, r)
			return r
		}), nil
	case "-moz-document":
		err := parseMozDocumentPrelude(p)
		return group(func(rules []Rule) Rule { return &MozDocumentRule{Rules: rules} }), err
	case "layer":
		return parseLayerPrelude(p, inStyle)
	case "container":
		r, err := parseContainerPrelude(p)
		return group(func(rules []Rule) Rule {
			r.Rules = rules
			return r
		}), err
	case "starting-style":
		return group(func(rules []Rule) Rule { return &StartingStyleRule{Rules: rules} }), nil
	case "scope":
		r, err := parseScopePrelude(p)
		return group(func(rules []Rule) Rule {
			r.Rules = rules
			return r
		}), err
	case "view-transition":
		return block(func(p *Parser) Rule {
			return &ViewTransitionRule{Props: parseDescriptors(p, parseViewTransitionValue)}
		}), nil
	case "nest":
		if inStyle {
			sels, err := parseSelectorList(p, new(uint16), false, parseNestSelector)
			pre := block(func(p *Parser) Rule {
				style := parseStyleRuleBlock(p, sels)
				style.loc = at
				return &NestRule{Style: style}
			})
			pre.inStyle = true
			return pre, err
		}
	case "property":
		id, err := parseDashedIdent(p)
		// Upstream takes this rule and the next in a style rule too, where
		// CSS does not allow them.
		return atRulePrelude{inStyle: true, block: func(p *Parser) (Rule, error) { return parsePropertyRule(p, id) }}, err
	case "position-try":
		id, err := parseDashedIdent(p)
		pre := descriptors(lower, id)
		pre.inStyle = true
		return pre, err
	}
	p.SkipWhitespace()
	toks, err := ParseTokenList(p)
	return atRulePrelude{
		inStyle:   true,
		statement: func() (Rule, error) { return &UnknownAtRule{Name: name, Prelude: toks}, nil },
		block: func(p *Parser) (Rule, error) {
			body, err := ParseTokenList(p)
			return &UnknownAtRule{Name: name, Prelude: toks, Block: &body}, err
		},
	}, err
}

func parseLayerPrelude(p *Parser, inStyle bool) (atRulePrelude, error) {
	names, err := ParseCommaSeparated(p, parseLayerName)
	if isEOFErr(err) {
		// No name, or none after a comma: an anonymous layer.
		names, err = nil, nil
	}
	return atRulePrelude{
		inStyle: true,
		statement: func() (Rule, error) {
			if inStyle || len(names) == 0 {
				return nil, errInvalidValue
			}
			return &LayerStatementRule{Names: names}, nil
		},
		block: func(p *Parser) (Rule, error) {
			if len(names) > 1 {
				return nil, errInvalidValue
			}
			r := &LayerBlockRule{Rules: parseGroupBody(p, inStyle)}
			if len(names) == 1 {
				r.Name = names[0]
			}
			return r, nil
		},
	}, err
}

// parseKeyframesPrelude reads the name of a @keyframes rule; rule is the
// rule's own name, which may have a prefix.
func parseKeyframesPrelude(p *Parser, rule string) (*KeyframesRule, error) {
	r := &KeyframesRule{VendorPrefix: PrefixNone}
	switch strings.TrimSuffix(rule, "keyframes") {
	case "-webkit-":
		r.VendorPrefix = PrefixWebKit
	case "-moz-":
		r.VendorPrefix = PrefixMoz
	case "-o-":
		r.VendorPrefix = PrefixO
	case "-ms-":
		r.VendorPrefix = PrefixMs
	}
	tok, err := p.Next()
	if err != nil {
		return nil, err
	}
	r.Name = tok.Value
	switch tok.Type {
	case TIdent:
		switch toLower(tok.Value) {
		case "none", "initial", "inherit", "unset", "default", "revert", "revert-layer":
			return nil, errInvalidValue
		}
		return r, nil
	case TQuotedString:
		r.NameIsString = true
		return r, nil
	}
	return nil, errUnexpected(tok)
}

func parseMozDocumentPrelude(p *Parser) error {
	if err := p.ExpectFunctionMatching("url-prefix"); err != nil {
		return err
	}
	_, err := ParseNestedBlock(p, func(p *Parser) (struct{}, error) {
		// Firefox also allows an empty string as the argument.
		p.Try(func(p *Parser) error {
			s, err := p.ExpectString()
			if err == nil && s != "" {
				return errInvalidValue
			}
			return err
		})
		return struct{}{}, nil
	})
	return err
}

func parseContainerPrelude(p *Parser) (*ContainerRule, error) {
	name, _ := TryParse(p, parseContainerName)
	c, err := TryParse(p, func(p *Parser) (*QueryCondition, error) {
		return parseConditionRecover(p, containerQuery, true)
	})
	if err != nil {
		if name == "" || !p.IsExhausted() {
			return nil, err
		}
		c = nil
	}
	return &ContainerRule{Name: name, Condition: c}, nil
}

func parseScopePrelude(p *Parser) (*ScopeRule, error) {
	selectors := func(p *Parser) (*SelectorList, error) {
		l, err := parseSelectorList(p, new(uint16), true, func(p *Parser, state *uint16) (Selector, error) {
			return parseRelative(p, state, false)
		})
		return &l, err
	}
	r := &ScopeRule{}
	var err error
	if p.Try((*Parser).ExpectParenthesisBlock) == nil {
		if r.Start, err = ParseNestedBlock(p, selectors); err != nil {
			return nil, err
		}
	}
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("to") }) == nil {
		if err := p.ExpectParenthesisBlock(); err != nil {
			return nil, err
		}
		if r.End, err = ParseNestedBlock(p, selectors); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// parseNestSelector is parse_selector with NestingRequirement::Contained:
// the selector must have an &.
func parseNestSelector(p *Parser, state *uint16) (Selector, error) {
	s, err := parseSelector(p, state)
	if err == nil && *state&stAfterNesting == 0 {
		err = errSelector
	}
	return s, err
}

// parseViewTransitionValue is ViewTransitionDeclarationParser's parse_value.
func parseViewTransitionValue(name string, p *Parser) (descriptor, error) {
	st := p.State()
	lower := toLower(name)
	var v Value
	var err error
	switch lower {
	case "navigation":
		var kw string
		kw, err = expectOneOf(p, "none", "auto")
		v = kwVal(kw)
	case "types":
		v, err = parseNoneOrIdents(p)
	default:
		return descriptor{}, errInvalidValue
	}
	if err == nil {
		return descriptor{Name: lower, Value: v}, nil
	}
	p.Reset(st)
	return parseCustomDescriptor(name, p)
}

func (p *Printer) writeNamespace(r *NamespaceRule) {
	p.WriteString("@namespace ")
	if r.Prefix != "" {
		p.WriteIdent(r.Prefix)
		p.WriteByte(' ')
	}
	serializeString(&p.Builder, r.URL)
	p.WriteByte(';')
}

func (p *Printer) writeDescriptorsRule(r *DescriptorsRule) {
	p.WriteByte('@')
	p.WriteString(r.Name)
	switch r.Name {
	case "counter-style":
		p.WriteByte(' ')
		p.WriteIdent(r.Ident)
	case "position-try":
		p.WriteByte(' ')
		p.WriteDashedIdent(r.Ident)
	}
	p.writeDeclarationBlock(&r.Decls)
}

func (p *Printer) writeScope(r *ScopeRule) {
	outer := p.ctx
	p.WriteString("@scope")
	p.Whitespace()
	if r.Start != nil {
		p.WriteByte('(')
		serializeSelectorList(p, *r.Start, p.ctx, false)
		p.WriteByte(')')
		p.Whitespace()
		// An & in the end is the start.
		p.ctx = &styleContext{selectors: *r.Start, parent: outer}
	}
	if r.End != nil {
		if p.Minify {
			p.WriteByte(' ')
		}
		p.WriteString("to (")
		serializeSelectorList(p, *r.End, p.ctx, false)
		p.WriteByte(')')
		p.Whitespace()
	}
	// The rules are relative to the start already, so an & stays in them.
	p.ctx = nil
	p.writeBlock(r.Rules)
	p.ctx = outer
}
