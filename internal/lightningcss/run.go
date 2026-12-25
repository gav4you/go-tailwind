// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"fmt"
	"slices"
	"strings"
)

// Output is what becomes of a style sheet.
type Output struct {
	CSS string
	// Skipped is what is left out, because it is not valid CSS. Browsers do so too.
	Skipped []Skipped
	// Steps are for a source map: what the style sheet is after each time that it was
	// read and printed. The last one has CSS.
	Steps []Step
}

// Step is what comes out of reading and printing a style sheet once.
type Step struct {
	CSS string
	// Starts has, for the rules in their order, where each starts, and where the rule
	// of the CSS before starts that it is made from. Both are in bytes.
	Starts [][2]int
}

// Run is the whole lightningcss step of Next's Turbopack build: parse with
// error recovery, minify for the targets t and print minified. With
// NextTargets it is what Next 16 does to a CSS module's output. An error is an
// *Error: the style sheet is over one of the limits, which are far above what real
// ones need.
func Run(css string, t Targets) (Output, error) {
	text := strings.TrimPrefix(css, "\ufeff")
	step, skipped, err := transform(text, 0, t, true, maxOutput(len(text)))
	if mark := len(css) - len(text); mark > 0 {
		for i := range skipped {
			skipped[i].Pos += mark
		}
		for i := range step.Starts {
			step.Starts[i][1] += mark
		}
	}
	return Output{step.CSS, skipped, []Step{step}}, err
}

// Tailwind4Targets are the browsers that Tailwind CSS 4 is made for, with what
// it always has compiled for them, and what never.
var Tailwind4Targets = Targets{
	Browsers: &Browsers{Chrome: 111 << 16, Firefox: 128 << 16, IOSSaf: 16<<16 | 4<<8, Safari: 16<<16 | 4<<8},
	Include:  FeatNesting | FeatMediaQueries,
	Exclude:  FeatLogicalProperties | FeatDirSelector | FeatLightDark,
}

// Optimize is the last step of a production build with Tailwind CSS 4:
// optimize() in npm @tailwindcss/node. Tailwind's command does it with --minify,
// or without minifying with --optimize, and its plugins for Vite and PostCSS do
// it when they build for production. Invalid CSS is left out, as browsers do. An
// error is an *Error. It comes from @custom-media rules, or the style sheet is
// over one of the limits, which are far above what real ones need.
//
// The result also works in the browsers in older, as far as lightningcss can see to
// that. Tailwind itself has no such option.
func Optimize(css string, minify bool, older Browsers) (string, error) {
	out, err := OptimizeUpTo(0, css, minify, older)
	return out.CSS, err
}

// OptimizeUpTo is Optimize for a style sheet that others wrote: it is also an error when
// the CSS gets longer than most bytes, unless that is 0.
func OptimizeUpTo(most int, css string, minify bool, older Browsers) (Output, error) {
	targets := Tailwind4Targets
	browsers := targets.Browsers.With(older)
	targets.Browsers = &browsers
	// Rules that come together when nesting is compiled are only merged the
	// second time.
	out := Output{CSS: css}
	for again := range 2 {
		longest := maxOutput(len(out.CSS))
		if most > 0 {
			longest = min(longest, most)
		}
		step, skipped, err := transform(out.CSS, flagCustomMedia|flagDeepCombinator, targets, minify, longest)
		if err != nil {
			return Output{}, err
		}
		if again == 0 {
			out.Skipped = skipped // and not where it is in the output of the first time
		} else {
			// For browsers that only know the media queries of level 3
			step.insert("@media not ", "(", "all and ")
		}
		out.CSS, out.Steps = step.CSS, append(out.Steps, step)
	}
	return out, nil
}

// insert puts a text between two others wherever they follow each other.
func (s *Step) insert(before, after, text string) {
	var places []int // where it is put, in the CSS as it was
	for at := 0; ; {
		i := strings.Index(s.CSS[at:], before+after)
		if i < 0 {
			break
		}
		at += i + len(before)
		places = append(places, at)
	}
	if len(places) == 0 {
		return
	}
	s.CSS = strings.ReplaceAll(s.CSS, before+after, before+text+after)
	for i, start := range s.Starts {
		n, _ := slices.BinarySearch(places, start[0]+1) // of these come before it
		s.Starts[i][0] += n * len(text)
	}
}

// Skipped is a rule or a declaration that is not in the output, because it is not
// valid CSS.
type Skipped struct {
	Pos    int    // where it starts in the style sheet, in bytes
	Text   string // of a declaration, or of a rule up to its block
	IsRule bool
	// IsLateImport is set for an @import that is only not valid because of the rules
	// before it.
	IsLateImport bool
	// Lost are the properties of the declarations before it in the same rule. They
	// are not in the output either, although browsers read them.
	Lost []string
}

// skip notes that the parser leaves out what starts at pos, and these declarations
// with it. The parser is after it now.
func (p *Parser) skip(pos int, lost DeclarationBlock) {
	t := p.t
	for n := len(t.skipped); n > 0 && t.skipped[n-1].Pos >= pos; n-- {
		t.skipped = t.skipped[:n-1] // which was in it
	}
	head := NewParser(t.input[pos:])
	ParseUntilBefore(head, DelimCurlyBracketBlock|DelimSemicolon|closeCurly, func(*Parser) (struct{}, error) { return struct{}{}, nil })
	next, _ := head.nextByte()
	text := strings.TrimSpace(head.SliceFrom(0))
	var names []string
	for _, list := range [][]Property{lost.Normal, lost.Important} {
		for _, d := range list {
			names = append(names, d.ID.Prefix.String()+d.ID.name())
		}
	}
	t.skipped = append(t.skipped, Skipped{Pos: pos, Text: text, IsRule: next == '{' || strings.HasPrefix(text, "@"), Lost: names})
}

// Error is an error in a style sheet that has no output because of it.
type Error struct {
	Message string // as lightningcss words it, if it has this error
	// Where the rule with the error starts. Both count from 1, and a column
	// is a UTF-16 unit, as in JavaScript. An error of the second time that
	// Optimize runs is somewhere in the output of the first time.
	Line, Column int
	Text         string // of the line
}

func (e *Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message) }

// errorAt is an error at a position in css.
func errorAt(css string, pos int, message string) *Error {
	line, column := location(css, pos)
	start := strings.LastIndexAny(css[:pos], "\r\n\f") + 1
	text := css[start:]
	if end := strings.IndexAny(text, "\r\n\f"); end >= 0 {
		text = text[:end]
	}
	return &Error{message, line, column, strings.TrimSpace(text)}
}

// location returns the line and the column of a position in css.
func location(css string, pos int) (line, column int) {
	line, start := 1, 0
	for i := 0; i < pos; i++ {
		switch css[i] {
		case '\r':
			if i+1 < pos && css[i+1] == '\n' {
				i++
			}
			line, start = line+1, i+1
		case '\n', '\f':
			line, start = line+1, i+1
		}
	}
	column = 1
	for _, r := range css[start:pos] {
		column++
		if r > 0xffff {
			column++
		}
	}
	return line, column
}
