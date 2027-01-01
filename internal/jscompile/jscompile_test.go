package jscompile

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsread"
)

// TestCompile compares with testdata/cases.txt for Tailwind 4, and with cases3.txt for Tailwind 3. Each case there is a file, a line with ---- and what it
// becomes, or the error. UPDATE=1 writes them again: read the difference before you commit it.
func TestCompile(t *testing.T) {
	testCases(t, "testdata/cases.txt", true)
	testCases(t, "testdata/cases3.txt", false)
}

func testCases(t *testing.T, file string, v4 bool) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var now strings.Builder
	for i, c := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n====\n") {
		src, want, _ := strings.Cut(c, "\n----\n")
		code, err := Compile("config.ts", src, v4)
		got := ""
		if err != nil {
			got = "error: " + err.Error()
		} else {
			about, _ := json.Marshal(struct {
				Shift     int
				Async, ES bool
			}{code.Shift, code.Async, code.ES})
			got = code.Text + "\n" + string(about)
			checkPlaces(t, src, code)
		}
		if got != want && os.Getenv("UPDATE") == "" {
			t.Errorf("%s\ngot\n%s\nwant\n%s", src, got, want)
		}
		if i > 0 {
			now.WriteString("\n====\n")
		}
		now.WriteString(src + "\n----\n" + got)
	}
	if os.Getenv("UPDATE") != "" {
		if err := os.WriteFile(file, []byte(now.String()+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// checkPlaces requires that the result can be read, that nothing of TypeScript is left, and that all
// characters are where they were or are spaces now. Lines with these words can have more in them.
func checkPlaces(t *testing.T, src string, code *Code) {
	t.Helper()
	text := code.Text
	if code.Async || code.ES {
		text = "async function f($go4wind) {" + text + "\n}"
	}
	if file, err := jsread.Parse("compiled.js", text); err != nil {
		t.Errorf("%s\nbecomes code with a mistake: %v\n%s", src, err, code.Text)
	} else if file.Types || file.Modules {
		t.Errorf("%s\nis not compiled\n%s", src, code.Text)
	}
	before, after := strings.Split(src, "\n"), strings.Split(code.Text, "\n")
	if len(after) < len(before) || len(after) > len(before)+1 {
		t.Errorf("%s\nhas other lines than\n%s", src, code.Text)
		return
	}
	for i, line := range before {
		if more.MatchString(line) || strings.Contains(src, "enum ") {
			continue
		}
		shift := 0
		if i == 0 {
			shift = code.Shift
		}
		was, is := []rune(strings.TrimPrefix(line, "\ufeff")), []rune(strings.Replace(after[i], "}.default;", "", 1))
		for j, r := range is[min(shift, len(is)):] {
			if r != ' ' && r != ';' && r != '}' && (j >= len(was) || r != was[j]) {
				t.Errorf("%s\nline %d has something else in column %d of\n%s", src, i+1, j+1, code.Text)
				break
			}
		}
	}
}

var more = regexp.MustCompile(`\b(import|export|enum|constructor)\b|^#!`)

// TestFiles compiles the configs, plugins and modules of the projects that other tests have.
func TestFiles(t *testing.T) {
	files := map[string]string{}
	for _, folder := range []string{"../../testdata", "../../go4windjs/testdata", "../../examples"} {
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !isScript(path) {
				return err
			}
			b, err := os.ReadFile(path)
			files[path] = string(b)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, recording := range []string{"tailwind4/loading.json.gz", "random/loading3.json.gz"} {
		var data struct {
			Projects []struct {
				Config string
				Files  map[string]string
			}
		}
		f, err := os.Open("../../testdata/" + recording)
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewDecoder(z).Decode(&data); err != nil {
			t.Fatal(err)
		}
		f.Close()
		for i, p := range data.Projects {
			for name, text := range p.Files {
				if isScript(name) {
					files[fmt.Sprintf("%s %d %s", recording, i, name)] = text
				}
			}
		}
	}
	compiled := 0
	for name, src := range files {
		file, err := jsread.Parse(name, src)
		if err != nil {
			continue
		}
		for _, v4 := range []bool{false, true} {
			code, err := Compile(name, src, v4)
			if err != nil {
				if !strings.Contains(err.Error(), "go4wind can't compile") {
					t.Errorf("%s: %v", name, err)
				}
				continue
			}
			compiled++
			if code.ES != file.Modules {
				t.Errorf("%s: it is an ES module: %t", name, code.ES)
			}
			checkPlaces(t, src, code)
		}
	}
	if t.Logf("%d of %d files", compiled, 2*len(files)); compiled < 6_000 {
		t.Errorf("only %d of %d files", compiled, 2*len(files))
	}
}

func isScript(name string) bool {
	switch filepath.Ext(name) {
	case ".js", ".cjs", ".mjs", ".ts", ".cts", ".mts":
		return true
	}
	return false
}
