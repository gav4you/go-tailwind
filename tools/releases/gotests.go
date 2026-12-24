package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// A failure is a Go test that fails, or a package when Test is empty.
type failure struct {
	Package string // its import path
	Test    string `json:",omitempty"`
	// Failed and Of count the tests inside the test, down to those that have
	// none, or are 1.
	Failed, Of int
	Output     string // of the first of them that fails
}

// goTests runs the Go tests of the module in a folder, except for TestRecorded:
// the report has its results already. It returns those that fail, and how many
// ran, counting the tests inside of others.
func goTests(ctx context.Context, log io.Writer, folder string) (failed []failure, ran int, err error) {
	began := time.Now()
	packages, err := runGoTests(ctx, folder, "./...", []string{"TestRecorded"})
	if err != nil {
		return nil, 0, err
	}
	for _, p := range packages {
		if strings.HasSuffix(p.path, "/tools/releases") {
			continue // the tests of this program say nothing about an engine
		}
		skip := []string{"TestRecorded"}
		for len(p.stopped) > 0 {
			// The program has ended there, so the rest of the package is still to do
			for _, f := range p.stopped {
				fmt.Fprintf(log, "%s.%s %s\n", f.Package, f.Test, f.Output)
				skip = append(skip, f.Test)
			}
			failed, ran = append(failed, p.stopped...), ran+len(p.stopped)
			path := p.path
			again, err := runGoTests(ctx, folder, path, skip)
			if err != nil {
				return nil, 0, err
			}
			if p = again[path]; p == nil {
				return nil, 0, fmt.Errorf("go test says nothing about %s", path)
			}
		}
		failed, ran = append(failed, p.failed...), ran+p.ran
	}
	slices.SortFunc(failed, func(a, b failure) int {
		return strings.Compare(a.Package+" "+a.Test, b.Package+" "+b.Test)
	})
	fmt.Fprintf(log, "go test in %s: %.1f s, %d of %d tests fail\n", filepath.Base(folder), time.Since(began).Seconds(), len(failed), ran)
	return failed, ran, nil
}

func runGoTests(ctx context.Context, folder, packages string, skip []string) (map[string]*testPackage, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	args := []string{"test", "-json", "-p", "2", "-timeout", "5m", "-skip", "^(" + strings.Join(skip, "|") + ")$"}
	if limit := memoryLimit(testMemory); limit != nil {
		args = append(args, "-exec", strings.Join(limit, " "))
	}
	cmd := exec.CommandContext(ctx, "go", append(args, packages)...)
	cmd.Dir = folder
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) || ctx.Err() != nil {
		return nil, fmt.Errorf("go test: %w", errors.Join(err, ctx.Err()))
	}
	result, err := readTests(&stdout)
	if err == nil && len(result) == 0 {
		err = errors.New("no packages")
	}
	if err != nil {
		return nil, fmt.Errorf("go test: %w\n%s", err, last(stderr.String(), 30))
	}
	return result, nil
}

// A testPackage is the result of the tests in one package.
type testPackage struct {
	path   string
	ran    int
	failed []failure
	// stopped are the tests that ended the program, with the reason as Output.
	stopped []failure
}

// readTests reads what go test -json prints.
func readTests(r io.Reader) (map[string]*testPackage, error) {
	type event struct {
		Action, Package, Test, Output string
		ImportPath, FailedBuild       string // of what does not compile
	}
	type test struct {
		name   string // empty for the package itself
		result string // pass, fail or skip, and empty while it runs
		holds  bool   // tests inside
		output strings.Builder
	}
	type tests struct {
		list   []*test
		byName map[string]*test
	}
	packages := map[string]*tests{}
	compiler := map[string]*strings.Builder{}
	for d := json.NewDecoder(r); ; {
		var e event
		if err := d.Decode(&e); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if e.ImportPath != "" {
			if compiler[e.ImportPath] == nil {
				compiler[e.ImportPath] = &strings.Builder{}
			}
			compiler[e.ImportPath].WriteString(e.Output)
			continue
		}

		p := packages[e.Package]
		if p == nil {
			p = &tests{byName: map[string]*test{}}
			packages[e.Package] = p
		}
		t := p.byName[e.Test]
		if t == nil {
			t = &test{name: e.Test}
			p.byName[e.Test] = t
			p.list = append(p.list, t)
			// The name of a test can have a slash of its own
			for name := e.Test; strings.Contains(name, "/"); {
				name = name[:strings.LastIndex(name, "/")]
				if outer := p.byName[name]; outer != nil {
					outer.holds = true
					break
				}
			}
		}
		switch e.Action {
		case "output":
			line := strings.TrimSpace(e.Output)
			// The lines about what starts and ends are events already
			if !strings.HasPrefix(line, "=== ") && !strings.HasPrefix(line, "--- ") {
				t.output.WriteString(e.Output)
			}
		case "pass", "fail", "skip":
			t.result = e.Action
			if b := compiler[e.FailedBuild]; b != nil {
				t.output.WriteString(b.String())
			}
		}
	}

	result := map[string]*testPackage{}
	for path, p := range packages {
		all := &testPackage{path: path}
		result[path] = all
		whole := p.byName[""]
		if whole == nil {
			whole = &test{}
		}

		stopped := map[string]bool{}
		stop := func(t *test, why string) {
			if name, _, _ := strings.Cut(t.name, "/"); name != "" && !stopped[name] {
				stopped[name] = true
				all.stopped = append(all.stopped, failure{Package: path, Test: name, Failed: 1, Of: 1, Output: why})
			}
		}
		if whole.result == "fail" {
			for _, t := range p.list {
				if why := stopReason(t.output.String()); why != "" {
					stop(t, why)
				}
			}
			for _, t := range p.list {
				// Something else ended the program, as the system does when no
				// memory is left. Otherwise, these only had to wait for others.
				if t.result == "" && len(all.stopped) == 0 {
					stop(t, "stops: "+last(whole.output.String(), 2))
				}
			}
		}

		top := map[string]*failure{}
		for _, t := range p.list {
			name, inner, _ := strings.Cut(t.name, "/")
			if name == "" || t.holds || stopped[name] {
				continue
			}
			all.ran++
			f := top[name]
			if f == nil {
				f = &failure{Package: path, Test: name}
				top[name] = f
			}
			f.Of++
			if t.result == "fail" {
				if f.Failed++; f.Failed == 1 {
					f.Output = strings.TrimSpace(inner + "\n" + t.output.String())
				}
			}
		}
		for _, name := range slices.Sorted(maps.Keys(top)) {
			if f := top[name]; f.Failed > 0 {
				all.failed = append(all.failed, *f)
			}
		}
		if whole.result == "fail" && len(all.failed)+len(all.stopped) == 0 {
			all.failed = []failure{{Package: path, Failed: 1, Of: 1, Output: strings.TrimSpace(whole.output.String())}}
		}
	}
	return result, nil
}

// stopReason finds in the output of a Go program why the runtime ended it.
func stopReason(output string) string {
	for line := range strings.SplitSeq(output, "\n") {
		if why, ok := strings.CutPrefix(line, "fatal error: "); ok {
			return "stops: " + why
		}
		if strings.HasPrefix(line, "panic: ") {
			return line
		}
	}
	return ""
}
