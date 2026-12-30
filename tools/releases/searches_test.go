package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// These searches are in hunt.mjs, and not in the nightly run yet: the workflows stay as
// they are until versions 1.0.0 and 1.1.0 are published.
var notEachNight = strings.Fields(`assistant browser bun commands components configs daisyui editor edits extractor globs imports imports4 init
	live loading3 order3 order4 pages plugin3 plugins4 prefixes sorted vite watching`)

// TestSearches looks whether the searches of reference/fuzz/hunt.mjs find what they need,
// and whether each is in the nightly run. go test passes without a word if no test has the
// name, and a test that doesn't know the variable passes with the recording in testdata. So
// after a new name for a test the search would say every night that all is the same.
func TestSearches(t *testing.T) {
	text := func(names ...string) string {
		var all strings.Builder
		for _, pattern := range names {
			files, _ := filepath.Glob(filepath.Join(root, pattern))
			if len(files) == 0 {
				t.Errorf("there is no %s", pattern)
			}
			for _, file := range files {
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				all.Write(b)
			}
		}
		return all.String()
	}
	table := regexp.MustCompile(`(?m)^  (\w+): \{ (title: .+) \},$`).FindAllStringSubmatch(text("reference/fuzz/hunt.mjs"), -1)
	if len(table) < 40 {
		t.Fatalf("%d searches in hunt.mjs", len(table))
	}
	field := regexp.MustCompile(`(\w+): ('[^']*'|"[^"]*"|\[[^\]]*\])`)
	word := regexp.MustCompile(`['"]([^'"]*)['"]`)
	var searches, fuzzTests []string
	for _, row := range table {
		name := row[1]
		searches = append(searches, name)
		fields := map[string][]string{}
		for _, m := range field.FindAllStringSubmatch(row[2], -1) {
			for _, w := range word.FindAllStringSubmatch(m[2], -1) {
				fields[m[1]] = append(fields[m[1]], w[1])
			}
		}
		for _, file := range fields["script"] {
			text(path.Join("reference/fuzz", file))
		}
		for _, file := range fields["walks"] {
			text(file)
		}
		variable := strings.Join(slices.Concat(fields["variable"], fields["seed"]), "")
		for _, file := range fields["builders"] {
			if !strings.Contains(text(path.Join("reference", file)), variable) {
				t.Errorf("%s: %s doesn't know the variable %s", name, file, variable)
			}
		}
		if fields["walks"] != nil || fields["builders"] != nil {
			continue
		}
		start := "func "
		if variable == "" {
			start = "func Fuzz"
			fuzzTests = append(fuzzTests, fields["test"]...)
		}
		tests := strings.Split(strings.Trim(strings.Join(fields["test"], ""), "()"), "|")
		if len(fields["pkg"]) == 0 {
			t.Errorf("%s: no package", name)
		}
		for i, pkg := range fields["pkg"] {
			code := text(path.Join(pkg, "*_test.go"))
			if strings.Contains(code, `"`+"github.com/gav4you/go4wind/internal/recorded"+`"`) {
				code += text("internal/recorded/*.go")
			}
			found := slices.DeleteFunc(slices.Clone(tests), func(test string) bool {
				return !strings.HasPrefix("func "+test, start) || !strings.Contains(code, "\nfunc "+test+"(")
			})
			// With two tests, only the last package has the second
			if len(found) < 1 || i == len(fields["pkg"])-1 && len(found) < len(tests) {
				t.Errorf("%s: %s has only %q of the tests %q", name, pkg, found, tests)
			}
			if variable != "" && !strings.Contains(code, `"`+variable+`"`) {
				t.Errorf("%s: no test in %s knows the variable %s", name, pkg, variable)
			}
		}
	}

	nightly := map[string]bool{}
	for _, m := range regexp.MustCompile(`what: "([^"]+)"`).FindAllStringSubmatch(text(".github/workflows/nightly.yml"), -1) {
		for _, name := range strings.Split(m[1], ",") {
			nightly[name] = true
			if !slices.Contains(searches, name) {
				t.Errorf("nightly.yml has the search %s, and hunt.mjs has not", name)
			}
		}
	}
	for _, name := range searches {
		if waits := slices.Contains(notEachNight, name); waits == nightly[name] {
			t.Errorf("%s: in nightly.yml %v, in the list of those that are not %v", name, nightly[name], waits)
		}
	}

	err := filepath.WalkDir(root, func(file string, d os.DirEntry, err error) error {
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if err != nil || !strings.HasSuffix(file, "_test.go") {
			return err
		}
		b, err := os.ReadFile(file)
		for _, m := range regexp.MustCompile(`(?m)^func (Fuzz\w+)\(f `).FindAllSubmatch(b, -1) {
			if !slices.Contains(fuzzTests, string(m[1])) {
				t.Errorf("%s: no search in hunt.mjs runs %s", file, m[1])
			}
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
