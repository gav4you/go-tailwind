package tailwind

import (
	"iter"
	"slices"
	"strings"
	"sync"
)

// This file finds what the three patterns of buildExtractorRegexps match, for
// the usual separator ":", without an engine for regular expressions. Such an
// engine takes much longer, above all in minified scripts: they have words with
// thousands of characters, and it reads the rest of the word again at each "[".
//
// Each function says which part of the patterns it matches. As in a regular
// expression, the first way that leads to a match counts, and a longer
// repetition is tried before a shorter one. All parts leave out white space.

// A unitClass is a set of UTF-16 code units, for a character class in the
// patterns.
type unitClass uint8

const (
	unitWord       unitClass = iota // \w
	unitName                        // [\w_-]
	unitUnquoted                    // [^\s"'`]
	unitNoBacktick                  // [^\s`]
	unitVariant                     // [^\s"'`\[\\]
	unitVariant2                    // [^\s`\[\\]
	unitKey                         // [^\s:'"`]
	unitKey2                        // [^\s:'"`\]]
	unitNoBracket                   // [^\s\[\]]
	unitNoOpening                   // [^\s\[]
	unitModifier                    // [^\s'"`\\><$]
	unitModifier2                   // [^\s'"`\\$]
	unitRest                        // [^\s'"`\\$={><]
	unitPlainFirst                  // [^<>"'`\s.(){}[\]#=%$]
	unitPlain                       // [^<>"'`\s(){}[\]#=%$]
	unitPlainLast                   // [^<>"'`\s.(){}[\]#=%:$]
	unitClassCount
)

// unitClasses has a bit for each class that an ASCII unit is in.
var unitClasses = func() (t [128]uint16) {
	for class, not := range [unitClassCount]string{
		unitUnquoted: "\"'`", unitNoBacktick: "`", unitVariant: "\"'`[\\", unitVariant2: "`[\\",
		unitKey: ":'\"`", unitKey2: ":'\"`]", unitNoBracket: "[]", unitNoOpening: "[",
		unitModifier: "'\"`\\><$", unitModifier2: "'\"`\\$", unitRest: "'\"`\\$={><",
		unitPlainFirst: "<>\"'`.(){}[]#=%$", unitPlain: "<>\"'`(){}[]#=%$", unitPlainLast: "<>\"'`.(){}[]#=%:$",
	} {
		for c := range uint16(128) {
			in := strings.IndexByte(not, byte(c)) < 0 && !isJSSpace(c)
			if class := unitClass(class); class <= unitName {
				in = isJSWord(c) || class == unitName && c == '-'
			}
			if in {
				t[c] |= 1 << class
			}
		}
	}
	return t
}()

func (class unitClass) has(c uint16) bool {
	if c < 128 {
		return unitClasses[c]>>class&1 != 0
	}
	return class > unitName
}

// A wordSearch looks for candidates in a word. Many answers are the same at the
// next position, so it keeps the last ones: that makes the time for a long word
// grow with its length, and not with the square of it.
type wordSearch struct {
	in     []uint16
	prefix []uint16

	runs   [unitClassCount]struct{ start, end int } // the last answers of until
	quoted [3]int                                   // the answers of lastQuoted, or unknown
	nested struct{ inner, outer int }               // the answer of lastNested, or unknown

	// These are for one of the two patterns with variants.
	second   bool
	colon    struct{ start, end, at int } // the last answer of lastColon
	endings  endings                      // the last answer of endingsBefore
	variants struct{ first, all int }     // the end of the first and of all variants
	failed   int                          // the last end of variants with no utility after it
}

const unknown = -2

var wordSearches = sync.Pool{New: func() any { return new(wordSearch) }}

// matches goes through what the three patterns match in a word.
func (s *wordSearch) matches(word, prefix string) iter.Seq[string] {
	return func(yield func(string) bool) {
		s.start(word, prefix)
		ascii := isASCII(word)
		for start, end := range s.spans {
			match := ""
			if ascii {
				match = word[start:end]
			} else {
				match = utf16Decode(s.in[start:end])
			}
			if !yield(match) {
				return
			}
		}
	}
}

func (s *wordSearch) start(word, prefix string) {
	s.in = appendUTF16(s.in[:0], word)
	s.prefix = appendUTF16(s.prefix[:0], prefix)
	for i := range s.runs {
		s.runs[i].start, s.runs[i].end = unknown, unknown
	}
	s.quoted = [3]int{unknown, unknown, unknown}
	s.nested.inner = unknown
}

// spans goes through the start and the end of each match.
func (s *wordSearch) spans(yield func(start, end int) bool) {
	for _, s.second = range []bool{false, true} {
		if s.second && !slices.ContainsFunc(s.in, func(c uint16) bool { return c == '"' || c == '\'' || c == '@' }) {
			break // the second pattern finds the same as the first
		}
		s.colon.end, s.endings.end, s.variants.first, s.failed = unknown, unknown, unknown, unknown
		for start := 0; start < len(s.in); {
			end := s.match(start)
			if end < 0 {
				start++
				continue
			}
			if !yield(start, end) {
				return
			}
			start = end
		}
	}
	// [^<>"'`\s.(){}[\]#=%$][^<>"'`\s(){}[\]#=%$]*[^<>"'`\s.(){}[\]#=%:$]
	for start := 0; start < len(s.in); {
		if !unitPlainFirst.has(s.in[start]) {
			start++
			continue
		}
		next := s.until(start+1, unitPlain)
		last := next - 1
		for last > start && !unitPlainLast.has(s.in[last]) {
			last--
		}
		if last > start {
			if !yield(start, last+1) {
				return
			}
			next = last + 1
		}
		start = next
	}
}

// match returns the end of the match from i on, or -1:
//
//	((?=(( VARIANT )+))\2)? !? PREFIX UTILITY
func (s *wordSearch) match(i int) int {
	if end := s.afterVariants(i); end >= 0 && end != s.failed {
		if match := s.withMark(end); match >= 0 {
			return match
		}
		s.failed = end
	}
	return s.withMark(i)
}

// afterVariants returns the end of all variants from i on, or -1.
func (s *wordSearch) afterVariants(i int) int {
	end := s.variant(i)
	if end < 0 {
		return -1
	}
	if end != s.variants.first {
		s.variants.first = end
		for end >= 0 {
			s.variants.all = end
			end = s.variant(end)
		}
	}
	return s.variants.all
}

// variant returns the end of the variant at i, or -1. The first pattern has
//
//	@\[[^\s"'`]+\](\/[^\s"'`]+)?:
//	([^\s"'`\[\\]+-)?\[[^\s"'`]+\]\/[\w_-]+:
//	([^\s"'`\[\\]+-)?\[[^\s"'`]+\]:
//	[^\s"'`\[\\]+:
//
// and the second one
//
//	([^\s"'`\[\\]+-)?\[[^\s`]+\]\/[\w_-]+:
//	([^\s"'`\[\\]+-)?\[[^\s`]+\]:
//	[^\s`\[\\]+:
func (s *wordSearch) variant(i int) int {
	value, name := unitUnquoted, unitVariant
	if s.second {
		value, name = unitNoBacktick, unitVariant2
	}
	if !s.second && s.at(i) == '@' && s.at(i+1) == '[' {
		e := s.endingsBefore(s.until(i+2, value), value)
		if last := max(e.plain, e.slash); last >= i+3 {
			if last == e.slash {
				return e.colon + 1
			}
			return last + 2
		}
	}
	open := s.until(i, unitVariant)
	if s.at(open) == '[' && (open == i || open >= i+2 && s.in[open-1] == '-') {
		e := s.endingsBefore(s.until(open+1, value), value)
		if e.named >= open+2 {
			return e.namedEnd
		}
		if e.plain >= open+2 {
			return e.plain + 2
		}
	}
	if colon := s.lastColon(i, s.until(i, name)); colon > i {
		return colon + 1
	}
	return -1
}

// endings are the last positions of a "]" in a run of units where a variant can
// end, or -1.
type endings struct {
	end             int // of the run
	colon           int // the last ":" in it
	plain           int // of `\]:`
	named, namedEnd int // of `\]\/[\w_-]+:`
	slash           int // of `\]\/`, with a unit and then a ":" somewhere after it
}

// endingsBefore returns the endings in the run of units of a class that ends at
// end.
func (s *wordSearch) endingsBefore(end int, class unitClass) *endings {
	e := &s.endings
	if e.end == end {
		return e
	}
	*e = endings{end, -1, -1, -1, -1, -1}
	for i := end - 1; i >= 0 && class.has(s.in[i]); i-- {
		switch c, next := s.in[i], s.at(i+1); {
		case c == ':':
			e.colon = max(e.colon, i)
		case c == ']' && next == ':':
			e.plain = max(e.plain, i)
		case c == ']' && next == '/':
			if i+3 <= e.colon {
				e.slash = max(e.slash, i)
			}
			if e.named < 0 {
				if name := s.until(i+2, unitName); name > i+2 && s.at(name) == ':' {
					e.named, e.namedEnd = i, name+1
				}
			}
		}
	}
	return e
}

// lastColon returns the last ":" from start to end, or -1.
func (s *wordSearch) lastColon(start, end int) int {
	c := &s.colon
	if c.end != end || start < c.start {
		c.start, c.end, c.at = start, end, end-1
		for c.at >= start && s.in[c.at] != ':' {
			c.at--
		}
		if c.at < start {
			c.at = -1
		}
	}
	return c.at
}

// withMark returns the end of !? and what follows it.
func (s *wordSearch) withMark(i int) int {
	if s.at(i) == '!' {
		if end := s.withPrefix(i + 1); end >= 0 {
			return end
		}
	}
	return s.withPrefix(i)
}

// withPrefix returns the end of (?:-?PREFIX)? and what follows it.
func (s *wordSearch) withPrefix(i int) int {
	if n := len(s.prefix); n > 0 {
		hasPrefix := func(i int) bool { return i+n <= len(s.in) && slices.Equal(s.in[i:i+n], s.prefix) }
		if s.at(i) == '-' && hasPrefix(i+1) {
			if end := s.utility(i + 1 + n); end >= 0 {
				return end
			}
		}
		if hasPrefix(i) {
			if end := s.utility(i + n); end >= 0 {
				return end
			}
		}
	}
	return s.utility(i)
}

// utility returns the end of the utility at i, or -1.
//
//	\[[^\s:'"`]+:[^\s\[\]]+\]
//	\[[^\s:'"`\]]+:[^\s]+?\[[^\s]+\][^\s]+?\]
//	(?:-?(?:\w+)|@(?:\w+)) VALUE?
func (s *wordSearch) utility(i int) int {
	switch s.at(i) {
	case '[':
		if colon := s.until(i+1, unitKey); colon > i+1 && s.at(colon) == ':' {
			if end := s.until(colon+1, unitNoBracket); end > colon+1 && s.at(end) == ']' {
				return end + 1
			}
		}
		if colon := s.until(i+1, unitKey2); colon > i+1 && s.at(colon) == ':' {
			open := s.until(min(colon+2, len(s.in)), unitNoOpening)
			if inner, outer := s.lastNested(); open < len(s.in) && inner >= open+2 {
				return outer + 1
			}
		}
		return -1
	case '-', '@':
		i++
	}
	end := s.until(i, unitWord)
	if end == i {
		return -1
	}
	return s.value(end)
}

// lastNested returns the last two "]" with a unit between them, or -1.
func (s *wordSearch) lastNested() (inner, outer int) {
	n := &s.nested
	if n.inner == unknown {
		n.outer = len(s.in) - 1
		for n.outer >= 0 && s.in[n.outer] != ']' {
			n.outer--
		}
		n.inner = n.outer - 2
		for n.inner >= 0 && s.in[n.inner] != ']' {
			n.inner--
		}
		if n.outer >= n.inner+3 && n.inner >= 0 && s.in[n.outer-1] == ']' {
			n.outer--
		}
		n.inner = max(n.inner, -1)
	}
	return n.inner, n.outer
}

// value returns the end of the value of a utility at i. It can be empty.
//
//	(?: ARBITRARY | [-\/][^\s'"`\\$={><]* )?
func (s *wordSearch) value(i int) int {
	switch s.at(i) {
	case '-':
		if end := s.arbitrary(i); end >= 0 {
			return end
		}
	case '/':
	default:
		return i
	}
	return s.until(i+1, unitRest)
}

// arbitrary returns the end of a value in square brackets, or -1.
//
//	-(?:\w+-)*\['[^\s]+'\] (?![{([]]) (?:\/[^\s'"`\\><$]*)?
//	-(?:\w+-)*\["[^\s]+"\] (?![{([]]) (?:\/[^\s'"`\\><$]*)?
//	-(?:\w+-)*\[`[^\s]+`\] (?![{([]]) (?:\/[^\s'"`\\><$]*)?
//	-(?:\w+-)*\[(?:[^\s\[\]]+\[[^\s\[\]]+\])*[^\s:\[\]]+\] (?![{([]]) (?:\/[^\s'"`\\><$]*)?
//	-(?:\w+-)*\[(?:[^\s\[\]]+\[[^\s\[\]]+\])*[^\s\[\]]+\] (?![{([]]) (?:\/[^\s'"`\\$]*)?
func (s *wordSearch) arbitrary(i int) int {
	open := i + 1
	for {
		end := s.until(open, unitWord)
		if end == open || s.at(end) != '-' {
			break
		}
		open = end + 1
	}
	if s.at(open) != '[' {
		return -1
	}
	if q := s.at(open + 1); q == '\'' || q == '"' || q == '`' {
		if last := s.lastQuoted(q); last >= open+3 {
			return s.modifier(last+2, unitModifier)
		}
	}
	start := open + 1
	for {
		end := s.until(start, unitNoBracket)
		if end == start || end == len(s.in) {
			return -1
		}
		if s.in[end] == ']' {
			if s.opens(end + 1) {
				return -1
			}
			if slices.Contains(s.in[start:end], ':') {
				return s.modifier(end+1, unitModifier2)
			}
			return s.modifier(end+1, unitModifier)
		}
		inner := s.until(end+1, unitNoBracket)
		if inner == end+1 || s.at(inner) != ']' {
			return -1
		}
		start = inner + 1
	}
}

// lastQuoted returns the last position of a quote with a "]" after it at which
// an arbitrary value can end, or -1.
func (s *wordSearch) lastQuoted(quote uint16) int {
	last := &s.quoted[strings.IndexByte("'\"`", byte(quote))]
	if *last == unknown {
		*last = len(s.in) - 1
		for *last >= 0 && (s.in[*last] != quote || s.at(*last+1) != ']' || s.opens(*last+2)) {
			*last--
		}
	}
	return *last
}

// opens matches [{([]]: a bracket that opens, and then a "]".
func (s *wordSearch) opens(i int) bool {
	c := s.at(i)
	return (c == '{' || c == '(' || c == '[') && s.at(i+1) == ']'
}

// modifier returns the end of a modifier at i. There can be none.
func (s *wordSearch) modifier(i int, class unitClass) int {
	if s.at(i) == '/' {
		return s.until(i+1, class)
	}
	return i
}

// until returns the first position from i on with a unit that is not in a class,
// or the end of the word.
func (s *wordSearch) until(i int, class unitClass) int {
	run := &s.runs[class]
	if i < run.start || i > run.end {
		run.start, run.end = i, i
		for run.end < len(s.in) && class.has(s.in[run.end]) {
			run.end++
		}
	}
	return run.end
}

// at returns the unit at a position, or 0 outside of the word.
func (s *wordSearch) at(i int) uint16 {
	if uint(i) < uint(len(s.in)) {
		return s.in[i]
	}
	return 0
}
