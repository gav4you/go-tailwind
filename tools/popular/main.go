// Command popular counts how often projects use the names of Tailwind's classes and variants,
// and writes what go4wind's language server goes by to suggest the most used ones first.
//
//	go run ./tools/popular FOLDER…
//
// Each folder in one of these is a project. Only names go into the result, and only those
// that Tailwind, its own plugins, daisyUI, tw-animate-css and shadcn's theme have, so that it
// says nothing about a single project. research/bench/run.sh downloads the public Go
// projects that it was made from.
package main

import (
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

const result = "internal/intellisense/popular_names.go"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/popular FOLDER…")
		os.Exit(2)
	}
	text, err := count(os.Args[1:])
	if err == nil {
		err = os.WriteFile(result, []byte(text), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "popular:", err)
		os.Exit(1)
	}
}

func count(folders []string) (string, error) {
	k, err := known()
	if err != nil {
		return "", err
	}
	var projects []string
	for _, folder := range folders {
		entries, err := os.ReadDir(folder)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			if e.IsDir() {
				projects = append(projects, filepath.Join(folder, e.Name()))
			}
		}
	}
	// Each project counts as much as the others, however large it is
	shares := map[string]float64{}
	counted := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	todo := make(chan string)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for project := range todo {
				names, total := namesIn(project)
				if total < 100 {
					continue
				}
				mu.Lock()
				counted++
				for name, n := range names {
					shares[name] += float64(n) / float64(total)
				}
				mu.Unlock()
			}
		}()
	}
	for _, project := range projects {
		todo <- project
	}
	close(todo)
	wg.Wait()
	if counted == 0 {
		return "", fmt.Errorf("no project in %s uses 100 names", strings.Join(folders, ", "))
	}
	for name := range shares {
		shares[name] /= float64(counted)
	}
	return file(shares, k, counted), nil
}

// namesIn counts the class names in the pages and the code of a project.
func namesIn(project string) (names map[string]int, total int) {
	names = map[string]int{}
	skips := filekind.FoldersToSkip()
	filepath.WalkDir(project, func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if name != project && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "vendor" || skips(name)) {
				return filepath.SkipDir
			}
			return nil
		case strings.HasSuffix(name, "_templ.go") || !filekind.IsCode(name):
			return nil
		}
		text, err := os.ReadFile(name)
		if err != nil || len(text) > 1<<19 || filekind.Skip(name, text) {
			return nil
		}
		for _, l := range classfind.Find(name, string(text)) {
			if l.Kind == classfind.Text || l.Kind == classfind.Loose {
				continue
			}
			for _, w := range l.Words {
				names[w.Text]++
				total++
			}
		}
		return nil
	})
	return names, total
}

// names are those that go into the result.
type names struct {
	classes, variants map[string]bool
}

// known returns the names that Tailwind 3 and 4 have, and those of the plugins and the theme
// that most projects with one use.
func known() (k names, err error) {
	k = names{map[string]bool{}, map[string]bool{}}
	add := func(s *intellisense.System) {
		for _, c := range s.Classes() {
			k.classes[c.Name] = true
		}
		for _, v := range s.Variants() {
			k.variants[v.Written] = true
		}
	}
	const config = `module.exports = {
		plugins: [require("@tailwindcss/forms"), require("@tailwindcss/typography"), require("daisyui")]
	}`
	folder, err := os.MkdirTemp("", "popular")
	if err != nil {
		return k, err
	}
	defer os.RemoveAll(folder)
	path := filepath.Join(folder, "tailwind.config.js")
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		return k, err
	}
	user, err := tailwind.ReadConfigFile(path, nil)
	if err != nil {
		return k, err
	}
	cfg, err := tailwind.ResolveConfigFile(path, user)
	if err != nil {
		return k, err
	}
	e, err := tailwind.NewEditor(cfg, "", tailwind.Options{})
	if err != nil {
		return k, err
	}
	add(intellisense.For3(cfg, e))

	theme := ""
	for _, color := range strings.Fields(`background foreground card card-foreground popover popover-foreground
		primary primary-foreground secondary secondary-foreground muted muted-foreground accent
		accent-foreground destructive destructive-foreground border input ring`) {
		theme += "--color-" + color + ": red; "
	}
	c, err := tailwind4.Compile(`@import "tailwindcss"; @import "tw-animate-css"; @import "shadcn/tailwind.css";
		@plugin "daisyui"; @plugin "@tailwindcss/forms"; @plugin "@tailwindcss/typography";
		@theme { `+theme+`}`, tailwind4.Options{Base: folder, LoadStylesheet: tailwind4.LoadFile, LoadModule: tailwind4.LoadModule})
	if err != nil {
		return k, err
	}
	add(intellisense.For4(c))
	return k, nil
}

// table counts what comes after the same kind of variant.
type table struct {
	total  float64
	names  map[string]float64 // variants with a colon
	blocks map[intellisense.Block]float64
	colors map[string]float64
}

// file writes the tables.
func file(shares map[string]float64, k names, projects int) string {
	size := map[intellisense.Block]int{}
	for name := range k.classes {
		block, _ := intellisense.BlockOf(name)
		size[block]++
	}
	var tables [intellisense.AfterOthers + 1]table
	for i := range tables {
		tables[i] = table{0, map[string]float64{}, map[intellisense.Block]float64{}, map[string]float64{}}
	}
	for written, share := range shares {
		parts := split(written)
		t := &tables[intellisense.AfterNothing]
		for _, variant := range parts[:len(parts)-1] {
			if t.total += share; k.variants[variant] {
				t.names[variant+":"] += share
			}
			t = &tables[intellisense.AfterOne(variant)]
		}
		t.total += share
		name := strings.Trim(parts[len(parts)-1], "!")
		if before, _, ok := strings.Cut(name, "/"); ok && !k.classes[name] {
			name = before // bg-black/50
		}
		block, color := intellisense.BlockOf(name)
		if size[block] == 0 {
			continue
		}
		if color != "" {
			t.colors[color] += share
		}
		if t.blocks[block] += share; k.classes[name] {
			t.names[name] += share
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `// Code generated by go run ./tools/popular; DO NOT EDIT.

package intellisense

// popularNames says how often projects use a name, in 100,000 names that follow the same kind
// of variant. They are counted in %d public Go projects. p-4=900 is for p-4, and p-#=57 is the
// mean of p-0 to p-96. In the same way, bg-~ is the mean of all colors in the palette, and
// ~gray=5 says how much more often gray is used than the others.
var popularNames = [...]string{
`, projects)
	for i, name := range []string{"AfterNothing", "AfterSize", "AfterDark", "AfterHover", "AfterFocus", "AfterOthers"} {
		fmt.Fprintf(&b, "\t%s: `%s`,\n", name, tables[i].list(size))
	}
	b.WriteString("}\n")
	return b.String()
}

// list writes a table, without what is rare in it.
func (t *table) list(size map[intellisense.Block]int) string {
	scores := map[string]float64{}
	for name, share := range t.names {
		if share *= 100_000 / t.total; share >= intellisense.LeastAlone {
			scores[name] = share
		}
	}
	for block, share := range t.blocks {
		if share *= 100_000 / t.total / float64(size[block]); block.Kind != 0 && share >= 2 || share >= 10 {
			scores[block.String()] = share
		}
	}
	colors, total := map[string]float64{}, 0.0
	for _, share := range t.colors {
		total += share
	}
	for color, share := range t.colors {
		colors["~"+color] = share * float64(len(t.colors)) / total
	}
	var b strings.Builder
	length := 0
	for _, scores := range []map[string]float64{scores, colors} {
		for _, name := range slices.SortedFunc(maps.Keys(scores), func(a, b string) int {
			return cmp.Or(cmp.Compare(scores[b], scores[a]), cmp.Compare(a, b))
		}) {
			entry := name + "=" + number(scores[name])
			if length += len(entry) + 1; length > 96 {
				length = len(entry)
				b.WriteString("\n")
			} else if b.Len() > 0 {
				b.WriteString(" ")
			}
			b.WriteString(entry)
		}
	}
	return b.String()
}

// number writes two digits or more of a number.
func number(x float64) string {
	switch {
	case x >= 10:
		return strconv.FormatFloat(x, 'f', 0, 64)
	case x >= 1:
		return strconv.FormatFloat(x, 'f', 1, 64)
	}
	return strconv.FormatFloat(x, 'g', 2, 64)
}

// split splits a class name at the colons outside of brackets.
func split(class string) (parts []string) {
	depth, start := 0, 0
	for i := range len(class) {
		switch class[i] {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case ':':
			if depth == 0 {
				parts = append(parts, class[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, class[start:])
}
