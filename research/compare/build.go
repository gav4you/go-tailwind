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
// Every program is called the way the tailwindcss command is.
func command(root, tool, program string, j job, output string) []string {
	args := strings.Fields(cmp.Or(program, tool))
	if tool == "tailwind" && program == "" {
		cli := filepath.Join(root, "node_modules/@tailwindcss/cli/dist/index.mjs")
		if _, err := os.Stat(cli); err != nil {
			cli = filepath.Join(root, "node_modules/tailwindcss/lib/cli.js")
		}
		args = []string{"node", cli}
	}
	args = append(args, "-i", j.Input, "-o", output)
	if j.Config != "" {
		args = append(args, "-c", j.Config)
	}
	return args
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

// unlike returns the jobs for which two tools wrote different stylesheets, or only one
// of them wrote one.
func unlike(root string, jobs []job, a, b string) []job {
	return slices.DeleteFunc(jobs, func(j job) bool {
		one, err1 := readBuilt(root, filepath.Join(a, j.Name))
		other, err2 := readBuilt(root, filepath.Join(b, j.Name))
		return (err1 == nil) == (err2 == nil) && bytes.Equal(one, other)
	})
}

// buildAll builds the stylesheets with a tool: all of them, or those whose name matches
// only, or those that the tool other has built in another way.
func buildAll(root, tool, program string, parallel int, only, other string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	if other != "" {
		jobs = unlike(root, jobs, tool, other)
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
	if only == "" && other == "" || all == nil {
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	args := command(root, tool, program, j, output)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = filepath.Join(root, j.Dir)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	ownGroup(cmd)
	cmd.WaitDelay = time.Second
	start := time.Now()
	err := cmd.Run()
	r.Took = time.Since(start)
	if cmd.ProcessState != nil { // it is nil when the program could not be started
		r.Memory = mostMemory(cmd.ProcessState)
	}
	text := log.String()
	r.Log = text[:min(len(text), 2000)]
	if ctx.Err() != nil {
		err = errors.New("took longer than two minutes")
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
