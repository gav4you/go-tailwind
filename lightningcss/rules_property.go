// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/rules/property.rs (the
// @property rule) and src/values/syntax.rs (its syntax strings).

package lightningcss

import "strings"

// PropertyRule is @property.
type PropertyRule struct {
	Name     string
	Syntax   syntaxString
	Inherits bool
	Initial  Value // nil without an initial-value
}

func (*PropertyRule) isRule() {}

// syntaxString is SyntaxString: the components of a syntax, any of which a
// value may match. It is empty for "*", which every value matches.
type syntaxString []syntaxComponent

// syntaxComponent is SyntaxComponent.
type syntaxComponent struct {
	Type       string // of syntaxTypes, or literal
	Literal    string // the identifier that the value must be
	Multiplier byte   // +, a list with spaces; #, a list with commas; or 0
}

func typedValue(t vt) func(*Parser) (Value, error) {
	return func(p *Parser) (Value, error) {
		n, err := parseNum(p, t)
		return newNumVal(n), err
	}
}

// syntaxTypes parses a value of each type that a syntax can name.
var syntaxTypes = map[string]func(*Parser) (Value, error){
	"length":            typedValue(vtLength),
	"number":            typedValue(vtNumber),
	"percentage":        typedValue(vtPercentage),
	"length-percentage": typedValue(vtLengthPct),
	"angle":             func(p *Parser) (Value, error) { return parseAngle(p, false) },
	"time":              func(p *Parser) (Value, error) { return parseTime(p) },
	"integer":           func(p *Parser) (Value, error) { return parseInteger(p) },
	"resolution":        func(p *Parser) (Value, error) { return parseResolution(p) },
	"string": func(p *Parser) (Value, error) {
		s, err := p.ExpectString()
		return stringVal(s), err
	},
	"url": func(p *Parser) (Value, error) {
		u, err := p.ExpectURL()
		return urlOrNone{URL: u}, err
	},
	"color": func(p *Parser) (Value, error) {
		c, err := ParseColor(p)
		return colorVal{c}, err
	},
	"image":              func(p *Parser) (Value, error) { return parseImage(p) },
	"transform-function": func(p *Parser) (Value, error) { return parseTransformFn(p) },
	"transform-list":     func(p *Parser) (Value, error) { return parseTransformList(p) },
	"custom-ident": func(p *Parser) (Value, error) {
		id, err := parseCustomIdentStr(p)
		return identVal(id), err
	},
}

// parseSyntaxString is SyntaxString::parse_string.
func parseSyntaxString(s string) (syntaxString, error) {
	const space = " \t"
	if s = strings.Trim(s, space); s == "*" {
		return nil, nil
	}
	var l syntaxString
	for {
		s = strings.TrimLeft(s, space)
		var c syntaxComponent
		if strings.HasPrefix(s, "<") {
			name, rest, ok := strings.Cut(s[1:], ">")
			c.Type, s = strings.ToLower(name), rest
			if _, known := syntaxTypes[c.Type]; !ok || !known {
				return nil, errInvalidValue
			}
		} else {
			// A literal: an identifier that does not start with a hyphen.
			n := 0
			for n < len(s) && (isNameStartByte(s[n]) || n > 0 && isNameByte(s[n])) {
				n++
			}
			if n == 0 {
				return nil, errInvalidValue
			}
			c.Literal, s = s[:n], s[n:]
		}
		// A transform-list is a list already.
		if c.Type != "transform-list" && s != "" && (s[0] == '+' || s[0] == '#') {
			c.Multiplier, s = s[0], s[1:]
		}
		l = append(l, c)
		if s = strings.TrimLeft(s, space); s == "" {
			return l, nil
		}
		if s[0] != '|' {
			return nil, errInvalidValue
		}
		s = s[1:]
	}
}

func isNameStartByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_' || b >= 0x80
}

func (l syntaxString) ToCSS(p *Printer) {
	p.WriteByte('"')
	if len(l) == 0 {
		p.WriteByte('*')
	}
	for i, c := range l {
		if i > 0 {
			p.Delim('|', true)
		}
		if c.Type != "" {
			p.WriteString("<" + c.Type + ">")
		}
		p.WriteString(c.Literal)
		if c.Multiplier != 0 {
			p.WriteByte(c.Multiplier)
		}
	}
	p.WriteByte('"')
}

// repeatedVal is ParsedComponent::Repeated: a list that a multiplier made.
type repeatedVal struct {
	Values     []Value
	Multiplier byte
}

func (v repeatedVal) ToCSS(p *Printer) {
	for i, x := range v.Values {
		if i > 0 {
			if v.Multiplier == '#' {
				p.Delim(',', false)
			} else {
				p.WriteByte(' ')
			}
		}
		x.ToCSS(p)
	}
}

// tokensVal is ParsedComponent::TokenList.
type tokensVal TokenList

func (v tokensVal) ToCSS(p *Printer) { p.WriteTokenList(TokenList(v), false) }

func (c syntaxComponent) parseValue(p *Parser) (Value, error) {
	if c.Type != "" {
		return syntaxTypes[c.Type](p)
	}
	id, err := p.ExpectIdent()
	if err == nil && id != c.Literal {
		err = errInvalidValue
	}
	return identVal(id), err
}

// parseValue is SyntaxString::parse_value: the first component that the value
// matches decides. Upstream leaves what follows a single value unread, and
// does not notice.
func (l syntaxString) parseValue(p *Parser) (Value, error) {
	if len(l) == 0 {
		t, err := ParseTokenList(p)
		return tokensVal(t), err
	}
	for _, c := range l {
		if v, err := TryParse(p, c.parseValues); err == nil {
			return v, nil
		}
	}
	return nil, errInvalidValue
}

func (c syntaxComponent) parseValues(p *Parser) (Value, error) {
	if c.Multiplier == 0 {
		return c.parseValue(p)
	}
	list := repeatedVal{Multiplier: c.Multiplier}
	for {
		v, err := c.parseValue(p)
		if err != nil {
			return nil, err
		}
		list.Values = append(list.Values, v)
		if p.IsExhausted() {
			return list, nil
		}
		if c.Multiplier == '#' {
			if err := p.ExpectComma(); err != nil {
				return nil, err
			}
		}
	}
}

// parsePropertyRule is PropertyRule::parse. The rule needs all of its
// descriptors, and any that does not parse drops it.
func parsePropertyRule(p *Parser, name string) (Rule, error) {
	r := &PropertyRule{Name: name}
	hasSyntax, hasInherits := false, false
	var initial *string
	err := parseRuleBody(p, func(name string, p *Parser) error {
		switch strings.ToLower(name) {
		case "syntax":
			s, err := p.ExpectString()
			if err != nil {
				return err
			}
			hasSyntax = true
			r.Syntax, err = parseSyntaxString(s)
			return err
		case "inherits":
			kw, err := expectOneOf(p, "true", "false")
			hasInherits, r.Inherits = true, kw == "true"
			return err
		case "initial-value":
			// Its syntax may come after it, so it is parsed at the end.
			start := p.Position()
			for {
				if _, err := p.Next(); err != nil {
					break
				}
			}
			s := p.SliceFrom(start)
			initial = &s
			return nil
		}
		return errInvalidValue
	}, nil)
	if err != nil {
		return nil, err
	}
	if !hasSyntax || !hasInherits || initial == nil && len(r.Syntax) > 0 {
		return nil, errInvalidValue
	}
	if initial == nil {
		return r, nil
	}
	v := NewParser(*initial)
	if len(r.Syntax) == 0 && v.IsExhausted() {
		r.Initial = tokensVal(nil)
		return r, nil
	}
	r.Initial, err = r.Syntax.parseValue(v)
	return r, err
}

func (p *Printer) writePropertyRule(r *PropertyRule) {
	p.WriteString("@property ")
	p.WriteDashedIdent(r.Name)
	p.Whitespace()
	p.WriteByte('{')
	p.Indent()
	p.Newline()
	p.WriteString("syntax:")
	p.Whitespace()
	r.Syntax.ToCSS(p)
	p.WriteByte(';')
	p.Newline()
	p.WriteString("inherits:")
	p.Whitespace()
	if r.Inherits {
		p.WriteString("true")
	} else {
		p.WriteString("false")
	}
	if r.Initial != nil {
		p.WriteByte(';')
		p.Newline()
		p.WriteString("initial-value:")
		p.Whitespace()
		r.Initial.ToCSS(p)
		if !p.Minify {
			p.WriteByte(';')
		}
	}
	p.Dedent()
	p.Newline()
	p.WriteByte('}')
}
