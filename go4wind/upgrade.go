package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/edit"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/look"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file moves a project from Tailwind 3 to Tailwind 4. internal/upgrade changes the
// texts, and here is what they are changed to and which files that is about.

// UpgradeOptions are the options of [Upgrade].
type UpgradeOptions struct {
	// Respell also changes class names that look the same in both versions to the way that
	// Tailwind 4 recommends, as Tailwind's own upgrade tool does it: rounded to rounded-sm
	// and flex-shrink-0 to shrink-0.
	Respell bool
	// NewLook takes what Tailwind 4 draws in another way on purpose: its shades of the
	// colors, its shadows and fonts, gradients that mix their colors in OKLab, the default
	// cursor for buttons, and styles for hover only where there is a mouse. Otherwise the
	// stylesheet gets what the project needs of it to look as before.
	NewLook bool

	// likeTailwind leaves out what Tailwind's own tool does not do, to compare with it.
	likeTailwind bool
}

// UpgradeResult is what [Upgrade] would change.
type UpgradeResult struct {
	// Files are the ones to change: first the stylesheets, then the configs, then the files
	// with class names.
	Files []UpgradedFile `json:"files"`
	// Notes say what is left to do by hand, or worth a look.
	Notes []UpgradeNote `json:"notes"`
	// Broken are the stylesheets that Tailwind 3 can build, and Tailwind 4 can't after the
	// upgrade, with its errors. Write changes nothing then, unless it is forced.
	Broken []UpgradeNote `json:"broken,omitempty"`
	// Looks are the classes that look different after the upgrade, of Compared elements with
	// other classes each.
	Looks    []LookChange `json:"looks"`
	Compared int          `json:"compared"`
}

// UpgradedFile is a file with its text before and after the upgrade.
type UpgradedFile struct {
	File    string `json:"file"`
	Old     string `json:"-"`
	New     string `json:"new"`
	Removed bool   `json:"removed,omitempty"` // it is not needed any more

	name string // the path in the project
}

// String returns the path of the file from the current folder, and whether it goes.
func (f UpgradedFile) String() string {
	if f.Removed {
		return display(f.File) + " (removed)"
	}
	return display(f.File)
}

// Diff returns the change as `git diff` shows it.
func (f UpgradedFile) Diff() string {
	name := display(f.File)
	if filepath.IsAbs(name) && f.name != "" {
		name = f.name
	}
	return edit.Diff(filepath.ToSlash(name), f.Old, f.New, f.Removed)
}

// UpgradeNote says what somebody has to look at.
type UpgradeNote struct {
	File    string `json:"file,omitempty"` // "" when it is not about a file
	Line    int    `json:"line,omitempty"` // 0 when it is about all of the file
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

// String returns "file:line:column: message", which editors turn into a link.
func (n UpgradeNote) String() string {
	switch {
	case n.File == "":
		return n.Message
	case n.Line == 0:
		return n.File + ": " + n.Message
	}
	return fmt.Sprintf("%s:%d:%d: %s", n.File, n.Line, n.Column, n.Message)
}

// Write changes the files. Before that it makes sure that git can bring all of them back
// as they are now. If it can't, nothing is changed, and the error is an [*UnsafeError] that
// names the files. It changes nothing either when a stylesheet does not build afterwards. With
// force the files are changed all the same.
func (r UpgradeResult) Write(force bool) error {
	if len(r.Broken) > 0 && !force {
		return fmt.Errorf("go4wind: nothing is changed, because Tailwind 4 can't build the new stylesheet: %s", r.Broken[0])
	}
	var files []edit.File
	for _, f := range r.Files {
		files = append(files, edit.File{Path: f.File, Old: f.Old, New: f.New, Removed: f.Removed})
	}
	return write(files, force)
}

// Upgrade finds out what has to change in a project for Tailwind 3 so that it works with
// Tailwind 4 and looks the same: the config goes into the stylesheet, and class names get
// the names that they have there. It changes no file, that is what [UpgradeResult.Write]
// does.
//
// Without o.Input it is for all stylesheets of the project that load Tailwind.
func Upgrade(o Options, uo UpgradeOptions) (res UpgradeResult, err error) {
	if err := o.check(); err != nil {
		return res, err
	}
	if o.Config != nil || o.InputCSS != "" || o.Candidates != nil {
		return res, errors.New("go4wind: only a project whose stylesheet and config are files can be upgraded")
	}
	err = guard(func() error {
		u, err := upgradeWith(o, uo, losers{}, otherFiles{})
		if err != nil {
			return err
		}
		// Without one class as a utility, another can lose against it
		known := losers{}
		for losing := u.losing; known.add(losing); {
			again, err := upgradeWith(o, uo, known, u.others)
			if err != nil {
				break
			}
			if losing = again.losing; len(again.looks) < len(u.looks) {
				u = again
			}
		}
		res = u.result()
		return nil
	})
	return res, err
}

// losers are what a project has that would lose against others in Tailwind 4.
type losers struct {
	// classes don't become a `@utility`, which Tailwind sorts by what it does, but stay rules
	// in a layer.
	classes map[string]bool
	// rules, by what look.Relation returns for their selectors, go from the base layer to the
	// one for components, because those of a plugin come last in the base layer.
	rules map[string]bool
	// states are declarations of a plugin for a state of an element, such as a checked box, with
	// what sorts them and their selector before them. In Tailwind 4 they lose against classes.
	states map[string]bool
}

// add adds others, and reports whether there are new ones.
func (l *losers) add(others losers) bool {
	known := len(l.classes) + len(l.rules) + len(l.states)
	all := losers{map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, from := range []losers{*l, others} {
		maps.Copy(all.classes, from.classes)
		maps.Copy(all.rules, from.rules)
		maps.Copy(all.states, from.states)
	}
	*l = all
	return len(l.classes)+len(l.rules)+len(l.states) > known
}

// upgradeWith finds out what has to change when it is known what would lose. others can be from
// a run before.
func upgradeWith(o Options, uo UpgradeOptions, known losers, others otherFiles) (*upgrader, error) {
	u := &upgrader{o: o, uo: uo, known: known, others: others, losing: losers{map[string]bool{}, map[string]bool{}, map[string]bool{}}, sheets: map[string]*upgradeSheet{}, elementsOf: map[string][]upgrade.TagClasses{}, configs: map[string]*upgradeConfig{}, texts: map[string]*UpgradedFile{}}
	return u, u.run()
}

type upgrader struct {
	o   Options
	uo  UpgradeOptions
	dir string // o.Dir, absolute

	// known are those that are treated in another way because they would lose, and losing those
	// that do.
	known, losing losers

	named   string                   // the stylesheet that the options name
	sheets  map[string]*upgradeSheet // by their files
	order   []*upgradeSheet
	configs map[string]*upgradeConfig // by their files
	auto    map[string]bool           // the files that Tailwind 4 scans without being told

	variables map[string][]string // the custom properties that the stylesheets set, with their values

	// The classes that the stylesheets have rules for, and those in their `@apply` rules
	ownNames, applied map[string]bool

	texts                       map[string]*UpgradedFile
	elementsOf                  map[string][]upgrade.TagClasses // by file, as the first stylesheet for it had them renamed
	changedSheets, changedFiles []string
	others                      otherFiles
	changedOthers               []string
	notes, broken               []UpgradeNote
	looks                       []LookChange
	compared                    int
}

// upgradeSheet is a stylesheet of the project.
type upgradeSheet struct {
	*upgrade.Sheet
	imports []upgradeImport
	parents []*upgradeSheet
	isRoot  bool
	isAlone bool          // it is built without the root, which it only refers to
	root    *upgradeSheet // the one with the config for it
	config  *upgradeConfig
	theme   *upgradeSheet // see themeSheet
}

type upgradeImport struct {
	upgrade.Import
	sheet *upgradeSheet
}

func (u *upgrader) run() error {
	roots, err := u.change()
	if err != nil {
		return err
	}
	for _, root := range roots {
		u.prove(root)
	}
	return u.upgradeOthers()
}

// change changes the stylesheets, the configs and the class names, and returns the stylesheets
// that load Tailwind.
func (u *upgrader) change() (roots []*upgradeSheet, err error) {
	if u.dir, err = filepath.Abs(u.o.Dir); err != nil {
		return nil, err
	}
	u.dir = jsmodule.RealPath(u.dir)
	if err := u.findSheets(); err != nil {
		return nil, err
	}
	if !u.uo.likeTailwind {
		if err := u.findOthers(); err != nil {
			return nil, err
		}
	}
	roots, err = u.findRoots()
	if err != nil {
		return nil, err
	}
	for _, root := range roots {
		if root.config, err = u.configOf(root); err != nil {
			return nil, err
		}
		u.addSheets(root, root)
	}
	u.ownNames, u.applied = map[string]bool{}, map[string]bool{}
	for _, s := range u.order {
		s.Classes(u.ownNames)
		s.Applied(u.applied)
	}
	for _, root := range roots {
		if err := u.prepare(root); err != nil {
			return nil, err
		}
	}
	u.findAlone(roots)
	for _, s := range u.order {
		if s.root != nil {
			u.upgradeSheet(s)
		}
	}
	u.removeConfigs()
	for _, root := range roots {
		if err := u.upgradeTemplates(root); err != nil {
			return nil, err
		}
	}
	return roots, nil
}

func (u *upgrader) note(file string, line, column int, format string, args ...any) {
	if file != "" {
		file = display(file)
	}
	n := UpgradeNote{file, line, column, fmt.Sprintf(format, args...)}
	if !slices.Contains(u.notes, n) {
		u.notes = append(u.notes, n)
	}
}

func (u *upgrader) result() (res UpgradeResult) {
	files := slices.Concat(u.changedSheets, slices.Sorted(maps.Keys(u.configs)), u.changedFiles, u.changedOthers)
	for _, file := range files {
		if f := u.texts[file]; f != nil && (f.Removed || f.New != f.Old) {
			f.name, _ = filepath.Rel(u.dir, file)
			res.Files = append(res.Files, *f)
		}
	}
	res.Notes, res.Broken, res.Looks, res.Compared = u.notes, u.broken, u.looks, u.compared
	return res
}

// ---- which stylesheets there are ----

// findSheets reads the stylesheets of the project.
func (u *upgrader) findSheets() error {
	if u.o.Input != "" {
		file, err := filepath.Abs(u.o.Input)
		if err != nil {
			return err
		}
		u.named = jsmodule.RealPath(file)
		_, err = u.addSheet(u.named)
		return err
	}
	var files []string
	err := u.o.walk(func(file string, copied bool) {
		if !copied && filekind.IsStylesheet(file) {
			files = append(files, file)
		}
	})
	if err != nil {
		return err
	}
	slices.Sort(files)
	for _, file := range files {
		if file, err = filepath.Abs(file); err != nil {
			return err
		}
		if _, err := u.addSheet(file); err != nil {
			line, column, message := 0, 0, err.Error()
			if e, ok := err.(*tailwind.BuildError); ok {
				message = e.Error()
			}
			u.note(file, line, column, "stays as it is, because it can't be read: %s", message)
		}
	}
	return nil
}

// addSheet reads a stylesheet and those that it imports. It is nil for one that isn't for
// people to change.
func (u *upgrader) addSheet(file string) (*upgradeSheet, error) {
	if s, ok := u.sheets[file]; ok {
		return s, nil
	}
	u.sheets[file] = nil
	b, err := jsmodule.FromDisk(file)
	if err != nil {
		return nil, err
	}
	text := string(b)
	if !utf8.ValidString(text) || file != u.named && (isOutput(text) || scanner.IgnoredByGit(file)) {
		return nil, nil
	}
	switch ext := filepath.Ext(file); ext {
	case ".scss", ".sass", ".less", ".styl":
		if s, _ := filekind.FindSign(text); s.Kind.Version() == 3 {
			u.note(file, 0, 0, "stays as it is. Tailwind 4 doesn't work together with %s, so its rules have to move to a CSS file", map[string]string{".less": "Less", ".styl": "Stylus"}[ext]+map[bool]string{true: "Sass"}[ext[1] == 's' && ext != ".styl"])
		}
		return nil, nil
	}
	s := &upgradeSheet{}
	if err := guard(func() error { s.Sheet = upgrade.Parse(file, text); return nil }); err != nil {
		return nil, err
	}
	u.sheets[file] = s
	u.texts[file] = &UpgradedFile{File: file, Old: text, New: text}
	for _, i := range s.LocalImports() {
		child, err := u.addSheet(i.File)
		if err != nil || child == nil {
			continue
		}
		s.imports = append(s.imports, upgradeImport{i, child})
		child.parents = append(child.parents, s)
	}
	u.order = append(u.order, s)
	return s, nil
}

// isOutput reports whether a stylesheet is one that Tailwind has made.
func isOutput(css string) bool {
	return strings.Contains(css, "! tailwindcss v") || filekind.HasLongLine([]byte(css)) && !strings.Contains(css, "@tailwind")
}

// findRoots is the second half of analyzeStylesheets: it finds the stylesheets that the
// config belongs to. That is the one which loads Tailwind, or, when several do so for the
// same page, the one that imports them all.
func (u *upgrader) findRoots() ([]*upgradeSheet, error) {
	var tops [][]*upgradeSheet // sheets with all that import them, the nearest first
	isDone := ""
	for _, s := range u.order {
		if sign, _ := filekind.FindSign(s.Text); sign.Kind.Version() == 4 && !u.uo.likeTailwind {
			isDone = cmp.Or(isDone, display(s.File)+" has "+sign.Text)
			continue
		}
		if u.o.Input != "" && len(s.parents) > 0 && !s.LoadsTailwind() {
			continue
		}
		if s.LoadsTailwind() || s.ConfigFile() != "" {
			tops = append(tops, s.ancestors())
		}
	}
	for i := 0; i < len(tops); i++ {
		for j := i + 1; j < len(tops); j++ {
			common := slices.IndexFunc(tops[i], func(s *upgradeSheet) bool { return slices.Contains(tops[j], s) })
			if common >= 0 {
				tops[i] = tops[i][common:]
				tops = slices.Delete(tops, j, j+1)
				i = -1 // it can have more in common with the others now
				break
			}
		}
	}
	if len(tops) == 0 && isDone != "" {
		return nil, errors.New("go4wind: the project is for Tailwind 4 already, because " + isDone)
	}
	if len(tops) == 0 {
		return nil, errors.New("go4wind: no stylesheet of the project loads Tailwind 3, with a rule such as @tailwind base")
	}
	var roots []*upgradeSheet
	for _, top := range tops {
		top[0].isRoot = true
		roots = append(roots, top[0])
	}
	return roots, nil
}

// ancestors returns a sheet and all that import it, the nearest first.
func (s *upgradeSheet) ancestors() []*upgradeSheet {
	all := []*upgradeSheet{s}
	for i := 0; i < len(all); i++ {
		for _, p := range all[i].parents {
			if !slices.Contains(all, p) {
				all = append(all, p)
			}
		}
	}
	return all
}

// addSheets finds out for the stylesheets that a root imports in which layer they are.
func (u *upgrader) addSheets(root, s *upgradeSheet) {
	s.root = root
	for _, i := range s.imports {
		child := i.sheet
		if child.root != nil || child.isRoot {
			if child.root != nil && child.root.config != root.config {
				u.note(child.File, 0, 0, "is upgraded with the config for %s, but %s imports it too", display(child.root.File), display(root.File))
			}
			if child.IsUtilities && i.IsExplicit {
				i.DropLayer()
			}
			continue
		}
		child.Layer = cmp.Or(i.Layer, s.Layer)
		child.IsUtilities = s.IsUtilities || i.IsExplicit && (i.Layer == "utilities" || i.Layer == "components")
		child.IsConditional = s.IsConditional || i.IsConditional
		u.addSheets(root, child)
		if i.IsExplicit && child.IsUtilities && !child.IsConditional {
			i.DropLayer() // a `@utility` in it could not be in a layer
		}
	}
}

// findAlone finds stylesheets that a bundler builds on their own, such as one for a component,
// and that need the theme or class names of Tailwind. In Tailwind 4 they have to name the
// stylesheet that has these.
func (u *upgrader) findAlone(roots []*upgradeSheet) {
	if u.uo.likeTailwind || len(u.others.postCSS) == 0 {
		return
	}
	for _, s := range u.order {
		switch {
		case s.root != nil || !s.NeedsReference():
		case len(roots) > 1:
			u.note(s.File, 0, 0, "needs a line such as @reference %q, with the stylesheet that its class names are from", upgrade.Relative(filepath.Dir(s.File), roots[0].File))
		default:
			s.root, s.isAlone = roots[0], true
		}
	}
}

// themeSheet returns the stylesheet of a root that loads the theme of Tailwind.
func (root *upgradeSheet) themeSheet() *upgradeSheet {
	if root.theme == nil {
		var all []*upgradeSheet
		var add func(s *upgradeSheet)
		add = func(s *upgradeSheet) {
			if !slices.Contains(all, s) {
				all = append(all, s)
				for _, i := range s.imports {
					add(i.sheet)
				}
			}
		}
		add(root)
		for _, layer := range []string{"utilities", "base"} {
			if i := slices.IndexFunc(all, func(s *upgradeSheet) bool { return s.Loads(layer) }); i >= 0 {
				root.theme = all[i]
			}
		}
	}
	return root.theme
}

func (u *upgrader) upgradeSheet(s *upgradeSheet) {
	r := s.root.config.rules
	r.Quote = s.QuoteOf()
	if s.isRoot {
		u.addConfig(s.config, s, &r)
	}
	r.Elements = u.elements(s.root.config)
	r.Note = func(message string) { u.note(s.File, 0, 0, "in an @apply: %s", message) }
	if !u.uo.likeTailwind {
		r.Applied = u.ownApplied(s.root.config)
	}
	r.HasTheme, r.Plain = s.root.themeSheet() != s, u.known.classes
	r.IsLate = func(selector string) bool { return u.known.rules[look.Relation(selector)] }
	if rule := u.stateRule(); rule != "" && s.isRoot {
		r.Compatible = append(slices.Clone(r.Compatible), rule)
	}
	if !s.Loads("base") {
		r.Compatible = nil
	}
	f := u.texts[s.File]
	f.New = s.Upgrade(s.root.config.names, r, s.isRoot)
	if s.isAlone {
		f.New = "@reference " + r.Quote + upgrade.Relative(filepath.Dir(s.File), s.root.File) + r.Quote + ";\n\n" + f.New
	}
	u.changedSheets = append(u.changedSheets, s.File)
}

// ---- templates ----

func (u *upgrader) upgradeTemplates(root *upgradeSheet) error {
	c := root.config
	options := u.options(filepath.Dir(root.File))
	options.From = root.File
	names, err := tailwind4.NewUpgrader(u.texts[root.File].New, options, u.nameOptions(c))
	if err == nil && u.addMissing(root, names) {
		names, err = tailwind4.NewUpgrader(u.texts[root.File].New, options, u.nameOptions(c))
	}
	if err != nil {
		if c.before != "" && !u.uo.likeTailwind {
			u.broken = append(u.broken, UpgradeNote{File: display(root.File), Message: err.Error()})
		} else { // Tailwind 3 can't build it here either
			u.note(root.File, 0, 0, "Tailwind 4 can't build the new stylesheet: %v", err)
		}
		names = c.names
	}
	c.names4 = names
	own := &ownClasses{names: map[string]bool{}, prefix: c.cfg.Prefix, skipsBuilt: true}
	t := &upgrade.Templates{Names: names, Loose: u.uo.likeTailwind}
	if !u.uo.likeTailwind {
		t.Keeps = func(class string) bool {
			// Tailwind 4 looks for tw:group, where Tailwind 3 looked for tw-group
			name, isPrefixed := strings.CutPrefix(class, c.cfg.Prefix)
			if name, _, _ = strings.Cut(name, "/"); c.cfg.Prefix != "" && isPrefixed && (name == "group" || name == "peer") {
				return own.names[class]
			}
			return own.has(class)
		}
	}
	if t.Elements = u.elements(c); c.cfg.Prefix != "" && !u.uo.likeTailwind {
		t.Elements = append(t.Elements, &upgrade.NotProse{Prefix: c.cfg.Prefix, Has: c.old.has})
	}
	var shared []upgrade.TagClasses
	for _, file := range c.files {
		f := u.texts[file]
		if elements, ok := u.elementsOf[file]; ok {
			// Another stylesheet is for it too, and says what the names are
			if !slices.ContainsFunc(c.elements, func(e fileElements) bool { return e.file == file }) {
				c.elements = append(c.elements, fileElements{file, elements})
				shared = append(shared, elements...)
			}
			continue
		}
		changed := t.Upgrade(file, f.Old)
		u.elementsOf[file] = changed.Elements
		f.New = u.upgradeStyles(root, file, changed.Text)
		for _, n := range changed.Notes {
			line, column := position(f.Old, n.Pos)
			u.note(file, line, column, "%s", n.Message)
		}
		c.elements = append(c.elements, fileElements{file, changed.Elements})
	}
	if len(shared) > 0 && !u.uo.likeTailwind {
		u.addShared(root, shared)
	}
	return nil
}

var styleBlock = lazyregexp.New(`(?ms)^([ \t]*<style\b[^>]*>)(.*?)(</style>)`)

// upgradeStyles changes the styles in a component for Vue, Svelte or Astro, which a bundler
// builds on their own.
func (u *upgrader) upgradeStyles(root *upgradeSheet, file, text string) string {
	if u.uo.likeTailwind || !slices.Contains([]string{".vue", ".svelte", ".astro"}, filepath.Ext(file)) {
		return text
	}
	return styleBlock.ReplaceAllStringFunc(text, func(block string) string {
		m := styleBlock.FindStringSubmatch(block)
		now := block
		err := guard(func() error {
			s := upgrade.Parse(file, strings.Trim(m[2], "\r\n"))
			if !s.NeedsReference() {
				return nil
			}
			if strings.Contains(m[1], "lang=") && !strings.Contains(m[1], "postcss") {
				return errors.New("it is no plain CSS")
			}
			r := root.config.rules
			r.Quote, r.Compatible, r.HasTheme, r.Plain = s.QuoteOf(), nil, true, u.known.classes
			r.Elements = u.elements(root.config)
			r.Note = func(message string) { u.note(file, 0, 0, "in an @apply: %s", message) }
			reference := "@reference " + r.Quote + upgrade.Relative(filepath.Dir(file), root.File) + r.Quote + ";"
			now = m[1] + "\n" + reference + "\n\n" + strings.TrimRight(s.Upgrade(root.config.names, r, false), "\n") + "\n" + m[3]
			return nil
		})
		if err != nil && (strings.Contains(m[2], "@apply") || strings.Contains(m[2], "theme(")) {
			u.note(file, 0, 0, "has a <style> with an @apply or theme(…) that has to be changed by hand: %v", err)
		}
		return now
	})
}

// ---- the files that are scanned ----

// scans returns the files that Tailwind 4 would scan for sources, by their absolute paths.
func scans(sources ...tailwind4.Source) (map[string]bool, error) {
	files, err := scanner.Files(sources)
	if err != nil {
		return nil, err
	}
	all := map[string]bool{}
	for _, file := range files {
		all[filepath.Clean(file)] = true
	}
	return all, nil
}
