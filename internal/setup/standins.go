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
	bunPackage:               "bun-plugin-tailwind",
}

// StandIns are the lines of a package.json that name packages of Tailwind, and what they
// should be so that npm installs those of go4wind in their place.
type StandIns struct {
	File    string
	Changes []Change
	Install string // the command that installs them
	Has     bool   // whether it names one of go4wind's already
}

// FindStandIns looks for the lines in the package.json of a folder, or else in the ones above
// it, as a project of several front ends has them.
func FindStandIns(folder string, version int) StandIns {
	s := StandIns{File: filepath.Join(folder, "package.json"), Install: installer(folder)}
	for folder := range foldersFrom(folder) {
		var pkg packageJSON
		text, err := jsmodule.FromDisk(filepath.Join(folder, "package.json"))
		if err != nil {
			continue
		}
		json.Unmarshal(text, &pkg) // without what is not as npm wants it
		all := maps.Clone(pkg.DevDependencies)
		if all == nil {
			all = map[string]string{}
		}
		maps.Copy(all, pkg.Dependencies)
		for _, name := range slices.Sorted(maps.Keys(all)) {
			standIn := standIns[name]
			if strings.HasPrefix(all[name], "npm:@go4wind/") {
				s.Has = true
				continue
			}
			if standIn == "" {
				continue
			}
			like := tailwind4.Version
			switch {
			case name == "tailwindcss" && version == 3:
				like = tailwind.Version
			case name == bunPackage:
				like = "0.1.2"
			}
			line := func(value string) string {
				quoted, _ := json.Marshal(value)
				return fmt.Sprintf("%q: %s", name, quoted)
			}
			s.Changes = append(s.Changes, Change{line(all[name]), line("npm:@go4wind/" + standIn + "@^" + like)})
		}
		if len(s.Changes) > 0 || s.Has {
			s.File = filepath.Join(folder, "package.json")
			break
		}
	}
	return s
}

// installer returns the command that installs the packages of a folder, by the file in which
// it or one above it has their versions.
func installer(folder string) string {
	for at := range foldersFrom(folder) {
		for _, lock := range []struct{ file, by string }{
			{"package-lock.json", "npm"}, {"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
		} {
			if exists(filepath.Join(at, lock.file)) {
				return lock.by + " install"
			}
		}
	}
	return "npm install"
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
