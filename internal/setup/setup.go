// Package setup writes the files that a project needs for its first build. If
// its pages load Tailwind with the script for the browser, these files have what
// the pages set up for that.
package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// Options say which project to set up, and how.
type Options struct {
	Dir     string // the folder of the project
	Version int    // of Tailwind CSS, 0 for the one that the project is made for
	Config  string // the config file for Tailwind 3, "" for the one in Dir
	Input   string // the input CSS, "" for the one in the project, or input.css in Dir
}

// Result is what a project has for its first build.
type Result struct {
	Version  int
	Reason   string   // what told the version, or ""
	Config   string   // the config file for Tailwind 3
	Input    string   // the input CSS, "" if the build needs none
	Output   string   // a place for the stylesheet
	Done     []string // which files are new and which were there, in words
	Warnings []string // what they lack
	Pages    []string // the files with something for the script, and the lines
}

// Init writes the files that are not there yet. It never changes one.
func Init(o Options) (*Result, error) {
	p, err := look(o.Dir)
	if err != nil {
		return nil, err
	}
	r := &Result{Version: o.Version, Config: o.Config, Input: o.Input, Output: p.output()}
	if r.Version == 0 {
		r.Version, r.Reason = p.version(o)
	}
	switch {
	case r.Version == 4:
		// It has none, and a build says so if there is one all the same
	case r.Config == "" && p.config != "":
		r.Config = p.config
	case r.Config == "":
		r.Config = filepath.Join(o.Dir, "tailwind.config.js")
	case filepath.Ext(r.Config) == ".json" && !exists(r.Config):
		return nil, fmt.Errorf("a new config has to be a .js file or the like, not %s", r.Config)
	}
	s := together(p.pages, r.Version, r.Config)
	r.Warnings = s.warnings
	for _, page := range s.pages {
		r.Pages = append(r.Pages, page.String())
	}

	if r.Version == 3 {
		there, err := r.create(r.Config, s.configText(r.Config, p.content(), p.isModule(r.Config)), "settings", s.set)
		switch {
		case err != nil:
			return nil, err
		case there != nil:
			if s.isMissing(*there) {
				r.lacks(r.Config, "settings", s.set)
			}
			// Tailwind's own command writes a config without patterns
			if c, err := tailwind.LoadConfigFile(r.Config, nil); err == nil && len(c.Content) == 0 {
				r.Warnings = append(r.Warnings, fmt.Sprintf("%s has no patterns for the files to look for classes in. These fit the project: content: %s", r.Config, listOf(p.content())))
			}
		case p.below != "" && p.below != r.Config:
			r.Warnings = append(r.Warnings, fmt.Sprintf("there is %s too. If the project uses that, set it up in that folder, with -cwd", p.below))
		}
	}

	if inputs := p.inputs[r.Version]; r.Input == "" && len(inputs) > 0 {
		r.Input = inputs[0]
	}
	if r.Input == "" && (r.Version == 4 || len(s.styles) > 0) {
		r.Input = filepath.Join(o.Dir, "input.css")
	}
	if r.Input == "" {
		return r, nil // Tailwind 3 needs none if it has nothing of its own in it
	}
	there, err := r.create(r.Input, inputText(r.Version, s.styles), "styles", s.styled)
	if err != nil || there == nil {
		return r, err
	}
	if sign, imports := filekind.FindSign(*there); sign.Kind < filekind.Loads3 && len(imports) == 0 && !strings.Contains(*there, "@tailwind") {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%s does not load Tailwind yet. It should begin with %s", r.Input, strings.Join(strings.Fields(loads[r.Version]), " ")))
	}
	if slices.ContainsFunc(s.styles, func(style string) bool { return !strings.Contains(squeezed(*there), squeezed(style)) }) {
		r.lacks(r.Input, "styles", s.styled)
	}
	return r, nil
}

// create writes a new file with what is from these pages. If there is one
// already, it returns the text of that.
func (r *Result) create(file, text, what string, from []*page) (there *string, err error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		r.Done = append(r.Done, file+" already exists")
		b, err := jsmodule.FromDisk(file)
		old := string(b)
		return &old, err
	}
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(text)
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	done := "created " + file
	if len(from) > 0 {
		done += " with the " + what + " of " + listed(from)
	}
	r.Done = append(r.Done, done)
	return nil, nil
}

// lacks warns about a file that was there and does not have what these pages set
// up.
func (r *Result) lacks(file, what string, from []*page) {
	r.Warnings = append(r.Warnings, fmt.Sprintf("the %s of %s are not in %s", what, listed(from), file))
}

// listed names the first of the pages, and counts the others.
func listed(pages []*page) string {
	var names []string
	for _, p := range pages {
		names = append(names, p.String())
	}
	if n := len(names) - 3; n > 0 {
		names = append(names[:3], fmt.Sprintf("%d more", n))
	}
	if n := len(names) - 1; n > 0 {
		return strings.Join(names[:n], ", ") + " and " + names[n]
	}
	return names[0]
}

// isMissing reports whether a config does not have these settings. It goes by
// how they are written.
func (s *settings) isMissing(config string) bool {
	if s.config != nil {
		object := squeezed(s.config.config.text)
		if !strings.Contains(squeezed(config), strings.Trim(object[1:len(object)-1], ",")) {
			return true
		}
	}
	return slices.ContainsFunc(s.plugins, func(name string) bool { return name != "line-clamp" && !strings.Contains(config, name) })
}

// project is what tells how to set a project up.
type project struct {
	dir     string
	config  string           // the config for Tailwind 3, or ""
	inputs  map[int][]string // the stylesheets that load Tailwind, by its version
	below   string           // a config in a folder of the project, or ""
	needs3  string           // a package.json that asks for Tailwind 3, or ""
	copied3 string           // a copy of the script for version 3, or ""
	node    bool             // it has a package.json somewhere
	modules bool             // .js files are ES modules
	pages   []*page
	exts    []string // of the files with classes
}

var (
	classRe    = lazyregexp.New(`\bclass(?:Name)?\s*=|\bclassList\b`)
	package3Re = lazyregexp.New(`"tailwindcss"\s*:\s*"[^"\d]*[0-3]\b`)
	moduleRe   = lazyregexp.New(`"type"\s*:\s*"module"`)
)

// look reads the files of a project that Tailwind 4 would look for classes in.
func look(dir string) (*project, error) {
	p := &project{dir: dir, inputs: map[int][]string{}}
	for _, name := range tailwind.ConfigFiles {
		if file := filepath.Join(dir, name); p.config == "" && exists(file) {
			p.config = file
		}
	}
	name := filepath.Join(dir, "package.json")
	if text, err := jsmodule.FromDisk(name); err == nil {
		if package3Re.Match(text) {
			p.needs3 = name
		}
		p.modules = moduleRe.Match(text)
	}

	files, err := scanner.Files([]tailwind4.Source{{Base: dir, Pattern: "**/*"}})
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return nil, err
	}
	exts := map[string]bool{}
	for _, file := range files {
		rel, err := filepath.Rel(root, file)
		if err != nil {
			continue // on another drive
		}
		path := filepath.ToSlash(rel)
		p.node = p.node || filepath.Base(file) == "package.json"
		if filekind.IsTest(path) || slices.ContainsFunc(strings.Split(path, "/"), filekind.IsOthers) || filekind.IsDocument(path) {
			continue
		}
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			continue
		}
		file = filepath.Join(dir, rel)
		if filekind.IsStylesheet(file) {
			if sign, _ := filekind.FindSign(string(text)); sign.Kind >= filekind.Loads3 {
				version := sign.Kind.Version()
				p.inputs[version] = append(p.inputs[version], file)
			}
			continue
		}
		if p.copied3 == "" && bytes.Contains(text, []byte("cdn.tailwindcss.com should not be used in production")) {
			p.copied3 = file
		}
		if filekind.Skip(file, text) {
			continue
		}
		if page := readPage(file, string(text)); page != nil {
			p.pages = append(p.pages, page)
		} else if name := filepath.Base(file); p.below == "" && name != path && slices.Contains(tailwind.ConfigFiles, name) {
			p.below = file
		}
		if ext := filepath.Ext(file); ext != "" && ext != ".svg" && ext != ".xml" && classRe.Match(text) {
			exts[ext[1:]] = true
		}
	}
	p.exts = []string{"html", "templ", "go"} // it can get some
	for _, ext := range slices.Sorted(maps.Keys(exts)) {
		if !slices.Contains(p.exts, ext) {
			p.exts = append(p.exts, ext)
		}
	}
	return p, nil
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// version returns the version of Tailwind CSS that the project is made for, and
// what tells that. The order is that of a build: package gotw has the reasons.
func (p *project) version(o Options) (version int, reason string) {
	if o.Input != "" {
		text, _ := jsmodule.FromDisk(o.Input)
		if sign, _ := filekind.FindSign(string(text)); sign.Kind.Version() != 0 {
			return sign.Kind.Version(), o.Input + " is for it"
		}
	}
	switch {
	case o.Config != "":
		return 3, o.Config + " is a config for it"
	case len(p.inputs[4]) > 0:
		return 4, p.inputs[4][0] + " loads it"
	case p.config != "":
		return 3, "there is " + p.config
	case len(p.inputs[3]) > 0:
		return 3, p.inputs[3][0] + " loads it"
	case p.needs3 != "":
		return 3, p.needs3 + " asks for it"
	}
	count, first := map[int]int{}, map[int]*page{}
	for _, page := range p.pages {
		if count[page.version]++; first[page.version] == nil {
			first[page.version] = page
		}
	}
	switch {
	case count[3] > 0 && count[3] >= count[4]:
		return 3, first[3].file + " loads it in the browser"
	case count[4] > 0:
		return 4, first[4].file + " loads it in the browser"
	case p.copied3 != "":
		return 3, p.copied3 + " is its script for the browser"
	}
	for _, page := range p.pages {
		if page.config != nil || page.unclear == "settings" { // the script for version 4 has none
			return 3, page.file + " has settings for its script"
		}
	}
	return 4, "nothing in the project is for Tailwind 3"
}

// content returns patterns for the files of the project that can have classes.
func (p *project) content() []string {
	patterns := []string{"./**/*.{" + strings.Join(p.exts, ",") + "}"}
	if p.node {
		patterns = append(patterns, "!./**/node_modules/**")
	}
	if exists(filepath.Join(p.dir, "vendor", "modules.txt")) {
		patterns = append(patterns, "!./vendor/**")
	}
	return patterns
}

// isModule reports whether a config has to be an ES module.
func (p *project) isModule(config string) bool {
	switch filepath.Ext(config) {
	case ".cjs", ".cts":
		return false
	case ".js":
		return p.modules
	}
	return true
}

// output returns a place for the stylesheet: in the folder for such files, if one
// has a usual name. It is not that of a file that somebody wrote.
func (p *project) output() string {
	folder := filepath.Join(p.dir, "static")
	for _, name := range []string{"static/css", "static", "public/css", "public", "assets/css", "assets"} {
		if path := filepath.Join(p.dir, filepath.FromSlash(name)); exists(path) {
			folder = path
			break
		}
	}
	for _, name := range []string{"app.css", "styles.css", "tailwind.css"} {
		text, err := jsmodule.FromDisk(filepath.Join(folder, name))
		if err != nil || bytes.Contains(text, []byte("! tailwindcss v")) {
			return filepath.Join(folder, name)
		}
	}
	return filepath.Join(folder, "app.tailwind.css")
}
