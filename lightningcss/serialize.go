// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the serializer of cssparser 0.37.0 (src/serializer.rs), of
// dtoa-short 0.3.5 with dtoa 1.0.9's layout (number printing), and of
// lightningcss 1.0.0-alpha.72's Printer (src/printer.rs). All MPL-2.0 except
// dtoa (MIT OR Apache-2.0); see licenses/.

package lightningcss

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// formatF32 prints an f32 the way dtoa_short::write does: shortest digits
// (dtoa's Grisu), laid out like dtoa's prettify, then rounded to 6
// significant digits with trailing zeros removed.
func formatF32(v float32) (s string, hasDot, scientific bool) {
	return restrictPrec(dtoaFormat(float64(v), 32), 6)
}

// formatF64 is dtoa_short::write for f64 (15 significant digits).
func formatF64(v float64) (s string, hasDot, scientific bool) {
	return restrictPrec(dtoaFormat(v, 64), 15)
}

// dtoaFormat lays out the shortest digits of v like dtoa's format_finite.
func dtoaFormat(v float64, bits int) string {
	if v == 0 {
		if mathSignbit(v) {
			return "-0.0"
		}
		return "0.0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	e := strconv.FormatFloat(v, 'e', -1, bits) // d.ddddde±xx
	switch {
	// dtoa does not look for infinity and NaN. It takes their bits, in f32,
	// for the numbers 2^128 and 1.5 * 2^128.
	case math.IsInf(v, 0):
		e = "3.4028237e38"
	case v != v:
		e = "5.1042355e38"
	}
	mant, expStr, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	exp, _ := strconv.Atoi(expStr)
	length := len(digits)
	// k: v = digits * 10^k
	k := exp - (length - 1)
	kk := length + k
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	switch {
	case 0 <= k && kk <= 21:
		b.WriteString(digits)
		b.WriteString(strings.Repeat("0", kk-length))
		b.WriteString(".0")
	case 0 < kk && kk <= 21:
		b.WriteString(digits[:kk])
		b.WriteByte('.')
		b.WriteString(digits[kk:])
	case -6 < kk && kk <= 0:
		b.WriteString("0.")
		b.WriteString(strings.Repeat("0", -kk))
		b.WriteString(digits)
	case length == 1:
		b.WriteString(digits)
		b.WriteByte('e')
		b.WriteString(strconv.Itoa(kk - 1))
	default:
		b.WriteString(digits[:1])
		b.WriteByte('.')
		b.WriteString(digits[1:])
		b.WriteByte('e')
		b.WriteString(strconv.Itoa(kk - 1))
	}
	return b.String()
}

// restrictPrec is dtoa-short's restrict_prec.
func restrictPrec(str string, prec int) (string, bool, bool) {
	buf := make([]byte, len(str)+1)
	copy(buf[1:], str)
	n := len(buf)
	buf[0] = '0'
	var sign byte
	if buf[1] == '+' || buf[1] == '-' {
		sign = buf[1]
		buf[1] = '0'
	}
	posDot, posExp, precStart := -1, -1, -1
	for i := 1; i < n; i++ {
		if buf[i] == '.' {
			posDot = i
		} else if buf[i] == 'e' {
			posExp = i
			break
		} else if precStart < 0 && buf[i] != '0' {
			precStart = i
		}
	}
	if precStart < 0 {
		return "0", false, false
	}
	coeffEnd := n
	if posExp >= 0 {
		coeffEnd = posExp
	}
	if posDot < 0 {
		posDot = coeffEnd
	}
	precEnd := precStart + prec
	if posDot > precStart && posDot <= precEnd {
		precEnd++
	}
	newCoeffEnd := coeffEnd
	if precEnd < coeffEnd {
		next := buf[precEnd]
		newCoeffEnd = precEnd
		if next >= '5' {
			for i := precEnd - 1; i >= 0; i-- {
				if buf[i] == '.' {
					continue
				}
				if buf[i] != '9' {
					buf[i]++
					newCoeffEnd = i + 1
					break
				}
				buf[i] = '0'
			}
		}
	}
	if newCoeffEnd < posDot {
		for i := newCoeffEnd; i < posDot; i++ {
			buf[i] = '0'
		}
		newCoeffEnd = posDot
	} else {
		for i := newCoeffEnd - 1; i >= 0; i-- {
			if buf[i] != '0' {
				if buf[i] == '.' {
					newCoeffEnd = i
				}
				break
			}
			newCoeffEnd = i
		}
	}
	realEnd := newCoeffEnd
	if posExp >= 0 {
		expLen := n - posExp
		if newCoeffEnd != posExp {
			copy(buf[newCoeffEnd:], buf[posExp:posExp+expLen])
		}
		realEnd = newCoeffEnd + expLen
	}
	var res []byte
	if sign != 0 {
		if buf[1] == '0' && buf[2] != '.' {
			buf[1] = sign
			res = buf[1:realEnd]
		} else {
			buf[0] = sign
			res = buf[0:realEnd]
		}
	} else {
		if buf[0] == '0' && buf[1] != '.' {
			res = buf[1:realEnd]
		} else {
			res = buf[0:realEnd]
		}
	}
	return string(res), posDot < newCoeffEnd, posExp >= 0
}

func mathSignbit(v float64) bool { return strconv.FormatFloat(v, 'g', -1, 64)[0] == '-' }

// writeF32 is cssparser's ToCss for f32 (dtoa_short).
func writeF32(b *strings.Builder, v float32) {
	s, _, _ := formatF32(v)
	b.WriteString(s)
}

// writeNumeric is cssparser's write_numeric (used by Token::to_css).
func writeNumeric(b *strings.Builder, value float32, intValue int32, hasInt, hasSign bool) {
	if value == 0 && mathSignbit(float64(value)) {
		b.WriteString("-0")
		return
	}
	if hasSign && value >= 0 {
		b.WriteByte('+')
	}
	if hasInt {
		b.WriteString(strconv.Itoa(int(intValue)))
		return
	}
	s, dot, sci := formatF32(value)
	b.WriteString(s)
	if math.Trunc(float64(value)) == float64(value) && !dot && !sci {
		b.WriteString(".0")
	}
}

const hexDigits = "0123456789abcdef"

func hexEscape(b *strings.Builder, c byte) {
	b.WriteByte('\\')
	if c > 0x0F {
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0x0F])
	} else {
		b.WriteByte(hexDigits[c])
	}
	b.WriteByte(' ')
}

func charEscape(b *strings.Builder, c byte) {
	b.WriteByte('\\')
	b.WriteByte(c)
}

// serializeIdentifier is cssparser's serialize_identifier.
func serializeIdentifier(b *strings.Builder, v string) {
	if v == "" {
		return
	}
	if strings.HasPrefix(v, "--") {
		b.WriteString("--")
		serializeName(b, v[2:])
		return
	}
	if v == "-" {
		b.WriteString("\\-")
		return
	}
	if v[0] == '-' {
		b.WriteByte('-')
		v = v[1:]
	}
	if len(v) > 0 && v[0] >= '0' && v[0] <= '9' {
		hexEscape(b, v[0])
		v = v[1:]
	}
	serializeName(b, v)
}

// serializeName is cssparser's serialize_name.
func serializeName(b *strings.Builder, v string) {
	start := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		if isNameByte(c) || c >= 0x80 {
			continue
		}
		b.WriteString(v[start:i])
		switch {
		case c == 0:
			b.WriteString("\uFFFD")
		case (c >= 0x01 && c <= 0x1F) || c == 0x7F:
			hexEscape(b, c)
		default:
			charEscape(b, c)
		}
		start = i + 1
	}
	b.WriteString(v[start:])
}

func serializeUnquotedURL(b *strings.Builder, v string) {
	start := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		hex := false
		switch {
		case c <= ' ' || c == 0x7F:
			hex = true
		case c == '(' || c == ')' || c == '"' || c == '\'' || c == '\\':
		default:
			continue
		}
		b.WriteString(v[start:i])
		if hex {
			hexEscape(b, c)
		} else {
			charEscape(b, c)
		}
		start = i + 1
	}
	b.WriteString(v[start:])
}

// serializeString is cssparser's serialize_string.
func serializeString(b *strings.Builder, v string) {
	b.WriteByte('"')
	writeCSSStringContent(b, v)
	b.WriteByte('"')
}

func writeCSSStringContent(b *strings.Builder, v string) {
	start := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		var esc string
		switch {
		case c == '"':
			esc = "\\\""
		case c == '\\':
			esc = "\\\\"
		case c == 0:
			esc = "\uFFFD"
		case (c >= 0x01 && c <= 0x1F) || c == 0x7F:
		default:
			continue
		}
		b.WriteString(v[start:i])
		if esc != "" {
			b.WriteString(esc)
		} else {
			hexEscape(b, c)
		}
		start = i + 1
	}
	b.WriteString(v[start:])
}

// Printer is lightningcss's Printer (minify and targets only; no source
// maps or CSS modules).
type Printer struct {
	strings.Builder
	Minify  bool
	Targets Targets
	indent  int
	// context: the parent style rule's selectors, for nesting
	ctx *styleContext
	// vendorPrefix of the rule being printed (selectors), 0 if none
	vendorPrefix VendorPrefix
	inCalc       bool
	// key: printing for an equality check (PartialEq), where a zero length
	// keeps its unit (Px(0) and Rem(0) are not equal upstream) and numbers
	// are written exactly.
	key bool
	// unequal: what was printed holds a NaN, so it is not equal to anything,
	// itself included.
	unequal bool
}

// keyPrinter prints values for an equality check; see equalKey.
func keyPrinter() *Printer { return &Printer{Minify: true, key: true} }

// equalKey compares what two key printers printed.
func (p *Printer) equalKey(o *Printer) bool { return !p.unequal && p.String() == o.String() }

// writeExact writes a number for an equality check: its bits, where CSS shows
// six digits.
func (p *Printer) writeExact(v float32) {
	if v != v {
		p.unequal = true
	}
	if v == 0 {
		v = 0 // -0 is equal to 0
	}
	p.WriteString(strconv.FormatUint(uint64(math.Float32bits(v)), 16))
	p.WriteByte(';')
}

// writeNumericKey prints a number, percentage or dimension token for an
// equality check. As tokens, 1, +1 and 1.0 differ.
func (p *Printer) writeNumericKey(t Token) {
	p.writeExact(t.Num)
	fmt.Fprintf(&p.Builder, "%d,%t,%t,%d%s", t.Type, t.HasSign, t.HasInt, t.IntValue, t.Unit)
}

func (p *Printer) Whitespace() {
	if !p.Minify {
		p.WriteByte(' ')
	}
}

func (p *Printer) Delim(c byte, wsBefore bool) {
	if wsBefore {
		p.Whitespace()
	}
	p.WriteByte(c)
	p.Whitespace()
}

func (p *Printer) Newline() {
	if p.Minify {
		return
	}
	p.WriteByte('\n')
	if p.indent > 0 {
		p.WriteString(strings.Repeat(" ", p.indent))
	}
}

func (p *Printer) Indent()        { p.indent += 2 }
func (p *Printer) Dedent()        { p.indent -= 2 }
func (p *Printer) IndentBy(n int) { p.indent += n }
func (p *Printer) DedentBy(n int) { p.indent -= n }

func (p *Printer) WriteIdent(s string) { serializeIdentifier(&p.Builder, s) }

func (p *Printer) WriteDashedIdent(s string) {
	p.WriteString("--")
	serializeName(&p.Builder, s[2:])
}

// writeToken is cssparser's Token::to_css.
func writeToken(b *strings.Builder, t Token) {
	switch t.Type {
	case TIdent:
		serializeIdentifier(b, t.Value)
	case TAtKeyword:
		b.WriteByte('@')
		serializeIdentifier(b, t.Value)
	case THash:
		b.WriteByte('#')
		serializeName(b, t.Value)
	case TIDHash:
		b.WriteByte('#')
		serializeIdentifier(b, t.Value)
	case TQuotedString:
		serializeString(b, t.Value)
	case TUnquotedURL:
		b.WriteString("url(")
		serializeUnquotedURL(b, t.Value)
		b.WriteByte(')')
	case TDelim:
		b.WriteRune(t.Delim)
	case TNumber:
		writeNumeric(b, t.Num, t.IntValue, t.HasInt, t.HasSign)
	case TPercentage:
		writeNumeric(b, t.Num*100, t.IntValue, t.HasInt, t.HasSign)
		b.WriteByte('%')
	case TDimension:
		writeNumeric(b, t.Num, t.IntValue, t.HasInt, t.HasSign)
		// Disambiguate with scientific notation.
		u := t.Unit
		if u == "e" || u == "E" || strings.HasPrefix(u, "e-") || strings.HasPrefix(u, "E-") {
			b.WriteString("\\65 ")
			serializeName(b, u[1:])
		} else {
			serializeIdentifier(b, u)
		}
	case TWhiteSpace:
		b.WriteString(t.Value)
	case TComment:
		b.WriteString("/*")
		b.WriteString(t.Value)
		b.WriteString("*/")
	case TColon:
		b.WriteByte(':')
	case TSemicolon:
		b.WriteByte(';')
	case TComma:
		b.WriteByte(',')
	case TIncludeMatch:
		b.WriteString("~=")
	case TDashMatch:
		b.WriteString("|=")
	case TPrefixMatch:
		b.WriteString("^=")
	case TSuffixMatch:
		b.WriteString("$=")
	case TSubstringMatch:
		b.WriteString("*=")
	case TCDO:
		b.WriteString("<!--")
	case TCDC:
		b.WriteString("-->")
	case TFunction:
		serializeIdentifier(b, t.Value)
		b.WriteByte('(')
	case TParenthesisBlock:
		b.WriteByte('(')
	case TSquareBracketBlock:
		b.WriteByte('[')
	case TCurlyBracketBlock:
		b.WriteByte('{')
	case TBadURL:
		b.WriteString("url(")
		b.WriteString(t.Value)
		b.WriteByte(')')
	case TBadString:
		b.WriteByte('"')
		writeCSSStringContent(b, t.Value)
	case TCloseParenthesis:
		b.WriteByte(')')
	case TCloseSquareBracket:
		b.WriteByte(']')
	case TCloseCurlyBracket:
		b.WriteByte('}')
	}
}

// WriteNumber is lightningcss's CSSNumber::to_css (leading zero dropped).
func (p *Printer) WriteNumber(v float32) {
	if p.key {
		p.writeExact(v)
		return
	}
	if v != 0 && (v < 1 && v > -1) {
		var s strings.Builder
		writeF32(&s, v)
		str := s.String()
		if v < 0 {
			p.WriteByte('-')
			str = strings.TrimLeft(strings.TrimPrefix(str, "-"), "0")
		} else {
			str = strings.TrimLeft(str, "0")
		}
		p.WriteString(str)
		return
	}
	writeF32(&p.Builder, v)
}

// WriteInteger is the i32 ToCss.
func (p *Printer) WriteInteger(v int32) { p.WriteString(strconv.Itoa(int(v))) }

// WriteDimension is lightningcss's serialize_dimension.
func (p *Printer) WriteDimension(v float32, unit string) {
	if p.key {
		p.writeExact(v)
		p.WriteString(unit)
		return
	}
	t := Token{Type: TDimension, Num: v, HasSign: v < 0, Unit: unit}
	if fract32(v) == 0 {
		t.HasInt, t.IntValue = true, f32ToI32(v)
	}
	if v != 0 && v < 1 && v > -1 {
		var s strings.Builder
		writeToken(&s, t)
		str := s.String()
		if v < 0 {
			if rest, ok := strings.CutPrefix(str, "-0"); ok {
				p.WriteByte('-')
				p.WriteString(rest)
			} else {
				p.WriteString(str)
			}
		} else {
			p.WriteString(strings.TrimLeft(str, "0"))
		}
		return
	}
	writeToken(&p.Builder, t)
}

// f32ToI32 is Rust's saturating `as i32`.
func f32ToI32(v float32) int32 {
	switch {
	case v != v:
		return 0
	case v >= 2147483647:
		return 2147483647
	case v <= -2147483648:
		return -2147483648
	}
	return int32(v)
}
