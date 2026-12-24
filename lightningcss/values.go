// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of value types of lightningcss 1.0.0-alpha.72 (src/values/:
// length.rs, angle.rs, time.rs, resolution.rs, percentage.rs). Colours are in
// color.go.

package lightningcss

import (
	"math"
	"strings"
)

// ---- numbers ----

// On ARM and some other processors, Go may compute x*y + z with one rounding
// instead of two, even across statements. Rust never does, and the output can
// differ (90.0% for 90%). So a product that ends up in a sum gets an explicit
// conversion, which the Go spec says prevents this: float32(x*y) + z. Doubling
// is a sum too: x*y*2 compiles to x*y + x*y.

func round32(v float32) float32 { return float32(math.Round(float64(v))) }

func fract32(v float32) float32 { return v - float32(math.Trunc(float64(v))) }

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// WritePercentage is Percentage::to_css (v is the unit value: 0.5 = 50%).
func (p *Printer) WritePercentage(v float32) {
	if p.key {
		p.writeExact(v)
		p.WriteByte('%')
		return
	}
	x := float32(v * 100)
	t := Token{Type: TPercentage, Num: v, HasSign: v < 0}
	if fract32(x) == 0 {
		t.HasInt, t.IntValue = true, f32ToI32(x)
	}
	if v != 0 && v < 0.01 && v > -0.01 {
		var s strings.Builder
		writeToken(&s, t)
		str := s.String()
		if v < 0 {
			p.WriteByte('-')
			p.WriteString(strings.TrimPrefix(str, "-0"))
		} else {
			p.WriteString(strings.TrimLeft(str, "0"))
		}
		return
	}
	writeToken(&p.Builder, t)
}

// ---- dimensions ----

// lengthUnits are define_length_units!'s units (data/enums.json).
var lengthUnits = func() map[string]bool {
	m := map[string]bool{}
	for u := range enumsFile.LengthUnits {
		m[u] = true
	}
	return m
}()

// dimKind classifies a dimension token the way TokenList::parse_into does.
type dimKind uint8

const (
	dimOther dimKind = iota
	dimLength
	dimAngle
	dimTime
	dimResolution
)

func classifyDimension(unit string) (dimKind, string) {
	u := strings.ToLower(unit)
	switch {
	case lengthUnits[u]:
		return dimLength, u
	case u == "deg" || u == "grad" || u == "turn" || u == "rad":
		return dimAngle, u
	case u == "s" || u == "ms":
		return dimTime, u
	case u == "dpi" || u == "dpcm" || u == "dppx" || u == "x":
		if u == "x" {
			u = "dppx"
		}
		return dimResolution, u
	}
	return dimOther, unit
}

// WriteAngle is Angle::to_css.
func (p *Printer) WriteAngle(v float32, unit string) {
	if p.key {
		// Angles are equal when their degrees are.
		v, unit = toDegrees(Num{V: v, Unit: unit}), "deg"
	}
	if unit == "rad" {
		deg := v * degPerRad
		if fract32(round32(deg*100000)) == 0 {
			v, unit = deg, "deg"
		}
	}
	if v == 0 {
		v = 0
	}
	p.WriteDimension(v, unit)
}

// WriteTime is Time::to_css.
func (p *Printer) WriteTime(v float32, unit string) {
	if p.key {
		// Times are equal only in the same unit.
		p.WriteDimension(v, unit)
		return
	}
	if unit == "s" {
		if v > 0 && v < 0.1 {
			p.WriteNumber(v * 1000)
			p.WriteString("ms")
		} else {
			p.WriteNumber(v)
			p.WriteString("s")
		}
		return
	}
	if v == 0 || v >= 100 {
		p.WriteNumber(v / 1000)
		p.WriteString("s")
	} else {
		p.WriteNumber(v)
		p.WriteString("ms")
	}
}

// WriteResolution is Resolution::to_css.
func (p *Printer) WriteResolution(v float32, unit string) {
	if unit == "dppx" && p.Targets.IsCompatible("XResolutionUnit") {
		unit = "x"
	}
	p.WriteDimension(v, unit)
}

// resolutionVal is Resolution.
type resolutionVal struct {
	V    float32
	Unit string // dpi, dpcm or dppx
}

func (r resolutionVal) ToCSS(p *Printer) { p.WriteResolution(r.V, r.Unit) }

// parseResolution is Resolution::parse.
func parseResolution(p *Parser) (resolutionVal, error) {
	n, err := parseUnitValue(p, dimResolution)
	return resolutionVal{n.V, n.Unit}, err
}
