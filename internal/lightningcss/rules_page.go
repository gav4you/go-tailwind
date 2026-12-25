// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/rules/page.rs: @page with
// its selectors and margin rules. Upstream does not minify its
// declarations.

package lightningcss

// PageRule is @page.
type PageRule struct {
	loc
	Selectors []pageSelector
	Decls     DeclarationBlock
	Margins   []pageMarginRule
}

func (*PageRule) isRule() {}

type pageSelector struct {
	Name    string
	Pseudos []string
}

type pageMarginRule struct {
	loc
	Box   string
	Decls DeclarationBlock
}

var pagePseudos = map[string]bool{"left": true, "right": true, "first": true, "last": true, "blank": true}

var pageMarginBoxes = map[string]bool{"top-left-corner": true, "top-left": true, "top-center": true,
	"top-right": true, "top-right-corner": true, "left-top": true, "left-middle": true, "left-bottom": true,
	"right-top": true, "right-middle": true, "right-bottom": true, "bottom-left-corner": true,
	"bottom-left": true, "bottom-center": true, "bottom-right": true, "bottom-right-corner": true}

// parsePageSelector is PageSelector::parse: an optional name, then
// pseudo-classes with no whitespace before their colons.
func parsePageSelector(p *Parser) (pageSelector, error) {
	var s pageSelector
	if n, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectIdent() }); err == nil {
		s.Name = n
	}
	for {
		st := p.State()
		t, err := p.NextIncludingWhitespace()
		if err != nil || t.Type != TColon {
			p.Reset(st)
			break
		}
		id, err := p.ExpectIdent()
		if err != nil {
			return s, err
		}
		l := toLower(id)
		if !pagePseudos[l] {
			return s, errInvalidValue
		}
		s.Pseudos = append(s.Pseudos, l)
	}
	if s.Name == "" && len(s.Pseudos) == 0 {
		return s, errInvalidValue
	}
	return s, nil
}

func parsePagePrelude(p *Parser) []pageSelector {
	p.SkipWhitespace()
	sels, err := TryParse(p, func(p *Parser) ([]pageSelector, error) { return ParseCommaSeparated(p, parsePageSelector) })
	if err != nil {
		return nil
	}
	return sels
}

// parsePageBody is PageRuleParser: declarations, and margin at-rules whose
// body is a declaration block.
func parsePageBody(p *Parser, r *PageRule) {
	parseRuleBody(p, func(name string, p *Parser) error {
		return parseDeclaration(name, p, &r.Decls)
	}, func(name string, at loc, p *Parser) (atRulePrelude, error) {
		box := keywordIn(name)
		if !pageMarginBoxes[box] {
			return atRulePrelude{}, errInvalidValue
		}
		return atRulePrelude{block: func(p *Parser) (Rule, error) {
			decls, _ := parseDeclarationBlock(p)
			r.Margins = append(r.Margins, pageMarginRule{loc: at, Box: box, Decls: decls})
			return nil, nil
		}}, nil
	})
}

func (p *Printer) writePage(r *PageRule) {
	p.WriteString("@page")
	if len(r.Selectors) > 0 {
		// A space is only needed when the first selector has a name.
		if !p.Minify || r.Selectors[0].Name != "" {
			p.WriteByte(' ')
		}
		for i, s := range r.Selectors {
			if i > 0 {
				p.Delim(',', false)
			}
			p.WriteString(s.Name)
			for _, ps := range s.Pseudos {
				p.WriteByte(':')
				p.WriteString(ps)
			}
		}
	}
	p.Whitespace()
	p.WriteByte('{')
	p.Indent()
	i, n := 0, r.Decls.Len()+len(r.Margins)
	write := func(list []Property, important bool) {
		for k := range list {
			p.Newline()
			p.WriteProperty(&list[k], important)
			if i != n-1 || !p.Minify {
				p.WriteByte(';')
			}
			i++
		}
	}
	write(r.Decls.Normal, false)
	write(r.Decls.Important, true)
	if len(r.Margins) > 0 {
		if !p.Minify && r.Decls.Len() > 0 {
			p.WriteByte('\n')
		}
		p.Newline()
		for k, m := range r.Margins {
			if k > 0 {
				if !p.Minify {
					p.WriteByte('\n')
				}
				p.Newline()
			}
			p.start(m.loc)
			p.WriteByte('@')
			p.WriteString(m.Box)
			p.writeDeclarationBlock(&m.Decls)
		}
	}
	p.Dedent()
	p.Newline()
	p.WriteByte('}')
}
