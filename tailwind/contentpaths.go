package tailwind

import (
	"path/filepath"
	"strings"
)

// ContentPath is a place with content: the file Base, or with a Glob the files
// in the folder Base that it matches.
type ContentPath struct{ Base, Glob string }

// ContentPaths says where content is and can come to be, for a program that
// watches the files. patterns are content globs relative to dir. A place that
// is reached through a link is given twice, as Tailwind does (content.js): some
// programs see only changes in the real folder.
func ContentPaths(dir string, patterns []string) []ContentPath {
	var out []ContentPath
	for _, raw := range patterns {
		if isNegated(raw) {
			continue
		}
		for _, p := range expandBraces(literalBrackets(filepath.ToSlash(raw))) {
			base, rest := globStart(dir, p)
			glob := strings.Join(rest, "/")
			out = append(out, ContentPath{base, glob})
			if real := filepath.FromSlash(realPath(base)); real != base {
				out = append(out, ContentPath{real, glob})
			}
		}
	}
	return out
}
