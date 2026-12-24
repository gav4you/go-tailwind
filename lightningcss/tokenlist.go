// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's TokenList (src/properties/
// custom.rs): the value of custom properties and of properties whose value
// did not parse as their type ("unparsed").

package lightningcss

import (
	"slices"
	"strings"
)

type tovKind uint8

const (
	tovToken tovKind = iota
	tovColor
	tovUnresolvedRGB
	tovUnresolvedHSL
	tovUnresolvedLightDark
	tovURL
	tovVar
	tovEnv
	tovFunction
	tovLength
	tovAngle
	tovTime
	tovResolution
	tovDashedIdent
	tovAnimationName // a string that names an animation
)

// TokenOrValue is one element of a TokenList.
type TokenOrValue struct {
	Kind    tovKind
	Num     float32    // dimension value
	C       [3]float32 // unresolved colour
	Unit    string     // canonical unit
	Name    string     // url, var name, function name, env name, dashed ident, animation name
	Tok     Token
	Color   *CssColor
	Args    *TokenList // function arguments, unresolved colour alpha, var/env fallback (nil if there is none), light side
	Dark    *TokenList // dark side of an unresolved light-dark()
	Indices []int32    // env indices
}

// TokenList is a parsed list of tokens and values.
type TokenList []TokenOrValue

func (t TokenList) startsWithWhitespace() bool {
	return len(t) > 0 && t[0].Kind == tovToken && t[0].Tok.Type == TWhiteSpace
}

func (v *TokenOrValue) isWhitespace() bool { return v.Kind == tovToken && v.Tok.Type == TWhiteSpace }

// ParseTokenList is TokenList::parse.
func ParseTokenList(p *Parser) (TokenList, error) { return parseTokenList(p, 0) }

func parseTokenList(p *Parser, depth int) (TokenList, error) {
	// The lists that are being read are one after the other in p.t.lists, an
	// inner one behind what the outer one has so far. So there is one copy of a
	// list, of the right size, and not one each time that it grows.
	lists := &p.t.lists
	start := len(*lists)
	err := parseTokenListInto(p, lists, depth)
	t := (*lists)[start:]
	*lists = (*lists)[:start]
	if err != nil {
		return nil, err
	}
	if len(t) >= 2 {
		if t[0].isWhitespace() {
			t = t[1:]
		}
		if t[len(t)-1].isWhitespace() {
			t = t[:len(t)-1]
		}
	}
	return slices.Clone(t), nil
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
			lf := toLower(f)
			if isColorFunction(lf) {
				after := p.State()
				p.Reset(state)
				if c, err := ParseColor(p); err == nil {
					*tokens = append(*tokens, TokenOrValue{Kind: tovColor, Color: &c})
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
				args, err := ParseNestedBlock(p, func(p *Parser) (TokenList, error) { return parseTokenList(p, depth+1) })
				if err != nil {
					return err
				}
				*tokens = append(*tokens, TokenOrValue{Kind: tovFunction, Name: f, Args: &args})
			}
		case THash, TIDHash:
			if c, ok := parseHashColor(tok.Value); ok {
				*tokens = append(*tokens, TokenOrValue{Kind: tovColor, Color: &c})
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

// isColorFunction reports whether f, in lower case, names a colour function.
func isColorFunction(f string) bool {
	_, ok := colorFunctions[f]
	return ok
}

// parseUnresolvedColor is UnresolvedColor::parse: an rgb() or hsl() whose
// alpha is not known before the page runs (a var(), say), or a light-dark()
// with such a side.
func parseUnresolvedColor(p *Parser, f string) (TokenOrValue, error) {
	switch f {
	case "rgb":
		return parseUnresolvedAlpha(p, spaceRGB, tovUnresolvedRGB, (*componentParser).rgbComponents)
	case "hsl":
		return parseUnresolvedAlpha(p, spaceHSL, tovUnresolvedHSL, func(cp *componentParser, p *Parser) ([3]float32, bool, error) {
			return cp.hueComponents(p, false)
		})
	case "light-dark":
		return ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) {
			light, err := ParseUntilBefore(p, DelimComma, ParseTokenList)
			if err != nil {
				return TokenOrValue{}, err
			}
			if err := p.ExpectComma(); err != nil {
				return TokenOrValue{}, err
			}
			dark, err := ParseTokenList(p)
			return TokenOrValue{Kind: tovUnresolvedLightDark, Args: &light, Dark: &dark}, err
		})
	}
	return TokenOrValue{}, errInvalidValue
}

// parseUnresolvedAlpha reads the arguments of rgb() or hsl(): the components,
// which must be known, and the alpha as tokens.
func parseUnresolvedAlpha(p *Parser, space colorSpace, kind tovKind, components func(*componentParser, *Parser) ([3]float32, bool, error)) (TokenOrValue, error) {
	lightDark := func(light, dark TokenOrValue) TokenOrValue {
		return TokenOrValue{Kind: tovUnresolvedLightDark, Args: &TokenList{light}, Dark: &TokenList{dark}}
	}
	return ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) {
		return parseRelativeColor(p, &componentParser{}, space, lightDark, func(p *Parser, cp *componentParser) (TokenOrValue, error) {
			c, legacy, err := components(cp, p)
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
			return TokenOrValue{Kind: kind, C: c, Args: &alpha}, err
		})
	})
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
		fb, err := parseTokenList(p, depth)
		if err != nil {
			return TokenOrValue{}, err
		}
		v.Args = &fb
	}
	return v, nil
}

// parseEnv is EnvironmentVariable::parse_nested.
func parseEnv(p *Parser, depth int) (TokenOrValue, error) {
	name, err := parseCustomIdentStr(p)
	if err != nil {
		return TokenOrValue{}, err
	}
	if isEnum("UAEnvironmentVariable", name) {
		name = toLower(name)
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
		fb, err := parseTokenList(p, depth+1)
		if err != nil {
			return TokenOrValue{}, err
		}
		v.Args = &fb
	}
	return v, nil
}

// ---- colour fallbacks ----

// necessaryFallbacks is get_necessary_fallbacks: the syntaxes the targets
// need the colours of the list in. Unlike CssColor's it includes the newest,
// because a custom property cannot be declared twice: see fallbacks.
func (t TokenList) necessaryFallbacks(targets Targets) colorFallback {
	var f colorFallback
	for i := range t {
		switch v := &t[i]; v.Kind {
		case tovColor:
			f |= v.Color.possibleFallbacks(targets)
		case tovFunction, tovVar, tovEnv:
			if v.Args != nil {
				f |= v.Args.necessaryFallbacks(targets)
			}
		}
	}
	return f
}

// fallback is get_fallback: the list with its colours in an older syntax.
func (t TokenList) fallback(kind colorFallback) TokenList {
	r := make(TokenList, len(t))
	for i, v := range t {
		switch v.Kind {
		case tovColor:
			c := v.Color.fallback(kind)
			v.Color = &c
		case tovFunction, tovVar, tovEnv:
			if v.Args != nil {
				args := v.Args.fallback(kind)
				v.Args = &args
			}
		}
		r[i] = v
	}
	return r
}

// conditionalTokens is a value for the browsers that support condition.
type conditionalTokens struct {
	Condition *SupportsCondition
	Tokens    TokenList
}

// fallbacks is get_fallbacks: the list in the oldest syntax the targets
// need, and the newer ones, which go in @supports rules. A browser that
// does not know a colour in a custom property or beside a var() cannot tell
// before it substitutes the value, too late to use an earlier declaration.
func (t TokenList) fallbacks(targets Targets) (lowest TokenList, newer []conditionalTokens) {
	f := t.necessaryFallbacks(targets)
	if f == 0 {
		return t, nil
	}
	low := f.lowest()
	for _, kind := range [...]colorFallback{fallbackP3, fallbackLAB} {
		if f&^low&kind != 0 {
			newer = append(newer, conditionalTokens{kind.supportsCondition(), t.fallback(kind)})
		}
	}
	return t.fallback(low), newer
}

// features is get_features: the compile features the colours of the list use.
func (t TokenList) features() Features {
	var f Features
	for i := range t {
		switch v := &t[i]; v.Kind {
		case tovColor:
			f |= v.Color.features()
		case tovUnresolvedRGB, tovUnresolvedHSL:
			f |= FeatSpaceSeparatedColorNotation
		case tovUnresolvedLightDark:
			f |= FeatSpaceSeparatedColorNotation | FeatLightDark | v.Args.features() | v.Dark.features()
		case tovFunction, tovVar, tovEnv:
			if v.Args != nil {
				f |= v.Args.features()
			}
		}
	}
	return f
}

// WriteTokenList is TokenList::to_css.
func (p *Printer) WriteTokenList(t TokenList, isCustom bool) {
	for i := range t {
		v := &t[i]
		switch v.Kind {
		case tovColor:
			p.WriteColor(*v.Color)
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
		case tovUnresolvedLightDark:
			if p.Targets.ShouldCompile("LightDark", FeatLightDark) {
				p.WriteString("var(--lightningcss-light")
				p.Delim(',', false)
				p.WriteTokenList(*v.Args, isCustom)
				p.WriteByte(')')
				p.Whitespace()
				p.WriteString("var(--lightningcss-dark")
				p.Delim(',', false)
				p.WriteTokenList(*v.Dark, isCustom)
				p.WriteByte(')')
				continue
			}
			p.WriteString("light-dark(")
			p.WriteTokenList(*v.Args, isCustom)
			p.Delim(',', false)
			p.WriteTokenList(*v.Dark, isCustom)
			p.WriteByte(')')
		case tovURL:
			p.WriteURL(v.Name)
		case tovVar:
			p.WriteString("var(")
			p.WriteDashedIdent(v.Name)
			if v.Args != nil {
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
			if v.Args != nil {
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
		case tovAnimationName:
			animName{Kind: "string", S: v.Name}.ToCSS(p)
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
