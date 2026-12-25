package main

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/go4wind"
)

// A goProgram is a file that go build writes in a project.
type goProgram struct {
	path string // in the project
	main string // the folder with its code
	from string // the command
	own  bool   // one of the project's files has this command
}

// programs looks for the places where go build leaves a program in a project,
// and says which of them Tailwind 4 takes class names from. While it builds a
// stylesheet, there is a small file in each place. With real, it then builds
// one program of each project that is scanned, and says what that adds to the
// stylesheet. This doesn't run anything from the project, but it changes the
// project's folder, so use a copy.
func programs(root string, real bool, only string) error {
	pattern, err := regexp.Compile(only)
	if err != nil {
		return err
	}
	dirs, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if !pattern.MatchString(dir.Name()) {
			continue
		}
		source := filepath.Join(root, "p", dir.Name())
		commands, _, err := ownCommands(source)
		if err != nil {
			return err
		}
		if len(commands) == 0 {
			fmt.Printf("%s\tno command for Tailwind\n", dir.Name())
			continue
		}
		found, err := goPrograms(source)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			fmt.Printf("%s\tno program\n", dir.Name())
			continue
		}
		scanned, ok, err := scannedPlaces(source, commands, found)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Printf("%s\tnot built with Tailwind 4\n", dir.Name())
			continue
		}
		for _, p := range found {
			who := "default"
			if p.own {
				who = "own"
			}
			what := "left out"
			if scanned[p.path] {
				what = "scanned"
			}
			fmt.Printf("%s\t%s\t%s\t%s\t%s\n", dir.Name(), what, who, p.path, p.from)
		}
		if !real {
			continue
		}
		// The project's own command first
		slices.SortStableFunc(found, func(a, b goProgram) int {
			if a.own == b.own {
				return 0
			} else if a.own {
				return -1
			}
			return 1
		})
		for _, p := range found {
			if scanned[p.path] && p.main != "" {
				fmt.Printf("%s\tbuilt\t%s\t%s\n", dir.Name(), p.path, withProgram(source, commands, p))
				break
			}
		}
	}
	return nil
}

// withProgram builds a program, and says how the stylesheet changes when it is
// there.
func withProgram(source string, commands []ownCommand, p goProgram) string {
	name := filepath.Join(source, p.path)
	cmd := exec.Command("go", "build", "-o", name, ".")
	cmd.Dir = filepath.Join(source, p.main)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOWORK=off", "GOFLAGS=-mod=mod")
	if out, err := cmd.CombinedOutput(); err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return "no program: " + lines[len(lines)-1]
	}
	info, err := os.Stat(name)
	if err != nil {
		return err.Error()
	}
	aside := name + ".aside.exe" // Tailwind leaves .exe out
	for _, c := range commands {
		folder := filepath.Join(source, c.folder)
		o := go4wind.Options{Dir: folder, Input: filepath.Join(folder, optionValue(c.words, "-i", "--input")), NoLibraries: true}
		start := time.Now()
		with, err := go4wind.Build(o)
		took := time.Since(start)
		if err != nil || with.Version != 4 || !slices.ContainsFunc(with.Files, func(f string) bool { return f == name || filepath.Join(folder, f) == name }) {
			continue
		}
		if err := os.Rename(name, aside); err != nil {
			return err.Error()
		}
		start = time.Now()
		without, err := go4wind.Build(o)
		took2 := time.Since(start)
		if err != nil {
			return err.Error()
		}
		before, after := rules(without.CSS), rules(with.CSS)
		var added []string
		for key := range after {
			if _, ok := before[key]; !ok {
				added = append(added, key)
			}
		}
		slices.Sort(added)
		return fmt.Sprintf("%d\t%d\t%d\t%d\t%d\t%d\t%s", info.Size(), len(without.CSS), len(with.CSS), len(added), took2.Milliseconds(), took.Milliseconds(), strings.Join(added[:min(8, len(added))], " | "))
	}
	return "no stylesheet with it"
}

// scannedPlaces puts a file in each place, and says which of them the project's
// own builds of a stylesheet read. ok is false if none of them can be built.
func scannedPlaces(source string, commands []ownCommand, places []goProgram) (scanned map[string]bool, ok bool, err error) {
	var made []string
	defer func() {
		for _, name := range slices.Backward(made) {
			err = errors.Join(err, os.Remove(name))
		}
	}()
	for _, p := range places {
		name := filepath.Join(source, p.path)
		if _, err := os.Lstat(name); err == nil {
			continue // it is a part of the project
		}
		var folders []string
		for folder := filepath.Dir(name); ; folder = filepath.Dir(folder) {
			if _, err := os.Lstat(folder); err == nil {
				break
			}
			folders = append(folders, folder)
		}
		for _, folder := range slices.Backward(folders) {
			if err := os.Mkdir(folder, 0o755); err != nil {
				return nil, false, err
			}
			made = append(made, folder)
		}
		if err := os.WriteFile(name, []byte("\x7fELF\x00\n"), 0o755); err != nil {
			return nil, false, err
		}
		made = append(made, name)
	}

	scanned = map[string]bool{}
	for _, c := range commands {
		folder := filepath.Join(source, c.folder)
		res, err := go4wind.Build(go4wind.Options{Dir: folder, Input: filepath.Join(folder, optionValue(c.words, "-i", "--input")), NoLibraries: true})
		if err != nil || res.Version != 4 {
			continue
		}
		ok = true
		for _, file := range res.Files {
			if !filepath.IsAbs(file) {
				file = filepath.Join(folder, file)
			}
			for _, p := range places {
				if file == filepath.Join(source, p.path) {
					scanned[p.path] = true
				}
			}
		}
	}
	return scanned, ok, nil
}

var (
	ignored    = regexp.MustCompile(`(?m)^//\s*(go:build|\+build) .*\bignore\b`)
	modulePath = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)
	major      = regexp.MustCompile(`^v[0-9]+$`)
	// The files that people build from. In a Dockerfile and in a workflow the
	// program is in another place than the one where they work.
	buildFiles = regexp.MustCompile(`(?i)^(gnu)?makefile$|\.(mk|sh|bash)$|^taskfile\.ya?ml$|^\.?justfile$|air.*\.toml$|^package\.json$`)
	goBuild    = regexp.MustCompile(`(?i)(\bgo|\$[({]go[)}]|\{\{\s*\.?go\s*\}\})\s+build\b|\$[({]go_?build[)}]`)
	changesTo  = regexp.MustCompile(`\bcd\s+([\w./-]+)\s*(&&|;)`)
	assignment = regexp.MustCompile(`(?m)^\s*(?:export\s+|override\s+)?([A-Za-z_][\w-]*)\s*(?::=|\?=|::=|=|:)\s*["']?([^"'\n#]*?)["']?\s*(?:#.*)?$`)
	variable   = regexp.MustCompile(`\$\{?\(?([A-Za-z_]\w*)\)?\}?|\{\{\s*\.?([A-Za-z_][\w-]*)\s*\}\}`)
	// The options of go build that have a value.
	withValue = regexp.MustCompile(`^--?(o|ldflags|tags|gcflags|asmflags|mod|modfile|p|pkgdir|toolexec|buildmode|buildvcs|C|overlay|pgo|installsuffix|compiler|gccgoflags)$`)
)

// goPrograms returns where the programs of a project go: with a plain "go
// build" in the folder of each go.mod, and with the project's own commands.
func goPrograms(source string) ([]goProgram, error) {
	var out []goProgram
	add := func(p goProgram) {
		p.path = filepath.Clean(p.path)
		if info, err := os.Stat(filepath.Join(source, p.path)); err == nil && info.IsDir() {
			return // go build stops, because there is a folder with that name
		}
		if !filepath.IsLocal(p.path) || p.path == "." {
			return
		}
		if i := slices.IndexFunc(out, func(o goProgram) bool { return o.path == p.path }); i < 0 {
			out = append(out, p)
		} else if p.own && !out[i].own {
			out[i] = p
		}
	}
	modules := map[string]string{} // folder to module path
	mains := map[string]bool{}     // folders with a program
	var files []string
	err := filepath.WalkDir(source, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(source, name)
		if d.IsDir() {
			if base := d.Name(); rel != "." && (base == "vendor" || base == "node_modules" || base == "testdata" || strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		folder := filepath.Dir(rel)
		switch {
		case d.Name() == "go.mod":
			data, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			if m := modulePath.FindSubmatch(data); m != nil {
				modules[folder] = string(m[1])
			}
		case strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go"):
			if mains[folder] {
				return nil
			}
			data, err := os.ReadFile(name)
			if err != nil || ignored.Match(data) {
				return err
			}
			if f, err := parser.ParseFile(token.NewFileSet(), "", data, parser.PackageClauseOnly); err == nil && f.Name.Name == "main" {
				mains[folder] = true
			}
		case buildFiles.MatchString(d.Name()):
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// The module that a folder belongs to, and the name of its program.
	moduleOf := func(folder string) string {
		for {
			if _, ok := modules[folder]; ok || folder == "." {
				return folder
			}
			folder = filepath.Dir(folder)
		}
	}
	nameOf := func(folder string) string {
		module := moduleOf(folder)
		rel, _ := filepath.Rel(module, folder)
		p := path.Join(modules[module], filepath.ToSlash(rel))
		if base := path.Base(p); !major.MatchString(base) {
			return base
		}
		return path.Base(path.Dir(p))
	}
	for folder := range mains {
		module := moduleOf(folder)
		if modules[module] == "" {
			continue
		}
		rel, _ := filepath.Rel(module, folder)
		from := "go build ./" + filepath.ToSlash(rel)
		if rel == "." {
			from = "go build"
		}
		add(goProgram{path: filepath.Join(module, nameOf(folder)), main: folder, from: from})
	}

	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(source, file))
		if err != nil {
			return nil, err
		}
		text := continued.ReplaceAllString(string(data), " ")
		values := map[string]string{}
		for _, m := range assignment.FindAllStringSubmatch(text, -1) {
			if _, ok := values[m[1]]; !ok {
				values[m[1]] = m[2]
			}
		}
		for _, line := range strings.Split(text, "\n") {
			for _, m := range goBuild.FindAllStringIndex(line, -1) {
				folder := filepath.Dir(file)
				if cd := changesTo.FindAllStringSubmatch(line[:m[0]], -1); cd != nil {
					to := cd[len(cd)-1][1]
					if path.IsAbs(to) {
						continue
					}
					folder = filepath.Join(folder, to)
				}
				rest := expand(line[m[1]:], values)
				if end := commandEnd.FindStringIndex(rest); end != nil {
					rest = rest[:end[0]]
				}
				words := shellWords(strings.ReplaceAll(rest, `\"`, `"`))
				output := optionValue(words, "-o")
				if output == "" && slices.Contains(words, "-o") || strings.ContainsAny(output, "$`<%{}*") || path.IsAbs(output) {
					continue
				}
				from := file + ": go build" + strings.TrimRight(" "+strings.Join(words, " "), " ")
				var packages []string
				for i, w := range words {
					if !strings.HasPrefix(w, "-") && (i == 0 || !withValue.MatchString(words[i-1])) {
						packages = append(packages, w)
					}
				}
				if len(packages) == 0 {
					packages = []string{"."}
				}
				type named struct{ name, main string }
				var names []named
				for _, p := range packages {
					if strings.ContainsAny(p, "$`<%{}*") {
						continue
					}
					if tree, ok := strings.CutSuffix(p, "..."); ok {
						for main := range mains {
							if in, err := filepath.Rel(filepath.Join(folder, tree), main); err == nil && filepath.IsLocal(in) {
								names = append(names, named{nameOf(main), main})
							}
						}
						continue
					}
					in := filepath.Join(folder, filepath.FromSlash(p))
					if strings.HasSuffix(p, ".go") {
						if output == "" {
							names = append(names, named{strings.TrimSuffix(path.Base(p), ".go"), filepath.Dir(in)})
							continue
						}
						in = filepath.Dir(in)
					}
					if mains[in] {
						names = append(names, named{nameOf(in), in})
					}
				}
				info, err := os.Stat(filepath.Join(source, folder, output))
				switch {
				case output == "" && len(names) == 1:
					add(goProgram{path: filepath.Join(folder, names[0].name), main: names[0].main, from: from, own: true})
				case output == "":
					// More than one, and nothing is written.
				case strings.HasSuffix(output, "/") || err == nil && info.IsDir():
					for _, n := range names {
						add(goProgram{path: filepath.Join(folder, output, n.name), main: n.main, from: from, own: true})
					}
				default:
					p := goProgram{path: filepath.Join(folder, output), from: from, own: true}
					if len(names) > 0 {
						p.main = names[0].main
					}
					add(p)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b goProgram) int { return strings.Compare(a.path, b.path) })
	return out, nil
}

// expand puts the values of variables in their place, as make does.
func expand(s string, values map[string]string) string {
	for range 5 {
		next := variable.ReplaceAllStringFunc(s, func(v string) string {
			m := variable.FindStringSubmatch(v)
			if value, ok := values[m[1]+m[2]]; ok {
				return value
			}
			return v
		})
		if next == s {
			break
		}
		s = next
	}
	return s
}
