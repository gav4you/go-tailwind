package gotw

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/internal/classfind"
	"github.com/gav4you/go-tailwind/tailwind"
)

// ownClasses are the classes that a project has without Tailwind.
type ownClasses struct {
	names    map[string]bool
	patterns []*regexp.Regexp
	prefix   string
}

func (own *ownClasses) has(class string) bool {
	if own.names[class] {
		return true
	}
	// These have no CSS of their own, but others' CSS goes by them.
	if name, ok := strings.CutPrefix(class, own.prefix); ok {
		switch name, _, _ = strings.Cut(name, "/"); name {
		case "group", "peer", "not-prose":
			return true
		}
	}
	return slices.ContainsFunc(own.patterns, func(re *regexp.Regexp) bool { return re.MatchString(class) })
}

func (own *ownClasses) add(s classfind.Styles) {
	for _, class := range s.Classes {
		own.names[class] = true
	}
	for _, p := range s.Patterns {
		own.patterns = append(own.patterns, regexp.MustCompile("^"+strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*")+"$"))
	}
}

// findOwnClasses reads the config, the stylesheets that the options name, and
// all of the project.
func findOwnClasses(o Options, co CheckOptions, cfg *tailwind.Config) (*ownClasses, error) {
	own := &ownClasses{names: map[string]bool{}, prefix: cfg.Prefix}
	own.add(classfind.Styles{Patterns: co.Ignore})
	own.add(classfind.Styles{Classes: cfg.Safelist})
	own.add(classfind.Styles{Classes: cfg.Blocklist})
	if cfg.DarkMode != "media" {
		own.names["dark"] = true
		own.add(classfind.Styled("", fmt.Sprint(cfg.DarkMode, "{}")))
	}
	if o.Input != "" {
		if err := own.stylesheet(o.Input, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	for _, glob := range co.CSS {
		files, err := tailwind.GlobFiles(o.Dir, []string{glob})
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("gotw: no stylesheet matches %s in %s", glob, o.Dir)
		}
		for _, file := range files {
			if err := own.stylesheet(file, map[string]bool{}); err != nil {
				return nil, err
			}
		}
	}
	for _, file := range co.Files {
		own.source(file)
	}
	folders := []string{o.Dir}
	for _, f := range o.Frontend {
		folders = append(folders, o.frontendPath(f))
	}
	for i, folder := range folders {
		var err error
		if folders[i], err = filepath.EvalSymlinks(folder); err != nil {
			return nil, err
		}
	}
	for i, folder := range folders {
		if slices.Contains(folders[:i], folder) {
			continue
		}
		if err := own.folder(folder, folders); err != nil {
			return nil, err
		}
	}
	return own, nil
}

// folder adds the classes of the files in a folder of the project, except those
// in one of the others.
func (own *ownClasses) folder(folder string, others []string) error {
	return filepath.WalkDir(folder, func(file string, d fs.DirEntry, err error) error {
		switch {
		case err != nil && file == folder:
			return err
		case err != nil: // a folder that is not ours to read, such as a database's
			return nil
		case d.IsDir() && file != folder && (strings.HasPrefix(d.Name(), ".") || isOthers(d.Name()) || slices.Contains(others, file)):
			return filepath.SkipDir
		case d.Type().IsRegular():
			own.source(file)
		}
		return nil
	})
}

// source adds the classes that a file of the project has rules for or looks
// up. It passes over one that cannot be read.
func (own *ownClasses) source(file string) {
	style := isStylesheet(file)
	switch filepath.Ext(file) {
	case ".templ", ".go", ".html", ".htm", ".gohtml", ".tmpl", ".gotmpl", ".tpl", ".js", ".mjs", ".cjs", ".jsx", ".ts", ".mts", ".cts", ".tsx", ".vue", ".svelte", ".astro":
	default:
		if !style {
			return
		}
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	if style {
		own.add(classfind.Styled(file, string(b)))
		return
	}
	own.add(classfind.InlineStyles(string(b)))
	own.add(classfind.Styles{Classes: classfind.Selected(string(b))})
}

// stylesheet adds the classes of a stylesheet and of those it imports.
func (own *ownClasses) stylesheet(file string, seen map[string]bool) error {
	if seen[file] {
		return nil
	}
	seen[file] = true
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	s := classfind.Styled(file, string(b))
	own.add(s)
	for _, name := range s.Imports {
		if imported := findImport(filepath.Dir(file), name); imported != "" {
			if err := own.stylesheet(imported, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// findImport returns the file that a stylesheet in dir means by name: one next
// to it or, as bundlers have it, in a node_modules folder here or further up.
// "" when there is none, as for a web address or tailwindcss/base.
func findImport(dir, name string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	name = filepath.FromSlash(strings.TrimPrefix(name, "~")) // ~bootstrap/scss/grid
	partial := filepath.Join(filepath.Dir(name), "_"+filepath.Base(name)+".scss")
	folders := []string{dir}
	for up := dir; ; up = filepath.Dir(up) {
		folders = append(folders, filepath.Join(up, "node_modules"))
		if up == filepath.Dir(up) {
			break
		}
	}
	for _, folder := range folders {
		for _, p := range []string{name, name + ".css", name + ".scss", partial} {
			p = filepath.Join(folder, p)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				return p
			}
		}
	}
	return ""
}
