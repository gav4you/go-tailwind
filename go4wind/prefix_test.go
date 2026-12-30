package go4wind

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestCheckPrefix checks random pages with two prefixes, which has to give the same answers. With
// the prefix tw the variables of the theme look like those that Tailwind's classes set for each
// other: --tw-tracking-tight and --tw-tracking.
func TestCheckPrefix(t *testing.T) {
	t.Parallel()
	r := randomPages{Rand: rand.New(rand.NewPCG(1, 4)), version: 4}
	pages, rules := r.own(t, 400)
	r.css = strings.Join(rules, "\n")
	for range 60 {
		value, _ := r.value("leading")
		pages = append(pages, elem("p", nil, r.field()), r.hovered(), r.focused(), r.scrolling(2), r.dark(), elem("p", []string{"leading-[" + value + "]", "text-sm"}))
		pages = append(pages, elem("main", nil, r.amid(r.text(1+r.IntN(4), false, false), false, false)...))
	}
	c, err := tailwind4.Compile(`@import "tailwindcss"; `+r.css, tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	e := c.Editor()
	isTailwinds := func(class string) bool {
		return e.CSS(class) != nil || strings.HasPrefix(class, "group") || strings.HasPrefix(class, "peer")
	}
	var classRe = regexp.MustCompile(`class="([^"]*)"`)
	answers := map[string][]string{}
	for _, prefix := range []string{"ui", "tw"} {
		o := r.project(t, pages)
		all, err := filepath.Glob(filepath.Join(o.Dir, "pages", "*.html"))
		if err != nil {
			t.Fatal(err)
		}
		change := func(file string, by func(string) string) {
			text, err := os.ReadFile(file)
			if err == nil {
				err = os.WriteFile(file, []byte(by(string(text))), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, page := range all {
			change(page, func(text string) string {
				return classRe.ReplaceAllStringFunc(text, func(list string) string {
					classes := strings.Fields(classRe.FindStringSubmatch(list)[1])
					for i, class := range classes {
						if isTailwinds(class) {
							classes[i] = prefix + ":" + class
						}
					}
					return `class="` + strings.Join(classes, " ") + `"`
				})
			})
		}
		change(o.Input, func(text string) string {
			return strings.Replace(text, ` source(none)`, ` source(none) prefix(`+prefix+`)`, 1)
		})
		res, err := Check(o, CheckOptions{})
		if err != nil {
			t.Fatal(err)
		}
		without := strings.NewReplacer(o.Dir+string(filepath.Separator), "", filepath.ToSlash(o.Dir)+"/", "", prefix+":", "", "--"+prefix+"-", "--")
		for _, p := range res.Problems {
			answers[prefix] = append(answers[prefix], fmt.Sprintf("%s:%d:%d: %s", filepath.Base(p.File), p.Line, p.Column, without.Replace(p.Message)))
		}
	}
	if len(answers["ui"]) < 300 {
		t.Errorf("only %d answers", len(answers["ui"]))
	}
	for _, x := range [][2]string{{"ui", "tw"}, {"tw", "ui"}} {
		only := slices.DeleteFunc(slices.Clone(answers[x[0]]), func(answer string) bool { return slices.Contains(answers[x[1]], answer) })
		if len(only) > 0 {
			t.Errorf("%d answers only with the prefix %s, such as %s", len(only), x[0], only[0])
		}
	}
}
