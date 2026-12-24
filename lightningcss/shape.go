// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's basic shapes (src/values/shape.rs)
// and of the clip-path property that takes them (ClipPath in
// src/properties/masking.rs).

package lightningcss

import "strings"

// parseBasicShape is BasicShape::parse.
func parseBasicShape(p *Parser) (Value, error) {
	name, err := p.ExpectFunction()
	if err != nil {
		return nil, err
	}
	return ParseNestedBlock(p, func(p *Parser) (Value, error) {
		switch strings.ToLower(name) {
		case "inset":
			return parseInsetShape(p)
		case "circle":
			return parseCircleShape(p)
		case "ellipse":
			return parseEllipseShape(p)
		case "polygon":
			return parsePolygonShape(p)
		}
		return nil, errInvalidValue
	})
}

// insetShape is InsetRect.
type insetShape struct {
	Rect   rectVal
	Radius radiusVal
}

// noRadius is BorderRadius::default().
var noRadius = func() (r radiusVal) {
	zero := numVal{Num{Unit: "px"}}
	for i := range r {
		r[i] = pairVal{zero, zero}
	}
	return r
}()

func parseInsetShape(p *Parser) (Value, error) {
	rect, err := parseRect(p, parseLPValue)
	if err != nil {
		return nil, err
	}
	v := insetShape{rect, noRadius}
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("round") }) == nil {
		v.Radius, err = parseBorderRadius(p)
	}
	return v, err
}

func (v insetShape) ToCSS(p *Printer) {
	p.WriteString("inset(")
	v.Rect.ToCSS(p)
	if !valuesEqual(v.Radius, noRadius) {
		p.WriteString(" round ")
		v.Radius.ToCSS(p)
	}
	p.WriteByte(')')
}

// closestSide is ShapeRadius::default(). The other radii are farthest-side
// and lengths.
const closestSide = kwVal("closest-side")

func parseShapeRadius(p *Parser) (Value, error) {
	if kw, err := TryParse(p, func(p *Parser) (string, error) { return expectOneOf(p, "closest-side", "farthest-side") }); err == nil {
		return kwVal(kw), nil
	}
	return parseLPValue(p)
}

// parseShapePosition reads "at" and a position; without them the shape is in
// the center.
func parseShapePosition(p *Parser) (positionV, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("at") }) != nil {
		return centerPos, nil
	}
	return parsePositionV(p)
}

// ellipseShape is Ellipse, or Circle, which has one radius.
type ellipseShape struct {
	Name     string // circle or ellipse
	Radii    []Value
	Position positionV
}

func parseCircleShape(p *Parser) (Value, error) {
	r, err := TryParse(p, parseShapeRadius)
	if err != nil {
		r = closestSide
	}
	pos, err := parseShapePosition(p)
	return ellipseShape{"circle", []Value{r}, pos}, err
}

func parseEllipseShape(p *Parser) (Value, error) {
	radii, err := TryParse(p, func(p *Parser) ([]Value, error) {
		x, err := parseShapeRadius(p)
		if err != nil {
			return nil, err
		}
		y, err := parseShapeRadius(p)
		return []Value{x, y}, err
	})
	if err != nil {
		radii = []Value{closestSide, closestSide}
	}
	pos, err := parseShapePosition(p)
	return ellipseShape{"ellipse", radii, pos}, err
}

func (v ellipseShape) ToCSS(p *Printer) {
	p.WriteString(v.Name)
	p.WriteByte('(')
	sep := ""
	for _, r := range v.Radii {
		if r != closestSide {
			sep = " "
		}
	}
	if sep != "" {
		for i, r := range v.Radii {
			if i > 0 {
				p.WriteByte(' ')
			}
			r.ToCSS(p)
		}
	}
	if !v.Position.isCenter() {
		p.WriteString(sep + "at ")
		v.Position.ToCSS(p)
	}
	p.WriteByte(')')
}

// polygonShape is Polygon.
type polygonShape struct {
	FillRule string
	Points   [][2]Num
}

func parsePolygonShape(p *Parser) (Value, error) {
	v := polygonShape{FillRule: "nonzero"}
	if rule, err := TryParse(p, func(p *Parser) (string, error) { return parseEnum(p, "FillRule") }); err == nil {
		v.FillRule = rule
		if err := p.ExpectComma(); err != nil {
			return nil, err
		}
	}
	points, err := ParseCommaSeparated(p, func(p *Parser) ([2]Num, error) {
		x, err := parseNum(p, vtLengthPct)
		if err != nil {
			return [2]Num{}, err
		}
		y, err := parseNum(p, vtLengthPct)
		return [2]Num{x, y}, err
	})
	v.Points = points
	return v, err
}

func (v polygonShape) ToCSS(p *Printer) {
	p.WriteString("polygon(")
	if v.FillRule != "nonzero" {
		p.WriteString(v.FillRule)
		p.Delim(',', false)
	}
	for i, pt := range v.Points {
		if i > 0 {
			p.Delim(',', false)
		}
		p.WriteNum(pt[0])
		p.WriteByte(' ')
		p.WriteNum(pt[1])
	}
	p.WriteByte(')')
}

// clipPathVal is ClipPath: none, a URL, a shape, a box, or a shape and the box
// that it is relative to.
type clipPathVal struct {
	URL   *string
	Shape Value
	Box   string
}

func parseClipPath(p *Parser) (clipPathVal, error) {
	if u, err := TryParse(p, (*Parser).ExpectURL); err == nil {
		return clipPathVal{URL: &u}, nil
	}
	shape, box := parseEitherOrder(p, parseBasicShape, enumParser("GeometryBox"))
	switch {
	case shape != nil:
		return clipPathVal{Shape: *shape, Box: valueOr(box, "border-box")}, nil
	case box != nil:
		return clipPathVal{Box: *box}, nil
	}
	return clipPathVal{}, p.ExpectIdentMatching("none")
}

func (v clipPathVal) ToCSS(p *Printer) {
	switch {
	case v.URL != nil:
		p.WriteURL(*v.URL)
	case v.Shape != nil:
		v.Shape.ToCSS(p)
		if v.Box != "border-box" {
			p.WriteByte(' ')
			p.WriteString(v.Box)
		}
	case v.Box != "":
		p.WriteString(v.Box)
	default:
		p.WriteString("none")
	}
}

func init() {
	reg("clip-path", func(p *Parser, _ PropertyID) (Value, error) { return parseClipPath(p) })
}
