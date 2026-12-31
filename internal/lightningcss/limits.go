// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

// A small style sheet can ask for more memory or time than there is, and a Go
// program that runs out of stack or memory ends, whatever it recovers from. So
// there are limits, far above what real style sheets need. Upstream only has
// one for the values that it does not know.
const (
	// maxDepth is how many brackets can be in each other, and how many custom
	// media queries. Tailwind's own classes need 13.
	maxDepth     = 1000
	tooDeep      = "Brackets are nested more than 1000 levels deep"
	tooDeepMedia = "Custom media queries are nested more than 1000 levels deep"
	// maxTerms is how many terms the sums in a declaration can have. When they
	// are read, each is one level deeper than the one before.
	maxTerms = 1_000_000
	tooLong  = "The sums of a declaration have more than 1000000 terms"
	// maxConditions is how many conditions the custom media queries can stand
	// for in all the places that use them.
	maxConditions = 1_000_000
	tooMuchMedia  = "Custom media queries stand for more than 1000000 conditions"
	tooMuchCSS    = "Nested rules make more than 3 MB of CSS"
	tooManyParts  = "Selectors have more than 500000 parts"
	tooManyCopies = "Lists of selectors make more than 500000 copies of declarations and selectors"
	tooSlow       = "Nested brackets take too long to read"
)

// room is what the limits for the size of a style sheet are multiplied with. Only a test
// changes it: some random style sheets nest rules deeper than anybody does.
var room = 1

// maxOutput is how long the output can be for a style sheet of this size. That
// of real ones is at most six times as long, for the oldest browsers. But without
// nesting, a rule that has & twice gets the selector of the rule around it twice,
// the rule in it four times, and so on. Vendor prefixes do the same.
func maxOutput(size int) int { return room * (3_000_000 + 10*size) }

// maxParts is how many parts the selectors in a style sheet of this size can have, such
// as `.a`, `:hover` or the space between two. They take up to 100 times the memory of
// their text. Real ones have less than one for 6 characters, and 135,000 in 3 MB.
func maxParts(size int) int { return room * (500_000 + size/5) }

// maxCopies is how many rules, declarations and parts of selectors can be copies, for a
// style sheet of this size. A rule with a selector that not all browsers know is split,
// so each part has what was in it. In nested rules these copies multiply.
func maxCopies(size int) int { return room * (500_000 + size/2) }

// maxTokens is how many tokens can be read of a style sheet of this size. Real
// ones need less than two for each character. But some functions are read once
// for each type that they can have, and in each other these times multiply. So
// each time counts.
func maxTokens(size int) int { return room * (5_000_000 + 10*size) }

// tokenLength is after how many bytes a token, or the space before it, counts once
// more: they take as long to read as another one.
const tokenLength = 16

// tooMuch is the panic for a style sheet that is over a limit.
type tooMuch struct {
	message string
	pos     int
}

// transform reads a style sheet, minifies it for the targets, and prints it, up to most
// bytes. An error is an *Error.
func transform(css string, flags parserFlags, t Targets, minify bool, most int) (out Step, skipped []Skipped, err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case tooMuch:
			out, skipped, err = Step{}, nil, errorAt(css, r.pos, r.message)
		default:
			panic(r)
		}
	}()
	s := parseStylesheet(css, flags)
	if err := s.Minify(t); err != nil {
		return Step{}, nil, err
	}
	return s.print(minify, t, most), s.skipped, nil
}
