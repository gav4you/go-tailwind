// Command speed compares the speed of the engines with that at another commit:
//
//	go run ./tools/speed origin/main
//
// It builds the benchmarks of both and runs them in turns on the same files.
// Other programs on the machine only ever make a run slower, so it compares the
// fastest run of each. The exit status is 1 when something became slower than
// -limit allows, in a second look as well. .github/workflows/speed.yml runs it.
//
// The same code can take 15% longer in another place of a program, and a change
// anywhere moves what comes after it. So each round has the functions in another
// order.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The packages with benchmarks, and which of them to run for how long each time.
var packages = []struct {
	name string
	runs []selection
}{
	{"go4wind", []selection{
		{"^BenchmarkBuilder$/^small$/^cli$/^clean$", "200ms"}, // the others are too short to compare
		{"^BenchmarkBuilder$/^large$/^next$/^clean$", "1x"},
		{"^BenchmarkBuilder$/^large$/^next$/^new", "10x"}, // the first few take longer
	}},
	{"internal/lightningcss", []selection{{".", "300ms"}}},
	{"tailwind4", []selection{{".", "300ms"}}},
	{"tailwind4/scanner", []selection{{".", "300ms"}}},
	{"go4windmerge", []selection{{".", "300ms"}}},
}

// selection has the values of the flags -bench and -benchtime.
type selection struct{ pattern, time string }

func main() {
	limit := flag.Float64("limit", 10, "how many percent slower a benchmark may become")
	rounds := flag.Int("rounds", 8, "how often to run each benchmark")
	out := flag.String("o", "", "file to add the table to, as Markdown")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: go run ./tools/speed [flags] <commit>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	slower, err := run(flag.Arg(0), *rounds, *limit, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "speed:", err)
		os.Exit(2)
	}
	if slower {
		os.Exit(1)
	}
}

func run(commit string, rounds int, limit float64, out string) (slower bool, err error) {
	temp, err := os.MkdirTemp("", "speed-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(temp)
	old := filepath.Join(temp, "old")
	if err := command("", "git", "worktree", "add", "--detach", old, commit); err != nil {
		return false, err
	}
	defer command("", "git", "worktree", "remove", "--force", old)

	var table strings.Builder
	fmt.Fprintf(&table, "| Benchmark | %.12s | Now | Change |\n| --- | ---: | ---: | ---: |\n", commit)
	for _, p := range packages {
		programs, err := build(p.name, old, temp, rounds)
		var results []*result
		for i := 0; i < len(p.runs) && err == nil; i++ {
			var more []*result
			more, err = compare(p.name, programs, p.runs[i], limit)
			results = append(results, more...)
		}
		for _, program := range slices.Concat(programs[0], programs[1]) { // they are large
			os.Remove(program)
		}
		if before := (oldError{}); errors.As(err, &before) {
			fmt.Printf("%s is not compared: %v\n", p.name, before)
			fmt.Fprintf(&table, "| %s | does not run | | |\n", p.name)
			continue
		}
		if err != nil {
			return false, err
		}
		for _, r := range results {
			before, now := show(r.times[0]), show(r.times[1])
			change := fmt.Sprintf("%+.1f%%", r.percent())
			switch {
			case math.IsInf(r.times[0], 1):
				before, change = "", "new"
			case math.IsInf(r.times[1], 1):
				now, change = "", "gone"
			case r.percent() > limit:
				slower = true
				change = "**" + change + "**"
				if os.Getenv("GITHUB_ACTIONS") == "true" { // to be seen without opening the log
					fmt.Printf("::error title=Slower::%s: %s before, %s now\n", r.name, before, now)
				}
			}
			fmt.Fprintf(&table, "| %s | %s | %s | %s |\n", r.name, before, now, change)
		}
	}

	if out != "" {
		f, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return false, err
		}
		defer f.Close()
		if _, err := io.WriteString(f, table.String()); err != nil {
			return false, err
		}
	}
	_, err = io.WriteString(os.Stdout, table.String())
	return slower, err
}

// show writes a time, given in nanoseconds.
func show(time float64) string {
	if time < 1e5 {
		return fmt.Sprintf("%.2f µs", time/1e3)
	}
	return fmt.Sprintf("%.2f ms", time/1e6)
}

// oldError says that a package does not build at the other commit, or that its
// benchmarks there can't read the files of now.
type oldError struct{ error }

// build builds the benchmarks of a package at the other commit, whose files are
// in old, and now: a program for each round.
func build(pkg, old, temp string, rounds int) (programs [2][]string, err error) {
	for i, dir := range []string{old, ""} {
		for round := range rounds {
			program := filepath.Join(temp, fmt.Sprintf("%s-%d-%d.test", strings.ReplaceAll(pkg, "/", "-"), i, round))
			err := command(dir, "go", "test", "-c", "-ldflags", fmt.Sprintf("-randlayout=%d", round+1), "-o", program, "./"+pkg)
			if err != nil && i == 0 {
				return programs, oldError{err}
			}
			if err != nil {
				return programs, err
			}
			programs[i] = append(programs[i], program)
		}
	}
	return programs, nil
}

// result is the shortest time per operation of a benchmark, in nanoseconds: at
// the other commit, and now. It is infinite where the benchmark does not exist.
type result struct {
	name  string
	times [2]float64
}

func (r *result) percent() float64 { return (r.times[1]/r.times[0] - 1) * 100 }

// compare runs benchmarks in both programs, and those once more that seem to be
// slower.
func compare(pkg string, programs [2][]string, s selection, limit float64) ([]*result, error) {
	times := map[string]*result{}
	if err := measure(pkg, programs, s, times); err != nil {
		return nil, err
	}
	var results []*result
	for name, r := range times {
		if r.percent() > limit && !math.IsInf(r.times[1], 1) {
			if err := measure(pkg, programs, selection{exactly(name), s.time}, times); err != nil {
				return nil, err
			}
		}
		results = append(results, r)
	}
	slices.SortFunc(results, func(a, b *result) int { return strings.Compare(a.name, b.name) })
	return results, nil
}

// exactly returns the pattern for one benchmark.
func exactly(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	return strings.Join(parts, "/")
}

var line = regexp.MustCompile(`(?m)^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([\d.]+) ns/op`)

// measure runs benchmarks in both programs, which take turns at being the first,
// and keeps the shortest times.
func measure(pkg string, programs [2][]string, s selection, times map[string]*result) error {
	for round := range programs[0] {
		for turn := range programs {
			i := (round + turn) % 2
			cmd := exec.Command(programs[i][round], "-test.run", "^$", "-test.bench", s.pattern, "-test.benchtime", s.time)
			cmd.Dir = pkg // both read the test data of now
			output, err := cmd.CombinedOutput()
			if err != nil {
				err = fmt.Errorf("%w\n%s", err, output)
				if i == 0 {
					return oldError{err}
				}
				return err
			}
			for _, m := range line.FindAllSubmatch(output, -1) {
				ns, err := strconv.ParseFloat(string(m[2]), 64)
				if err != nil {
					return err
				}
				r := times[string(m[1])]
				if r == nil {
					r = &result{pkg + " " + strings.TrimPrefix(string(m[1]), "Benchmark"), [2]float64{math.Inf(1), math.Inf(1)}}
					times[string(m[1])] = r
				}
				r.times[i] = min(r.times[i], ns)
			}
		}
	}
	return nil
}

// command runs a program that has to work.
func command(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%s: %w\n%s", cmd, err, bytes.TrimSpace(output))
	}
	return err
}
