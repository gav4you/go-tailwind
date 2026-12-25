// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// nested is n times open, the middle and n times end.
func nested(n int, open, middle, end string) string {
	return strings.Repeat(open, n) + middle + strings.Repeat(end, n)
}

// TestLimits has style sheets that would take all stack, memory or time. Each is
// an error that a program can handle.
func TestLimits(t *testing.T) {
	media := func(n int, query, last string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(strings.ReplaceAll(fmt.Sprintf("@custom-media --m%d %s;\n", i, query), "NEXT", fmt.Sprintf("--m%d", i+1)))
		}
		return b.String() + fmt.Sprintf("@custom-media --m%d %s;\n@media (--m0) { a { top: 0 } }", n, last)
	}
	numbered := func(n int, rule string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(strings.ReplaceAll(rule, "N", fmt.Sprint(i)))
		}
		return b.String()
	}
	const deep = 300_000
	for _, c := range []struct {
		name, css string
		line      int
		want      string
	}{
		{"selectors", "b { top: 0 }\n" + nested(deep, ":not(", "a", ")") + " { top: 0 }", 2, tooDeep},
		{"selectors in a list", nested(deep, ":is(b, ", "a", ")") + " { top: 0 }", 1, tooDeep},
		{"a selector that never ends", strings.Repeat("a:has(", deep), 1, tooDeep},
		{"calc", "a { width: " + nested(deep, "calc(1px + ", "1em", ")") + " }", 1, tooDeep},
		{"min", "a { width: " + nested(deep, "min(1px, ", "1em", ")") + " }", 1, tooDeep},
		{"brackets in calc", "a { width: calc(" + nested(deep, "(", "1em", ")") + ") }", 1, tooDeep},
		{"calc without an end", "a { width: " + strings.Repeat("calc(", deep), 1, tooDeep},
		{"colours", "a { color: " + nested(deep, "color-mix(in srgb, red, ", "blue", ")") + " }", 1, tooDeep},
		{"rules", nested(1100, "a {", "top: 0", "}"), 1, tooDeep},
		{"rules in media queries", nested(deep, "@media print {", "a { top: 0 }", "}"), 1, tooDeep},
		{"media queries", "@media " + nested(deep, "(", "width > 1px", ")") + " { a { top: 0 } }", 1, tooDeep},
		{"supports", "@supports " + nested(deep, "not (", "top: 0", ")") + " { a { top: 0 } }", 1, tooDeep},
		{"custom media queries", media(1100, "(NEXT)", "(width > 1px)"), 1102, tooDeepMedia},
		{"custom media queries that double", media(40, "(NEXT) and (NEXT)", "(width > 1px)"), 42, tooMuchMedia},
		{"selectors that double", "b { top: 0 }\na { " + nested(30, "& & {", "top: 0", "}") + " }", 2, tooMuchCSS},
		{"lists that double", nested(30, "a, b {", "top: 0", "}"), 1, tooMuchCSS},
		{"lists that are split", "b { top: 0 }\n" + nested(30, "a, b::-moz-c {", "top: 0", "}"), 2, tooManyCopies},
		{"lists that are split again", "@media print {\n" + nested(30, "a, b::-moz-c {", "top: 0", "}") + "}\n" +
			strings.Repeat("@media print { d { top: 0 } }\n", 3), 2, tooManyCopies},
		{"a long list that is split", strings.Repeat("a::-moz-b, ", 2000) + "c {" + strings.Repeat("top: 0; d: e;", 1000) + "}", 1, tooManyCopies},
		{"a long list that is split, and a long selector", strings.Repeat("a::-moz-b, ", 1000) + "c {" + strings.Repeat(".d ", 1000) + "{ top: 0 } }", 1, tooManyCopies},
		{"a very long selector", "a { " + strings.Repeat("&", 700_000) + "{ top: 0 } }", 1, tooManyParts},
		{"times that double", "a { rotate: " + nested(20, "atan2(sin(", "x", "), 1)") + " }", 1, tooSlow},
		{"a long name that is read often", "a { rotate: " + nested(10, "atan2(sin(", strings.Repeat("x", 100_000), "), 1)") + " }", 1, tooSlow},
		{"a long comment that is read often", "a { rotate: " + nested(10, "atan2(sin(", "x /*"+strings.Repeat("x", 100_000)+"*/", "), 1)") + " }", 1, tooSlow},
		// Not many for one of these, but all of them count together
		{"times that double in conditions", "b { top: 0 }\n" + numbered(50, "@supports (color: "+nested(16, "light-dark(a ", "bN", ")")+") { a { top: 0 } } "), 2, tooSlow},
		{"times that double in registered properties", "b { top: 0 }\n" + numbered(50, "@property --N { syntax: '*'; inherits: false; initial-value: "+nested(16, "light-dark(a ", "b", ")")+" } "), 2, tooSlow},
		{"sums", "a { width: calc(1px" + strings.Repeat(" + 1em + 1vw", deep*2) + ") }", 1, tooLong},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for name, run := range map[string]func() (string, error){
				"Optimize": func() (string, error) { return Optimize(c.css, true, Browsers{}) },
				"Run":      func() (string, error) { out, err := Run(c.css, NextTargets); return out.CSS, err },
			} {
				if name == "Run" && strings.HasPrefix(c.name, "custom media") {
					continue // Next does not compile them
				}
				_, err := run()
				if e := (*Error)(nil); !errors.As(err, &e) || e.Line != c.line || e.Message != c.want {
					t.Errorf("%s: error %.200v, want line %d: %s", name, err, c.line, c.want)
				}
			}
		})
	}
}

// TestPrefixLimits has rules that are written once for each vendor prefix, with all
// that is in them. So each level of nesting doubles what is in the middle, also when
// that has no selector.
func TestPrefixLimits(t *testing.T) {
	for _, middle := range []string{"top: 0", "@scope {}", "@property --x { syntax: '*'; inherits: false }"} {
		_, err := Optimize("b { top: 0 }\n"+nested(35, "a:fullscreen {", middle, "}"), true, CascadeLayers)
		if e := (*Error)(nil); !errors.As(err, &e) || e.Line != 2 || e.Message != tooMuchCSS {
			t.Errorf("%s: error %.200v, want line 2: %s", middle, err, tooMuchCSS)
		}
	}
}

// TestBelowLimits has what is still fine, and soon done.
func TestBelowLimits(t *testing.T) {
	for _, c := range []struct{ name, css, want string }{
		{"rules", nested(900, "a{", "top:0", "}"), strings.Repeat("a ", 899) + "a{top:0}"},
		{"selectors", nested(900, ":not(", "a", ")") + "{top:0}", nested(900, ":not(", "a", ")") + "{top:0}"},
		{"calc", "a{width:" + nested(900, "calc(1px + ", "1em", ")") + "}", "a{width:calc(900px + 1em)}"},
		// Upstream reads each calc() twice if it can't read the innermost one.
		{"calc with a variable", "a{width:" + nested(400, "calc(1px + ", "var(--a)", ")") + "}", "a{width:" + nested(400, "calc(1px + ", "var(--a)", ")") + "}"},
		{"a value without a type", "a{--a:" + nested(400, "(", "x", ")") + "}", "a{--a:" + nested(400, "(", "x", ")") + "}"},
	} {
		if got, err := Optimize(c.css, true, Browsers{}); err != nil || got != c.want {
			t.Errorf("%s: %.300s, error %v\nwant %.300s", c.name, got, err, c.want)
		}
	}
}
