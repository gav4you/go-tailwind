package tailwind

// Content globs. GlobFiles selects the files Tailwind 3 selects:
// parseCandidateFiles (src/lib/content.js) splits a pattern into the literal
// folder it starts in and the rest, and fast-glob 3.3.3 walks from there and
// matches with picomatch 2.3.2 (globseg.go).
//
// Here one walk follows all patterns at once: a folder is read once however
// many patterns reach it, and not at all when no pattern can match below it or
// a "!" pattern leaves it out.
//
// Two differences from fast-glob, neither of which loses a class: a file is
// listed once even when links give it several paths, and a link that leads
// back to a folder above it is not followed round and round. One from
// Tailwind: except on Windows, a backslash escapes the next character. Tailwind
// turns it into a slash, which slashGlob does for the globs of a config file.
// EscapeGlob writes what works everywhere.
//
// And one that keeps class names out: see filekind.FoldersToSkip.

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/workers"
)

// expandBraces expands alternatives such as {a,b} and ranges such as {1..3} (nested allowed).
func expandBraces(p string) []string {
	depth, start := 0, -1
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case '[':
			i = endOfBracket(p, i)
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
					alts = expandRange(inner)
				}
				if alts == nil { // braces like these stay, but there can be others in them
					if alts = expandBraces(inner); len(alts) == 1 && alts[0] == inner {
						continue
					}
					for i, a := range alts {
						alts[i] = "{" + a + "}"
					}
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
		case '[':
			i = endOfBracket(s, i)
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

// endOfBracket returns where the bracket at i is closed, or i if it isn't. Braces and commas between
// the two are characters like others.
func endOfBracket(p string, i int) int {
	depth := 0
	for j := i; j < len(p); j++ {
		switch p[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return i
}

// expandRange returns what a range in braces stands for, such as 1..3, 3..1, 01..12, a..e or
// 0..100..25, as fill-range 7.1.1 does. Tailwind stops at more than 1,000 numbers. For all others it
// returns nil: fast-glob makes something of them too, but nobody can want that. {A..z} has [ and ] in
// it, and {1.5..3} is any of the characters in it.
func expandRange(text string) (parts []string) {
	m := rangeRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	step := 1
	if m[7] != "" {
		n, err := strconv.Atoi(m[7])
		if err != nil {
			return nil
		}
		step = max(n, -n, 1)
	}
	if m[1] == "" { // letters
		from, to := (m[3] + m[5])[0], (m[4] + m[6])[0]
		for _, n := range steps(int(from), int(to), step) {
			parts = append(parts, string(rune(n)))
		}
		return parts
	}
	from, err1 := strconv.Atoi(m[1])
	to, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return nil
	}
	width := 0 // if one of the numbers starts with a zero, all get the length of the longest
	if slices.ContainsFunc([]string{m[1], m[2], m[7]}, paddedRe.MatchString) {
		width = max(len(m[1]), len(m[2]), len(m[7]), 1)
	}
	for _, n := range steps(from, to, step) {
		parts = append(parts, fmt.Sprintf("%0*d", width, n))
	}
	return parts
}

// steps lists the numbers of a range, up or down, or none if they are too many.
func steps(from, to, step int) (numbers []int) {
	length := max(from, to) - min(from, to)
	if length < 0 || length/step >= 1000 {
		return nil
	}
	if from > to {
		step = -step
	}
	for i := range length/max(step, -step) + 1 {
		numbers = append(numbers, from+i*step)
	}
	return numbers
}

// slashGlob returns a content glob of a config file as Tailwind reads it. It may have
// been written on Windows, as .\views\**\*.html, and is the same on every system.
func slashGlob(p string) string { return strings.ReplaceAll(p, `\`, "/") }

// EscapeGlob returns the content glob that matches just the file or folder with
// this path, also when its name has characters that mean something in globs.
func EscapeGlob(path string) string {
	escaped := `\$0`
	if filepath.Separator == '\\' {
		escaped = "[$0]" // a backslash is a slash there
	}
	path = globCharRe.ReplaceAllString(filepath.ToSlash(path), escaped)
	if strings.HasPrefix(path, "!") {
		path = "./" + path
	}
	return path
}

var (
	globCharRe    = lazyregexp.New(`[()\[\]{}*?|\\]`)
	globBracketRe = lazyregexp.New(`(?s)\\.|\[.[^\]]*\]`)
	bracketRe     = lazyregexp.New(`[()\[\]{}]`)
)

// literalBrackets writes [(] as \(, which is the same.
func literalBrackets(p string) string {
	return globBracketRe.ReplaceAllStringFunc(p, func(s string) string {
		if len(s) == 3 && strings.Contains("()[]{}*?|", s[1:2]) {
			return `\` + s[1:2]
		}
		return s
	})
}

// glob is a pattern as the segments of an absolute path. The states of a glob
// are the segments that a path can have reached, one bit each; the bit after
// the last segment means that the whole pattern matched.
type glob struct {
	root string // what the path starts with: "" on Unix, a drive on Windows
	segs []globSeg
	base int    // how many leading segments name the folder it starts in
	dir  string // the path of that folder
	real string // and its real path
	dot  bool   // wildcards also match names that start with a dot

	opensOnly, findsOnly bool // see withOpener
	deep                 int  // how many segments there are before the first with "**"
}

// step moves the states on by one name of the path.
func (g *glob) step(states uint64, name string) uint64 {
	var next uint64
	for i, s := range g.segs {
		if states&(1<<i) == 0 {
			continue
		}
		if s.any {
			if g.dot || name[0] != '.' {
				next |= 1 << i
			}
		} else if s.match(name) {
			next |= 1 << (i + 1)
			if s.ends {
				next |= 1 << len(g.segs)
			}
		}
	}
	return g.skipAny(next)
}

// skipAny adds the states in which a "**" stands for no folder at all.
func (g *glob) skipAny(states uint64) uint64 {
	for i, s := range g.segs {
		if s.any && states&(1<<i) != 0 {
			states |= 1 << (i + 1)
		}
	}
	return states
}

func (g *glob) matched(states uint64) bool { return states>>len(g.segs) != 0 && !g.opensOnly }
func (g *glob) open(states uint64) bool    { return states&(1<<len(g.segs)-1) != 0 }

// GlobFiles resolves content globs relative to dir and returns absolute,
// slash-separated, sorted file paths.
func GlobFiles(dir string, patterns []string) ([]string, error) {
	infos, err := globInfo(dir, patterns, false)
	files := make([]string, len(infos))
	for i, f := range infos {
		files[i] = f.Path
	}
	return files, err
}

// FileInfo is a file found by [GlobInfo]. Size and ModTime are those of the real
// file when Path is a link.
type FileInfo struct {
	Path    string
	Size    int64
	ModTime time.Time
}

// GlobInfo is [GlobFiles] with each file's size and modification time, which on
// Windows come with the folder listing at no extra cost.
func GlobInfo(dir string, patterns []string) ([]FileInfo, error) {
	return globInfo(dir, patterns, true)
}

func globInfo(dir string, patterns []string, sizes bool) ([]FileInfo, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var want, linked, skip, prune []*glob
	reals := map[string]string{}
	realOf := func(path string) string {
		real, ok := reals[path]
		if !ok {
			real = realPath(path)
			reals[path], reals[real] = real, real
		}
		return real
	}
	for _, raw := range patterns {
		for _, p := range expandBraces(literalBrackets(strings.TrimRight(filepath.ToSlash(raw), "/"))) {
			if braceRangeRe.MatchString(globBracketRe.ReplaceAllString(p, "x")) { // one that expandRange leaves
				return nil, fmt.Errorf("content pattern %q: the range in it has too many parts, or no numbers or letters at its ends, as in {1..3} and {a..e}", raw)
			}
			negated := isNegated(p)
			if negated {
				p = p[1:]
			}
			base, rest := globStart(dir, p)
			// Like Tailwind, also start from the real path of a linked
			// folder, which "!" patterns can treat differently.
			bases := []string{base}
			if real := realOf(base); real != filepath.ToSlash(base) {
				bases = append(bases, real)
			}
			for i, base := range bases {
				if strings.HasSuffix(p, "/") && len(rest) > 0 && (negated || isDynamic(base, rest)) {
					continue // src/*/{,lib}: no file matches src/*/, but src/{,lib} is also src
				}
				start, names := base, rest
				if runtime.GOOS == "windows" {
					start, names = splitQuestionMark(base, rest, negated)
				}
				g, err := newGlob(start, names, negated)
				if err != nil {
					return nil, fmt.Errorf("content pattern %q: %w", raw, err)
				}
				g.dir, g.real = start, realOf(start)
				if negated {
					skip = append(skip, g)
					if len(g.segs) > 0 && prunes(base, rest) {
						g, _ = newGlob(start, names, false)
						prune = append(prune, g)
					}
					continue
				}
				if i == 0 {
					want = append(want, g.withOpener(names)...)
				} else {
					linked = append(linked, g.withOpener(names)...)
				}
			}
		}
	}
	files := walkGlobs(want, skip, prune, sizes)
	if len(skip) > 0 {
		files = append(files, walkGlobs(linked, skip, prune, sizes)...)
	}
	// A file that links give several paths has the first of them.
	if len(linked) > 0 || slices.ContainsFunc(files, func(f globFound) bool { return f.real != f.file.Path }) {
		seen := map[string]bool{}
		files = slices.DeleteFunc(files, func(f globFound) bool {
			defer func() { seen[f.real] = true }()
			return seen[f.real]
		})
	}
	slices.SortFunc(files, func(a, b globFound) int { return strings.Compare(a.file.Path, b.file.Path) })
	out := make([]FileInfo, len(files))
	for i, f := range files {
		out[i] = f.file
	}
	return out, nil
}

// MatchGlobs returns a function that reports whether one of the globs, which are relative to
// dir, matches a file. It takes the absolute path of the file, which does not have to be
// there. Here a wildcard matches names that start with a dot too.
func MatchGlobs(dir string, patterns []string) (func(file string) bool, error) {
	var globs []*glob
	for _, raw := range patterns {
		for _, p := range expandBraces(literalBrackets(filepath.ToSlash(raw))) {
			if braceRangeRe.MatchString(p) {
				return nil, fmt.Errorf("pattern %q: a range such as {1..3} is not supported, write {1,2,3}", raw)
			}
			base, rest := globStart(dir, p)
			g, err := newGlob(base, rest, true)
			if err != nil {
				return nil, fmt.Errorf("pattern %q: %w", raw, err)
			}
			globs = append(globs, g)
		}
	}
	return func(file string) bool {
		return slices.ContainsFunc(globs, func(g *glob) bool {
			rest, ok := strings.CutPrefix(filepath.ToSlash(file), filepath.ToSlash(g.root))
			if !ok {
				return false
			}
			states := g.skipAny(1)
			for name := range strings.SplitSeq(strings.Trim(rest, "/"), "/") {
				states = g.step(states, name)
			}
			return g.matched(states)
		})
	}, nil
}

// isNegated reports whether a pattern leaves files out. "!(a|b)" doesn't: it is
// a pattern of its own.
func isNegated(p string) bool { return strings.HasPrefix(p, "!") && !strings.HasPrefix(p, "!(") }

// globStart returns the path of the folder (or file) that a pattern starts with
// and the segments after that.
func globStart(dir, p string) (base string, rest []string) {
	drive := filepath.VolumeName(p)
	base, rest = splitGlob(p[len(drive):])
	return jsmodule.OnDisk(jsmodule.From(dir, drive+base)), rest
}

// splitQuestionMark is for Windows, where no file has a "?" in its name, and fast-glob
// does not escape one in the literal start of a pattern. So it can stand for any character
// there too: in a "!" pattern, and in the last name of one without other wildcards. Before
// those, fast-glob opens a folder by that name, and finds nothing.
func splitQuestionMark(base string, rest []string, negated bool) (string, []string) {
	drive := filepath.VolumeName(base)
	names := strings.Split(filepath.ToSlash(base[len(drive):]), "/")
	first := slices.IndexFunc(names, func(name string) bool { return strings.Contains(name, "?") })
	if first < 0 || !negated && (len(rest) > 0 || first < len(names)-1) {
		return base, rest
	}
	base = filepath.Clean(drive + strings.Join(names[:first], "/") + "/")
	names = names[first:]
	for i, name := range names {
		names[i] = bracketRe.ReplaceAllString(name, `\$0`)
	}
	return base, append(names, rest...)
}

var (
	braceRangeRe = lazyregexp.New(`\{[^{},/]*\.\.[^{},/]*\}`)
	rangeRe      = lazyregexp.New(`^(?:(-?[0-9]+)\.\.(-?[0-9]+)|([a-z])\.\.([a-z])|([A-Z])\.\.([A-Z]))(?:\.\.(-?[0-9]+))?$`)
	paddedRe     = lazyregexp.New(`^-?0[0-9]`)
)

func newGlob(base string, rest []string, dot bool) (*glob, error) {
	g := &glob{root: filepath.VolumeName(base), dot: dot}
	if archive, _, isIn := strings.Cut(filepath.ToSlash(base), ".zip/"); isIn { // a package from Yarn
		g.root = base[:len(archive)+len(".zip")]
	}
	for _, n := range strings.Split(filepath.ToSlash(base[len(g.root):]), "/") {
		if n != "" {
			g.segs = append(g.segs, globSeg{lit: n})
		}
	}
	g.base = len(g.segs)
	for i, s := range rest {
		last := i == len(rest)-1
		if last && s == "**" && i > 0 && strings.HasSuffix(rest[i-1], "*") {
			// In picomatch, a/** matches a itself, but a*/** doesn't match ab.
			g.segs = append(g.segs, compileSeg("*", dot, false))
		}
		g.segs = append(g.segs, compileSeg(s, dot, last))
	}
	if len(g.segs) > 63 { // the states of a glob are a uint64
		return nil, errors.New("too many folders")
	}
	for i := range g.segs {
		g.segs[i].ends = canBeNothing(g.segs[i+1:])
	}
	return g, nil
}

// withOpener returns g, whose segments after the base are rest, and a second glob if it takes
// one. For a segment without wildcards fast-glob only opens the folder that is called like it.
// But (app) stands for app, so src/*/(app)/*.tsx opens folders in which it finds nothing. What
// it could find is in folders such as src/x/app, and it does if another pattern that starts in
// src opens them. One with a "**" opens all that are deeper than this, wherever they are.
func (g *glob) withOpener(rest []string) []*glob {
	n := slices.IndexFunc(rest, func(s string) bool { return strings.Contains(s, "**") })
	if g.deep = g.base + n; n < 0 {
		g.deep, n = math.MaxInt, len(rest)
	}
	o := *g
	o.segs, o.opensOnly = slices.Clone(g.segs), true
	for i, s := range rest[:min(n, max(0, len(rest)-1))] {
		if seg := &o.segs[g.base+i]; seg.test != nil && !dynamicSegRe.MatchString(s) {
			seg.lit, seg.test = s, nil
			g.findsOnly = true
		}
	}
	if g.findsOnly {
		return []*glob{g, &o}
	}
	return []*glob{g}
}

// isDynamic reports whether fast-glob takes a pattern for one with wildcards. It does so when
// Tailwind had to escape something in the folder that the pattern starts with, too.
func isDynamic(base string, rest []string) bool {
	return strings.ContainsAny(base, "()*?[]{|}") || slices.ContainsFunc(rest, dynamicSegRe.MatchString)
}

// prunes reports whether a "!" pattern leaves out a folder that it matches,
// with everything in it. fast-glob does that when the pattern ends in "/**" or
// in a plain name (isAffectDepthOfReadingPattern); a name with characters that
// Tailwind escapes isn't plain. On Windows, fast-glob takes the backslash before
// the last of them for the end of a folder, and only looks at what follows it.
func prunes(base string, rest []string) bool {
	if len(rest) > 0 {
		last := rest[len(rest)-1]
		return last == "**" || !dynamicSegRe.MatchString(last)
	}
	name := filepath.Base(base)
	if runtime.GOOS == "windows" {
		name = name[strings.LastIndexAny(name, "()[]{}")+1:]
	}
	return !strings.ContainsAny(name, "()*?[]{|}")
}

// globWalk is one walk with several globs: the first len(want) states belong
// to want, the next to skip and the last to prune.
type globWalk struct {
	want, globs []*glob
	pruneFrom   int
	sizes       bool            // whether to ask for those of the files
	visited     map[string]bool // linked folders, with the states they were walked in
	skips       func(folder string) bool
}

// globFolder is a folder in a walk.
type globFolder struct {
	path, real string
	depth      int // how many names it is below the root
	states     []uint64
	link       string // what visited has for it, if a link leads to it
	found      []globFound
}

// globFound is a file, or a folder to walk.
type globFound struct {
	real   string
	file   FileInfo
	folder *globFolder
}

// walkGlobs returns the files that a glob in want matches and none in skip does.
func walkGlobs(want, skip, prune []*glob, sizes bool) (files []globFound) {
	w := &globWalk{want: want, sizes: sizes, visited: map[string]bool{}, pruneFrom: len(want) + len(skip), skips: filekind.FoldersToSkip()}
	w.globs = append(append(append(w.globs, want...), skip...), prune...)
	done := map[string]bool{}
	for _, g := range want {
		if done[g.root] {
			continue
		}
		done[g.root] = true
		states := make([]uint64, len(w.globs))
		for i, h := range w.globs {
			if h.root == g.root {
				states[i] = h.skipAny(1)
			}
		}
		root := filepath.ToSlash(g.root)
		files = w.from(&globFolder{path: root, real: root, states: states}, files)
	}
	return files
}

// from walks a folder and adds its files, in the order of a walk that goes through one folder
// after the other. It follows links to folders only then, since many can lead to the same one.
func (w *globWalk) from(f *globFolder, files []globFound) []globFound {
	workers.Tree(f, w.list)
	return w.add(f, files)
}

func (w *globWalk) add(f *globFolder, files []globFound) []globFound {
	for _, found := range f.found {
		switch folder := found.folder; {
		case folder == nil:
			files = append(files, found)
		case folder.link == "":
			files = w.add(folder, files)
		case !w.visited[folder.link]:
			w.visited[folder.link] = true
			files = w.from(folder, files)
		}
	}
	return files
}

// list finds what is in a folder. It returns the folders to go on with.
func (w *globWalk) list(f *globFolder) (folders []*globFolder) {
	// what patterns name outright on the way to the folder they start in
	type part struct{ name, real string }
	var named []part
	read := false
	for i, g := range w.want {
		switch {
		case !g.open(f.states[i]):
		case f.depth < g.base-1:
			n := g.segs[f.depth].lit
			named = append(named, part{n, f.real + "/" + n})
		case f.depth < g.base:
			named = append([]part{{g.segs[f.depth].lit, g.real}}, named...)
		default:
			read = true
		}
	}
	seen := map[string]bool{}
	if read {
		entries, _ := jsmodule.ReadDir(f.path + "/") // a folder that can't be read has no content
		for _, e := range entries {
			if len(named) > 0 {
				seen[e.Name()] = true
			}
			w.entry(f, f.path+"/"+e.Name(), f.real+"/"+e.Name(), e)
		}
	}
	for _, n := range named {
		if seen[n.name] {
			continue
		}
		seen[n.name] = true
		path := f.path + "/" + n.name
		fi, err := os.Lstat(path)
		if err != nil {
			fi, err = jsmodule.Stat(path)
		}
		if err == nil {
			w.entry(f, path, n.real, fs.FileInfoToDirEntry(fi))
		}
	}
	for _, found := range f.found {
		if found.folder != nil && found.folder.link == "" {
			folders = append(folders, found.folder)
		}
	}
	return folders
}

// entry looks at something in a folder.
func (w *globWalk) entry(f *globFolder, path, real string, e fs.DirEntry) {
	next := make([]uint64, len(f.states))
	for i, g := range w.want {
		next[i] = g.step(f.states[i], e.Name())
	}
	matched, open := false, false
	for i, g := range w.want {
		matched = matched || g.matched(next[i])
		if g.findsOnly && !w.opens(g.dir, f.depth, next) {
			next[i] = 0
		}
		open = open || g.open(next[i])
	}
	if !matched && !open {
		return
	}
	for i := len(w.want); i < len(w.globs); i++ {
		next[i] = w.globs[i].step(f.states[i], e.Name())
	}
	// The junctions that package managers make on Windows are ModeIrregular.
	link := e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0
	if link {
		fi, err := os.Stat(path)
		if err != nil {
			return // a broken link
		}
		real, e = realPath(real), fs.FileInfoToDirEntry(fi)
	}
	switch {
	case e.Type().IsRegular() && matched:
		if w.leftOut(next, len(w.want), w.pruneFrom) {
			return
		}
		file := FileInfo{Path: path}
		if w.sizes {
			fi, err := e.Info()
			if err != nil {
				return
			}
			file.Size, file.ModTime = fi.Size(), fi.ModTime()
		}
		f.found = append(f.found, globFound{real: real, file: file})
	case e.IsDir() && open:
		if w.skips(path) || w.leftOut(next, w.pruneFrom, len(w.globs)) {
			// Only patterns that started above this folder lose it: one that
			// names it, or a folder in it, still gets there.
			open = false
			for i, g := range w.want {
				if g.base <= f.depth {
					next[i] = 0
				}
				open = open || g.open(next[i])
			}
			if !open {
				return
			}
		}
		folder := &globFolder{path: path, real: real, depth: f.depth + 1, states: next}
		if link {
			folder.link = fmt.Sprint(real, next)
		}
		f.found = append(f.found, globFound{folder: folder})
	}
}

// opens reports whether one of the patterns that start in dir opens a folder with depth names
// above it, for which the states are next.
func (w *globWalk) opens(dir string, depth int, next []uint64) bool {
	for i, g := range w.want {
		if g.dir == dir && (depth >= g.deep || !g.findsOnly && g.open(next[i])) {
			return true
		}
	}
	return false
}

// leftOut reports whether one of the "!" patterns from..to matched.
func (w *globWalk) leftOut(states []uint64, from, to int) bool {
	for i := from; i < to; i++ {
		if w.globs[i].matched(states[i]) {
			return true
		}
	}
	return false
}

// realPath returns the slash-separated path that p leads to, or p itself if
// there is nothing there.
func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	p = strings.TrimSuffix(filepath.ToSlash(p), "/")
	if runtime.GOOS != "windows" {
		return p
	}
	// EvalSymlinks leaves junctions alone, wherever they are in the path.
	if _, err := os.Stat(p); err != nil {
		return p
	}
	for i := len(p); i > len(filepath.VolumeName(p)); i = strings.LastIndexByte(p[:i], '/') {
		if target, err := os.Readlink(p[:i]); err == nil && filepath.IsAbs(target) {
			return realPath(target + p[i:])
		}
	}
	return p
}
