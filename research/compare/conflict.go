package main

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// conflicts prints how often two classes of one attribute set the same
// properties under the same conditions, so that only one of them counts, as in
// class="p-4 p-6". That is what the editor extension warns about. It also
// prints some of them, taken at random.
func conflicts(root, only string, show int) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	type finding struct {
		place string
		pairs []string
	}
	var projects, with, attributes, twice int
	var found []finding
	seen := map[string]bool{}
	for _, j := range jobs {
		if seen[j.Module] {
			continue // the same files as for its other stylesheet
		}
		c, files, err := compile(root, j)
		if err != nil {
			continue
		}
		seen[j.Module] = true
		projects++

		type attribute struct {
			place string
			words []string
		}
		var all []attribute
		names := map[string]bool{}
		for _, file := range files {
			if !markup.MatchString(file) {
				continue
			}
			text, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			src := string(text)
			for _, l := range classfind.Find(file, src) {
				if l.Kind != classfind.Attr || len(l.Words) < 2 {
					continue
				}
				if strings.Contains(src[l.Words[0].Pos:l.Words[len(l.Words)-1].Pos], "{{") {
					continue // {{if .Bad}}text-red-500{{else}}text-green-500{{end}}
				}
				rel, _ := filepath.Rel(filepath.Join(root, j.Dir), file)
				a := attribute{place: fmt.Sprintf("%s %s:%d", j.Module, rel, 1+strings.Count(src[:l.Words[0].Pos], "\n"))}
				for _, w := range l.Words {
					a.words = append(a.words, w.Text)
					names[w.Text] = true
				}
				all = append(all, a)
			}
		}
		css, err := c.Build(slices.Sorted(maps.Keys(names)))
		if err != nil {
			continue
		}
		sets := properties(css)
		before := len(found)
		for _, a := range all {
			attributes++
			same := map[string][]string{} // what classes set → the classes
			repeated := false
			for i, w := range a.words {
				if slices.Contains(a.words[:i], w) {
					repeated = true
				} else if s := sets[w]; s != "" {
					same[s] = append(same[s], w)
				}
			}
			if repeated {
				twice++
			}
			var pairs []string
			for _, classes := range same {
				if len(classes) > 1 {
					pairs = append(pairs, strings.Join(classes, " "))
				}
			}
			if pairs != nil {
				slices.Sort(pairs)
				found = append(found, finding{a.place, pairs})
			}
		}
		if len(found) > before {
			with++
		}
	}
	fmt.Printf("%d projects with %d class attributes of two classes or more\n", projects, attributes)
	fmt.Printf("%d attributes in %d projects have classes that contradict each other, %d have the same class twice\n\n", len(found), with, twice)
	r := rand.New(rand.NewPCG(1, 2))
	r.Shuffle(len(found), func(i, j int) { found[i], found[j] = found[j], found[i] })
	for _, f := range found[:min(show, len(found))] {
		fmt.Printf("%s: %s\n", f.place, strings.Join(f.pairs, " | "))
	}
	return nil
}

var markup = regexp.MustCompile(`(?i)\.(templ|html?|gohtml|tmpl|tpl|gotmpl|jsx|tsx|vue|svelte|astro)$`)

var number = regexp.MustCompile(`#\d+$`) // cssdiff numbers rules with the same selector

// properties says for each class of a version 4 stylesheet what its rules set,
// and under which conditions, in a form that is the same for classes that set
// the same.
func properties(css string) map[string]string {
	rules := map[string][]string{}
	for _, b := range cssdiff.Flatten(css) {
		var class string
		path := strings.Split(number.ReplaceAllString(b.Key, ""), " > ")
		for i, step := range path {
			if strings.HasPrefix(step, ".") {
				class, path[i] = classfind.Unescape(step[1:]), "&"
				break
			}
		}
		if class == "" {
			continue
		}
		var names []string
		for _, line := range strings.FieldsFunc(b.Body, func(r rune) bool { return r == ';' || r == '\n' }) {
			name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok {
				continue
			}
			if strings.Contains(value, "!important") {
				name += "!"
			}
			names = append(names, name)
		}
		slices.Sort(names)
		rules[class] = append(rules[class], strings.Join(path, " > ")+"{"+strings.Join(slices.Compact(names), ";")+"}")
	}
	out := map[string]string{}
	for class, list := range rules {
		slices.Sort(list)
		out[class] = strings.Join(list, "\n")
	}
	return out
}

// compile reads the stylesheet of a version 4 job and finds the files that
// Tailwind looks for class names in.
func compile(root string, j job) (*tailwind4.Compiler, []string, error) {
	dir := filepath.Join(root, j.Dir)
	input := filepath.Join(dir, j.Input)
	css, err := os.ReadFile(input)
	if err != nil {
		return nil, nil, err
	}
	c, err := tailwind4.Compile(string(css), tailwind4.Options{Base: filepath.Dir(input), LoadStylesheet: load, LoadModule: tailwind4.LoadModule})
	if err != nil {
		return nil, nil, err
	}
	sources := append(scanner.Sources(c, dir), tailwind4.Source{Base: filepath.Dir(input), Pattern: filepath.Base(input)})
	files, err := scanner.Files(sources)
	return c, files, err
}

func load(id, base string) (tailwind4.Stylesheet, error) {
	sheet, err := tailwind4.LoadFile(id, base)
	if err != nil {
		return sheet, err
	}
	content, err := os.ReadFile(sheet.Path)
	sheet.Content = string(content)
	return sheet, err
}
