// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"fmt"
	"strings"
)

// Run is the whole lightningcss step of Next's Turbopack build: parse with
// error recovery, minify for the targets t and print minified. With
// NextTargets it is what Next 16 does to a CSS module's output. Invalid CSS is
// left out, as browsers do. An error is an *Error: the style sheet is over one
// of the limits, which are far above what real ones need.
func Run(css string, t Targets) (string, error) {
	return transform(strings.TrimPrefix(css, "\ufeff"), 0, t, true, maxOutput(len(css)))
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
	return OptimizeUpTo(0, css, minify, older)
}

// OptimizeUpTo is Optimize for a style sheet that others wrote: it is also an error when
// the CSS gets longer than most bytes, unless that is 0.
func OptimizeUpTo(most int, css string, minify bool, older Browsers) (string, error) {
	targets := Tailwind4Targets
	browsers := targets.Browsers.With(older)
	targets.Browsers = &browsers
	// Rules that come together when nesting is compiled are only merged the
	// second time.
	for range 2 {
		longest := maxOutput(len(css))
		if most > 0 {
			longest = min(longest, most)
		}
		var err error
		if css, err = transform(css, flagCustomMedia|flagDeepCombinator, targets, minify, longest); err != nil {
			return "", err
		}
	}
	// For browsers that only know the media queries of level 3
	return strings.ReplaceAll(css, "@media not (", "@media not all and ("), nil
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
