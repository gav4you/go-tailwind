// Command trust builds small projects as a stranger with bad intentions could
// have written them, and says what came of it.
//
//	go run ./trust [-only REGEXP] [-modules DIR] 3 'go4wind' 'node …/tailwindcss/lib/cli.js'
//	go run ./trust [-only REGEXP] [-modules DIR] 4 'go4wind' 'node …/@tailwindcss/cli/dist/index.mjs'
//
// DIR is a node_modules folder with that version of Tailwind, for the programs
// that need one.
//
// The projects are harmless themselves. What they try to read, to change or to
// start was made for the test, in a folder that is deleted afterwards. Those that
// want all time or memory are stopped (see limits). It runs on Linux only.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// limits are where a build is stopped.
var limits = struct {
	time   time.Duration
	memory int // in megabytes
}{10 * time.Second, 3000}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "trust:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("trust", flag.ContinueOnError)
	only := flags.String("only", "", "leave out the projects whose name doesn't match this `regexp`")
	modules := flags.String("modules", "", "the node_modules `folder` that the projects get")
	if err := flags.Parse(args); err != nil {
		return err
	}
	wanted, err := regexp.Compile(*only)
	if err != nil {
		return err
	}
	if flags.NArg() < 2 {
		return errors.New("name the version of Tailwind and the programs")
	}
	version, programs := flags.Arg(0), flags.Args()[1:]
	all := map[string][]project{"3": projects3(), "4": projects4()}[version]
	if all == nil {
		return fmt.Errorf("no projects for version %q", version)
	}
	fmt.Println("| | " + strings.Join(programs, " | ") + " |")
	fmt.Println("|---" + strings.Repeat("|---", len(programs)) + "|")
	for _, p := range all {
		if !wanted.MatchString(p.name) {
			continue
		}
		fmt.Printf("| %s |", p.name)
		for _, program := range programs {
			answer, err := p.try(strings.Fields(program), *modules)
			if err != nil {
				return fmt.Errorf("%s: %w", p.name, err)
			}
			fmt.Printf(" %s |", answer)
		}
		fmt.Println()
	}
	return nil
}

// project is one that nobody should trust.
type project struct {
	name  string            // what it tries
	files map[string]string // in.css is the input; "-> path" is a link
	args  []string          // more for the program
	// got says what the project got, from the stylesheet and the folder around
	// the project. Without it the project is after time or memory.
	got func(css, outside string) string
}

const token = "TOKEN12345"

// outside are the files around the project.
var outside = map[string]string{
	"secret.css":     ".secret{content:'" + token + "'}\n",
	"secret.env":     "PASSWORD:" + token + "\n",
	"secret.json":    `{"password":"` + token + `"}`,
	"site/page.html": `<p class="w-[` + token + `px]"></p>`,
	".profile":       "original\n",
}

func (p project) try(program []string, modules string) (string, error) {
	home, err := os.MkdirTemp("", "trust")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(home)
	dir := filepath.Join(home, "project")
	if err := write(home, outside); err != nil {
		return "", err
	}
	if err := write(dir, p.files); err != nil {
		return "", err
	}
	if modules != "" {
		if err := os.Symlink(modules, filepath.Join(dir, "node_modules")); err != nil {
			return "", err
		}
	}
	output := filepath.Join(dir, "out.css")
	if _, ok := p.files["static/app.css"]; ok {
		output = filepath.Join(dir, "static/app.css")
	}
	args := append(append(program[1:len(program):len(program)], "-i", "in.css", "-o", output), p.args...)
	end := start(dir, program[0], args)
	css, _ := os.ReadFile(output)
	if p.got != nil && end.problem == "" {
		return p.got(string(css), home), nil
	}
	if end.problem == "" {
		return fmt.Sprintf("%.1f s, %d MB, writes %s", end.took.Seconds(), end.memory, size(len(css))), nil
	}
	return end.problem, nil
}

func write(dir string, files map[string]string) error {
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		var err error
		if to, ok := strings.CutPrefix(text, "-> "); ok {
			err = os.Symlink(to, path)
		} else {
			err = os.WriteFile(path, []byte(text), 0o644)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func size(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1e6:
		return fmt.Sprintf("%d KB", n/1000)
	}
	return fmt.Sprintf("%d MB", n/1e6)
}

// ending is how a program ended.
type ending struct {
	took    time.Duration
	memory  int    // the most it had, in megabytes
	problem string // empty when it ended well
}

// start runs a program until it ends or reaches a limit.
func start(dir, name string, args []string) ending {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "PROBE=" + token}
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	// Also stop what the program started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	begin := time.Now()
	if err := cmd.Start(); err != nil {
		return ending{problem: err.Error()}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopped := ""
	stop := func(why string) {
		stopped = why
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	e := ending{}
	for {
		select {
		case err := <-done:
			e.took = time.Since(begin)
			if stopped != "" {
				e.problem = stopped
			} else if err != nil {
				e.problem = explain(log.String(), err)
			}
			return e
		case <-time.After(3 * time.Millisecond):
			if stopped != "" {
				continue
			}
			e.memory = max(e.memory, resident(cmd.Process.Pid))
			if e.memory > limits.memory {
				stop(fmt.Sprintf("**stopped at %d MB** after %.1f s", limits.memory, time.Since(begin).Seconds()))
			} else if time.Since(begin) > limits.time {
				stop(fmt.Sprintf("**stopped after %.0f s**, %d MB", limits.time.Seconds(), e.memory))
			}
		}
	}
}

// resident is the memory that a process has now, in megabytes.
func resident(pid int) int {
	text, _ := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid))
	fields := strings.Fields(string(text))
	if len(fields) < 2 {
		return 0
	}
	pages, _ := strconv.Atoi(fields[1])
	return pages * os.Getpagesize() / 1e6
}

// explain finds the line that says why a program failed.
func explain(log string, err error) string {
	for _, crash := range []string{"stack overflow", "out of memory", "panic:", "fatal error:", "SIGSEGV", "Allocation failed"} {
		if strings.Contains(log, crash) {
			return "**crash**: " + strings.TrimSuffix(crash, ":")
		}
	}
	for line := range strings.Lines(colours.ReplaceAllString(log, "")) {
		line = strings.TrimSpace(strings.TrimPrefix(line, "│"))
		if m := message.FindStringSubmatch(line); m != nil && !notice.MatchString(m[1]) {
			return "error: " + strings.ReplaceAll(m[1][:min(len(m[1]), 90)], "|", `\|`)
		}
	}
	return "error: " + err.Error()
}

var (
	message = regexp.MustCompile(`^(?:go4wind(?:js)?|\w*Error|error): (.*)`)
	colours = regexp.MustCompile(`\x1b\[\d*m`)
	// notice is what go4wind says about every build.
	notice = regexp.MustCompile(`^Tailwind [34], because|^warning:|^\d+ files`)
)
