package main

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/research/merge"
)

// lists prints n lines, each with a project and the classes of two of its templ
// elements, both taken at random. A component gets such a list when it adds the
// classes that a page passes to its own. Mergers keep the project's name, because
// it is no class that they know.
func lists(root, only string, n int) error {
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	all := map[string]map[string]bool{}
	for _, j := range jobs {
		_, _, build, err := covered(root, j)
		if err == nil {
			_, err = build(nil)
		}
		if err != nil {
			continue // no stylesheet to merge with
		}
		of := all[j.Module]
		if of == nil {
			of = map[string]bool{}
			all[j.Module] = of
		}
		err = filepath.WalkDir(filepath.Join(root, j.Dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".templ" {
				return err
			}
			text, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, l := range classfind.Find(path, string(text)) {
				if l.Kind != classfind.Attr || len(l.Words) == 0 {
					continue
				}
				var words []string
				for _, w := range l.Words {
					words = append(words, w.Text)
				}
				of[strings.Join(words, " ")] = true
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	type project struct {
		module string
		lists  []string
	}
	var projects []project
	for _, module := range slices.Sorted(maps.Keys(all)) {
		if len(all[module]) >= 10 {
			projects = append(projects, project{module, slices.Sorted(maps.Keys(all[module]))})
		}
	}
	if projects == nil {
		return errors.New("no classes in templ files found")
	}
	fmt.Fprintln(os.Stderr, len(projects), "projects")
	r := rand.New(rand.NewPCG(1, 2))
	for range n {
		p := projects[r.IntN(len(projects))]
		fmt.Println(p.module, p.lists[r.IntN(len(p.lists))], p.lists[r.IntN(len(p.lists))])
	}
	return nil
}

// merged compares what two mergers left of the lists in a file. All files have
// one list on each line. Without a second result it takes the trial in ../merge.
//
// It also says how often a page then shows for each property what the last class
// says that sets it, with the stylesheet of the project that the list is from.
func merged(root, only, tool, listsFile, refFile, gotFile string, show int) error {
	in, err := lines(listsFile)
	if err != nil {
		return err
	}
	ref, err := lines(refFile)
	if err != nil {
		return err
	}
	mergers, err := mergers(root, only, tool, in)
	if err != nil {
		return err
	}
	of := func(list string) *merge.Merger {
		module, _, _ := strings.Cut(list, " ")
		return mergers[module]
	}
	got := make([]string, len(in))
	if gotFile != "" {
		if got, err = lines(gotFile); err != nil {
			return err
		}
	}
	if len(ref) != len(in) || len(got) != len(in) {
		return fmt.Errorf("%d lists, but results for %d and %d", len(in), len(ref), len(got))
	}
	n := 0
	for i, l := range in { // leave out those of projects that don't build
		if of(l) != nil {
			in[n], ref[n], got[n] = l, ref[i], got[i]
			n++
		}
	}
	in, ref, got = in[:n], ref[:n], got[:n]
	if n == 0 {
		return errors.New("none of the lists is from a project that builds")
	}
	if gotFile == "" {
		start := time.Now()
		for i, l := range in {
			got[i] = of(l).Merge(l)
		}
		fmt.Printf("%.1f µs for each list\n", time.Since(start).Seconds()*1e6/float64(len(in)))
	}

	var same, drops, keeps, other int
	var different []string
	for i := range in {
		a, b := strings.Fields(ref[i]), strings.Fields(got[i])
		less, more := without(a, b), without(b, a)
		switch {
		case less == nil && more == nil:
			same++
			continue
		case more == nil:
			drops++
		case less == nil:
			keeps++
		default:
			other++
		}
		different = append(different, fmt.Sprintf("-[%s] +[%s] %s", strings.Join(less, " "), strings.Join(more, " "), in[i]))
	}
	share := func(k int) string { return fmt.Sprintf("%.1f%%", 100*float64(k)/float64(len(in))) }
	fmt.Printf("%d lists from %d projects: %s with the same classes, %s with fewer, %s with more, %s with both\n\n",
		len(in), len(mergers), share(same), share(drops), share(keeps), share(other))

	fmt.Println("| | Each property as the last class says | Another value shows | A property is gone |\n|---|---:|---:|---:|")
	for _, r := range []struct {
		name  string
		lists []string
	}{{"no merger", in}, {"the reference", ref}, {"this one", got}} {
		var right, wrong, lost int
		for i, l := range in {
			m := of(l)
			meant, shown := m.Meant(l), m.Shown(r.lists[i])
			isWrong, isLost := false, false
			for property, value := range meant {
				now, ok := shown[property]
				isLost = isLost || !ok
				isWrong = isWrong || ok && now != value
			}
			if isWrong {
				wrong++
			} else if isLost {
				lost++
			} else {
				right++
			}
		}
		fmt.Printf("| %s | %s | %s | %s |\n", r.name, share(right), share(wrong), share(lost))
	}

	fmt.Println()
	r := rand.New(rand.NewPCG(1, 2))
	r.Shuffle(len(different), func(i, j int) { different[i], different[j] = different[j], different[i] })
	for _, d := range different[:min(show, len(different))] {
		fmt.Println(d)
	}
	return nil
}

// mergers makes a merger for each project that the lists are from, with the CSS
// that the project's stylesheet has for the classes in them. Some projects don't
// build, because a plugin needs a JavaScript engine.
//
// With a tool, it takes the finished stylesheets that this one built, with the
// project's own classes: of several, the one that has most of the lists' classes.
func mergers(root, only, tool string, lists []string) (map[string]*merge.Merger, error) {
	names := map[string]map[string]bool{}
	for _, l := range lists {
		words := strings.Fields(l)
		if names[words[0]] == nil {
			names[words[0]] = map[string]bool{}
		}
		for _, w := range words[1:] {
			names[words[0]][w] = true
		}
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return nil, err
	}
	out, most := map[string]*merge.Merger{}, map[string]int{}
	for _, j := range jobs {
		if tool != "" && names[j.Module] != nil {
			css, err := os.ReadFile(filepath.Join(root, "out", tool, j.Name))
			if err != nil {
				continue
			}
			var first []string
			if j.Config != "" {
				// Not table or collapse, which daisyUI has too
				first = strings.Fields("sr-only not-sr-only pointer-events-none pointer-events-auto visible invisible static fixed absolute relative sticky isolate block inline-block inline flex inline-flex grid contents hidden")
			}
			m, known := merge.New(string(css), first...), 0
			for name := range names[j.Module] {
				if m.Known(name) {
					known++
				}
			}
			if known > most[j.Module] {
				out[j.Module], most[j.Module] = m, known
			}
			continue
		}
		if names[j.Module] == nil || out[j.Module] != nil {
			continue
		}
		_, _, build, err := covered(root, j)
		if err != nil {
			continue
		}
		var first []string // utility of version 3, which writes no layers
		if j.Config != "" {
			first = []string{"sr-only"}
			names[j.Module]["sr-only"] = true
		}
		if css, err := build(slices.Sorted(maps.Keys(names[j.Module]))); err == nil {
			out[j.Module] = merge.New(css, first...)
		}
	}
	return out, nil
}

func lines(file string) ([]string, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n"), nil
}

// without returns the words of a that are not in b.
func without(a, b []string) (out []string) {
	for _, w := range a {
		if !slices.Contains(b, w) {
			out = append(out, w)
		}
	}
	return out
}
