// Command scanned says which files Tailwind reads for class names, and what
// some of them add to the stylesheet.
//
//	go run ./scanned [-only REGEXP] [-without REGEXP] [-each] DIR
//
// DIR is a folder of projects that compare has built, for version 3 or 4. The
// stylesheet of each is built twice inside this program: from all the files that
// Tailwind reads, and without some. These are the minified scripts and
// stylesheets, or the files whose path matches -without.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "scanned:", err)
		os.Exit(1)
	}
}

type job struct{ Name, Dir, Input, Config string }

func run() error {
	only := flag.String("only", "", "leave out the stylesheets whose name doesn't match this `regexp`")
	without := flag.String("without", "", "leave out the files whose path matches this `regexp`, not the minified ones")
	each := flag.Bool("each", false, "print a line for each stylesheet that has such files")
	flag.Parse()
	if flag.NArg() != 1 {
		return errors.New("name the folder with the projects")
	}
	wanted, err := regexp.Compile(*only)
	if err != nil {
		return err
	}
	leaveOut := func(kind, _ string) bool { return kind == "minified" }
	if *without != "" {
		pattern, err := regexp.Compile(*without)
		if err != nil {
			return err
		}
		leaveOut = func(_, file string) bool { return pattern.MatchString(file) }
	}
	root, err := filepath.Abs(flag.Arg(0))
	if err != nil {
		return err
	}
	text, err := os.ReadFile(filepath.Join(root, "jobs.json"))
	if err != nil {
		return err
	}
	var jobs []job
	if err := json.Unmarshal(text, &jobs); err != nil {
		return err
	}
	all := map[string]*share{}
	var found []extra
	built := 0
	for _, j := range jobs {
		if !wanted.MatchString(j.Name) {
			continue
		}
		e, shares, err := look(root, j, leaveOut)
		if err != nil {
			continue // go4wind can't build it, or Tailwind neither
		}
		built++
		for name, s := range shares {
			total := all[name]
			if total == nil {
				total = &share{}
				all[name] = total
			}
			total.add(s)
			total.projects++
		}
		if e.files > 0 {
			found = append(found, e)
			if *each {
				fmt.Printf("%s: %d such files with %d KB, %v of %v, %d of %d bytes in the stylesheet\n", j.Name,
					e.files, e.size>>10, e.took.Round(time.Millisecond), e.total.Round(time.Millisecond), e.css-e.without, e.css)
			}
		}
	}
	print(built, all, found)
	return nil
}

// share is what the files of one kind are in the projects.
type share struct {
	projects, files, size int
	took                  time.Duration
}

func (s *share) add(other *share) {
	s.files += other.files
	s.size += other.size
	s.took += other.took
}

// extra is what the files that are left out are for the build of a project.
type extra struct {
	files, size  int
	took, total  time.Duration // to find the class names in them, and in all files
	css, without int           // bytes of the stylesheet with and without them
}

func look(root string, j job, leaveOut func(kind, file string) bool) (extra, map[string]*share, error) {
	dir := filepath.Join(root, j.Dir)
	options := go4wind.Options{Dir: dir, Input: filepath.Join(dir, j.Input), NoLibraries: true}
	if j.Config != "" {
		options.ConfigPath = filepath.Join(dir, j.Config)
	}
	full, err := go4wind.Build(options)
	if err != nil {
		return extra{}, nil, err
	}
	extract := func(text []byte, extension string) []string { return scanner.Extract(text, extension) }
	if full.Version == 3 {
		config, err := tailwind.ResolveConfig(tailwind.NewObj())
		if err != nil {
			return extra{}, nil, err
		}
		x := tailwind.NewExtractor(config)
		extract = func(text []byte, extension string) []string {
			x.AddFile(extension, string(text), map[string]bool{})
			return nil // the second build reads the files again
		}
	}

	shares := map[string]*share{}
	e := extra{css: len(full.CSS), without: len(full.CSS)}
	names, kept := map[string]bool{}, []string{}
	for _, file := range full.Files {
		text, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		extension := strings.TrimPrefix(filepath.Ext(file), ".")
		start := time.Now()
		classes := extract(text, extension)
		took := time.Since(start)
		e.total += took
		kind := kindOf(file, text)
		if shares[kind] == nil {
			shares[kind] = &share{}
		}
		shares[kind].add(&share{files: 1, size: len(text), took: took})
		if leaveOut(kind, filepath.ToSlash(file)) {
			e.files++
			e.size += len(text)
			e.took += took
			continue
		}
		kept = append(kept, tailwind.EscapeGlob(filepath.ToSlash(file)))
		for _, class := range classes {
			names[class] = true
		}
	}
	if e.files == 0 {
		return e, shares, nil
	}
	if full.Version == 3 {
		options.Content = kept
	} else {
		options.Candidates = make([]string, 0, len(names))
		for name := range names {
			options.Candidates = append(options.Candidates, name)
		}
	}
	options.Version = full.Version
	part, err := go4wind.Build(options)
	if err != nil {
		return extra{}, nil, err
	}
	e.without = len(part.CSS)
	return e, shares, nil
}

var generated = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

// kindOf says what a file is. Minified is what GitHub's linguist calls so: a
// script or a stylesheet with more than 110 characters in a line on average.
func kindOf(name string, text []byte) string {
	extension := strings.ToLower(filepath.Ext(name))
	switch extension {
	case ".js", ".mjs", ".cjs", ".css":
		if len(text)/(bytes.Count(text, []byte("\n"))+1) > 110 {
			return "minified"
		}
		return "scripts"
	case ".map":
		return "minified"
	case ".go":
		if strings.HasSuffix(name, "_templ.go") {
			return "Go files that templ writes"
		}
		if generated.Match(text[:min(len(text), 2000)]) {
			return "other generated Go files"
		}
		return "Go files"
	case ".html", ".htm", ".gohtml", ".tmpl", ".tpl", ".templ", ".vue", ".svelte", ".jsx", ".tsx", ".ts", ".astro", ".gotmpl":
		return "pages and components"
	case ".md", ".mdx", ".txt":
		return "texts"
	case ".json", ".yaml", ".yml", ".toml", ".sql", ".csv", ".xml", ".sum", ".mod", ".lock":
		return "data"
	case ".svg":
		return "images"
	}
	return "others"
}

func print(built int, all map[string]*share, found []extra) {
	total := &share{}
	names := make([]string, 0, len(all))
	for name, s := range all {
		names = append(names, name)
		total.add(s)
	}
	slices.SortFunc(names, func(a, b string) int { return all[b].size - all[a].size })
	fmt.Printf("%d stylesheets, %d files, %d MB, %v to find the class names\n", built, total.files, total.size>>20, total.took.Round(time.Millisecond))
	for _, name := range names {
		s := all[name]
		fmt.Printf("%-28s in %3d, %6d files, %4d MB, %2d%% of the bytes, %2d%% of the time\n", name, s.projects, s.files, s.size>>20,
			100*s.size/max(1, total.size), 100*s.took/max(1, total.took))
	}
	if len(found) == 0 {
		return
	}
	part := func(what string, value func(extra) float64, format string) {
		values := make([]float64, 0, len(found))
		for _, e := range found {
			values = append(values, value(e))
		}
		slices.Sort(values)
		at := func(percent int) float64 { return values[(len(values)-1)*percent/100] }
		fmt.Printf("%s: half at most "+format+", 9 of 10 at most "+format+", at most "+format+"\n", what, at(50), at(90), at(100))
	}
	fmt.Printf("%d of them read files that were left out:\n", len(found))
	part("size of these files in KB", func(e extra) float64 { return float64(e.size) / 1024 }, "%.0f")
	part("their part of the time in %", func(e extra) float64 { return 100 * e.took.Seconds() / max(1e-9, e.total.Seconds()) }, "%.0f")
	part("their time in ms", func(e extra) float64 { return e.took.Seconds() * 1000 }, "%.1f")
	part("bytes that they add to the stylesheet", func(e extra) float64 { return float64(e.css - e.without) }, "%.0f")
	part("their part of the stylesheet in %", func(e extra) float64 { return 100 * float64(e.css-e.without) / float64(max(1, e.css)) }, "%.1f")
}
