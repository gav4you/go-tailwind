// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's property layer
// (src/properties/mod.rs: PropertyId, Property::parse, Property::to_css)
// and declaration blocks (src/declaration.rs). The property table is data
// (data/properties.json).

package lightningcss

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed data/properties.json
var propertiesJSON []byte

// propInfo is one row of define_properties!.
type propInfo struct {
	Name         string   `json:"name"`
	Variant      string   `json:"variant"`
	Type         string   `json:"type"`
	Prefixed     bool     `json:"prefixed"`
	Prefixes     []string `json:"prefixes"`
	Unprefixed   bool     `json:"unprefixed"`
	Shorthand    bool     `json:"shorthand"`
	LogicalGroup string   `json:"logical_group"`
	Category     string   `json:"category"`
	allowed      VendorPrefix
}

var propTable = loadProperties()

func loadProperties() map[string]*propInfo {
	var d struct {
		Properties []*propInfo `json:"properties"`
	}
	if err := json.Unmarshal(propertiesJSON, &d); err != nil {
		panic(err)
	}
	t := map[string]*propInfo{}
	for _, p := range d.Properties {
		if p.Unprefixed {
			p.allowed = PrefixNone
		}
		for _, x := range p.Prefixes {
			p.allowed |= prefixFromName(x)
		}
		if _, dup := t[p.Name]; !dup {
			t[p.Name] = p
		}
	}
	return t
}

// PropertyID identifies a property: a known one (Info set) with a vendor
// prefix set, `all`, or a custom/unknown name.
type PropertyID struct {
	Info   *propInfo
	Prefix VendorPrefix // for known properties that take a prefix; PrefixNone otherwise
	All    bool
	Name   string // custom (--x) or unknown name, as written
}

// propertyIDFromName is PropertyId::from(name).
func propertyIDFromName(name string) PropertyID {
	lower := strings.ToLower(name)
	prefix, rest := PrefixNone, lower
	switch {
	case strings.HasPrefix(lower, "-webkit-"):
		prefix, rest = PrefixWebKit, lower[8:]
	case strings.HasPrefix(lower, "-moz-"):
		prefix, rest = PrefixMoz, lower[5:]
	case strings.HasPrefix(lower, "-o-"):
		prefix, rest = PrefixO, lower[3:]
	case strings.HasPrefix(lower, "-ms-"):
		prefix, rest = PrefixMs, lower[4:]
	}
	if info, ok := propTable[rest]; ok && info.allowed.Contains(prefix) {
		if info.Prefixed {
			return PropertyID{Info: info, Prefix: prefix}
		}
		return PropertyID{Info: info, Prefix: PrefixNone}
	}
	if rest == "all" && prefix == PrefixNone {
		return PropertyID{All: true}
	}
	return PropertyID{Name: name}
}

func (id PropertyID) isCustomDashed() bool {
	return id.Info == nil && !id.All && strings.HasPrefix(id.Name, "--")
}

// Equal compares property ids the way PropertyId's PartialEq does.
func (id PropertyID) Equal(o PropertyID) bool {
	return id.Info == o.Info && id.Prefix == o.Prefix && id.All == o.All && id.Name == o.Name
}

// name is PropertyId::name: the unprefixed canonical name.
func (id PropertyID) name() string {
	switch {
	case id.Info != nil:
		return id.Info.Name
	case id.All:
		return "all"
	}
	return id.Name
}

// Value is a typed property value.
type Value interface {
	ToCSS(p *Printer)
}

// Property is one declaration's property and value.
type Property struct {
	ID       PropertyID
	Value    Value     // typed value, when the value parsed as the property's type
	Tokens   TokenList // unparsed and custom values
	Unparsed bool      // known property whose value is a token list
}

// Custom reports a custom (--x) or unknown property.
func (pr *Property) Custom() bool { return pr.ID.Info == nil && !pr.ID.All }

// parseProperty is Property::parse.
func parseProperty(id PropertyID, p *Parser) (Property, error) {
	if id.Info != nil {
		state := p.State()
		if parse := typedParsers[id.Info.Name]; parse != nil {
			if v, err := parse(p, id); err == nil && p.IsExhausted() {
				return Property{ID: id, Value: v}, nil
			}
		}
		p.Reset(state)
	}
	if id.All {
		kw, err := p.ExpectIdent()
		if err != nil {
			return Property{}, err
		}
		switch strings.ToLower(kw) {
		case "initial", "inherit", "unset", "revert", "revert-layer":
		default:
			return Property{}, errInvalidValue
		}
		return Property{ID: id, Tokens: TokenList{{Kind: tovToken, Tok: Token{Type: TIdent, Value: strings.ToLower(kw)}}}}, nil
	}
	t, err := ParseUntilBefore(p, DelimBang|DelimSemicolon, ParseTokenList)
	if err != nil {
		return Property{}, err
	}
	return Property{ID: id, Tokens: t, Unparsed: id.Info != nil}, nil
}

// typedParsers holds the value parsers of the properties ported so far.
var typedParsers = map[string]func(p *Parser, id PropertyID) (Value, error){} // filled by init()s

// WriteProperty is Property::to_css.
func (p *Printer) WriteProperty(pr *Property, important bool) {
	if pr.Custom() {
		if strings.HasPrefix(pr.ID.Name, "--") {
			p.WriteDashedIdent(pr.ID.Name)
		} else {
			p.WriteIdent(pr.ID.Name)
		}
		p.WriteByte(':')
		if !pr.Tokens.startsWithWhitespace() {
			p.Whitespace()
		}
		p.WriteTokenList(pr.Tokens, true)
		if important {
			p.Whitespace()
			p.WriteString("!important")
		}
		return
	}
	prefix := pr.ID.Prefix
	if prefix == 0 {
		prefix = PrefixNone
	}
	first := true
	prefix.each(func(vp VendorPrefix) {
		if !first {
			p.WriteByte(';')
			p.Newline()
		}
		first = false
		p.WriteString(vp.String())
		p.WriteString(pr.ID.name())
		p.Delim(':', false)
		p.writeValue(pr)
		if important {
			p.Whitespace()
			p.WriteString("!important")
		}
	})
}

func (p *Printer) writeValue(pr *Property) {
	if pr.Value != nil {
		pr.Value.ToCSS(p)
		return
	}
	p.WriteTokenList(pr.Tokens, false)
}

// DeclarationBlock is lightningcss's DeclarationBlock.
type DeclarationBlock struct {
	Important []Property
	Normal    []Property
}

func (d *DeclarationBlock) Len() int { return len(d.Important) + len(d.Normal) }

func (d *DeclarationBlock) IsEmpty() bool { return d.Len() == 0 }

// parseDeclaration is declaration.rs parse_declaration (after the colon).
func parseDeclaration(name string, p *Parser, d *DeclarationBlock) error {
	id := propertyIDFromName(name)
	delims := DelimBang
	if !id.isCustomDashed() {
		delims |= DelimCurlyBracketBlock
	}
	prop, err := ParseUntilBefore(p, delims, func(p *Parser) (Property, error) { return parseProperty(id, p) })
	if err != nil {
		return err
	}
	important := p.Try(func(p *Parser) error {
		if err := p.ExpectDelim('!'); err != nil {
			return err
		}
		return p.ExpectIdentMatching("important")
	}) == nil
	if err := p.ExpectExhausted(); err != nil {
		return err
	}
	if important {
		d.Important = append(d.Important, prop)
	} else {
		d.Normal = append(d.Normal, prop)
	}
	return nil
}

// writeDeclarations is DeclarationBlock::to_css_declarations.
func (p *Printer) writeDeclarations(d *DeclarationBlock, hasNestedRules bool) {
	i, n := 0, d.Len()
	write := func(list []Property, important bool) {
		for k := range list {
			if i > 0 {
				p.Newline()
			}
			p.WriteProperty(&list[k], important)
			if i != n-1 || !p.Minify || hasNestedRules {
				p.WriteByte(';')
			}
			i++
		}
	}
	write(d.Normal, false)
	write(d.Important, true)
}

// writeDeclarationBlock is DeclarationBlock::to_css_block.
func (p *Printer) writeDeclarationBlock(d *DeclarationBlock) {
	p.Whitespace()
	p.WriteByte('{')
	p.Indent()
	p.Newline()
	p.writeDeclarations(d, false)
	p.Dedent()
	p.Newline()
	p.WriteByte('}')
}

// upstreamUnparsed reports whether upstream would hold this declaration as
// Property::Unparsed. For a property whose value type is ported that is
// pr.Unparsed. For one not yet ported every value is a token list here, so
// guess: upstream's typed parse fails on var()/env() and on CSS-wide
// keywords, and succeeds otherwise.
func (pr *Property) upstreamUnparsed() bool {
	if !pr.Unparsed || pr.ID.Info == nil {
		return false
	}
	if typedParsers[pr.ID.Info.Name] != nil {
		return true
	}
	var hasSub func(t TokenList) bool
	hasSub = func(t TokenList) bool {
		for _, v := range t {
			if v.Kind == tovVar || v.Kind == tovEnv {
				return true
			}
			if v.Args != nil && hasSub(*v.Args) {
				return true
			}
		}
		return false
	}
	if hasSub(pr.Tokens) {
		return true
	}
	var toks []TokenOrValue
	for _, v := range pr.Tokens {
		if !v.isWhitespace() {
			toks = append(toks, v)
		}
	}
	if len(toks) == 1 && toks[0].Kind == tovToken && toks[0].Tok.Type == TIdent {
		switch strings.ToLower(toks[0].Tok.Value) {
		case "initial", "inherit", "unset", "revert", "revert-layer", "default":
			return true
		}
	}
	return false
}
