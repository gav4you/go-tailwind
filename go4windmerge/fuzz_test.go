package go4windmerge

import (
	"slices"
	"strings"
	"testing"
)

// FuzzMerge checks what has to hold for any stylesheet and any list: nothing
// panics, the classes that stay are in their order, and merging in steps gives the
// same as merging all at once.
func FuzzMerge(f *testing.F) {
	for _, css := range []string{
		`@layer utilities{.p-2{padding:.5rem}.p-4{padding:1rem}.hover\:p-2{&:hover{@media (hover:hover){padding:.5rem}}}}`,
		`.a,.b:not(.a){color:red;--tw-x:{a:b};--y:var(--tw-x,var(--z)}@supports (a:b){.a{margin:0 !important}}`,
		`.\32xl\:a\/b::before{content:"}";border:1px solid}/* x *//* y`,
		`.a{margin:var(--tw-x);padding:var(--tw-`,
		`@layer utilities.x{.a{.c &{--tw-a:var(--tw-b)}@keyframes z{to{left:0}}}}.a{font-size:1px;line-height:2`,
		`.a{--tw-x:var(--tw-x)}.b{--tw-x:1}`,
		`.a{--tw-x:1;x:var(--tw-x) var(--tw-y)}.b{--tw-y:1;x:var(--tw-x) var(--tw-y)}.c{x:none}.d{--tw-x:2;--tw-y:2;x:var(--tw-x)}`,
	} {
		f.Add(css, "p-2 p-4 a b a", 3)
		f.Add(css, "p-2\u00a0p-4 a\u0085b\va\u3000", 1)
	}
	f.Fuzz(func(t *testing.T, css, list string, at int) {
		m := New(css)
		words := strings.FieldsFunc(list+" "+strings.Join(names(m), " "), isSpace)
		once := m.Merge(words...)
		if twice := m.Merge(once); twice != once {
			t.Errorf("%q became %q, and then %q", words, once, twice)
		}
		if at >= 0 && at < len(words) {
			first, rest := m.Merge(words[:at]...), strings.Join(words[at:], " ")
			if steps := m.Merge(first, rest); steps != once {
				t.Errorf("%q became %q at once, and %q in two steps, after %q", words, once, steps, first)
			}
		}
		i, gone := 0, len(words)
		for word := range strings.FieldsFuncSeq(once, isSpace) {
			n := slices.Index(words[i:], word)
			if n < 0 {
				t.Fatalf("%q is not in the order of %q", once, words)
			}
			i += n + 1
			gone--
		}
		if all := m.Explain(words...); len(all) != gone {
			t.Errorf("%d classes went, and there are reasons for %d", gone, len(all))
		} else {
			for _, r := range all {
				if len(r.By) == 0 {
					t.Errorf("%q went from %q for nothing", r.Class, words)
				}
			}
		}
	})
}

// names returns the classes of a Merger in alphabetical order.
func names(m *Merger) (all []string) {
	for name := range m.classes {
		if strings.Join(strings.Fields(name), "") == name {
			all = append(all, name)
		}
	}
	slices.Sort(all)
	return all
}
