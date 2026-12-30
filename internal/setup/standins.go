package setup

import (
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// standIns are the packages of Tailwind that go4wind has one of its own for on npm, and the
// names of those (tools/npm/standins.go).
var standIns = map[string]string{
	"tailwindcss":            "tailwindcss",
	"@tailwindcss/cli":       "cli",
	"@tailwindcss/node":      "node",
	"@tailwindcss/oxide":     "oxide",
	"@tailwindcss/postcss":   "postcss",
	"@tailwindcss/turbopack": "turbopack",
	"@tailwindcss/vite":      "vite",
	"@tailwindcss/webpack":   "webpack",
}

// StandIns are the lines of a package.json that name packages of Tailwind, and what they
// should be so that go4wind's are installed in their place.
type StandIns struct {
	File     string
	Changes  []Change
	Commands []string // that install them, in the folder of File
	ByNPM    bool     // whether the commands are npm's, which change File too
	Has      bool     // whether it names one of go4wind's already
	Kept     []string // names of those for which one of Tailwind is installed nonetheless
}

// FindStandIns looks for the lines in the package.json of a folder, or else in the ones above
// it, as a project of several front ends has them.
func FindStandIns(folder string, version int) StandIns {
	s := StandIns{File: filepath.Join(folder, "package.json")}
	manager := managerOf(folder)
	for folder := range foldersFrom(folder) {
		var pkg packageJSON
		text, err := jsmodule.FromDisk(filepath.Join(folder, "package.json"))
		if err != nil {
			continue
		}
		json.Unmarshal(text, &pkg) // without what is not as npm wants it
		var out, prod, dev []string
		for _, group := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
			for _, name := range slices.Sorted(maps.Keys(group)) {
				standIn, has := standIns[name], strings.HasPrefix(group[name], "npm:@go4wind/")
				s.Has = s.Has || has
				if standIn == "" || slices.Contains(out, name) || has && isInstalled(folder, name) {
					continue
				}
				like := tailwind4.Version
				if name == "tailwindcss" && version == 3 {
					like = tailwind.Version
				}
				spec := "npm:@go4wind/" + standIn + "@"
				if has {
					s.Kept = append(s.Kept, name)
				} else {
					line := func(value string) string {
						quoted, _ := json.Marshal(value)
						return fmt.Sprintf("%q: %s", name, quoted)
					}
					s.Changes = append(s.Changes, Change{line(group[name]), line(spec + "^" + like)})
				}
				out = append(out, name)
				major, _, _ := strings.Cut(like, ".") // for which npm writes ^4.3.5, and which no shell reads in another way
				if arg := name + "@" + spec + major; pkg.Dependencies[name] != "" {
					prod = append(prod, arg)
				} else {
					dev = append(dev, arg)
				}
			}
		}
		if len(s.Changes) == 0 && !s.Has {
			continue
		}
		s.File = filepath.Join(folder, "package.json")
		if s.ByNPM = manager == "npm"; !s.ByNPM {
			s.Commands, s.Kept = []string{manager + " install"}, nil
			break
		}
		// npm keeps what is installed or in its lock file when that has the right version, and
		// doesn't see that it is another package. So the ones of Tailwind have to go first.
		for _, args := range [][]string{append([]string{"npm uninstall"}, out...), append([]string{"npm install"}, prod...), append([]string{"npm install --save-dev"}, dev...)} {
			if len(args) > 1 {
				s.Commands = append(s.Commands, strings.Join(args, " "))
			}
		}
		break
	}
	return s
}

// isInstalled reports whether a package that is there under a name of Tailwind's is one of
// go4wind, or none is.
func isInstalled(folder, name string) bool {
	for folder := range foldersFrom(folder) {
		if text, err := jsmodule.FromDisk(filepath.Join(folder, "node_modules", filepath.FromSlash(name), "package.json")); err == nil {
			var pkg packageJSON
			json.Unmarshal(text, &pkg)
			return strings.HasPrefix(pkg.Name, "@go4wind/")
		}
	}
	return true
}

// managerOf returns the name of the package manager for a folder, by the file in which it or
// one above it has the versions of all packages.
func managerOf(folder string) string {
	for at := range foldersFrom(folder) {
		for _, lock := range []struct{ file, by string }{
			{"package-lock.json", "npm"}, {"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
		} {
			if exists(filepath.Join(at, lock.file)) {
				return lock.by
			}
		}
	}
	return "npm"
}

// foldersFrom gives a folder and those above it, up to the one that is the repository.
func foldersFrom(folder string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for yield(folder) && !exists(filepath.Join(folder, ".git")) {
			if at, err := filepath.Abs(folder); err != nil || at == filepath.Dir(at) {
				return
			}
			folder = filepath.Join(folder, "..")
		}
	}
}
