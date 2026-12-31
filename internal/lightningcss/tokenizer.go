// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the tokenizer of cssparser 0.37.0 (src/tokenizer.rs,
// Copyright The Servo Project Developers, MPL-2.0), the version lightningcss
// 1.0.0-alpha.72 uses. See licenses/cssparser.txt.

package lightningcss

import (
	"strings"
	"unicode/utf8"
)

// TokenType is the kind of a CSS token (cssparser's Token enum).
type TokenType uint8

const (
	TIdent TokenType = iota
	TAtKeyword
	THash
	TIDHash
	TQuotedString
	TUnquotedURL
	TDelim
	TNumber
	TPercentage
	TDimension
	TWhiteSpace
	TComment
	TColon
	TSemicolon
	TComma
	TIncludeMatch
	TDashMatch
	TPrefixMatch
	TSuffixMatch
	TSubstringMatch
	TCDO
	TCDC
	TFunction
	TParenthesisBlock
	TSquareBracketBlock
	TCurlyBracketBlock
	TBadURL
	TBadString
	TCloseParenthesis
	TCloseSquareBracket
	TCloseCurlyBracket
)

// Token is one CSS token. Value holds the text of Ident, AtKeyword, Hash,
// IDHash, QuotedString, UnquotedURL, Function, BadURL, BadString,
// WhiteSpace and Comment tokens, and the unit of a Dimension (Unit).
// Numeric tokens keep cssparser's f32 value (for a Percentage, the unit
// value, i.e. value / 100), the optional integer value and the sign flag.
type Token struct {
	Type     TokenType
	Value    string
	Delim    rune
	Num      float32
	IntValue int32
	HasInt   bool
	HasSign  bool
	Unit     string
}

func (t Token) is(tt TokenType) bool { return t.Type == tt }

// isParseError mirrors Token::is_parse_error.
func (t Token) isParseError() bool {
	switch t.Type {
	case TBadURL, TBadString, TCloseParenthesis, TCloseSquareBracket, TCloseCurlyBracket:
		return true
	}
	return false
}

type tokenizer struct {
	input string
	start int // of the input in the style sheet
	pos   int
	flags parserFlags
	all   *reading
	parts int       // of selectors that have been read, see maxParts
	terms int       // of sums in the declaration, see maxTerms
	lists TokenList // see parseTokenList
	// arbitrary substitution function tracking (var()/env())
	lookingFor []string
	seenSubst  bool
	looking    bool

	skipped []Skipped // see Parser.skip
}

// reading is what the parsers over a style sheet and over parts of it have together.
type reading struct {
	tokens, most int                 // how many have been read, see maxTokens
	features     map[string]Features // of the declarations in conditions
	likeBrowsers bool                // works out colors as browsers do, see PlainColor
}

// place is where it is in the style sheet.
func (t *tokenizer) place() int { return t.start + t.pos }

func (t *tokenizer) eof() bool             { return t.pos >= len(t.input) }
func (t *tokenizer) hasAtLeast(n int) bool { return t.pos+n < len(t.input) }
func (t *tokenizer) byteAt(n int) byte     { return t.input[t.pos+n] }
func (t *tokenizer) nextByte() (byte, bool) {
	if t.eof() {
		return 0, false
	}
	return t.input[t.pos], true
}
func (t *tokenizer) startsWith(s string) bool { return strings.HasPrefix(t.input[t.pos:], s) }
func (t *tokenizer) hasNewlineAt(n int) bool {
	if t.pos+n >= len(t.input) {
		return false
	}
	b := t.input[t.pos+n]
	return b == '\n' || b == '\r' || b == '\x0C'
}
func (t *tokenizer) consumeNewline() {
	b := t.input[t.pos]
	t.pos++
	if b == '\r' && t.pos < len(t.input) && t.input[t.pos] == '\n' {
		t.pos++
	}
}

func (t *tokenizer) seeFunction(name string) {
	if t.looking {
		for _, f := range t.lookingFor {
			if equalFold(f, name) {
				t.seenSubst = true
			}
		}
	}
}

func (t *tokenizer) skipWhitespace() {
	start := t.pos
space:
	for !t.eof() {
		switch t.input[t.pos] {
		case ' ', '\t':
			t.pos++
		case '\n', '\x0C', '\r':
			t.consumeNewline()
		case '/':
			if !t.startsWith("/*") {
				break space
			}
			t.consumeComment()
		default:
			break space
		}
	}
	if t.pos-start >= tokenLength {
		t.count(start)
	}
}

func (t *tokenizer) skipCDCAndCDO() {
	for !t.eof() {
		switch t.input[t.pos] {
		case ' ', '\t':
			t.pos++
		case '\n', '\x0C', '\r':
			t.consumeNewline()
		case '/':
			if t.startsWith("/*") {
				t.consumeComment()
			} else {
				return
			}
		case '<':
			if t.startsWith("<!--") {
				t.pos += 4
			} else {
				return
			}
		case '-':
			if t.startsWith("-->") {
				t.pos += 3
			} else {
				return
			}
		default:
			return
		}
	}
}

// next returns the next token, or false at the end of the input.
func (t *tokenizer) next() (Token, bool) {
	if t.eof() {
		return Token{}, false
	}
	start := t.pos
	token := t.token()
	t.count(start)
	return token, true
}

// count adds what is between start and the position to the tokens that were read.
func (t *tokenizer) count(start int) {
	t.all.tokens += 1 + (t.pos-start)/tokenLength
	if t.all.tokens > t.all.most {
		panic(tooMuch{tooSlow, t.start + start})
	}
}

func (t *tokenizer) token() Token {
	b := t.input[t.pos]
	switch {
	case b == ' ' || b == '\t':
		return t.consumeWhitespace(false)
	case b == '\n' || b == '\x0C' || b == '\r':
		return t.consumeWhitespace(true)
	case b == '"':
		return t.consumeString(false)
	case b == '#':
		t.pos++
		if t.isIdentStart() {
			return Token{Type: TIDHash, Value: t.consumeName()}
		}
		if !t.eof() && (isDigit(t.input[t.pos]) || t.input[t.pos] == '-') {
			return Token{Type: THash, Value: t.consumeName()}
		}
		return Token{Type: TDelim, Delim: '#'}
	case b == '$':
		if t.startsWith("$=") {
			t.pos += 2
			return Token{Type: TSuffixMatch}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '$'}
	case b == '\'':
		return t.consumeString(true)
	case b == '(':
		t.pos++
		return Token{Type: TParenthesisBlock}
	case b == ')':
		t.pos++
		return Token{Type: TCloseParenthesis}
	case b == '*':
		if t.startsWith("*=") {
			t.pos += 2
			return Token{Type: TSubstringMatch}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '*'}
	case b == '+':
		if (t.hasAtLeast(1) && isDigit(t.byteAt(1))) || (t.hasAtLeast(2) && t.byteAt(1) == '.' && isDigit(t.byteAt(2))) {
			return t.consumeNumeric()
		}
		t.pos++
		return Token{Type: TDelim, Delim: '+'}
	case b == ',':
		t.pos++
		return Token{Type: TComma}
	case b == '-':
		if (t.hasAtLeast(1) && isDigit(t.byteAt(1))) || (t.hasAtLeast(2) && t.byteAt(1) == '.' && isDigit(t.byteAt(2))) {
			return t.consumeNumeric()
		}
		if t.startsWith("-->") {
			t.pos += 3
			return Token{Type: TCDC}
		}
		if t.isIdentStart() {
			return t.consumeIdentLike()
		}
		t.pos++
		return Token{Type: TDelim, Delim: '-'}
	case b == '.':
		if t.hasAtLeast(1) && isDigit(t.byteAt(1)) {
			return t.consumeNumeric()
		}
		t.pos++
		return Token{Type: TDelim, Delim: '.'}
	case b == '/':
		if t.startsWith("/*") {
			return Token{Type: TComment, Value: t.consumeComment()}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '/'}
	case isDigit(b):
		return t.consumeNumeric()
	case b == ':':
		t.pos++
		return Token{Type: TColon}
	case b == ';':
		t.pos++
		return Token{Type: TSemicolon}
	case b == '<':
		if t.startsWith("<!--") {
			t.pos += 4
			return Token{Type: TCDO}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '<'}
	case b == '@':
		t.pos++
		if t.isIdentStart() {
			return Token{Type: TAtKeyword, Value: t.consumeName()}
		}
		return Token{Type: TDelim, Delim: '@'}
	case (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == 0:
		return t.consumeIdentLike()
	case b == '[':
		t.pos++
		return Token{Type: TSquareBracketBlock}
	case b == '\\':
		if !t.hasNewlineAt(1) {
			return t.consumeIdentLike()
		}
		t.pos++
		return Token{Type: TDelim, Delim: '\\'}
	case b == ']':
		t.pos++
		return Token{Type: TCloseSquareBracket}
	case b == '^':
		if t.startsWith("^=") {
			t.pos += 2
			return Token{Type: TPrefixMatch}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '^'}
	case b == '{':
		t.pos++
		return Token{Type: TCurlyBracketBlock}
	case b == '|':
		if t.startsWith("|=") {
			t.pos += 2
			return Token{Type: TDashMatch}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '|'}
	case b == '}':
		t.pos++
		return Token{Type: TCloseCurlyBracket}
	case b == '~':
		if t.startsWith("~=") {
			t.pos += 2
			return Token{Type: TIncludeMatch}
		}
		t.pos++
		return Token{Type: TDelim, Delim: '~'}
	default:
		if b >= 0x80 {
			return t.consumeIdentLike()
		}
		t.pos++
		return Token{Type: TDelim, Delim: rune(b)}
	}
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func (t *tokenizer) consumeWhitespace(newline bool) Token {
	start := t.pos
	if newline {
		t.consumeNewline()
	} else {
		t.pos++
	}
	for !t.eof() {
		switch t.input[t.pos] {
		case ' ', '\t':
			t.pos++
		case '\n', '\x0C', '\r':
			t.consumeNewline()
		default:
			return Token{Type: TWhiteSpace, Value: t.input[start:t.pos]}
		}
	}
	return Token{Type: TWhiteSpace, Value: t.input[start:t.pos]}
}

func (t *tokenizer) consumeComment() string {
	t.pos += 2
	start := t.pos
	for !t.eof() {
		if t.input[t.pos] == '*' {
			end := t.pos
			t.pos++
			if !t.eof() && t.input[t.pos] == '/' {
				t.pos++
				return t.input[start:end]
			}
			continue
		}
		t.pos++
	}
	return t.input[start:]
}

func (t *tokenizer) consumeString(single bool) Token {
	t.pos++
	start := t.pos
	var buf []byte
	for {
		if t.eof() {
			return Token{Type: TQuotedString, Value: t.input[start:]}
		}
		c := t.input[t.pos]
		switch {
		case c == '"' && !single, c == '\'' && single:
			v := t.input[start:t.pos]
			t.pos++
			return Token{Type: TQuotedString, Value: v}
		case c == '\\' || c == 0:
			buf = append([]byte(nil), t.input[start:t.pos]...)
		case c == '\n' || c == '\r' || c == '\x0C':
			return Token{Type: TBadString, Value: t.input[start:t.pos]}
		default:
			t.pos++
			continue
		}
		break
	}
	for !t.eof() {
		c := t.input[t.pos]
		switch c {
		case '\n', '\r', '\x0C':
			return Token{Type: TBadString, Value: string(buf)}
		case '"':
			t.pos++
			if !single {
				return Token{Type: TQuotedString, Value: string(buf)}
			}
		case '\'':
			t.pos++
			if single {
				return Token{Type: TQuotedString, Value: string(buf)}
			}
		case '\\':
			t.pos++
			if !t.eof() {
				switch t.input[t.pos] {
				case '\n', '\x0C', '\r':
					t.consumeNewline()
				default:
					buf = utf8.AppendRune(buf, t.consumeEscape())
				}
			}
			continue
		case 0:
			t.pos++
			buf = append(buf, "\uFFFD"...)
			continue
		default:
			t.pos++
		}
		buf = append(buf, c)
	}
	return Token{Type: TQuotedString, Value: string(buf)}
}

func (t *tokenizer) isIdentStart() bool {
	if t.eof() {
		return false
	}
	b := t.input[t.pos]
	switch {
	case (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == 0:
		return true
	case b == '-':
		if !t.hasAtLeast(1) {
			return false
		}
		c := t.byteAt(1)
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-' || c == '_' || c == 0:
			return true
		case c == '\\':
			return !t.hasNewlineAt(1)
		default:
			return c >= 0x80
		}
	case b == '\\':
		return !t.hasNewlineAt(1)
	default:
		return b >= 0x80
	}
}

func (t *tokenizer) consumeIdentLike() Token {
	value := t.consumeName()
	if !t.eof() && t.input[t.pos] == '(' {
		t.pos++
		if equalFold(value, "url") {
			if tok, ok := t.consumeUnquotedURL(); ok {
				return tok
			}
			return Token{Type: TFunction, Value: value}
		}
		t.seeFunction(value)
		return Token{Type: TFunction, Value: value}
	}
	return Token{Type: TIdent, Value: value}
}

func isNameByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func (t *tokenizer) consumeName() string {
	start := t.pos
	for {
		if t.eof() {
			return t.input[start:]
		}
		b := t.input[t.pos]
		if isNameByte(b) || b >= 0x80 {
			t.pos++
			continue
		}
		if b == '\\' || b == 0 {
			break
		}
		return t.input[start:t.pos]
	}
	buf := append([]byte(nil), t.input[start:t.pos]...)
	for !t.eof() {
		b := t.input[t.pos]
		switch {
		case isNameByte(b) || b >= 0x80:
			t.pos++
			buf = append(buf, b)
		case b == '\\':
			if t.hasNewlineAt(1) {
				return string(buf)
			}
			t.pos++
			buf = utf8.AppendRune(buf, t.consumeEscape())
		case b == 0:
			t.pos++
			buf = append(buf, "\uFFFD"...)
		default:
			return string(buf)
		}
	}
	return string(buf)
}

func hexDigit(b byte) (uint32, bool) {
	switch {
	case b >= '0' && b <= '9':
		return uint32(b - '0'), true
	case b >= 'a' && b <= 'f':
		return uint32(b-'a') + 10, true
	case b >= 'A' && b <= 'F':
		return uint32(b-'A') + 10, true
	}
	return 0, false
}

func (t *tokenizer) consumeHexDigits() (uint32, int) {
	var v uint32
	n := 0
	for n < 6 && !t.eof() {
		d, ok := hexDigit(t.input[t.pos])
		if !ok {
			break
		}
		v = v*16 + d
		n++
		t.pos++
	}
	return v, n
}

func (t *tokenizer) consumeEscape() rune {
	if t.eof() {
		return '\uFFFD'
	}
	b := t.input[t.pos]
	if _, ok := hexDigit(b); ok {
		c, _ := t.consumeHexDigits()
		if !t.eof() {
			switch t.input[t.pos] {
			case ' ', '\t':
				t.pos++
			case '\n', '\x0C', '\r':
				t.consumeNewline()
			}
		}
		if c == 0 || c > utf8.MaxRune || (c >= 0xD800 && c <= 0xDFFF) {
			return '\uFFFD'
		}
		return rune(c)
	}
	if b == 0 {
		t.pos++
		return '\uFFFD'
	}
	r, size := utf8.DecodeRuneInString(t.input[t.pos:])
	t.pos += size
	return r
}

func (t *tokenizer) consumeNumeric() Token {
	hasSign := false
	sign := 1.0
	switch t.input[t.pos] {
	case '-':
		hasSign, sign = true, -1
	case '+':
		hasSign = true
	}
	if hasSign {
		t.pos++
	}
	// The conversions around the products are explained in values.go.
	integral := 0.0
	for !t.eof() && isDigit(t.input[t.pos]) {
		integral = float64(integral*10) + float64(t.input[t.pos]-'0')
		t.pos++
	}
	isInteger := true
	fractional := 0.0
	if t.hasAtLeast(1) && t.input[t.pos] == '.' && isDigit(t.byteAt(1)) {
		isInteger = false
		t.pos++
		factor := 0.1
		for !t.eof() && isDigit(t.input[t.pos]) {
			fractional += float64(float64(t.input[t.pos]-'0') * factor)
			factor *= 0.1
			t.pos++
		}
	}
	value := sign * (integral + fractional)
	if t.hasAtLeast(1) && (t.input[t.pos] == 'e' || t.input[t.pos] == 'E') &&
		(isDigit(t.byteAt(1)) || (t.hasAtLeast(2) && (t.byteAt(1) == '+' || t.byteAt(1) == '-') && isDigit(t.byteAt(2)))) {
		isInteger = false
		t.pos++
		esign := 1.0
		switch t.input[t.pos] {
		case '-':
			esign = -1
			t.pos++
		case '+':
			t.pos++
		}
		exp := 0.0
		for !t.eof() && isDigit(t.input[t.pos]) {
			exp = float64(exp*10) + float64(t.input[t.pos]-'0')
			t.pos++
		}
		value *= powf64(10, esign*exp)
	}
	var intValue int32
	if isInteger {
		switch {
		case value >= 2147483647:
			intValue = 2147483647
		case value <= -2147483648:
			intValue = -2147483648
		default:
			intValue = int32(value)
		}
	}
	if !t.eof() && t.input[t.pos] == '%' {
		t.pos++
		return Token{Type: TPercentage, Num: float32(value / 100), IntValue: intValue, HasInt: isInteger, HasSign: hasSign}
	}
	if t.isIdentStart() {
		unit := t.consumeName()
		return Token{Type: TDimension, Num: float32(value), IntValue: intValue, HasInt: isInteger, HasSign: hasSign, Unit: unit}
	}
	return Token{Type: TNumber, Num: float32(value), IntValue: intValue, HasInt: isInteger, HasSign: hasSign}
}

func (t *tokenizer) consumeUnquotedURL() (Token, bool) {
	start := t.pos
	found := false
	i := t.pos
	for {
		if i >= len(t.input) {
			t.pos = len(t.input)
			break
		}
		b := t.input[i]
		if b == ' ' || b == '\t' || b == '\n' || b == '\x0C' || b == '\r' {
			i++
			continue
		}
		if b == '"' || b == '\'' {
			t.pos = start
			return Token{}, false
		}
		if b == ')' {
			t.pos = i + 1
			break
		}
		t.pos = i
		found = true
		break
	}
	if !found {
		return Token{Type: TUnquotedURL, Value: ""}, true
	}
	return t.consumeUnquotedURLInternal(), true
}

func isNonPrintable(b byte) bool {
	return (b >= 0x01 && b <= 0x08) || b == 0x0B || (b >= 0x0E && b <= 0x1F) || b == 0x7F
}

func (t *tokenizer) consumeUnquotedURLInternal() Token {
	start := t.pos
	for {
		if t.eof() {
			return Token{Type: TUnquotedURL, Value: t.input[start:]}
		}
		b := t.input[t.pos]
		switch {
		case b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\x0C':
			return t.consumeURLEnd(start, t.input[start:t.pos])
		case b == ')':
			v := t.input[start:t.pos]
			t.pos++
			return Token{Type: TUnquotedURL, Value: v}
		case isNonPrintable(b) || b == '"' || b == '\'' || b == '(':
			t.pos++
			return t.consumeBadURL(start)
		case b == '\\' || b == 0:
		default:
			t.pos++
			continue
		}
		break
	}
	buf := append([]byte(nil), t.input[start:t.pos]...)
	for !t.eof() {
		b := t.input[t.pos]
		switch {
		case b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\x0C':
			return t.consumeURLEnd(start, string(buf))
		case b == ')':
			t.pos++
			return Token{Type: TUnquotedURL, Value: string(buf)}
		case isNonPrintable(b) || b == '"' || b == '\'' || b == '(':
			t.pos++
			return t.consumeBadURL(start)
		case b == '\\':
			t.pos++
			if t.hasNewlineAt(0) {
				return t.consumeBadURL(start)
			}
			buf = utf8.AppendRune(buf, t.consumeEscape())
		case b == 0:
			t.pos++
			buf = append(buf, "\uFFFD"...)
		default:
			t.pos++
			buf = append(buf, b)
		}
	}
	return Token{Type: TUnquotedURL, Value: string(buf)}
}

func (t *tokenizer) consumeURLEnd(start int, s string) Token {
	for !t.eof() {
		switch t.input[t.pos] {
		case ')':
			t.pos++
			return Token{Type: TUnquotedURL, Value: s}
		case ' ', '\t':
			t.pos++
		case '\n', '\x0C', '\r':
			t.consumeNewline()
		default:
			t.pos++
			return t.consumeBadURL(start)
		}
	}
	return Token{Type: TUnquotedURL, Value: s}
}

func (t *tokenizer) consumeBadURL(start int) Token {
	for !t.eof() {
		switch t.input[t.pos] {
		case ')':
			v := t.input[start:t.pos]
			t.pos++
			return Token{Type: TBadURL, Value: v}
		case '\\':
			t.pos++
			if !t.eof() && (t.input[t.pos] == ')' || t.input[t.pos] == '\\') {
				t.pos++
			}
		case '\n', '\x0C', '\r':
			t.consumeNewline()
		default:
			t.pos++
		}
	}
	return Token{Type: TBadURL, Value: t.input[start:]}
}
