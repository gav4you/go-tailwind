package jsread

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"testing"
)

func TestParseLayout(t *testing.T) {
	const src = `import a, { b as c } from 'm' // a comment
type T = typeof a
const { d, e: f = 1 } = a, g = [...f, (2)];
f(g, {}).a = d ? 'x' : g.d
export default { a, h() {}, 'i': g[0].d ?? { ...c, }, [a]: (x: T) => x }
let k: ({ [n: string]: 5 }[]) = (d = 3, 4) // read as parameters first
`
	_, layout, err := ParseLayout("a.ts", src)
	if err != nil {
		t.Fatal(err)
	}
	var stmts, exprs, names []string
	for _, s := range layout.Stmts {
		stmts = append(stmts, fmt.Sprintf("%d: %s", len(s.Stmts), src[s.Start:s.End]))
	}
	ranges := slices.SortedFunc(maps.Values(layout.Exprs), func(a, b Range) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(b.End, a.End))
	})
	for _, r := range ranges {
		s := src[r.Start:r.End]
		if r.Prop > 0 {
			s = src[r.Prop:r.Start] + "=> " + s
		}
		if r.Key != "" {
			s += " (" + r.Key + ")"
		}
		exprs = append(exprs, s)
	}
	for _, at := range slices.Sorted(maps.Keys(layout.Names)) {
		names = append(names, layout.Names[at])
	}
	for _, c := range []struct {
		what      string
		got, want []string
	}{
		{"statements", stmts, []string{
			"1: import a, { b as c } from 'm'",
			"0: type T = typeof a",
			"2: const { d, e: f = 1 } = a, g = [...f, (2)];",
			"1: f(g, {}).a = d ? 'x' : g.d",
			"1: export default { a, h() {}, 'i': g[0].d ?? { ...c, }, [a]: (x: T) => x }",
			"1: let k: ({ [n: string]: 5 }[]) = (d = 3, 4)",
		}},
		{"expressions", exprs, []string{
			"1", "a", "[...f, (2)]", "f", "(2)",
			"f(g, {}).a = d ? 'x' : g.d", "g", "{}", "d ? 'x' : g.d", "'x'", "g.d",
			"{ a, h() {}, 'i': g[0].d ?? { ...c, }, [a]: (x: T) => x }",
			"=> a (a)", "=> h() {} (h)", "'i': => g[0].d ?? { ...c, }", "0", "...=> c", "a", "[a]: => (x: T) => x", "x",
			"(d = 3, 4)", "d = 3", "3", "4",
		}},
		{"names", names, []string{
			"import", "a", "b", "as", "c", "from",
			"type", "T", "typeof", "a",
			"const", "d", "f", "a", "g", "f",
			"f", "g", "d", "g",
			"export", "default", "a", "h", "g", "c", "a", "x", "T", "x",
			"let", "k", "n", "string", "d",
		}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.what, c.got, c.want)
		}
	}
}
