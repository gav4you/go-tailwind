package scanner

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// This file is a port of the parts of the Rust library globset that Tailwind's
// scanner uses to match a path with a line of a .gitignore file.

// A token is a part of a glob.
type token struct {
	text string // for plain text
	re   string // the regular expression for it
}

var (
	anyCharacter = token{re: `[^/]`}       // `?`
	anyName      = token{re: `[^/]*`}      // `*`
	anyFolders   = token{re: `(?:/?|.*/)`} // `**/` at the start
	foldersInner = token{re: `(?:/|/.*/)`} // `/**/`
	everything   = token{re: `/.*`}        // `/**` at the end
)

// compileGlob returns a function that tells whether a path matches a glob.
func compileGlob(glob string) (matches func(path string) bool, err error) {
	tokens, err := parseGlob(glob, separators)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 1 && tokens[0] == anyFolders {
		return func(string) bool { return true }, nil
	}
	if matches := simpleGlob(tokens); matches != nil {
		return matches, nil
	}

	expression := strings.Builder{}
	expression.WriteString(`(?s)^`)
	for _, t := range tokens {
		expression.WriteString(t.re)
	}
	expression.WriteString(`$`)
	re, err := regexp.Compile(expression.String())
	if err != nil {
		return nil, err
	}
	text := longestText(tokens)
	return func(path string) bool {
		// Nearly no path has the text, and looking for it takes a hundredth of the time
		return strings.Contains(path, text) && re.MatchString(bytesAsRunes(path))
	}, nil
}

// longestText returns the longest text that every path has that matches.
func longestText(tokens []token) string {
	longest, text := "", ""
	for _, t := range tokens {
		if t.text == "" {
			text = ""
		} else if text += t.text; len(text) > len(longest) {
			longest = text
		}
	}
	return longest
}

// simpleGlob does without a regular expression for a name, for a path, and for
// one with a single `*`. It returns nil for other globs.
func simpleGlob(tokens []token) func(path string) bool {
	anywhere := len(tokens) > 0 && tokens[0] == anyFolders
	if anywhere {
		tokens = tokens[1:]
	}
	parts := []string{""}
	for _, t := range tokens {
		switch {
		case t == anyName && len(parts) == 1:
			parts = append(parts, "")
		case t.text != "":
			parts[len(parts)-1] += t.text
		default:
			return nil
		}
	}

	start := parts[0]
	if len(parts) == 1 {
		if !anywhere {
			return func(path string) bool { return path == start }
		}
		return func(path string) bool {
			rest, ok := strings.CutSuffix(path, start)
			return ok && (rest == "" || rest[len(rest)-1] == '/')
		}
	}

	end := parts[1]
	if anywhere && strings.Contains(start+end, "/") {
		return nil
	}
	return func(path string) bool {
		if anywhere {
			path = path[strings.LastIndexByte(path, '/')+1:]
		}
		rest, ok := strings.CutPrefix(path, start)
		if ok {
			rest, ok = strings.CutSuffix(rest, end)
		}
		return ok && !strings.Contains(rest, "/")
	}
}

// Globs match bytes, not characters: `?` does not match an `é`. Go's regular
// expressions match characters, so each byte is made one.
func bytesAsRunes(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		ascii = ascii && s[i] < utf8.RuneSelf
	}
	if ascii {
		return s
	}
	runes := make([]rune, len(s))
	for i := range runes {
		runes[i] = rune(s[i])
	}
	return string(runes)
}

// quote returns the regular expression for the bytes of a character.
func quote(c rune) string {
	quoted := ""
	for _, b := range []byte(string(c)) {
		quoted += fmt.Sprintf(`\x%02x`, b)
	}
	return quoted
}

// separators are what can be before and after a `**`. On Windows that is also a `\`,
// although it stands before a character that means itself in other places.
const separators = "/" + string(filepath.Separator)

type globParser struct {
	glob       []rune
	pos        int
	separators string

	// The tokens so far. Inside braces each alternative has its own, and
	// groups has the index of the first one of each `{`.
	branches [][]token
	groups   []int

	// There is a `[` without a `]`, so that no other one has one either.
	unclosed bool
}

func parseGlob(glob, separators string) ([]token, error) {
	p := globParser{glob: []rune(glob), branches: [][]token{nil}, separators: separators}
	for p.pos < len(p.glob) {
		c := p.glob[p.pos]
		p.pos++
		switch {
		case c == '?':
			p.push(anyCharacter)
		case c == '*':
			p.star()
		case c == '[' && !p.unclosed:
			if err := p.class(); err != nil {
				return nil, err
			}
		case c == '{':
			p.groups = append(p.groups, len(p.branches))
			p.branches = append(p.branches, nil)
		case c == '}':
			if len(p.groups) == 0 {
				return nil, errors.New("a `}` without a `{`")
			}
			p.alternatives()
		case c == ',' && len(p.groups) > 0:
			p.branches = append(p.branches, nil)
		case c == '\\':
			if p.pos == len(p.glob) {
				return nil, errors.New("a `\\` at the end")
			}
			p.text(p.glob[p.pos])
			p.pos++
		default:
			p.text(c)
		}
	}
	if len(p.groups) > 0 {
		return nil, errors.New("a `{` without a `}`")
	}
	return p.branches[0], nil
}

func (p *globParser) push(t token) {
	branch := &p.branches[len(p.branches)-1]
	*branch = append(*branch, t)
}

func (p *globParser) text(c rune) { p.push(token{text: string(c), re: quote(c)}) }

// next returns the next character, or -1 at the end.
func (p *globParser) next() rune {
	if p.pos == len(p.glob) {
		return -1
	}
	return p.glob[p.pos]
}

// alternatives ends the braces that were opened last.
func (p *globParser) alternatives() {
	first := p.groups[len(p.groups)-1]
	var parts []string
	for _, branch := range p.branches[first:] {
		part := ""
		for _, t := range branch {
			part += t.re
		}
		if part != "" { // `{a,}` is the same as `{a}`
			parts = append(parts, part)
		}
	}
	p.groups = p.groups[:len(p.groups)-1]
	p.branches = p.branches[:first]
	alternation := token{} // for `{}`, so that `{{},a}` is the same as `{a}` too
	if len(parts) > 0 {
		alternation.re = "(?:" + strings.Join(parts, "|") + ")"
	}
	p.push(alternation)
}

// star reads what is after a `*`.
func (p *globParser) star() {
	if p.next() != '*' {
		p.push(anyName)
		return
	}
	previous := rune(-1)
	if p.pos > 1 {
		previous = p.glob[p.pos-2]
	}
	p.pos++

	// A `**` that is not a part of the path by itself is the same as a `*`
	branch := &p.branches[len(p.branches)-1]
	next := p.next()
	isSeparator := func(c rune) bool { return strings.ContainsRune(p.separators, c) }
	if len(*branch) == 0 {
		if !isSeparator(next) && next != -1 {
			p.push(anyName)
			return
		}
		p.push(anyFolders)
		if next != -1 {
			p.pos++
		}
		return
	}
	if !isSeparator(previous) && (len(p.groups) == 0 || previous != ',' && previous != '{') {
		p.push(anyName)
		return
	}
	folders := everything
	switch {
	case isSeparator(next):
		p.pos++
		folders = foldersInner
	case next != -1 && (len(p.groups) == 0 || next != ',' && next != '}'):
		p.push(anyName)
		return
	}

	// It replaces the `/` before it
	if last := &(*branch)[len(*branch)-1]; *last != anyFolders && *last != everything {
		*last = folders
	}
}

// class reads the rest of a `[…]`.
func (p *globParser) class() error {
	start := p.pos
	re := strings.Builder{}
	re.WriteByte('[')
	if c := p.next(); c == '!' || c == '^' {
		re.WriteByte('^')
		p.pos++
	}

	var ranges [][2]rune
	inRange := false
	for first := true; ; first = false {
		c := p.next()
		if c == -1 {
			p.pos = start
			p.unclosed = true
			p.text('[')
			return nil
		}
		p.pos++
		if c == ']' && !first {
			break
		}
		switch {
		case inRange:
			last := &ranges[len(ranges)-1]
			if c < last[0] {
				return fmt.Errorf("the range `%c-%c`", last[0], c)
			}
			last[1] = c
			inRange = false
		case c == '-' && !first:
			inRange = true
		default:
			ranges = append(ranges, [2]rune{c, c})
		}
	}
	if inRange {
		ranges = append(ranges, [2]rune{'-', '-'})
	}

	for _, r := range ranges {
		re.WriteString(quote(r[0]))
		if r[0] != r[1] {
			re.WriteString("-" + quote(r[1]))
		}
	}
	re.WriteByte(']')
	p.push(token{re: re.String()})
	return nil
}
