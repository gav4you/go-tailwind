package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/workers"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// TextOptions says what [BuildText] builds.
type TextOptions struct {
	// CSS is the input CSS. Empty means `@import "tailwindcss";`.
	CSS string
	// FS has the stylesheets that CSS can import, for example an embed.FS with those
	// of the app. The names start from its root, and in an imported stylesheet from the
	// folder of that one. So the input CSS can be in FS too: CSS is then only
	// `@import "./css/input.css";`. Without FS, importing a file is an error.
	//
	// Whoever writes the CSS can get each file in FS into the stylesheet, so it should
	// only have those that they may see.
	FS fs.FS
	// Content are the texts to find class names in, such as pages, templates or
	// only the names with spaces between them. They are read as Tailwind reads an
	// HTML file.
	Content []string
	// Minify, Optimize and Browsers are the same as in Options.
	Minify, Optimize bool
	Browsers         []string
}

// BuildText builds a stylesheet for Tailwind 4 from texts, inside a running app: for
// pages from a database, or when the app starts, from the templates in it.
//
//	res, err := go4wind.BuildText(go4wind.TextOptions{CSS: css, Content: pages, Minify: true})
//
// The CSS is the same that [Build] makes from files. Unlike Build, also with
// [Options.InputCSS], it reads no file but the imports in FS, starts no program and
// runs no JavaScript, so that the texts can be from people whom you don't trust with
// that. In CSS, @import can name files of FS, Tailwind's own stylesheets, such as
// "tailwindcss/theme", go4wind's own, such as "go4wind/extra.css", those of
// [tailwind4.PackageNames], and addresses on the web, which are left to the browser, and
// @plugin the plugins that are written in Go, which [tailwind4.PluginNames] lists. Any
// other name is an error, and so is @config. A folder in source(…) or @source gives a
// warning.
//
// A few lines of CSS can ask for more than a computer can hold. That is an error too:
// when brackets are nested more than 1,000 levels deep, or when the CSS gets larger
// than about 10 MB and 100 times the length of the texts, or than 3 MB and 10 times
// their length with Minify, Optimize or Browsers. Up to there, a harmful text of
// 100 KB can still take three seconds and 1 GB, so limit the length of what others
// write, and how many builds run at the same time. After an error, use the stylesheet
// of the last build that had none.
//
// The CSS can be put in a <style> element: it never has the end of one in it. But a
// class name can have any CSS in it, as in [background:url(…)], so those who write
// the texts can change how a page with the stylesheet looks, and what it loads.
//
// Any number of goroutines can call BuildText at once. It keeps nothing for the next
// build, so an app that needs the same stylesheet again has to keep it.
func BuildText(o TextOptions) (res Result, err error) {
	err = guard(func() error { return o.build(&res) })
	if err != nil {
		return Result{Version: 4}, err
	}
	return res, nil
}

// maxTextCSS is the tailwind4.Options.MaxCSS for texts that others wrote.
const maxTextCSS = 10_000_000

// maxMinified is how long the CSS can get out of texts of this length when it is
// minified too, which takes up to 250 times its memory. All classes and themes of
// daisyUI with 5,000 others, 96 KB of names, make 1.8 MB, and 810 KB of names 6 MB.
func maxMinified(length int) int { return 3_000_000 + 10*length }

func (o TextOptions) build(res *Result) error {
	css := cmp.Or(o.CSS, `@import "tailwindcss";`)
	if s, _ := filekind.FindSign(css); s.Kind == filekind.Loads3 {
		return fmt.Errorf("go4wind: the stylesheet is for Tailwind 3, because it has %s, and BuildText is only for Tailwind 4", s.Text)
	}
	content := foundNames{scanner.NewContent()}
	content.Set("input.css", css) // it uses variables of the theme
	length := len(css)
	for _, text := range o.Content {
		length += len(text)
	}
	imported := map[string]bool{}
	c, err := tailwind4.Compile(css, tailwind4.Options{
		From: "input.css",
		LoadStylesheet: func(id, folder string) (tailwind4.Stylesheet, error) {
			sheet, err := o.findStylesheet(id, folder)
			if path.Ext(sheet.Path) == ".css" && !sheet.IsBuiltIn() {
				content.Set("FS/"+sheet.Path, sheet.Content)
			}
			if !imported[sheet.Path] {
				imported[sheet.Path] = true
				length += len(sheet.Content)
			}
			return sheet, err
		},
		LoadModule: loadGoPlugin,
		MaxCSS:     maxTextCSS,
	})
	if err != nil {
		return err
	}
	errs := make([]error, len(o.Content))
	workers.Each(len(o.Content), func(i int) {
		errs[i] = guard(func() error { return content.Set(strconv.Itoa(i)+".html", o.Content[i]) })
	})
	if err := errors.Join(errs...); err != nil {
		return err
	}
	names := content.Candidates()
	classes := (&tailwind4Engine{}).classesIn(names, c)
	if css, err = c.Build(classes); err != nil {
		return err
	}
	last := Options{Minify: o.Minify, Optimize: o.Optimize, Browsers: o.Browsers}
	most := maxMinified(length)
	if last.isOptimized() && len(css) > most {
		return errors.New("go4wind: the CSS gets too large to minify: something in the stylesheet or in a class name repeats itself too many times")
	}
	out, err := last.finish(css, 4, most)
	if err != nil {
		return err
	}
	*res = Result{
		CSS:        styleEnd.ReplaceAllString(out.CSS, `<\/$1`),
		Candidates: len(names),
		Version:    4,
		Warnings:   slices.Concat(c.Warnings(), unclosed(c), openImports(c), lateImports(c), withoutEffect(c, css, classes, map[string]*use{}), unusedSources(c), last.withoutLayers(), leftOut(out.Skipped, places4(c, starts(out.Skipped)))),
	}
	return nil
}

// styleEnd finds what would end a <style> element. In CSS, a slash after a backslash
// is only a slash.
var styleEnd = lazyregexp.New(`(?i)</(style)`)

// findStylesheet reads a file of FS that a stylesheet in that folder imports, or returns
// the stylesheet of a package that is built in. It is not called for Tailwind's own.
func (o TextOptions) findStylesheet(id, folder string) (sheet tailwind4.Stylesheet, err error) {
	fail := func(why string) (tailwind4.Stylesheet, error) {
		return sheet, &tailwind4.Error{Message: fmt.Sprintf("Cannot import %q%s", id, why)}
	}
	name := path.Join(folder, id)
	if sheet, ok := tailwind4.PackageStylesheet(id); ok {
		return sheet, nil
	}
	switch {
	case !strings.HasPrefix(id, "./") && !strings.HasPrefix(id, "../"):
		return fail(", because BuildText only has go4wind's own stylesheets and the packages tailwindcss, " + strings.Join(tailwind4.PackageNames(), " and ") + ". The name of a file starts with ./ or ../")
	case o.FS == nil:
		return fail(", because TextOptions.FS is not set")
	case !fs.ValidPath(name):
		return fail(", because it is outside of TextOptions.FS")
	}
	for _, name := range []string{name, name + ".css", path.Join(name, "index.css")} { // as for files
		text, readErr := fs.ReadFile(o.FS, name)
		if readErr != nil {
			if err == nil {
				err = readErr
			}
			continue
		}
		sheet = tailwind4.Stylesheet{Content: jsmodule.Text(text), Base: path.Dir(name), Path: name}
		if s, _ := filekind.FindSign(sheet.Content); s.Kind == filekind.Loads3 {
			return fail(", because it is for Tailwind 3: it has " + s.Text)
		}
		return sheet, nil
	}
	return fail(": " + err.Error())
}

// loadGoPlugin loads a plugin that is written in Go.
func loadGoPlugin(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
	module, ok := tailwind4.LoadGoPlugin(r)
	if ok {
		return module, nil
	}
	message := fmt.Sprintf("Cannot load the %s %q, because BuildText reads no JavaScript", r.Kind, r.ID)
	if r.Kind == tailwind4.PluginModule {
		message += ". The plugins that are written in Go are " + strings.Join(tailwind4.PluginNames(), ", ")
	}
	return module, &tailwind4.Error{Message: message}
}

// unusedSources returns warnings for the places in a stylesheet where Tailwind would
// look for files.
func unusedSources(c *tailwind4.Compiler) (warnings []string) {
	const why = " has no effect, because BuildText looks for class names only in Content"
	if root := c.Root(); root != nil && !root.None {
		warnings = append(warnings, fmt.Sprintf("source(%q)", root.Pattern)+why)
	}
	for _, s := range c.Sources() {
		if !s.Negated {
			warnings = append(warnings, fmt.Sprintf("@source %q", s.Pattern)+why)
		}
	}
	return warnings
}
