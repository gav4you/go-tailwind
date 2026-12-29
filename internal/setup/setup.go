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
	Dir      string // where to build it: the folder of the project, or one below that has the setup
	Version  int
	Reason   string   // what told the version, or ""
	Config   string   // the config file for Tailwind 3
	Input    string   // the input CSS, "" if the build needs none
	Output   string   // a place for the stylesheet
	Address  string   // that of the stylesheet in a page, if the app serves its folder
	Done     []string // which files are new and which were there, in words
	Warnings []string // what they lack
	Pages    []string // the files with something for the script, and the lines
	Classes  bool     // whether a file of the project has classes already

	// Node is the build of a front end that makes Input. If something else has to make
	// that, it is one that makes another stylesheet. It is nil if there is none.
	Node *NodeBuild
	// More are the configs of the other front ends with such a build.
	More []string
	// Template is one with classes that is not in the folder of the front end for Input,
	// or "".
	Template string
	// Dockerfiles are those with a stage for Node that does not have this command yet.
	Dockerfiles []string
}

// Init writes the files that are not there yet. It never changes one. If the project
// has its setup in a folder, that is what it takes, and it writes nothing.
func Init(o Options) (*Result, error) {
	p, err := look(o.Dir)
	if err != nil {
		return nil, err
	}
	p.findNodeBuilds()
	if o.Input == "" {
		if err := p.lookAbove(); err != nil {
			return nil, err
		}
	}
	r := &Result{Dir: o.Dir, Version: o.Version, Config: o.Config, Input: o.Input, Classes: p.classes, Dockerfiles: p.dockerfiles}
	if r.Version == 0 {
		r.Version, r.Reason = p.version(o)
	}
	isBelow := r.Version == 3 && r.Config == "" && p.config == "" && len(p.below) > 0
	switch {
	case r.Version == 4:
		// It has none, and a build says so if there is one all the same
	case isBelow:
		if r.Config, err = p.onlyBelow(); err != nil {
			return nil, err
		}
		r.Dir = p.runsIn(r.Config)
	case r.Config == "" && p.config != "":
		r.Config = p.config
	case r.Config == "" && len(p.pages) == 0 && p.nodeBuild(3) != nil:
		// It has one with another name, which that build knows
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

	if r.Version == 3 && r.Config != "" {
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
		case len(p.below) > 0:
			r.Warnings = append(r.Warnings, fmt.Sprintf("there is %s too. If the project uses that, set it up in that folder, with -cwd", p.below[0]))
		}
	}

	if inputs := p.inputs[r.Version]; r.Input == "" && len(inputs) > 0 {
		r.Input = inputs[0]
		if i := slices.IndexFunc(inputs, func(file string) bool { return isBelow && isIn(file, filepath.Dir(r.Config)) }); i > 0 {
			r.Input = inputs[i]
		}
	}
	if r.Version == 4 {
		r.Dir = p.folderOf(r.Input)
	}
	r.Output, r.Address = p.output(r.Dir)
	if r.Node, r.More = p.nodeBuildFor(r.Input, r.Version); r.Node != nil && r.Node.Stylesheet == r.Input {
		if r.Input == "" {
			r.Dir = r.Node.Folder
			return r, nil
		}
		if r.Template = p.templateOutside(r.Node.Folder); r.Template != "" {
			r.Output, _ = p.output(o.Dir)
		}
	}
	if r.Input == "" && len(s.styles) > 0 && isBelow {
		r.Warnings = append(r.Warnings, "the styles of "+listed(s.styled)+" are in no stylesheet yet")
	} else if r.Input == "" && (r.Version == 4 || len(s.styles) > 0) {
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
	return InWords(names)
}

// InWords lists the first of these names, and counts the others.
func InWords(names []string) string {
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
	builds  []*NodeBuild     // the builds of front ends that make stylesheets
	byNode  []*NodeBuild     // the same by stylesheet
	below   []string         // the configs in folders of the project
	needs3  string           // a package.json that asks for Tailwind 3, or ""
	copied3 string           // a copy of the script for version 3, or ""
	node    bool             // it has a package.json somewhere
	modules bool             // .js files are ES modules
	pages   []*page
	exts    []string // of the files with classes
	classes bool     // there are such files

	templates   []string // those for Go that have classes
	dockerfiles []string // those with a stage for Node, but not this command

	packages map[string]*packageJSON    // by folder
	named    map[string][]string        // their folders by name
	reached  map[string]map[string]bool // what reach returned for a folder
	postCSS  map[string]string          // the configs for PostCSS by folder
}

var (
	classRe    = lazyregexp.New(`\bclass(?:Name)?\s*=|\bclassList\b`)
	package3Re = lazyregexp.New(`"tailwindcss"\s*:\s*"[^"\d]*[0-3]\b`)
	packageRe  = lazyregexp.New(`"(?:tailwindcss|@tailwindcss/\w+)"\s*:`)
	moduleRe   = lazyregexp.New(`"type"\s*:\s*"module"`)
)

// look reads the files of a project that Tailwind 4 would look for classes in, and the
// Dockerfiles.
func look(dir string) (*project, error) {
	p := &project{dir: dir, inputs: map[int][]string{}, packages: map[string]*packageJSON{}, reached: map[string]map[string]bool{}, postCSS: map[string]string{}}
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

	files, err := scanner.Files([]tailwind4.Source{
		{Base: dir, Pattern: "**/*"},
		{Base: dir, Pattern: "**/{Dockerfile,Containerfile}"}, // have no extension, so they are not in the line above
	})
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
		if filekind.IsTest(path) || slices.ContainsFunc(strings.Split(path, "/"), filekind.IsOthers) {
			continue
		}
		if name := filepath.Base(file); name == "package.json" {
			p.packageIn(filepath.Dir(filepath.Join(dir, rel)))
		} else if postCSSRe.MatchString(name) {
			p.postCSS[filepath.Dir(filepath.Join(dir, rel))] = filepath.Join(dir, rel)
		}
		if b := readNodeBuild(filepath.Join(dir, rel), ""); b != nil {
			p.builds = append(p.builds, b)
		}
		if strings.Contains("/"+path, "/.") {
			continue
		}
		if isDockerfileForNode(file) {
			p.dockerfiles = append(p.dockerfiles, filepath.Join(dir, rel))
		}
		if filekind.IsDocument(path) {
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
		} else if name := filepath.Base(file); name != path && slices.Contains(tailwind.ConfigFiles, name) {
			p.below = append(p.below, file)
		}
		ext := filepath.Ext(file)
		isNew, isTemplate := ext != "" && ext != ".svg" && ext != ".xml" && !exts[ext[1:]], isTemplate(ext, text)
		if (isNew || isTemplate) && bytes.Contains(text, []byte("class")) && classRe.Match(text) {
			exts[ext[1:]] = true
			if isTemplate {
				p.templates = append(p.templates, file)
			}
		}
	}
	p.findUsers()
	p.classes = len(exts) > 0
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
// what tells that. The order is that of a build: package go4wind has the reasons.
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
	case len(p.inputs[3]) == 0 && p.nodeBuild(4) != nil:
		return 4, p.nodeBuild(4).Config + " is for it"
	case p.config != "":
		return 3, "there is " + p.config
	case len(p.below) > 0:
		return 3, "there is " + p.below[0]
	case len(p.inputs[3]) > 0:
		return 3, p.inputs[3][0] + " loads it"
	case p.nodeBuild(3) != nil:
		return 3, p.nodeBuild(3).Config + " is for it"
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

// onlyBelow returns the config of the folder that has one. If several have, it is not
// known which of them somebody wants to build.
func (p *project) onlyBelow() (config string, err error) {
	folders := map[string]string{}
	for _, name := range tailwind.ConfigFiles {
		for _, file := range p.below {
			if dir := filepath.Dir(file); filepath.Base(file) == name && folders[dir] == "" {
				folders[dir] = file
			}
		}
	}
	configs := slices.Sorted(maps.Values(folders))
	if len(configs) > 1 {
		return "", fmt.Errorf("there are several setups: %s. Name the folder of one with -cwd, or a new config with -c", InWords(configs))
	}
	return configs[0], nil
}

// starRe finds the patterns in the text of a config.
var starRe = lazyregexp.New("[\"'`]([^\"'`\\s]*\\*[^\"'`\\s]*)[\"'`]")

// runsIn returns the folder from which a config below is meant to be used: its own,
// or that of the project, as with
//
//	tailwindcss -c web/tailwind.config.js -i web/input.css
//
// The patterns for the files with classes start there. So it is the one from which
// those that name a folder find files.
func (p *project) runsIn(config string) string {
	var patterns, not []string
	if c, err := tailwind.LoadConfigFile(config, nil); err == nil {
		patterns = c.Content
	} else if text, err := jsmodule.FromDisk(config); err == nil {
		for _, m := range starRe.FindAllStringSubmatch(string(text), -1) {
			patterns = append(patterns, m[1])
		}
	}
	for _, pattern := range patterns {
		if strings.HasPrefix(pattern, "!") {
			not = append(not, pattern)
		}
	}
	fits := func(dir string) (any, named int) {
		for _, pattern := range patterns {
			if strings.HasPrefix(pattern, "!") {
				continue
			}
			if files, _ := tailwind.GlobFiles(dir, append([]string{pattern}, not...)); len(files) > 0 {
				any++
				if !strings.HasPrefix(strings.TrimPrefix(pattern, "./"), "*") {
					named++
				}
			}
		}
		return any, named
	}
	any, named := fits(filepath.Dir(config))
	if all, more := fits(p.dir); any == 0 && all > 0 || more > named {
		return p.dir
	}
	return filepath.Dir(config)
}

// folderOf returns the folder from which Tailwind 4 is meant to run for a stylesheet.
// That matters because it looks for classes in all of that folder. It is the one
// with the package.json that has Tailwind, or that of the project.
func (p *project) folderOf(input string) string {
	hasTailwind := func(dir string) bool {
		text, err := jsmodule.FromDisk(filepath.Join(dir, "package.json"))
		return err == nil && packageRe.Match(text)
	}
	if hasTailwind(p.dir) {
		return p.dir
	}
	for dir := filepath.Dir(input); isIn(dir, p.dir); dir = filepath.Dir(dir) {
		if hasTailwind(dir) {
			return dir
		}
	}
	return p.dir
}

// isIn reports whether a path is in a folder.
func isIn(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
// has a usual name in the folder dir or in that of the project. It is not that of a
// file that somebody wrote. The address is the path from the folder where it is.
func (p *project) output(dir string) (file, address string) {
	folder := "static/"
search:
	for _, in := range []string{dir, p.dir} {
		for _, name := range []string{"static/css", "static", "public/css", "public", "assets/css", "assets"} {
			if exists(filepath.Join(in, filepath.FromSlash(name))) {
				dir, folder = in, name+"/"
				break search
			}
		}
	}
	for _, name := range []string{"app.css", "styles.css", "tailwind.css", "app.tailwind.css"} {
		address = folder + name
		file = filepath.Join(dir, filepath.FromSlash(address))
		text, err := jsmodule.FromDisk(file)
		if err != nil || bytes.Contains(text, []byte("! tailwindcss v")) {
			break
		}
	}
	return file, address
}
