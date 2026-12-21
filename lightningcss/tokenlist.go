// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's TokenList (src/properties/
// custom.rs): the value of custom properties and of properties whose value
// did not parse as their type ("unparsed").

package lightningcss

import "strings"

type tovKind uint8

const (
	tovToken tovKind = iota
	tovColor
	tovUnresolvedRGB
	tovUnresolvedHSL
	tovURL
	tovVar
	tovEnv
	tovFunction
	tovLength
	tovAngle
	tovTime
	tovResolution
	tovDashedIdent
)

// TokenOrValue is one element of a TokenList.
type TokenOrValue struct {
	Kind    tovKind
	Tok     Token
	Color   CssColor
	Num     float32 // dimension value
	Unit    string  // canonical unit
	C       [3]float32
	Name    string     // url, var name, function name, env name, dashed ident
	Args    *TokenList // function arguments, unresolved colour alpha, var/env fallback
	HasArgs bool       // var/env has a fallback
	Indices []int32    // env indices
}

// TokenList is a parsed list of tokens and values.
type TokenList []TokenOrValue

func (t TokenList) startsWithWhitespace() bool {
	return len(t) > 0 && t[0].Kind == tovToken && t[0].Tok.Type == TWhiteSpace
}

func (v *TokenOrValue) isWhitespace() bool { return v.Kind == tovToken && v.Tok.Type == TWhiteSpace }

// ParseTokenList is TokenList::parse.
func ParseTokenList(p *Parser) (TokenList, error) {
	var tokens TokenList
	if err := parseTokenListInto(p, &tokens, 0); err != nil {
		return nil, err
	}
	if len(tokens) >= 2 {
		s := tokens
		if s[0].isWhitespace() {
			s = s[1:]
		}
		if s[len(s)-1].isWhitespace() {
			s = s[:len(s)-1]
		}
		return s, nil
	}
	return tokens, nil
}

func parseTokenListInto(p *Parser, tokens *TokenList, depth int) error {
	if depth > 500 {
		return errCustom("maximum nesting depth")
	}
	for {
		state := p.State()
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return nil
		}
		switch tok.Type {
		case TFunction:
			f := tok.Value
			lf := strings.ToLower(f)
			if isColorFunction(lf) {
				after := p.State()
				p.Reset(state)
				if c, err := ParseColor(p); err == nil {
					*tokens = append(*tokens, TokenOrValue{Kind: tovColor, Color: c})
					continue
				}
				p.Reset(after)
			}
			if v, err := TryParse(p, func(p *Parser) (TokenOrValue, error) { return parseUnresolvedColor(p, lf) }); err == nil {
				*tokens = append(*tokens, v)
				continue
			}
			switch {
			case f == "url":
				p.Reset(state)
				u, err := p.ExpectURL()
				if err != nil {
					return err
				}
				*tokens = append(*tokens, TokenOrValue{Kind: tovURL, Name: u})
			case f == "var":
				v, err := ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) { return parseVariable(p, depth+1) })
				if err != nil {
					return err
				}
				*tokens = append(*tokens, v)
			case f == "env":
				v, err := ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) { return parseEnv(p, depth+1) })
				if err != nil {
					return err
				}
				*tokens = append(*tokens, v)
			default:
				args, err := ParseNestedBlock(p, func(p *Parser) (TokenList, error) {
					var t TokenList
					err := parseTokenListInto(p, &t, depth+1)
					return trimWS(t), err
				})
				if err != nil {
					return err
				}
				*tokens = append(*tokens, TokenOrValue{Kind: tovFunction, Name: f, Args: &args})
			}
		case THash, TIDHash:
			if c, ok := parseHashColor(tok.Value); ok {
				*tokens = append(*tokens, TokenOrValue{Kind: tovColor, Color: c})
			} else {
				*tokens = append(*tokens, TokenOrValue{Kind: tovToken, Tok: Token{Type: THash, Value: tok.Value}})
			}
		case TUnquotedURL:
			*tokens = append(*tokens, TokenOrValue{Kind: tovURL, Name: tok.Value})
		case TIdent:
			if strings.HasPrefix(tok.Value, "--") {
				*tokens = append(*tokens, TokenOrValue{Kind: tovDashedIdent, Name: tok.Value})
			} else {
				*tokens = append(*tokens, TokenOrValue{Kind: tovToken, Tok: tok})
			}
		case TParenthesisBlock, TSquareBracketBlock, TCurlyBracketBlock:
			*tokens = append(*tokens, TokenOrValue{Kind: tovToken, Tok: tok})
			closing := Token{Type: TCloseParenthesis}
			if tok.Type == TSquareBracketBlock {
				closing.Type = TCloseSquareBracket
			} else if tok.Type == TCurlyBracketBlock {
				closing.Type = TCloseCurlyBracket
			}
			if _, err := ParseNestedBlock(p, func(p *Parser) (struct{}, error) {
				return struct{}{}, parseTokenListInto(p, tokens, depth+1)
			}); err != nil {
				return err
			}
			*tokens = append(*tokens, TokenOrValue{Kind: tovToken, Tok: closing})
		case TDimension:
			kind, unit := classifyDimension(tok.Unit)
			switch kind {
			case dimLength:
				*tokens = append(*tokens, TokenOrValue{Kind: tovLength, Num: tok.Num, Unit: unit})
			case dimAngle:
				*tokens = append(*tokens, TokenOrValue{Kind: tovAngle, Num: tok.Num, Unit: unit})
			case dimTime:
				*tokens = append(*tokens, TokenOrValue{Kind: tovTime, Num: tok.Num, Unit: unit})
			case dimResolution:
				*tokens = append(*tokens, TokenOrValue{Kind: tovResolution, Num: tok.Num, Unit: unit})
			default:
				*tokens = append(*tokens, TokenOrValue{Kind: tovToken, Tok: tok})
			}
		default:
			if tok.isParseError() {
				return errUnexpected(tok)
			}
			*tokens = append(*tokens, TokenOrValue{Kind: tovToken, Tok: tok})
		}
	}
}

// trimWS mirrors TokenList::parse's trimming for nested function arguments.
func trimWS(t TokenList) TokenList {
	if len(t) >= 2 {
		if t[0].isWhitespace() {
			t = t[1:]
		}
		if t[len(t)-1].isWhitespace() {
			t = t[:len(t)-1]
		}
	}
	return t
}

func isColorFunction(f string) bool {
	switch f {
	case "rgb", "rgba", "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch", "color", "color-mix", "light-dark", "alpha":
		return true
	}
	return false
}

func parseUnresolvedColor(p *Parser, f string) (TokenOrValue, error) {
	switch f {
	case "rgb":
		return ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) {
			r, g, b, legacy, err := parseRGBComponents(p)
			if err != nil {
				return TokenOrValue{}, err
			}
			if legacy {
				return TokenOrValue{}, errInvalidValue
			}
			if err := p.ExpectDelim('/'); err != nil {
				return TokenOrValue{}, err
			}
			alpha, err := ParseTokenList(p)
			if err != nil {
				return TokenOrValue{}, err
			}
			return TokenOrValue{Kind: tovUnresolvedRGB, C: [3]float32{r, g, b}, Args: &alpha}, nil
		})
	case "hsl":
		return ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) {
			h, s, l, legacy, err := parseHSLComponents(p, false)
			if err != nil {
				return TokenOrValue{}, err
			}
			if legacy {
				return TokenOrValue{}, errInvalidValue
			}
			if err := p.ExpectDelim('/'); err != nil {
				return TokenOrValue{}, err
			}
			alpha, err := ParseTokenList(p)
			if err != nil {
				return TokenOrValue{}, err
			}
			return TokenOrValue{Kind: tovUnresolvedHSL, C: [3]float32{h, s, l}, Args: &alpha}, nil
		})
	}
	return TokenOrValue{}, errInvalidValue
}

func parseVariable(p *Parser, depth int) (TokenOrValue, error) {
	name, err := p.ExpectIdent()
	if err != nil {
		return TokenOrValue{}, err
	}
	if !strings.HasPrefix(name, "--") {
		return TokenOrValue{}, errInvalidValue
	}
	v := TokenOrValue{Kind: tovVar, Name: name}
	if p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil {
		fb, err := ParseTokenList(p)
		if err != nil {
			return TokenOrValue{}, err
		}
		v.Args, v.HasArgs = &fb, true
	}
	return v, nil
}

func parseEnv(p *Parser, depth int) (TokenOrValue, error) {
	name, err := p.ExpectIdent()
	if err != nil {
		return TokenOrValue{}, err
	}
	v := TokenOrValue{Kind: tovEnv, Name: name}
	for {
		i, err := TryParse(p, func(p *Parser) (int32, error) { return p.ExpectInteger() })
		if err != nil {
			break
		}
		v.Indices = append(v.Indices, i)
	}
	if p.Try(func(p *Parser) error { return p.ExpectComma() }) == nil {
		fb, err := ParseTokenList(p)
		if err != nil {
			return TokenOrValue{}, err
		}
		v.Args, v.HasArgs = &fb, true
	}
	return v, nil
}

// WriteTokenList is TokenList::to_css.
func (p *Printer) WriteTokenList(t TokenList, isCustom bool) {
	for i := range t {
		v := &t[i]
		switch v.Kind {
		case tovColor:
			p.WriteColor(v.Color)
		case tovUnresolvedRGB:
			if p.Targets.ShouldCompile("SpaceSeparatedColorNotation", FeatSpaceSeparatedColorNotation) {
				p.WriteString("rgba(")
				p.WriteNumber(v.C[0])
				p.Delim(',', false)
				p.WriteNumber(v.C[1])
				p.Delim(',', false)
				p.WriteNumber(v.C[2])
				p.Delim(',', false)
				p.WriteTokenList(*v.Args, isCustom)
				p.WriteByte(')')
				continue
			}
			p.WriteString("rgb(")
			p.WriteNumber(v.C[0])
			p.WriteByte(' ')
			p.WriteNumber(v.C[1])
			p.WriteByte(' ')
			p.WriteNumber(v.C[2])
			p.Delim('/', true)
			p.WriteTokenList(*v.Args, isCustom)
			p.WriteByte(')')
		case tovUnresolvedHSL:
			if p.Targets.ShouldCompile("SpaceSeparatedColorNotation", FeatSpaceSeparatedColorNotation) {
				p.WriteString("hsla(")
				p.WriteNumber(v.C[0])
				p.Delim(',', false)
				p.WritePercentage(v.C[1] / 100)
				p.Delim(',', false)
				p.WritePercentage(v.C[2] / 100)
				p.Delim(',', false)
				p.WriteTokenList(*v.Args, isCustom)
				p.WriteByte(')')
				continue
			}
			p.WriteString("hsl(")
			p.WriteNumber(v.C[0])
			p.WriteByte(' ')
			p.WritePercentage(v.C[1] / 100)
			p.WriteByte(' ')
			p.WritePercentage(v.C[2] / 100)
			p.Delim('/', true)
			p.WriteTokenList(*v.Args, isCustom)
			p.WriteByte(')')
		case tovURL:
			p.WriteURL(v.Name)
		case tovVar:
			p.WriteString("var(")
			p.WriteDashedIdent(v.Name)
			if v.HasArgs {
				p.WriteByte(',')
				if !v.Args.startsWithWhitespace() {
					p.Whitespace()
				}
				p.WriteTokenList(*v.Args, isCustom)
			}
			p.WriteByte(')')
		case tovEnv:
			p.WriteString("env(")
			if strings.HasPrefix(v.Name, "--") {
				p.WriteDashedIdent(v.Name)
			} else {
				p.WriteIdent(v.Name)
			}
			for _, i := range v.Indices {
				p.WriteByte(' ')
				p.WriteInteger(i)
			}
			if v.HasArgs {
				p.WriteByte(',')
				if !v.Args.startsWithWhitespace() {
					p.Whitespace()
				}
				p.WriteTokenList(*v.Args, isCustom)
			}
			p.WriteByte(')')
		case tovFunction:
			p.WriteIdent(v.Name)
			p.WriteByte('(')
			p.WriteTokenList(*v.Args, isCustom)
			p.WriteByte(')')
		case tovLength:
			p.WriteDimension(v.Num, v.Unit)
		case tovAngle:
			p.WriteAngle(v.Num, v.Unit)
		case tovTime:
			p.WriteTime(v.Num, v.Unit)
		case tovResolution:
			p.WriteResolution(v.Num, v.Unit)
		case tovDashedIdent:
			p.WriteDashedIdent(v.Name)
		case tovToken:
			t := v.Tok
			switch t.Type {
			case TDimension:
				p.WriteDimension(t.Num, t.Unit)
			case TNumber:
				p.WriteNumber(t.Num)
			case TWhiteSpace:
				if p.Minify {
					p.WriteByte(' ')
				} else {
					p.WriteString(t.Value)
				}
			case TComment:
				if !p.Minify {
					writeToken(&p.Builder, t)
				}
			default:
				writeToken(&p.Builder, t)
			}
		}
	}
}

// WriteURL is Url::to_css.
func (p *Printer) WriteURL(u string) {
	if p.Minify {
		var buf strings.Builder
		writeToken(&buf, Token{Type: TUnquotedURL, Value: u})
		if buf.Len() > len(u)+7 {
			var s strings.Builder
			serializeString(&s, u)
			if s.Len()+5 < buf.Len() {
				p.WriteString("url(")
				p.WriteString(s.String())
				p.WriteByte(')')
				return
			}
		}
		p.WriteString(buf.String())
		return
	}
	p.WriteString("url(")
	serializeString(&p.Builder, u)
	p.WriteByte(')')
}
