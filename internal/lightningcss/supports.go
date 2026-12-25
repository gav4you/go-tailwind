// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's @supports conditions
// (src/rules/supports.rs).

package lightningcss

import "slices"

type scKind uint8

const (
	scNot scKind = iota
	scAnd
	scOr
	scDecl
	scSelector
	scUnknown
)

// SupportsCondition is an @supports condition.
type SupportsCondition struct {
	Kind     scKind
	Children []*SupportsCondition
	ID       PropertyID
	Raw      string   // declaration value, selector, or unknown text
	features Features // of the colours in the declaration
}

func (c *SupportsCondition) equal(o *SupportsCondition) bool {
	return c.Kind == o.Kind && c.ID.Equal(o.ID) && c.Raw == o.Raw &&
		slices.EqualFunc(c.Children, o.Children, (*SupportsCondition).equal)
}

func parseSupportsCondition(p *Parser) (*SupportsCondition, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("not") }) == nil {
		c, err := parseSupportsInParens(p)
		if err != nil {
			return nil, err
		}
		return &SupportsCondition{Kind: scNot, Children: []*SupportsCondition{c}}, nil
	}
	first, err := parseSupportsInParens(p)
	if err != nil {
		return nil, err
	}
	var operator string
	if p.Try(func(p *Parser) (err error) { operator, err = parseOperator(p); return err }) != nil {
		return first, nil
	}
	c := &SupportsCondition{Kind: scAnd}
	if operator == "or" {
		c.Kind = scOr
	}
	declared := map[supportsDecl]*SupportsCondition{}
	c.add(first, declared)
	for {
		next, err := parseSupportsInParens(p)
		if err != nil {
			return nil, err
		}
		c.add(next, declared)
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching(operator) }) != nil {
			break
		}
	}
	if len(c.Children) == 1 {
		return first, nil
	}
	return c, nil
}

// supportsDecl is a declaration in a condition, whatever its vendor prefix.
type supportsDecl struct {
	id  PropertyID
	raw string
}

// add appends a condition of an "and" or an "or". Declarations that differ
// only in the vendor prefix become one, with the prefix of the first; the
// others lose theirs. The rule gets the prefixes that the targets need when it
// is minified.
func (c *SupportsCondition) add(next *SupportsCondition, declared map[supportsDecl]*SupportsCondition) {
	if next.Kind == scDecl {
		d := supportsDecl{propIdVal{next.ID}.withPrefix(PrefixNone).ID, next.Raw}
		if len(c.Children) > 0 {
			next.ID = d.id
		}
		if same := declared[d]; same != nil {
			same.ID.Prefix |= next.ID.Prefix
			return
		}
		declared[d] = next
	}
	c.Children = append(c.Children, next)
}

func parseSupportsInParens(p *Parser) (*SupportsCondition, error) {
	p.SkipWhitespace()
	pos := p.Position()
	tok, err := p.Next()
	if err != nil {
		return nil, err
	}
	switch {
	case tok.Type == TFunction && equalFold(tok.Value, "selector"):
		if c, err := TryParse(p, func(p *Parser) (*SupportsCondition, error) {
			return ParseNestedBlock(p, func(p *Parser) (*SupportsCondition, error) {
				start := p.Position()
				if err := p.ExpectNoErrorToken(); err != nil {
					return nil, err
				}
				return &SupportsCondition{Kind: scSelector, Raw: p.SliceFrom(start)}, nil
			})
		}); err == nil {
			return c, nil
		}
	case tok.Type == TParenthesisBlock:
		if c, err := TryParse(p, func(p *Parser) (*SupportsCondition, error) {
			return ParseNestedBlock(p, func(p *Parser) (*SupportsCondition, error) {
				if c, err := TryParse(p, parseSupportsCondition); err == nil {
					return c, nil
				}
				return parseSupportsDeclaration(p)
			})
		}); err == nil {
			return c, nil
		}
	case tok.Type != TFunction:
		return nil, errUnexpected(tok)
	}
	if _, err := ParseNestedBlock(p, func(p *Parser) (struct{}, error) { return struct{}{}, p.ExpectNoErrorToken() }); err != nil {
		return nil, err
	}
	return &SupportsCondition{Kind: scUnknown, Raw: p.SliceFrom(pos)}, nil
}

// parseSupportsDeclaration is SupportsCondition::parse_declaration.
func parseSupportsDeclaration(p *Parser) (*SupportsCondition, error) {
	name, err := p.ExpectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.ExpectColon(); err != nil {
		return nil, err
	}
	p.SkipWhitespace()
	start := p.Position()
	if err := p.ExpectNoErrorToken(); err != nil {
		return nil, err
	}
	return supportsDeclaration(propertyIDFromName(name), p.again(start, p.Position())), nil
}

// supportsDeclaration returns the condition for a declaration whose value is what the
// parser is over. Upstream reads the value once more for each rule with the condition.
// Here that is done once for all rules with the same value.
func supportsDeclaration(id PropertyID, value *Parser) *SupportsCondition {
	raw, all := value.t.input, value.t.all
	features, ok := all.features[raw]
	if !ok {
		if t, err := ParseTokenList(value); err == nil {
			features = t.features()
		}
		if all.features == nil {
			all.features = map[string]Features{}
		}
		all.features[raw] = features
	}
	return &SupportsCondition{Kind: scDecl, ID: id, Raw: raw, features: features}
}

// setPrefixesForTargets is SupportsCondition::set_prefixes_for_targets: a
// declaration of an unprefixed property tests each prefix the targets need.
func (c *SupportsCondition) setPrefixesForTargets(t Targets) {
	switch c.Kind {
	case scNot, scAnd, scOr:
		for _, ch := range c.Children {
			ch.setPrefixesForTargets(t)
		}
	case scDecl:
		if c.ID.Prefix.OrNone().Contains(PrefixNone) {
			id := propIdVal{c.ID}
			id.setPrefixesForTargets(t)
			c.ID = id.ID
		}
	}
}

// supportedFeatures is SupportsCondition::get_supported_features: the
// features of the colours in the declarations that the condition tests.
func (c *SupportsCondition) supportedFeatures() Features {
	f, _ := c.testedFeatures()
	return f
}

// testedFeatures also reports whether a browser that meets the condition has
// the features: a "not" or an "or" does not tell.
func (c *SupportsCondition) testedFeatures() (Features, bool) {
	switch c.Kind {
	case scNot, scOr:
		return 0, false
	case scAnd:
		var all Features
		for _, ch := range c.Children {
			f, ok := ch.testedFeatures()
			if !ok {
				return 0, false
			}
			all |= f
		}
		return all, true
	}
	return c.features, true
}

func (c *SupportsCondition) needsParens(parent *SupportsCondition) bool {
	switch c.Kind {
	case scNot:
		return true
	case scAnd:
		return parent.Kind != scAnd
	case scOr:
		return parent.Kind != scOr
	}
	return false
}

func (c *SupportsCondition) toCSSParens(p *Printer, parens bool) {
	if parens {
		p.WriteByte('(')
	}
	c.toCSS(p)
	if parens {
		p.WriteByte(')')
	}
}

func (c *SupportsCondition) toCSS(p *Printer) {
	switch c.Kind {
	case scNot:
		p.WriteString("not ")
		c.Children[0].toCSSParens(p, c.Children[0].needsParens(c))
	case scAnd, scOr:
		word := " and "
		if c.Kind == scOr {
			word = " or "
		}
		for i, ch := range c.Children {
			if i > 0 {
				p.WriteString(word)
			}
			ch.toCSSParens(p, ch.needsParens(c))
		}
	case scDecl:
		p.WriteByte('(')
		prefix := c.ID.Prefix
		if c.ID.Info == nil {
			prefix = 0
		}
		prefix = prefix.OrNone()
		if prefix != PrefixNone {
			p.WriteByte('(')
		}
		first := true
		prefix.each(func(vp VendorPrefix) {
			if !first {
				p.WriteString(") or (")
			}
			first = false
			p.WriteString(vp.String())
			serializeName(&p.Builder, c.ID.name())
			p.Delim(':', false)
			p.WriteString(c.Raw)
		})
		if prefix != PrefixNone {
			p.WriteByte(')')
		}
		p.WriteByte(')')
	case scSelector:
		p.WriteString("selector(")
		p.WriteString(c.Raw)
		p.WriteByte(')')
	case scUnknown:
		p.WriteString(c.Raw)
	}
}
