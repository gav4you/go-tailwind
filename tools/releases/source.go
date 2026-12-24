package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Downloads and repository of Tailwind.
var (
	downloads  = "https://codeload.github.com/tailwindlabs/tailwindcss/tar.gz/"
	repository = "https://github.com/tailwindlabs/tailwindcss"
)

// insiders is a version that Tailwind publishes for each change on its main
// branch. It ends in the commit.
var insiders = regexp.MustCompile(`^0\.0\.0-insiders\.X?([0-9a-f]{7,40})$`)

// gitRef returns the name of a version in Tailwind's repository.
func gitRef(version string) string {
	if m := insiders.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	return "v" + version
}

// download puts the source of a version of Tailwind in a new folder.
func download(ctx context.Context, version, folder string) error {
	ref := gitRef(version)
	if strings.HasPrefix(ref, "v") {
		ref = "refs/tags/" + ref
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloads+ref, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", req.URL, res.Status)
	}
	if err := unpack(res.Body, folder); err != nil {
		return fmt.Errorf("%s: %w", req.URL, err)
	}
	if insiders.MatchString(version) {
		return nameVersion(folder, version)
	}
	return nil
}

// unpack writes the files of an archive to a new folder, without the folder that
// all of them are in.
func unpack(r io.Reader, folder string) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		_, name, _ := strings.Cut(h.Name, "/")
		if h.Typeflag != tar.TypeReg || name == "" {
			continue // links are not needed
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("%s is not in the folder", h.Name)
		}
		file := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, t)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
}

// nameVersion writes the version into the package.json of the source: between
// two releases it still names the last one, and the scripts compare it with that
// of the npm package.
func nameVersion(folder, version string) error {
	file := filepath.Join(folder, "packages/tailwindcss/package.json")
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	b = regexp.MustCompile(`"version": "[^"]*"`).ReplaceAll(b, []byte(`"version": `+strconv.Quote(version)))
	return os.WriteFile(file, b, 0o644)
}

// A changedFile is a file of Tailwind's source that is not the same in two
// versions, with the number of lines that came and went.
type changedFile struct {
	Name           string
	Added, Removed int
}

var notPorted = regexp.MustCompile(`\.test\.\w+$|__snapshots__/|/test-fixtures/|/tests/|Cargo\.(toml|lock)$`)

// changedFiles compares the parts of Tailwind that an engine is a port of.
func changedFiles(ctx context.Context, e engine, old, new string) (changed []changedFile, err error) {
	for _, part := range e.ported {
		a, b := filepath.Join(old, part), filepath.Join(new, part)
		for _, name := range []*string{&a, &b} {
			if _, err := os.Stat(*name); errors.Is(err, fs.ErrNotExist) {
				*name = os.DevNull
			}
		}
		out, err := exec.CommandContext(ctx, "git", "diff", "--no-index", "--no-renames", "--numstat", "-z", a, b).Output()
		if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			return nil, fmt.Errorf("git diff: %w", err)
		}
		// <added> <removed> <nothing> NUL <old name> NUL <new name> NUL
		fields := strings.Split(string(out), "\x00")
		for ; len(fields) >= 3; fields = fields[3:] {
			name := fields[2]
			if name == os.DevNull {
				name = fields[1]
			}
			for _, folder := range []string{old, new} {
				if rel, err := filepath.Rel(folder, name); err == nil && filepath.IsLocal(rel) {
					name = filepath.ToSlash(rel)
				}
			}
			if notPorted.MatchString(name) {
				continue
			}
			c := changedFile{Name: name}
			fmt.Sscanf(fields[0], "%d\t%d", &c.Added, &c.Removed)
			changed = append(changed, c)
		}
	}
	return changed, nil
}

// A dependency is a package of another project that is ported too, and comes in
// another version.
type dependency struct{ Name, Old, New string }

// changedDependencies compares the versions of what e ports from other projects:
// the npm packages in two folders with a package-lock.json, and the crates in
// two folders with Tailwind's source.
func (e engine) changedDependencies(oldPackages, newPackages, oldSource, newSource string) (changed []dependency, err error) {
	old, err := e.dependencies(oldPackages, oldSource)
	if err != nil {
		return nil, err
	}
	new, err := e.dependencies(newPackages, newSource)
	if err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(new)) {
		if old[name] != new[name] {
			changed = append(changed, dependency{name, old[name], new[name]})
		}
	}
	return changed, nil
}

func (e engine) dependencies(packages, source string) (versions map[string]string, err error) {
	versions = map[string]string{}
	b, err := os.ReadFile(filepath.Join(packages, "package-lock.json"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]struct{ Version string }
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, err
	}
	for _, name := range e.packages {
		// Where Node looks for it first
		for _, folder := range []string{"node_modules/" + e.user + "/node_modules/", "node_modules/"} {
			if p, ok := lock.Packages[folder+name]; ok {
				versions[name] = p.Version
				break
			}
		}
	}
	if len(e.crates) == 0 {
		return versions, nil
	}
	if b, err = os.ReadFile(filepath.Join(source, "Cargo.lock")); err != nil {
		return nil, err
	}
	for _, m := range regexp.MustCompile(`(?m)^name = "(.+)"\r?\nversion = "(.+)"`).FindAllStringSubmatch(string(b), -1) {
		if slices.Contains(e.crates, m[1]) {
			versions[m[1]] = m[2]
		}
	}
	return versions, nil
}

var heading = regexp.MustCompile(`(?m)^## \[(.+?)\](?: - (\S+))?.*$`)

// changelog returns what Tailwind's changelog has about the releases after one
// version, up to another, and the date of the last. For a version that is not a
// release it returns what is not released yet.
func changelog(text, after, upTo string) (sections, date string) {
	from, _ := parseRelease(after)
	to, isRelease := parseRelease(upTo)
	marks := heading.FindAllStringSubmatchIndex(text, -1)
	var out []string
	for i, m := range marks {
		name := text[m[2]:m[3]]
		if isRelease {
			r, ok := parseRelease(name)
			if !ok || r.major != to.major || r.compare(from) <= 0 || r.compare(to) > 0 {
				continue
			}
			if r == to && m[4] >= 0 {
				date = text[m[4]:m[5]]
			}
		} else if name != "Unreleased" {
			continue
		}
		end := len(text)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		out = append(out, strings.TrimSpace(text[m[0]:end]))
	}
	return strings.Join(out, "\n\n"), date
}
