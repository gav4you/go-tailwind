// Package filekind tells the files of a project apart.
package filekind

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/goenv"
)

// FoldersToSkip returns a function that reports whether a folder in a project is
// full of class names that the project does not use. Tailwind would not know:
//
//   - This module in a vendor folder: its source has the names of all utilities.
//   - What the go command keeps, such as the source of the modules that it has
//     downloaded, this one among them. In a CI job that can be in the project,
//     since GitLab passes on only what is in there to the next job.
//
// A source or a pattern that starts in such a folder counts all the same.
func FoldersToSkip() func(folder string) bool {
	setting := goenv.Settings()
	var caches []string
	for _, cache := range []string{goenv.ModuleCache(setting), goenv.BuildCache(setting)} {
		if !filepath.IsAbs(cache) {
			continue
		}
		caches = append(caches, filepath.ToSlash(filepath.Clean(cache)))
		if real, err := filepath.EvalSymlinks(cache); err == nil {
			caches = append(caches, filepath.ToSlash(real))
		}
	}
	return func(folder string) bool {
		folder = filepath.ToSlash(folder)
		return strings.HasSuffix(folder, "/vendor/github.com/gav4you/go4wind") || slices.Contains(caches, folder)
	}
}
