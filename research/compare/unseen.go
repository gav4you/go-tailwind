package main

import (
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// unseen prints how many projects have templates with Tailwind classes that are
// in none of their stylesheets, because Tailwind doesn't look at the template,
// or because the name is put together while the app runs.
func unseen(root, only string, show int) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	// What all stylesheets of a project cover together
	type project struct {
		dirs  []string
		files map[string]bool
		names map[string]bool
		// makes returns those of the names that have CSS.
		makes func(names []string) map[string]bool
	}
	projects := map[string]*project{}
	for _, j := range jobs {
		files, names, makes, err := covered(root, j)
		if err != nil {
			continue
		}
		p := projects[j.Module]
		if p == nil {
			p = &project{files: map[string]bool{}, names: map[string]bool{}, makes: makes}
			projects[j.Module] = p
		}
		p.dirs = append(p.dirs, filepath.Join(root, j.Dir))
		for _, f := range files {
			p.files[f] = true
		}
		for _, n := range names {
			p.names[n] = true
		}
	}

	var withUnseen, withDynamic int
	var found, dynamic []string
	for _, module := range slices.Sorted(maps.Keys(projects)) {
		p := projects[module]
		missing := map[string]string{} // class → where
		var parts []string
		for _, dir := range p.dirs {
			err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					switch name := d.Name(); {
					case path == dir:
					case strings.HasPrefix(name, "."), slices.Contains([]string{"node_modules", "vendor", "testdata", "dist", "build"}, name):
						return fs.SkipDir
					}
					return nil
				}
				if !markup.MatchString(path) {
					return nil
				}
				text, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				src := string(text)
				rel, _ := filepath.Rel(dir, path)
				for _, m := range assembled.FindAllString(src, -1) {
					parts = append(parts, rel+": "+strings.Join(strings.Fields(m), " "))
				}
				if p.files[filepath.ToSlash(path)] {
					return nil
				}
				for _, l := range classfind.Find(path, src) {
					if l.Kind != classfind.Attr {
						continue
					}
					for _, w := range l.Words {
						if !p.names[w.Text] {
							missing[w.Text] = rel
						}
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		if len(missing) > 0 {
			real := p.makes(slices.Sorted(maps.Keys(missing)))
			if len(real) > 0 {
				withUnseen++
				names := slices.Sorted(maps.Keys(real))
				found = append(found, fmt.Sprintf("%s: %d classes, such as %s in %s", module, len(names), names[0], missing[names[0]]))
			}
		}
		if len(parts) > 0 {
			withDynamic++
			dynamic = append(dynamic, fmt.Sprintf("%s: %d, such as %s", module, len(parts), parts[0]))
		}
	}
	fmt.Printf("%d projects\n", len(projects))
	fmt.Printf("%d have a template that no stylesheet is built from, with classes that are in none\n", withUnseen)
	fmt.Printf("%d put class names together while the app runs\n\n", withDynamic)
	r := rand.New(rand.NewPCG(1, 2))
	for _, list := range [][]string{found, dynamic} {
		r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		fmt.Println(strings.Join(list[:min(show, len(list))], "\n") + "\n")
	}
	return nil
}

// assembled matches a class name that has only one half in the template:
// class="bg-{{ .Color }}-500", class={ "text-" + size }, fmt.Sprintf("w-%d", n).
var assembled = regexp.MustCompile(`class(Name)?=\{?\s*("[^"]*[a-z]-\{\{[^"]*"|(fmt\.Sprintf\()?"[^"\n]*[a-z]-(%[sdv][^"\n]*"|"\s*\+)[^\n}]*|` + "`[^`]*[a-z]-\\$\\{[^`]*`" + `)`)

// covered returns the files that a stylesheet is built from, the class names in
// them, and a function that says which names have CSS.
func covered(root string, j job) (files, names []string, makes func([]string) map[string]bool, err error) {
	dir := filepath.Join(root, j.Dir)
	if j.Config == "" { // version 4
		c, files, err := compile(root, j)
		if err != nil {
			return nil, nil, nil, err
		}
		for i, file := range files {
			files[i] = filepath.ToSlash(file)
			text, err := os.ReadFile(file)
			if err != nil {
				return nil, nil, nil, err
			}
			names = append(names, scanner.Extract(text, strings.TrimPrefix(filepath.Ext(file), "."))...)
		}
		return files, names, func(names []string) map[string]bool {
			css, err := c.Build(names)
			if err != nil {
				return nil
			}
			return classes(css, names)
		}, nil
	}

	cfg, err := tailwind.LoadConfigFile(filepath.Join(dir, j.Config), os.ReadFile)
	if err != nil {
		return nil, nil, nil, err
	}
	found, err := tailwind.GlobFiles(dir, cfg.Content)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, file := range found {
		if !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		files = append(files, filepath.ToSlash(file))
	}
	set, err := tailwind.ExtractFiles(cfg, files)
	if err != nil {
		return nil, nil, nil, err
	}
	return files, slices.Collect(maps.Keys(set)), func(names []string) map[string]bool {
		css, err := tailwind.Build(cfg, "@tailwind components;\n@tailwind utilities;", names)
		if err != nil {
			return nil
		}
		return classes(css, names)
	}, nil
}

// classes returns those of the names that a stylesheet has a rule for.
func classes(css string, names []string) map[string]bool {
	selectors := map[string]bool{}
	for _, b := range cssdiff.Flatten(css) {
		for _, m := range classSelector.FindAllString(b.Key, -1) {
			selectors[classfind.Unescape(m[1:])] = true
		}
	}
	out := map[string]bool{}
	for _, n := range names {
		if selectors[n] {
			out[n] = true
		}
	}
	return out
}

var classSelector = regexp.MustCompile(`\.(\\.|[\w-])+`)
