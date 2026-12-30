package templpages

import (
	"encoding/json"
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var knownRe = regexp.MustCompile(`(?m)^// known: (.*?)(?:, because .*)?\nfunc (\w+)\(`)

// TestKnown compares what is known of the text that a function returns with what is written
// in front of it, and with what it returns when Go runs it.
func TestKnown(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("testdata/known/*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	want := map[string]string{}
	calls := ""
	runs := map[string]bool{}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		write(filepath.Base(file), text)
		isNewer := strings.HasPrefix(text, "//go:build ") && !slices.Contains(build.Default.ReleaseTags, strings.TrimPrefix(strings.SplitN(text, "\n", 2)[0], "//go:build "))
		for _, m := range knownRe.FindAllStringSubmatch(text, -1) {
			want[m[2]] = m[1]
			if !isNewer {
				runs[m[2]] = true
				calls += fmt.Sprintf("\t\t%q: %[1]s,\n", m[2])
			}
		}
	}
	p := New([]string{filepath.Join(dir, "none.templ")}, os.ReadFile)
	folder := p.folder(dir)
	for name, want := range want {
		fn := folder.function(p, name)
		e := &evaluator{Project: p, left: maxSteps}
		if got := known(e.run(fn, nil, make([]value, len(fn.params)), &scope{})); got != want {
			t.Errorf("%s: %q is known, want %q", name, got, want)
		}
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("there is no go command")
	}
	write("go.mod", "module example.com/known\n\ngo 1.24\n")
	write("main.go", strings.Replace(runKnown, "CALLS", calls, 1))
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GO111MODULE=on", "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, err.(*exec.ExitError).Stderr)
	}
	var returned map[string][]string
	if err := json.Unmarshal(out, &returned); err != nil {
		t.Fatal(err)
	}
	for name, want := range want {
		if !runs[name] {
			t.Logf("%s needs a newer version of Go to run", name)
			continue
		}
		if len(returned[name]) == 0 {
			t.Errorf("%s returns nothing", name)
		}
		fits := regexp.MustCompile("^" + strings.NewReplacer(`\.\.\.`, ".*", `\(`, "(", `\)`, ")", `\|`, "|").Replace(regexp.QuoteMeta(want)) + "$")
		for _, got := range returned[name] {
			if !fits.MatchString(got) {
				t.Errorf("%s returns %q, which isn't %q", name, got, want)
			}
		}
	}
}

// known returns what is known of a text, with ... for anything.
func known(v value) string {
	var out strings.Builder
	for _, p := range asText(v) {
		switch {
		case p.isMore:
			out.WriteString("...")
		case p.oneOf != nil:
			var all []string
			for _, one := range p.oneOf {
				if s := known(one); !slices.Contains(all, s) {
					all = append(all, s)
				}
			}
			out.WriteString("(" + strings.Join(all, "|") + ")")
		default:
			out.WriteString(p.s)
		}
	}
	return out.String()
}

// runKnown is a program that writes what each function returns.
const runKnown = `package main

import (
	"encoding/json"
	"os"
	"slices"
)

func main() {
	out := map[string][]string{}
	for name, f := range map[string]func(u *User, n int) string{
CALLS	} {
		for n := range 4 {
			for _, name1 := range []string{"k", "b"} {
				boss := &User{Name: "c", Boss: &User{Name: "d"}}
				if got := f(&User{Name: name1, Boss: boss, Tags: []string{"t"}}, n); !slices.Contains(out[name], got) {
					out[name] = append(out[name], got)
				}
			}
		}
	}
	json.NewEncoder(os.Stdout).Encode(out)
}
`
