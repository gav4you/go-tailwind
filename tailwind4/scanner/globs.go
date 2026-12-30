package scanner

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
)

// This file says which files a dev server has to watch for new ones. It is a port
// of crates/oxide/src/scanner/detect_sources.rs, and of optimize_patterns in
// crates/oxide/src/glob.rs.

// A Glob is a pattern for files in a folder, such as `**/*.{html,js}`.
type Glob struct{ Folder, Pattern string }

// templates are the extensions of the files that Tailwind expects class names in,
// from crates/oxide/src/scanner/fixtures/template-extensions.txt.
var templates = strings.Fields(`
	html pug gjs gts astro cjs cts jade js jsx mjs mts svelte ts tsx vue md mdx aspx razor handlebars hbs mustache
	php twig erb haml liquid rb rhtml slim eex heex njk nunjucks py tpl rs`)

// globs returns patterns for the files of the sources, by folder. A pattern that
// goes through all of a folder is only for one that nothing is left out of.
func (w *walk) globs() []Glob {
	patterns := map[string][]string{} // by folder
	add := func(folder, pattern string) {
		folder, err := resolve(folder)
		if err == nil && !slices.Contains(patterns[folder], pattern) {
			patterns[folder] = append(patterns[folder], pattern)
		}
	}

	found := slices.Clone(templates)
	for _, file := range w.files {
		extension, _ := extensionOf(file)
		found = append(found, extension)
	}
	slices.Sort(found)
	files := "*.{" + strings.Join(slices.Compact(found), ",") + "}"

	for _, e := range w.entries {
		switch {
		case e.kind == automatic || e.kind == external:
			add(e.base, "*") // for new folders
			partial := map[string]bool{}
			w.addPartial(e.base, partial)
			for folder := range partial {
				if folder != e.base {
					add(folder, "*/"+files)
				}
			}
			for _, folder := range w.whole(e.base, e.base, partial) {
				add(folder, "**/"+files)
			}
		case e.kind == matching:
			folders, pattern := splitPattern(e.pattern)
			folder := inFolder(e.base, folders)
			if pattern != "" {
				add(folder, pattern)
			} else if file, err := resolve(folder); err == nil {
				add(filepath.Dir(file), filepath.Base(file))
				add(file, "")
			}
		}
	}

	var globs []Glob
	for _, folder := range slices.Sorted(maps.Keys(patterns)) {
		list := patterns[folder]
		pattern := list[0]
		if len(list) > 1 {
			slices.Sort(list)
			pattern = "{" + strings.Join(list, ",") + "}"
		}
		globs = append(globs, Glob{folder, pattern})
	}
	return globs
}

// missing returns what Search.Missing says.
func (w *walk) missing() []string {
	var missing []string
	for _, e := range w.entries {
		if e.kind != matching {
			continue
		}
		folders, _ := splitPattern(e.pattern)
		if path := filepath.Join(e.base, folders); !exists(path) {
			missing = append(missing, path)
		}
	}
	slices.Sort(missing)
	return slices.Compact(missing)
}

// splitPattern splits the folders at the start of a pattern off, up to the first
// `*` or `!`. A pattern without a `*` is all folders, also when it names a file.
//
// The base of a source has them already, see locate. They are still there when
// that folder does not exist, and then the pattern counts if it is a full path.
// So does the one for a file, with the mistake that Tailwind makes in readSources:
// it looks for it in the root of the file system.
func splitPattern(pattern string) (folders, rest string) {
	if !strings.Contains(pattern, "*") {
		return pattern, ""
	}
	slash := strings.LastIndex(pattern[:strings.IndexAny(pattern, "*!")], "/")
	return pattern[:max(slash, 0)], pattern[slash+1:]
}

// inFolder returns the path for one that starts from a folder, or in the root of
// the file system.
func inFolder(folder, path string) string {
	switch {
	case path == "" || filepath.IsAbs(path):
		return cmp.Or(path, folder)
	case os.IsPathSeparator(path[0]):
		return filepath.VolumeName(folder) + path
	}
	return folder + string(filepath.Separator) + path
}

// addPartial finds the folders with one in them that the walk left out, and
// reports whether this is one.
func (w *walk) addPartial(folder string, partial map[string]bool) bool {
	for _, f := range w.folders[folder] {
		_, searched := w.folders[f.path]
		if !searched || !f.isLink && w.addPartial(f.path, partial) {
			partial[folder] = true
		}
	}
	return partial[folder]
}

// whole returns the folders in a folder that the walk left nothing out of.
func (w *walk) whole(base, folder string, partial map[string]bool) (whole []string) {
	for _, f := range w.folders[folder] {
		_, searched := w.folders[f.path]
		switch {
		case !searched || ignoredFolders[filepath.Base(f.path)]:
		case partial[f.path]:
			whole = append(whole, w.whole(base, f.path, partial)...)
		case f.path == filepath.Join(base, "public"): // builds often write to it
		default:
			whole = append(whole, f.path)
		}
	}
	return whole
}

// Normalized returns the sources that are looked through, each with the innermost folder
// that has all of its files. It is normalizedSources.
func Normalized(sources []tailwind4.Source, read func(name string) ([]byte, error)) []Glob {
	var globs []Glob
	for _, e := range readSources(sources, rulesOnce(read)) {
		switch e.kind {
		case automatic, external:
			globs = append(globs, Glob{e.base, "**/*"})
		case matching:
			globs = append(globs, Glob{e.base, e.pattern})
		}
	}
	return globs
}
