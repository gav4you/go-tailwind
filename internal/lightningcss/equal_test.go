// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"reflect"
	"testing"
)

// TestEqual: two rules next to each other are joined when their values are equal,
// which is not when they print the same. The expected output is npm lightningcss
// 1.33.0's (node reference/lcss-oracle.cjs).
func TestEqual(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		// joined: the same value, written in another way
		{"same angle",
			".a{rotate:180deg}.b{rotate:.5turn}",
			".a,.b{rotate:180deg}"},
		{"same angle in a gradient",
			".a{background:linear-gradient(90deg, red, blue)}.b{background:linear-gradient(100grad, red, #00f)}",
			".a,.b{background:linear-gradient(90deg,red,#00f)}"},
		{"same angle in an unparsed value",
			".a{rotate:180deg var(--x)}.b{rotate:.5turn var(--x)}",
			".a,.b{rotate:180deg var(--x)}"},
		{"same colour",
			".a{color:red}.b{color:#f00}",
			".a,.b{color:red}"},
		{"zero and minus zero",
			".a{order:0;margin:0px}.b{order:0;margin:-0px}",
			".a,.b{order:0;margin:0}"},

		// kept apart: another value that prints the same
		{"units of zero",
			".a{margin:0px}.b{margin:0em}",
			".a{margin:0}.b{margin:0}"},
		{"seconds and milliseconds",
			".a{transition-duration:1s}.b{transition-duration:1000ms}",
			".a{transition-duration:1s}.b{transition-duration:1s}"},
		{"center and 50%",
			".a{background-position:center}.b{background-position:50% 50%}",
			".a{background-position:50%}.b{background-position:50%}"},
		{"default position",
			".a{clip-path:circle()}.b{clip-path:circle(at 50% 50%)}",
			".a{clip-path:circle()}.b{clip-path:circle()}"},
		{"keyword and curve",
			".a{transition-timing-function:ease}.b{transition-timing-function:cubic-bezier(.25, .1, .25, 1)}",
			".a{transition-timing-function:ease}.b{transition-timing-function:ease}"},
		{"quoted and plain name",
			`.a{animation-name:"x"}.b{animation-name:x}`,
			".a{animation-name:x}.b{animation-name:x}"},
		{"time without a name",
			".a{animation:none}.b{animation:none 1s}",
			".a{animation:none}.b{animation:none}"},
		{"colour of no line",
			".a{text-decoration:none}.b{text-decoration:none red}",
			".a{text-decoration:none}.b{-webkit-text-decoration:none;text-decoration:none}"},
		{"axis of no rotation",
			".a{rotate:0deg}.b{rotate:0deg 0 0 -1}",
			".a{rotate:0deg}.b{rotate:0deg}"},
		{"2D and 3D scale",
			".a{transform:scale(2)}.b{transform:scale3d(2, 2, 1)}",
			".a{transform:scale(2)}.b{transform:scale(2)}"},
		{"whitespace in an unparsed value",
			".a{--x:rgb(1 2 3 / 0)  var(--y)}.b{--x:rgb(1 2 3 / 0) var(--y)}",
			".a{--x:#01020300 var(--y)}.b{--x:#01020300 var(--y)}"},
		{"number and integer in an unparsed value",
			".a{--x:1}.b{--x:1.0}",
			".a{--x:1}.b{--x:1}"},
		{"number beyond the printed digits",
			".a{opacity:.12345678}.b{opacity:.12345679}",
			".a{opacity:.123457}.b{opacity:.123457}"},
		{"missing component",
			".a{color:lab(50% none 0)}.b{color:lab(50% none 0)}",
			".a{color:#777;color:lab(50% none 0)}.b{color:#777;color:lab(50% none 0)}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := safeRun(c.in); got != c.want {
				t.Errorf("\n in:   %s\n want: %s\n got:  %s", c.in, c.want, got)
			}
		})
	}
}

// TestTokensEqual: tokens are compared field by field without reflection when
// they are a declaration's whole value, and with it inside of other values.
// Both have to come to the same result.
func TestTokensEqual(t *testing.T) {
	values := []string{
		"a", "b", "--a", "--b", `"a"`, "'b'", "1", "1.0", "+1", "2", "1%", "1px", "1em", "1x", "2x", "1s", "1000ms", "1foo", "1bar",
		"180deg", ".5turn", "200grad", "90deg", "#abc", "#aabbcc", "#abcg", "red", "rgb(1 2 3)", "rgb(1,2,3)", "lab(1% 2 3)", "lab(1% 2 none)",
		"rgb(1 2 3/var(--a))", "rgb(1 2 3/var(--b))", "rgb(1 2 4/var(--a))", "hsl(1 2% 3%/var(--a))",
		"light-dark(red,blue)", "light-dark(var(--a),blue)", "light-dark(var(--a),red)", "light-dark(blue,var(--a))",
		"url(a)", "url(b)", "var(--a)", "var(--b)", "var(--a,)", "var(--a,b)", "var(--a,180deg)", "var(--a,.5turn)",
		"env(a)", "env(a 1)", "env(a 1 2)", "env(a,b)", "f()", "f(a)", "f(b)", "g(a)", "f(180deg)", "f(.5turn)", "f(1s)", "f(1000ms)",
		"a b", "a,b", "a b c", "(a)", "[a]", "{a}", "+", "-", "/", "!", "",
	}
	lists := make([]TokenList, len(values))
	for i, v := range values {
		l, err := ParseTokenList(NewParser(v))
		if err != nil {
			t.Fatal(v, err)
		}
		lists[i] = l
	}
	equal := 0
	for i, a := range lists {
		for j, b := range lists {
			got, want := tokensEqual(a, b), fieldsEqual(reflect.ValueOf(a), reflect.ValueOf(b))
			if got != want {
				t.Errorf("%q and %q are equal: %v, want %v", values[i], values[j], got, want)
			}
			if got && i < j {
				equal++
			}
		}
	}
	if equal != 7 { // the angles, the colours, and what has such angles in it
		t.Errorf("%d pairs are equal, want 7", equal)
	}
}
