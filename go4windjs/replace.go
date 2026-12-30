package go4windjs

import (
	"strings"
	"unicode/utf8"

	"github.com/dop251/goja"
)

// This file makes text.replace() quick for the expressions that plugins use most, such as
// /"/g and /\s+/g with another text in place of what they find. goja makes a list of numbers
// of the whole text for each call, and a plugin for icons can have ten calls for each of
// thousands of images.

// simplePattern is what a regular expression finds: a text, or one or more characters.
type simplePattern struct {
	text  string
	chars *[utf8.RuneSelf]bool // in place of text. Others than those of ASCII are not in it
	many  bool                 // for chars: as many as there are
}

type expression struct{ source, flags string }

// setReplace replaces String.prototype.replace.
func (e *engine) setReplace(texts, expressions *goja.Object) {
	slow, _ := goja.AssertFunction(texts.Get("replace"))
	exec, replace := expressions.Get("exec"), expressions.GetSymbol(goja.SymReplace)
	known := map[expression]*simplePattern{}

	// quick returns nil when only goja knows what to do.
	quick := func(c goja.FunctionCall) goja.Value {
		o, ok := c.Argument(0).(*goja.Object)
		if !ok || o.ClassName() != "RegExp" {
			return nil
		}
		text, isASCII := ascii(c.This)
		with, isText := ascii(c.Argument(1))
		if !isASCII || !isText || strings.Contains(with, "$") || o.Get("exec") != exec || o.GetSymbol(goja.SymReplace) != replace {
			return nil
		}
		x := expression{o.Get("source").String(), o.Get("flags").String()}
		p, ok := known[x]
		if !ok {
			if x.flags == "" || x.flags == "g" {
				p = readSimplePattern(x.source)
			}
			known[x] = p
		}
		if p == nil || x.flags == "g" && o.Set("lastIndex", 0) != nil {
			return nil
		}
		if replaced := p.replace(text, with, x.flags == "g"); replaced != text {
			return e.vm.ToValue(replaced)
		}
		return c.This
	}
	e.hide(texts, "replace", e.function("replace", func(c goja.FunctionCall) goja.Value {
		if v := quick(c); v != nil {
			return v
		}
		return e.callAs(c.This, slow, c.Arguments)
	}))
}

// ascii returns a text of JavaScript when all of its characters are those of ASCII.
func ascii(v goja.Value) (text string, ok bool) {
	s, ok := v.(goja.String)
	if !ok {
		return "", false
	}
	text = s.String()
	return text, len(text) == s.Length() // all others take more bytes in Go
}

// readSimplePattern returns nil for an expression that is more than that.
func readSimplePattern(source string) *simplePattern {
	var text strings.Builder
	for rest := source; rest != ""; {
		if rest[0] == '[' || len(rest) > 1 && rest[0] == '\\' && strings.IndexByte("dDsSwW", rest[1]) >= 0 {
			p := &simplePattern{}
			if p.chars, rest = readChars(rest); p.chars == nil || text.Len() > 0 || rest != "" && rest != "+" {
				return nil
			}
			p.many = rest != ""
			return p
		}
		c, after, ok := readChar(rest)
		if !ok || strings.IndexByte("^$.*+?()[]{}|/", rest[0]) >= 0 {
			return nil
		}
		if text.Len() == 0 && after == "+" {
			p := &simplePattern{chars: new([utf8.RuneSelf]bool), many: true}
			p.chars[c] = true
			return p
		}
		text.WriteByte(c)
		rest = after
	}
	if text.Len() == 0 {
		return nil
	}
	return &simplePattern{text: text.String()}
}

// readChar reads a character, which can have a backslash in front.
func readChar(s string) (c byte, rest string, ok bool) {
	c, rest = s[0], s[1:]
	if c == '\\' {
		if rest == "" {
			return 0, "", false
		}
		c, rest = rest[0], rest[1:]
		if i := strings.IndexByte("tnvfr", c); i >= 0 {
			return "\t\n\v\f\r"[i], rest, true
		}
		if isWord(c) {
			return 0, "", false // such as \b, \1 or \u002f
		}
	}
	return c, rest, c < utf8.RuneSelf
}

// readChars reads a set of characters, such as \s or [^a-z].
func readChars(s string) (chars *[utf8.RuneSelf]bool, rest string) {
	chars = new([utf8.RuneSelf]bool)
	named := func(name byte) {
		for c := range byte(utf8.RuneSelf) {
			is := false
			switch name | 0x20 {
			case 'd':
				is = '0' <= c && c <= '9'
			case 's':
				is = c == ' ' || '\t' <= c && c <= '\r'
			case 'w':
				is = isWord(c)
			}
			if is == (name >= 'a') {
				chars[c] = true
			}
		}
	}
	isNamed := func(s string) bool { return len(s) > 1 && s[0] == '\\' && strings.IndexByte("dDsSwW", s[1]) >= 0 }
	if isNamed(s) {
		named(s[1])
		return chars, s[2:]
	}
	rest, isOther := strings.CutPrefix(s[1:], "^")
	for {
		switch {
		case rest == "":
			return nil, ""
		case rest[0] == ']':
			for c := range chars {
				chars[c] = chars[c] != isOther
			}
			return chars, rest[1:]
		case isNamed(rest):
			named(rest[1])
			if rest = rest[2:]; len(rest) > 1 && rest[0] == '-' && rest[1] != ']' {
				return nil, ""
			}
			continue
		}
		first, after, ok := readChar(rest)
		if !ok {
			return nil, ""
		}
		last := first
		if len(after) > 1 && after[0] == '-' && after[1] != ']' {
			if last, after, ok = readChar(after[1:]); !ok || last < first {
				return nil, ""
			}
		}
		for c := int(first); c <= int(last); c++ {
			chars[c] = true
		}
		rest = after
	}
}

// isWord is \w.
func isWord(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// replace replaces what the pattern finds, or only the first of it.
func (p *simplePattern) replace(text, with string, all bool) string {
	if p.text != "" {
		n := 1
		if all {
			n = -1
		}
		return strings.Replace(text, p.text, with, n)
	}
	var b strings.Builder
	from := 0
	for i := 0; i < len(text); i++ {
		if !p.chars[text[i]] {
			continue
		}
		if from == 0 {
			b.Grow(len(text))
		}
		b.WriteString(text[from:i])
		b.WriteString(with)
		for p.many && i+1 < len(text) && p.chars[text[i+1]] {
			i++
		}
		if from = i + 1; !all {
			break
		}
	}
	if from == 0 {
		return text
	}
	b.WriteString(text[from:])
	return b.String()
}
