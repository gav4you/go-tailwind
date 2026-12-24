package gotw

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go-tailwind/internal/classcheck"
	"github.com/gav4you/go-tailwind/internal/classfind"
	"github.com/gav4you/go-tailwind/tailwind"
)

// CheckOptions says what Check goes by, besides the build's own Options.
type CheckOptions struct {
	// Files are checked instead of the files that the content globs match.
	// Unlike the globs, they are relative to the working directory.
	Files []string
	// CSS are globs, relative to Dir, of more stylesheets whose classes the
	// project uses: ones outside Dir or in node_modules.
	CSS []string
	// Ignore are classes not to report. A * stands for any text: "js-*".
	Ignore []string
	// Strict also reports the classes that do not look like Tailwind's.
	Strict bool
}

// Problem is a class that has no effect.
type Problem struct {
	File        string   `json:"file"`
	Line        int      `json:"line"`
	Column      int      `json:"column"` // counted in characters, from 1
	Class       string   `json:"class"`
	Message     string   `json:"message"`
	Suggestions []string `json:"suggestions,omitempty"` // classes that exist, the likeliest first
}

// String returns "file:line:column: message", which editors turn into a link.
func (p Problem) String() string {
	return fmt.Sprintf("%s:%d:%d: %s", p.File, p.Line, p.Column, p.Message)
}

// CheckResult is what Check found.
type CheckResult struct {
	Problems []Problem // in the order of Files, from the top of each
	Files    []string  // the files checked
	Classes  int       // the classes in them
}

// Check looks for misspelled and unknown classes: ones that Tailwind makes no
// CSS for and that are not the project's own. In a test:
//
//	res, err := gotw.Check(options, gotw.CheckOptions{})
//	if err != nil {
//		t.Fatal(err)
//	}
//	for _, p := range res.Problems {
//		t.Error(p)
//	}
//
// It reads class attributes, the arguments of class helpers such as templ.KV
// and clsx, fields and variables named for classes, and other strings that
// are plainly lists of classes. Files in node_modules and vendor are left out,
// and so are generated Go files.
//
// The project's own classes are those in the input CSS, in the stylesheets
// and <style> elements under Dir and in the folders of its front ends, and in
// the selectors that its scripts look up. A class that is in none of these is reported when it looks like one of
// Tailwind's: it has a variant, a value in brackets, a number or a colour
// that the config lacks, or it is a letter away from a class that exists. A
// name like card-title or js-toggle is only reported with Strict.
func Check(o Options, co CheckOptions) (res CheckResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("gotw: %v", r)
		}
	}()
	if err := o.check(); err != nil {
		return res, err
	}
	// The config and the files are those of a build
	b := NewBuilder(o)
	if err := b.loadVersion(); err != nil {
		return res, err
	}
	if b.version == 4 {
		return res, errors.New("gotw: class names can't be checked with Tailwind 4 yet, only with Tailwind 3")
	}
	if err := b.loadInput(); err != nil {
		return res, err
	}
	if _, err := b.loadConfig(); err != nil {
		return res, err
	}
	o, cfg := b.o, b.cfg
	files := co.Files
	if len(files) == 0 {
		if len(cfg.Content) == 0 {
			return res, fmt.Errorf("gotw: no files to check: neither the config nor the options have content globs")
		}
		if files, err = contentFiles(o.Dir, cfg.Content); err != nil {
			return res, err
		}
		if len(files) == 0 {
			return res, fmt.Errorf("gotw: no files to check: %q matches none in %s", cfg.Content, o.Dir)
		}
	}
	own, err := findOwnClasses(o, co, cfg)
	if err != nil {
		return res, err
	}
	c := checker{Checker: classcheck.New(tailwind.NewContext(cfg), cfg.Prefix, cfg.Separator, own.has), strict: co.Strict, separator: cfg.Separator}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			return res, err
		}
		if skipped(file, text) {
			continue
		}
		problems, classes := c.check(file, string(text))
		res.Problems = append(res.Problems, problems...)
		res.Classes += classes
		res.Files = append(res.Files, file)
	}
	return res, nil
}

// contentFiles returns the files that the content globs match and that are
// the project's own.
func contentFiles(dir string, globs []string) ([]string, error) {
	files, err := tailwind.GlobFiles(dir, globs)
	if err != nil {
		return nil, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(files, func(file string) bool {
		rel, err := filepath.Rel(dir, filepath.FromSlash(file))
		return err == nil && slices.ContainsFunc(strings.Split(filepath.ToSlash(rel), "/"), isOthers)
	}), nil
}

// isOthers reports whether a folder has other projects' code in it.
func isOthers(name string) bool { return name == "node_modules" || name == "vendor" }

var generatedRe = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`)

// skipped reports whether a file is not one that classes are written in. The
// Go files that templ generates repeat the classes of the .templ files.
func skipped(file string, b []byte) bool {
	return isStylesheet(file) || bytes.IndexByte(b, 0) >= 0 || filepath.Ext(file) == ".go" && generatedRe.Match(b)
}

func isStylesheet(file string) bool {
	switch filepath.Ext(file) {
	case ".css", ".scss", ".sass", ".less", ".pcss", ".postcss", ".styl":
		return true
	}
	return false
}

// ---- checking a file ----

type checker struct {
	*classcheck.Checker
	strict    bool
	separator string
}

// list is a list of classes and how many of them there are.
type list struct {
	classfind.List
	exist     int
	utilities int // those that can be nothing but Tailwind's: p-4, hover:flex
}

// lists returns the lists of classes in a file.
func (c *checker) lists(file, src string) []list {
	var out []list
	for _, found := range classfind.Find(file, src) {
		l := list{List: found}
		if l.Kind != classfind.Attr {
			l.Words = slices.DeleteFunc(l.Words, func(w classfind.Word) bool { return selectorRe.MatchString(w.Text) })
		}
		for _, w := range l.Words {
			if c.Exists(w.Text) {
				l.exist++
				if strings.ContainsAny(w.Text, "-:/[") && c.Has(w.Text) {
					l.utilities++
				}
			}
		}
		if (l.Kind == classfind.Text || l.Kind == classfind.Loose) && (l.utilities < 2 || l.exist*2 < len(l.Words)) {
			continue // any other text
		}
		out = append(out, l)
	}
	return out
}

// check returns the problems in a file and how many classes it has.
func (c *checker) check(file, src string) (problems []Problem, classes int) {
	lists := c.lists(file, src)
	exist, utilities := 0, 0
	for _, l := range lists {
		classes += len(l.Words)
		exist += l.exist
		utilities += l.utilities
	}
	mostExist := utilities >= 5 && exist*5 >= classes*4

	type found struct {
		pos int
		Problem
	}
	var all []found
	for _, l := range lists {
		for i := 0; i < len(l.Words); i++ {
			w := l.Words[i]
			if c.Exists(w.Text) {
				continue
			}
			class, f, ok := c.spaced(src, l.Words[i:])
			if ok {
				i += strings.Count(class, " ")
			} else if !couldBeClass(w.Text) {
				continue
			} else if f = c.Judge(w.Text); !f.Likely {
				// Next to Tailwind's classes, or in a file of them, one that is
				// close to another of them is a slip as well.
				near := len(f.Suggestions) > 0 && (l.utilities >= 2 || mostExist && strings.Contains(w.Text, "-")) && !c.hasFamily(l, w.Text)
				if !near && (!c.strict || l.Kind == classfind.Loose || l.Kind == classfind.Code && l.exist == 0) {
					continue
				}
			}
			all = append(all, found{w.Pos, Problem{Class: class, Message: message(class, f), Suggestions: f.Suggestions}})
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.pos - b.pos })
	name := display(file)
	line, start, at := 1, 0, 0
	for i, p := range all {
		if i > 0 && p.pos == all[i-1].pos {
			continue
		}
		for ; at < p.pos; at++ {
			if src[at] == '\n' {
				line, start = line+1, at+1
			}
		}
		p.File, p.Line, p.Column = name, line, utf8.RuneCountInString(src[start:p.pos])+1
		problems = append(problems, p.Problem)
	}
	return problems, classes
}

// hasFamily reports whether a class is one of a set that is not Tailwind's,
// going by the class it is written with: "bi bi-repeat", "card card-title".
func (c *checker) hasFamily(l list, class string) bool {
	family, _, ok := strings.Cut(class, "-")
	return ok && !c.Has(family) && slices.ContainsFunc(l.Words, func(w classfind.Word) bool { return w.Text == family })
}

var functionRe = regexp.MustCompile(`(?:^|[-:!])(?:calc|min|max|clamp|minmax|repeat|rgba?|hsla?|url|var)\(`)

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
		if strings.TrimSpace(src[end:w.Pos]) != "" {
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
	letterRe    = regexp.MustCompile(`\pL`)
	entityRe    = regexp.MustCompile(`&#?\w+;`)
	directiveRe = regexp.MustCompile(`^@[\w.]*(?:\(|$)`)
	selectorRe  = regexp.MustCompile(`^[.#]|^\[[^:]*\]$`)
)

// couldBeClass reports whether a word is a class as it is written: not a sign
// between classes, half a class, code of the template, or text with escapes.
func couldBeClass(word string) bool {
	if !letterRe.MatchString(word) || strings.HasSuffix(word, "-") || strings.Contains(word, `\`) || entityRe.MatchString(word) {
		return false
	}
	if word != "@container" && directiveRe.MatchString(word) { // @if(...), @Model.Class
		return false
	}
	depth := 0
	for _, r := range word {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
		case '<', '>', '=', '"', ';', '{', '}', '$':
			if depth == 0 {
				return false
			}
		}
	}
	return true
}

func message(class string, f classcheck.Finding) string {
	m := `unknown class "` + class + `"`
	if f.Variant != "" {
		m = `unknown variant "` + f.Variant + `" in "` + class + `"`
	} else if strings.Contains(class, " ") {
		m = `"` + class + `" has a space in it`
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
	rel, err := filepath.Rel(wd, abs)
	if err != nil || path.Clean(filepath.ToSlash(rel)) == ".." || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return abs
	}
	return rel
}
