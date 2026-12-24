package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A result says how the build of one stylesheet went.
type result struct {
	Name  string
	Error string `json:",omitempty"`
	Log   string `json:",omitempty"`
	Bytes int
	Took  time.Duration
	// The most memory that the program used, in KB.
	Memory int64
}

// command gives the arguments of a tool for a job. The output goes to a file.
func command(root, tool, program string, j job, output string) []string {
	bin := cmp.Or(program, tool)
	switch tool {
	case "tailwind":
		cli := filepath.Join(root, "node_modules/@tailwindcss/cli/dist/index.mjs")
		if _, err := os.Stat(cli); err != nil {
			cli = filepath.Join(root, "node_modules/tailwindcss/lib/cli.js")
		}
		args := []string{cmp.Or(program, "node"), cli, "-i", j.Input, "-o", output}
		if j.Config != "" {
			args = append(args, "-c", j.Config)
		}
		return args
	case "gotw", "gotwjs":
		args := []string{bin, "-i", j.Input, "-o", output}
		if j.Config != "" {
			args = append(args, "-c", j.Config)
		}
		return args
	default:
		// Any other program that takes the same two flags, after flags of its own.
		return append(strings.Fields(bin), "-i", j.Input, "-o", output)
	}
}

func readJobs(root, only string) ([]job, error) {
	data, err := os.ReadFile(filepath.Join(root, "jobs.json"))
	if err != nil {
		return nil, err
	}
	var jobs []job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, err
	}
	pattern, err := regexp.Compile(only)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(jobs, func(j job) bool { return !pattern.MatchString(j.Name) }), nil
}

func buildAll(root, tool, program string, parallel int, only string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	out := filepath.Join(root, "out", tool)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	results := make([]result, len(jobs))
	work := make(chan int)
	var done sync.WaitGroup
	for range parallel {
		done.Go(func() {
			for i := range work {
				results[i] = build(root, tool, program, jobs[i], filepath.Join(out, jobs[i].Name))
			}
		})
	}
	for i := range jobs {
		work <- i
	}
	close(work)
	done.Wait()

	built := 0
	for _, r := range results {
		if r.Error == "" {
			built++
		}
	}
	fmt.Printf("%s: %d of %d stylesheets built\n", tool, built, len(jobs))

	// Keep the results of the jobs that were left out this time.
	all, err := readResults(root, tool)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if only == "" || all == nil {
		all = map[string]result{}
	}
	for _, r := range results {
		all[r.Name] = r
	}
	var lines bytes.Buffer
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if err := json.NewEncoder(&lines).Encode(all[name]); err != nil {
			return err
		}
	}
	return os.WriteFile(out+".jsonl", lines.Bytes(), 0o644)
}

func build(root, tool, program string, j job, output string) result {
	r := result{Name: j.Name}
	os.Remove(output)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	args := command(root, tool, program, j, output)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = filepath.Join(root, j.Dir)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	// Also stop what the program started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	start := time.Now()
	err := cmd.Run()
	r.Took = time.Since(start)
	if usage, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok && cmd.ProcessState != nil {
		r.Memory = usage.Maxrss
	}
	text := log.String()
	r.Log = text[:min(len(text), 2000)]
	if ctx.Err() != nil {
		err = errors.New("took longer than a minute")
	}
	if err == nil {
		var info os.FileInfo
		if info, err = os.Stat(output); err == nil {
			r.Bytes = int(info.Size())
		}
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}
