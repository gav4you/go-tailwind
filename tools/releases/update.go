package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// A problem is a step of an update that failed.
type problem struct {
	Step   string
	Output string // the end of what it printed
	// Compares is set for a script that failed after it had written its files,
	// because the engine is not the same yet.
	Compares bool `json:",omitempty"`
}

// update brings the repository at root to a version of Tailwind, except for what
// has to be ported by hand: it names the version, installs it, and runs the
// scripts that write the engine's data and the recordings. source is Tailwind's
// source at that version. It goes on after a script that fails, because the
// others are still of use.
func (e engine) update(ctx context.Context, root, version, source string, log io.Writer) (problems []problem, err error) {
	changed, err := e.rename(root, version)
	if err != nil {
		return nil, err
	}
	for _, name := range changed {
		fmt.Fprintln(log, "names the version:", name)
	}

	npm := filepath.Join(root, filepath.FromSlash(e.npm))
	for copied, original := range e.copies {
		b, err := os.ReadFile(filepath.Join(source, original))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(npm, copied), b, 0o644); err != nil {
			return nil, err
		}
	}
	how := "install"
	if version == e.version {
		how = "ci" // exactly what package-lock.json has
	}
	if p := run(ctx, log, npm, "npm", how, "--ignore-scripts", "--no-audit", "--no-fund"); p != nil {
		return nil, fmt.Errorf("%s:\n%s", p.Step, p.Output)
	}

	start := func(s script) *problem {
		args := []string{s.file}
		if s.source {
			args = append(args, source)
		}
		p := run(ctx, log, npm, "node", args...)
		if p != nil {
			p.Compares = s.compares
		}
		return p
	}
	for _, s := range e.data {
		if p := start(s); p != nil {
			problems = append(problems, *p)
		}
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		slots = make(chan struct{}, 4)
	)
	for _, group := range e.record {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			for _, s := range group {
				if p := start(s); p != nil {
					mu.Lock()
					problems = append(problems, *p)
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return problems, ctx.Err()
}

// run runs a program and says how long it took.
func run(ctx context.Context, log io.Writer, folder, name string, args ...string) *problem {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = folder
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	step := strings.Join(append([]string{name}, args...), " ")
	began := time.Now()
	err := cmd.Run()
	if err != nil {
		fmt.Fprintf(log, "%s: %v\n%s\n", step, err, out.String())
		return &problem{Step: step, Output: last(out.String(), 30) + "\n" + err.Error()}
	}
	fmt.Fprintf(log, "%s: %.1f s\n", step, time.Since(began).Seconds())
	return nil
}

// last returns the last lines of a text.
func last(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], "\n")
}

// rename writes the new version where the old one is: in the code, and in the
// comment that starts Tailwind's output. Most of the files with that comment are
// recorded again afterwards. Those that need the sources of Postiz are not, so
// the comment is what the engine needs to match them. It returns the names of
// the files.
func (e engine) rename(root, version string) (changed []string, err error) {
	if version == e.version {
		return nil, nil
	}
	replace := func(file string, r *strings.Replacer) error {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		text := r.Replace(string(b))
		if text == string(b) {
			return nil
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		changed = append(changed, filepath.ToSlash(name))
		return os.WriteFile(file, []byte(text), 0o644)
	}

	code := strings.NewReplacer(`"`+e.version+`"`, `"`+version+`"`, `'`+e.version+`'`, `'`+version+`'`)
	names := slices.Clone(e.names)
	for _, s := range e.scripts() {
		names = append(names, e.npm+"/"+s.file)
	}
	for _, pattern := range names {
		files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if err := replace(file, code); err != nil {
				return nil, err
			}
		}
	}

	comment := strings.NewReplacer("tailwindcss v"+e.version+" |", "tailwindcss v"+version+" |")
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" && !strings.Contains(filepath.ToSlash(file), "/testdata/") || name == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		switch filepath.Ext(file) {
		case ".css", ".go", ".html", ".json", ".txtar":
			return replace(file, comment)
		}
		return nil
	})
	return changed, err
}

// copyRepository copies the files of the repository at root that git knows or
// would add.
func copyRepository(ctx context.Context, root, to string) error {
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	for name := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		from := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Lstat(from)
		if os.IsNotExist(err) || err == nil && !info.Mode().IsRegular() {
			continue
		}
		if err != nil {
			return err
		}
		b, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		file := filepath.Join(to, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, b, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}
