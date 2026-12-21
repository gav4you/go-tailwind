package tailwind

// Content globs: the subset of fast-glob that Tailwind configs use in
// practice: brace expansion, `**`, `*`, `?`, `[...]`, negation with a leading
// `!`, dotfiles excluded (fast-glob's default dot: false). Symlinked
// directories are not followed.

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// expandBraces expands {a,b} alternatives (nested allowed).
func expandBraces(p string) []string {
	depth, start := 0, -1
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 {
				inner := p[start+1 : i]
				alts := splitBraceAlts(inner)
				if len(alts) < 2 {
					continue
				}
				var out []string
				for _, a := range alts {
					out = append(out, expandBraces(p[:start]+a+p[i+1:])...)
				}
				return out
			}
		}
	}
	return []string{p}
}

func splitBraceAlts(s string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[last:i])
				last = i + 1
			}
		}
	}
	return append(out, s[last:])
}

func hasGlobMeta(seg string) bool { return strings.ContainsAny(seg, "*?[{") }

// matchSegments matches path segments against pattern segments.
func matchSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		if matchSegments(pat[1:], segs) {
			return true
		}
		if len(segs) > 0 && !strings.HasPrefix(segs[0], ".") {
			return matchSegments(pat, segs[1:])
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	if strings.HasPrefix(segs[0], ".") && !strings.HasPrefix(pat[0], ".") {
		return false
	}
	ok, err := path.Match(pat[0], segs[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], segs[1:])
}

// GlobFiles resolves content globs relative to dir and returns absolute,
// slash-separated, sorted file paths.
func GlobFiles(dir string, patterns []string) ([]string, error) {
	type pat struct {
		base string
		segs []string
	}
	var pos, neg []pat
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	for _, raw := range patterns {
		negate := strings.HasPrefix(raw, "!")
		raw = strings.TrimPrefix(raw, "!")
		for _, p := range expandBraces(filepath.ToSlash(raw)) {
			if !path.IsAbs(p) && !filepath.IsAbs(p) {
				p = filepath.ToSlash(filepath.Join(dir, p))
			}
			p = path.Clean(p)
			parts := strings.Split(p, "/")
			i := 0
			for i < len(parts) && !hasGlobMeta(parts[i]) {
				i++
			}
			pt := pat{base: strings.Join(parts[:i], "/"), segs: parts[i:]}
			if negate {
				neg = append(neg, pt)
			} else {
				pos = append(pos, pt)
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range pos {
		if len(p.segs) == 0 {
			if st, err := os.Stat(p.base); err == nil && !st.IsDir() && !seen[p.base] {
				seen[p.base] = true
				out = append(out, p.base)
			}
			continue
		}
		root := filepath.FromSlash(p.base)
		if p.base == "" {
			root = "/"
		}
		err := filepath.WalkDir(root, func(fp string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, fp)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if rel != "." && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !matchSegments(p.segs, strings.Split(rel, "/")) {
				return nil
			}
			abs := filepath.ToSlash(fp)
			for _, n := range neg {
				if r, err := filepath.Rel(filepath.FromSlash(n.base), fp); err == nil && !strings.HasPrefix(r, "..") {
					if matchSegments(n.segs, strings.Split(filepath.ToSlash(r), "/")) {
						return nil
					}
				}
			}
			if !seen[abs] {
				seen[abs] = true
				out = append(out, abs)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}
