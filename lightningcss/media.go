// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's media queries
// (src/media_query.rs) and @supports conditions (src/rules/supports.rs),
// for the queries Tailwind and its plugins write: media types, and/or/not,
// plain, boolean and range features. Range syntax is printed as min-/max-
// features, as Turbopack's include = MediaRangeSyntax asks.

package lightningcss

import (
	"strings"
)

// MediaList is a comma-separated media query list.
type MediaList []MediaQuery

// MediaQuery is one media query.
type MediaQuery struct {
	Qualifier string // "", "only", "not"
	MediaType string // "all" when absent
	Condition *MediaCondition
}

type mcKind uint8

const (
	mcFeature mcKind = iota
	mcNot
	mcAnd
	mcOr
)

// MediaCondition is a media condition tree.
type MediaCondition struct {
	Kind     mcKind
	Feature  mediaFeature
	Children []*MediaCondition
}

type mediaFeature struct {
	name  string // lowercased, without min-/max-
	op    string // "", ":" plain, "=", ">=", "<=", ">", "<"; "" = boolean
	value TokenList
}

func parseMediaList(p *Parser) (MediaList, error) {
	var list MediaList
	for {
		q, err := ParseUntilBefore(p, DelimComma, parseMediaQuery)
		if err == nil {
			list = append(list, q)
		} else {
			list = append(list, MediaQuery{Qualifier: "not", MediaType: "all"})
		}
		tok, err := p.Next()
		if err != nil {
			return list, nil
		}
		if tok.Type != TComma {
			return list, nil
		}
	}
}

func parseMediaQuery(p *Parser) (MediaQuery, error) {
	q := MediaQuery{MediaType: "all"}
	st := p.State()
	ident, err := p.ExpectIdent()
	if err == nil {
		l := strings.ToLower(ident)
		if l == "only" || l == "not" {
			q.Qualifier = l
			if ident, err = p.ExpectIdent(); err != nil {
				return q, err
			}
			l = strings.ToLower(ident)
		}
		switch l {
		case "and", "or", "not", "only", "layer":
			return q, errInvalidValue
		}
		q.MediaType = l
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("and") }) == nil {
			c, err := parseMediaCondition(p, false)
			if err != nil {
				return q, err
			}
			q.Condition = c
		}
		return q, nil
	}
	p.Reset(st)
	c, err := parseMediaCondition(p, true)
	if err != nil {
		return q, err
	}
	q.Condition = c
	return q, nil
}

func parseMediaCondition(p *Parser, allowOr bool) (*MediaCondition, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("not") }) == nil {
		c, err := parseMediaInParens(p)
		if err != nil {
			return nil, err
		}
		return &MediaCondition{Kind: mcNot, Children: []*MediaCondition{c}}, nil
	}
	first, err := parseMediaInParens(p)
	if err != nil {
		return nil, err
	}
	conds := []*MediaCondition{first}
	var op string
	for {
		st := p.State()
		ident, err := p.ExpectIdent()
		if err != nil {
			p.Reset(st)
			break
		}
		l := strings.ToLower(ident)
		if (l != "and" && l != "or") || (op != "" && l != op) || (l == "or" && !allowOr) {
			p.Reset(st)
			if op != "" && l != op && (l == "and" || l == "or") {
				return nil, errInvalidValue
			}
			break
		}
		op = l
		c, err := parseMediaInParens(p)
		if err != nil {
			return nil, err
		}
		conds = append(conds, c)
	}
	if len(conds) == 1 {
		return first, nil
	}
	k := mcAnd
	if op == "or" {
		k = mcOr
	}
	return &MediaCondition{Kind: k, Children: conds}, nil
}

func parseMediaInParens(p *Parser) (*MediaCondition, error) {
	if err := p.ExpectParenthesisBlock(); err != nil {
		return nil, err
	}
	return ParseNestedBlock(p, func(p *Parser) (*MediaCondition, error) {
		if c, err := TryParse(p, func(p *Parser) (*MediaCondition, error) { return parseMediaCondition(p, true) }); err == nil {
			return c, nil
		}
		f, err := parseMediaFeature(p)
		if err != nil {
			return nil, err
		}
		return &MediaCondition{Kind: mcFeature, Feature: f}, nil
	})
}

func parseMediaFeature(p *Parser) (mediaFeature, error) {
	st := p.State()
	if name, err := p.ExpectIdent(); err == nil {
		l := strings.ToLower(name)
		if p.IsExhausted() {
			return mediaFeature{name: l}, nil
		}
		if p.Try(func(p *Parser) error { return p.ExpectColon() }) == nil {
			v, err := ParseTokenList(p)
			if err != nil {
				return mediaFeature{}, err
			}
			op := ":"
			switch {
			case strings.HasPrefix(l, "min-") && isRangeFeature(l[4:]):
				l, op = l[4:], ">="
			case strings.HasPrefix(l, "max-") && isRangeFeature(l[4:]):
				l, op = l[4:], "<="
			}
			return mediaFeature{name: l, op: op, value: v}, nil
		}
		// name <op> value
		op, err := parseMediaOp(p)
		if err == nil && isRangeFeature(l) {
			v, err := ParseTokenList(p)
			if err == nil && len(v) > 0 {
				return mediaFeature{name: l, op: op, value: v}, nil
			}
		}
	}
	p.Reset(st)
	return mediaFeature{}, errInvalidValue
}

func parseMediaOp(p *Parser) (string, error) {
	tok, err := p.Next()
	if err != nil || tok.Type != TDelim {
		return "", errInvalidValue
	}
	switch tok.Delim {
	case '=':
		return "=", nil
	case '>', '<':
		st := p.State()
		if t2, err := p.NextIncludingWhitespace(); err == nil && t2.Type == TDelim && t2.Delim == '=' {
			return string(tok.Delim) + "=", nil
		}
		p.Reset(st)
		return string(tok.Delim), nil
	}
	return "", errInvalidValue
}

func isRangeFeature(name string) bool {
	switch name {
	case "width", "height", "aspect-ratio", "device-width", "device-height", "device-aspect-ratio",
		"resolution", "color", "color-index", "monochrome", "horizontal-viewport-segments", "vertical-viewport-segments":
		return true
	}
	return false
}

func (l MediaList) alwaysMatches() bool {
	if len(l) == 0 {
		return true
	}
	for _, q := range l {
		if q.Qualifier == "" && q.MediaType == "all" && q.Condition == nil {
			return true
		}
	}
	return false
}

func (l MediaList) neverMatches() bool {
	if len(l) == 0 {
		return false
	}
	for _, q := range l {
		if !(q.Qualifier == "not" && q.MediaType == "all" && q.Condition == nil) {
			return false
		}
	}
	return true
}

func mediaListEqual(a, b MediaList) bool {
	pa, pb := &Printer{Minify: true}, &Printer{Minify: true}
	pa.writeMediaList(a)
	pb.writeMediaList(b)
	return len(a) == len(b) && pa.String() == pb.String()
}

func (p *Printer) writeMediaList(l MediaList) {
	if len(l) == 0 {
		p.WriteString("not all")
		return
	}
	for i, q := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		p.writeMediaQuery(q)
	}
}

func (p *Printer) writeMediaQuery(q MediaQuery) {
	if q.Qualifier != "" {
		p.WriteString(q.Qualifier)
		p.WriteByte(' ')
	}
	if q.MediaType == "all" {
		if q.Qualifier != "" || q.Condition == nil {
			p.WriteString("all")
		}
	} else {
		p.WriteString(q.MediaType)
	}
	if q.Condition == nil {
		return
	}
	needsParens := false
	if q.MediaType != "all" || q.Qualifier != "" {
		p.WriteString(" and ")
		needsParens = q.Condition.Kind == mcOr
	}
	if needsParens {
		p.WriteByte('(')
	}
	p.writeMediaCondition(q.Condition)
	if needsParens {
		p.WriteByte(')')
	}
}

func (c *MediaCondition) needsParens(parent mcKind, hasParent bool) bool {
	switch c.Kind {
	case mcNot:
		return true
	case mcAnd, mcOr:
		return !hasParent || parent != c.Kind
	}
	return false
}

func (p *Printer) writeMediaCondition(c *MediaCondition) {
	switch c.Kind {
	case mcFeature:
		p.writeMediaFeature(c.Feature)
	case mcNot:
		p.WriteString("not ")
		ch := c.Children[0]
		paren := ch.Kind == mcAnd || ch.Kind == mcOr || ch.Kind == mcNot
		if paren {
			p.WriteByte('(')
		}
		p.writeMediaCondition(ch)
		if paren {
			p.WriteByte(')')
		}
	case mcAnd, mcOr:
		word := " and "
		if c.Kind == mcOr {
			word = " or "
		}
		for i, ch := range c.Children {
			if i > 0 {
				p.WriteString(word)
			}
			paren := ch.Kind != mcFeature && (ch.Kind == mcNot || ch.Kind != c.Kind)
			if paren {
				p.WriteByte('(')
			}
			p.writeMediaCondition(ch)
			if paren {
				p.WriteByte(')')
			}
		}
	}
}

func (p *Printer) writeMediaFeature(f mediaFeature) {
	p.WriteByte('(')
	switch f.op {
	case "":
		p.WriteString(f.name)
	case ":":
		p.WriteString(f.name)
		p.Delim(':', false)
		p.writeMediaValue(f.value)
	case ">=", "<=", "=":
		if f.op == ">=" {
			p.WriteString("min-")
		} else if f.op == "<=" {
			p.WriteString("max-")
		}
		p.WriteString(f.name)
		p.Delim(':', false)
		p.writeMediaValue(f.value)
	case ">", "<":
		p.WriteString("not (")
		if f.op == ">" {
			p.WriteString("max-")
		} else {
			p.WriteString("min-")
		}
		p.WriteString(f.name)
		p.Delim(':', false)
		p.writeMediaValue(f.value)
		p.WriteByte(')')
	}
	p.WriteByte(')')
}

// writeMediaValue prints a feature value: lengths as typed lengths (0 has
// no unit), numbers, ratios and identifiers.
func (p *Printer) writeMediaValue(v TokenList) {
	for i := range v {
		t := &v[i]
		switch {
		case t.Kind == tovLength:
			p.WriteLength(t.Num, t.Unit)
		case t.Kind == tovToken && t.Tok.Type == TWhiteSpace:
			// ratios print as a/b
		case t.Kind == tovToken && t.Tok.Type == TDelim && t.Tok.Delim == '/':
			p.WriteByte('/')
		default:
			p.WriteTokenList(v[i:i+1], false)
		}
	}
}

// WriteLength is LengthValue::to_css (a zero length prints as 0).
func (p *Printer) WriteLength(v float32, unit string) {
	if v == 0 {
		p.WriteByte('0')
		return
	}
	p.WriteDimension(v, unit)
}

// ---- @supports ----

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
	Raw      string // declaration value, selector, or unknown text
}

func (c *SupportsCondition) equal(o *SupportsCondition) bool {
	a, b := &Printer{Minify: true}, &Printer{Minify: true}
	c.toCSS(a)
	o.toCSS(b)
	return a.String() == b.String()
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
	conds := []*SupportsCondition{first}
	var op string
	for {
		st := p.State()
		ident, err := p.ExpectIdent()
		if err != nil {
			p.Reset(st)
			break
		}
		l := strings.ToLower(ident)
		if (l != "and" && l != "or") || (op != "" && op != l) {
			p.Reset(st)
			break
		}
		op = l
		c, err := parseSupportsInParens(p)
		if err != nil {
			return nil, err
		}
		conds = append(conds, c)
	}
	if len(conds) == 1 {
		return first, nil
	}
	k := scAnd
	if op == "or" {
		k = scOr
	}
	return &SupportsCondition{Kind: k, Children: conds}, nil
}

func parseSupportsInParens(p *Parser) (*SupportsCondition, error) {
	p.SkipWhitespace()
	pos := p.Position()
	tok, err := p.Next()
	if err != nil {
		return nil, err
	}
	switch {
	case tok.Type == TFunction && strings.EqualFold(tok.Value, "selector"):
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
				return &SupportsCondition{Kind: scDecl, ID: propertyIDFromName(name), Raw: p.SliceFrom(start)}, nil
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
