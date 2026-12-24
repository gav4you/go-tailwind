// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's stylesheet parser (src/parser.rs
// with cssparser's rules_and_declarations.rs), its rules (src/rules/: mod.rs
// minify and printing, style.rs, media.rs, supports.rs, keyframes.rs,
// starting_style.rs) and media queries (src/media_query.rs), for the rules
// Tailwind writes.

package lightningcss

import (
	"strings"
)

// Rule is a CSS rule.
type Rule interface{ isRule() }

// StyleRule is a qualified (style) rule.
type StyleRule struct {
	Selectors    SelectorList
	Decls        DeclarationBlock
	Rules        []Rule
	VendorPrefix VendorPrefix
}

// MediaRule is @media.
type MediaRule struct {
	Query MediaList
	Rules []Rule
}

// ContainerRule is @container (rules/container.rs): an optional name and
// an optional condition, kept as tokens when it does not parse.
type ContainerRule struct {
	Name      string
	Condition *MediaCondition
	Rules     []Rule
}

func containerEqual(a, b *ContainerRule) bool {
	if a.Name != b.Name || (a.Condition == nil) != (b.Condition == nil) {
		return false
	}
	if a.Condition == nil {
		return true
	}
	pa, pb := keyPrinter(), keyPrinter()
	pa.writeQueryCondition(a.Condition, false)
	pb.writeQueryCondition(b.Condition, false)
	return pa.equalKey(pb)
}

// LayerStatementRule is @layer a, b; (rules/layer.rs). A name is its
// dot-separated parts.
type LayerStatementRule struct {
	Names [][]string
}

// LayerBlockRule is @layer [name] { rules }; Name is nil when anonymous.
type LayerBlockRule struct {
	Name  []string
	Rules []Rule
}

func layerKey(n []string) string { return strings.Join(n, "\x00") }

// parseLayerName is LayerName::parse: identifiers joined by '.' with no
// whitespace around the dots.
func parseLayerName(p *Parser) ([]string, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return nil, err
	}
	parts := []string{id}
	for {
		part, err := TryParse(p, func(p *Parser) (string, error) {
			t, err := p.NextIncludingWhitespace()
			if err != nil || t.Type != TDelim || t.Delim != '.' {
				return "", errInvalidValue
			}
			t, err = p.NextIncludingWhitespace()
			if err != nil || t.Type != TIdent {
				return "", errInvalidValue
			}
			return t.Value, nil
		})
		if err != nil {
			return parts, nil
		}
		parts = append(parts, part)
	}
}

func (p *Printer) writeLayerName(n []string) {
	for i, s := range n {
		if i > 0 {
			p.WriteByte('.')
		}
		p.WriteIdent(s)
	}
}

// MozDocumentRule is @-moz-document url-prefix() (rules/document.rs), the
// legacy Firefox hack: the only form upstream parses.
type MozDocumentRule struct {
	Rules []Rule
}

// StartingStyleRule is @starting-style (rules/starting_style.rs).
type StartingStyleRule struct {
	Rules []Rule
}

// SupportsRule is @supports.
type SupportsRule struct {
	Condition *SupportsCondition
	Rules     []Rule
}

// KeyframesRule is @keyframes.
type KeyframesRule struct {
	Name         string
	NameIsString bool
	VendorPrefix VendorPrefix
	Keyframes    []Keyframe
}

// Keyframe is one keyframe of @keyframes.
type Keyframe struct {
	Selectors []KeyframeSelector
	Decls     DeclarationBlock
}

// KeyframeSelector is one step of a keyframe: a percentage (Name is empty),
// from, to, or a percentage of a named timeline range (entry 0%).
type KeyframeSelector struct {
	Name string
	Pct  float32 // as a unit value; unused for from and to
}

// UnknownAtRule is an at-rule kept as tokens.
type UnknownAtRule struct {
	Name    string
	Prelude TokenList
	Block   *TokenList
}

// NestedDeclarationsRule is the invisible rule upstream (rules/nesting.rs)
// wraps declarations in when they follow a nested rule, or sit directly
// inside an @media/@supports block nested in a style rule.
type NestedDeclarationsRule struct {
	Decls DeclarationBlock
}

type ignoredRule struct{}

func (*StyleRule) isRule()              {}
func (*MediaRule) isRule()              {}
func (*SupportsRule) isRule()           {}
func (*ContainerRule) isRule()          {}
func (*MozDocumentRule) isRule()        {}
func (*StartingStyleRule) isRule()      {}
func (*LayerStatementRule) isRule()     {}
func (*LayerBlockRule) isRule()         {}
func (*KeyframesRule) isRule()          {}
func (*UnknownAtRule) isRule()          {}
func (*NestedDeclarationsRule) isRule() {}
func (*ignoredRule) isRule()            {}

// Stylesheet is a parsed stylesheet.
type Stylesheet struct {
	Rules []Rule
	// LicenseComments are the /*! ... */ comments before anything else,
	// without the delimiters.
	LicenseComments []string
}

// styleContext is the chain of parent style rules while printing nested rules.
type styleContext struct {
	selectors SelectorList
	parent    *styleContext
}

// ---- parsing ----

// ParseStylesheet parses css with error recovery (invalid rules and
// declarations are dropped), as StyleSheet::parse with error_recovery.
func ParseStylesheet(css string) *Stylesheet {
	p := NewParser(css)
	s := &Stylesheet{}
	for {
		start := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err == nil && tok.Type == TComment && strings.HasPrefix(tok.Value, "!") {
			s.LicenseComments = append(s.LicenseComments, tok.Value)
		} else if err != nil || tok.Type != TWhiteSpace {
			p.Reset(start)
			break
		}
	}
	first := true
	// TopLevelRuleParser's State: @import is valid only before any rule
	// other than @layer statements (and unknown statements).
	const (
		stStart = iota + 1
		stLayers
		stImports
		stBody
	)
	state := stStart
	for {
		p.skipCDCAndCDO()
		start := p.State()
		b, ok := p.nextByte()
		if !ok {
			break
		}
		if b == '@' {
			tok, err := p.NextIncludingWhitespaceAndComments()
			if err == nil && tok.Type == TAtKeyword {
				name := tok.Value
				wasFirst := first
				first = false
				if wasFirst && strings.EqualFold(name, "charset") {
					ParseUntilAfter(p, DelimSemicolon|DelimCurlyBracketBlock, func(*Parser) (struct{}, error) { return struct{}{}, nil })
					continue
				}
				if strings.EqualFold(name, "import") {
					r, err := ParseUntilBefore(p, DelimSemicolon|DelimCurlyBracketBlock, func(p *Parser) (*ImportRule, error) {
						if state > stImports {
							return nil, errInvalidValue
						}
						return parseImportPrelude(p)
					})
					if t, e := p.Next(); e == nil && t.Type == TCurlyBracketBlock {
						err = errInvalidValue
					}
					if err == nil {
						state = stImports
						s.Rules = append(s.Rules, r)
					}
					continue
				}
				r, err := parseAtRule(p, name, false)
				switch r := r.(type) {
				case *LayerStatementRule:
					if state <= stLayers {
						state = stLayers
					} else {
						state = stBody
					}
				case *UnknownAtRule:
					if r.Block != nil {
						state = stBody
					}
				case nil:
				default:
					state = stBody
				}
				if err == nil && r != nil {
					s.Rules = append(s.Rules, r)
				}
				continue
			}
			p.Reset(start)
		}
		first = false
		state = stBody
		if r, err := parseQualifiedRule(p, false); err == nil {
			s.Rules = append(s.Rules, r)
		}
	}
	return s
}

func parseAtRule(p *Parser, name string, nested bool) (Rule, error) {
	lower := strings.ToLower(name)
	type prelude struct {
		kind  string
		media MediaList
		cond  *SupportsCondition
		ccond *MediaCondition
		names [][]string
		page  []pageSelector
		name  string
		str   bool
		vp    VendorPrefix
		toks  TokenList
	}
	pre, err := ParseUntilBefore(p, DelimSemicolon|DelimCurlyBracketBlock, func(p *Parser) (prelude, error) {
		switch lower {
		case "media":
			m, err := parseMediaList(p)
			return prelude{kind: "media", media: m}, err
		case "supports":
			c, err := parseSupportsCondition(p)
			return prelude{kind: "supports", cond: c}, err
		case "font-face", "starting-style":
			return prelude{kind: lower}, nil
		case "font-palette-values":
			id, err := p.ExpectIdent()
			if err == nil && !strings.HasPrefix(id, "--") {
				err = errInvalidValue
			}
			return prelude{kind: lower, name: id}, err
		case "page":
			return prelude{kind: "page", page: parsePagePrelude(p)}, nil
		case "-moz-document":
			if err := p.ExpectFunctionMatching("url-prefix"); err != nil {
				return prelude{}, err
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
				return struct{}{}, p.ExpectExhausted()
			})
			return prelude{kind: "-moz-document"}, err
		case "layer":
			// Vec::<LayerName>::parse; an empty prelude is an anonymous layer.
			if p.IsExhausted() {
				return prelude{kind: "layer"}, nil
			}
			names, err := ParseCommaSeparated(p, parseLayerName)
			return prelude{kind: "layer", names: names}, err
		case "container":
			// ContainerName::parse is a CustomIdent other than none/and/not/or.
			var name string
			st := p.State()
			if id, err := p.ExpectIdent(); err == nil {
				switch strings.ToLower(id) {
				case "none", "and", "not", "or", "initial", "inherit", "unset", "default", "revert", "revert-layer":
					p.Reset(st)
				default:
					name = id
				}
			} else {
				p.Reset(st)
			}
			c, err := parseQueryConditionRecover(p, true, containerFeatures)
			if err != nil {
				if name != "" && p.IsExhausted() {
					return prelude{kind: "container", name: name}, nil
				}
				return prelude{}, err
			}
			return prelude{kind: "container", name: name, ccond: c}, nil
		case "keyframes", "-webkit-keyframes", "-moz-keyframes", "-o-keyframes", "-ms-keyframes":
			vp := PrefixNone
			switch lower {
			case "-webkit-keyframes":
				vp = PrefixWebKit
			case "-moz-keyframes":
				vp = PrefixMoz
			case "-o-keyframes":
				vp = PrefixO
			case "-ms-keyframes":
				vp = PrefixMs
			}
			tok, err := p.Next()
			if err != nil {
				return prelude{}, err
			}
			switch tok.Type {
			case TIdent:
				switch strings.ToLower(tok.Value) {
				case "none", "initial", "inherit", "unset", "default", "revert", "revert-layer":
					return prelude{}, errInvalidValue
				}
				return prelude{kind: "keyframes", name: tok.Value, vp: vp}, nil
			case TQuotedString:
				return prelude{kind: "keyframes", name: tok.Value, str: true, vp: vp}, nil
			}
			return prelude{}, errUnexpected(tok)
		}
		p.SkipWhitespace()
		t, err := ParseTokenList(p)
		return prelude{kind: "unknown", toks: t}, err
	})
	if err == nil && nested {
		// AtRulePrelude::allowed_in_style_rule.
		switch pre.kind {
		case "font-face", "font-palette-values", "page", "keyframes":
			err = errInvalidValue
		}
	}
	if err != nil {
		ParseUntilAfter(p, DelimSemicolon|DelimCurlyBracketBlock, func(*Parser) (struct{}, error) { return struct{}{}, nil })
		return nil, err
	}
	tok, err := p.Next()
	if err != nil || tok.Type == TSemicolon {
		if pre.kind == "unknown" {
			return &UnknownAtRule{Name: name, Prelude: pre.toks}, nil
		}
		if pre.kind == "layer" && !nested && len(pre.names) > 0 {
			return &LayerStatementRule{Names: pre.names}, nil
		}
		return nil, errInvalidValue
	}
	switch pre.kind {
	case "media":
		rules, err := ParseNestedBlock(p, func(p *Parser) ([]Rule, error) { return parseGroupBody(p, nested), nil })
		return &MediaRule{Query: pre.media, Rules: rules}, err
	case "supports":
		rules, err := ParseNestedBlock(p, func(p *Parser) ([]Rule, error) { return parseGroupBody(p, nested), nil })
		return &SupportsRule{Condition: pre.cond, Rules: rules}, err
	case "font-face":
		return ParseNestedBlock(p, func(p *Parser) (Rule, error) {
			return &FontFaceRule{Props: parseDescriptors(p, parseFontFaceValue)}, nil
		})
	case "font-palette-values":
		return ParseNestedBlock(p, func(p *Parser) (Rule, error) {
			return &FontPaletteValuesRule{Name: pre.name, Props: parseDescriptors(p, parseFontPaletteValue)}, nil
		})
	case "starting-style":
		rules, err := ParseNestedBlock(p, func(p *Parser) ([]Rule, error) { return parseGroupBody(p, nested), nil })
		return &StartingStyleRule{Rules: rules}, err
	case "page":
		return ParseNestedBlock(p, func(p *Parser) (Rule, error) {
			r := &PageRule{Selectors: pre.page}
			parsePageBody(p, r)
			return r, nil
		})
	case "-moz-document":
		rules, err := ParseNestedBlock(p, func(p *Parser) ([]Rule, error) { return parseGroupBody(p, nested), nil })
		return &MozDocumentRule{Rules: rules}, err
	case "layer":
		if len(pre.names) > 1 {
			ParseNestedBlock(p, func(*Parser) (struct{}, error) { return struct{}{}, nil })
			return nil, errInvalidValue
		}
		rules, err := ParseNestedBlock(p, func(p *Parser) ([]Rule, error) { return parseGroupBody(p, nested), nil })
		r := &LayerBlockRule{Rules: rules}
		if len(pre.names) == 1 {
			r.Name = pre.names[0]
		}
		return r, err
	case "container":
		rules, err := ParseNestedBlock(p, func(p *Parser) ([]Rule, error) { return parseGroupBody(p, nested), nil })
		return &ContainerRule{Name: pre.name, Condition: pre.ccond, Rules: rules}, err
	case "keyframes":
		kfs, err := ParseNestedBlock(p, parseKeyframes)
		return &KeyframesRule{Name: pre.name, NameIsString: pre.str, VendorPrefix: pre.vp, Keyframes: kfs}, err
	}
	block, err := ParseNestedBlock(p, ParseTokenList)
	return &UnknownAtRule{Name: name, Prelude: pre.toks, Block: &block}, err
}

// parseGroupBody is parse_style_block for @media/@supports: inside a style
// rule declarations are allowed, and those before any nested rule are
// wrapped in a NestedDeclarationsRule put first.
func parseGroupBody(p *Parser, nested bool) []Rule {
	if !nested {
		return parseRuleList(p, false)
	}
	var decls DeclarationBlock
	var rules []Rule
	parseStyleBody(p, &decls, &rules)
	if decls.Len() > 0 {
		rules = append([]Rule{&NestedDeclarationsRule{Decls: decls}}, rules...)
	}
	return rules
}

// parseRuleList parses the rules inside @media/@supports at top level.
func parseRuleList(p *Parser, nested bool) []Rule {
	var rules []Rule
	for {
		p.SkipWhitespace()
		start := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return rules
		}
		switch tok.Type {
		case TCloseCurlyBracket, TWhiteSpace, TSemicolon, TComment:
			continue
		case TAtKeyword:
			if r, err := parseAtRule(p, tok.Value, nested); err == nil && r != nil {
				rules = append(rules, r)
			}
			continue
		}
		p.Reset(start)
		if r, err := parseQualifiedRule(p, nested); err == nil {
			rules = append(rules, r)
		}
	}
}

func parseQualifiedRule(p *Parser, nested bool) (Rule, error) {
	p.SkipWhitespace()
	// cssparser's parse_qualified_rule: a prelude that looks like a custom
	// property is the remnant of a bad declaration (nested) or a block.
	if looksLikeCustomProperty(p) {
		d := DelimCurlyBracketBlock
		if nested {
			d = DelimSemicolon
		}
		ParseUntilAfter(p, d, func(*Parser) (struct{}, error) { return struct{}{}, nil })
		return nil, errInvalidValue
	}
	delims := DelimCurlyBracketBlock
	if nested {
		delims |= DelimSemicolon
	}
	sel, err := ParseUntilBefore(p, delims, func(p *Parser) (SelectorList, error) {
		parse := selectorParser(parseSelector)
		if nested {
			parse = parseRelativeSelector
		}
		return parseSelectorList(p, new(uint16), false, parse)
	})
	tok, err2 := p.Next()
	if err2 != nil || tok.Type != TCurlyBracketBlock {
		return nil, errInvalidValue
	}
	if err != nil {
		ParseNestedBlock(p, func(*Parser) (struct{}, error) { return struct{}{}, nil })
		return nil, err
	}
	return ParseNestedBlock(p, func(p *Parser) (Rule, error) {
		r := &StyleRule{Selectors: sel}
		parseStyleBody(p, &r.Decls, &r.Rules)
		return r, nil
	})
}

// looksLikeCustomProperty is cssparser's looks_like_a_custom_property; it
// leaves the parser where it was.
func looksLikeCustomProperty(p *Parser) bool {
	st := p.State()
	defer p.Reset(st)
	tok, err := p.Next()
	if err != nil || tok.Type != TIdent || !strings.HasPrefix(tok.Value, "--") {
		return false
	}
	return p.ExpectColon() == nil
}

// parseStyleBody is lightningcss's parse_nested with declarations allowed,
// over cssparser's RuleBodyParser: declarations and nested rules. A
// declaration after a nested rule goes into a NestedDeclarationsRule. An
// item that is neither a declaration nor a rule is an error, and upstream
// then drops every declaration parsed so far into decls.
func parseStyleBody(p *Parser, decls *DeclarationBlock, rules *[]Rule) {
	fail := func() {
		decls.Normal, decls.Important = nil, nil
	}
	for {
		p.SkipWhitespace()
		start := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return
		}
		switch tok.Type {
		case TCloseCurlyBracket, TWhiteSpace, TSemicolon, TComment:
			continue
		case TAtKeyword:
			if r, err := parseAtRule(p, tok.Value, true); err == nil {
				if r != nil {
					*rules = append(*rules, r)
				}
			} else {
				fail()
			}
			continue
		case TIdent:
			name := tok.Value
			// The target block: the rule's own declarations until a nested
			// rule, then the last NestedDeclarationsRule or a new one.
			target := decls
			var fresh *NestedDeclarationsRule
			if len(*rules) > 0 {
				if nd, ok := (*rules)[len(*rules)-1].(*NestedDeclarationsRule); ok {
					target = &nd.Decls
				} else {
					fresh = &NestedDeclarationsRule{}
					target = &fresh.Decls
				}
			}
			_, err := ParseUntilAfter(p, DelimSemicolon, func(p *Parser) (struct{}, error) {
				if err := p.ExpectColon(); err != nil {
					return struct{}{}, err
				}
				return struct{}{}, parseDeclaration(name, p, target)
			})
			if err == nil {
				if fresh != nil {
					*rules = append(*rules, fresh)
				}
				continue
			}
			p.Reset(start)
			if r, err := parseQualifiedRule(p, true); err == nil {
				*rules = append(*rules, r)
			} else {
				fail()
			}
			continue
		}
		p.Reset(start)
		if r, err := parseQualifiedRule(p, true); err == nil {
			*rules = append(*rules, r)
		} else {
			fail()
		}
	}
}

// parseKeyframeSelector is KeyframeSelector::parse.
func parseKeyframeSelector(p *Parser) (KeyframeSelector, error) {
	pct := func(p *Parser) (Num, error) { return parseNum(p, vtPercentage) }
	if n, err := TryParse(p, pct); err == nil {
		return KeyframeSelector{Pct: n.V}, nil
	}
	for _, name := range []string{"from", "to"} {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching(name) }) == nil {
			return KeyframeSelector{Name: name}, nil
		}
	}
	name, err := parseEnum(p, "TimelineRangeName")
	if err != nil {
		return KeyframeSelector{}, err
	}
	n, err := pct(p)
	return KeyframeSelector{Name: name, Pct: n.V}, err
}

func parseKeyframes(p *Parser) ([]Keyframe, error) {
	var out []Keyframe
	for {
		p.SkipWhitespace()
		start := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return out, nil
		}
		switch tok.Type {
		case TCloseCurlyBracket, TWhiteSpace, TSemicolon, TComment:
			continue
		}
		p.Reset(start)
		sels, err := ParseUntilBefore(p, DelimCurlyBracketBlock, func(p *Parser) ([]KeyframeSelector, error) {
			return ParseCommaSeparated(p, parseKeyframeSelector)
		})
		t2, err2 := p.Next()
		if err2 != nil || t2.Type != TCurlyBracketBlock {
			continue
		}
		var d DeclarationBlock
		ParseNestedBlock(p, func(p *Parser) (struct{}, error) {
			var dummy []Rule
			parseDeclarationsOnly(p, &d, &dummy)
			return struct{}{}, nil
		})
		if err == nil {
			out = append(out, Keyframe{Selectors: sels, Decls: d})
		}
	}
}

// parseDeclarationsOnly parses a declaration list (no nested rules).
func parseDeclarationsOnly(p *Parser, decls *DeclarationBlock, _ *[]Rule) {
	for {
		p.SkipWhitespace()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return
		}
		switch tok.Type {
		case TCloseCurlyBracket, TWhiteSpace, TSemicolon, TComment:
			continue
		case TAtKeyword:
			ParseUntilAfter(p, DelimSemicolon|DelimCurlyBracketBlock, func(*Parser) (struct{}, error) { return struct{}{}, nil })
			continue
		case TIdent:
			name := tok.Value
			ParseUntilAfter(p, DelimSemicolon, func(p *Parser) (struct{}, error) {
				if err := p.ExpectColon(); err != nil {
					return struct{}{}, err
				}
				return struct{}{}, parseDeclaration(name, p, decls)
			})
			continue
		}
		ParseUntilAfter(p, DelimSemicolon, func(*Parser) (struct{}, error) { return struct{}{}, nil })
	}
}

// ---- minify ----

type minifyContext struct {
	targets Targets
	// One handler pair per style sheet, reused by every declaration block,
	// as upstream does (stylesheet.rs). Handler state that finalize leaves
	// behind (the logical/physical category, the prefix handler's indices)
	// carries over from one rule to the next there too.
	normal, important *declarationHandler
	extra             extraDecls
}

// extraDecls are PropertyHandlerContext's lists: declarations of the current
// style rule that need a copy of the rule of their own. The copies follow
// the rule.
type extraDecls struct {
	// dark is for a prefers-color-scheme:dark copy.
	dark []Property
	// supports is for a copy in each @supports rule.
	supports []supportsEntry
}

// supportsEntry is SupportsEntry.
type supportsEntry struct {
	Condition *SupportsCondition
	Decls     DeclarationBlock
}

// additionalRules is PropertyHandlerContext::get_additional_rules for the
// parts this port has: the dark rule (no :dir() rules, see NOTES).
func (ctx *minifyContext) additionalRules(r *StyleRule) []Rule {
	if len(ctx.extra.dark) == 0 {
		return nil
	}
	q, err := parseMediaList(NewParser("(prefers-color-scheme: dark)"))
	if err != nil {
		panic(err)
	}
	style := &StyleRule{Selectors: SelectorList(cloneList(r.Selectors)),
		Decls: DeclarationBlock{Normal: append([]Property(nil), ctx.extra.dark...)}}
	return []Rule{&MediaRule{Query: q, Rules: []Rule{style}}}
}

// supportsRules is PropertyHandlerContext::get_supports_rules.
func (ctx *minifyContext) supportsRules(r *StyleRule) []Rule {
	var rules []Rule
	for _, e := range ctx.extra.supports {
		style := &StyleRule{Selectors: r.Selectors, Decls: e.Decls, VendorPrefix: PrefixNone}
		rules = append(rules, &SupportsRule{Condition: e.Condition, Rules: []Rule{style.clone()}})
	}
	return rules
}

// Minify is StyleSheet::minify.
func (s *Stylesheet) Minify(t Targets) {
	ctx := &minifyContext{targets: t}
	s.Rules = minifyRules(s.Rules, ctx, false)
}

// optimizeLayers is the end of CssRuleList::minify: every @layer block is
// minified, and empty ones become (or join) one @layer statement so the
// layers stay declared in order.
func optimizeLayers(rules []Rule, ctx *minifyContext, parentIsUnused bool) []Rule {
	declared := map[string]bool{}
	var stmt *LayerStatementRule
	out := rules[:0]
	for _, rule := range rules {
		layer, ok := rule.(*LayerBlockRule)
		if !ok {
			if imp, ok := rule.(*ImportRule); ok && imp.HasLayer {
				// A new statement keeps the import's layer in order.
				stmt = nil
				if imp.Layer != nil {
					declared[layerKey(imp.Layer)] = true
				}
			}
			out = append(out, rule)
			continue
		}
		layer.Rules = minifyRules(layer.Rules, ctx, parentIsUnused)
		if len(layer.Rules) > 0 {
			stmt = nil
			out = append(out, rule)
			continue
		}
		if layer.Name == nil {
			continue
		}
		k := layerKey(layer.Name)
		if declared[k] {
			continue
		}
		declared[k] = true
		if stmt != nil {
			stmt.Names = append(stmt.Names, layer.Name)
			continue
		}
		stmt = &LayerStatementRule{Names: [][]string{layer.Name}}
		out = append(out, stmt)
	}
	return out
}

func minifyRules(in []Rule, ctx *minifyContext, parentIsUnused bool) []Rule {
	var rules []Rule
	keyframeIdx := map[string]int{}
	styleIdx := map[string]int{}
	layerIdx := map[string]int{}
	hasLayers := false
	for _, rule := range in {
		switch r := rule.(type) {
		case *LayerBlockRule:
			// Merging non-adjacent layer rules is safe because they are
			// applied in the order they are first defined.
			if r.Name != nil {
				k := layerKey(r.Name)
				if i, ok := layerIdx[k]; ok {
					if last, ok := rules[i].(*LayerBlockRule); ok {
						last.Rules = append(last.Rules, r.Rules...)
						continue
					}
				}
				layerIdx[k] = len(rules)
				hasLayers = true
			}
		case *MozDocumentRule:
			r.Rules = minifyRules(r.Rules, ctx, false)
		case *StartingStyleRule:
			r.Rules = minifyRules(r.Rules, ctx, parentIsUnused)
			if len(r.Rules) == 0 {
				continue
			}
		case *FontPaletteValuesRule:
			r.minify(ctx.targets)
			rules = append(rules, r)
			rules = append(rules, r.lowerColors(ctx.targets)...)
			continue
		case *ImportRule:
			// @layer blocks can't be inlined into layers declared before imports.
			layerIdx = map[string]int{}
		case *LayerStatementRule:
			// A block for each declared name, so later blocks merge into it.
			for _, n := range r.Names {
				if _, ok := layerIdx[layerKey(n)]; !ok {
					layerIdx[layerKey(n)] = len(rules)
					hasLayers = true
					rules = append(rules, &LayerBlockRule{Name: n})
				}
			}
			continue
		case *KeyframesRule:
			r.minify(ctx)
			if i, ok := keyframeIdx[r.key()]; ok {
				if existing, ok := rules[i].(*KeyframesRule); ok {
					if existing.VendorPrefix == r.VendorPrefix {
						rules[i] = r.clone()
						continue
					}
					if keyframesEqual(existing.Keyframes, r.Keyframes) {
						existing.VendorPrefix |= r.VendorPrefix
						existing.VendorPrefix = ctx.targets.Prefixes(existing.VendorPrefix, "AtKeyframes")
						continue
					}
				}
			}
			r.VendorPrefix = ctx.targets.Prefixes(r.VendorPrefix, "AtKeyframes")
			keyframeIdx[r.key()] = len(rules)
			rules = append(rules, r)
			rules = append(rules, r.lowerColors(ctx.targets)...)
			continue
		case *MediaRule:
			if len(rules) > 0 {
				if last, ok := rules[len(rules)-1].(*MediaRule); ok && mediaListEqual(last.Query, r.Query) {
					last.Rules = append(last.Rules, r.Rules...)
					last.Rules = minifyRules(last.Rules, ctx, parentIsUnused)
					continue
				}
			}
			r.Rules = minifyRules(r.Rules, ctx, parentIsUnused)
			if len(r.Rules) == 0 || r.Query.neverMatches() {
				continue
			}
		case *SupportsRule:
			if len(rules) > 0 {
				if last, ok := rules[len(rules)-1].(*SupportsRule); ok && last.Condition.equal(r.Condition) {
					last.Rules = append(last.Rules, r.Rules...)
					last.minify(ctx, parentIsUnused)
					continue
				}
			}
			r.minify(ctx, parentIsUnused)
			if len(r.Rules) == 0 {
				continue
			}
		case *ContainerRule:
			if len(rules) > 0 {
				if last, ok := rules[len(rules)-1].(*ContainerRule); ok && containerEqual(last, r) {
					last.Rules = append(last.Rules, r.Rules...)
					last.Rules = minifyRules(last.Rules, ctx, parentIsUnused)
					continue
				}
			}
			r.Rules = minifyRules(r.Rules, ctx, parentIsUnused)
			if len(r.Rules) == 0 {
				continue
			}
		case *NestedDeclarationsRule:
			if parentIsUnused {
				continue
			}
			minifyDeclarations(&r.Decls, ctx, contextStyleRule)
		case *StyleRule:
			if parentIsUnused || r.minify(ctx) {
				continue
			}
			var incompatible []Selector
			if len(r.Selectors) > 1 && ctx.targets.ShouldCompileSelectors() && !selectorsCompatible(r.Selectors, ctx.targets) {
				allEqualSpec, anyPseudo := true, false
				spec0 := selectorSpecificity(r.Selectors[0])
				for _, s := range r.Selectors {
					if hasPseudoElementFlag(s) {
						anyPseudo = true
					}
					if selectorSpecificity(s) != spec0 {
						allEqualSpec = false
					}
				}
				if ctx.targets.IsCompatible("IsSelector") && !anyPseudo && allEqualSpec {
					r.Selectors = SelectorList{{component{kind: cIs, list: r.Selectors}}}
				} else {
					var compatible SelectorList
					for _, s := range r.Selectors {
						if selectorsCompatible([]Selector{s}, ctx.targets) {
							compatible = append(compatible, s)
						} else {
							incompatible = append(incompatible, s)
						}
					}
					r.Selectors = compatible
				}
			}
			r.updatePrefix(ctx)
			merged := false
			if len(rules) > 0 {
				if last, ok := rules[len(rules)-1].(*StyleRule); ok && mergeStyleRules(r, last, ctx) {
					for len(rules) >= 2 {
						l, ok1 := rules[len(rules)-1].(*StyleRule)
						prev, ok2 := rules[len(rules)-2].(*StyleRule)
						if ok1 && ok2 && mergeStyleRules(l, prev, ctx) {
							rules = rules[:len(rules)-1]
							continue
						}
						break
					}
					merged = true
				}
			}
			supports, logical := ctx.supportsRules(r), ctx.additionalRules(r)
			var incompatibleRules []*StyleRule
			var incompatibleSupports, incompatibleLogical [][]Rule
			for _, s := range incompatible {
				c := r.clone()
				c.Selectors = SelectorList{s}
				c.updatePrefix(ctx)
				incompatibleRules = append(incompatibleRules, c)
				incompatibleSupports = append(incompatibleSupports, ctx.supportsRules(c))
				incompatibleLogical = append(incompatibleLogical, ctx.additionalRules(c))
			}
			ctx.extra = extraDecls{}
			// With extra rules to insert, a rule with nested rules is split so
			// they go between its declarations and its nested rules.
			var nestedRule *StyleRule
			if len(r.Rules) > 0 && len(r.Selectors) > 0 && (len(logical) > 0 || len(supports) > 0 || len(incompatibleRules) > 0) {
				nestedRule = &StyleRule{Selectors: r.Selectors, Rules: r.Rules, VendorPrefix: r.VendorPrefix}
				r.Rules = nil
			}
			if !merged && !r.isEmpty() {
				idx := len(rules)
				rules = append(rules, r)
				if len(r.Rules) == 0 {
					key := r.hashKey()
					if idx > 0 {
						if i, ok := styleIdx[key]; ok {
							delete(styleIdx, key)
							if other, ok := rules[i].(*StyleRule); ok && r.isDuplicate(other) {
								rules[i] = &ignoredRule{}
							}
						}
					}
					styleIdx[key] = idx
				}
			}
			if len(logical) > 0 {
				rules = append(rules, minifyRules(logical, ctx, parentIsUnused)...)
			}
			rules = append(rules, supports...)
			for i, c := range incompatibleRules {
				if !c.isEmpty() {
					rules = append(rules, c)
				}
				if len(incompatibleLogical[i]) > 0 {
					rules = append(rules, minifyRules(incompatibleLogical[i], ctx, parentIsUnused)...)
				}
				rules = append(rules, incompatibleSupports[i]...)
			}
			if nestedRule != nil {
				rules = append(rules, nestedRule)
			}
			continue
		}
		rules = append(rules, rule)
	}
	if hasLayers {
		rules = optimizeLayers(rules, ctx, parentIsUnused)
	}
	return rules
}

func hasPseudoElementFlag(s Selector) bool {
	for i := range s {
		if s[i].kind == cPseudoElement {
			return true
		}
	}
	return false
}

func (r *StyleRule) clone() *StyleRule {
	c := *r
	c.Selectors = SelectorList(cloneList(r.Selectors))
	c.Decls = DeclarationBlock{Important: append([]Property(nil), r.Decls.Important...), Normal: append([]Property(nil), r.Decls.Normal...)}
	c.Rules = append([]Rule(nil), r.Rules...)
	return &c
}

func (r *StyleRule) isEmpty() bool {
	return len(r.Selectors) == 0 || (r.Decls.IsEmpty() && len(r.Rules) == 0)
}

// minify is StyleRule::minify; it reports whether the rule can be removed.
func (r *StyleRule) minify(ctx *minifyContext) bool {
	minifyDeclarations(&r.Decls, ctx, contextStyleRule)
	if len(r.Rules) > 0 {
		// Nested rules get a child handler context (handler_context.child),
		// so this rule's own additional rules survive them.
		saved := ctx.extra
		ctx.extra = extraDecls{}
		r.Rules = minifyRules(r.Rules, ctx, false)
		ctx.extra = saved
	}
	return false
}

// minify is SupportsRule::minify. The rule is for browsers that have what its
// condition tests, so nothing in it is compiled for those that do not.
func (r *SupportsRule) minify(ctx *minifyContext, parentIsUnused bool) {
	outer := ctx.targets
	ctx.targets.Exclude |= r.Condition.supportedFeatures()
	r.Condition.setPrefixesForTargets(ctx.targets)
	r.Rules = minifyRules(r.Rules, ctx, parentIsUnused)
	ctx.targets = outer
}

func (r *StyleRule) updatePrefix(ctx *minifyContext) {
	r.VendorPrefix = getPrefix(r.Selectors)
	if r.VendorPrefix.Contains(PrefixNone) && ctx.targets.ShouldCompileSelectors() {
		r.VendorPrefix = downlevelSelectors(r.Selectors, ctx.targets)
	}
}

func (r *StyleRule) hashKey() string {
	var b strings.Builder
	b.WriteString(r.Selectors.key())
	for _, list := range [][]Property{r.Decls.Normal, r.Decls.Important} {
		for i := range list {
			b.WriteString(list[i].ID.key())
			b.WriteByte(1)
		}
	}
	return b.String()
}

func (id PropertyID) key() string {
	if id.Info != nil {
		return id.Info.Name + "/" + id.Prefix.String()
	}
	if id.All {
		return "all"
	}
	return "custom:" + id.Name
}

func (r *StyleRule) isDuplicate(o *StyleRule) bool {
	if r.Decls.Len() != o.Decls.Len() || !listEqual(r.Selectors, o.Selectors) {
		return false
	}
	a := append(append([]Property(nil), r.Decls.Normal...), r.Decls.Important...)
	b := append(append([]Property(nil), o.Decls.Normal...), o.Decls.Important...)
	for i := range a {
		if !a[i].ID.Equal(b[i].ID) {
			return false
		}
	}
	return true
}

func mergeStyleRules(style, last *StyleRule, ctx *minifyContext) bool {
	if listEqual(style.Selectors, last.Selectors) && selectorsCompatible(style.Selectors, ctx.targets) &&
		selectorsCompatible(last.Selectors, ctx.targets) && len(style.Rules) == 0 && len(last.Rules) == 0 {
		last.Decls.Normal = append(last.Decls.Normal, style.Decls.Normal...)
		last.Decls.Important = append(last.Decls.Important, style.Decls.Important...)
		style.Decls = DeclarationBlock{}
		minifyDeclarations(&last.Decls, ctx, contextNone)
		return true
	}
	if declarationBlocksEqual(&style.Decls, &last.Decls) && len(style.Rules) == 0 && len(last.Rules) == 0 {
		if style.VendorPrefix != 0 && last.VendorPrefix != 0 && isEquivalent(style.Selectors, last.Selectors) {
			if style.VendorPrefix.Contains(PrefixNone) && ctx.targets.ShouldCompileSelectors() {
				last.VendorPrefix = style.VendorPrefix
			} else {
				last.VendorPrefix |= style.VendorPrefix
			}
			return true
		}
		if selectorsCompatible(style.Selectors, ctx.targets) && selectorsCompatible(last.Selectors, ctx.targets) {
			last.Selectors = append(last.Selectors, style.Selectors...)
			style.Selectors = nil
			if style.VendorPrefix.Contains(PrefixNone) && ctx.targets.ShouldCompileSelectors() {
				last.VendorPrefix = style.VendorPrefix
			} else {
				last.VendorPrefix |= style.VendorPrefix
			}
			return true
		}
	}
	return false
}

func (k *KeyframesRule) key() string {
	if k.NameIsString {
		return "s:" + k.Name
	}
	return "i:" + k.Name
}

func (k *KeyframesRule) clone() *KeyframesRule {
	c := *k
	c.Keyframes = append([]Keyframe(nil), k.Keyframes...)
	return &c
}

func (k *KeyframesRule) minify(ctx *minifyContext) {
	for i := range k.Keyframes {
		minifyDeclarations(&k.Keyframes[i].Decls, ctx, contextKeyframes)
	}
}

// lowerColors is KeyframesRule::get_fallbacks: it puts the colours of custom
// properties and unparsed values in the oldest syntax the targets need, and
// returns a copy of the rule for each newer one, in an @supports rule.
func (k *KeyframesRule) lowerColors(t Targets) []Rule {
	var f colorFallback
	for i := range k.Keyframes {
		for _, pr := range k.Keyframes[i].Decls.Normal {
			f |= pr.Tokens.necessaryFallbacks(t)
		}
	}
	low, newer := f.forRuleCopies()
	var rules []Rule
	for _, kind := range newer {
		c := k.clone()
		c.setColors(kind)
		for i := range c.Keyframes {
			c.Keyframes[i].Decls.Important = nil
		}
		rules = append(rules, &SupportsRule{Condition: kind.supportsCondition(), Rules: []Rule{c}})
	}
	if low != 0 {
		k.setColors(low)
	}
	return rules
}

// setColors puts the colours that lowerColors handles in one syntax.
func (k *KeyframesRule) setColors(kind colorFallback) {
	for i := range k.Keyframes {
		decls := append([]Property(nil), k.Keyframes[i].Decls.Normal...)
		for j := range decls {
			decls[j].Tokens = decls[j].Tokens.fallback(kind)
		}
		k.Keyframes[i].Decls.Normal = decls
	}
}

func keyframesEqual(a, b []Keyframe) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i].Selectors) != len(b[i].Selectors) {
			return false
		}
		for j := range a[i].Selectors {
			// from and 0% are not equal, as upstream.
			if a[i].Selectors[j] != b[i].Selectors[j] {
				return false
			}
		}
		if !declarationBlocksEqual(&a[i].Decls, &b[i].Decls) {
			return false
		}
	}
	return true
}

// declarationBlocksEqual compares two blocks by their printed form, which
// is equal exactly when the parsed values are (lightningcss compares the
// values structurally).
func declarationBlocksEqual(a, b *DeclarationBlock) bool {
	if len(a.Normal) != len(b.Normal) || len(a.Important) != len(b.Important) {
		return false
	}
	pa, pb := keyPrinter(), keyPrinter()
	pa.writePropertiesKey(a)
	pb.writePropertiesKey(b)
	return pa.equalKey(pb)
}

// writePropertiesKey prints a block for equality checks.
func (p *Printer) writePropertiesKey(d *DeclarationBlock) {
	for _, list := range [][]Property{d.Normal, d.Important} {
		for i := range list {
			p.WriteString(list[i].ID.key())
			p.WriteByte(0)
			p.writeValueKey(&list[i])
			p.WriteByte(0)
		}
		p.WriteByte(1)
	}
}

// ---- printing ----

// ToCSS prints the stylesheet.
func (s *Stylesheet) ToCSS(minify bool, t Targets) string {
	p := &Printer{Minify: minify, Targets: t}
	for _, c := range s.LicenseComments {
		p.WriteString("/*" + c + "*/\n")
	}
	p.writeRules(s.Rules)
	return p.String()
}

func (p *Printer) writeRules(rules []Rule) {
	first := true
	for i, r := range rules {
		if _, ok := r.(*ignoredRule); ok {
			continue
		}
		if first {
			first = false
		} else {
			if !p.Minify {
				p.WriteByte('\n')
			}
			p.Newline()
		}
		p.writeRule(r)
		// An invisible nested declarations rule that is not last needs a
		// semicolon when nesting is printed as is.
		if _, ok := r.(*NestedDeclarationsRule); ok && p.Minify && i != len(rules)-1 &&
			!p.Targets.ShouldCompile("Nesting", FeatNesting) {
			p.WriteByte(';')
		}
	}
}

func (p *Printer) writeRule(r Rule) {
	switch r := r.(type) {
	case *StyleRule:
		if r.VendorPrefix == 0 {
			p.writeStyleRuleBase(r)
			return
		}
		first := true
		r.VendorPrefix.each(func(vp VendorPrefix) {
			if !first {
				if !p.Minify {
					p.WriteByte('\n')
				}
				p.Newline()
			}
			first = false
			p.vendorPrefix = vp
			p.writeStyleRuleBase(r)
		})
		p.vendorPrefix = 0
	case *MediaRule:
		if p.Minify && r.Query.alwaysMatches() {
			p.writeRules(r.Rules)
			return
		}
		p.WriteString("@media ")
		p.writeMediaList(r.Query)
		p.writeRuleBlock(r.Rules)
	case *SupportsRule:
		p.WriteString("@supports ")
		r.Condition.toCSS(p)
		outer := p.Targets
		p.Targets.Exclude |= r.Condition.supportedFeatures()
		p.writeRuleBlock(r.Rules)
		p.Targets = outer
	case *FontFaceRule:
		p.WriteString("@font-face")
		p.writeDescriptors(r.Props)
	case *FontPaletteValuesRule:
		p.WriteString("@font-palette-values ")
		p.WriteDashedIdent(r.Name)
		p.writeDescriptors(r.Props)
	case *StartingStyleRule:
		p.WriteString("@starting-style")
		p.writeRuleBlock(r.Rules)
	case *PageRule:
		p.writePage(r)
	case *MozDocumentRule:
		p.WriteString("@-moz-document url-prefix()")
		p.writeRuleBlock(r.Rules)
	case *ImportRule:
		p.writeImport(r)
	case *LayerStatementRule:
		p.WriteString("@layer ")
		for i, n := range r.Names {
			if i > 0 {
				p.Delim(',', false)
			}
			p.writeLayerName(n)
		}
		p.WriteByte(';')
	case *LayerBlockRule:
		p.WriteString("@layer")
		if r.Name != nil {
			p.WriteByte(' ')
			p.writeLayerName(r.Name)
		}
		p.writeRuleBlock(r.Rules)
	case *ContainerRule:
		p.WriteString("@container ")
		if r.Name != "" {
			p.WriteIdent(r.Name)
			if r.Condition != nil {
				p.WriteByte(' ')
			}
		}
		if r.Condition != nil {
			p.writeQueryCondition(r.Condition, false)
		}
		p.writeRuleBlock(r.Rules)
	case *KeyframesRule:
		first := true
		for _, vp := range []VendorPrefix{PrefixWebKit, PrefixMoz, PrefixO, PrefixNone} {
			if !r.VendorPrefix.Contains(vp) {
				continue
			}
			if !first {
				if !p.Minify {
					p.WriteByte('\n')
				}
				p.Newline()
			}
			first = false
			p.WriteByte('@')
			p.WriteString(vp.String())
			p.WriteString("keyframes ")
			p.writeKeyframesName(r)
			p.Whitespace()
			p.WriteByte('{')
			p.Indent()
			for i := range r.Keyframes {
				if i > 0 && !p.Minify {
					p.WriteByte('\n')
				}
				p.Newline()
				p.writeKeyframe(&r.Keyframes[i])
			}
			p.Dedent()
			p.Newline()
			p.WriteByte('}')
		}
	case *NestedDeclarationsRule:
		if p.Targets.ShouldCompile("Nesting", FeatNesting) && p.ctx != nil {
			if r.Decls.Len() > 0 {
				serializeSelectorList(p, p.ctx.selectors, p.ctx.parent, false)
				p.Whitespace()
				p.WriteByte('{')
				p.Indent()
				p.Newline()
				p.writeDeclarations(&r.Decls, false)
				p.Dedent()
				p.Newline()
				p.WriteByte('}')
			}
			return
		}
		p.writeDeclarations(&r.Decls, false)
	case *UnknownAtRule:
		p.WriteByte('@')
		p.WriteString(r.Name)
		if len(r.Prelude) > 0 {
			p.WriteByte(' ')
			p.WriteTokenList(r.Prelude, false)
		}
		if r.Block != nil {
			p.Whitespace()
			p.WriteByte('{')
			p.Indent()
			p.Newline()
			p.WriteTokenList(*r.Block, false)
			p.Dedent()
			p.Newline()
			p.WriteByte('}')
		} else {
			p.WriteByte(';')
		}
	}
}

func (p *Printer) writeRuleBlock(rules []Rule) {
	p.Whitespace()
	p.WriteByte('{')
	p.Indent()
	p.Newline()
	p.writeRules(rules)
	p.Dedent()
	p.Newline()
	p.WriteByte('}')
}

func (p *Printer) writeStyleRuleBase(r *StyleRule) {
	compileNesting := p.Targets.ShouldCompile("Nesting", FeatNesting)
	supportsNesting := len(r.Rules) == 0 || !compileNesting
	// Unknown at-rules stay inside the style block; other nested rules are
	// written after the parent when nesting is compiled.
	preserve := func(x Rule) bool { _, ok := x.(*UnknownAtRule); return ok }
	hasPreserved, hasHoisted := false, false
	if !supportsNesting {
		for _, x := range r.Rules {
			if preserve(x) {
				hasPreserved = true
			} else {
				hasHoisted = true
			}
		}
	}
	n := r.Decls.Len()
	hasDecls := supportsNesting || n > 0 || len(r.Rules) == 0 || hasPreserved
	if hasDecls {
		serializeSelectorList(p, r.Selectors, p.ctx, false)
		p.Whitespace()
		p.WriteByte('{')
		p.Indent()
		if n > 0 {
			p.Newline()
		}
		p.writeDeclarations(&r.Decls, (supportsNesting && len(r.Rules) > 0) || hasPreserved)
	}
	newline := func() {
		if !p.Minify && (supportsNesting || n > 0 || hasPreserved) && len(r.Rules) > 0 {
			if n > 0 || hasPreserved {
				p.WriteByte('\n')
			}
			p.Newline()
		}
	}
	end := func() {
		if hasDecls {
			p.Dedent()
			p.Newline()
			p.WriteByte('}')
		}
	}
	if supportsNesting {
		newline()
		p.writeRules(r.Rules)
		end()
		return
	}
	first := true
	for _, x := range r.Rules {
		if !preserve(x) {
			continue
		}
		if !p.Minify || first {
			p.Newline()
		}
		p.writeRule(x)
		first = false
	}
	end()
	if hasHoisted {
		newline()
		saved := p.ctx
		p.ctx = &styleContext{selectors: r.Selectors, parent: saved}
		var hoisted []Rule
		for _, x := range r.Rules {
			if !preserve(x) {
				hoisted = append(hoisted, x)
			}
		}
		p.writeRules(hoisted)
		p.ctx = saved
	}
}

func (p *Printer) writeKeyframesName(r *KeyframesRule) {
	if r.NameIsString {
		// KeyframesName::Custom: printed as an identifier when it is one.
		switch strings.ToLower(r.Name) {
		case "none", "initial", "inherit", "unset", "default", "revert", "revert-layer":
			serializeString(&p.Builder, r.Name)
			return
		}
		p.WriteIdent(r.Name)
		return
	}
	p.WriteIdent(r.Name)
}

func (p *Printer) writeKeyframe(k *Keyframe) {
	for i, s := range k.Selectors {
		if i > 0 {
			p.Delim(',', false)
		}
		s.ToCSS(p)
	}
	p.writeDeclarationBlock(&k.Decls)
}

func (s KeyframeSelector) ToCSS(p *Printer) {
	switch {
	case s.Name == "to", s.Name == "" && s.Pct == 1 && p.Minify:
		p.WriteString("to")
	case s.Name == "from" && p.Minify:
		p.WriteString("0%")
	case s.Name == "from":
		p.WriteString("from")
	default:
		if s.Name != "" {
			p.WriteString(s.Name)
			p.WriteByte(' ')
		}
		p.WritePercentage(s.Pct)
	}
}
