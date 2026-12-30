package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// CheckOptions says what [Check] goes by, besides the build's own [Options].
type CheckOptions struct {
	// Files are checked instead of those that a build finds. Unlike content
	// globs, their names are relative to the working directory.
	Files []string
	// CSS are globs, relative to Dir, of more stylesheets whose classes the
	// project uses: ones outside Dir or in node_modules.
	CSS []string
	// Ignore are classes not to report. A * stands for any text: "js-*".
	Ignore []string
	// Forbid are classes to report although they exist, except for those that
	// Ignore names. "text-[*" is for all sizes of text that are not in the theme,
	// md:text-[11px] and text-[11px]! too, and "dark:*" for all classes with that
	// variant.
	Forbid []string
	// Strict also reports the classes that do not look like Tailwind's.
	Strict bool
}

// Problem is something that [Check] or [Diff] found, at a place in a file.
type Problem struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"` // counted in characters, from 1
	// Class is the class that it is about, or "bg-*-500" when a part of it is only
	// known at run time. It is empty when Diff found something else.
	Class       string   `json:"class"`
	Message     string   `json:"message"`
	Suggestions []string `json:"suggestions,omitempty"` // classes that exist, the likeliest first
}

// String returns "file:line:column: message", which editors turn into a link.
func (p Problem) String() string {
	return fmt.Sprintf("%s:%d:%d: %s", p.File, p.Line, p.Column, p.Message)
}

// CheckResult is what [Check] found.
type CheckResult struct {
	Problems []Problem // in the order of Files, from the top of each
	// Files are the files checked, and then others with a problem, such as a page that no
	// content glob matches, or a file with Go code that a component has its classes from.
	Files   []string
	Classes int // the classes in them
	// Remarks are about the whole, and need not be mistakes. With more than 20
	// problems they say what most of them have in common, such as the colours that
	// the theme lacks. With Tailwind 4 there is one when a large part of the CSS is
	// only for class names in files that are no pages, such as a plugin or
	// instructions for an AI assistant. It has the line that leaves them out. There
	// is also one for each `@import` that lacks its semicolon, because browsers pass
	// over the CSS from it.
	Remarks []string
	// Version and VersionReason are the same as in Result.
	Version       int
	VersionReason string
}

// Check looks for misspelled and unknown classes, ones that Tailwind makes no
// CSS for and that are not the project's own, and for classes that Tailwind does
// not see. In a test:
//
//	res, err := go4wind.Check(options, go4wind.CheckOptions{})
//	if err != nil {
//		t.Fatal(err)
//	}
//	for _, p := range res.Problems {
//		t.Error(p)
//	}
//
// It checks the files that a build finds: those that the content globs match
// or, with Tailwind 4 or without a config, all those that Tailwind 4 looks for
// classes in, except documents and data such as Markdown and JSON. Tests and
// files in node_modules and vendor are left out, and so are generated Go files
// and the scripts of bundlers and minifiers. In the others it reads class
// attributes, the arguments of class helpers such as templ.KV and clsx, fields
// and variables named for classes, the strings that a name in one of these stands
// for, and other strings that are plainly lists of classes.
//
// Without an Input it uses the stylesheet in the project that loads Tailwind 4,
// if there is one. It is an error if there are several, if the stylesheet does
// not build, or if there is nothing to check because the files have no classes.
//
// The project's own classes are those in the input CSS, in the stylesheets
// and <style> elements under Dir and in the folders of its front ends, and in
// the selectors that its scripts look up. Those that a variant looks for, such
// as dark, are known as well. So are the classes that the project has from
// Tailwind in another way: with a stylesheet or a config that is not the one
// checked, or from a server, as with Tailwind's script or daisyUI's stylesheet.
//
// A class that is in none of these is reported when it looks like one of
// Tailwind's: it has a variant, a value in brackets, a number or a colour that
// the config or the theme lacks, only Tailwind's default theme has it, or it is a
// letter away from a class that exists. When the project has daisyUI, a class that
// only an older version of that has is reported too, such as form-control. A name
// like card-title or js-toggle is only reported with Strict. The message says so
// when the theme lacks the colour, when the class is from a plugin that is not
// loaded, or when only a config has it that Tailwind 4 does not read.
//
// A class with a value that no browser can read is reported as well, because Tailwind
// puts it into the CSS as it is: w-[500], which lacks its unit, or h-[100vh-4rem], which
// needs a calc(). That is only for values that can be nothing but a mistake.
//
// It also says why a class that exists is not in the stylesheet of a build with
// these options:
//
//   - It is put together at run time, as in "bg-" + color, and no file has the
//     whole class. What the values can be is looked up in the code. If that does
//     not tell, the class is reported as bg-*, unless it can be a name of the
//     project's own.
//   - With Tailwind 4, it touches a ${...} in a template string.
//   - It is in a page that no content glob or @source matches. That is only
//     reported if the app uses the page, and if the classes can come from nowhere
//     else: not for examples, tests and emails, and not in a project with several
//     stylesheets that load Tailwind.
//
// It says nothing about that when the options do not tell which files a build
// scans, or when the page may be in a file that a build writes and git ignores.
//
// With Tailwind 4 it also reports the rules of the project that are in no layer and set
// something else than a class on the same element. They win against all of Tailwind's
// classes, so that one has no effect. Such a problem is at the place of the rule, and
// Class is the first class that it takes the effect from.
//
// And it reports a class that has no effect because of others in the same list, as
// text-transparent in "text-white bg-clip-text text-transparent". Of two classes for the
// same the one wins that comes later in the stylesheet, not in the list. That is a problem
// when the class that was written last loses, when hidden does, and when a class that is
// there under a condition loses against one that is always there, as border-blue-600 in
// class={ "border-transparent", templ.KV("border-blue-600", isOpen) }.
//
// Classes of form fields are often written for the plugin @tailwindcss/forms, as in
// <input class="border-gray-300">. If the project does not load it, those that then have
// no effect are reported as well: here the field has no border that could be gray.
//
// A long text with truncate is reported if it is not cut off, because something around it
// gets as wide as the text: in <div class="flex"><div><p class="truncate"> the inner div
// lacks min-w-0. Such a problem is at the place of the element to change, and Class is the
// class of the text.
//
// An element with sticky is reported if it never sticks. It sticks inside the nearest element
// around it that scrolls, and <div class="overflow-hidden"> counts as one, although it is as
// high as all that is in it. Such a problem is at the place of the outer element, and Class is
// the class of the inner one. An element without a side to stick to, such as top-0, is
// reported at its own place.
//
// With Tailwind 4, hover: and group-hover: are only for devices with a mouse or the like. A
// button, a link or a field that nothing else brings out is reported, as in
// <button class="opacity-0 group-hover:opacity-100">, because nobody sees it on a phone.
//
// A page is reported if a phone shows it 980 pixels wide and very small, because its <head>
// lacks <meta name="viewport" content="width=device-width, initial-scale=1">. It has to have
// classes for some screens, such as md:flex, or a stylesheet that other pages use with such
// classes. Class is viewport.
//
// A button, a link or a field without a caret is reported too when nothing shows that the
// keyboard is at it, because a class takes away the outline that browsers draw for that:
// focus:outline-none, or with Tailwind 4 outline-none next to focus-visible:outline-2.
//
// For all of these but the rules in no layer, Check also puts the components of templ
// together to whole pages, without running any code. So it knows what is around a component,
// and which classes it gets. With <button class={ "px-4", class }> in the component Button it
// reports the class in @Button("px-2"), because the button's own px-4 wins against it, unless
// the component merges its classes. Such a problem is at the place in the page.
//
// The classes with dark: go by the setting of the system unless the project says otherwise.
// If a page or a script sets the class dark or the attribute data-theme all the same, the
// first place that does is reported, with the line that is missing. Class is dark or
// data-theme then. And className is reported in templ and HTML, because only React makes
// classes of it.
//
// As long as a dark page doesn't say color-scheme: dark, Chrome and Edge draw the list of a
// <select> on white and the icon of a date field in black. So <select class="bg-transparent">
// has a list with white text on white there. If one line in the stylesheet corrects all such
// fields, only the first one is reported, with that line, and otherwise each of them with a
// class. Class is color-scheme then.
func Check(o Options, co CheckOptions) (CheckResult, error) { return checkLike(nil, o, co, nil) }

// checkLike is Check with what another Builder with the same options may know already, see
// shareConfig. Check stops at a mistake in the stylesheet, as a build does. If mistake isn't nil,
// the files are checked without the @apply, the condition or the declaration that has one, and it
// comes there. At others this stops too, such as a string without its end.
func checkLike(from *Builder, o Options, co CheckOptions, mistake *error) (res CheckResult, err error) {
	defer caught(&err)
	if err := o.check(); err != nil {
		return res, err
	}
	// The config and the files are those of a build
	b := NewBuilder(o)
	if err := b.loadVersion(); err != nil {
		return res, err
	}
	if !o.hasInput() && o.Version != 3 && !o.isForTailwind3() {
		// It has the last word on the version, and the theme of Tailwind 4
		if o.Input, err = b.o.findInput(b.version); err != nil {
			return res, err
		}
		b = NewBuilder(o)
		if err := b.loadVersion(); err != nil {
			return res, err
		}
	}
	res.Version, res.VersionReason = b.res.Version, b.res.VersionReason
	b.goesOn = mistake != nil
	c, files, err := b.checker(co, from)
	if err != nil {
		return res, err
	}
	if b.goesOn {
		*mistake = b.mistake
	}
	c.start(co)
	project := files
	if len(co.Files) > 0 { // which can be parts of pages with others
		project = b.ownFiles(b.found.files)
	}
	wait := c.pagesOf(project, co.Files)
	defer wait()
	var names []string    // of the files, as realSlashPath has them
	var found [][]Problem // in each of them
	for _, file := range files {
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return res, err
		}
		if filekind.Skip(file, text) {
			continue
		}
		d := &doc{file: realSlashPath(file), src: string(text)}
		d.isApart = c.missing.isApart(d.file)
		problems, classes := c.check(d)
		names, found = append(names, d.file), append(found, problems)
		res.Classes += classes
		res.Files = append(res.Files, file)
	}
	pages, err := wait()
	if err != nil {
		return res, err
	}
	if err := c.lookAtPages(pages); err != nil {
		return res, err
	}
	if res.Classes == 0 && len(co.Files) == 0 {
		if why, misses := b.whyNone(b.found.files); misses || len(res.Files) == 0 {
			return res, errors.New("go4wind: no classes to check, because " + why)
		}
	}
	lost, err := c.contrary.problems(c)
	if err != nil {
		return res, err
	}
	bare, err := c.fields.problems(c)
	if err != nil {
		return res, err
	}
	uncut, err := c.cuts.problems(c)
	if err != nil {
		return res, err
	}
	unseen, err := c.hovers.problems(c)
	if err != nil {
		return res, err
	}
	unmarked, err := c.tabs.problems(c)
	if err != nil {
		return res, err
	}
	unstuck, err := c.sticks.problems(c)
	if err != nil {
		return res, err
	}
	small, err := c.smalls.problems(c)
	if err != nil {
		return res, err
	}
	unswitched, err := c.themes.problems(c)
	if err != nil {
		return res, err
	}
	unread, err := c.drawn.problems(c)
	if err != nil {
		return res, err
	}
	if len(co.Files) > 0 {
		c.followed.lookAround(project)
	}
	named, classes := c.followed.problems(c)
	res.Classes += classes
	misspelled := findings{}
	for file, all := range named {
		for _, p := range all {
			misspelled.add(c, c.followed.docs[file], p.pos, p.Problem)
			c.causes = append(c.causes, p.cause)
		}
	}
	more := findings{}
	for _, of := range []findings{lost, bare, uncut, unseen, unmarked, unstuck, small, unswitched, unread, misspelled} {
		for file, problems := range of {
			more[file] = append(more[file], problems...)
		}
	}
	if len(co.Files) == 0 { // a component can have classes from files that no build looks at
		for _, file := range slices.Sorted(maps.Keys(more)) {
			if !slices.Contains(names, file) {
				names, found = append(names, file), append(found, nil)
				res.Files = append(res.Files, filepath.FromSlash(file))
			}
		}
	}
	unseenBy, err := c.missing.pages(c, co.Files)
	for _, p := range unseenBy {
		if !slices.Contains(names, p.name) {
			names, found = append(names, p.name), append(found, nil)
			res.Files = append(res.Files, filepath.FromSlash(p.name))
		}
		more[p.name] = append(more[p.name], p.problem)
	}
	for i, file := range names {
		if more[file] != nil {
			found[i] = append(found[i], more[file]...)
			slices.SortStableFunc(found[i], byPlace)
		}
		if len(found[i]) > 0 {
			name := display(res.Files[i])
			for n := range found[i] {
				found[i][n].File = name
			}
		}
	}
	res.Problems = slices.Concat(found...)
	if c.unlayered != nil && err == nil {
		var own []Problem // in stylesheets
		own, err = c.unlayered.problems(c, b.compiled())
		for _, p := range own {
			if !slices.Contains(res.Files, p.File) {
				res.Files = append(res.Files, p.File)
			}
		}
		res.Problems = append(res.Problems, own...)
	}
	res.Remarks = c.commonCauses(len(res.Problems))
	if e, ok := b.engine.(*tailwind4Engine); ok {
		res.Remarks = append(res.Remarks, openImports(b.compiled())...)
		if len(co.Files) == 0 && err == nil {
			res.Remarks = append(res.Remarks, c.remarks(e.compile)...)
		}
	}
	return res, err
}

// start makes a new checker ready.
func (c *checker) start(co CheckOptions) {
	c.others = &others{missing: c.missing}
	c.badValues = map[string]*badValue{}
	c.merger, c.selectors = sync.OnceValue(c.missing.newMerger), map[string][][]compound{}
	c.forbid, c.allow = c.rules(co.Forbid), c.rules(co.Ignore)
	c.startAnew()
}

// startAnew has the rules forget what they have seen.
func (c *checker) startAnew() {
	c.contrary = contrary{files: map[string][]string{}, names: map[string]bool{}, seen: map[string]bool{}}
	c.fields = fields{names: map[string]bool{}, seen: map[string]bool{}}
	c.cuts = cuts{names: map[string]bool{}, seen: map[placed]bool{}, inFiles: inFiles{}}
	c.hovers = hovers{names: map[string]bool{}, seen: map[placed]bool{}, inFiles: inFiles{}}
	c.tabs = tabs{names: map[string]bool{}, seen: map[placed]bool{}, inFiles: inFiles{}}
	c.sticks = sticks{names: map[string]bool{}, seen: map[placed]bool{}, inFiles: inFiles{}}
	c.smalls = smallPages{seen: map[spot]*smallPage{}, names: map[string]map[string]bool{}}
	c.themes = themes{}
	c.drawn = drawnParts{names: map[string]bool{}, seen: map[placed]bool{}, inFiles: inFiles{}}
	c.followed = followed{docs: map[string]*doc{}, values: map[string][]classfind.Value{}, places: map[string][]int{}}
	c.sources, c.causes = map[string]string{}, nil
}

// byPlace compares the places of two problems in the same file.
func byPlace(a, b Problem) int { return cmp.Or(a.Line-b.Line, a.Column-b.Column) }

// findInput returns the stylesheet in the project that loads Tailwind, for
// options that name no input CSS and that version was chosen for. It is "" when
// there is none, or when the project has all that Tailwind 3 needs in its
// config.
func (o Options) findInput(version int) (string, error) {
	inputs := map[filekind.Kind][]string{}
	err := o.walk(func(file string, copied bool) {
		if copied || !filekind.IsStylesheet(file) {
			return
		}
		if css, err := jsmodule.FromDisk(file); err == nil {
			s, _ := filekind.FindSign(string(css))
			inputs[s.Kind] = append(inputs[s.Kind], file)
		}
	})
	for3, for4 := inputs[filekind.Loads3], inputs[filekind.Loads4]
	switch {
	case err != nil:
		return "", err
	case len(for3) > 0 && version == 3:
		return "", nil
	case len(for4) == 1:
		return for4[0], nil
	case len(for4) > 1:
		others := ""
		if n := len(for4) - 3; n > 0 {
			for4, others = for4[:3], fmt.Sprintf(" and %d more", n)
		}
		return "", fmt.Errorf("go4wind: the input CSS is not named, and it can be any of %s%s", strings.Join(for4, ", "), others)
	case len(for3) > 0:
		return for3[0], nil
	}
	return "", nil
}

// checker returns the files to check, and what to check them with. It can take the config of
// another Builder with the same options, see shareConfig.
func (b *Builder) checker(co CheckOptions, from *Builder) (c *checker, files []string, err error) {
	if b.version == 4 {
		return b.checker4(co)
	}
	if b.config == nil {
		b.shareConfig(from)
	}
	return b.checker3(co)
}

func (b *Builder) checker3(co CheckOptions) (c *checker, files []string, err error) {
	if err := b.loadInput(); err != nil {
		return nil, nil, err
	}
	if _, err := b.loadConfig(); err != nil {
		return nil, nil, err
	}
	sheet, err := b.tryInput()
	if b.mistake = err; err != nil && (!b.goesOn || b.goOn(err, func() (err error) {
		sheet, err = b.buildInput(nil)
		return err
	}) != nil) {
		return nil, nil, err
	}
	b.found, err = search(b.find)
	scanned := b.found.files
	if files = co.Files; len(files) == 0 {
		if err != nil {
			return nil, nil, err
		}
		files = b.ownFiles(scanned)
		if b.all {
			files = slices.DeleteFunc(files, filekind.IsDocument)
		}
	}
	var sheets []string
	if b.o.Input != "" && b.o.InputCSS == "" {
		sheets = append(sheets, b.o.Input)
	}
	own, err := findOwnClasses(b.o, co, b.cfg.Prefix, sheets)
	if err != nil {
		return nil, nil, err
	}
	own.add(classfind.Styles{Classes: append(slices.Clone(b.cfg.Safelist), b.cfg.Blocklist...)})
	engine := b.shared().Sheet("@tailwind components; @tailwind utilities;", tailwind.Options{})
	c = &checker{
		Checker: classcheck.Tailwind3(b.cfg, b.shared().Context(), own.has), strict: co.Strict, separator: b.cfg.Separator, build: engine.Build, buildOnly: engine.Build, plugins: b.cfgPath,
		missing: b.newMissing(3, own, scanned, b.input, b.config), sheet: sheet,
	}
	c.whole = func(classes []string) (string, error) {
		css, err := b.inputWith(classes)
		if err == nil && css == b.css { // it is in Sass
			classesOnly, err := engine.Build(classes)
			return css + "\n" + classesOnly, err
		}
		return css, err
	}
	c.missing.content = b.cfg.Content
	if b.o.Content != nil {
		// They may be only for this check when the config has its own
		if cfg, _, err := b.o.readConfig(b.at, jsmodule.FromDisk); err != nil || len(cfg.Content) > 0 {
			c.missing.scanned = nil
		}
	}
	return c, files, own.addVariants(c)
}

// tryInput returns the stylesheet without the classes of the pages, or the error that
// stops a build with Tailwind 3. No class is in a stylesheet then. A bundler can have
// Sass for it, though, and its own way to find what is imported, as with
// ~bootstrap/scss/grid.
func (b *Builder) tryInput() (css string, err error) { return b.inputWith(nil) }

// inputWith is tryInput with some classes.
func (b *Builder) inputWith(classes []string) (css string, err error) {
	css, err = b.buildInput(classes)
	return css, b.explain3(err)
}

// buildInput is inputWith without an explanation of the error, which takes a while.
func (b *Builder) buildInput(classes []string) (css string, err error) {
	switch filepath.Ext(b.o.inputName()) {
	case ".scss", ".sass", ".less", ".styl":
		return b.css, nil
	}
	opts := b.o.engineOptions()
	opts.Autoprefixer = false
	if b.unsaved != nil {
		opts.ReadFile = b.readSheet
	}
	css, err = b.shared().Sheet(b.css, opts).Build(classes)
	if err != nil && notFoundRe.MatchString(err.Error()) {
		opts.PostCSS = true // it leaves the imports alone
		css, err = b.shared().Sheet(b.css, opts).Build(classes)
	}
	return css, err
}

var notFoundRe = lazyregexp.New(`^Failed to find '[^.]`)

// goOn tries something again that has found a mistake in a stylesheet for Tailwind 3: without the
// declarations, the classes in an @apply and the conditions around rules that can't be built. What
// the stylesheet defines is the same without these. It returns what is wrong besides.
func (b *Builder) goOn(mistake error, again func() error) error {
	sheet, unsaved := b.css, b.unsaved
	defer func() { b.css, b.unsaved = sheet, unsaved }()
	input, others := realFile(b.o.Input), map[string]string{}
	b.unsaved = func(path string) (text string, ok bool) {
		if text, ok = others[realFile(path)]; !ok && unsaved != nil {
			return unsaved(path)
		}
		return text, ok
	}
	for range 100 {
		m := mistakeIn(mistake, b.o)
		if m.file == "" {
			break
		}
		text, file := b.css, realFile(m.file)
		if file != input {
			raw, _ := b.readSheet(m.file)
			text = string(raw)
		}
		start := offsetOf(text, m.line, m.column)
		end, instead := start+endOfHead(text[start:]), ""
		if strings.HasPrefix(text[start:], "@import") { // nobody knows what is in there
			break
		} else if end < len(text) && text[end] == '{' {
			if instead = "@media all "; text[start] != '@' || text[start:end] == instead {
				break
			}
		} else if class := unknown3Re.FindStringSubmatch(m.what); class != nil {
			words := strings.Fields(text[start:end])
			if i := slices.Index(words, class[1]); i > 0 && len(words) > 2 { // the @apply has others
				instead = strings.Join(slices.Delete(words, i, i+1), " ")
			}
		} else if start == end {
			break
		}
		if text = text[:start] + instead + text[end:]; file == input {
			b.css = text
		} else {
			others[file] = text
		}
		if mistake = again(); mistake == nil {
			break
		}
	}
	return mistake
}

// endOfHead returns where a declaration ends in the text that begins with it, or what stands in
// front of the block of a rule.
func endOfHead(css string) int {
	depth := 0
	for i := 0; i < len(css); i++ {
		switch c := css[i]; c {
		case '\\':
			i++
		case '"', '\'':
			for i++; i < len(css) && css[i] != c; i++ {
				if css[i] == '\\' {
					i++
				} else if css[i] == '\n' { // the quote at the end is missing
					return i
				}
			}
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ';':
			if depth <= 0 {
				return i
			}
		case '{', '}':
			return i
		}
	}
	return len(css)
}

// checker4 is checker3 for Tailwind 4.
func (b *Builder) checker4(co CheckOptions) (c *checker, files []string, err error) {
	if b.engine == nil {
		b.input = deps{}
		if err := b.compile(); err != nil {
			return nil, nil, err
		}
	} else if _, err := b.compiled().BuildOnly(nil); err != nil { // an editor has checked with it before
		return nil, nil, err
	}
	if b.o.Content != nil {
		return nil, nil, errors.New("go4wind: Tailwind 4 has no content globs, so name the files to check in place of them")
	}
	if b.o.ConfigPath != "" && b.unused != "" {
		return nil, nil, errors.New("go4wind: " + b.withoutEffect()[0])
	}
	compiled := b.engine.(*tailwind4Engine).compiled
	b.found, err = search(b.find)
	scanned := b.found.files
	if files = co.Files; len(files) == 0 {
		if err != nil {
			return nil, nil, err
		}
		files = slices.DeleteFunc(b.ownFiles(scanned), filekind.IsDocument)
	}
	prefix := compiled.Prefix()
	if prefix != "" {
		prefix += ":"
	}
	var sheets []string // in order, because the first with rules for a class is the one to name
	for _, file := range slices.Sorted(maps.Keys(b.input)) {
		if file == b.o.Input {
			sheets = slices.Insert(sheets, 0, file)
		} else if filekind.IsStylesheet(file) { // not the configs that it looked for
			sheets = append(sheets, file)
		}
	}
	own, err := findOwnClasses(b.o, co, prefix, sheets)
	if err != nil {
		return nil, nil, err
	}
	own.names["not-prose"] = true // the typography plugin looks for it without the prefix
	c = &checker{
		Checker: classcheck.Tailwind4(compiled, own.has), strict: co.Strict, separator: ":", build: compiled.Build, buildOnly: compiled.BuildOnly, plugins: b.o.Input,
		missing: b.newMissing(4, own, scanned, b.input), whole: compiled.BuildOnly, darkTheme: hasDarkTheme(compiled),
	}
	c.missing.sources, _ = b.inGo.sources(scanner.Sources(compiled, b.o.Dir))
	if err := own.addVariants(c); err != nil {
		return nil, nil, err
	}
	if c.sheet, err = compiled.Build(nil); err != nil {
		return nil, nil, err
	}
	c.unlayered = findUnlayered(compiled.Tree())
	return c, files, nil
}

// ownFiles returns those of the content files that are the project's own and no
// tests, and the templ files of the Go files among them that templ generates.
func (b *Builder) ownFiles(scanned []string) []string {
	files := slices.DeleteFunc(slices.Clone(scanned), func(file string) bool {
		rel, err := filepath.Rel(b.o.Dir, filepath.FromSlash(file))
		if err != nil {
			return false
		}
		rel = filepath.ToSlash(rel)
		return filekind.IsTest(rel) || slices.ContainsFunc(strings.Split(rel, "/"), filekind.IsOthers)
	})
	for _, file := range files {
		if name, ok := strings.CutSuffix(file, "_templ.go"); ok {
			if _, err := os.Stat(name + ".templ"); err == nil {
				files = append(files, name+".templ")
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}

// ---- checking a file ----

type checker struct {
	*classcheck.Checker
	find      func(name, src string, values *[]classfind.Value) []classfind.List // as an editor finds the lists, or nil
	strict    bool
	separator string
	build     func(classes []string) (string, error) // their CSS, and perhaps that of others
	buildOnly func(classes []string) (string, error)
	whole     func(classes []string) (string, error) // the stylesheet with these and no others
	plugins   string                                 // the file that says which plugins there are, or ""
	missing   *missing
	others    *others
	unlayered *unlayered // with Tailwind 4
	contrary  contrary
	fields    fields
	cuts      cuts
	hovers    hovers
	tabs      tabs
	sticks    sticks
	smalls    smallPages
	themes    themes
	darkTheme bool // see hasDarkTheme
	drawn     drawnParts
	followed  followed
	merger    func() *go4windmerge.Merger // for the classes of the whole project
	boxed     struct {                    // the last file that a rule asked for
		doc   *doc
		plain string
		all   []*box
	}
	styles    []style // of the whole project, once a rule needs them
	trees     map[string][]*tailwind4.TreeNode
	selectors map[string][][]compound
	sources   map[string]string    // the files that pages have a problem in
	sheet     string               // the stylesheet without the classes of the pages
	badValues map[string]*badValue // by class, or nil where only the names count
	variables map[string]string    // of the project's stylesheet, once setBy needs them

	forbid, allow []rule

	causes []classcheck.Cause // of the problems so far
}

// list is a list of classes and how many of them there are.
type list struct {
	classfind.List
	exist      int
	utilities  int              // those that can be nothing but Tailwind's: p-4, hover:flex
	properties []classfind.Word // [color:red] in code, where it can be a variant as well
}

var rowRe = lazyregexp.New(`<tr\s[^<>]*$`)

// with returns what a class of the list is written with, for Judge.
func (l list) with(src string, w classfind.Word) []string {
	var out []string
	for _, w := range l.Words {
		out = append(out, w.Text)
	}
	if strings.HasSuffix(w.Text, "hover") && rowRe.MatchString(src[:w.Pos]) { // tw:hover too
		out = append(out, classcheck.Row)
	}
	return out
}

// hasFull reports whether the list has a class for this value of CSS, which is one
// of the suggestions: "cursor-n-resize": "n-resize".
func (l list) hasFull(value string, suggestions []string) bool {
	return slices.ContainsFunc(l.Words, func(w classfind.Word) bool {
		return strings.HasSuffix(w.Text, "-"+value) && slices.Contains(suggestions, w.Text)
	})
}

// isClasses reports whether a text, if it is one, is a list of classes: half of
// its words exist, and two can only be Tailwind's. One is enough unless the text
// can be CSS: "text-decoration: line-through", "opacity 1s, color 1s ease-in-out".
// "file_classes": "By class, all in one group (CSV)" is none either.
func (l list) isClasses() bool {
	isProse := func(w classfind.Word) bool { return proseRe.MatchString(w.Text) }
	switch {
	case l.Kind == classfind.Attr:
		return true
	case l.Kind == classfind.Code:
		return l.utilities > 0 || l.exist*2 >= len(l.Words) || !slices.ContainsFunc(l.Words, isProse)
	case l.utilities == 0 || l.exist*2 < len(l.Words):
		return false
	case l.utilities > 1:
		return true
	}
	return l.Kind == classfind.Text && !slices.ContainsFunc(l.Words, func(w classfind.Word) bool {
		text, _, _ := strings.Cut(w.Text, "[")
		return strings.Contains(text, ",") || strings.HasSuffix(text, ":")
	})
}

// lists returns the lists of classes in a file. values is for [classfind.Also].
func (c *checker) lists(file, src string, values *[]classfind.Value) []list {
	if c.find != nil {
		return c.classesIn(c.find(file, src, values))
	}
	return c.classesIn(classfind.FindAlso(file, src, classfind.Also{Values: values}))
}

// classesIn returns those that are lists of classes.
func (c *checker) classesIn(found []classfind.List) (out []list) {
	for _, one := range found {
		l := list{List: one}
		if l.Kind != classfind.Attr {
			l.Words = slices.DeleteFunc(l.Words, func(w classfind.Word) bool {
				isVariant := strings.HasSuffix(w.Text, "]") && c.IsVariant(w.Text)
				if isVariant && c.Has(w.Text) {
					l.properties = append(l.properties, w)
				}
				return isVariant || selectorRe.MatchString(w.Text)
			})
		}
		for _, w := range l.Words {
			if c.Exists(w.Text) {
				l.exist++
				if strings.ContainsAny(w.Text, "-:/[") && c.Has(w.Text) {
					l.utilities++
				}
			}
		}
		if l.isClasses() {
			out = append(out, l)
		}
	}
	return out
}

// atPlace is a problem at a place in a file.
type atPlace struct {
	pos int
	Problem
	kind  problemKind
	cause classcheck.Cause
}

type problemKind int

const (
	isUnknown problemKind = iota
	isForbidden
	isMissing // from the stylesheet
	isForReact
	isIgnoredByBrowsers
)

// check returns the problems in a file and how many classes it has.
func (c *checker) check(d *doc) (problems []Problem, classes int) {
	all, classes := c.look(d)
	line, start, at := 1, 0, 0
	for _, p := range all {
		for ; at < p.pos; at++ {
			if d.src[at] == '\n' {
				line, start = line+1, at+1
			}
		}
		p.Line, p.Column = line, utf8.RuneCountInString(d.src[start:p.pos])+1
		problems = append(problems, p.Problem)
		c.causes = append(c.causes, p.cause)
	}
	return problems, classes
}

// look has all rules look at a file. It returns the problems that need nothing else, in the
// order of their places, and how many classes the file has.
func (c *checker) look(d *doc) (all []atPlace, classes int) {
	file, src := d.file, d.src
	var values []classfind.Value
	lists := c.lists(file, src, &values)
	c.unlayered.look(c, d, lists)
	c.contrary.look(c, file, src, lists)
	c.fields.look(c, d, lists)
	c.cuts.look(c, d)
	c.hovers.look(c, d)
	c.tabs.look(c, d)
	c.sticks.look(c, d)
	c.smalls.look(c, d)
	c.themes.look(c, d, lists)
	c.drawn.look(c, d)
	if strings.Contains(src, className) {
		_, elements := c.boxes(d)
		for _, b := range elements {
			if pos, p, ok := c.unknownAttr(b); ok {
				all = append(all, atPlace{pos: pos, Problem: p, kind: isForReact})
			}
		}
	}
	mostExist, classes := mostExist(lists)
	for _, l := range lists {
		all = append(all, c.judge(d, l, mostExist)...)
	}
	all = byPos(all)
	c.followed.look(d, values, all)
	return all, classes
}

// mostExist reports whether a file is one of Tailwind's classes, going by its lists. A word that
// doesn't exist is a slip there more often. classes is how many there are.
func mostExist(lists []list) (most bool, classes int) {
	exist, utilities := 0, 0
	for _, l := range lists {
		classes += len(l.Words)
		exist += l.exist
		utilities += l.utilities
	}
	return utilities >= 5 && exist*5 >= classes*4, classes
}

// byPos sorts problems by their places, and leaves one at each: a class can be in two lists, or
// unknown and forbidden.
func byPos(all []atPlace) []atPlace {
	slices.SortStableFunc(all, func(a, b atPlace) int { return a.pos - b.pos })
	return slices.CompactFunc(all, func(a, b atPlace) bool { return a.pos == b.pos })
}

// judge returns the problems with the classes of a list that need nothing else.
func (c *checker) judge(d *doc, l list, mostExist bool) (all []atPlace) {
	file, src := d.file, d.src
	for _, b := range l.Built {
		if p, ok := c.missing.name(c, file, src, b); ok {
			all = append(all, atPlace{pos: b.Pos, Problem: p, kind: isMissing})
		}
	}
	for i := 0; i < len(l.Words); i++ {
		w := l.Words[i]
		if c.Exists(w.Text) {
			continue
		}
		if m := c.badValueOf(w.Text); m != nil {
			if !m.isRight(src) {
				all = append(all, atPlace{pos: w.Pos, Problem: Problem{Class: w.Text, Message: c.message(w.Text, m.finding()), Suggestions: m.meant}, kind: isIgnoredByBrowsers})
			}
			continue
		}
		class, f, ok := c.spaced(src, l.Words[i:])
		if ok {
			i += strings.Count(class, " ")
		} else if !couldBeClass(w.Text) || l.Kind == classfind.Text && l.utilities == 1 && !strings.Contains(w.Text, "-") {
			continue
		} else if config := c.others.config(w.Text); config != "" {
			f = classcheck.Finding{Config: config, Cause: classcheck.Cause{Kind: classcheck.NotRead, Name: display(config)}}
		} else if f = c.Judge(w.Text, l.with(src, w)...); l.Kind == classfind.Loose && l.hasFull(w.Text, f.Suggestions) {
			continue
		} else if !f.Likely {
			// Next to Tailwind's classes, or in a file of them, one that is
			// close to another of them is a slip as well, and text-heading
			// needs a color that the theme lacks. And prose and form-input are
			// those of Tailwind's plugins.
			lacks := f.Lacks != "" && l.Kind != classfind.Loose && !ownStartRe.MatchString(w.Text)
			near := (len(f.Suggestions) > 0 || f.Default || lacks) && (l.utilities >= 2 || mostExist && strings.Contains(w.Text, "-")) && !c.hasFamily(l, w.Text)
			isPlugins := (w.Text == "prose" || f.Plugin == classcheck.Forms) && f.Plugin != "" && l.utilities > 0
			if !near && !isPlugins && (!c.strict || l.Kind == classfind.Loose || l.Kind == classfind.Code && l.exist == 0 || c.missing.has(w.Text)) {
				continue
			}
		}
		if l.Kind != classfind.Attr && l.exist == 0 && bracketRe.MatchString(class) && !bracketedRe.MatchString(class) {
			continue // it can be anything: "[text](url)"
		}
		if !ok && (c.isPartOf(class, f.Suggestions) || c.others.has(file, class, f)) {
			continue
		}
		all = append(all, atPlace{pos: w.Pos, Problem: Problem{Class: class, Message: c.message(class, f), Suggestions: f.Suggestions}, cause: f.Cause})
	}
	for _, w := range slices.Concat(l.Words, l.properties) {
		if pattern, ok := c.forbidden(w.Text); ok && !isCode(w.Text) {
			all = append(all, atPlace{pos: w.Pos, Problem: Problem{Class: w.Text, Message: `"` + w.Text + `" is forbidden by "` + pattern + `"`}, kind: isForbidden})
		}
	}
	return all
}

// hasFamily reports whether a class is one of a set that is not Tailwind's,
// going by the class it is written with: "bi bi-repeat", "card card-title",
// "fe-row fe-500".
func (c *checker) hasFamily(l list, class string) bool {
	family, _, ok := strings.Cut(class, "-")
	return ok && !c.Has(family) && slices.ContainsFunc(l.Words, func(w classfind.Word) bool {
		return w.Text == family || w.Text != class && strings.HasPrefix(w.Text, family+"-") && !c.IsFamily(family) &&
			!c.Exists(w.Text) && len(c.Judge(w.Text).Suggestions) == 0
	})
}

// isPartOf reports whether a class is in the CSS of others, as step is in that
// of daisyUI's steps. Tailwind 3 makes CSS for such a class itself.
func (c *checker) isPartOf(class string, others []string) bool {
	if c.missing.version == 3 || len(others) == 0 || strings.ContainsAny(class, ":[(") {
		return false
	}
	css, err := c.build(others)
	return err == nil && slices.Contains(classfind.Styled("", css).Classes, class)
}

// The classes that start with a bracket are [color:red] and [&_svg]:flex.
var (
	bracketRe   = lazyregexp.New(`^!?[\[\]]`)
	bracketedRe = lazyregexp.New(`^!?\[(?:[a-z-]+:|.*\]:[-!\[a-z*@])`)
)

var functionRe = lazyregexp.New(`(?:^|[-:!])(?:calc|min|max|clamp|minmax|repeat|rgba?|hsla?|url|var)\(`)

// spaced puts together a class that is written with spaces in it, which HTML
// takes for several: w-[calc(100% - 2rem)] or hover: underline. ok is false
// when the first word stands on its own.
func (c *checker) spaced(src string, words []classfind.Word) (class string, f classcheck.Finding, ok bool) {
	first := words[0].Text
	class = first
	isOpen := func(s string) bool {
		if strings.Contains(first, "[") {
			return strings.Count(s, "[") > strings.Count(s, "]")
		}
		return functionRe.MatchString(first) && strings.Count(s, "(") > strings.Count(s, ")")
	}
	variant := strings.HasSuffix(first, c.separator)
	if !isOpen(first) && !variant {
		return class, f, false
	}
	joined, end := first, words[0].Pos+len(first)
	for _, w := range words[1:] {
		if w.Pos < end || strings.TrimSpace(src[end:w.Pos]) != "" { // one can be a string in the other
			break
		}
		class += " " + w.Text
		end = w.Pos + len(w.Text)
		if variant {
			joined += w.Text
			ok = c.Exists(joined)
			break
		}
		joined += "_" + w.Text
		if ok = !isOpen(joined); ok {
			break
		}
	}
	if !ok {
		return first, f, false
	}
	if c.Exists(joined) {
		f.Suggestions = []string{joined}
	} else {
		f = c.Judge(joined) // something else is wrong with it too
	}
	f.Likely = true
	return class, f, true
}

var (
	letterRe    = lazyregexp.New(`\pL`)
	entityRe    = lazyregexp.New(`&#?\w+;`)
	directiveRe = lazyregexp.New(`^@[\w.]*(?:[(,;]|$)`)
	selectorRe  = lazyregexp.New(`^[.#]|^\[[^:]*\]$`)
	proseRe     = lazyregexp.New(`^\pL+[,.;!?]$`)
	// ownStartRe matches classes that take a color and that often are one's own:
	// from-left, to-top.
	ownStartRe = lazyregexp.New(`^(?:from|via|to|accent)-`)
	// regexpRe matches the pieces of a regular expression that looks for classes:
	// class="(btn-[^"]+)", class="text-[a-z]+".
	regexpRe = lazyregexp.New(`^\(|\[\^|\][+*?]$`)
)

// couldBeClass reports whether a word is a class as it is written: not a sign
// between classes, half a class, code of the template, or text with escapes.
func couldBeClass(word string) bool {
	if !letterRe.MatchString(word) || regexpRe.MatchString(word) || strings.HasSuffix(word, "-") || strings.Contains(word, `\`) || entityRe.MatchString(word) {
		return false
	}
	if word != "@container" && directiveRe.MatchString(word) || strings.HasPrefix(word, "::") { // @if(...), @Model.Class, ::Class
		return false
	}
	depth := 0
	for i, r := range word {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
		case '<', '>', '=', '"', ';', '{', '}', '$':
			if depth == 0 {
				return false
			}
		case '\'', '`': // a string that ends or starts there
			if depth == 0 && i > 0 && i < len(word)-1 {
				return false
			}
		}
	}
	return true
}

func (c *checker) message(class string, f classcheck.Finding) string {
	why := ""
	switch {
	case f.Config != "":
		why = ": Tailwind 4 doesn't read " + display(f.Config) + ", which has it; add '" + c.others.atConfig(f.Config) + "' to " + display(c.others.o.inputName())
	case f.Lacks != "":
		why = ": the theme has no " + f.Lacks
	case f.Plugin != "" && c.plugins != "":
		why = ": it is in the plugin " + f.Plugin + ", which " + display(c.plugins) + " doesn't load"
	case f.Plugin != "":
		why = ": it is in the plugin " + f.Plugin + ", which is not loaded"
	case f.Default:
		why = ": only Tailwind's default theme has it"
	}
	m := `unknown class "` + class + `"` + why
	switch {
	case f.Variant != "":
		m = `unknown variant "` + f.Variant + `" in "` + class + `"` + why
	case strings.Contains(class, " "):
		m = `"` + class + `" has a space in it`
	case f.Reason != "":
		m = `"` + class + `" ` + f.Reason
	}
	switch n := len(f.Suggestions); n {
	case 0:
		return m
	case 1:
		return m + `; did you mean "` + f.Suggestions[0] + `"?`
	default:
		return m + `; did you mean "` + strings.Join(f.Suggestions[:n-1], `", "`) + `" or "` + f.Suggestions[n-1] + `"?`
	}
}

// display returns a file's path from the working directory, or in full when it
// is not under it.
func display(file string) string {
	abs, err := filepath.Abs(filepath.FromSlash(file))
	if err != nil {
		return file
	}
	wd, err := os.Getwd()
	if err != nil {
		return abs
	}
	real, _ := filepath.EvalSymlinks(wd) // Tailwind 4 finds files by their real paths
	for _, dir := range []string{wd, real} {
		if rel, err := filepath.Rel(dir, abs); err == nil && filepath.IsLocal(rel) {
			return rel
		}
	}
	return abs
}
