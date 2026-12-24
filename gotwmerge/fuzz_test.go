package gotwmerge

import (
	"slices"
	"strings"
	"testing"
)

// FuzzMerge checks what has to hold for any stylesheet and any list: nothing
// panics, the classes that stay are in their order, and merging them again changes
// nothing.
func FuzzMerge(f *testing.F) {
	for _, css := range []string{
		`@layer utilities{.p-2{padding:.5rem}.p-4{padding:1rem}.hover\:p-2{&:hover{@media (hover:hover){padding:.5rem}}}}`,
		`.a,.b:not(.a){color:red;--tw-x:{a:b};--y:var(--tw-x,var(--z)}@supports (a:b){.a{margin:0 !important}}`,
		`.\32xl\:a\/b::before{content:"}";border:1px solid}/* x *//* y`,
		`.a{margin:var(--tw-x);padding:var(--tw-`,
		`@layer utilities.x{.a{.c &{--tw-a:var(--tw-b)}@keyframes z{to{left:0}}}}.a{font-size:1px;line-height:2`,
	} {
		f.Add(css, "p-2 p-4 a b a")
	}
	f.Fuzz(func(t *testing.T, css, list string) {
		m := New(css)
		list += " " + strings.Join(names(m), " ")
		once := m.Merge(list)
		if twice := m.Merge(once); twice != once {
			t.Errorf("%q became %q, and then %q", list, once, twice)
		}
		words, i := strings.Fields(list), 0
		for word := range strings.FieldsSeq(once) {
			n := slices.Index(words[i:], word)
			if n < 0 {
				t.Fatalf("%q is not in the order of %q", once, list)
			}
			i += n + 1
		}
		gone := len(words) - len(strings.Fields(once))
		if all := m.Explain(list); len(all) != gone {
			t.Errorf("%d classes went, and there are reasons for %d", gone, len(all))
		} else {
			for _, r := range all {
				if len(r.By) == 0 {
					t.Errorf("%q went from %q for nothing", r.Class, list)
				}
			}
		}
	})
}

// names returns the classes of a Merger in alphabetical order.
func names(m *Merger) (all []string) {
	for name := range m.classes {
		if !strings.ContainsAny(name, " \t\n\f\r\v\u0085\u00a0") {
			all = append(all, name)
		}
	}
	slices.Sort(all)
	return all
}
