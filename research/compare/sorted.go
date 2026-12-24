package main

import (
	"bufio"
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// sorted prints in how many projects the class names are in the order of
// Tailwind's plugin for Prettier: first the names that have no CSS, then the
// others in the order of the stylesheet. Only attributes with four classes or
// more count, because shorter ones are often in that order by chance.
func sorted(root, only string, show int) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	type project struct {
		module      string
		right, all  int
		templ, rest int
	}
	var projects []project
	seen := map[string]bool{}
	for _, j := range jobs {
		if seen[j.Module] {
			continue
		}
		files, _, build, err := covered(root, j)
		if err != nil {
			continue
		}
		p := project{module: j.Module}
		var lists [][]string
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
				if l.Kind != classfind.Attr || len(l.Words) < 4 || strings.Contains(src[l.Words[0].Pos:l.Words[len(l.Words)-1].Pos], "{{") {
					continue
				}
				var words []string
				for _, w := range l.Words {
					words = append(words, w.Text)
					names[w.Text] = true
				}
				lists = append(lists, words)
				if filepath.Ext(file) == ".templ" {
					p.templ++
				} else {
					p.rest++
				}
			}
		}
		css, err := build(slices.Sorted(maps.Keys(names)))
		if err != nil {
			continue
		}
		seen[j.Module] = true
		place := order(css, names)
		for _, words := range lists {
			known := 0
			for _, w := range words {
				if place[w] > 0 {
					known++
				}
			}
			if known < 4 {
				continue
			}
			p.all++
			if slices.IsSortedFunc(words, func(a, b string) int { return cmp.Compare(place[a], place[b]) }) {
				p.right++
			}
		}
		if p.all >= 10 {
			projects = append(projects, p)
		}
	}
	var counts [11]int
	for _, p := range projects {
		counts[10*p.right/p.all]++
	}
	fmt.Printf("%d projects with ten or more such attributes\n\n| Attributes in Tailwind's order | Projects |\n|---|---:|\n", len(projects))
	for i, n := range counts {
		if i == 10 {
			fmt.Printf("| all | %d |\n", n)
		} else {
			fmt.Printf("| %d%% to %d%% | %d |\n", 10*i, 10*i+9, n)
		}
	}
	slices.SortStableFunc(projects, func(a, b project) int { return cmp.Compare(b.right*a.all, a.right*b.all) })
	fmt.Println()
	for _, p := range projects[:min(show, len(projects))] {
		fmt.Printf("%s: %d of %d, %d attributes in templ files and %d in others\n", p.module, p.right, p.all, p.templ, p.rest)
	}
	return nil
}

// order says for each class where its first rule is in the stylesheet, from 1.
func order(css string, names map[string]bool) map[string]int {
	out := map[string]int{}
	for i, b := range cssdiff.Flatten(css) {
		// The class of ".group:hover .group-hover\:flex" is the longest name
		class := ""
		for _, m := range classSelector.FindAllString(b.Key, -1) {
			if name := classfind.Unescape(m[1:]); names[name] && len(name) > len(class) {
				class = name
			}
		}
		if class != "" && out[class] == 0 {
			out[class] = i + 1
		}
	}
	return out
}

// sortLists prints each line of a file with its class names in that order, as
// they would be with the default theme.
func sortLists(file, version string) error {
	in, err := lines(file)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, l := range in {
		for _, w := range strings.Fields(l) {
			names[w] = true
		}
	}
	all, css := slices.Sorted(maps.Keys(names)), ""
	if version == "4" {
		c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
		if err != nil {
			return err
		}
		if css, err = c.Build(all); err != nil {
			return err
		}
	} else if css, err = tailwind.Build(&tailwind.Config{}, "@tailwind components;\n@tailwind utilities;", all); err != nil {
		return err
	}
	place := order(css, names)
	out := bufio.NewWriter(os.Stdout)
	for _, l := range in {
		words := strings.Fields(l)
		slices.SortStableFunc(words, func(a, b string) int { return cmp.Compare(place[a], place[b]) })
		fmt.Fprintln(out, strings.Join(words, " "))
	}
	return out.Flush()
}
