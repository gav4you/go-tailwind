package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// swap runs the commands that projects build their stylesheets with, as they
// are written but without watch mode, first with Tailwind's program and then
// with another one in its place. It says in how many projects both write the
// same files. If there are several programs of Tailwind's, such as the one from
// npm and the standalone one, each command runs with the first that doesn't
// stop. It works on copies.
func swap(tailwind []string, program, modules, root, only string, parallel int) error {
	wanted, err := regexp.Compile(only)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	if modules, err = filepath.Abs(cmp.Or(modules, filepath.Join(root, "node_modules"))); err != nil {
		return err
	}
	dirs, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	reports := make([]string, len(dirs))
	verdicts := make([]string, len(dirs))
	errs := make([]error, len(dirs))
	next := make(chan int)
	var workers sync.WaitGroup
	for range parallel {
		workers.Go(func() {
			for i := range next {
				verdicts[i], reports[i], errs[i] = swapProject(tailwind, program, modules, filepath.Join(root, "p", dirs[i].Name()))
			}
		})
	}
	for i, dir := range dirs {
		if wanted.MatchString(dir.Name()) {
			next <- i
		}
	}
	close(next)
	workers.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	count := map[string]int{}
	for i, v := range verdicts {
		count[v]++
		fmt.Print(reports[i])
	}
	for _, v := range []string{swapSame, swapMinified, swapDiffers, swapStops, swapNoReference, swapUnclear} {
		fmt.Printf("%s: %d projects\n", v, count[v])
	}
	return nil
}

// What can come out for a project. If its commands have different results, the
// one that is farther down counts.
const (
	swapSame        = "the same files"
	swapMinified    = "the same rules, minified in another way"
	swapDiffers     = "other files"
	swapStops       = "the other program stops"
	swapNoReference = "Tailwind stops"
	swapUnclear     = "the commands have variables or files that aren't there"
)

func swapProject(tailwind []string, program, modules, source string) (verdict, report string, err error) {
	commands, some, err := ownCommands(source)
	if err != nil || !some {
		return "", "", err
	}
	if len(commands) == 0 {
		return swapUnclear, "", nil
	}

	temp, err := os.MkdirTemp("", "swap")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(temp)
	project := filepath.Join(temp, "project")
	if err := os.CopyFS(project, os.DirFS(source)); err != nil {
		return "", "", err
	}
	if isFolder(modules) {
		if err := os.Symlink(modules, filepath.Join(temp, "node_modules")); err != nil {
			return "", "", err
		}
	}
	order := []string{"", swapSame, swapMinified, swapDiffers, swapStops, swapNoReference}
	worst := 0
	for _, c := range commands {
		var theirs []byte
		var theirLog string
		for _, t := range tailwind {
			var log string
			if theirs, log = swapRun(t, c.words, filepath.Join(project, c.folder), filepath.Join(project, c.output)); theirs != nil {
				break
			}
			theirLog += log + "\n"
		}
		var v string
		var ours []byte
		var ourLog string
		if theirs == nil {
			v = swapNoReference
		} else if ours, ourLog = swapRun(program, c.words, filepath.Join(project, c.folder), filepath.Join(project, c.output)); ours == nil {
			v = swapStops
		} else if bytes.Equal(ours, theirs) {
			v = swapSame
		} else {
			v = swapDiffers
			// go4wind's minifier isn't the one of version 3
			if words := withoutMinify(c.words); len(words) < len(c.words) && bytes.Contains(theirs, []byte("tailwindcss v3")) {
				long, _ := swapRun(tailwind[0], words, filepath.Join(project, c.folder), filepath.Join(project, c.output))
				own, _ := swapRun(program, words, filepath.Join(project, c.folder), filepath.Join(project, c.output))
				if long != nil && bytes.Equal(long, own) {
					v = swapMinified
				}
			}
		}
		if v != swapSame {
			report += fmt.Sprintf("%s: %s: (cd %s && tailwindcss %s) %d and %d bytes\n", filepath.Base(source), v, c.folder, strings.Join(c.words, " "), len(theirs), len(ours))
			switch v {
			case swapNoReference:
				report += said(theirLog)
			default:
				report += said(ourLog)
			}
		}
		worst = max(worst, slices.Index(order, v))
	}
	return order[worst], report, nil
}

// ownCommand is a command that a project builds a stylesheet with.
type ownCommand struct {
	folder, output string // in the project; the folder is where it runs
	words          []string
}

// ownCommands returns the different commands that a project builds stylesheets
// with, without watch mode, if they have no variables in them and their input
// is there. some says whether it has any commands at all.
func ownCommands(source string) (commands []ownCommand, some bool, err error) {
	found, err := projectCommands(source, false)
	if err != nil {
		return nil, false, err
	}
	for _, run := range found {
		c := ownCommand{words: withoutWatch(run.words)}
		input, output := optionValue(c.words, "-i", "--input"), optionValue(c.words, "-o", "--output")
		if input == "" || output == "" || strings.ContainsAny(strings.Join(c.words, " "), "$`<%") || strings.Contains(strings.Join(c.words, " "), "{{") {
			continue
		}
		// It runs in the file's own folder or in one above it.
		folder := filepath.Dir(filepath.FromSlash(run.file))
		for {
			if info, err := os.Stat(filepath.Join(source, folder, input)); err == nil && info.Mode().IsRegular() {
				break
			}
			if folder == "." {
				folder = ""
				break
			}
			folder = filepath.Dir(folder)
		}
		if folder == "" || filepath.IsAbs(input) || filepath.IsAbs(output) {
			continue
		}
		c.folder, c.output = folder, filepath.Join(folder, output)
		if !slices.ContainsFunc(commands, func(o ownCommand) bool { return o.folder == c.folder && slices.Equal(o.words, c.words) }) {
			commands = append(commands, c)
		}
	}
	return commands, len(found) > 0, nil
}

// swapRun runs a command and returns the file that it writes, or nil and what
// it printed. It leaves the folder as it was, but for new empty folders.
func swapRun(program string, words []string, folder, output string) ([]byte, string) {
	before, err := os.ReadFile(output)
	existed := err == nil
	if existed {
		os.Remove(output)
	}
	defer func() {
		os.Remove(output)
		if existed {
			os.WriteFile(output, before, 0o644)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	args := append(strings.Fields(program), words...)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = folder
	log, err := cmd.CombinedOutput()
	if err != nil {
		return nil, string(log) + "\n" + err.Error()
	}
	css, err := os.ReadFile(output)
	if err != nil {
		return nil, string(log) + "\nno file, and no error"
	}
	return css, string(log)
}

// withoutWatch leaves out the options for watch mode.
func withoutWatch(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool {
		name, _, _ := strings.Cut(w, "=")
		return name == "--watch" || name == "-w" || name == "--poll" || name == "-p"
	})
}

// withoutMinify leaves out the options for a small file.
func withoutMinify(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool {
		return w == "-m" || w == "--minify" || strings.HasPrefix(w, "--minify=")
	})
}

func optionValue(words []string, names ...string) string {
	for i, w := range words {
		name, value, ok := strings.Cut(w, "=")
		if slices.Contains(names, name) {
			if ok {
				return value
			}
			if i+1 < len(words) {
				return words[i+1]
			}
		}
	}
	return ""
}

func isFolder(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

// said returns the lines of what a program printed that say why it stopped or
// what it did in its own way.
func said(log string) string {
	var out strings.Builder
	for line := range strings.Lines(terminalCodes.ReplaceAllString(log, "")) {
		line = strings.Trim(line, " \r\n│┌└")
		if telling.MatchString(line) {
			fmt.Fprintf(&out, "    %.300s\n", line)
		}
	}
	return out.String()
}

var (
	terminalCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")
	telling       = regexp.MustCompile(`(?i)error\b.*\w|can't|cannot|not found|unknown|because|warning|no matching|has one`)
)
