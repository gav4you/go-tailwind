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
// NextTargets it is what Next 16 does to a CSS module's output.
func Run(css string, t Targets) string {
	s := ParseStylesheet(strings.TrimPrefix(css, "\ufeff"))
	s.Minify(t) // no error without @custom-media, which Next does not have compiled
	return s.ToCSS(true, t)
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
// error is an *Error, and only comes from @custom-media rules.
func Optimize(css string, minify bool) (string, error) {
	// Rules that come together when nesting is compiled are only merged the
	// second time.
	for range 2 {
		s := parseStylesheet(css, flagCustomMedia|flagDeepCombinator)
		if err := s.Minify(Tailwind4Targets); err != nil {
			return "", err
		}
		css = s.ToCSS(minify, Tailwind4Targets)
	}
	// For browsers that only know the media queries of level 3
	return strings.ReplaceAll(css, "@media not (", "@media not all and ("), nil
}

// Error is an error in a style sheet that has no output because of it.
type Error struct {
	Message string // as lightningcss words it
	// Where the rule with the error starts. Both count from 1, and a column
	// is a UTF-16 unit, as in JavaScript.
	Line, Column int
}

func (e *Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message) }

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
