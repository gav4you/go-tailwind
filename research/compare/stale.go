package main

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/internal/classfind"
)

// stale looks at the stylesheets that projects publish next to their source,
// and says how many lack classes that are in the templates. Only names in class
// attributes count, in the files that the project's own command reads.
func stale(root string, show int) error {
	dirs, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	type finding struct {
		project, version string
		missing          []string
		used             int
	}
	var projects, published int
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
		for _, c := range commands {
			css, err := os.ReadFile(filepath.Join(source, c.output))
			if err != nil || len(css) < 200 || !bytes.Contains(css, []byte("{")) {
				continue
			}
			// Build takes the names of files from where this program runs.
			folder := filepath.Join(source, c.folder)
			o := gotw.Options{Dir: folder, Input: filepath.Join(folder, optionValue(c.words, "-i", "--input")), NoLibraries: true}
			if config := optionValue(c.words, "-c", "--config"); config != "" {
				o.ConfigPath = filepath.Join(folder, config)
			}
			res, err := gotw.Build(o)
			if err != nil {
				continue
			}
			published++
			names := map[string]bool{}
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
						names[w.Text] = true
					}
				}
			}
			all := slices.Collect(maps.Keys(names))
			now, then := classes(res.CSS, all), classes(string(css), all)
			f := finding{project: dir.Name(), used: len(now)}
			if m := firstLine.FindSubmatch(css); m != nil {
				f.version = string(m[1])
			}
			for _, name := range slices.Sorted(maps.Keys(now)) {
				if !then[name] {
					f.missing = append(f.missing, name)
				}
			}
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
				fmt.Printf("%s (built with %s): %d of %d classes, such as %v\n", f.project, cmp.Or(f.version, "?"), len(f.missing), f.used, f.missing[:min(6, len(f.missing))])
			}
		}
	}
	fmt.Printf("%d projects, %d publish the stylesheet, %d of those lack classes\n", projects, published, lack)
	return nil
}

// firstLine is the first line of a stylesheet that Tailwind wrote.
var firstLine = regexp.MustCompile(`tailwindcss v(\d+\.\d+\.\d+)`)
