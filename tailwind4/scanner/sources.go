package scanner

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file is a port of crates/oxide/src/scanner/sources.rs: it turns the
// sources of a stylesheet into folders to walk through and rules for them.

// An entry is a source in the form that the walk uses.
type entry struct {
	kind    kind
	base    string // a folder
	pattern string // starts with a `/`, which is the base
}

type kind int

const (
	// Everything in the base, except what is ignored: `@source "./src"`.
	automatic kind = iota
	// The same for a folder that is ignored itself. Only binary files are left
	// out of it: `@source "../node_modules/my-library"`.
	external
	// The files that the pattern matches: `@source "./src/*.html"`.
	matching
	// The pattern is a line of an ignore file: `@source not "./src/*.html"`.
	ignoring
)

// readSources returns the entries for sources.
func readSources(sources []tailwind4.Source, read readFile) []entry {
	var entries []entry
	for _, s := range sources {
		for _, pattern := range expandBraces(s.Pattern) {
			e := locate(s.Base, pattern)
			switch {
			case s.Negated:
				e.kind = ignoring
			case e.pattern != allFiles && !isFolder(inFolder(e.base, e.pattern)):
				// (The second condition is an oversight in Tailwind: it was meant to
				// see whether the pattern is a folder in the base, but the pattern
				// starts with a `/`, so this looks in the root of the file system,
				// or of the drive on Windows.)
				e.kind = matching
			case inIgnoredFolder(e.base) || ignoredByGit(e.base, read):
				e.kind = external
			}
			entries = append(entries, e)
		}
	}
	return restrict(entries)
}

// allFiles is the pattern for everything in the base.
const allFiles = "/**/*"

// locate moves the folders at the start of a pattern to the base, up to the
// first one with a `*`.
func locate(base, pattern string) entry {
	resolved, err := resolve(jsmodule.OnDisk(base))
	if err != nil {
		return entry{base: base, pattern: pattern}
	}
	base = resolved

	volume := filepath.VolumeName(pattern) // such as `C:` on Windows
	pattern = filepath.ToSlash(pattern[len(volume):])
	if volume != "" || strings.HasPrefix(pattern, "/") {
		base = cmp.Or(volume, filepath.VolumeName(base)) + string(filepath.Separator)
	}
	parts := slices.DeleteFunc(strings.Split(pattern, "/"), func(part string) bool { return part == "" || part == "." })
	for i, part := range parts {
		last := i == len(parts)-1
		if strings.Contains(part, "*") || last && part != ".." && !isFolder(filepath.Join(base, part)) {
			return entry{base: base, pattern: "/" + strings.Join(parts[i:], "/")}
		}
		base = jsmodule.OnDisk(filepath.Join(base, part))
	}
	return entry{base: base, pattern: allFiles}
}

// resolve returns the absolute path of a file or folder, without links. The
// empty path is the current folder.
func resolve(path string) (string, error) {
	if !filepath.IsAbs(path) {
		current, err := os.Getwd()
		if err != nil {
			return "", err
		}
		// Not filepath.Join, because `link/..` is not the folder of the link
		path = current + string(filepath.Separator) + path
	}
	if filepath.Separator == '\\' {
		path = filepath.Clean(path) // but on Windows it is, and `missing/..` exists
	}
	return filepath.EvalSymlinks(path)
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// isIn tells whether a path is a folder or something in it.
func isIn(path, folder string) bool {
	rest, ok := strings.CutPrefix(path, folder)
	return ok && (rest == "" || os.IsPathSeparator(rest[0]) || strings.HasSuffix(folder, string(filepath.Separator)))
}

// upwards goes through a folder and those that it is in.
func upwards(folder string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for yield(folder) {
			parent := filepath.Dir(folder)
			if parent == folder {
				return
			}
			folder = parent
		}
	}
}

// inIgnoredFolder tells whether a folder is one that Tailwind ignores by
// default, such as node_modules, or in one.
func inIgnoredFolder(folder string) bool {
	for path := range upwards(folder) {
		if ignoredFolders[filepath.Base(path)] {
			return true
		}
	}
	return false
}

// ignoredByGit tells whether a .gitignore file ignores a folder. Outside of a
// git repository the ones above the current folder do not count.
func ignoredByGit(folder string, read readFile) bool {
	repository := inRepository(folder)
	current, _ := resolve("")

	for path := range upwards(folder) {
		// A folder's own rules are not about the folder
		if path != folder {
			rules := readRules(filepath.Join(path, ".gitignore"), read)
			if verdict := rules.checkParents(relative(folder, path)); verdict == ignored {
				return true
			}
		}
		if repository && exists(filepath.Join(path, ".git")) || !repository && isIn(current, path) {
			break
		}
	}
	return false
}

// relative returns what a path in a folder is called from there, with `/`.
func relative(path, folder string) string {
	return strings.TrimPrefix(filepath.ToSlash(path[len(folder):]), "/")
}

// restrict adds rules that keep the walk out of folders with nothing to find.
// The walk goes through all of the folder of a source. For `src/ba*/*.html`
// these rules leave only what can match:
//
//	*
//	!/ba*/
//	!/ba*/*.html (from the source itself)
func restrict(entries []entry) []entry {
	inside := func(folder string, roots []string) bool {
		return slices.ContainsFunc(roots, func(root string) bool { return isIn(folder, root) })
	}
	// The folders that are searched as a whole, and those of the patterns
	var whole, bases []string
	for _, e := range entries {
		if e.kind == automatic || e.kind == external || e.kind == matching && strings.Contains(e.pattern, "**") {
			whole = append(whole, e.base)
		}
		if e.kind == matching {
			bases = append(bases, e.base)
		}
	}

	var result []entry
	restricted := map[string]bool{}
	for _, e := range entries {
		if e.kind != matching || inside(e.base, whole) {
			result = append(result, e)
			continue
		}

		if !restricted[e.base] {
			restricted[e.base] = true
			// Other folders to search can be in this one
			nested := func(folder string) bool { return folder != e.base && isIn(folder, e.base) }
			all := "*"
			if slices.ContainsFunc(whole, nested) || slices.ContainsFunc(bases, nested) {
				all = "/*"
			}
			result = append(result, entry{kind: ignoring, base: e.base, pattern: all})
		}
		for i := 1; i < len(e.pattern); i++ {
			if e.pattern[i] == '/' {
				result = append(result, entry{kind: ignoring, base: e.base, pattern: "!" + e.pattern[:i+1]})
			}
		}
		result = append(result, e)
	}
	return result
}

// IgnoredByGit reports whether git ignores a file: because of a .gitignore file in one of
// the folders above it, up to the one with the repository.
func IgnoredByGit(file string) bool { return ignoredByGit(file, jsmodule.FromDisk) }
