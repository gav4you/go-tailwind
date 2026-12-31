package go4windjs

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// Where the code of a file is when another file runs that it imports. esbuild calls require()
// before all other code, as Tailwind 4's loader does, and Node. Sucrase, the compiler of Tailwind
// 3's loader, does it where the import statement stands. And of all statements for the same file
// it makes one, in the place of the first that is no import statement with nothing between its
// brackets. With such a statement, the file runs also if nothing uses its names.
//
// Where that matters, esbuild gets a mark in the place of each name of a file, and the statements
// after the end of the file. All else stays where it is, for errors that tell their place.

// marks are the marks in a file.
type marks struct {
	prefix string   // of their names. Nothing else in the file has it
	files  []string // for each, what the file calls the one that runs there
	copies []string // the names of `import * as`, see put
}

// mark puts marks into the text of a file, if it needs any.
func (m *module) mark(src string) (string, marks) {
	f, err := jsread.Parse(m.name, src)
	if err != nil {
		return src, marks{}
	}
	numbers, runs := map[string]int{}, map[string]bool{}
	var list []jsread.Stmt
	var patches []patch
	var all marks
	hasCode, needs := false, false
	for _, s := range f.Body {
		isPlace := false
		switch d := s.(type) {
		case *jsread.Import:
			if d.Requires {
				hasCode, patches = true, append(patches, unused(d)...)
				continue
			}
			isPlace = d.OnlyRuns() || len(d.Locals()) > 0
			runs[d.From] = runs[d.From] || !isPlace
			if d.Namespace != "" {
				all.copies = append(all.copies, d.Namespace)
			}
		case *jsread.ExportNames:
			isPlace = d.From != ""
		case *jsread.FuncDecl: // it is there from the start
		default:
			hasCode = true
		}
		if !isPlace {
			continue
		}
		list = append(list, s)
		name := jsread.SourceOf(s).From
		if _, ok := numbers[name]; ok {
			needs = true
			continue
		}
		numbers[name] = len(all.files)
		all.files, needs = append(all.files, name), needs || hasCode
	}
	if !needs && !slices.ContainsFunc(all.files, func(name string) bool { return runs[name] }) {
		return change(src, patches), marks{copies: all.copies}
	}
	for all.prefix = "_at"; strings.Contains(src, all.prefix); {
		all.prefix += "_"
	}
	var last strings.Builder
	for _, s := range list {
		start, from := s.Offset(), jsread.SourceOf(s)
		n, name := numbers[from.From], from.Place
		mark := all.prefix + strconv.Itoa(n)
		last.WriteString("\n" + src[start:name.Start] + strconv.Quote(mark) + ";")
		patches = append(patches, patch{start, name.Start, ";"}, patch{name.Start, name.End, mark + ";"})
	}
	for n, name := range all.files {
		if runs[name] {
			last.WriteString("\nimport " + strconv.Quote(all.prefix+strconv.Itoa(n)) + ";")
		}
	}
	return change(src, patches) + last.String(), all
}

// forBabel changes a file in TypeScript where esbuild does something else than the compiler of
// Tailwind 4's loader, which Tailwind 3's has for files with import.meta. That runs what a
// statement with nothing between its brackets names.
func (m *module) forBabel(src string, isTailwind4 bool) string {
	f, err := jsread.Parse(m.name, src)
	if err != nil {
		return src
	}
	var patches []patch
	for _, s := range f.Body {
		isEmpty := false
		switch d := s.(type) {
		case *jsread.Import:
			isEmpty = !d.OnlyRuns() && len(d.Locals()) == 0 && !d.Types
			if isTailwind4 { // the older one leaves it there too
				patches = append(patches, unused(d)...)
			}
		case *jsread.ExportNames:
			isEmpty = d.From != "" && len(d.Names) == 0 && !d.Types
		}
		if isEmpty {
			patches = append(patches, patch{s.Offset(), jsread.SourceOf(s).Place.Start, "import "})
		}
	}
	return change(src, patches)
}

// unused takes out `import x = require("y")` if nothing uses x. esbuild leaves it there.
func unused(d *jsread.Import) []patch {
	if !d.Requires || d.Used {
		return nil
	}
	return []patch{{d.Offset(), d.Place.End, ";"}}
}

// patch puts a text in the place of a part of a file.
type patch struct {
	from, to int
	text     string
}

// change makes changes in a file. All else stays in its place.
func change(src string, patches []patch) string {
	slices.SortFunc(patches, func(a, b patch) int { return a.from - b.from })
	var out strings.Builder
	at := 0
	for _, e := range patches {
		out.WriteString(src[at:e.from] + e.text + noSpace.ReplaceAllString(src[min(e.from+len(e.text), e.to):e.to], " "))
		at = e.to
	}
	return out.String() + src[at:]
}

var noSpace = regexp.MustCompile(`\S`)

// copyAll gives `import * as` the values that a file exports now, if that doesn't say that it was
// an ES module. What the file changes later is not in there.
const copyAll = `var __copyAll = (mod) => mod.__esModule ? mod : { ...mod }; `

// put brings the calls of require() that esbuild has made to their marks. No line gets another
// number.
func (all marks) put(code string) string {
	for _, name := range all.copies {
		before, after, _ := strings.Cut(code, "\nvar "+name+" = __toESM(")
		if call, after, ok := strings.Cut(after, ";\n"); ok {
			code = before + "\nvar " + name + " = __copyAll(__toESM(" + call + ");\n" + after
		}
	}
	if len(all.copies) > 0 {
		code = strings.Replace(code, "var __toESM = ", copyAll+"var __toESM = ", 1)
	}
	if len(all.files) == 0 {
		return code
	}
	calls, lines := make([]string, len(all.files)), strings.Split(code, "\n")
	for i, line := range lines {
		before, after, ok := strings.Cut(line, `require("`+all.prefix)
		if !ok || !strings.HasPrefix(line, "var ") && !strings.HasPrefix(line, "__reExport(") {
			continue
		}
		number, after, _ := strings.Cut(after, `"`)
		n, _ := strconv.Atoi(number)
		name, _ := json.Marshal(all.files[n])
		call := before + "require(" + string(name) + after
		if variable, _, ok := strings.Cut(call, " = "); ok && strings.HasPrefix(call, "var ") {
			lines[i], call = variable+";", strings.TrimPrefix(call, "var ")
		} else {
			lines[i] = ""
		}
		calls[n] += call
	}
	for i, line := range lines {
		if mark, ok := strings.CutPrefix(line, all.prefix); ok {
			n, _ := strconv.Atoi(strings.TrimSuffix(mark, ";"))
			lines[i] = calls[n]
		}
	}
	return strings.Join(lines, "\n")
}
