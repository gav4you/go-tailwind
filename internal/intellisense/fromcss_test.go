package intellisense

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write testdata/fromcss.txt anew")

// TestFromCSS compares the classes for some CSS with those in testdata/fromcss.txt, where the CSS
// is too: after each piece of it are the classes with Tailwind 3 and 4.
func TestFromCSS(t *testing.T) {
	const file = "../../testdata/fromcss.txt"
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	three, four := systems(t)
	var b, css strings.Builder
	n := 0
	lines := strings.SplitAfter(strings.ReplaceAll(string(want), "\r\n", "\n"), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "\t") {
			b.WriteString(line)
			css.WriteString(line)
			continue
		}
		if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "\t") {
			continue
		}
		n++
		with3, with4 := answerOf(three, css.String()), answerOf(four, css.String())
		if with3 == with4 {
			b.WriteString(strings.ReplaceAll(with3, "\t", "\t3 and 4: "))
		} else {
			b.WriteString(strings.ReplaceAll(with3, "\t", "\t3: ") + strings.ReplaceAll(with4, "\t", "\t4: "))
		}
		css.Reset()
	}
	if n < 250 {
		t.Errorf("only %d pieces of CSS", n)
	}
	if b.String() == strings.Join(lines, "") {
		return
	}
	if *update {
		if err := os.WriteFile(file, []byte(b.String()), 0o666); err != nil {
			t.Fatal(err)
		}
		return
	}
	got := strings.SplitAfter(b.String(), "\n")
	for i := range min(len(got), len(lines)) {
		if got[i] != lines[i] {
			t.Fatalf("line %d: got\n%s\nwant\n%s", i+1, strings.Join(got[i:min(i+3, len(got))], ""), strings.Join(lines[i:min(i+3, len(lines))], ""))
		}
	}
	t.Fatal("other lines at the end")
}

// answerOf returns the classes for some CSS, each element in a line of its own.
func answerOf(s *System, css string) string {
	found, ok := s.FromCSS(css)
	if !ok {
		return "\tno CSS\n"
	}
	var b strings.Builder
	for _, e := range found.Elements {
		b.WriteString("\t")
		if e.Selector != "" {
			b.WriteString(e.Selector + ": ")
		}
		for i, f := range e.Classes {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(f.Name)
		}
		b.WriteString("\n")
	}
	for _, note := range found.Notes {
		b.WriteString("\t(" + note + ")\n")
	}
	return b.String()
}

// TestFromCSSOfEachClass gives the CSS of Tailwind's classes back to the search, which has to
// find the same class, or one that does the same.
func TestFromCSSOfEachClass(t *testing.T) {
	three, four := systems(t)
	for _, s := range []*System{three, four} {
		all := s.everything()
		found := 0
		for i := 0; i < len(all); i += 5 { // those next to it have the same name with another number
			k := &all[i]
			var css []string
			for _, set := range k.sets {
				if s.expandsTo(set) {
					css = append(css, set.property+": "+set.value)
				}
			}
			if k.kind != AClass || len(css) == 0 || len(css) < len(k.sets) {
				continue
			}
			found++
			text := strings.Join(css, "; ")
			classes, _ := s.FromCSS(text)
			var does settings
			var names []string
			for _, e := range classes.Elements {
				for _, f := range e.Classes {
					sets, usual := s.settingsOf(s.nested(f.Name))
					if usual != nil {
						sets = usual
					}
					does, names = append(does, sets...), append(append(names, f.Name), f.Same...)
				}
			}
			if slices.ContainsFunc(k.sets, func(set setting) bool { return !slices.Contains(does, set) }) {
				t.Errorf("Tailwind %d: %s for %s, which is %s", s.Version, names, text, k.Name)
			}
		}
		if want := map[int]int{3: 1700, 4: 3700}[s.Version]; found < want {
			t.Errorf("Tailwind %d: only %d classes have CSS that can be given back", s.Version, found)
		}
	}
}

// expandsTo reports whether a setting is a declaration too, and no part of one.
func (s *System) expandsTo(set setting) bool {
	sets, _ := s.expand(set.property, set.value)
	isPart := strings.Contains(set.property, " ") || set.property == "scroll-snap-strictness" ||
		slices.ContainsFunc([]string{"gradient", "translate-", "scale-", "skew-", "ring-", "space-", "divide-"}, func(start string) bool { return strings.HasPrefix(set.property, start) })
	return !isPart && len(sets) == 1 && sets[0] == set
}

// TestFromCSSOfEachVariant does the same for hover:p-4, md:p-4 and so on.
func TestFromCSSOfEachVariant(t *testing.T) {
	three, four := systems(t)
	others := map[string]string{ // which say the same, but for screens that one touches
		"not-odd": "even:p-4", "not-even": "odd:p-4", "has-hover": "has-[:hover]:p-4", "in-hover": "[:where(:hover)_&]:p-4",
	}
	const direction = `:where(:dir(ltr),[dir=ltr],[dir=ltr]_*)`
	for _, d := range []string{"ltr", "rtl"} {
		is := strings.ReplaceAll(direction, "ltr", d)
		others["not-"+d], others["has-"+d] = "[&:not("+is+")]:p-4", "has-["+is+"]:p-4"
		others["in-"+d] = "[:where(" + strings.ReplaceAll(is, "="+d, "='"+d+"'") + ")_&]:p-4"
	}
	for _, s := range []*System{three, four} {
		n := 0
		for _, v := range s.Variants() {
			name := v.Written + s.Separator + "p-4"
			rule := s.Rule(name)
			if v.Arbitrary || rule == "" { // it needs a value
				continue
			}
			n++
			if other := others[v.Written]; other != "" {
				name = other
			}
			classes, _ := s.FromCSS(rule)
			ok := false
			for _, e := range classes.Elements {
				ok = ok || e.Selector == "" && slices.ContainsFunc(e.Classes, func(f Found) bool { return f.Name == name || f.Rule == rule })
			}
			if !ok {
				t.Errorf("Tailwind %d: %s gives %s", s.Version, rule, strings.TrimSpace(answerOf(s, rule)))
			}
		}
		if want := map[int]int{3: 100, 4: 300}[s.Version]; n < want {
			t.Errorf("Tailwind %d: only %d variants", s.Version, n)
		}
	}
}
