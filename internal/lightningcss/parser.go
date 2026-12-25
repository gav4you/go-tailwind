// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the Parser of cssparser 0.37.0 (src/parser.rs, Copyright The
// Servo Project Developers, MPL-2.0). See licenses/cssparser.txt.

package lightningcss

import (
	"fmt"
	"math"
)

func powf64(a, b float64) float64 { return math.Pow(a, b) }

type blockType uint8

const (
	blockNone blockType = iota
	blockParen
	blockSquare
	blockCurly
)

func openingBlock(t Token) blockType {
	switch t.Type {
	case TFunction, TParenthesisBlock:
		return blockParen
	case TSquareBracketBlock:
		return blockSquare
	case TCurlyBracketBlock:
		return blockCurly
	}
	return blockNone
}

func closingBlock(t Token) blockType {
	switch t.Type {
	case TCloseParenthesis:
		return blockParen
	case TCloseSquareBracket:
		return blockSquare
	case TCloseCurlyBracket:
		return blockCurly
	}
	return blockNone
}

// Delimiters is cssparser's Delimiters bit set.
type Delimiters uint8

const (
	DelimNone              Delimiters = 0
	DelimCurlyBracketBlock Delimiters = 1 << 1
	DelimSemicolon         Delimiters = 1 << 2
	DelimBang              Delimiters = 1 << 3
	DelimComma             Delimiters = 1 << 4
	closeCurly             Delimiters = 1 << 5
	closeSquare            Delimiters = 1 << 6
	closeParen             Delimiters = 1 << 7
)

func delimFromByte(b byte, ok bool) Delimiters {
	if !ok {
		return 0
	}
	switch b {
	case ';':
		return DelimSemicolon
	case '!':
		return DelimBang
	case ',':
		return DelimComma
	case '{':
		return DelimCurlyBracketBlock
	case '}':
		return closeCurly
	case ']':
		return closeSquare
	case ')':
		return closeParen
	}
	return 0
}

func (d Delimiters) contains(o Delimiters) bool { return d&o != 0 }

// ErrKind classifies parse errors.
type ErrKind uint8

const (
	ErrEndOfInput ErrKind = iota
	ErrUnexpectedToken
	ErrCustom
)

// ParseError is a parse failure (cssparser BasicParseError / ParseError).
type ParseError struct {
	Kind  ErrKind
	Token Token
	Msg   string
}

func (e *ParseError) Error() string {
	switch e.Kind {
	case ErrEndOfInput:
		return "unexpected end of input"
	case ErrUnexpectedToken:
		return fmt.Sprintf("unexpected token %v", e.Token)
	}
	return e.Msg
}

func errUnexpected(t Token) error { return &ParseError{Kind: ErrUnexpectedToken, Token: t} }
func errCustom(msg string) error  { return &ParseError{Kind: ErrCustom, Msg: msg} }
func isEOFErr(err error) bool     { pe, ok := err.(*ParseError); return ok && pe.Kind == ErrEndOfInput }

var (
	// errEOF is one value, because every block and every value ends with it.
	errEOF          error = &ParseError{Kind: ErrEndOfInput}
	errInvalidValue       = errCustom("invalid value")
	// errBadDeclaration: a rule that starts as a custom property does. It does
	// not count as the rule after which @import is invalid.
	errBadDeclaration = errCustom("bad declaration")
	// errLateImport: browsers pass over an @import after other rules.
	errLateImport = errCustom("late @import")
)

// ParserState is a saved parser position.
type ParserState struct {
	pos       int
	atStartOf blockType
}

// parserFlags is ParserFlags: syntax that is not part of CSS, or not yet.
type parserFlags uint8

const (
	// flagCustomMedia reads @custom-media rules.
	flagCustomMedia parserFlags = 1 << iota
	// flagDeepCombinator reads >>> and /deep/ in selectors, which Vue and
	// Angular use.
	flagDeepCombinator
)

// Parser is cssparser's Parser: a view on a shared tokenizer that stops at
// its delimiters and treats blocks as single units.
type Parser struct {
	t          *tokenizer
	atStartOf  blockType
	stopBefore Delimiters
	depth      int // of the block that it reads
}

// NewParser returns a parser over input.
func NewParser(input string) *Parser {
	return &Parser{t: &tokenizer{input: input, all: &reading{most: maxTokens(len(input))}}}
}

// again returns a parser over a part of what this one is over.
func (p *Parser) again(start, end int) *Parser {
	return &Parser{t: &tokenizer{input: p.t.input[start:end], start: p.t.start + start, all: p.t.all}}
}

func (p *Parser) State() ParserState         { return ParserState{pos: p.t.pos, atStartOf: p.atStartOf} }
func (p *Parser) Reset(s ParserState)        { p.t.pos = s.pos; p.atStartOf = s.atStartOf }
func (p *Parser) Position() int              { return p.t.pos }
func (p *Parser) SliceFrom(start int) string { return p.t.input[start:p.t.pos] }
func (p *Parser) Slice(a, b int) string      { return p.t.input[a:b] }

func (p *Parser) LookForSubstitution(fns ...string) {
	p.t.lookingFor = fns
	p.t.looking = true
	p.t.seenSubst = false
}

func (p *Parser) SeenSubstitution() bool {
	seen := p.t.seenSubst
	p.t.looking = false
	p.t.seenSubst = false
	return seen
}

func consumeUntilEndOfBlock(bt blockType, t *tokenizer) {
	stack := []blockType{bt}
	for {
		tok, ok := t.next()
		if !ok {
			return
		}
		if b := closingBlock(tok); b != blockNone && stack[len(stack)-1] == b {
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return
			}
		}
		if b := openingBlock(tok); b != blockNone {
			stack = append(stack, b)
		}
	}
}

func (p *Parser) SkipWhitespace() {
	if p.atStartOf != blockNone {
		bt := p.atStartOf
		p.atStartOf = blockNone
		consumeUntilEndOfBlock(bt, p.t)
	}
	p.t.skipWhitespace()
}

func (p *Parser) skipCDCAndCDO() {
	if p.atStartOf != blockNone {
		bt := p.atStartOf
		p.atStartOf = blockNone
		consumeUntilEndOfBlock(bt, p.t)
	}
	p.t.skipCDCAndCDO()
}

// nextByte is the next input byte, unless it is one of the delimiters.
func (p *Parser) nextByte() (byte, bool) {
	b, ok := p.t.nextByte()
	if p.stopBefore.contains(delimFromByte(b, ok)) {
		return 0, false
	}
	return b, ok
}

// NextIncludingWhitespaceAndComments returns the next token.
func (p *Parser) NextIncludingWhitespaceAndComments() (Token, error) {
	if p.atStartOf != blockNone {
		bt := p.atStartOf
		p.atStartOf = blockNone
		consumeUntilEndOfBlock(bt, p.t)
	}
	b, ok := p.t.nextByte()
	if p.stopBefore.contains(delimFromByte(b, ok)) {
		return Token{}, errEOF
	}
	tok, ok := p.t.next()
	if !ok {
		return Token{}, errEOF
	}
	if bt := openingBlock(tok); bt != blockNone {
		p.atStartOf = bt
	}
	return tok, nil
}

// NextIncludingWhitespace skips comments only.
func (p *Parser) NextIncludingWhitespace() (Token, error) {
	for {
		tok, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return tok, err
		}
		if tok.Type != TComment {
			return tok, nil
		}
	}
}

// Next skips whitespace and comments.
func (p *Parser) Next() (Token, error) {
	p.SkipWhitespace()
	return p.NextIncludingWhitespaceAndComments()
}

// TryParse runs f and rewinds the parser if it fails.
func TryParse[T any](p *Parser, f func(*Parser) (T, error)) (T, error) {
	s := p.State()
	v, err := f(p)
	if err != nil {
		p.Reset(s)
	}
	return v, err
}

// Try runs f and rewinds the parser if it fails.
func (p *Parser) Try(f func(*Parser) error) error {
	s := p.State()
	err := f(p)
	if err != nil {
		p.Reset(s)
	}
	return err
}

func (p *Parser) ExpectExhausted() error {
	s := p.State()
	tok, err := p.Next()
	var res error
	if err == nil {
		res = errUnexpected(tok)
	}
	p.Reset(s)
	return res
}

func (p *Parser) IsExhausted() bool { return p.ExpectExhausted() == nil }

func ParseEntirely[T any](p *Parser, f func(*Parser) (T, error)) (T, error) {
	v, err := f(p)
	if err != nil {
		return v, err
	}
	if err := p.ExpectExhausted(); err != nil {
		var zero T
		return zero, err
	}
	return v, nil
}

// ParseNestedBlock parses the contents of the block just opened.
func ParseNestedBlock[T any](p *Parser, f func(*Parser) (T, error)) (T, error) {
	bt := p.atStartOf
	if bt == blockNone {
		panic("ParseNestedBlock without an open block")
	}
	p.atStartOf = blockNone
	var closing Delimiters
	switch bt {
	case blockCurly:
		closing = closeCurly
	case blockSquare:
		closing = closeSquare
	default:
		closing = closeParen
	}
	nested := &Parser{t: p.t, stopBefore: closing, depth: p.depth + 1}
	if nested.depth > maxDepth {
		panic(tooMuch{tooDeep, p.t.place()})
	}
	v, err := ParseEntirely(nested, f)
	if nested.atStartOf != blockNone {
		consumeUntilEndOfBlock(nested.atStartOf, p.t)
	}
	consumeUntilEndOfBlock(bt, p.t)
	return v, err
}

// ParseUntilBefore parses up to (not including) one of delimiters.
func ParseUntilBefore[T any](p *Parser, delims Delimiters, f func(*Parser) (T, error)) (T, error) {
	d := p.until(delims)
	v, err := ParseEntirely(d, f)
	d.skipToEnd()
	return v, err
}

// until returns a parser for what is before one of delimiters. p goes on where
// that one stops.
func (p *Parser) until(delims Delimiters) *Parser {
	d := &Parser{t: p.t, atStartOf: p.atStartOf, stopBefore: p.stopBefore | delims, depth: p.depth}
	p.atStartOf = blockNone
	return d
}

// skipToEnd goes to the delimiter at which the parser stops.
func (p *Parser) skipToEnd() {
	if p.atStartOf != blockNone {
		consumeUntilEndOfBlock(p.atStartOf, p.t)
		p.atStartOf = blockNone
	}
	for {
		b, ok := p.t.nextByte()
		if p.stopBefore.contains(delimFromByte(b, ok)) {
			return
		}
		tok, ok := p.t.next()
		if !ok {
			return
		}
		if bt := openingBlock(tok); bt != blockNone {
			consumeUntilEndOfBlock(bt, p.t)
		}
	}
}

// ParseUntilAfter parses up to and including one of delimiters.
func ParseUntilAfter[T any](p *Parser, delims Delimiters, f func(*Parser) (T, error)) (T, error) {
	v, err := ParseUntilBefore(p, delims, f)
	p.skipDelimiter()
	return v, err
}

// tryUntilAfter is ParseUntilAfter for a caller that goes back to the start if
// there is an error, so that nothing has to be skipped then. In a block that has
// a block in it, and so on, that would be most of the time.
func tryUntilAfter[T any](p *Parser, delims Delimiters, f func(*Parser) (T, error)) (T, error) {
	d := p.until(delims)
	v, err := ParseEntirely(d, f)
	if err == nil {
		d.skipToEnd()
		p.skipDelimiter()
	}
	return v, err
}

// skipDelimiter goes past the delimiter that is next, if it isn't one of those at
// which the parser stops.
func (p *Parser) skipDelimiter() {
	b, ok := p.t.nextByte()
	if ok && !p.stopBefore.contains(delimFromByte(b, ok)) {
		p.t.pos++
		if b == '{' {
			consumeUntilEndOfBlock(blockCurly, p.t)
		}
	}
}

// ParseCommaSeparated parses a comma separated list.
func ParseCommaSeparated[T any](p *Parser, f func(*Parser) (T, error)) ([]T, error) {
	return parseCommaSeparatedInternal(p, f, false)
}

func ParseCommaSeparatedIgnoringErrors[T any](p *Parser, f func(*Parser) (T, error)) []T {
	v, _ := parseCommaSeparatedInternal(p, f, true)
	return v
}

func parseCommaSeparatedInternal[T any](p *Parser, f func(*Parser) (T, error), ignore bool) ([]T, error) {
	var values []T
	for {
		p.SkipWhitespace()
		v, err := ParseUntilBefore(p, DelimComma, f)
		if err == nil {
			values = append(values, v)
		} else if !ignore {
			return nil, err
		}
		tok, err := p.Next()
		if err != nil {
			return values, nil
		}
		if tok.Type != TComma {
			panic("ParseCommaSeparated: unreachable")
		}
	}
}

// expect helpers

func (p *Parser) ExpectIdent() (string, error) {
	t, err := p.Next()
	if err != nil {
		return "", err
	}
	if t.Type != TIdent {
		return "", errUnexpected(t)
	}
	return t.Value, nil
}

// toLower is to_ascii_lowercase. strings.ToLower would also change letters
// outside ASCII, some of them to ASCII ones (the Kelvin sign to k).
func toLower(s string) string {
	for i := 0; i < len(s); i++ {
		if 'A' <= s[i] && s[i] <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if 'A' <= b[i] && b[i] <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// equalFold is eq_ignore_ascii_case.
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			x, y := a[i]|0x20, b[i]|0x20
			if x != y || x < 'a' || 'z' < x {
				return false
			}
		}
	}
	return true
}

// keywordIn is the keyword, in lower case, that parse_string finds in the
// value of a name or a string: upstream reads that value as CSS again, so
// spaces and comments that were escaped or quoted do not count. It is empty
// when the value is not one identifier.
func keywordIn(value string) string {
	for i := 0; i < len(value); i++ {
		if c := value[i]; c != '-' && (c < 'a' || 'z' < c) {
			p := NewParser(value)
			id, err := p.ExpectIdent()
			if err != nil || !p.IsExhausted() {
				return ""
			}
			return toLower(id)
		}
	}
	return value
}

func (p *Parser) ExpectIdentMatching(s string) error {
	t, err := p.Next()
	if err != nil {
		return err
	}
	if t.Type != TIdent || !equalFold(t.Value, s) {
		return errUnexpected(t)
	}
	return nil
}

func (p *Parser) ExpectString() (string, error) {
	t, err := p.Next()
	if err != nil {
		return "", err
	}
	if t.Type != TQuotedString {
		return "", errUnexpected(t)
	}
	return t.Value, nil
}

func (p *Parser) ExpectIdentOrString() (string, error) {
	t, err := p.Next()
	if err != nil {
		return "", err
	}
	if t.Type != TIdent && t.Type != TQuotedString {
		return "", errUnexpected(t)
	}
	return t.Value, nil
}

func (p *Parser) ExpectURL() (string, error) {
	t, err := p.Next()
	if err != nil {
		return "", err
	}
	switch {
	case t.Type == TUnquotedURL:
		return t.Value, nil
	case t.Type == TFunction && equalFold(t.Value, "url"):
		return ParseNestedBlock(p, func(p *Parser) (string, error) { return p.ExpectString() })
	}
	return "", errUnexpected(t)
}

func (p *Parser) ExpectURLOrString() (string, error) {
	t, err := p.Next()
	if err != nil {
		return "", err
	}
	switch {
	case t.Type == TUnquotedURL || t.Type == TQuotedString:
		return t.Value, nil
	case t.Type == TFunction && equalFold(t.Value, "url"):
		return ParseNestedBlock(p, func(p *Parser) (string, error) { return p.ExpectString() })
	}
	return "", errUnexpected(t)
}

func (p *Parser) ExpectNumber() (float32, error) {
	t, err := p.Next()
	if err != nil {
		return 0, err
	}
	if t.Type != TNumber {
		return 0, errUnexpected(t)
	}
	return t.Num, nil
}

func (p *Parser) ExpectInteger() (int32, error) {
	t, err := p.Next()
	if err != nil {
		return 0, err
	}
	if t.Type != TNumber || !t.HasInt {
		return 0, errUnexpected(t)
	}
	return t.IntValue, nil
}

func (p *Parser) ExpectPercentage() (float32, error) {
	t, err := p.Next()
	if err != nil {
		return 0, err
	}
	if t.Type != TPercentage {
		return 0, errUnexpected(t)
	}
	return t.Num, nil
}

func (p *Parser) expectType(tt TokenType) error {
	t, err := p.Next()
	if err != nil {
		return err
	}
	if t.Type != tt {
		return errUnexpected(t)
	}
	return nil
}

func (p *Parser) ExpectColon() error     { return p.expectType(TColon) }
func (p *Parser) ExpectSemicolon() error { return p.expectType(TSemicolon) }
func (p *Parser) ExpectComma() error     { return p.expectType(TComma) }
func (p *Parser) ExpectCurlyBracketBlock() error {
	return p.expectType(TCurlyBracketBlock)
}
func (p *Parser) ExpectSquareBracketBlock() error {
	return p.expectType(TSquareBracketBlock)
}
func (p *Parser) ExpectParenthesisBlock() error {
	return p.expectType(TParenthesisBlock)
}

func (p *Parser) ExpectDelim(c rune) error {
	t, err := p.Next()
	if err != nil {
		return err
	}
	if t.Type != TDelim || t.Delim != c {
		return errUnexpected(t)
	}
	return nil
}

func (p *Parser) ExpectFunction() (string, error) {
	t, err := p.Next()
	if err != nil {
		return "", err
	}
	if t.Type != TFunction {
		return "", errUnexpected(t)
	}
	return t.Value, nil
}

func (p *Parser) ExpectFunctionMatching(name string) error {
	t, err := p.Next()
	if err != nil {
		return err
	}
	if t.Type != TFunction || !equalFold(t.Value, name) {
		return errUnexpected(t)
	}
	return nil
}

func (p *Parser) ExpectWhitespace() (string, error) {
	t, err := p.NextIncludingWhitespace()
	if err != nil {
		return "", err
	}
	if t.Type != TWhiteSpace {
		return "", errUnexpected(t)
	}
	return t.Value, nil
}

func (p *Parser) ExpectNoErrorToken() error {
	for {
		t, err := p.NextIncludingWhitespaceAndComments()
		if err != nil {
			return nil
		}
		switch t.Type {
		case TFunction, TParenthesisBlock, TSquareBracketBlock, TCurlyBracketBlock:
			if _, err := ParseNestedBlock(p, func(p *Parser) (struct{}, error) { return struct{}{}, p.ExpectNoErrorToken() }); err != nil {
				return err
			}
		default:
			if t.isParseError() {
				return errUnexpected(t)
			}
		}
	}
}
