package go4wind

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
)

// ownClasses are the classes that a project has without Tailwind.
type ownClasses struct {
	names map[string]bool
	built map[string]bool // those in stylesheets that Tailwind 4 built: most are Tailwind's
	// ruled are those of names that people write in pages because the project has rules for
	// them, with the file of the first. There are none in a stylesheet that Tailwind built, and
	// a name that only a script looks up is not one of them.
	ruled    map[string]string
	patterns []*regexp.Regexp
	parts    []*part
	prefix   string // Tailwind's: "tw-", or "tw:" with Tailwind 4
	tailwind *classcheck.Checker
	// skipsBuilt leaves out the stylesheets that Tailwind built, which have rules for the
	// classes of the pages.
	skipsBuilt bool
}

// part is a part of a name that a stylesheet goes by. It is about the classes of
// Tailwind if there are some with it: a:not([class*="text-"]).
type part struct {
	*regexp.Regexp
	isLooked, isTailwinds bool
}

func (own *ownClasses) has(class string) bool {
	if own.names[class] || own.built[class] && !own.tailwind.Has(class) {
		return true
	}
	// These have no CSS of their own, but others' CSS goes by them.
	if name, ok := strings.CutPrefix(class, own.prefix); ok {
		switch name, _, _ = strings.Cut(name, "/"); name {
		case "group", "peer", "not-prose":
			return true
		}
	}
	return slices.ContainsFunc(own.patterns, func(re *regexp.Regexp) bool { return re.MatchString(class) }) ||
		slices.ContainsFunc(own.parts, func(p *part) bool {
			if !p.MatchString(class) {
				return false
			}
			if !p.isLooked {
				p.isLooked, p.isTailwinds = true, own.tailwind.Lists(p.Regexp)
			}
			return !p.isTailwinds
		})
}

func (own *ownClasses) add(s classfind.Styles) {
	for _, class := range s.Classes {
		if !own.names[class] {
			own.names[strings.Clone(class)] = true // it is a part of the text of a file
		}
	}
	for _, p := range s.Patterns {
		own.patterns = append(own.patterns, matching(p))
	}
	for _, p := range s.Parts {
		own.parts = append(own.parts, &part{Regexp: matching(p)})
	}
}

// addRules adds what a file has rules for.
func (own *ownClasses) addRules(file, css string, s classfind.Styles) {
	own.add(s)
	if len(s.Classes) == 0 || hasUtilities(css) {
		return
	}
	if own.ruled == nil {
		own.ruled = map[string]string{}
	}
	for _, class := range s.Classes {
		// Those with other characters are made by a tool, such as sm\:col-6
		if _, ok := own.ruled[class]; !ok && strings.IndexFunc(class, isNoLetter) < 0 {
			own.ruled[strings.Clone(class)] = file
		}
	}
}

// isNoLetter reports whether a character can't be in a class without a backslash before it.
func isNoLetter(c rune) bool {
	return c < 0x80 && c != '-' && c != '_' && (c < '0' || c > '9') && (c|0x20 < 'a' || c|0x20 > 'z')
}

// matching matches the names that a pattern is for. A * in it is any text.
func matching(pattern string) *regexp.Regexp {
	return regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + "$")
}

// addVariants adds the classes that variants look for: dark for dark:flex, or
// another one that the config has for it, and lead for prose-lead:flex of the
// typography plugin.
func (own *ownClasses) addVariants(c *checker) error {
	own.tailwind = c.Checker
	css, err := c.build(c.WithVariants())
	own.add(classfind.Styled("", css))
	return err
}

// findOwnClasses reads the stylesheets of the build, those that the options
// name, and all of the project.
func findOwnClasses(o Options, co CheckOptions, prefix string, sheets []string) (*ownClasses, error) {
	own := &ownClasses{names: map[string]bool{}, built: map[string]bool{}, prefix: prefix}
	return own, own.find(o, co, sheets)
}

func (own *ownClasses) find(o Options, co CheckOptions, sheets []string) error {
	own.add(classfind.Styles{Patterns: co.Ignore})
	if o.InputCSS != "" {
		file := filepath.Join(o.inputDir(), filepath.Base(o.inputName()))
		if err := own.styles(file, o.InputCSS, map[string]bool{}); err != nil {
			return err
		}
	}
	for _, sheet := range sheets {
		if err := own.stylesheet(sheet, map[string]bool{}); err != nil {
			return err
		}
	}
	for _, glob := range co.CSS {
		files, err := tailwind.GlobFiles(o.Dir, []string{glob})
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("go4wind: no stylesheet matches %s in %s", glob, o.Dir)
		}
		for _, file := range files {
			if err := own.stylesheet(file, map[string]bool{}); err != nil {
				return err
			}
		}
	}
	for _, file := range co.Files {
		own.source(file)
	}
	if err := o.walk(func(file string, _ bool) { own.source(file) }); err != nil {
		return err
	}
	return nil
}

// walk calls visit for the files of a project: those in Dir and in the folders
// of its front ends, but not in hidden folders and those of others. copied is
// set for the stylesheets of others that are in a folder such as static/vendor.
func (o Options) walk(visit func(file string, copied bool)) error {
	return o.walkUntil(func(file string, copied bool) error {
		visit(file, copied)
		return nil
	})
}

// walkUntil is walk with a visit that ends it with an error.
func (o Options) walkUntil(visit func(file string, copied bool) error) error {
	folders := []string{o.Dir}
	for _, f := range o.Frontend {
		folders = append(folders, o.frontendPath(f))
	}
	for i, folder := range folders {
		var err error
		if folders[i], err = filepath.EvalSymlinks(folder); err != nil {
			return err
		}
	}
	skips := filekind.FoldersToSkip()
	for i, folder := range folders {
		if slices.Contains(folders[:i], folder) {
			continue
		}
		err := filepath.WalkDir(folder, func(file string, d fs.DirEntry, err error) error {
			switch {
			case err != nil && file == folder:
				return err
			case err != nil: // a folder that is not ours to read, such as a database's
				return nil
			case d.IsDir() && file != folder && (strings.HasPrefix(d.Name(), ".") || isInstalled(file) || skips(file) || slices.Contains(folders, file)):
				return filepath.SkipDir
			case d.Type().IsRegular():
				copied := strings.Contains(filepath.ToSlash(strings.TrimPrefix(file, folder)), "/vendor/")
				if !copied || filekind.IsStylesheet(file) {
					return visit(file, copied)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// isInstalled reports whether a folder is one that Node, Go or PHP puts the
// packages in that a project uses.
func isInstalled(folder string) bool {
	switch filepath.Base(folder) {
	case "node_modules":
		return true
	case "vendor":
		for _, name := range []string{"modules.txt", "autoload.php"} {
			if _, err := os.Stat(filepath.Join(folder, name)); err == nil {
				return true
			}
		}
	}
	return false
}

// source adds the classes that a file of the project has rules for or looks
// up. It passes over one that cannot be read.
func (own *ownClasses) source(file string) {
	style := filekind.IsStylesheet(file)
	if !style && !filekind.IsCode(file) {
		return
	}
	b, err := jsmodule.FromDisk(file)
	if err != nil {
		return
	}
	text := string(b)
	if style {
		if own.skipsBuilt && hasUtilities(text) {
			return
		}
		s := classfind.Styled(file, text)
		if strings.Contains(text, "! tailwindcss v4") {
			for _, class := range s.Classes {
				own.built[class] = true
			}
			s.Classes = nil
		}
		own.addRules(file, text, s)
		return
	}
	if s := classfind.InlineStyles(text); isForItsOwn(file) {
		own.add(s)
	} else {
		own.addRules(file, text, s)
	}
	own.add(classfind.Styles{Classes: classfind.Selected(text)})
}

// isForItsOwn reports whether the rules in a page are only for that page, as in a component of
// Vue, Svelte or Astro.
func isForItsOwn(file string) bool {
	switch filepath.Ext(file) {
	case ".vue", ".svelte", ".astro":
		return true
	}
	return false
}

// hasUtilities reports whether Tailwind built a stylesheet, going by variables that only its
// utilities have.
func hasUtilities(css string) bool {
	return strings.Contains(css, "! tailwindcss v") || strings.Contains(css, "--tw-") &&
		!strings.Contains(css, "@tailwind") && !strings.Contains(css, "@import") && !strings.Contains(css, "@apply")
}

// stylesheet adds the classes of a stylesheet and of those it imports.
func (own *ownClasses) stylesheet(file string, seen map[string]bool) error {
	if seen[file] {
		return nil
	}
	css, err := jsmodule.FromDisk(file)
	if err != nil {
		return err
	}
	return own.styles(file, string(css), seen)
}

// styles is stylesheet with the text of the file.
func (own *ownClasses) styles(file, css string, seen map[string]bool) error {
	seen[file] = true
	s := classfind.Styled(file, css)
	own.addRules(file, css, s)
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
// to it or, as bundlers have it, in a node_modules folder here or further up, or
// where Yarn has it. "" when there is none, as for a web address or tailwindcss/base.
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
	names := []string{name, name + ".css", name + ".scss", partial}
	isFile := func(p string) bool {
		fi, err := jsmodule.Stat(p)
		return err == nil && fi.Mode().IsRegular()
	}
	for _, folder := range folders {
		for _, p := range names {
			if p = filepath.Join(folder, p); isFile(p) {
				return p
			}
		}
	}
	for _, p := range names {
		if p = jsmodule.ReadFile(nil).FromYarn(dir, filepath.ToSlash(p)); p != "" && isFile(p) {
			return p
		}
	}
	return ""
}
