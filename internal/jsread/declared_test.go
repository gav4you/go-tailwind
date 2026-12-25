package jsread

import (
	"strings"
	"testing"
)

// TestDeclaredTwice: a block can declare a name once, unless it does so only with var
// statements and functions.
func TestDeclaredTwice(t *testing.T) {
	for _, src := range []string{
		"var a; var a = 1; function a() {}; function a() {}",
		"const a = 1; { const a = 2; { let a } } for (const a of []) { const a = 3 }",
		"function f(a, b) { var a; function b() {}; { let a, b } }",
		"const f = (a) => { { const a = 1 } }, g = (b) => { var b }",
		"try {} catch (e) { var e; { let e } }",
		"switch (1) { case 1: { let a } default: let a }",
		"class A { a = 1; a() {} } { class A {} }",
		"let a; type a = string; interface a {}",
		"declare const a: string; const a = 1",
		"import { a } from 'x'; const a = 1", // a loader that compiles the file lets that be
		"const { a, b: { c: d } } = x, [e, ...f] = y",
		"const §a§ = 1; const §a§ = 2",
		"let a; var §a§",
		"var a; let §a§ = 1",
		"class A {} const §A§ = 1",
		"const a = 1; §function a() {}§",
		"const [a, b] = x, §{ c: a }§ = y",
		"const §[a, a]§ = x",
		"function f(a) { const §a§ = 1 }",
		"function f({ a: [b] }, ...c) { let §c§ }",
		"const f = async (a) => { §class a {}§ }",
		"try {} catch ({ e }) { let §e§ }",
		"switch (1) { case 1: let a; break; case 2: const §a§ = 1 }",
		"if (1) { let a; { let a, §a§ } }",
	} {
		parts := strings.Split(src, "§")
		_, err := Parse("a.js", strings.Join(parts, ""))
		var got, want string
		if err != nil {
			got = err.Error()
		}
		if n := len(parts); n > 1 { // the last marked place declares the last letter in it twice
			want = `"a" is declared twice`
			if strings.Contains(parts[n-2], "A") {
				want = `"A" is declared twice`
			} else if name := parts[n-2]; len(name) == 1 {
				want = `"` + name + `" is declared twice`
			}
			want = (&Error{File: "a.js", Line: 1, Col: len(strings.Join(parts[:n-2], "")) + 1, Msg: want}).Error()
		}
		if got != want {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
}
