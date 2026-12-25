package main

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/classfind"
)

// stale looks at the stylesheets that projects publish next to their source,
// and says how many lack classes that are in the templates. Only names in class
// attributes count, in the files that the project's own command reads, and only
// if no other finished stylesheet of the project has them.
func stale(root string, show int) error {
	dirs, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	type finding struct {
		project, version, output string
		missing                  []string
		used                     int
		file                     string // the one that lacks the most
		inFile                   int
	}
	var projects, published, minified int
	var broken, bare []string // without the stylesheet they don't compile, or have no styles
	var found []finding
	for _, dir := range dirs {
		source := filepath.Join(root, "p", dir.Name())
		commands, _, err := ownCommands(source)
		if err != nil {
			return err
		}
		if len(commands) == 0 {
			continue
		}
		projects++
		if !slices.ContainsFunc(commands, func(c ownCommand) bool {
			_, err := os.Stat(filepath.Join(source, c.output))
			return err == nil
		}) {
			line, compiles, err := embeds(source, commands)
			if err != nil {
				return err
			}
			if line != "" && compiles {
				bare = append(bare, dir.Name()+": "+line)
			} else if line != "" {
				broken = append(broken, dir.Name()+": "+line)
			}
		}
		for _, c := range commands {
			css, err := os.ReadFile(filepath.Join(source, c.output))
			if err != nil || len(css) < 200 || !bytes.Contains(css, []byte("{")) {
				continue
			}
			// Build takes the names of files from where this program runs.
			folder := filepath.Join(source, c.folder)
			o := go4wind.Options{Dir: folder, Input: filepath.Join(folder, optionValue(c.words, "-i", "--input")), NoLibraries: true}
			if config := optionValue(c.words, "-c", "--config"); config != "" {
				o.ConfigPath = filepath.Join(folder, config)
			}
			res, err := go4wind.Build(o)
			if err != nil {
				continue
			}
			published++
			if bytes.Count(css, []byte("\n")) < 10 {
				minified++
			}
			names := map[string][]string{} // and the files that have them
			for _, file := range res.Files {
				file = filepath.FromSlash(file)
				if !filepath.IsAbs(file) {
					file = filepath.Join(folder, file)
				}
				if !markup.MatchString(file) {
					continue
				}
				text, err := os.ReadFile(file)
				if err != nil {
					continue
				}
				for _, l := range classfind.Find(file, string(text)) {
					if l.Kind != classfind.Attr {
						continue
					}
					for _, w := range l.Words {
						if in := names[w.Text]; len(in) == 0 || in[len(in)-1] != file {
							names[w.Text] = append(in, file)
						}
					}
				}
			}
			all := slices.Collect(maps.Keys(names))
			finished, err := finishedCSS(source)
			if err != nil {
				return err
			}
			now, then := classes(res.CSS, all), classes(string(css)+finished, all)
			f := finding{project: dir.Name(), output: c.output, used: len(now)}
			if m := firstLine.FindSubmatch(css); m != nil {
				f.version = string(m[1])
			}
			lacks := map[string]int{}
			for _, name := range slices.Sorted(maps.Keys(now)) {
				if !then[name] {
					f.missing = append(f.missing, name)
					for _, file := range names[name] {
						lacks[file]++
					}
				}
			}
			for _, file := range slices.Sorted(maps.Keys(lacks)) {
				if f.file == "" || lacks[file] > lacks[f.file] {
					f.file = file
				}
			}
			f.file, f.inFile = strings.TrimPrefix(f.file, source+string(filepath.Separator)), lacks[f.file]
			found = append(found, f)
			break
		}
	}
	slices.SortFunc(found, func(a, b finding) int {
		return cmp.Or(len(b.missing)-len(a.missing), cmp.Compare(a.project, b.project))
	})
	lack := 0
	for _, f := range found {
		if len(f.missing) > 0 {
			lack++
			if lack <= show {
				fmt.Printf("%s: %s, from %s, lacks %d of %d classes, %d of them in %s, such as %v\n", f.project, f.output,
					cmp.Or(f.version, "an unknown version"), len(f.missing), f.used, f.inFile, f.file, f.missing[:min(4, len(f.missing))])
			}
		}
	}
	fmt.Printf("%d projects, %d publish the stylesheet, %d of those minified, %d lack classes\n", projects, published, minified, lack)
	for _, b := range broken[:min(show, len(broken))] {
		fmt.Println(b)
	}
	fmt.Printf("%d projects can't be compiled as published, because Go puts the missing stylesheet into the program\n", len(broken))
	for _, b := range bare[:min(show, len(bare))] {
		fmt.Println(b)
	}
	fmt.Printf("%d more can, but the program has no stylesheet\n", len(bare))
	return nil
}

// embeds returns the //go:embed line that puts the missing stylesheet into the
// program, and whether Go compiles it anyway, because other files match too.
func embeds(root string, commands []ownCommand) (line string, compiles bool, err error) {
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() || filepath.Ext(file) != ".go" || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		folder := filepath.Dir(file)
		for _, m := range embedLine.FindAllSubmatch(text, -1) {
			for _, pattern := range strings.Fields(string(m[1])) {
				pattern = strings.TrimPrefix(strings.Trim(pattern, "\"`"), "all:")
				for _, c := range commands {
					css, err := filepath.Rel(folder, filepath.Join(root, c.output))
					if err != nil || !filepath.IsLocal(css) {
						continue
					}
					matches := false
					for at := css; at != "."; at = filepath.Dir(at) {
						if ok, err := filepath.Match(pattern, at); err == nil && ok {
							matches = true
						}
					}
					if !matches {
						continue
					}
					there, err := filepath.Glob(filepath.Join(folder, pattern))
					if err != nil {
						return err
					}
					if line == "" || compiles {
						line = strings.TrimPrefix(file, root+string(filepath.Separator)) + " has //go:embed " + pattern + ", " + c.output + " is missing"
						compiles = len(there) > 0
					}
				}
			}
		}
		return nil
	})
	return line, compiles, err
}

var embedLine = regexp.MustCompile(`(?m)^//go:embed\s+(.+?)\s*$`)

// finishedCSS returns the project's stylesheets that a browser can read.
func finishedCSS(root string) (string, error) {
	var all strings.Builder
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() || filepath.Ext(file) != ".css" {
			return nil
		}
		css, err := os.ReadFile(file)
		if err == nil && !unfinished.Match(css) {
			all.WriteByte('\n')
			all.Write(css)
		}
		return err
	})
	return all.String(), err
}

// unfinished is in the stylesheets that Tailwind has yet to read.
var unfinished = regexp.MustCompile(`@(tailwind|apply|theme|utility|source|plugin|config)\s|@import\s+(url\()?["']tailwindcss`)

// firstLine is the first line of a stylesheet that Tailwind wrote.
var firstLine = regexp.MustCompile(`tailwindcss v(\d+\.\d+\.\d+)`)
