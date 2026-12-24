package main

import (
	"cmp"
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
	"github.com/gav4you/go4wind/tailwind4"
)

// lists prints n lines, each with the classes of two templ elements taken at
// random. A component gets such a list when it adds the classes that a page
// passes to its own.
func lists(root, only string, n int) error {
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	all := map[string]bool{}
	for _, j := range jobs {
		err := filepath.WalkDir(filepath.Join(root, j.Dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".templ" {
				return err
			}
			text, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, l := range classfind.Find(path, string(text)) {
				if l.Kind != classfind.Attr {
					continue
				}
				var words []string
				for _, w := range l.Words {
					words = append(words, w.Text)
				}
				all[strings.Join(words, " ")] = true
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	delete(all, "")
	if len(all) == 0 {
		return errors.New("no classes in templ files found")
	}
	sorted := slices.Sorted(maps.Keys(all))
	r := rand.New(rand.NewPCG(1, 2))
	for range n {
		fmt.Println(sorted[r.IntN(len(sorted))], sorted[r.IntN(len(sorted))])
	}
	return nil
}

// merged compares what two mergers left of the lists in a file. All files have
// one list on each line. Without a second result it takes the trial in ../merge,
// with the default theme of Tailwind 4, on the lists whose classes all have CSS.
func merged(listsFile, refFile, gotFile string, show int) error {
	in, err := lines(listsFile)
	if err != nil {
		return err
	}
	ref, err := lines(refFile)
	if err != nil {
		return err
	}
	var got []string
	if gotFile != "" {
		got, err = lines(gotFile)
	} else {
		got, err = trial(in)
	}
	if err != nil {
		return err
	}
	if len(ref) != len(in) || len(got) != len(in) {
		return fmt.Errorf("%d lists, but results for %d and %d", len(in), len(ref), len(got))
	}

	var n, same, drops, keeps, other int
	var different []string
	for i := range in {
		if got[i] == "-" {
			continue
		}
		n++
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
	share := func(k int) string { return fmt.Sprintf("%d (%.1f%%)", k, 100*float64(k)/float64(max(n, 1))) }
	fmt.Printf("%d lists: %s the same, %s with fewer classes, %s with more, %s both\n", n, share(same), share(drops), share(keeps), share(other))
	r := rand.New(rand.NewPCG(1, 2))
	r.Shuffle(len(different), func(i, j int) { different[i], different[j] = different[j], different[i] })
	for _, d := range different[:min(show, len(different))] {
		fmt.Println(d)
	}
	return nil
}

// trial merges the lists with ../merge. It returns "-" for a list with a class
// that has no CSS.
func trial(in []string) ([]string, error) {
	names := map[string]bool{}
	for _, l := range in {
		for _, w := range strings.Fields(l) {
			names[w] = true
		}
	}
	c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
	if err != nil {
		return nil, err
	}
	css, err := c.Build(slices.Sorted(maps.Keys(names)))
	if err != nil {
		return nil, err
	}
	start := time.Now()
	m := merge.New(css)
	fmt.Printf("%d KB of CSS read in %.0f ms, ", len(css)/1024, time.Since(start).Seconds()*1000)
	out := make([]string, len(in))
	start = time.Now()
	for i, l := range in {
		out[i] = m.Merge(l)
	}
	fmt.Printf("%.1f µs for each list\n", time.Since(start).Seconds()*1e6/float64(cmp.Or(len(in), 1)))
	for i, l := range in {
		if slices.ContainsFunc(strings.Fields(l), func(w string) bool { return !m.Known(w) }) {
			out[i] = "-"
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
