package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// A comparison is what differs between an engine and a version of Tailwind.
type comparison struct {
	Major   int
	Engine  string // the version that the engine matches
	Version string // the version that it is compared with
	Run     string `json:",omitempty"` // the page of the run on GitHub

	// Problems are the steps that failed, so something is missing here.
	Problems []problem `json:",omitempty"`
	Suites   []suiteResult
	// Files are those in the repository that the scripts write in another way
	// with this version. The number of the version itself does not count.
	Files []writtenFile `json:",omitempty"`

	// The rest is only there for another version than the engine's.

	Date         string        `json:",omitempty"` // of the release
	Changelog    string        `json:",omitempty"`
	Source       []changedFile `json:",omitempty"` // of Tailwind, to port
	Dependencies []dependency  `json:",omitempty"` // to port as well
	Tests        []failure     `json:",omitempty"` // of all others, with the new recordings
	TestsRan     int           `json:",omitempty"`
}

// A suiteResult is a recorded.Suite with what is not the same.
type suiteResult struct {
	Name   string
	Size   int // stylesheets or class names
	Unread int // of them, those that need a JavaScript engine
	// Known are the differences that the engine had before, and New the others.
	Known int
	New   []built `json:",omitempty"`
	// Fixed are the cases that are the same, but in the list of known gaps.
	Fixed []string `json:",omitempty"`
}

// differs counts the stylesheets or class names that are not the same.
func (s suiteResult) differs() (n int) {
	for _, b := range s.New {
		n += b.Count
	}
	return n
}

// passes reports whether the engine is the same as the version of Tailwind that
// it names, apart from the known gaps, and so are the files in the repository.
func (c *comparison) passes() bool {
	for _, s := range c.Suites {
		if len(s.New)+len(s.Fixed) > 0 {
			return false
		}
	}
	return c.Version == c.Engine && len(c.Problems)+len(c.Files) == 0
}

// compare compares the engine in the repository at root with a version of
// Tailwind, in a copy of the repository inside the folder scratch.
func (e engine) compare(ctx context.Context, root, version, scratch string, log io.Writer) (*comparison, error) {
	c := &comparison{Major: e.major, Engine: e.version, Version: version}
	updated := filepath.Join(scratch, "go4wind")
	source := filepath.Join(scratch, "tailwindcss-"+version)
	fmt.Fprintf(log, "comparing the engine for %s with Tailwind %s in %s\n", e.version, version, scratch)
	if err := copyRepository(ctx, root, updated); err != nil {
		return nil, err
	}
	if err := download(ctx, version, source); err != nil {
		return nil, err
	}
	written, err := watchFiles(ctx, updated, filepath.Join(scratch, "git"))
	if err != nil {
		return nil, err
	}
	problems, err := e.update(ctx, updated, version, source, log)
	if err != nil {
		return nil, err
	}
	for _, p := range problems {
		if p.Compares && version != e.version {
			c.Tests, c.TestsRan = append(c.Tests, failure{Package: p.Step, Failed: 1, Of: 1, Output: p.Output}), c.TestsRan+1
			continue
		}
		c.Problems = append(c.Problems, p)
	}
	names, err := written()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		f, err := compareFile(root, updated, name, e.version, version)
		if err != nil {
			return nil, err
		}
		if f != nil {
			c.Files = append(c.Files, *f)
			fmt.Fprintf(log, "%s is not the same: %q, but the repository has %q\n", f.Name, f.New, f.Old)
		}
	}

	program := filepath.Join(scratch, "releases")
	if p := compile(ctx, updated, program); p != nil {
		c.Problems = append(c.Problems, *p)
		return c, nil // and so nothing else can run
	}
	builds, err := e.builds(ctx, program, filepath.Join(updated, "testdata"))
	if err != nil {
		c.Problems = append(c.Problems, problem{Step: "the comparison one by one", Output: err.Error()})
	}
	c.Suites = suiteResults(builds)
	for _, s := range c.Suites {
		fmt.Fprintf(log, "%s: %d of %d are not the same, and %d that are known\n", s.Name, s.differs(), s.Size, s.Known)
	}
	if version == e.version {
		return c, nil
	}

	for _, module := range []string{".", "go4windjs"} {
		failed, ran, err := goTests(ctx, log, filepath.Join(updated, module))
		if err != nil {
			c.Problems = append(c.Problems, problem{Step: "go test", Output: err.Error()})
		}
		c.Tests, c.TestsRan = append(c.Tests, failed...), c.TestsRan+ran
	}

	// What Tailwind itself has changed
	old := filepath.Join(scratch, "tailwindcss-"+e.version)
	if err := download(ctx, e.version, old); err != nil {
		return nil, err
	}
	if c.Source, err = changedFiles(ctx, e, old, source); err != nil {
		return nil, err
	}
	c.Dependencies, err = e.changedDependencies(filepath.Join(root, e.npm), filepath.Join(updated, e.npm), old, source)
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(filepath.Join(source, "CHANGELOG.md"))
	if err != nil {
		return nil, err
	}
	c.Changelog, c.Date = changelog(string(text), e.version, version)
	return c, nil
}

// suiteResults puts the builds together that belong to one suite.
func suiteResults(builds []built) (suites []suiteResult) {
	for _, b := range builds {
		i := slices.IndexFunc(suites, func(s suiteResult) bool { return s.Name == b.Suite })
		if i < 0 {
			i, suites = len(suites), append(suites, suiteResult{Name: b.Suite})
		}
		s := &suites[i]
		s.Size += b.Size
		switch {
		case b.Unread != "":
			s.Unread++
		case b.Gap != "" && b.Count > 0:
			s.Known++
		case b.Gap != "":
			s.Fixed = append(s.Fixed, b.Name)
		case b.Count > 0:
			s.New = append(s.New, b)
		}
	}
	return suites
}

// ---- The files that the scripts write

// A writtenFile is a file that a script has written with another content.
type writtenFile struct {
	Name string
	// Old and New are the content where the first difference is.
	Old, New string `json:",omitempty"`
}

// watchFiles returns a function that names the files in a folder that are new or
// not the same as now. git keeps the list, in the folder gitDir.
func watchFiles(ctx context.Context, folder, gitDir string) (written func() ([]string, error), err error) {
	git := func(args ...string) (string, error) {
		args = append([]string{"--git-dir=" + gitDir, "--work-tree=" + folder, "-c", "init.defaultBranch=main", "-c", "core.autocrlf=false"}, args...)
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = folder
		out, err := cmd.Output()
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			err = fmt.Errorf("%w: %s", err, exit.Stderr)
		}
		if err != nil {
			return "", fmt.Errorf("git: %w", err)
		}
		return string(out), nil
	}
	if _, err := git("init", "--quiet"); err != nil {
		return nil, err
	}
	if _, err := git("add", "--all"); err != nil {
		return nil, err
	}
	return func() ([]string, error) {
		out, err := git("ls-files", "-z", "--modified", "--others", "--exclude-standard")
		if err != nil {
			return nil, err
		}
		names := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
		slices.Sort(names)
		return slices.DeleteFunc(slices.Compact(names), func(name string) bool { return name == "" }), nil
	}, nil
}

// compareFile compares a file in two folders, a .gz file unpacked. It returns nil
// when only the version is another one.
func compareFile(oldFolder, newFolder, name, oldVersion, newVersion string) (*writtenFile, error) {
	named := strings.NewReplacer(oldVersion, newVersion)
	read := func(folder string) (string, error) {
		b, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
		if os.IsNotExist(err) {
			return "", nil
		}
		if err == nil && strings.HasSuffix(name, ".gz") {
			var z *gzip.Reader
			if z, err = gzip.NewReader(bytes.NewReader(b)); err == nil {
				b, err = io.ReadAll(z)
			}
		}
		return named.Replace(string(b)), err
	}
	old, err := read(oldFolder)
	if err != nil {
		return nil, err
	}
	new, err := read(newFolder)
	if err != nil || old == new {
		return nil, err
	}
	at := 0
	for at < min(len(old), len(new)) && old[at] == new[at] {
		at++
	}
	around := func(s string) string {
		return strings.ToValidUTF8(s[max(at-80, 0):min(at+120, len(s))], "")
	}
	return &writtenFile{Name: name, Old: around(old), New: around(new)}, nil
}
