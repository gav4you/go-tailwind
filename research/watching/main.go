// Command watching tries the watch mode of a program that takes the options of
// Tailwind's command: what it costs while nobody saves anything, and how long it
// takes to notice a save, in each of the ways in which programs write files.
//
//	go run ./watching [-rest 10s] [-saves 200] [-patience 10s] [-modules DIR] PROGRAM DIR INPUT
//
// It works on a copy of DIR, a project for version 4. INPUT is its stylesheet.
// -modules puts a link to a node_modules folder in the copy, for the npm package.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "watching:", err)
		os.Exit(1)
	}
}

func run() error {
	rest := flag.Duration("rest", 10*time.Second, "how long to look at the program while nothing happens")
	saves := flag.Int("saves", 200, "how often to save a page, one after the other, at the end")
	patience := flag.Duration("patience", 0, "how long to wait for a save to show, by default 2 seconds and three times as long as the first stylesheet took")
	modules := flag.String("modules", "", "the node_modules `folder` that the project gets")
	flag.Parse()
	if flag.NArg() != 3 {
		return errors.New("name the program, the project's folder and its stylesheet")
	}
	program, input := strings.Fields(flag.Arg(0)), flag.Arg(2)
	temp, err := os.MkdirTemp("", "watching")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	dir := filepath.Join(temp, "project")
	if err := os.CopyFS(dir, os.DirFS(flag.Arg(1))); err != nil {
		return err
	}
	if *modules != "" {
		if err := os.Symlink(*modules, filepath.Join(dir, "node_modules")); err != nil {
			return err
		}
	}
	page := filepath.Join(dir, "watched.html")
	if err := os.WriteFile(page, []byte(`<p class="w-[1000px]"></p>`), 0o644); err != nil {
		return err
	}

	output := filepath.Join(temp, "out.css")
	cmd := exec.Command(program[0], append(program[1:], "-i", input, "-o", output, "--watch=always")...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	defer cmd.Wait()
	defer syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if wait(output, 1000, 60*time.Second) < 0 {
		return fmt.Errorf("no stylesheet after a minute:\n%s", log.String())
	}
	first := time.Since(start)
	fmt.Printf("first stylesheet after %d ms\n", first.Milliseconds())
	if *patience == 0 {
		*patience = 2*time.Second + 3*first
	}

	time.Sleep(2 * time.Second)
	before, _, err := usage(cmd.Process.Pid)
	if err != nil {
		return err
	}
	time.Sleep(*rest)
	after, memory, err := usage(cmd.Process.Pid)
	if err != nil {
		return err
	}
	fmt.Printf("while nothing happens: %.2f%% of one core, %d MB\n", 100*(after-before).Seconds()/rest.Seconds(), memory>>20)

	next := 1001
	for _, w := range ways {
		var took []time.Duration
		missed := 0
		for range tries {
			if err := w.save(dir, page, next); err != nil {
				return fmt.Errorf("%s: %w", w.name, err)
			}
			if t := wait(output, next, *patience); t < 0 {
				missed++
			} else {
				took = append(took, t)
			}
			next++
			time.Sleep(time.Duration(200+next%7*30) * time.Millisecond)
		}
		if len(took) == 0 {
			fmt.Printf("%s: never noticed\n", w.name)
			continue
		}
		slices.Sort(took)
		fmt.Printf("%s: %d ms, at most %d ms", w.name, took[len(took)/2].Milliseconds(), took[len(took)-1].Milliseconds())
		if missed > 0 {
			fmt.Printf(", %d of %d not noticed", missed, tries)
		}
		fmt.Println()
	}

	var took time.Duration
	for range *saves {
		if err := os.WriteFile(page, text(next), 0o644); err != nil {
			return err
		}
		took = wait(output, next, *patience)
		next++
	}
	_, memory, err = usage(cmd.Process.Pid)
	if err != nil {
		return err
	}
	css, err := os.ReadFile(output)
	if err != nil {
		return err
	}
	fmt.Printf("after %d saves: %d ms for the last one, %d MB, %d of the old classes still there\n", *saves,
		took.Milliseconds(), memory>>20, bytes.Count(css, []byte(`.w-\[`))-1)
	return nil
}

const tries = 5

// ways are the ways in which editors and other programs write a file. Each puts
// the class w-[Npx] into the project.
var ways = []struct {
	name string
	save func(dir, page string, n int) error
}{
	{"over the old text", func(_, page string, n int) error {
		return os.WriteFile(page, text(n), 0o644)
	}},
	{"a new file in its place", func(_, page string, n int) error {
		if err := os.WriteFile(page+"~", text(n), 0o644); err != nil {
			return err
		}
		return os.Rename(page+"~", page)
	}},
	{"emptied first, written later", func(_, page string, n int) error {
		if err := os.WriteFile(page, nil, 0o644); err != nil {
			return err
		}
		time.Sleep(60 * time.Millisecond)
		return os.WriteFile(page, text(n), 0o644)
	}},
	{"deleted, and there again", func(_, page string, n int) error {
		if err := os.Remove(page); err != nil {
			return err
		}
		time.Sleep(60 * time.Millisecond)
		return os.WriteFile(page, text(n), 0o644)
	}},
	{"with the time of the old one", func(_, page string, n int) error {
		old, err := os.Stat(page)
		if err != nil {
			return err
		}
		if err := os.WriteFile(page, text(n), 0o644); err != nil {
			return err
		}
		return os.Chtimes(page, old.ModTime(), old.ModTime())
	}},
	{"a file more", func(dir, _ string, n int) error {
		return os.WriteFile(filepath.Join(dir, fmt.Sprintf("more%d.html", n)), text(n), 0o644)
	}},
	{"a folder more, with a file", func(dir, _ string, n int) error {
		folder := filepath.Join(dir, fmt.Sprintf("more%d", n), "pages")
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(folder, "new.html"), text(n), 0o644)
	}},
	{"a folder more, its file later", func(dir, _ string, n int) error {
		folder := filepath.Join(dir, fmt.Sprintf("later%d", n))
		if err := os.Mkdir(folder, 0o755); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
		return os.WriteFile(filepath.Join(folder, "new.html"), text(n), 0o644)
	}},
	{"200 files at once", func(dir, _ string, n int) error {
		for i := range 200 {
			t := []byte(`<p class="flex"></p>`)
			if i == 199 {
				t = text(n)
			}
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("many%d.html", i)), t, 0o644); err != nil {
				return err
			}
		}
		return nil
	}},
}

// text is always of the same length.
func text(n int) []byte { return fmt.Appendf(nil, `<p class="w-[%dpx]"></p>`, n) }

// wait gives the time until the stylesheet has the class, or -1.
func wait(output string, n int, most time.Duration) time.Duration {
	class := fmt.Appendf(nil, `w-\[%dpx\]`, n)
	start := time.Now()
	for time.Since(start) < most {
		if css, err := os.ReadFile(output); err == nil && bytes.Contains(css, class) {
			return time.Since(start)
		}
		time.Sleep(2 * time.Millisecond)
	}
	return -1
}

// usage gives the processor time and the memory of all processes of a group.
func usage(group int) (time.Duration, int, error) {
	stats, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		return 0, 0, err
	}
	var used time.Duration
	memory := 0
	for _, name := range stats {
		stat, err := os.ReadFile(name)
		if err != nil {
			continue // it ended
		}
		// The name of the program is in parentheses and can have spaces.
		fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if fields[2] != strconv.Itoa(group) {
			continue
		}
		user, _ := strconv.Atoi(fields[11])
		system, _ := strconv.Atoi(fields[12])
		pages, _ := strconv.Atoi(fields[21])
		used += time.Duration(user+system) * 10 * time.Millisecond // Linux counts in 1/100 s
		memory += pages * os.Getpagesize()
	}
	if memory == 0 {
		return 0, 0, errors.New("the program has ended")
	}
	return used, memory, nil
}
