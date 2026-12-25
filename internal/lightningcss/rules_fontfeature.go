// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/rules/font_feature_values.rs
// (the @font-feature-values rule).

package lightningcss

// FontFeatureValuesRule is @font-feature-values.
type FontFeatureValuesRule struct {
	loc
	Families fontFamilyList
	Rules    []*fontFeatureSubrule // one of a type
}

func (*FontFeatureValuesRule) isRule() {}

// fontFeatureSubrule is FontFeatureSubrule, such as @styleset: the names it
// gives to feature indexes.
type fontFeatureSubrule struct {
	loc
	Type   string
	Values []fontFeatureValue // one of a name
	place  map[string]int     // of a name in Values
}

type fontFeatureValue struct {
	Name    string
	Indexes []int32
}

// subrule returns the sub-rule of a type, which it adds if there is none. That one
// starts at a place.
func (r *FontFeatureValuesRule) subrule(typ string, at loc) *fontFeatureSubrule {
	for _, s := range r.Rules {
		if s.Type == typ {
			return s
		}
	}
	s := &fontFeatureSubrule{loc: at, Type: typ, place: map[string]int{}}
	r.Rules = append(r.Rules, s)
	return s
}

// set gives a name its indexes, in the place of those it has.
func (s *fontFeatureSubrule) set(v fontFeatureValue) {
	if i, ok := s.place[v.Name]; ok {
		s.Values[i] = v
		return
	}
	s.place[v.Name] = len(s.Values)
	s.Values = append(s.Values, v)
}

// merge is FontFeatureValuesRule::merge: a later rule for the same families.
func (r *FontFeatureValuesRule) merge(o *FontFeatureValuesRule) {
	for _, s := range o.Rules {
		for t := r.subrule(s.Type, s.loc); len(s.Values) > 0; s.Values = s.Values[1:] {
			t.set(s.Values[0])
		}
	}
}

// parseFontFeatureValues is FontFeatureValuesRule::parse, over the block.
func parseFontFeatureValues(p *Parser, families []fontFamily) *FontFeatureValuesRule {
	r := &FontFeatureValuesRule{Families: families}
	parseRuleBody(p, nil, func(name string, at loc, p *Parser) (atRulePrelude, error) {
		typ := keywordIn(name)
		switch typ {
		case "stylistic", "historical-forms", "styleset", "character-variant", "swash", "ornaments", "annotation":
		default:
			return atRulePrelude{}, errInvalidValue
		}
		return atRulePrelude{block: func(p *Parser) (Rule, error) {
			s := r.subrule(typ, at)
			parseRuleBody(p, func(name string, p *Parser) error {
				v := fontFeatureValue{Name: name}
				for {
					i, err := p.ExpectInteger()
					if err != nil {
						break
					}
					v.Indexes = append(v.Indexes, i)
				}
				if len(v.Indexes) == 0 {
					return errInvalidValue
				}
				// Whatever follows the integers is ignored, as upstream.
				s.set(v)
				return nil
			}, nil)
			return nil, nil
		}}, nil
	})
	return r
}

func (p *Printer) writeFontFeatureValues(r *FontFeatureValuesRule) {
	p.WriteString("@font-feature-values ")
	r.Families.ToCSS(p)
	p.Whitespace()
	p.WriteByte('{')
	for i, s := range r.Rules {
		if i == 0 {
			p.Newline()
		}
		p.start(s.loc)
		p.WriteByte('@')
		p.WriteString(s.Type)
		p.WriteByte('{')
		p.Indent()
		for j, v := range s.Values {
			p.Newline()
			p.WriteIdent(v.Name)
			p.Delim(':', false)
			for k, n := range v.Indexes {
				if k > 0 {
					p.WriteByte(' ')
				}
				p.WriteInteger(n)
			}
			if j != len(s.Values)-1 || !p.Minify {
				p.WriteByte(';')
			}
		}
		p.Dedent()
		p.Newline()
		p.WriteByte('}')
		p.Newline()
	}
	p.WriteByte('}')
}
