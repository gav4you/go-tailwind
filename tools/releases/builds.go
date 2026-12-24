package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/gav4you/go4wind/internal/recorded"
)

// The builds run in a program of their own: this one, compiled again with the
// engine that has the new data. An engine that never ends or takes all memory
// for one of them then does not stop the others.

const (
	buildMemory = 4 << 30
	testMemory  = 6 << 30 // for the Go tests of a package
)

var buildTime = 30 * time.Second // for one stylesheet or list of class names

// A built is a case of a suite with its result.
type built struct {
	Suite string
	Name  string
	Size  int    // stylesheets or class names in the case
	Gap   string `json:",omitempty"`

	Unread string `json:",omitempty"`
	// Count is how many of the Size are not the same.
	Count int `json:",omitempty"`
	// Differences are the first ones. A list of class names has Groups instead.
	Differences []recorded.Difference `json:",omitempty"`
	More        int                   `json:",omitempty"` // differences
	Groups      []group               `json:",omitempty"`
}

// printBuilds builds the cases of an engine from number from on. It writes a
// line before each, without a result, and one after it.
func (e engine) printBuilds(w io.Writer, testdata string, from int) error {
	suites, err := e.suites(testdata)
	if err != nil {
		return err
	}
	out := json.NewEncoder(w)
	n := 0
	for _, s := range suites {
		for _, c := range s.Cases {
			if n++; n <= from {
				continue
			}
			b := built{Suite: s.Name, Name: c.Name, Size: max(len(c.Classes), 1), Gap: c.Gap}
			if err := out.Encode(b); err != nil {
				return err
			}
			b.check(c)
			if err := out.Encode(b); err != nil {
				return err
			}
		}
	}
	return nil
}

// check builds the case c and adds the result.
func (b *built) check(c recorded.Case) {
	r := c.Check()
	b.Unread = r.Unread
	if len(r.Differences) == 0 {
		return
	}
	if c.Classes != nil {
		b.Count, b.Groups = groupClasses(c.Classes, r.Differences)
		return
	}
	const most = 20
	b.Count = 1
	b.Differences = r.Differences[:min(most, len(r.Differences))]
	b.More = len(r.Differences) - len(b.Differences)
}

// builds runs printBuilds in program, again after each case that stops it.
func (e engine) builds(ctx context.Context, program, testdata string) (all []built, err error) {
	for {
		done, stopped, err := e.someBuilds(ctx, program, testdata, len(all))
		if err != nil {
			return nil, err
		}
		all = append(all, done...)
		if !stopped {
			return all, nil
		}
	}
}

// someBuilds is one run of the program. When a case stops it, that is the last
// one of the result.
func (e engine) someBuilds(ctx context.Context, program, testdata string, from int) (done []built, stopped bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := limited(ctx, buildMemory, program, "builds", strconv.Itoa(e.major), testdata, strconv.Itoa(from))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}
	timeout := time.AfterFunc(buildTime, cancel)
	defer timeout.Stop()

	lines := bufio.NewReader(stdout)
	var now *built // the case that runs
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			break
		}
		timeout.Reset(buildTime)
		b := built{}
		if err := json.Unmarshal(line, &b); err != nil {
			return nil, false, fmt.Errorf("%s: %w", line, err)
		}
		if now == nil {
			now = &b
		} else {
			done, now = append(done, b), nil
		}
	}
	late := ctx.Err() != nil
	err = cmd.Wait()
	if err == nil && now == nil {
		return done, false, nil
	}
	if now == nil {
		return nil, false, fmt.Errorf("%s: %w\n%s", cmd, err, last(stderr.String(), 30))
	}
	why := stopReason(stderr.String())
	if late {
		why = fmt.Sprintf("does not end in %v", buildTime)
	} else if why == "" {
		why = fmt.Sprintf("stops: %v", err)
	}
	now.Count = now.Size
	now.Differences = []recorded.Difference{{Want: "a result", Got: why}}
	return append(done, *now), true, nil
}

// limited is a command with a limit for its memory, on systems that have
// prlimit.
func limited(ctx context.Context, memory int64, name string, args ...string) *exec.Cmd {
	if limit := memoryLimit(memory); limit != nil {
		args = append(append(limit, name), args...)
		name, args = args[0], args[1:]
	}
	return exec.CommandContext(ctx, name, args...)
}

func memoryLimit(memory int64) []string {
	prlimit, err := exec.LookPath("prlimit")
	if err != nil {
		return nil
	}
	return []string{prlimit, "--as=" + strconv.FormatInt(memory, 10)}
}

// compile compiles this program in another copy of the repository, with the
// engines there.
func compile(ctx context.Context, root, program string) *problem {
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", program, "./tools/releases")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return &problem{Step: "go build", Output: last(string(out), 30) + "\n" + err.Error()}
	}
	return nil
}

// buildsCommand is what builds starts.
func buildsCommand(args []string) error {
	if len(args) != 3 {
		return errUsage
	}
	major, err := strconv.Atoi(args[0])
	if err != nil {
		return err
	}
	from, err := strconv.Atoi(args[2])
	if err != nil {
		return err
	}
	return engineFor(major).printBuilds(os.Stdout, args[1], from)
}
