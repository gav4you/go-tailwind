package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/lightningcss"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// firstTrip is what a server can send before it waits for the browser's first
// answer: ten packets.
const firstTrip = 14_000

// size prints how large the stylesheets of some tools are when they are
// compressed, as a server sends them, as a Markdown table.
func size(root string, tools []string, only string) error {
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	fmt.Println("| Program | Stylesheets | Half have at most | 9 of 10 have at most | Largest | Up to 14 KB |")
	fmt.Println("|---|---:|---:|---:|---:|---:|")
	for _, tool := range tools {
		var sizes []int
		for _, j := range jobs {
			css, err := os.ReadFile(filepath.Join(root, "out", tool, j.Name))
			if err != nil {
				continue // it was not built
			}
			sizes = append(sizes, compressed(string(css)))
		}
		if len(sizes) == 0 {
			return fmt.Errorf("%s has built none of the stylesheets", tool)
		}
		slices.Sort(sizes)
		last := len(sizes) - 1
		small, _ := slices.BinarySearch(sizes, firstTrip+1)
		fmt.Printf("| %s | %d | %.1f KB | %.1f KB | %.1f KB | %d%% |\n", tool, len(sizes),
			float64(sizes[last/2])/1000, float64(sizes[last*9/10])/1000, float64(sizes[last])/1000, 100*small/len(sizes))
	}
	return nil
}

func compressed(css string) int {
	var n counter // it never returns an error
	w := gzip.NewWriter(&n)
	io.WriteString(w, css)
	w.Close()
	return int(n)
}

// A counter counts the bytes that are written to it.
type counter int

func (c *counter) Write(b []byte) (int, error) { *c += counter(len(b)); return len(b), nil }

// strayAll prints how much of the version 4 stylesheets is only there because
// Tailwind took a word for a class name in a file that has none. The sizes are
// those of the minified and compressed stylesheets.
func strayAll(root, only string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	type share struct {
		job
		bytes, all int
	}
	var shares []share
	var failed int
	var lock sync.Mutex
	var done sync.WaitGroup
	work := make(chan job)
	for range runtime.NumCPU() {
		done.Go(func() {
			for j := range work {
				without, all, err := stray(root, j)
				lock.Lock()
				if err != nil {
					failed++
				} else {
					shares = append(shares, share{j, all - without, all})
				}
				lock.Unlock()
			}
		})
	}
	for _, j := range jobs {
		work <- j
	}
	close(work)
	done.Wait()
	if len(shares) == 0 {
		return fmt.Errorf("none of the %d stylesheets could be built", len(jobs))
	}

	part := func(s share) float64 { return 100 * float64(s.bytes) / float64(s.all) }
	slices.SortFunc(shares, func(a, b share) int { return b.bytes*a.all - a.bytes*b.all })
	last := len(shares) - 1
	fmt.Printf("%d stylesheets, %d more can't be built\n", len(shares), failed)
	fmt.Printf("Half have at most %.1f%% of such rules, 9 of 10 at most %.1f%%. The most:\n\n", part(shares[last/2]), part(shares[last/10]))
	fmt.Println("| Stylesheet | Compressed | Of that for nothing |\n|---|---:|---:|")
	for _, s := range shares[:min(len(shares), 10)] {
		fmt.Printf("| %s | %.1f KB | %.0f%% |\n", s.Name, float64(s.all)/1000, part(s))
	}
	return nil
}

// noClasses matches the files that Tailwind reads and that hold no class names
// of a page: tests, notes, data, and scripts that were built or downloaded.
var noClasses = regexp.MustCompile(`(?i)(_test\.go|\.(test|spec)\.[jt]sx?|\.min\.js|\.(md|txt|rst|json|ya?ml|toml|xml|sql|sh|csv|mod|sum|proto|lock)|` +
	`/(dist|build|vendor|public|static|assets)/.*\.m?js|/(Makefile|Dockerfile|LICENSE|Taskfile|Justfile)[^/]*)$`)

// stray builds the stylesheet of a job with go4wind, from all files that Tailwind
// reads and then without the ones that hold no class names, and returns the sizes.
func stray(root string, j job) (without, all int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the minifier stopped: %v", r)
		}
	}()
	dir := filepath.Join(root, j.Dir)
	input := filepath.Join(dir, j.Input)
	css, err := os.ReadFile(input)
	if err != nil {
		return 0, 0, err
	}
	load := func(id, base string) (tailwind4.Stylesheet, error) {
		sheet, err := tailwind4.LoadFile(id, base)
		if err != nil {
			return sheet, err
		}
		content, err := os.ReadFile(sheet.Path)
		sheet.Content = string(content)
		return sheet, err
	}
	var files []string
	build := func(use func(file string) bool) (int, error) {
		c, err := tailwind4.Compile(string(css), tailwind4.Options{Base: filepath.Dir(input), LoadStylesheet: load})
		if err != nil {
			return 0, err
		}
		if files == nil {
			sources := append(scanner.Sources(c, dir), tailwind4.Source{Base: filepath.Dir(input), Pattern: filepath.Base(input)})
			if files, err = scanner.Files(sources); err != nil {
				return 0, err
			}
		}
		found := map[string]bool{}
		for _, file := range files {
			if !use(file) {
				continue
			}
			text, err := os.ReadFile(file)
			if err != nil {
				return 0, err
			}
			for _, name := range scanner.Extract(text, strings.TrimPrefix(filepath.Ext(file), ".")) {
				found[name] = true
			}
		}
		names := make([]string, 0, len(found))
		for name := range found {
			names = append(names, name)
		}
		slices.Sort(names)
		out, err := c.Build(names)
		if err != nil {
			return 0, err
		}
		return compressed(lightningcss.Run(out, lightningcss.NextTargets)), nil
	}
	if all, err = build(func(string) bool { return true }); err != nil {
		return 0, 0, err
	}
	without, err = build(func(file string) bool {
		return !noClasses.MatchString(strings.TrimPrefix(filepath.ToSlash(file), filepath.ToSlash(root)))
	})
	return without, all, err
}
