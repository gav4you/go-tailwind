package tailwind

// One path segment of a content glob, matched as picomatch 2.3.2 (MIT)
// matches it with the options fast-glob 3.3.3 passes. segRegex ports the
// parts of lib/parse.js that a segment can reach; the regular expression it
// writes runs on jsregex.go. Not ported, because no content glob needs them:
// quotes, POSIX classes such as [[:alpha:]], and the check that turns
// +(...) and *(...) patterns that could match very slowly into plain text.

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
)

// globSeg matches one name of a path.
type globSeg struct {
	any   bool              // "**": any number of folders
	lit   string            // the name itself, when test is nil
	test  func(string) bool // a segment with wildcards
	empty bool              // it can also match nothing, as !(foo) does
	ends  bool              // a path can end here, whatever segments follow
}

func (s globSeg) match(name string) bool {
	if s.test == nil {
		return s.lit == name
	}
	return s.test(name)
}

// splitGlob splits a pattern into the literal folder (or file) it starts with
// and the segments after that.
func splitGlob(p string) (base string, rest []string) {
	segs := []string{""}
	depth := 0 // a slash in brackets or parentheses doesn't end a segment
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\' && i+1 < len(p):
			segs[len(segs)-1] += p[i : i+2]
			i++
			continue
		case c == '[' && depth == 0 && strings.IndexByte(p[i:], ']') > 0,
			c == '(' && strings.IndexByte(p[i:], ')') > 0:
			depth++
		case c == ']' && depth > 0, c == ')' && depth > 0:
			depth--
		case c == '/' && depth == 0:
			if segs[len(segs)-1] != "" || len(segs) == 1 {
				segs = append(segs, "")
			}
			continue
		}
		segs[len(segs)-1] += p[i : i+1]
	}
	if n := len(segs); n > 1 && segs[n-1] == "" {
		segs = segs[:n-1]
	}
	n := 0
	for n < len(segs) && !startsGlob(segs[n]) {
		n++
	}
	base = unescapeGlob(strings.Join(segs[:n], "/"))
	if n == 1 && segs[0] == "" {
		base = "/"
	}
	for i, s := range segs[n:] {
		if i == 0 || s != "**" || rest[len(rest)-1] != "**" { // **/** is **
			rest = append(rest, s)
		}
	}
	return base, rest
}

// startsGlob reports whether a segment ends the literal start of a pattern
// (isGlobby of glob-parent 6.0.2 with is-glob 4.0.3). As there, a "?" counts
// only after one of ].+) and parentheses count only with a "|" or after one of
// !?*+@, so a route group such as (app) is a plain folder name.
func startsGlob(seg string) bool {
	for i := 0; i < len(seg); i++ {
		switch seg[i] {
		case '\\':
			i++
		case '*', '[', '{':
			return true
		case '?':
			if i > 0 && strings.IndexByte("].+)", seg[i-1]) >= 0 {
				return true
			}
		case '(':
			end := strings.IndexByte(seg[i:], ')')
			if end < 0 || strings.Contains(seg[i:i+end], "|") ||
				i > 0 && strings.IndexByte("!?+@", seg[i-1]) >= 0 {
				return true
			}
		}
	}
	return false
}

func unescapeGlob(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// dynamicSegRe is fast-glob's isDynamicPattern.
var dynamicSegRe = regexp.MustCompile(`[*?\\]|^!|\[[^\[]*\]|(?:^|[^!*+?@])\([^(]*\|[^|]*\)|[!*+?@]\([^(]*\)|\{[^}]*(?:,|\.\.)[^}]*\}`)

// globSpecials are the characters that a segment without wildcards lacks.
const globSpecials = `\*?[](){}!+@|`

// compileSeg compiles a segment. last says that it ends the pattern.
func compileSeg(seg string, dot, last bool) globSeg {
	if seg == "**" {
		return globSeg{any: true}
	}
	if !strings.ContainsAny(seg, globSpecials) {
		return globSeg{lit: seg}
	}
	if tail := seg[1:]; seg[0] == '*' && !strings.ContainsAny(tail, globSpecials) { // *.tsx
		return globSeg{test: func(name string) bool {
			return strings.HasSuffix(name, tail) && (dot || name[0] != '.')
		}}
	}
	re, err := compileJSRegex(segRegex(seg, dot, last))
	if err != nil {
		// picomatch's toRegex matches nothing with an invalid expression
		return globSeg{test: func(string) bool { return false }}
	}
	// A "*" at the start takes at least one character, unless "*" or "(" follows.
	empty := (seg[0] != '*' || seg[1] == '*' || seg[1] == '(') && re.matchesAll("")
	return globSeg{test: re.matchesAll, empty: empty}
}

// canBeNothing reports whether segments can match nothing where a path ends.
// In picomatch a "**" can end the path, and the segment after it is then
// matched with "": a*/**/!(foo) matches the file ab.
func canBeNothing(segs []globSeg) bool {
	for len(segs) > 1 && segs[0].any && segs[1].empty {
		segs = segs[2:]
	}
	return len(segs) == 0 || len(segs) == 1 && segs[0].any
}

// globTok is a token of a segment: its kind is '^' at the start of the
// segment, one of . * ( ) [ for those, and 't' for other text.
type globTok struct {
	kind byte
	out  string
}

// segRegex writes the regular expression for a segment.
func segRegex(seg string, dot, last bool) string {
	const star = `[^/]*?`
	rs := []rune(seg)
	at := func(i int) rune {
		if i < len(rs) {
			return rs[i]
		}
		return 0
	}
	toks := []globTok{{kind: '^'}}
	push := func(kind byte, out string) { toks = append(toks, globTok{kind, out}) }
	type extglob struct {
		op      rune
		parens  int  // how many parentheses were open before it
		hasStar bool // there is a "*" directly in it
	}
	var exts []extglob
	var parens []int // tokens of the open parentheses
	sawStar := func() {
		if len(exts) > 0 {
			exts[len(exts)-1].hasStar = true
		}
	}
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		prev := &toks[len(toks)-1]
		if at(i+1) == '(' && strings.ContainsRune("!?+*", c) &&
			(at(i+2) != '?' || c == '!' && !strings.ContainsRune("!=<:", at(i+3))) &&
			!(c == '?' && prev.kind == '(') {
			if c == '*' {
				sawStar()
			}
			exts = append(exts, extglob{op: c, parens: len(parens)})
			parens = append(parens, len(toks))
			if c == '!' {
				push('(', `(?:(?!(?:`)
			} else {
				push('(', `(?:`)
			}
			i++
			continue
		}
		switch c {
		case '\\':
			i++
			push('t', quoteRegex(at(i)))
		case '(':
			parens = append(parens, len(toks))
			push('(', "(")
		case ')':
			if len(parens) == 0 {
				push('t', `\)`)
				continue
			}
			parens = parens[:len(parens)-1]
			n := len(exts)
			if n == 0 || exts[n-1].parens != len(parens) {
				push(')', ")")
				continue
			}
			ext := exts[n-1]
			exts = exts[:n-1]
			if ext.op != '!' {
				push(')', ")"+string(ext.op))
				continue
			}
			after := string(rs[i+1:])
			switch {
			case last && ext.hasStar && len(after) > 1 && after[0] == '.' && !strings.ContainsAny(after[1:], `\/.`):
				// !(*.stories).tsx: the excluded names end in .tsx as well
				push(')', ")"+segRegex(after, dot, true)+")"+star+")")
			case last && strings.Trim(after, ")") == "":
				push(')', ")$))"+star)
			default:
				push(')', "))"+star+")")
			}
		case '[':
			out, end := segClass(rs, i)
			if end < 0 {
				push('t', `\[`)
				continue
			}
			push('[', out)
			i = end
		case '|':
			push('t', "|")
		case '.':
			if len(parens) > 0 || prev.kind == '^' {
				push('.', `\.`)
			} else {
				push('t', `\.`)
			}
		case '?':
			switch {
			case prev.kind == ')', prev.kind == '(' && strings.ContainsRune("!=:", at(i+1)):
				push('t', "?")
			case prev.kind == '(':
				push('t', `\?`)
			case prev.kind == '^' && !dot:
				push('t', `[^./]`)
			default:
				push('t', `[^/]`)
			}
		case '+':
			if prev.kind == '[' || prev.kind == ')' || len(parens) > 0 && prev.kind != '(' {
				push('t', "+")
			} else {
				push('t', `\+`)
			}
		case '@':
			if at(i+1) != '(' || at(i+2) == '?' {
				push('t', "@")
			}
		case '*':
			sawStar()
			if prev.kind == '*' {
				continue
			}
			if prev.kind == '^' && !dot {
				prev.out += `(?!\.)`
			} else if prev.kind == '.' {
				prev.out += `(?!\.?(?:/|$))(?=.)`
			}
			push('*', star)
		default:
			push('t', quoteRegex(c))
		}
	}
	if len(exts) == 0 {
		for _, i := range parens {
			toks[i].out = `\(`
		}
	}
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.out)
	}
	return b.String()
}

// segClass writes the class that starts at rs[i] and returns where it ends,
// or -1 when there is no "]".
func segClass(rs []rune, i int) (out string, end int) {
	class := "["
	for i++; i < len(rs); i++ {
		c := rs[i]
		if c == ']' && class != "[" && class != "[^" {
			break
		}
		switch {
		case c == '\\' && i+1 < len(rs):
			i++
			class += `\` + string(rs[i])
		case c == '!' && class == "[":
			class += "^"
		case c == '[', c == ']', c == '-' && i+1 < len(rs) && rs[i+1] == ']':
			class += `\` + string(c)
		default:
			class += string(c)
		}
	}
	if i == len(rs) {
		return "", -1
	}
	if strings.ContainsAny(class[1:], `-*+?.^${}(|)[]`) {
		return class + "]", i
	}
	// [slug] is one of its letters or, as in a Next.js route, the name itself
	return `(?:\` + class + `\]|` + class + `])`, i
}

// quoteRegex writes a character that stands for itself.
func quoteRegex(r rune) string {
	if r > 0xffff { // jsregex.go reads UTF-16 units
		hi, lo := utf16.EncodeRune(r)
		return fmt.Sprintf(`\u%04x\u%04x`, hi, lo)
	}
	return regexp.QuoteMeta(string(r))
}

// matchesAll reports whether the expression matches all of s.
func (r *jsRegex) matchesAll(s string) bool {
	st := &reState{in: utf16Encode(s), caps: make([]int, 2*(r.groups+1))}
	for i := range st.caps {
		st.caps[i] = -1
	}
	return r.m(st, 0, func(end int) bool { return end == len(st.in) })
}
