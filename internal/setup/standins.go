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
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// standIns are the packages of Tailwind that go4wind has one of its own for on npm, and the
// names of those (tools/npm/standins.go).
var standIns = map[string]string{
	"tailwindcss":            "tailwindcss",
	bunPackage:               "bun-plugin-tailwind",
	"@tailwindcss/cli":       "cli",
	"@tailwindcss/node":      "node",
	"@tailwindcss/oxide":     "oxide",
	"@tailwindcss/postcss":   "postcss",
	"@tailwindcss/turbopack": "turbopack",
	"@tailwindcss/vite":      "vite",
	"@tailwindcss/webpack":   "webpack",
}

// StandIns says how go4wind's packages from npm take the place of Tailwind's in a project.
type StandIns struct {
	Files    []StandInFile // the first is the one for the front end
	Commands []string      // that install them
	Folder   string        // in which to run the commands
	ByNPM    bool          // whether the commands are npm's, which change the files too
	Has      bool          // whether the first file names packages of go4wind already
	Kept     []string      // names of those for which one of Tailwind is installed nonetheless
}

// StandInFile is a package.json that names packages of Tailwind.
type StandInFile struct {
	Name    string
	Changes []Change // the lines with their names, and what they should be
}

// FindStandIns looks in the package.json of a folder, or else in the ones above it, as a
// project of several front ends has them.
func FindStandIns(folder string, version int) StandIns {
	at := ""
	for folder := range foldersFrom(folder) {
		if standInsOf(folder) != nil {
			at = folder
			break
		}
	}
	if at == "" {
		return StandIns{Files: []StandInFile{{Name: filepath.Join(folder, "package.json")}}}
	}
	manager := managerOf(folder)
	s, folders := StandIns{Folder: at, ByNPM: manager == "npm"}, []string{at}
	if s.ByNPM {
		// The packages of a project share what is installed, so if one of them kept Tailwind,
		// npm would take that for the others too.
		s.Folder, folders = npmPackages(at)
	}
	var out, outOf, installs []string
	back := map[string]string{} // the packages of the project for each install
	install := func(args []string, of string) {
		if len(args) < 2 {
			return
		}
		key := strings.Join(args, " ")
		if _, isKnown := back[key]; !isKnown {
			installs = append(installs, key)
		}
		back[key] += of
	}
	for i, folder := range folders {
		file := StandInFile{Name: filepath.Join(folder, "package.json")}
		of := ""
		if folder != s.Folder {
			rel, _ := filepath.Rel(s.Folder, folder)
			of = " -w " + filepath.ToSlash(rel)
		}
		prod, dev := []string{""}, []string{" --save-dev"}
		for _, p := range standInsOf(folder) {
			has := strings.HasPrefix(p.spec, "npm:@go4wind/")
			s.Has = s.Has || has && i == 0
			if has && isInstalled(folder, p.name) {
				continue
			}
			like := tailwind4.Version
			switch {
			case p.name == bunPackage:
				like = "0.1.2"
			case p.name == "tailwindcss" && (i == 0 && version == 3 || i > 0 && isFor3Re.MatchString(p.spec)):
				like = tailwind.Version
			}
			spec := "npm:@go4wind/" + standIns[p.name] + "@"
			if has {
				s.Kept = append(s.Kept, p.name)
			} else {
				line := func(value string) string {
					quoted, _ := json.Marshal(value)
					return fmt.Sprintf("%q: %s", p.name, quoted)
				}
				file.Changes = append(file.Changes, Change{line(p.spec), line(spec + "^" + like)})
			}
			if !slices.Contains(out, p.name) {
				out = append(out, p.name)
			}
			if len(outOf) == 0 || outOf[len(outOf)-1] != of {
				outOf = append(outOf, of)
			}
			major, _, _ := strings.Cut(like, ".") // for which npm writes ^4.3.5, and which no shell reads in another way
			if arg := p.name + "@" + spec + major; p.isDev {
				dev = append(dev, arg)
			} else {
				prod = append(prod, arg)
			}
		}
		if i == 0 || len(file.Changes) > 0 {
			s.Files = append(s.Files, file)
		}
		install(prod, of)
		install(dev, of)
	}
	if !s.ByNPM {
		s.Commands, s.Kept = []string{manager + " install"}, nil
		return s
	}
	// npm keeps what is installed or in its lock file when that has the right version, and
	// doesn't see that it is another package. So the ones of Tailwind have to go first.
	if len(out) > 0 {
		s.Commands = []string{"npm uninstall" + strings.Join(outOf, "") + " " + strings.Join(out, " ")}
	}
	for _, args := range installs {
		s.Commands = append(s.Commands, "npm install"+back[args]+args)
	}
	return s
}

// isFor3Re is for the versions of Tailwind 3 in a package.json.
var isFor3Re = lazyregexp.New(`^\D*3(?:\.|$)`)

// A needed is a package that a package.json names.
type needed struct {
	name, spec string
	isDev      bool
}

// standInsOf returns the packages that a package.json has of those in standIns.
func standInsOf(folder string) (all []needed) {
	text, err := jsmodule.FromDisk(filepath.Join(folder, "package.json"))
	if err != nil {
		return nil
	}
	var pkg packageJSON
	json.Unmarshal(text, &pkg) // without what is not as npm wants it
	for _, group := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
		for _, name := range slices.Sorted(maps.Keys(group)) {
			if standIns[name] != "" && !slices.ContainsFunc(all, func(p needed) bool { return p.name == name }) {
				all = append(all, needed{name, group[name], pkg.Dependencies[name] == ""})
			}
		}
	}
	return all
}

// npmPackages returns the folder of a project of several packages, and those of its packages
// that name one of Tailwind, first the one that is asked about. For another project it is
// only that one.
func npmPackages(folder string) (top string, folders []string) {
	folders = []string{folder}
	for at := range foldersFrom(folder) {
		var pkg struct{ Workspaces json.RawMessage }
		text, err := jsmodule.FromDisk(filepath.Join(at, "package.json"))
		if err != nil || json.Unmarshal(text, &pkg) != nil || len(pkg.Workspaces) == 0 {
			continue
		}
		var patterns []string
		var object struct{ Packages []string }
		if json.Unmarshal(pkg.Workspaces, &patterns) != nil {
			json.Unmarshal(pkg.Workspaces, &object)
			patterns = object.Packages
		}
		for _, pattern := range append([]string{"."}, patterns...) {
			files, _ := filepath.Glob(filepath.Join(at, filepath.FromSlash(pattern), "package.json"))
			for _, file := range files {
				if dir := filepath.Dir(file); !slices.Contains(folders, dir) && standInsOf(dir) != nil {
					folders = append(folders, dir)
				}
			}
		}
		return at, folders
	}
	return folder, folders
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
