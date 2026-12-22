package tailwind

// Port of parseCandidateFiles in tailwindcss 3.4.17 (MIT) src/lib/content.js.

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ContentPath is a place with content: the file Base, or with a Glob the files
// in the folder Base that it matches.
type ContentPath struct{ Base, Glob string }

var globPartRe = regexp.MustCompile(`[*?\[{]|\(.*\|.*\)`)

// ContentPaths says where content is and can come to be, for a program that
// watches the files. patterns are content globs relative to dir. A place that
// is reached through a link is given twice, as Tailwind does: some programs
// see only changes in the real folder.
func ContentPaths(dir string, patterns []string) []ContentPath {
	var out []ContentPath
	for _, pattern := range patterns {
		if strings.HasPrefix(pattern, "!") {
			continue
		}
		for _, p := range expandBraces(filepath.ToSlash(pattern)) {
			parts := strings.Split(p, "/")
			n := slices.IndexFunc(parts, globPartRe.MatchString)
			if n < 0 {
				n = len(parts)
			}
			base, glob := strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
			if base == "" && n > 0 {
				base = "/"
			}
			if base = filepath.FromSlash(base); !filepath.IsAbs(base) {
				base = filepath.Join(dir, base)
			}
			base = filepath.Clean(base)
			out = append(out, ContentPath{base, glob})
			if real, err := filepath.EvalSymlinks(base); err == nil && real != base {
				out = append(out, ContentPath{real, glob})
			}
		}
	}
	return out
}
