package go4wind

// What Go files and templates import. An app can have thousands of them, and so
// can a library of icons. That is why the start of a file is read by hand here:
// go/parser and go/build take several times as long.

import (
	"bytes"
	"cmp"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// goHead is what the start of a Go file says, or that of a template, which
// starts like one.
type goHead struct {
	imports     []string // the paths
	constraints []string // the lines that say when to build it
}

// importsOf returns the import paths of a Go file or a template.
func importsOf(file string) []string { return readHead(file).imports }

// notImported reports whether an import is none of a package: cgo's, or one like
// {{.Module}}/ui in a file that a generator makes new projects from.
func notImported(path string) bool { return path == "C" || strings.ContainsAny(path, "{$") }

var headBuffers = sync.Pool{New: func() any { return new([16 << 10]byte) }}

func readHead(file string) goHead {
	f, err := os.Open(file)
	if err != nil {
		return goHead{}
	}
	defer f.Close()
	buf := headBuffers.Get().(*[16 << 10]byte)
	defer headBuffers.Put(buf)
	n, _ := io.ReadFull(f, buf[:])
	text := buf[:n]
	h, end, ok := parseHead(text)
	if n == len(buf) && end == n {
		text, _ = jsmodule.FromDisk(file)
		h, _, ok = parseHead(text)
	}
	if !ok { // half saved, for example
		h.imports = nil
		if f, _ := parser.ParseFile(token.NewFileSet(), file, text, parser.ImportsOnly); f != nil {
			for _, s := range f.Imports {
				if path, err := strconv.Unquote(s.Path.Value); err == nil {
					h.imports = append(h.imports, path)
				}
			}
		}
	}
	h.imports = slices.DeleteFunc(h.imports, notImported)
	return h
}

// parseHead reads text up to the end of the imports. It returns false if there
// is something else in front of that.
func parseHead(text []byte) (h goHead, end int, ok bool) {
	inPackage := false
	at := len(text) - len(bytes.TrimPrefix(text, []byte("\ufeff")))
	// next returns the next word, string or other character, or nil at the end.
	next := func() []byte {
		for at < len(text) {
			start := at
			switch c := text[at]; {
			case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ';':
				at++
				continue
			case bytes.HasPrefix(text[at:], []byte("//")):
				line, _, _ := bytes.Cut(text[at:], []byte("\n"))
				at += len(line)
				if !inPackage && (constraint.IsGoBuild(string(line)) || constraint.IsPlusBuild(string(line))) {
					h.constraints = append(h.constraints, string(line))
				}
				continue
			case bytes.HasPrefix(text[at:], []byte("/*")):
				comment, _, closed := bytes.Cut(text[at+2:], []byte("*/"))
				at += 2 + len(comment)
				if closed {
					at += 2
				}
				continue
			case c == '"' || c == '`':
				for at++; at < len(text) && text[at] != c; at++ {
					if c == '"' && text[at] == '\\' {
						at++
					}
				}
				at++
			case isWord(c):
				for at < len(text) && isWord(text[at]) {
					at++
				}
			default:
				at++
			}
			at = min(at, len(text))
			return text[start:at]
		}
		return nil
	}

	if string(next()) != "package" {
		return h, at, false
	}
	inPackage = true
	next()
	for string(next()) == "import" {
		word := next()
		group := string(word) == "("
		if group {
			word = next()
		}
		for !group || string(word) != ")" {
			if len(word) > 0 && word[0] != '"' && word[0] != '`' {
				word = next() // after a name
			}
			path, err := strconv.Unquote(string(word))
			if err != nil {
				return h, at, false
			}
			h.imports = append(h.imports, path)
			if !group {
				break
			}
			word = next()
		}
	}
	return h, at, true
}

func isWord(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_' || c >= 0x80
}

// The systems and processors that the go command knows in the names of files.
var (
	systems    = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos")
	processors = strings.Fields("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm wasm32")
)

// isBuilt reports whether a Go file is one for this computer, going by its name
// and its constraints.
func isBuilt(name string, constraints []string) bool {
	if strings.Contains(name, "_") {
		name, _, _ = strings.Cut(name, ".")
		words := strings.Split(name, "_")[1:]
		last := len(words) - 1
		if last > 0 && slices.Contains(processors, words[last]) && slices.Contains(systems, words[last-1]) {
			if !hasTag(words[last-1]) {
				return false
			}
		}
		if last >= 0 && (slices.Contains(processors, words[last]) || slices.Contains(systems, words[last])) && !hasTag(words[last]) {
			return false
		}
	}
	if i := slices.IndexFunc(constraints, constraint.IsGoBuild); i >= 0 {
		constraints = constraints[i : i+1]
	}
	for _, line := range constraints {
		if x, err := constraint.Parse(line); err == nil && !x.Eval(hasTag) {
			return false
		}
	}
	return true
}

func hasTag(tag string) bool {
	system, processor := cmp.Or(os.Getenv("GOOS"), runtime.GOOS), cmp.Or(os.Getenv("GOARCH"), runtime.GOARCH)
	switch tag {
	case system, processor, "gc", "cgo":
		return true
	case "unix":
		return !slices.Contains([]string{"js", "nacl", "plan9", "wasip1", "windows", "zos"}, system)
	case "linux":
		return system == "android"
	case "solaris":
		return system == "illumos"
	case "darwin":
		return system == "ios"
	}
	return strings.HasPrefix(tag, "go1.")
}
