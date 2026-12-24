// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the conditions of lightningcss 1.0.0-alpha.72's media queries
// (src/media_query.rs) and container queries (src/rules/container.rs): and,
// or, not, and the features they test.

package lightningcss

import (
	"slices"
	"strings"
)

// QueryCondition is a MediaCondition, a ContainerCondition, or the StyleQuery
// or ScrollStateQuery in a container condition's style() or scroll-state().
type QueryCondition struct {
	Kind     conditionKind
	Children []*QueryCondition // of condNot, condAnd, condOr; the query in condStyle and condScrollState
	Feature  *queryFeature     // of condFeature
	Property Property          // of condProperty and condDeclaration
	Tokens   TokenList         // of condUnknown
}

type conditionKind uint8

const (
	condFeature conditionKind = iota
	condNot
	condAnd
	condOr
	condStyle       // style(...)
	condScrollState // scroll-state(...)
	condProperty    // a property's name in style()
	condDeclaration // a declaration in style()
	condUnknown     // a condition that does not parse, kept as it is
)

// queryKind is the kind of query that a condition belongs to, a type parameter
// upstream.
type queryKind uint8

const (
	mediaQuery queryKind = iota
	containerQuery
	styleQuery
	scrollStateQuery
)

// parseConditionRecover is parse_with_flags with error recovery: a condition
// that does not parse is kept as it is.
func parseConditionRecover(p *Parser, kind queryKind, allowOr bool) (*QueryCondition, error) {
	c, err := TryParse(p, func(p *Parser) (*QueryCondition, error) { return parseCondition(p, kind, allowOr) })
	if err == nil {
		return c, nil
	}
	tokens, err := ParseTokenList(p)
	return &QueryCondition{Kind: condUnknown, Tokens: tokens}, err
}

// parseCondition is parse_query_condition.
func parseCondition(p *Parser, kind queryKind, allowOr bool) (*QueryCondition, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("not") }) == nil {
		c, err := parseConditionInParens(p, kind)
		if err != nil {
			return nil, err
		}
		return &QueryCondition{Kind: condNot, Children: []*QueryCondition{c}}, nil
	}
	first, err := parseConditionInParens(p, kind)
	if err != nil {
		return nil, err
	}
	var operator string
	if p.Try(func(p *Parser) (err error) { operator, err = parseOperator(p); return err }) != nil {
		return first, nil
	}
	c := &QueryCondition{Kind: condAnd, Children: []*QueryCondition{first}}
	if operator == "or" {
		if !allowOr {
			return nil, errInvalidValue
		}
		c.Kind = condOr
	}
	for {
		next, err := parseConditionInParens(p, kind)
		if err != nil {
			return nil, err
		}
		c.Children = append(c.Children, next)
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching(operator) }) != nil {
			return c, nil
		}
	}
}

// parseOperator reads "and" or "or".
func parseOperator(p *Parser) (string, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return "", err
	}
	switch l := toLower(id); l {
	case "and", "or":
		return l, nil
	}
	return "", errInvalidValue
}

// parseConditionInParens is parse_parens_or_function.
func parseConditionInParens(p *Parser, kind queryKind) (*QueryCondition, error) {
	tok, err := p.Next()
	if err != nil {
		return nil, err
	}
	switch {
	case tok.Type == TParenthesisBlock:
		return parseConditionBlock(p, kind)
	case tok.Type == TFunction && kind == containerQuery:
		c := &QueryCondition{}
		inner := styleQuery
		switch toLower(tok.Value) {
		case "style":
			c.Kind = condStyle
		case "scroll-state":
			c.Kind, inner = condScrollState, scrollStateQuery
		default:
			return nil, errUnexpected(tok)
		}
		query, err := parseConditionBlock(p, inner)
		c.Children = []*QueryCondition{query}
		return c, err
	}
	return nil, errUnexpected(tok)
}

// parseConditionBlock is parse_paren_block: a condition or a single feature.
func parseConditionBlock(p *Parser, kind queryKind) (*QueryCondition, error) {
	return ParseNestedBlock(p, func(p *Parser) (*QueryCondition, error) {
		if c, err := TryParse(p, func(p *Parser) (*QueryCondition, error) { return parseCondition(p, kind, true) }); err == nil {
			return c, nil
		}
		if kind == styleQuery {
			return parseStyleFeature(p)
		}
		f, err := parseFeature(p, kind)
		return &QueryCondition{Kind: condFeature, Feature: f}, err
	})
}

// parseStyleFeature is StyleQuery::parse_feature.
func parseStyleFeature(p *Parser) (*QueryCondition, error) {
	name, err := p.ExpectIdent()
	if err != nil {
		return nil, err
	}
	id := propertyIDFromName(name)
	if p.Try((*Parser).ExpectColon) != nil {
		return &QueryCondition{Kind: condProperty, Property: Property{ID: id}}, nil
	}
	p.SkipWhitespace()
	pr, err := parseProperty(id, p)
	if err != nil {
		return nil, err
	}
	_ = p.Try(parseImportant) // dropped, as upstream does
	return &QueryCondition{Kind: condDeclaration, Property: pr}, nil
}

func (c *QueryCondition) clone() *QueryCondition {
	d := *c
	d.Children = slices.Clone(c.Children)
	for i, child := range d.Children {
		d.Children[i] = child.clone()
	}
	return &d
}

// size is how many conditions c is made of.
func (c *QueryCondition) size() int {
	n := 1
	for _, child := range c.Children {
		n += child.size()
	}
	return n
}

func (c *QueryCondition) equal(o *QueryCondition) bool {
	if c == nil || o == nil {
		return c == o
	}
	if c.Kind != o.Kind || len(c.Children) != len(o.Children) {
		return false
	}
	for i, ch := range c.Children {
		if !ch.equal(o.Children[i]) {
			return false
		}
	}
	switch c.Kind {
	case condFeature:
		return c.Feature.equal(o.Feature)
	case condProperty:
		return c.Property.ID.Equal(o.Property.ID)
	case condDeclaration:
		return propertyEqual(&c.Property, &o.Property)
	case condUnknown:
		return valuesEqual(tokensVal(c.Tokens), tokensVal(o.Tokens))
	}
	return true
}

// hasResolution reports whether a media query tests the resolution.
func (c *QueryCondition) hasResolution() bool {
	return c.Kind == condFeature && c.Feature.isResolution() || slices.ContainsFunc(c.Children, (*QueryCondition).hasResolution)
}

// prefixResolution is MediaCondition::transform_resolution.
func (c *QueryCondition) prefixResolution(vp VendorPrefix) {
	for _, child := range c.Children {
		child.prefixResolution(vp)
	}
	if c.Kind != condFeature || !c.Feature.isResolution() || vp != PrefixWebKit && vp != PrefixMoz {
		return
	}
	r, ok := c.Feature.value.v.(resolutionVal)
	if !ok {
		return
	}
	ratio := r.V
	switch r.Unit {
	case "dpi":
		ratio /= 96
	case "dpcm":
		ratio = ratio * 2.54 / 96
	}
	c.Feature = &queryFeature{
		name:  featureName{vp.String() + "device-pixel-ratio", featureNumber},
		op:    c.Feature.op,
		value: &featureValue{featureNumber, numVal{Num{V: ratio}}},
	}
}

// negate is MediaCondition::negate: the condition without a "not" before it,
// or nil if it needs one.
func (c *QueryCondition) negate() *QueryCondition {
	switch c.Kind {
	case condNot:
		return c.Children[0]
	case condFeature:
		if op, ok := negated[c.Feature.op]; ok && c.Feature.start == nil {
			f := *c.Feature
			f.op = op
			return &QueryCondition{Kind: condFeature, Feature: &f}
		}
	}
	return nil
}

// needsParens is QueryCondition::needs_parens. The parent is condNot, condAnd
// or condOr.
func (c *QueryCondition) needsParens(parent conditionKind, t Targets) bool {
	switch c.Kind {
	case condNot, condProperty, condDeclaration:
		return true
	case condAnd, condOr:
		return c.Kind != parent
	case condFeature:
		f := c.Feature
		if f.start != nil {
			return parent != condAnd && t.ShouldCompile("MediaIntervalSyntax", FeatMediaIntervalSyntax)
		}
		return (f.op == opGreater || f.op == opLess) && t.ShouldCompile("MediaRangeSyntax", FeatMediaRangeSyntax)
	}
	return false
}

func (p *Printer) writeCondition(c *QueryCondition, kind queryKind) {
	child := func(ch *QueryCondition) {
		p.parens(ch.needsParens(c.Kind, p.Targets), func() { p.writeCondition(ch, kind) })
	}
	switch c.Kind {
	case condFeature:
		p.writeFeature(c.Feature)
	case condNot:
		ch := c.Children[0]
		if kind == mediaQuery {
			if n := ch.negate(); n != nil {
				p.writeCondition(n, kind)
				return
			}
		}
		p.WriteString("not ")
		child(ch)
	case condAnd, condOr:
		for i, ch := range c.Children {
			if i > 0 {
				if c.Kind == condAnd {
					p.WriteString(" and ")
				} else {
					p.WriteString(" or ")
				}
			}
			child(ch)
		}
	case condStyle:
		p.WriteString("style")
		p.parens(true, func() { p.writeCondition(c.Children[0], styleQuery) })
	case condScrollState:
		p.WriteString("scroll-state")
		p.parens(c.Children[0].Kind != condFeature, func() { p.writeCondition(c.Children[0], scrollStateQuery) })
	case condProperty:
		propIdVal{c.Property.ID}.ToCSS(p)
	case condDeclaration:
		p.WriteProperty(&c.Property, false)
	case condUnknown:
		p.WriteTokenList(c.Tokens, false)
	}
}

// parens is to_css_with_parens_if_needed.
func (p *Printer) parens(needed bool, write func()) {
	if needed {
		p.WriteByte('(')
	}
	write()
	if needed {
		p.WriteByte(')')
	}
}

// ---- features ----

// queryFeature is QueryFeature: a name on its own, a name and a value with an
// operator or a colon between them, or a name between two values.
type queryFeature struct {
	name    featureName
	op      comparison    // "" without a value and for a colon
	value   *featureValue // nil without one
	start   *featureValue // of an interval: start startOp name op value
	startOp comparison
}

// isResolution reports whether f compares the resolution with one value.
func (f *queryFeature) isResolution() bool {
	return f.name == featureName{"resolution", featureResolution} && f.op != "" && f.start == nil
}

type comparison string

const (
	opEqual        comparison = "="
	opGreater      comparison = ">"
	opGreaterEqual comparison = ">="
	opLess         comparison = "<"
	opLessEqual    comparison = "<="
)

var (
	// opposite is the operator with its two sides swapped.
	opposite = map[comparison]comparison{opEqual: opEqual, opGreater: opLess, opGreaterEqual: opLessEqual, opLess: opGreater, opLessEqual: opGreaterEqual}
	// negated is MediaFeatureComparison::negate; "=" stays, as upstream.
	negated = map[comparison]comparison{opEqual: opEqual, opGreater: opLessEqual, opGreaterEqual: opLess, opLess: opGreaterEqual, opLessEqual: opGreater}
)

// featureName is MediaFeatureName.
type featureName struct {
	// name is in lower case and without min- or max- if upstream knows it,
	// and as written if not.
	name string
	typ  featureType // featureUnknown for a name that upstream does not know
}

// featureType is MediaFeatureType: the type of a feature's value.
type featureType uint8

const (
	featureUnknown featureType = iota
	featureLength
	featureNumber
	featureInteger
	featureBoolean
	featureResolution
	featureRatio
	featureIdent
)

// queryFeatures are the features that upstream knows, by kind of query.
var queryFeatures = [...]map[string]featureType{
	mediaQuery: {
		"width":                        featureLength,
		"height":                       featureLength,
		"aspect-ratio":                 featureRatio,
		"orientation":                  featureIdent,
		"overflow-block":               featureIdent,
		"overflow-inline":              featureIdent,
		"horizontal-viewport-segments": featureInteger,
		"vertical-viewport-segments":   featureInteger,
		"display-mode":                 featureIdent,
		"resolution":                   featureResolution,
		"scan":                         featureIdent,
		"grid":                         featureBoolean,
		"update":                       featureIdent,
		"environment-blending":         featureIdent,
		"color":                        featureInteger,
		"color-index":                  featureInteger,
		"monochrome":                   featureInteger,
		"color-gamut":                  featureIdent,
		"dynamic-range":                featureIdent,
		"inverted-colors":              featureIdent,
		"pointer":                      featureIdent,
		"hover":                        featureIdent,
		"any-pointer":                  featureIdent,
		"any-hover":                    featureIdent,
		"nav-controls":                 featureIdent,
		"video-color-gamut":            featureIdent,
		"video-dynamic-range":          featureIdent,
		"scripting":                    featureIdent,
		"prefers-reduced-motion":       featureIdent,
		"prefers-reduced-transparency": featureIdent,
		"prefers-contrast":             featureIdent,
		"forced-colors":                featureIdent,
		"prefers-color-scheme":         featureIdent,
		"prefers-reduced-data":         featureIdent,
		"device-width":                 featureLength,
		"device-height":                featureLength,
		"device-aspect-ratio":          featureRatio,
		"-webkit-device-pixel-ratio":   featureNumber,
		"-moz-device-pixel-ratio":      featureNumber,
	},
	containerQuery: {
		"width":        featureLength,
		"height":       featureLength,
		"inline-size":  featureLength,
		"block-size":   featureLength,
		"aspect-ratio": featureRatio,
		"orientation":  featureIdent,
	},
	scrollStateQuery: {
		"stuck":      featureIdent,
		"snapped":    featureIdent,
		"scrollable": featureIdent,
		"scrolled":   featureIdent,
	},
}

func (n featureName) allowsRanges() bool { return n.typ != featureBoolean && n.typ != featureIdent }

// parseFeatureName is MediaFeatureName::parse. A known name after min- or max-
// comes with the operator that the prefix stands for.
func parseFeatureName(p *Parser, kind queryKind) (featureName, comparison, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return featureName{}, "", err
	}
	name, vendor, op := toLower(id), "", comparison("")
	if rest, ok := strings.CutPrefix(name, "-webkit-"); ok {
		name, vendor = rest, "-webkit-"
	}
	if rest, ok := strings.CutPrefix(name, "min-"); ok {
		name, op = rest, opGreaterEqual
	} else if rest, ok := strings.CutPrefix(name, "max-"); ok {
		name, op = rest, opLessEqual
	}
	name = keywordIn(vendor + name)
	if typ, ok := queryFeatures[kind][name]; ok {
		return featureName{name, typ}, op, nil
	}
	return featureName{name: id}, "", nil
}

// errInvalidFeature is ParserError::InvalidMediaQuery: the feature is invalid
// whichever way it is read.
var errInvalidFeature = errCustom("invalid media query")

func parseFeature(p *Parser, kind queryKind) (*queryFeature, error) {
	f, err := TryParse(p, func(p *Parser) (*queryFeature, error) { return parseFeatureNameFirst(p, kind) })
	if err == nil || err == errInvalidFeature {
		return f, err
	}
	return parseFeatureValueFirst(p, kind)
}

// parseFeatureNameFirst is parse_name_first: hover, width: 1px, width > 1px.
func parseFeatureNameFirst(p *Parser, kind queryKind) (*queryFeature, error) {
	name, prefixOp, err := parseFeatureName(p, kind)
	if err != nil {
		return nil, err
	}
	op, err := TryParse(p, func(p *Parser) (comparison, error) { return parseComparison(p, true) })
	if err != nil {
		return &queryFeature{name: name}, nil
	}
	if op != "" && prefixOp != "" {
		return nil, errInvalidFeature
	}
	value, err := parseFeatureValue(p, name.typ)
	if err != nil {
		return nil, err
	}
	if op == "" {
		op = prefixOp
	}
	if op != "" && !name.allowsRanges() {
		return nil, errInvalidFeature
	}
	return &queryFeature{name: name, op: op, value: value}, nil
}

// parseFeatureValueFirst is parse_value_first: 1px < width, 1px < width < 2px.
func parseFeatureValueFirst(p *Parser, kind queryKind) (*queryFeature, error) {
	// The name tells the type of the values.
	start := p.State()
	var name featureName
	for {
		n, prefixOp, err := parseFeatureName(p, kind)
		if err == nil {
			if prefixOp != "" {
				return nil, errInvalidFeature
			}
			name = n
			break
		}
		if p.IsExhausted() {
			return nil, errInvalidFeature
		}
	}
	p.Reset(start)

	value, err := parseFeatureValue(p, name.typ)
	if err != nil {
		return nil, err
	}
	op, err := parseComparison(p, false)
	if err != nil {
		return nil, err
	}
	if _, _, err := parseFeatureName(p, kind); err != nil {
		return nil, err
	}
	if !name.allowsRanges() || !value.fits(name.typ) {
		return nil, errInvalidFeature
	}
	endOp, err := TryParse(p, func(p *Parser) (comparison, error) { return parseComparison(p, false) })
	if err != nil {
		return &queryFeature{name: name, op: opposite[op], value: value}, nil
	}
	// Both operators must point in the same direction.
	if op == opEqual || endOp == opEqual || op[0] != endOp[0] {
		return nil, errInvalidFeature
	}
	end, err := parseFeatureValue(p, name.typ)
	if err != nil {
		return nil, err
	}
	if !end.fits(name.typ) {
		return nil, errInvalidFeature
	}
	return &queryFeature{name: name, start: value, startOp: op, op: endOp, value: end}, nil
}

// parseComparison is consume_operation_or_colon; a colon is "".
func parseComparison(p *Parser, allowColon bool) (comparison, error) {
	tok, err := p.Next()
	if err != nil {
		return "", err
	}
	if tok.Type == TColon && allowColon {
		return "", nil
	}
	if tok.Type == TDelim {
		switch tok.Delim {
		case '=':
			return opEqual, nil
		case '<', '>':
			op := comparison(tok.Delim)
			if p.Try(func(p *Parser) error { return p.ExpectDelim('=') }) == nil {
				op += "="
			}
			return op, nil
		}
	}
	return "", errUnexpected(tok)
}

func (f *queryFeature) equal(o *queryFeature) bool {
	return f.name == o.name && f.op == o.op && f.startOp == o.startOp && f.value.equal(o.value) && f.start.equal(o.start)
}

func (p *Printer) writeFeature(f *queryFeature) {
	switch {
	case f.start != nil:
		if p.Targets.ShouldCompile("MediaIntervalSyntax", FeatMediaIntervalSyntax) {
			p.writeMinMax(opposite[f.startOp], f.name, f.start, true)
			p.WriteString(" and ")
			p.writeMinMax(f.op, f.name, f.value, true)
			return
		}
		p.WriteByte('(')
		f.start.v.ToCSS(p)
		p.writeComparison(f.startOp)
		p.writeFeatureName(f.name, "")
	case f.op != "" && p.Targets.ShouldCompile("MediaRangeSyntax", FeatMediaRangeSyntax):
		p.writeMinMax(f.op, f.name, f.value, false)
		return
	default:
		p.WriteByte('(')
		p.writeFeatureName(f.name, "")
	}
	if f.op != "" {
		p.writeComparison(f.op)
	} else if f.value != nil {
		p.Delim(':', false)
	}
	if f.value != nil {
		f.value.v.ToCSS(p)
	}
	p.WriteByte(')')
}

func (p *Printer) writeComparison(op comparison) {
	p.Whitespace()
	p.WriteString(string(op))
	p.Whitespace()
}

// writeFeatureName is to_css_with_prefix; prefix is "", min- or max-.
func (p *Printer) writeFeatureName(n featureName, prefix string) {
	switch {
	case n.name == "-webkit-device-pixel-ratio" && n.typ != featureUnknown:
		p.WriteString("-webkit-" + prefix + "device-pixel-ratio")
	case n.typ != featureUnknown:
		p.WriteString(prefix + n.name)
	case strings.HasPrefix(n.name, "--"):
		p.WriteString(prefix)
		p.WriteDashedIdent(n.name)
	default:
		p.WriteString(prefix)
		p.WriteIdent(n.name)
	}
}

// writeMinMax is write_min_max: a comparison for browsers without range
// syntax. In an interval, a "not" takes parentheses here.
func (p *Printer) writeMinMax(op comparison, name featureName, value *featureValue, interval bool) {
	not := op == opGreater || op == opLess
	p.parens(not && interval, func() {
		if not {
			p.WriteString("not ")
		}
		prefix := ""
		switch op {
		case opGreater, opLessEqual:
			prefix = "max-"
		case opLess, opGreaterEqual:
			prefix = "min-"
		}
		p.WriteByte('(')
		p.writeFeatureName(name, prefix)
		p.Delim(':', false)
		value.v.ToCSS(p)
		p.WriteByte(')')
	})
}

// featureValue is MediaFeatureValue.
type featureValue struct {
	typ featureType // featureUnknown for env()
	v   Value
}

// parseFeatureValue is MediaFeatureValue::parse: a value of the type, or else
// a value of any type.
func parseFeatureValue(p *Parser, typ featureType) (*featureValue, error) {
	if parse, ok := featureValueParsers[typ]; ok {
		if v, err := TryParse(p, parse); err == nil {
			return &featureValue{typ, v}, nil
		}
	}
	for _, typ := range [...]featureType{featureRatio, featureNumber, featureLength, featureResolution} {
		parse := featureValueParsers[typ]
		if typ == featureRatio {
			// 2/1 is a ratio, and 2 is a number.
			parse = func(p *Parser) (Value, error) { return parseRatio(p, true) }
		}
		if v, err := TryParse(p, parse); err == nil {
			return &featureValue{typ, v}, nil
		}
	}
	if v, err := TryParse(p, parseEnvValue); err == nil {
		return &featureValue{featureUnknown, v}, nil
	}
	v, err := featureValueParsers[featureIdent](p)
	return &featureValue{featureIdent, v}, err
}

// featureValueParsers are parse_known.
var featureValueParsers = map[featureType]func(p *Parser) (Value, error){
	featureLength: func(p *Parser) (Value, error) {
		n, err := parseNum(p, vtLength)
		return numVal{n}, err
	},
	featureNumber: func(p *Parser) (Value, error) {
		n, err := parseNum(p, vtNumber)
		return numVal{n}, err
	},
	featureInteger: func(p *Parser) (Value, error) { return parseInteger(p) },
	featureBoolean: func(p *Parser) (Value, error) {
		n, err := parseInteger(p)
		if err == nil && n != 0 && n != 1 {
			err = errInvalidValue
		}
		return n, err
	},
	featureResolution: func(p *Parser) (Value, error) { return parseResolution(p) },
	featureRatio:      func(p *Parser) (Value, error) { return parseRatio(p, false) },
	featureIdent: func(p *Parser) (Value, error) {
		id, err := p.ExpectIdent()
		return identVal(id), err
	},
}

// parseEnvValue is EnvironmentVariable::parse.
func parseEnvValue(p *Parser) (Value, error) {
	if err := p.ExpectFunctionMatching("env"); err != nil {
		return nil, err
	}
	env, err := ParseNestedBlock(p, func(p *Parser) (TokenOrValue, error) { return parseEnv(p, 0) })
	return tokensVal{env}, err
}

// fits is check_type.
func (v *featureValue) fits(typ featureType) bool {
	return v.typ == typ || v.typ == featureUnknown || typ == featureUnknown
}

func (v *featureValue) equal(o *featureValue) bool {
	if v == nil || o == nil {
		return v == o
	}
	return v.typ == o.typ && valuesEqual(v.v, o.v)
}

// ratioVal is Ratio.
type ratioVal [2]Num

func (r ratioVal) ToCSS(p *Printer) {
	p.WriteNum(r[0])
	if r[1].V != 1 {
		p.Delim('/', true)
		p.WriteNum(r[1])
	}
}

// parseRatio is Ratio::parse, or Ratio::parse_required.
func parseRatio(p *Parser, required bool) (ratioVal, error) {
	a, err := parseNum(p, vtNumber)
	if err != nil {
		return ratioVal{}, err
	}
	if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) != nil {
		if required {
			return ratioVal{}, errInvalidValue
		}
		return ratioVal{a, {V: 1}}, nil
	}
	b, err := parseNum(p, vtNumber)
	return ratioVal{a, b}, err
}
