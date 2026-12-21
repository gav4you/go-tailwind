// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of part of lightningcss 1.0.0-alpha.72's src/properties/grid.rs:
// track lists (grid-template-rows/columns, grid-auto-rows/columns), grid
// lines (grid-row/column-start/end, grid-row, grid-column, grid-area) and
// GridHandler. Not ported: grid-template-areas, grid-auto-flow and the
// grid-template/grid shorthands: those stay unparsed, so the handler
// flushes around them where upstream would buffer them (Postiz has none).

package lightningcss

import (
	"math"
	"strconv"
	"strings"
)

func parseCustomIdentStr(p *Parser) (string, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return "", err
	}
	switch strings.ToLower(id) {
	case "initial", "inherit", "unset", "default", "revert", "revert-layer":
		return "", errInvalidValue
	}
	return id, nil
}

// trackBreadth: <length-percentage> | <flex> | min-content | max-content | auto.
type trackBreadth struct {
	Kw   string // auto, min-content, max-content; "" for Len or Flex
	Len  Num
	Flex float32
	IsFx bool
}

func (b trackBreadth) ToCSS(p *Printer) {
	switch {
	case b.Kw != "":
		p.WriteString(b.Kw)
	case b.IsFx:
		p.WriteDimension(b.Flex, "fr")
	default:
		p.WriteNum(b.Len)
	}
}

func parseTrackBreadth(p *Parser, allowFlex bool) (trackBreadth, error) {
	if n, err := TryParse(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) }); err == nil {
		return trackBreadth{Len: n}, nil
	}
	if allowFlex {
		if f, err := TryParse(p, func(p *Parser) (float32, error) {
			t, err := p.Next()
			if err != nil {
				return 0, err
			}
			if t.Type == TDimension && strings.EqualFold(t.Unit, "fr") && !math.Signbit(float64(t.Num)) {
				return t.Num, nil
			}
			return 0, errUnexpected(t)
		}); err == nil {
			return trackBreadth{Flex: f, IsFx: true}, nil
		}
	}
	w, err := expectOneOf(p, "auto", "min-content", "max-content")
	return trackBreadth{Kw: w}, err
}

// trackSize: <track-breadth> | minmax(min, max) | fit-content(<lp>).
type trackSize struct {
	Kind     string // breadth, minmax, fit
	Min, Max trackBreadth
	Fit      Num
}

func (s trackSize) ToCSS(p *Printer) {
	switch s.Kind {
	case "breadth":
		s.Min.ToCSS(p)
	case "minmax":
		p.WriteString("minmax(")
		s.Min.ToCSS(p)
		p.Delim(',', false)
		s.Max.ToCSS(p)
		p.WriteByte(')')
	default:
		p.WriteString("fit-content(")
		p.WriteNum(s.Fit)
		p.WriteByte(')')
	}
}

func parseTrackSize(p *Parser) (trackSize, error) {
	if b, err := TryParse(p, func(p *Parser) (trackBreadth, error) { return parseTrackBreadth(p, true) }); err == nil {
		return trackSize{Kind: "breadth", Min: b}, nil
	}
	if p.Try(func(p *Parser) error { return p.ExpectFunctionMatching("minmax") }) == nil {
		return ParseNestedBlock(p, func(p *Parser) (trackSize, error) {
			mn, err := parseTrackBreadth(p, false)
			if err != nil {
				return trackSize{}, err
			}
			if err := p.ExpectComma(); err != nil {
				return trackSize{}, err
			}
			mx, err := parseTrackBreadth(p, true)
			return trackSize{Kind: "minmax", Min: mn, Max: mx}, err
		})
	}
	if err := p.ExpectFunctionMatching("fit-content"); err != nil {
		return trackSize{}, err
	}
	n, err := ParseNestedBlock(p, func(p *Parser) (Num, error) { return parseNum(p, vtLengthPct) })
	return trackSize{Kind: "fit", Fit: n}, err
}

func parseLineNames(p *Parser) ([]string, error) {
	if err := p.ExpectSquareBracketBlock(); err != nil {
		return nil, err
	}
	return ParseNestedBlock(p, func(p *Parser) ([]string, error) {
		var r []string
		for {
			id, err := TryParse(p, parseCustomIdentStr)
			if err != nil {
				return r, nil
			}
			r = append(r, id)
		}
	})
}

func writeLineNames(p *Printer, names []string) {
	p.WriteByte('[')
	for i, n := range names {
		if i > 0 {
			p.WriteByte(' ')
		}
		p.WriteIdent(n)
	}
	p.WriteByte(']')
}

// trackItem is TrackListItem: a track size or a repeat().
type trackItem struct {
	Size  *trackSize
	Count string // repeat count: integer text, auto-fill or auto-fit
	Names [][]string
	Sizes []trackSize
}

func writeTrackItems(p *Printer, names [][]string, n int, item func(i int)) {
	first := true
	idx := 0
	for _, nm := range names {
		if len(nm) > 0 {
			writeLineNames(p, nm)
		}
		if idx < n {
			if len(nm) > 0 {
				p.Whitespace()
			} else if !first {
				p.WriteByte(' ')
			}
			item(idx)
			idx++
		}
		first = false
	}
}

func (t trackItem) ToCSS(p *Printer) {
	if t.Size != nil {
		t.Size.ToCSS(p)
		return
	}
	p.WriteString("repeat(")
	p.WriteString(t.Count)
	p.Delim(',', false)
	writeTrackItems(p, t.Names, len(t.Sizes), func(i int) { t.Sizes[i].ToCSS(p) })
	p.WriteByte(')')
}

func parseTrackRepeat(p *Parser) (trackItem, error) {
	if err := p.ExpectFunctionMatching("repeat"); err != nil {
		return trackItem{}, err
	}
	return ParseNestedBlock(p, func(p *Parser) (trackItem, error) {
		var t trackItem
		if i, err := TryParse(p, parseInteger); err == nil {
			t.Count = strconv.Itoa(int(i))
		} else {
			w, err := expectOneOf(p, "auto-fill", "auto-fit")
			if err != nil {
				return t, err
			}
			t.Count = w
		}
		if err := p.ExpectComma(); err != nil {
			return t, err
		}
		for {
			names, _ := TryParse(p, parseLineNames)
			t.Names = append(t.Names, names)
			s, err := TryParse(p, parseTrackSize)
			if err != nil {
				break
			}
			t.Sizes = append(t.Sizes, s)
		}
		return t, nil
	})
}

// trackSizing is TrackSizing: none | <track-list>.
type trackSizing struct {
	None  bool
	Names [][]string
	Items []trackItem
}

func (t trackSizing) ToCSS(p *Printer) {
	if t.None {
		p.WriteString("none")
		return
	}
	writeTrackItems(p, t.Names, len(t.Items), func(i int) { t.Items[i].ToCSS(p) })
}

func parseTrackSizing(p *Parser) (trackSizing, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return trackSizing{None: true}, nil
	}
	var t trackSizing
	for {
		names, _ := TryParse(p, parseLineNames)
		t.Names = append(t.Names, names)
		if s, err := TryParse(p, parseTrackSize); err == nil {
			t.Items = append(t.Items, trackItem{Size: &s})
		} else if r, err := TryParse(p, parseTrackRepeat); err == nil {
			t.Items = append(t.Items, r)
		} else {
			break
		}
	}
	if len(t.Items) == 0 {
		return t, errInvalidValue
	}
	return t, nil
}

// trackSizeList is TrackSizeList (grid-auto-rows/columns).
type trackSizeList []trackSize

func (l trackSizeList) ToCSS(p *Printer) {
	if len(l) == 0 {
		p.WriteString("auto")
		return
	}
	for i, s := range l {
		if i > 0 {
			p.WriteByte(' ')
		}
		s.ToCSS(p)
	}
}

func parseTrackSizeList(p *Parser) (trackSizeList, error) {
	var l trackSizeList
	for {
		s, err := TryParse(p, parseTrackSize)
		if err != nil {
			break
		}
		l = append(l, s)
	}
	if len(l) == 1 && l[0].Kind == "breadth" && l[0].Min.Kw == "auto" {
		l = nil
	}
	return l, nil
}

// ---- grid lines ----

type gridLine struct {
	Kind  string // auto, area, line, span
	Index int32
	Name  string
}

func (g gridLine) ToCSS(p *Printer) {
	switch g.Kind {
	case "auto":
		p.WriteString("auto")
	case "area":
		p.WriteIdent(g.Name)
	case "line":
		p.WriteInteger(g.Index)
		if g.Name != "" {
			p.WriteByte(' ')
			p.WriteIdent(g.Name)
		}
	case "span":
		p.WriteString("span ")
		if g.Index != 1 || g.Name == "" {
			p.WriteInteger(g.Index)
			if g.Name != "" {
				p.WriteByte(' ')
			}
		}
		if g.Name != "" {
			p.WriteIdent(g.Name)
		}
	}
}

func (g gridLine) defaultEnd() gridLine {
	if g.Kind == "area" {
		return g
	}
	return gridLine{Kind: "auto"}
}

func (g gridLine) canOmitEnd(end gridLine) bool {
	if g.Kind == "area" {
		return end.Kind == "area" && end.Name == g.Name
	}
	return end.Kind == "auto"
}

func parseGridLine(p *Parser) (gridLine, error) {
	kw := func(s string) bool { return p.Try(func(p *Parser) error { return p.ExpectIdentMatching(s) }) == nil }
	integer := func() (int32, error) { return TryParse(p, func(p *Parser) (int32, error) { return p.ExpectInteger() }) }
	ident := func() (string, error) { return TryParse(p, parseCustomIdentStr) }
	if kw("auto") {
		return gridLine{Kind: "auto"}, nil
	}
	if kw("span") {
		var g gridLine
		if i, err := integer(); err == nil {
			g = gridLine{Kind: "span", Index: i}
			g.Name, _ = ident()
		} else if n, err := ident(); err == nil {
			g = gridLine{Kind: "span", Index: 1, Name: n}
			if i, err := integer(); err == nil {
				g.Index = i
			}
		} else {
			return g, errInvalidValue
		}
		if g.Index == 0 {
			return g, errInvalidValue
		}
		return g, nil
	}
	if i, err := integer(); err == nil {
		if i == 0 {
			return gridLine{}, errInvalidValue
		}
		n, _ := ident()
		return gridLine{Kind: "line", Index: i, Name: n}, nil
	}
	n, err := parseCustomIdentStr(p)
	if err != nil {
		return gridLine{}, err
	}
	if i, err := integer(); err == nil {
		if i == 0 {
			return gridLine{}, errInvalidValue
		}
		return gridLine{Kind: "line", Index: i, Name: n}, nil
	}
	return gridLine{Kind: "area", Name: n}, nil
}

// gridPlacement is GridRow / GridColumn.
type gridPlacement struct{ Start, End gridLine }

func (g gridPlacement) ToCSS(p *Printer) {
	g.Start.ToCSS(p)
	if !g.Start.canOmitEnd(g.End) {
		p.Delim('/', true)
		g.End.ToCSS(p)
	}
}

func parseGridPlacement(p *Parser) (gridPlacement, error) {
	s, err := parseGridLine(p)
	if err != nil {
		return gridPlacement{}, err
	}
	if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
		e, err := parseGridLine(p)
		return gridPlacement{s, e}, err
	}
	return gridPlacement{s, s.defaultEnd()}, nil
}

// gridArea is GridArea.
type gridArea struct{ RowStart, ColStart, RowEnd, ColEnd gridLine }

func (g gridArea) ToCSS(p *Printer) {
	g.RowStart.ToCSS(p)
	omitColEnd := g.ColStart.canOmitEnd(g.ColEnd)
	omitRowEnd := omitColEnd && g.RowStart.canOmitEnd(g.RowEnd)
	omitColStart := omitRowEnd && g.RowStart.canOmitEnd(g.ColStart)
	if !omitColStart {
		p.Delim('/', true)
		g.ColStart.ToCSS(p)
	}
	if !omitRowEnd {
		p.Delim('/', true)
		g.RowEnd.ToCSS(p)
	}
	if !omitColEnd {
		p.Delim('/', true)
		g.ColEnd.ToCSS(p)
	}
}

func parseGridArea(p *Parser) (gridArea, error) {
	slash := func() bool { return p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil }
	rs, err := parseGridLine(p)
	if err != nil {
		return gridArea{}, err
	}
	if !slash() {
		o := rs.defaultEnd()
		return gridArea{rs, o, o, o}, nil
	}
	cs, err := parseGridLine(p)
	if err != nil {
		return gridArea{}, err
	}
	if !slash() {
		return gridArea{rs, cs, rs.defaultEnd(), cs.defaultEnd()}, nil
	}
	re, err := parseGridLine(p)
	if err != nil {
		return gridArea{}, err
	}
	if !slash() {
		return gridArea{rs, cs, re, cs.defaultEnd()}, nil
	}
	ce, err := parseGridLine(p)
	return gridArea{rs, cs, re, ce}, err
}

// ---- handler ----

var gridProps = map[string]bool{"grid-template-columns": true, "grid-template-rows": true, "grid-template-areas": true,
	"grid-auto-columns": true, "grid-auto-rows": true, "grid-auto-flow": true, "grid-template": true, "grid": true,
	"grid-row-start": true, "grid-row-end": true, "grid-column-start": true, "grid-column-end": true,
	"grid-row": true, "grid-column": true, "grid-area": true}

type gridHandler struct {
	rows, columns, autoRows, autoColumns Value
	rowStart, colStart, rowEnd, colEnd   *gridLine
	hasAny                               bool
}

func (h *gridHandler) handle(pr *Property, dest *[]Property, ctx *handlerContext) bool {
	name := pr.propName()
	if !gridProps[name] {
		return false
	}
	if pr.Unparsed {
		h.finalize(dest, ctx)
		*dest = append(*dest, *pr)
		return true
	}
	if pr.Value == nil {
		return false
	}
	ln := func(g gridLine) *gridLine { return &g }
	switch name {
	case "grid-template-columns":
		h.columns = pr.Value
	case "grid-template-rows":
		h.rows = pr.Value
	case "grid-auto-columns":
		h.autoColumns = pr.Value
	case "grid-auto-rows":
		h.autoRows = pr.Value
	case "grid-row-start":
		h.rowStart = ln(pr.Value.(gridLine))
	case "grid-row-end":
		h.rowEnd = ln(pr.Value.(gridLine))
	case "grid-column-start":
		h.colStart = ln(pr.Value.(gridLine))
	case "grid-column-end":
		h.colEnd = ln(pr.Value.(gridLine))
	case "grid-row":
		g := pr.Value.(gridPlacement)
		h.rowStart, h.rowEnd = ln(g.Start), ln(g.End)
	case "grid-column":
		g := pr.Value.(gridPlacement)
		h.colStart, h.colEnd = ln(g.Start), ln(g.End)
	case "grid-area":
		g := pr.Value.(gridArea)
		h.rowStart, h.rowEnd, h.colStart, h.colEnd = ln(g.RowStart), ln(g.RowEnd), ln(g.ColStart), ln(g.ColEnd)
	default:
		panic("lightningcss: typed " + name + " is not ported")
	}
	h.hasAny = true
	return true
}

func (h *gridHandler) finalize(dest *[]Property, ctx *handlerContext) {
	if !h.hasAny {
		return
	}
	h.hasAny = false
	x := *h
	*h = gridHandler{}
	// grid-template / grid need grid-template-areas, which is never typed here,
	// so the template shorthands are never formed.
	if x.rowStart != nil && x.rowEnd != nil && x.colStart != nil && x.colEnd != nil {
		*dest = append(*dest, newProp("grid-area", gridArea{*x.rowStart, *x.colStart, *x.rowEnd, *x.colEnd}))
		x.rowStart, x.rowEnd, x.colStart, x.colEnd = nil, nil, nil, nil
	} else {
		if x.rowStart != nil && x.rowEnd != nil {
			*dest = append(*dest, newProp("grid-row", gridPlacement{*x.rowStart, *x.rowEnd}))
			x.rowStart, x.rowEnd = nil, nil
		}
		if x.colStart != nil && x.colEnd != nil {
			*dest = append(*dest, newProp("grid-column", gridPlacement{*x.colStart, *x.colEnd}))
			x.colStart, x.colEnd = nil, nil
		}
	}
	for _, s := range []struct {
		n string
		v Value
	}{{"grid-template-rows", x.rows}, {"grid-template-columns", x.columns},
		{"grid-auto-rows", x.autoRows}, {"grid-auto-columns", x.autoColumns}} {
		if s.v != nil {
			*dest = append(*dest, newProp(s.n, s.v))
		}
	}
	for _, s := range []struct {
		n string
		v *gridLine
	}{{"grid-row-start", x.rowStart}, {"grid-row-end", x.rowEnd}, {"grid-column-start", x.colStart}, {"grid-column-end", x.colEnd}} {
		if s.v != nil {
			*dest = append(*dest, newProp(s.n, *s.v))
		}
	}
}

func init() {
	reg("grid-template-columns grid-template-rows", func(p *Parser, _ PropertyID) (Value, error) { return parseTrackSizing(p) })
	reg("grid-auto-columns grid-auto-rows", func(p *Parser, _ PropertyID) (Value, error) { return parseTrackSizeList(p) })
	reg("grid-row-start grid-row-end grid-column-start grid-column-end", func(p *Parser, _ PropertyID) (Value, error) { return parseGridLine(p) })
	reg("grid-row grid-column", func(p *Parser, _ PropertyID) (Value, error) { return parseGridPlacement(p) })
	reg("grid-area", func(p *Parser, _ PropertyID) (Value, error) { return parseGridArea(p) })
}
