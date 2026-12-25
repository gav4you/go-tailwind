// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's stylesheet parser (src/parser.rs
// with cssparser's rules_and_declarations.rs) and its rules (src/rules/: mod.rs
// minify and printing, style.rs, media.rs, supports.rs, keyframes.rs,
// starting_style.rs). The other at-rules are in atrules.go and rules_*.go, and
// media queries in media.go.

package lightningcss

import (
	"slices"
	"strings"
)

// Rule is a CSS rule.
type Rule interface {
	isRule()
	at() loc
	setLoc(loc)
}

// loc is where a rule starts in the style sheet, in bytes. One that is made from
// another rule has the loc of that.
type loc int

func (l *loc) at() loc       { return *l }
func (l *loc) setLoc(at loc) { *l = at }

// StyleRule is a qualified (style) rule.
type StyleRule struct {
	loc
	Selectors    SelectorList
	Decls        DeclarationBlock
	Rules        []Rule
	VendorPrefix VendorPrefix
}

// MediaRule is @media.
type MediaRule struct {
	loc
	Query MediaList
	Rules []Rule
	list  minifiedRules
}

// ContainerRule is @container (rules/container.rs): an optional name and
// an optional condition, kept as tokens when it does not parse.
type ContainerRule struct {
	loc
	Name      string
	Condition *QueryCondition
	Rules     []Rule
	list      minifiedRules
}

// LayerStatementRule is @layer a, b; (rules/layer.rs). A name is its
// dot-separated parts.
type LayerStatementRule struct {
	loc
	Names [][]string
}

// LayerBlockRule is @layer [name] { rules }; Name is nil when anonymous.
type LayerBlockRule struct {
	loc
	Name  []string
	Rules []Rule
	list  minifiedRules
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
	loc
	Rules []Rule
}

// StartingStyleRule is @starting-style (rules/starting_style.rs).
type StartingStyleRule struct {
	loc
	Rules []Rule
}

// SupportsRule is @supports.
type SupportsRule struct {
	loc
	Condition *SupportsCondition
	Rules     []Rule
	list      minifiedRules
}

// KeyframesRule is @keyframes.
type KeyframesRule struct {
	loc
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
	loc
	Name    string
	Prelude TokenList
	Block   *TokenList
}

// NestedDeclarationsRule is the invisible rule upstream (rules/nesting.rs)
// wraps declarations in when they follow a nested rule, or sit directly
// inside an @media/@supports block nested in a style rule.
type NestedDeclarationsRule struct {
	loc
	Decls DeclarationBlock
}

type ignoredRule struct{ loc }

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

	source  string
	flags   parserFlags
	skipped []Skipped
}

// styleContext is the chain of parent style rules while printing nested rules.
type styleContext struct {
	selectors SelectorList
	parent    *styleContext
}

// ---- parsing ----

// ParseStylesheet parses css with error recovery (invalid rules and
// declarations are dropped), as StyleSheet::parse with error_recovery.
func ParseStylesheet(css string) *Stylesheet { return parseStylesheet(css, 0) }

func parseStylesheet(css string, flags parserFlags) *Stylesheet {
	p := NewParser(css)
	p.t.flags = flags
	s := &Stylesheet{source: css, flags: flags}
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
	top := topStart
	for first := true; ; first = false {
		p.skipCDCAndCDO()
		start := p.State()
		b, ok := p.nextByte()
		if !ok {
			s.skipped = p.t.skipped
			return s
		}
		if b == '@' {
			if tok, err := p.NextIncludingWhitespaceAndComments(); err == nil && tok.Type == TAtKeyword {
				if first && equalFold(tok.Value, "charset") {
					ParseUntilAfter(p, DelimSemicolon|DelimCurlyBracketBlock, func(*Parser) (struct{}, error) { return struct{}{}, nil })
				} else if r, err := parseTopLevelAtRule(p, tok.Value, loc(start.pos), &top); err != nil {
					p.skip(start.pos, DeclarationBlock{})
					p.t.skipped[len(p.t.skipped)-1].IsLateImport = err == errLateImport
				} else if r != nil {
					s.Rules = append(s.Rules, r)
				}
				continue
			}
			p.Reset(start)
		}
		r, err := parseQualifiedRule(p, false)
		if err == nil {
			s.Rules = append(s.Rules, r)
		} else {
			p.skip(start.pos, DeclarationBlock{})
		}
		if err != errBadDeclaration {
			top = topBody
		}
	}
}

// parseGroupBody is parse_style_block for @media/@supports: inside a style
// rule declarations are allowed, and those before any nested rule are
// wrapped in a NestedDeclarationsRule put first.
func parseGroupBody(p *Parser, nested bool) []Rule {
	if !nested {
		return parseRuleList(p, false)
	}
	start := loc(p.Position())
	var decls DeclarationBlock
	var rules []Rule
	parseStyleBody(p, &decls, &rules)
	if decls.Len() > 0 {
		rules = append([]Rule{&NestedDeclarationsRule{loc: start, Decls: decls}}, rules...)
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
			if r, err := parseNestedAtRule(p, tok.Value, loc(start.pos), nested); err != nil {
				p.skip(start.pos, DeclarationBlock{})
			} else if r != nil {
				rules = append(rules, r)
			}
			continue
		}
		p.Reset(start)
		if r, err := parseQualifiedRule(p, nested); err == nil {
			rules = append(rules, r)
		} else {
			p.skip(start.pos, DeclarationBlock{})
		}
	}
}

func parseQualifiedRule(p *Parser, nested bool) (Rule, error) {
	p.SkipWhitespace()
	start := p.Position()
	// cssparser's parse_qualified_rule: a prelude that looks like a custom
	// property is the remnant of a bad declaration (nested) or a block.
	if looksLikeCustomProperty(p) {
		d := DelimCurlyBracketBlock
		if nested {
			d = DelimSemicolon
		}
		ParseUntilAfter(p, d, func(*Parser) (struct{}, error) { return struct{}{}, nil })
		return nil, errBadDeclaration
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
		r := parseStyleRuleBlock(p, sel)
		r.loc = loc(start)
		return r, nil
	})
}

func parseStyleRuleBlock(p *Parser, selectors SelectorList) *StyleRule {
	r := &StyleRule{Selectors: selectors}
	parseStyleBody(p, &r.Decls, &r.Rules)
	return r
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
	for {
		p.SkipWhitespace()
		start := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return
		}
		fail := func() {
			p.skip(start.pos, *decls)
			decls.Normal, decls.Important = nil, nil
		}
		switch tok.Type {
		case TCloseCurlyBracket, TWhiteSpace, TSemicolon, TComment:
			continue
		case TAtKeyword:
			if r, err := parseNestedAtRule(p, tok.Value, loc(start.pos), true); err == nil {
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
			_, err := tryUntilAfter(p, DelimSemicolon, func(p *Parser) (struct{}, error) {
				if err := p.ExpectColon(); err != nil {
					return struct{}{}, err
				}
				if fresh != nil {
					fresh.loc = loc(p.Position())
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

// parseKeyframes is KeyframeListParser under RuleBodyParser. A keyframe
// with a step or a declaration that does not parse is dropped.
func parseKeyframes(p *Parser) []Keyframe {
	var out []Keyframe
	for {
		p.SkipWhitespace()
		start := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return out
		}
		switch tok.Type {
		case TCloseCurlyBracket, TWhiteSpace, TSemicolon, TComment:
			continue
		case TAtKeyword:
			parseAtRule(p, func(*Parser) (atRulePrelude, error) { return atRulePrelude{}, errInvalidValue })
			p.skip(start.pos, DeclarationBlock{})
			continue
		}
		p.Reset(start)
		sels, err := ParseUntilBefore(p, DelimCurlyBracketBlock, func(p *Parser) ([]KeyframeSelector, error) {
			return ParseCommaSeparated(p, parseKeyframeSelector)
		})
		if p.ExpectCurlyBracketBlock() != nil || err != nil {
			p.skip(start.pos, DeclarationBlock{})
			continue
		}
		if d, err := ParseNestedBlock(p, parseDeclarationBlock); err == nil {
			out = append(out, Keyframe{Selectors: sels, Decls: d})
		}
	}
}

// parseRuleBody is cssparser's RuleBodyParser for a block without qualified
// rules. declaration parses a declaration after its colon, and atRule the
// prelude of an at-rule; nil accepts none. An item that fails is skipped,
// and the first error is returned: some rules are dropped for one.
func parseRuleBody(p *Parser, declaration func(name string, p *Parser) error, atRule func(name string, at loc, p *Parser) (atRulePrelude, error)) error {
	var first error
	for {
		p.SkipWhitespace()
		start := p.Position()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return first
		}
		switch {
		case tok.Type == TCloseCurlyBracket, tok.Type == TWhiteSpace, tok.Type == TSemicolon, tok.Type == TComment:
			continue
		case tok.Type == TAtKeyword:
			_, err = parseAtRule(p, func(p *Parser) (atRulePrelude, error) {
				if atRule == nil {
					return atRulePrelude{}, errInvalidValue
				}
				return atRule(tok.Value, loc(start), p)
			})
		default:
			_, err = ParseUntilAfter(p, DelimSemicolon, func(p *Parser) (struct{}, error) {
				if tok.Type != TIdent || declaration == nil {
					return struct{}{}, errUnexpected(tok)
				}
				if err := p.ExpectColon(); err != nil {
					return struct{}{}, err
				}
				return struct{}{}, declaration(tok.Value, p)
			})
		}
		if err != nil {
			p.skip(start, DeclarationBlock{})
		}
		if first == nil {
			first = err
		}
	}
}

// parseDeclarationBlock is DeclarationBlock::parse. The error is that of the
// first declaration left out, which upstream ignores with error recovery.
func parseDeclarationBlock(p *Parser) (d DeclarationBlock, err error) {
	err = parseRuleBody(p, func(name string, p *Parser) error { return parseDeclaration(name, p, &d) }, nil)
	return d, err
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
	customMedia       map[string]*CustomMediaRule // nil if they are not compiled
	conditions        int                         // that they stood for so far, see maxConditions
	// What was minified more than once so far, and how much can be, see maxRepeats
	repeats, mostRepeats int
	// What was copied so far, and how much can be, see maxCopies
	copies, mostCopies int
	noShortcuts        bool // for a test: minify all of it again, as upstream does
	// err is the first error, of the rule at errPos.
	err    *Error
	errPos int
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
	style := &StyleRule{loc: r.loc, Selectors: SelectorList(cloneList(r.Selectors)),
		Decls: DeclarationBlock{Normal: append([]Property(nil), ctx.extra.dark...), size: r.Decls.size}}
	return []Rule{&MediaRule{loc: r.loc, Query: q, Rules: []Rule{style}}}
}

// supportsRules is PropertyHandlerContext::get_supports_rules.
func (ctx *minifyContext) supportsRules(r *StyleRule) []Rule {
	var rules []Rule
	for _, e := range ctx.extra.supports {
		style := &StyleRule{loc: r.loc, Selectors: SelectorList(cloneList(r.Selectors)), Decls: e.Decls.clone(), VendorPrefix: PrefixNone}
		rules = append(rules, &SupportsRule{loc: r.loc, Condition: e.Condition, Rules: []Rule{style}})
	}
	return rules
}

// Minify is StyleSheet::minify. Only @custom-media rules can give an error.
func (s *Stylesheet) Minify(t Targets) error { return s.minify(&minifyContext{targets: t}) }

func (s *Stylesheet) minify(ctx *minifyContext) error {
	ctx.mostRepeats, ctx.mostCopies = maxRepeats(len(s.source)), maxCopies(len(s.source))
	if s.flags&flagCustomMedia != 0 && ctx.targets.ShouldCompile("CustomMediaQueries", FeatCustomMediaQueries) {
		ctx.customMedia = customMediaRules(s.Rules)
	}
	s.Rules = minifyRules(s.Rules, ctx, false)
	if ctx.err != nil {
		return errorAt(s.source, ctx.errPos, ctx.err.Message)
	}
	return nil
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
		layer.Rules = layer.list.minify(layer.Rules, ctx, parentIsUnused)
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
		stmt = &LayerStatementRule{loc: layer.loc, Names: [][]string{layer.Name}}
		out = append(out, stmt)
	}
	return out
}

func minifyRules(in []Rule, ctx *minifyContext, parentIsUnused bool) []Rule {
	return minifyMoreRules(nil, nil, in, ctx, parentIsUnused)
}

// minifyMoreRules is CssRuleList::minify. rules are already done, and list knows
// more about them, if they have been minified before.
func minifyMoreRules(list *minifiedRules, rules, in []Rule, ctx *minifyContext, parentIsUnused bool) []Rule {
	keyframeIdx := map[string]int{}
	earlier := &earlierRules{}
	if list != nil {
		earlier = &list.earlier
	}
	compatible := compatibleRules{}
	layerIdx := map[string]int{}
	propertyIdx := map[string]int{}
	fontFeatures := map[string]*FontFeatureValuesRule{}
	hasLayers := false
	for i, rule := range in {
		list.next(i, rule, rules, ctx)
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
		case *FontFeatureValuesRule:
			key := valueKey(r.Families)
			if first := fontFeatures[key]; first != nil {
				first.merge(r)
				continue
			}
			fontFeatures[key] = r
		case *PropertyRule:
			// The last rule for a property is the one that counts.
			if i, ok := propertyIdx[r.Name]; ok {
				rules[i] = r
				continue
			}
			propertyIdx[r.Name] = len(rules)
		case *ScopeRule:
			r.Rules = minifyRules(r.Rules, ctx, false)
		case *NestRule:
			r.Style.minify(ctx)
		case *ImportRule:
			// @layer blocks can't be inlined into layers declared before imports.
			layerIdx = map[string]int{}
		case *LayerStatementRule:
			// A block for each declared name, so later blocks merge into it.
			for _, n := range r.Names {
				if _, ok := layerIdx[layerKey(n)]; !ok {
					layerIdx[layerKey(n)] = len(rules)
					hasLayers = true
					rules = append(rules, &LayerBlockRule{loc: r.loc, Name: n})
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
				if last, ok := rules[len(rules)-1].(*MediaRule); ok && last.Query.equal(r.Query) && ctx.mayRepeat() {
					last.Rules = append(last.Rules, r.Rules...)
					last.minify(ctx, parentIsUnused)
					list.changed(len(rules) - 1)
					continue
				}
			}
			r.minify(ctx, parentIsUnused)
			if len(r.Rules) == 0 || r.Query.neverMatches() {
				continue
			}
		case *CustomMediaRule:
			if ctx.customMedia != nil {
				continue
			}
		case *SupportsRule:
			if len(rules) > 0 {
				if last, ok := rules[len(rules)-1].(*SupportsRule); ok && last.Condition.equal(r.Condition) && ctx.mayRepeat() {
					last.Rules = append(last.Rules, r.Rules...)
					last.minify(ctx, parentIsUnused)
					list.changed(len(rules) - 1)
					continue
				}
			}
			r.minify(ctx, parentIsUnused)
			if len(r.Rules) == 0 {
				continue
			}
		case *ContainerRule:
			if len(rules) > 0 {
				if last, ok := rules[len(rules)-1].(*ContainerRule); ok && last.Name == r.Name && last.Condition.equal(r.Condition) && ctx.mayRepeat() {
					last.Rules = append(last.Rules, r.Rules...)
					last.Rules = last.list.minify(last.Rules, ctx, parentIsUnused)
					list.changed(len(rules) - 1)
					continue
				}
			}
			r.Rules = r.list.minify(r.Rules, ctx, parentIsUnused)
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
					if hasPseudoElement(s) {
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
				if last, ok := rules[len(rules)-1].(*StyleRule); ok && mergeStyleRules(r, last, compatible, ctx) {
					for len(rules) >= 2 {
						l, ok1 := rules[len(rules)-1].(*StyleRule)
						prev, ok2 := rules[len(rules)-2].(*StyleRule)
						if ok1 && ok2 && mergeStyleRules(l, prev, compatible, ctx) {
							rules = rules[:len(rules)-1]
							continue
						}
						break
					}
					merged = true
					list.changed(len(rules) - 1)
				}
			}
			supports, logical := ctx.supportsRules(r), ctx.additionalRules(r)
			var incompatibleRules []*StyleRule
			var incompatibleSupports, incompatibleLogical [][]Rule
			for _, s := range incompatible {
				c := ctx.copyRule(r, SelectorList{s})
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
				nestedRule = &StyleRule{loc: r.loc, Selectors: SelectorList(cloneList(r.Selectors)), Rules: r.Rules, VendorPrefix: r.VendorPrefix}
				r.Rules = nil
			}
			if !merged && !r.isEmpty() {
				rules = append(rules, r)
				if len(r.Rules) == 0 {
					list.dropped(earlier.add(rules))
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
	list.done(rules, ctx)
	if hasLayers {
		rules = optimizeLayers(rules, ctx, parentIsUnused)
	}
	return rules
}

// copyRule returns a copy of a style rule with these selectors. Both can be minified
// again without a change to the other.
func (ctx *minifyContext) copyRule(r *StyleRule, selectors SelectorList) *StyleRule {
	if ctx.copies += 1 + r.Decls.Len() + countParts(selectors); ctx.copies > ctx.mostCopies {
		panic(tooMuch{tooManyCopies, int(r.loc)})
	}
	return &StyleRule{loc: r.loc, Selectors: selectors, Decls: r.Decls.clone(), Rules: ctx.copyRules(r.Rules), VendorPrefix: r.VendorPrefix}
}

// copyRules does it for the rules in a style rule. Minifying leaves the kinds that are
// not here as they are.
func (ctx *minifyContext) copyRules(rules []Rule) []Rule {
	ctx.copies += len(rules)
	rules = slices.Clone(rules)
	for i, rule := range rules {
		switch r := rule.(type) {
		case *StyleRule:
			rules[i] = ctx.copyRule(r, cloneList(r.Selectors))
		case *NestRule:
			rules[i] = &NestRule{r.loc, ctx.copyRule(r.Style, cloneList(r.Style.Selectors))}
		case *NestedDeclarationsRule:
			ctx.copies += r.Decls.Len()
			rules[i] = &NestedDeclarationsRule{r.loc, r.Decls.clone()}
		case *MediaRule:
			rules[i] = &MediaRule{loc: r.loc, Query: slices.Clone(r.Query), Rules: ctx.copyRules(r.Rules)}
		case *SupportsRule:
			rules[i] = &SupportsRule{loc: r.loc, Condition: r.Condition, Rules: ctx.copyRules(r.Rules)}
		case *ContainerRule:
			rules[i] = &ContainerRule{loc: r.loc, Name: r.Name, Condition: r.Condition, Rules: ctx.copyRules(r.Rules)}
		case *LayerBlockRule:
			rules[i] = &LayerBlockRule{loc: r.loc, Name: r.Name, Rules: ctx.copyRules(r.Rules)}
		case *StartingStyleRule:
			rules[i] = &StartingStyleRule{r.loc, ctx.copyRules(r.Rules)}
		case *ScopeRule:
			rules[i] = &ScopeRule{loc: r.loc, Start: r.Start, End: r.End, Rules: ctx.copyRules(r.Rules)}
		case *MozDocumentRule:
			rules[i] = &MozDocumentRule{r.loc, ctx.copyRules(r.Rules)}
		}
	}
	return rules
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
	r.Rules = r.list.minify(r.Rules, ctx, parentIsUnused)
	ctx.targets = outer
}

// minify is MediaRule::minify.
func (r *MediaRule) minify(ctx *minifyContext, parentIsUnused bool) {
	r.Rules = r.list.minify(r.Rules, ctx, parentIsUnused)
	if ctx.err != nil {
		return
	}
	if ctx.customMedia != nil {
		if err := r.Query.applyCustomMedia(ctx, int(r.loc)); err != nil {
			ctx.err, ctx.errPos = err, int(r.loc)
			return
		}
	}
	r.Query = r.Query.prefixResolution(ctx.targets)
}

func (r *StyleRule) updatePrefix(ctx *minifyContext) {
	r.VendorPrefix = getPrefix(r.Selectors)
	if r.VendorPrefix.Contains(PrefixNone) && ctx.targets.ShouldCompileSelectors() {
		r.VendorPrefix = downlevelSelectors(r.Selectors, ctx.targets)
	}
}

// hashKey is the same for duplicates. Others can have the same one too, such as
// :is(.a) and .a, which print the same.
func (r *StyleRule) hashKey() string {
	p := &Printer{}
	for _, s := range r.Selectors {
		serializeSelector(p, s, nil, false)
		p.WriteByte(0)
	}
	for _, list := range [...][]Property{r.Decls.Normal, r.Decls.Important} {
		for i := range list {
			p.WriteString(list[i].ID.name())
			p.WriteByte(0)
			p.WriteByte(byte(list[i].ID.Prefix))
		}
	}
	return p.String()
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

func mergeStyleRules(style, last *StyleRule, compatible compatibleRules, ctx *minifyContext) bool {
	if listEqual(style.Selectors, last.Selectors) && compatible.has(style, ctx.targets) &&
		compatible.has(last, ctx.targets) && len(style.Rules) == 0 && len(last.Rules) == 0 && ctx.mayRepeat() {
		ctx.repeats += last.Decls.weight()
		last.Decls.size += style.Decls.size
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
		if compatible.has(style, ctx.targets) && compatible.has(last, ctx.targets) {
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
		rules = append(rules, &SupportsRule{loc: k.loc, Condition: kind.supportsCondition(), Rules: []Rule{c}})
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

func declarationBlocksEqual(a, b *DeclarationBlock) bool {
	return propertiesEqual(a.Normal, b.Normal) && propertiesEqual(a.Important, b.Important)
}

// ---- printing ----

// ToCSS prints the stylesheet.
func (s *Stylesheet) ToCSS(minify bool, t Targets) string {
	return s.print(minify, t, maxOutput(len(s.source))).CSS
}

// print prints up to most bytes.
func (s *Stylesheet) print(minify bool, t Targets, most int) Step {
	p := &Printer{Minify: minify, Targets: t, limit: most}
	p.Grow(len(s.source))
	for _, c := range s.LicenseComments {
		p.WriteString("/*" + c + "*/\n")
	}
	p.writeRules(s.Rules)
	p.Newline()
	return Step{p.String(), p.starts}
}

// start notes that a rule starts where the printer is. at is where it starts in the
// style sheet. Upstream calls it add_mapping.
func (p *Printer) start(at loc) { p.starts = append(p.starts, [2]int{p.Len(), int(at)}) }

func (p *Printer) writeRules(rules []Rule) {
	first := true
	statement := false // whether the rule before is an @import or the like
	for i, r := range rules {
		if _, ok := r.(*ignoredRule); ok {
			continue
		}
		before := statement
		switch r.(type) {
		case *ImportRule, *NamespaceRule, *LayerStatementRule:
			statement = true
		default:
			statement = false
		}
		if first {
			first = false
		} else {
			if !p.Minify && !(before && statement) {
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

// checkLimit stops when the output gets too long, see maxOutput. Nested rules
// multiply in two ways: a selector is written wherever a rule in it has &, and a
// rule with vendor prefixes, with all that is in it, once for each of them.
func (p *Printer) checkLimit() {
	if p.limit > 0 && p.Len() > p.limit {
		panic(tooMuch{tooMuchCSS, p.pos})
	}
}

func (p *Printer) writeRule(r Rule) {
	p.checkLimit()
	switch r := r.(type) {
	case *StyleRule: // which can be there once for each vendor prefix
	case *MediaRule:
		if p.Minify && r.Query.alwaysMatches() {
			p.writeRules(r.Rules)
			return
		}
		p.start(r.loc)
	default:
		p.start(r.at())
	}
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
	case *CustomMediaRule:
		p.WriteString("@custom-media ")
		p.WriteDashedIdent(r.Name)
		p.WriteByte(' ')
		p.writeMediaList(r.Query)
		p.WriteByte(';')
	case *MediaRule:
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
	case *NamespaceRule:
		p.writeNamespace(r)
	case *DescriptorsRule:
		p.writeDescriptorsRule(r)
	case *PropertyRule:
		p.writePropertyRule(r)
	case *FontFeatureValuesRule:
		p.writeFontFeatureValues(r)
	case *ViewTransitionRule:
		p.WriteString("@view-transition")
		p.writeDescriptors(r.Props)
	case *ScopeRule:
		p.writeScope(r)
	case *NestRule:
		if p.ctx == nil {
			p.WriteString("@nest ")
		}
		p.writeRule(r.Style)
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
			outer := p.Targets
			p.Targets.Exclude |= FeatMediaQueries // compiled only if the targets include them
			p.writeCondition(r.Condition, containerQuery)
			p.Targets = outer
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
	p.writeBlock(rules)
}

func (p *Printer) writeBlock(rules []Rule) {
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
		p.start(r.loc)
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
		if saved == nil {
			p.pos = int(r.loc)
		}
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
		switch toLower(r.Name) {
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
