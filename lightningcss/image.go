// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's image-set() (src/values/image.rs)
// and -webkit-gradient() (src/values/gradient.rs). The other images are in
// background.go.

package lightningcss

import (
	"slices"
	"strings"
)

// ---- image-set() ----

// imageSet is ImageSet.
type imageSet struct {
	VP      VendorPrefix // PrefixNone or PrefixWebKit
	Options []imageSetOption
}

type imageSetOption struct {
	Image      imageV
	Resolution resolutionVal
	Type       *string // the string in type()
}

func parseImageSet(p *Parser) (*imageSet, error) {
	name, err := p.ExpectFunction()
	if err != nil {
		return nil, err
	}
	s := &imageSet{VP: PrefixNone}
	switch strings.ToLower(name) {
	case "image-set":
	case "-webkit-image-set":
		s.VP = PrefixWebKit
	default:
		return nil, errInvalidValue
	}
	s.Options, err = ParseNestedBlock(p, func(p *Parser) ([]imageSetOption, error) {
		return ParseCommaSeparated(p, parseImageSetOption)
	})
	return s, err
}

func parseImageSetOption(p *Parser) (imageSetOption, error) {
	var o imageSetOption
	if u, err := TryParse(p, (*Parser).ExpectURLOrString); err == nil {
		o.Image.URL = &u
	} else if o.Image, err = parseImage(p); err != nil {
		return o, err
	}
	resolution, fileType := parseEitherOrder(p, parseResolution, parseFileType)
	o.Resolution, o.Type = valueOr(resolution, resolutionVal{1, "dppx"}), fileType
	return o, nil
}

// parseFileType reads type("image/png").
func parseFileType(p *Parser) (string, error) {
	if err := p.ExpectFunctionMatching("type"); err != nil {
		return "", err
	}
	return ParseNestedBlock(p, (*Parser).ExpectString)
}

func (s *imageSet) ToCSS(p *Printer) {
	p.WriteString(s.VP.String())
	p.WriteString("image-set(")
	for i, o := range s.Options {
		if i > 0 {
			p.Delim(',', false)
		}
		if o.Image.URL != nil && s.VP == PrefixNone {
			serializeString(&p.Builder, *o.Image.URL)
		} else {
			o.Image.ToCSS(p) // -webkit-image-set() takes no strings
		}
		p.WriteByte(' ')
		// Safari knows only the x unit here, so dppx is never written.
		targets := p.Targets
		p.Targets = Targets{}
		o.Resolution.ToCSS(p)
		p.Targets = targets
		if o.Type != nil {
			p.WriteString(" type(")
			serializeString(&p.Builder, *o.Type)
			p.WriteByte(')')
		}
	}
	p.WriteByte(')')
}

func (s *imageSet) compatible(t Targets) bool {
	return t.IsCompatible("ImageSet") &&
		!slices.ContainsFunc(s.Options, func(o imageSetOption) bool { return !valueCompatible(o.Image, t) })
}

// ---- -webkit-gradient() ----

// webkitGradient is WebKitGradient, the first syntax that WebKit had.
type webkitGradient struct {
	Radial   bool
	From, To [2]Value // each a posComp without a value for center, a nopVal or a webkitSide
	R0, R1   numberVal
	Stops    []webkitStop
}

// webkitStop is WebKitColorStop.
type webkitStop struct {
	Color CssColor
	Pos   float32
}

func parseWebkitGradient(p *Parser) (*webkitGradient, error) {
	name, err := expectOneOf(p, "linear", "radial")
	g := &webkitGradient{Radial: name == "radial"}
	// Every part but the last ends in a comma, the first included.
	comma := func() bool {
		if err == nil {
			err = p.ExpectComma()
		}
		return err == nil
	}
	if comma() {
		g.From, err = parseWebkitPoint(p)
	}
	if g.Radial && comma() {
		g.R0, err = parseCSSNumber(p)
	}
	if comma() {
		g.To, err = parseWebkitPoint(p)
	}
	if g.Radial && comma() {
		g.R1, err = parseCSSNumber(p)
	}
	if comma() {
		g.Stops, err = ParseCommaSeparated(p, parseWebkitStop)
	}
	return g, err
}

func parseWebkitPoint(p *Parser) (point [2]Value, err error) {
	for i, sides := range [...]string{"HorizontalPositionKeyword", "VerticalPositionKeyword"} {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("center") }) == nil {
			point[i] = posComp{Kind: pcCenter}
		} else if n, err := TryParse(p, parseNOP); err == nil {
			point[i] = n
		} else if side, err := parseEnum(p, sides); err == nil {
			point[i] = webkitSide(side)
		} else {
			return point, err
		}
	}
	return point, nil
}

func parseWebkitStop(p *Parser) (webkitStop, error) {
	name, err := p.ExpectFunction()
	if err != nil {
		return webkitStop{}, err
	}
	return ParseNestedBlock(p, func(p *Parser) (s webkitStop, err error) {
		switch strings.ToLower(name) {
		case "from":
		case "to":
			s.Pos = 1
		case "color-stop":
			pos, err := parseNOP(p)
			if err != nil {
				return s, err
			}
			if err := p.ExpectComma(); err != nil {
				return s, err
			}
			s.Pos = pos.V
		default:
			return s, errInvalidValue
		}
		s.Color, err = ParseColor(p)
		return s, err
	})
}

// webkitSide is a side in a point: left, right, top or bottom.
type webkitSide string

func (s webkitSide) ToCSS(p *Printer) {
	if p.Minify {
		p.WriteNum(sideToLP(string(s)))
	} else {
		p.WriteString(string(s))
	}
}

func (g *webkitGradient) ToCSS(p *Printer) {
	point := func(pt [2]Value) {
		p.Delim(',', false)
		for i, v := range pt {
			if i > 0 {
				p.WriteByte(' ')
			}
			if n, ok := v.(nopVal); ok && n.Pct && n.V == 0 {
				v = numberVal(0)
			}
			v.ToCSS(p)
		}
	}
	radius := func(r numberVal) {
		if g.Radial {
			p.Delim(',', false)
			r.ToCSS(p)
		}
	}
	p.WriteString("-webkit-gradient(")
	if g.Radial {
		p.WriteString("radial")
	} else {
		p.WriteString("linear")
	}
	point(g.From)
	radius(g.R0)
	point(g.To)
	radius(g.R1)
	for _, s := range g.Stops {
		p.Delim(',', false)
		switch s.Pos {
		case 0:
			p.WriteString("from(")
		case 1:
			p.WriteString("to(")
		default:
			p.WriteString("color-stop(")
			p.WriteNumber(s.Pos)
			p.Delim(',', false)
		}
		p.WriteColor(s.Color)
		p.WriteByte(')')
	}
	p.WriteByte(')')
}

func (g *webkitGradient) fallback(kind colorFallback) *webkitGradient {
	c := *g
	c.Stops = slices.Clone(g.Stops)
	for i := range c.Stops {
		c.Stops[i].Color = c.Stops[i].Color.fallback(kind)
	}
	return &c
}
