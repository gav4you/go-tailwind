package go4wind

import (
	"cmp"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/outfile"
)

// This file compares a finished stylesheet with what a build makes, for projects
// that keep it in their repository. There nothing else says that it is too old.

// DiffResult is what [Diff] found.
type DiffResult struct {
	Problems []Problem // none if the file is up to date
	Result             // of the build
}

// Diff builds the stylesheet, writes nothing, and says how the one in a file is
// different. A project that keeps the finished stylesheet in its repository can
// have this test:
//
//	res, err := go4wind.Diff(options, "static/app.css")
//	if err != nil {
//		t.Fatal(err)
//	}
//	for _, p := range res.Problems {
//		t.Error(p)
//	}
//
// There is a problem for each class of a page that the file has no CSS for, at the
// first place that has the class. The classes that are only in the input CSS, in
// the config or in a file that is no page have one problem for each file, and there
// is one for all classes that are not needed any more. It is also a problem if the
// file is from another version of Tailwind CSS, or if only one of the two is
// minified, optimized or for older browsers. Without any of these, there is one for
// the first place in the file that is different.
//
// Two things do not count, because they are not the same on each computer: line
// ends, which git can change, and what is in a source map.
func Diff(o Options, file string) (res DiffResult, err error) {
	b := NewBuilder(o)
	b.once = true
	if res.Result, err = b.Build(); err != nil {
		return res, err
	}
	name := display(file)
	add := func(line, column int, message string) {
		res.Problems = append(res.Problems, Problem{File: name, Line: line, Column: column, Message: message})
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		add(1, 1, "there is no such file")
		return res, nil
	}
	if err != nil {
		return res, err
	}
	css, old := normalized(res.WithSourceMap()), normalized(string(data))
	if css == old {
		return res, nil
	}

	lacks, has := styled(css), styled(old)
	var spare []string
	for class := range has {
		if !lacks[class] {
			spare = append(spare, class)
		}
		delete(lacks, class)
	}
	problems, others := b.lacking(lacks, name)
	res.Problems = problems
	if len(others) > 0 {
		add(1, 1, "there is no CSS for "+and(others))
	}
	if len(spare) > 0 {
		slices.Sort(spare)
		add(1, 1, are(spare)+" not needed any more")
	}
	if made, wants := outfile.TailwindVersion(old), outfile.TailwindVersion(css); made != wants && made != "" && wants != "" {
		add(1, 1, "this was made with Tailwind CSS "+made+", and a build uses "+wants)
	}
	if minified := isMinified(css); minified && !isMinified(old) {
		add(1, 1, "this is not minified, and a build with these options is")
	} else if !minified && isMinified(old) {
		add(1, 1, "this is minified, and a build with these options is not")
	}
	if len(res.Problems) == 0 {
		if how := b.madeOtherwise(old); how != "" {
			add(1, 1, how)
		}
	}
	if len(res.Problems) == 0 {
		add(firstDifference(css, old))
	}
	return res, nil
}

// firstDifference says where the old stylesheet is not like the new one, and how. White
// space only counts when nothing else is different: another tool, such as PostCSS or a
// formatter, puts it elsewhere.
func firstDifference(css, old string) (line, column int, message string) {
	const space = " \t\n\r\f"
	for i, j := 0, 0; i < len(css) || j < len(old); i, j = i+1, j+1 {
		at, was := i, j // behind the last thing that both have
		i = len(css) - len(strings.TrimLeft(css[i:], space))
		j = len(old) - len(strings.TrimLeft(old[j:], space))
		switch {
		case i == len(css) && j == len(old):
			continue
		case i == len(css) || j == len(old):
			line, column = position(old, was)
		case css[i] == old[j]:
			continue
		default:
			line, column = position(old, j)
		}
		before := min(at-strings.LastIndexByte(css[:at], '\n'), was-strings.LastIndexByte(old[:was], '\n')) - 1
		return line, column, "a build has " + excerpt(css, at, before) + " here, and not " + excerpt(old, was, before)
	}
	at := 0
	for at < min(len(css), len(old)) && css[at] == old[at] {
		at++
	}
	line, column = position(old, at)
	return line, column, "a build has other white space here"
}

// normalized returns a stylesheet without what is not the same on each computer.
func normalized(css string) string {
	css = strings.TrimRight(strings.ReplaceAll(css, "\r\n", "\n"), "\n")  // git and its hooks change these
	return sourceMapRe.ReplaceAllString(css, "/*# sourceMappingURL=… */") // which has the full paths of the files
}

var sourceMapRe = lazyregexp.New(`/\*# sourceMappingURL=\S+ \*/$`)

// isMinified goes by the length of the lines.
func isMinified(css string) bool { return len(css) > 200*(strings.Count(css, "\n")+1) }

// madeOtherwise compares a finished stylesheet with what the last build would have
// given with another Optimize, or without Browsers. If it is one of these, the result
// says so. Nothing in the file does.
func (b *Builder) madeOtherwise(old string) string {
	if b.version != 4 || b.o.Pipeline == Next {
		return "" // these options have no effect
	}
	isFrom := func(o Options) bool {
		out, err := o.finish(b.built, b.version, 0)
		return err == nil && normalized(out.CSS) == old
	}
	switch {
	case len(b.o.Browsers) > 0 && isFrom(Options{Minify: b.o.Minify, Optimize: true}):
		return "this is not for older browsers, and a build with these options is"
	case b.o.Minify:
		return "" // which optimizes too
	case b.o.isOptimized() && isFrom(Options{}):
		return "this is not optimized, and a build with these options is"
	case !b.o.isOptimized() && isFrom(Options{Optimize: true}):
		return "this is optimized, and a build with these options is not"
	}
	return ""
}

// lacking returns the problems for classes that are not in the finished stylesheet
// of this name, and those of them that no file has in full.
func (b *Builder) lacking(classes map[string]bool, name string) (problems []Problem, others []string) {
	places := b.places(classes)
	sorted := slices.SortedFunc(maps.Keys(places), func(a, b string) int {
		p, q := places[a], places[b]
		return cmp.Or(cmp.Compare(p.file, q.file), p.line-q.line, p.column-q.column, cmp.Compare(a, b))
	})
	for len(sorted) > 0 {
		at, n := places[sorted[0]], 1
		for n < len(sorted) && at.kind > inText && places[sorted[n]].file == at.file {
			n++
		}
		if at.kind == nowhere {
			others = sorted[:n]
		} else {
			p := Problem{File: at.file, Line: at.line, Column: at.column, Message: are(sorted[:n]) + " not in " + name}
			if n == 1 {
				p.Class = sorted[0]
			}
			problems = append(problems, p)
		}
		sorted = sorted[n:]
	}
	return problems, others
}

// are starts a sentence about classes.
func are(classes []string) string {
	if len(classes) == 1 {
		return and(classes) + " is"
	}
	return and(classes) + " are"
}

// excerpt returns what is at a place in a stylesheet, in quotes, with up to n bytes of
// the line before it.
func excerpt(css string, at, n int) string {
	const most = 40 // on each side
	start, before := at-min(n, most), ""
	if start > 0 && css[start-1] != '\n' {
		before = "…"
	}
	end, after := len(css), ""
	if end-at > most {
		end, after = at+most, "…"
	}
	text := strings.ToValidUTF8(css[start:end], "")
	return `"` + before + strings.Join(strings.Fields(text), " ") + after + `"`
}
