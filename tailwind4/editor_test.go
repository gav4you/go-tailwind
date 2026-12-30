package tailwind4

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestEditorBesideOthers: what an editor shows for a class is what a build makes of it, but
// for what older browsers need. It stays so after somebody asked for shorter names, and it
// changes no build. Tailwind's own language server shows other values for those of an
// @theme inline once it has looked for shorter names.
func TestEditorBesideOthers(t *testing.T) {
	const css = `@import "tailwindcss";
@theme inline { --color-own: var(--own); --spacing-big: 9rem }
@theme { --color-brand: #112233 }
@source not inline("p-3");`
	compile := func() *Compiler {
		c, err := Compile(css, Options{LoadStylesheet: LoadFile, Base: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := compile()
	e := c.Editor()
	classes := []string{"bg-own/50", "hover:p-big", "p-3", "p-[3px]", "nothing"}
	for i, class := range e.Classes() {
		if i%37 == 0 || strings.Contains(class.Name, "own") || strings.Contains(class.Name, "big") {
			classes = append(classes, class.Name)
		}
	}
	shown := func() []string {
		all := make([]string, len(classes))
		for i, class := range classes {
			rules, err := json.Marshal(e.CSS(class))
			if err != nil {
				t.Fatal(err)
			}
			all[i] = string(rules)
		}
		return all
	}
	before := shown()
	for i, want := range []string{
		`[{"type":"rule","selector":".bg-own\\/50","nodes":[{"type":"decl","prop":"background-color","value":"color-mix(in oklab, var(--own) 50%, transparent)"}]}]`,
		`[{"type":"atrule","name":"media","params":"(hover: hover)","nodes":[{"type":"rule","selector":".hover\\:p-big:hover","nodes":[{"type":"decl","prop":"padding","value":"9rem"}]}]}]`,
		`null`, `[{"type":"rule","selector":".p-\\[3px\\]","nodes":[{"type":"decl","prop":"padding","value":"3px"}]}]`, `null`,
	} {
		if before[i] != want {
			t.Errorf("%s: got %s\nwant %s", classes[i], before[i], want)
		}
	}

	// All of them at once are the same too, and next to nothing of that is kept
	kept, most, made, i := len(c.ds.parsed), 0, 0, 0
	e.Once(func() {
		for _, class := range e.Classes() {
			e.CSS(class.Name)
			most, made = max(most, len(c.ds.parsed)), max(made, len(c.ds.compiled))
			if i < len(classes) && i%2 == 0 {
				if rules, _ := json.Marshal(e.CSS(classes[i])); string(rules) != before[i] {
					t.Errorf("%s: got %s\nwith all others: %s", classes[i], before[i], rules)
				}
			}
			i++
		}
	})
	if most > 1100 || made > 3*most || len(c.ds.parsed) != kept || len(c.ds.compiled) > 2*kept || c.ds.keepsFew {
		t.Errorf("it has %d names and %d rules at a time, and keeps %d and %d", most, made, len(c.ds.parsed), len(c.ds.compiled))
	}

	c.Canonicalizer(CanonicalizeOptions{Collapse: true, Rem: 16}).Classes(append([]string{"bg-[var(--own)]", "p-[9rem]", "mt-1", "mb-1"}, classes[:20]...))
	for i, got := range shown() {
		if got != before[i] {
			t.Errorf("%s: got %s\nafter shorter names: %s", classes[i], before[i], got)
		}
	}
	got, err := c.Build([]string{"flex", "p-big", "p-3"})
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := compile().Build([]string{"flex", "p-big", "p-3"}); got != want {
		t.Error(difference(got, want))
	}
}

// TestEditorExcludes: only the stylesheet and a config exclude names. A build notes others, that it
// finds nothing for.
func TestEditorExcludes(t *testing.T) {
	c, err := Compile(`@import "tailwindcss"; @source not inline("p-{1,2}");`, Options{LoadStylesheet: LoadFile, Base: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Build([]string{"card", "flex", "p-1"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"p-1": true, "p-2": true, "p-3": false, "card": false, "flex": false} {
		if got := c.Editor().Excludes(name); got != want {
			t.Errorf("%s is excluded: %v", name, got)
		}
	}
}
