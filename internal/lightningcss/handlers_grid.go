// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's src/properties/grid.rs: track
// lists (grid-template-rows/columns, grid-auto-rows/columns),
// grid-template-areas, grid-auto-flow, the grid-template and grid
// shorthands, grid lines (grid-row/column-start/end, grid-row, grid-column,
// grid-area) and GridHandler. Only the minified printing is ported (the
// non-minified one indents area rows).

package lightningcss

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func parseCustomIdentStr(p *Parser) (string, error) {
	id, err := p.ExpectIdent()
	if err != nil {
		return "", err
	}
	switch toLower(id) {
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
			if t.Type == TDimension && equalFold(t.Unit, "fr") && !math.Signbit(float64(t.Num)) {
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

// isExplicit: no repeat().
func (t trackSizing) isExplicit() bool {
	for _, it := range t.Items {
		if it.Size == nil {
			return false
		}
	}
	return true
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
	rows, columns         *trackSizing
	areas                 *gridTemplateAreas
	autoRows, autoColumns *trackSizeList
	autoFlow              *gridAutoFlow
	rowStart, colStart    *gridLine
	rowEnd, colEnd        *gridLine
	hasAny                bool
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
	ts := func(v Value) *trackSizing { t := v.(trackSizing); return &t }
	tl := func(v trackSizeList) *trackSizeList { return &v }
	switch name {
	case "grid-template-columns":
		h.columns = ts(pr.Value)
	case "grid-template-rows":
		h.rows = ts(pr.Value)
	case "grid-template-areas":
		a := pr.Value.(gridTemplateAreas)
		h.areas = &a
	case "grid-auto-columns":
		h.autoColumns = tl(pr.Value.(trackSizeList))
	case "grid-auto-rows":
		h.autoRows = tl(pr.Value.(trackSizeList))
	case "grid-auto-flow":
		f := pr.Value.(gridAutoFlow)
		h.autoFlow = &f
	case "grid-template":
		t := pr.Value.(gridTemplate)
		h.rows, h.columns, h.areas = &t.Rows, &t.Columns, &t.Areas
	case "grid":
		g := pr.Value.(gridVal)
		h.rows, h.columns, h.areas = &g.Rows, &g.Columns, &g.Areas
		h.autoRows, h.autoColumns, h.autoFlow = &g.AutoRows, &g.AutoColumns, &g.AutoFlow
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
	if x.rows != nil && x.columns != nil && x.areas != nil {
		hasTemplate := true
		if x.autoRows != nil && x.autoColumns != nil && x.autoFlow != nil &&
			gridIsValid(*x.rows, *x.columns, *x.areas, *x.autoRows, *x.autoColumns, *x.autoFlow) {
			flow := *x.autoFlow
			needsSeparate := !x.areas.None && ((x.rows.None && flow.direction() == 0) || (x.columns.None && flow.direction() == gafColumn))
			areas := *x.areas
			if !needsSeparate {
				areas = padGridTemplateAreas(*x.rows, areas)
			}
			*dest = append(*dest, newProp("grid", gridVal{*x.rows, *x.columns, areas, *x.autoRows, *x.autoColumns, flow}))
			hasTemplate = false
			x.autoRows, x.autoColumns, x.autoFlow = nil, nil, nil
			if needsSeparate {
				*dest = append(*dest, newProp("grid-template-areas", *x.areas))
			}
		}
		if hasTemplate && gridTemplateIsValid(*x.rows, *x.columns, *x.areas) {
			*dest = append(*dest, newProp("grid-template", gridTemplate{*x.rows, *x.columns, padGridTemplateAreas(*x.rows, *x.areas)}))
			hasTemplate = false
		}
		if !hasTemplate {
			x.rows, x.columns, x.areas = nil, nil, nil
		}
	}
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
	if x.rows != nil {
		*dest = append(*dest, newProp("grid-template-rows", *x.rows))
	}
	if x.columns != nil {
		*dest = append(*dest, newProp("grid-template-columns", *x.columns))
	}
	if x.areas != nil {
		*dest = append(*dest, newProp("grid-template-areas", *x.areas))
	}
	if x.autoRows != nil {
		*dest = append(*dest, newProp("grid-auto-rows", *x.autoRows))
	}
	if x.autoColumns != nil {
		*dest = append(*dest, newProp("grid-auto-columns", *x.autoColumns))
	}
	if x.autoFlow != nil {
		*dest = append(*dest, newProp("grid-auto-flow", *x.autoFlow))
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
	reg("grid-auto-flow", func(p *Parser, _ PropertyID) (Value, error) { return parseGridAutoFlow(p) })
	reg("grid-template-areas", func(p *Parser, _ PropertyID) (Value, error) { return parseGridTemplateAreas(p) })
	reg("grid-template", func(p *Parser, _ PropertyID) (Value, error) { return parseGridTemplate(p) })
	reg("grid", func(p *Parser, _ PropertyID) (Value, error) { return parseGrid(p) })
}

// ---- grid-auto-flow ----

// gridAutoFlow is GridAutoFlow: row (0) or column, optionally dense.
type gridAutoFlow uint8

const (
	gafColumn gridAutoFlow = 1
	gafDense  gridAutoFlow = 2
)

func (f gridAutoFlow) direction() gridAutoFlow { return f & gafColumn }

func (f gridAutoFlow) ToCSS(p *Printer) {
	switch f {
	case 0:
		p.WriteString("row")
	case gafColumn:
		p.WriteString("column")
	case gafDense:
		if p.Minify {
			p.WriteString("dense")
		} else {
			p.WriteString("row dense")
		}
	default:
		p.WriteString("column dense")
	}
}

func parseGridAutoFlow(p *Parser) (gridAutoFlow, error) {
	var f gridAutoFlow
	dense := func() {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("dense") }) == nil {
			f |= gafDense
		}
	}
	id, err := p.ExpectIdent()
	if err != nil {
		return 0, err
	}
	switch toLower(id) {
	case "row":
		dense()
	case "column":
		f = gafColumn
		dense()
	case "dense":
		if err := p.Try(func(p *Parser) error {
			id, err := p.ExpectIdent()
			if err != nil {
				return err
			}
			switch toLower(id) {
			case "row":
			case "column":
				f = gafColumn
			default:
				return errInvalidValue
			}
			return nil
		}); err != nil {
			return 0, err
		}
		f |= gafDense
	default:
		return 0, errInvalidValue
	}
	return f, nil
}

// ---- grid-template-areas ----

// gridTemplateAreas is GridTemplateAreas: none, or Columns columns of
// named cells (nil = a "." null cell token).
type gridTemplateAreas struct {
	None    bool
	Columns int
	Areas   []*string
}

func parseGridTemplateAreas(p *Parser) (gridTemplateAreas, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return gridTemplateAreas{None: true}, nil
	}
	var a gridTemplateAreas
	row := 0
	for {
		s, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectString() })
		if err != nil {
			break
		}
		cols, ok := parseAreaString(s, &a.Areas)
		if !ok {
			return a, errInvalidValue
		}
		if row == 0 {
			a.Columns = cols
		} else if cols != a.Columns {
			return a, errInvalidValue
		}
		row++
	}
	return a, nil
}

func isNameCodePoint(c rune) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= 0x80 || c == '_' || c >= '0' && c <= '9' || c == '-'
}

// parseAreaString is GridTemplateAreas::parse_string.
func parseAreaString(s string, tokens *[]*string) (int, bool) {
	col := 0
	for {
		rest := strings.TrimLeft(s, " \t\n\f\r")
		if rest == "" {
			if col == 0 {
				return 0, false
			}
			return col, true
		}
		col++
		if rest[0] == '.' {
			i := strings.IndexFunc(rest, func(c rune) bool { return c != '.' })
			if i < 0 {
				i = len(rest)
			}
			s = rest[i:]
			*tokens = append(*tokens, nil)
			continue
		}
		r, _ := utf8.DecodeRuneInString(rest)
		if !isNameCodePoint(r) {
			return 0, false
		}
		n := strings.IndexFunc(rest, func(c rune) bool { return !isNameCodePoint(c) })
		if n < 0 {
			n = len(rest)
		}
		t := rest[:n]
		*tokens = append(*tokens, &t)
		s = rest[n:]
	}
}

func (a gridTemplateAreas) ToCSS(p *Printer) {
	if a.None {
		p.WriteString("none")
		return
	}
	i := 0
	for i < len(a.Areas) {
		if i > 0 {
			p.Newline()
		}
		first := i == 0
		i = a.writeString(p, i)
		if first {
			p.IndentBy(len("grid-template-areas: ")) // the rows line up
		}
	}
	p.DedentBy(len("grid-template-areas: ")) // also without a row, as upstream
}

// writeString writes the row starting at cell i and returns the next cell.
func (a gridTemplateAreas) writeString(p *Printer, i int) int {
	p.WriteByte('"')
	lastNull := false
	for c := 0; c < a.Columns; c++ {
		if i < len(a.Areas) {
			if t := a.Areas[i]; t != nil {
				if c > 0 && (!lastNull || !p.Minify) {
					p.WriteByte(' ')
				}
				p.WriteIdent(*t)
				lastNull = false
			} else {
				if c > 0 && (lastNull || !p.Minify) {
					p.WriteByte(' ')
				}
				p.WriteByte('.')
				lastNull = true
			}
		}
		i++
	}
	p.WriteByte('"')
	return i
}

// padGridTemplateAreas fills missing rows with null cells.
func padGridTemplateAreas(rows trackSizing, a gridTemplateAreas) gridTemplateAreas {
	if rows.None || a.None {
		return a
	}
	have := len(a.Areas) / a.Columns
	if have < len(rows.Items) {
		areas := append([]*string{}, a.Areas...)
		for r := have; r < len(rows.Items); r++ {
			for c := 0; c < a.Columns; c++ {
				areas = append(areas, nil)
			}
		}
		a.Areas = areas
	}
	return a
}

// ---- grid-template ----

type gridTemplate struct {
	Rows, Columns trackSizing
	Areas         gridTemplateAreas
}

func parseGridTemplate(p *Parser) (gridTemplate, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		if !p.IsExhausted() {
			return gridTemplate{}, errInvalidValue
		}
		return gridTemplate{trackSizing{None: true}, trackSizing{None: true}, gridTemplateAreas{None: true}}, nil
	}
	start := p.State()
	var names [][]string
	var items []trackItem
	var tokens []*string
	cols, row := 0, 0
	for {
		if first, err := TryParse(p, parseLineNames); err == nil {
			if len(names) > 0 {
				names[len(names)-1] = append(names[len(names)-1], first...)
			} else {
				names = append(names, first)
			}
		}
		s, err := TryParse(p, func(p *Parser) (string, error) { return p.ExpectString() })
		if err != nil {
			break
		}
		c, ok := parseAreaString(s, &tokens)
		if !ok {
			return gridTemplate{}, errInvalidValue
		}
		if row == 0 {
			cols = c
		} else if c != cols {
			return gridTemplate{}, errInvalidValue
		}
		row++
		size, err := TryParse(p, parseTrackSize)
		if err != nil {
			size = defaultTrackSize()
		}
		items = append(items, trackItem{Size: &size})
		last, _ := TryParse(p, parseLineNames)
		names = append(names, last)
	}
	if len(tokens) > 0 {
		if len(names) == len(items) {
			names = append(names, nil)
		}
		t := gridTemplate{Rows: trackSizing{Names: names, Items: items}, Areas: gridTemplateAreas{Columns: cols, Areas: tokens}}
		if p.Try(func(p *Parser) error { return p.ExpectDelim('/') }) == nil {
			l, err := parseTrackList(p)
			if err != nil {
				return t, err
			}
			if !l.isExplicit() {
				return t, errInvalidValue
			}
			t.Columns = l
		} else {
			t.Columns = trackSizing{None: true}
		}
		return t, nil
	}
	p.Reset(start)
	rows, err := parseTrackSizing(p)
	if err != nil {
		return gridTemplate{}, err
	}
	if err := p.ExpectDelim('/'); err != nil {
		return gridTemplate{}, err
	}
	columns, err := parseTrackSizing(p)
	return gridTemplate{rows, columns, gridTemplateAreas{None: true}}, err
}

// parseTrackList is TrackList::parse: a track list, not none.
func parseTrackList(p *Parser) (trackSizing, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("none") }) == nil {
		return trackSizing{}, errInvalidValue
	}
	return parseTrackSizing(p)
}

func defaultTrackSize() trackSize { return trackSize{Kind: "breadth", Min: trackBreadth{Kw: "auto"}} }

func isDefaultTrackSize(s *trackSize) bool {
	return s != nil && s.Kind == "breadth" && s.Min.Kw == "auto"
}

func (t gridTemplate) ToCSS(p *Printer) { t.write(p, len("grid-template: ")) }

// write is GridTemplate::to_css_with_indent: indent is the width of the
// property's name, so that the rows of areas line up.
func (t gridTemplate) write(p *Printer, indent int) {
	if t.Areas.None {
		if t.Rows.None && t.Columns.None {
			p.WriteString("none")
		} else {
			t.Rows.ToCSS(p)
			p.Delim('/', true)
			t.Columns.ToCSS(p)
		}
		return
	}
	indented := false
	newline := func() {
		if !indented {
			p.IndentBy(indent)
			indented = true
		}
		p.Newline()
	}
	li, ii, i := 0, 0, 0
	first := true
	for i < len(t.Areas.Areas) {
		if li < len(t.Rows.Names) {
			names := t.Rows.Names[li]
			li++
			if len(names) == 2 && !p.Minify {
				// The name after the row above, and the name before this row.
				p.Whitespace()
				writeLineNames(p, names[:1])
				newline()
				writeLineNames(p, names[1:])
				p.Whitespace()
			} else if len(names) > 0 {
				if !first {
					newline()
				}
				writeLineNames(p, names)
				p.Whitespace()
			} else if !first {
				newline()
			}
		} else if !first {
			newline()
		}
		i = t.Areas.writeString(p, i)
		if ii < len(t.Rows.Items) {
			it := t.Rows.Items[ii]
			ii++
			if !isDefaultTrackSize(it.Size) {
				p.Whitespace()
				it.Size.ToCSS(p)
			}
		}
		first = false
	}
	if li < len(t.Rows.Names) {
		if names := t.Rows.Names[li]; len(names) > 0 {
			p.Whitespace()
			writeLineNames(p, names)
		}
	}
	if !t.Columns.None {
		p.Newline()
		p.Delim('/', false)
		t.Columns.ToCSS(p)
	}
	if indented {
		p.DedentBy(indent)
	}
}

// gridTemplateIsValid is GridTemplate::is_valid. Upstream also allows areas without
// a row, and crashes when it writes them.
func gridTemplateIsValid(rows, columns trackSizing, areas gridTemplateAreas) bool {
	return areas.None || (areas.Columns > 0 && !rows.None && rows.isExplicit() && columns.isExplicit())
}

// ---- grid ----

type gridVal struct {
	Rows, Columns         trackSizing
	Areas                 gridTemplateAreas
	AutoRows, AutoColumns trackSizeList
	AutoFlow              gridAutoFlow
}

func parseGrid(p *Parser) (gridVal, error) {
	if t, err := TryParse(p, parseGridTemplate); err == nil {
		return gridVal{Rows: t.Rows, Columns: t.Columns, Areas: t.Areas}, nil
	}
	if rows, err := TryParse(p, parseTrackSizing); err == nil {
		if err := p.ExpectDelim('/'); err != nil {
			return gridVal{}, err
		}
		flow, err := parseGridShorthandFlow(p, gafColumn)
		if err != nil {
			return gridVal{}, err
		}
		cols, _ := parseTrackSizeList(p)
		return gridVal{Rows: rows, Columns: trackSizing{None: true}, Areas: gridTemplateAreas{None: true}, AutoColumns: cols, AutoFlow: flow}, nil
	}
	flow, err := parseGridShorthandFlow(p, 0)
	if err != nil {
		return gridVal{}, err
	}
	rows, _ := TryParse(p, parseTrackSizeList)
	if err := p.ExpectDelim('/'); err != nil {
		return gridVal{}, err
	}
	columns, err := parseTrackSizing(p)
	return gridVal{Rows: trackSizing{None: true}, Columns: columns, Areas: gridTemplateAreas{None: true}, AutoRows: rows, AutoFlow: flow}, err
}

// parseGridShorthandFlow is parse_grid_auto_flow: [ auto-flow && dense? ].
func parseGridShorthandFlow(p *Parser, f gridAutoFlow) (gridAutoFlow, error) {
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("auto-flow") }) == nil {
		if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("dense") }) == nil {
			return f | gafDense, nil
		}
		return f, nil
	}
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("dense") }) == nil {
		if err := p.ExpectIdentMatching("auto-flow"); err != nil {
			return f, err
		}
		return f | gafDense, nil
	}
	return f, errInvalidValue
}

func (g gridVal) ToCSS(p *Printer) {
	autoInitial := len(g.AutoRows) == 0 && len(g.AutoColumns) == 0 && g.AutoFlow == 0
	flow := func() {
		p.WriteString("auto-flow")
		if g.AutoFlow&gafDense != 0 {
			p.WriteString(" dense")
		}
	}
	if !g.Areas.None && g.Rows.None {
		flow()
		if len(g.AutoRows) > 0 {
			p.WriteByte(' ')
			g.AutoRows.ToCSS(p)
		}
		p.Delim('/', true)
		g.Columns.ToCSS(p)
		return
	}
	if !g.Areas.None && g.Columns.None && g.AutoFlow.direction() == gafColumn {
		g.Rows.ToCSS(p)
		p.Delim('/', true)
		flow()
		if len(g.AutoColumns) > 0 {
			p.WriteByte(' ')
			g.AutoColumns.ToCSS(p)
		}
		return
	}
	if !g.Areas.None || (!g.Rows.None && !g.Columns.None) || (g.Areas.None && autoInitial) {
		if !autoInitial {
			panic("lightningcss: invalid grid shorthand: mixed implicit and explicit values")
		}
		gridTemplate{g.Rows, g.Columns, g.Areas}.write(p, len("grid: "))
	} else if g.AutoFlow.direction() == gafColumn {
		g.Rows.ToCSS(p)
		p.Delim('/', true)
		flow()
		if len(g.AutoColumns) > 0 {
			p.WriteByte(' ')
			g.AutoColumns.ToCSS(p)
		}
	} else {
		flow()
		if len(g.AutoRows) > 0 {
			p.WriteByte(' ')
			g.AutoRows.ToCSS(p)
		}
		p.Delim('/', true)
		g.Columns.ToCSS(p)
	}
}

// gridIsValid is Grid::is_valid.
func gridIsValid(rows, columns trackSizing, areas gridTemplateAreas, autoRows, autoColumns trackSizeList, flow gridAutoFlow) bool {
	if !areas.None && rows.None {
		return flow.direction() == 0
	}
	isTemplate := gridTemplateIsValid(rows, columns, areas)
	isExplicit := len(autoRows) == 0 && len(autoColumns) == 0 && flow == 0
	isAutoRows := flow.direction() == 0 && rows.None && len(autoColumns) == 0
	isAutoColumns := flow.direction() == gafColumn && columns.None && len(autoRows) == 0
	return (isTemplate && isExplicit) || isAutoRows || isAutoColumns
}
