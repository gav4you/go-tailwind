package upgrade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// change is a new text for a part of another.
type change struct {
	span
	text string
}

// splice makes changes in a text. Port of utils/splice-changes-into-string.ts.
func splice(text string, changes []change) string {
	slices.SortStableFunc(changes, func(a, z change) int {
		if a.end != z.end {
			return a.end - z.end
		}
		return a.start - z.start
	})
	var b strings.Builder
	end := 0
	for _, c := range changes {
		if c.start > end {
			b.WriteString(text[end:c.start])
		}
		b.WriteString(c.text)
		end = c.end
	}
	b.WriteString(text[end:])
	return b.String()
}

// template changes the class names in a file that is not a stylesheet, and returns its new
// text. from3 says that the project has Tailwind 3.
func template(u *tailwind4.Upgrader, text, extension string, from3 bool) string {
	var changes []change
	var in *place
	for _, w := range scanner.Words([]byte(text), extension) {
		now := u.Class(w.Text)
		if now == w.Text {
			continue
		}
		if in == nil {
			in = newPlace(text)
		}
		if end := w.Start + len(w.Text); in.isSafe(u, w.Text, w.Start, end, from3) {
			changes = append(changes, change{span{w.Start, end}, now})
		}
	}
	if len(changes) == 0 {
		return text
	}
	return splice(text, changes)
}
