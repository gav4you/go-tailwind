package main

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	// The files that start a project's builds.
	starts = regexp.MustCompile(`(?i)^(gnu)?makefile|\.(mk|sh|bash|ps1|bat|cmd|nix|ya?ml|toml|go)$|^(\.?justfile|procfile|dockerfile|containerfile)|\.(just|dockerfile)$|^package\.json$`)
	// Tailwind's command, as a word, a path or a variable named for it.
	tailwindCommand = regexp.MustCompile(`(?i)(@tailwindcss/cli(@[\w.^~-]+)?|\btailwind(css)?(-?cli)?(-(extra-)?(linux|macos|windows)[\w.-]*)?(\.exe)?(@[\w.^~-]+)?|\$[({]?\w*(tailwind|\btw)\w*[)}]?|\{\{[^}]*(tailwind|\btw)\w*[^}]*\}\})["'` + "`" + `]?(\s|,|$)`)
	downloads       = regexp.MustCompile(`(?i)\b(curl|wget|iwr|invoke-webrequest|aria2c)\b|://\S*$`)
	continued       = regexp.MustCompile(`(\\|\^|` + "`" + `)\r?\n\s*`)
	commandEnd      = regexp.MustCompile(`&&|\|\||;|\s\|\s|\s&(\s|$)|\s#\s|\s\d?>|["'` + "`" + `]\s*(,|\]|\}|\)|$)`)
	listEnd         = regexp.MustCompile(`["'` + "`" + `\w.]\s*,?\s*[\])]`)
	inQuotes        = regexp.MustCompile(`["'` + "`" + `]([^"'` + "`" + `]*)["'` + "`" + `]`)
	helpOption      = regexp.MustCompile(`(?m)^\s+-([\w-]+)`) // as Go's flag package prints it
	option          = regexp.MustCompile(`^--?[a-zA-Z][\w-]*(=(.*))?$`)
)

// longOption has the long names of the short options.
var longOption = map[string]string{"-i": "--input", "-o": "--output", "-w": "--watch", "-m": "--minify", "-c": "--config"}

// tailwindCommands returns the words after Tailwind's command, for each place
// in a file that runs it to build a stylesheet, or with all, that seems to run
// it for anything.
func tailwindCommands(src string, all bool) [][]string {
	var out [][]string
	src = continued.ReplaceAllString(src, " ")
	for _, m := range tailwindCommand.FindAllStringIndex(src, -1) {
		rest := src[m[1]:]
		line := src[strings.LastIndexByte(src[:m[0]], '\n')+1 : m[0]]
		if starts := commandEnd.FindAllStringIndex(line, -1); len(starts) > 0 {
			line = line[starts[len(starts)-1][1]:]
		}
		if downloads.MatchString(line) {
			continue
		}
		var words []string
		if last := strings.TrimSpace(src[m[0]:m[1]]); strings.HasSuffix(last, ",") {
			// A list of quoted words, over one or more lines
			end := listEnd.FindStringIndex(rest)
			if end == nil {
				continue
			}
			for _, q := range inQuotes.FindAllStringSubmatch(rest[:end[1]], -1) {
				words = append(words, q[1])
			}
		} else {
			if src[m[1]-1] == '\n' {
				continue
			}
			rest, _, _ = strings.Cut(rest, "\n")
			if end := commandEnd.FindStringIndex(rest); end != nil {
				rest = rest[:end[0]]
			}
			words = shellWords(strings.ReplaceAll(rest, `\"`, `"`))
		}
		builds := slices.ContainsFunc(words, func(w string) bool {
			w, _, _ = strings.Cut(w, "=")
			return w == "-i" || w == "--input" || w == "-o" || w == "--output"
		})
		if builds || all && len(words) > 0 && (option.MatchString(words[0]) || slices.Contains([]string{"build", "init", "canonicalize"}, words[0])) {
			out = append(out, words)
		}
	}
	return out
}

// shellWords splits a command as a shell does, as far as these need it: words
// in quotes stay together, and a parenthesis that closes nothing in its word is
// the end, as in (cd ui && tailwindcss -i in.css).
func shellWords(command string) []string {
	var words []string
	var word strings.Builder
	quote, started := rune(0), false
	open := 0
	for _, r := range command {
		if quote == 0 && r == '(' {
			open++
		} else if quote == 0 && r == ')' {
			if open == 0 {
				break
			}
			open--
		}
		switch {
		case r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			quote, started = r, true
		case quote == 0 && unicode.IsSpace(r):
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if started {
		words = append(words, word.String())
	}
	return words
}

// options counts what the projects of each folder give to Tailwind's command,
// and in how many of them a program with the options in its help takes all of
// it. The folders are those of fetch, one for each version of Tailwind.
func options(program string, roots []string, show int) error {
	takes := map[string]bool{}
	var help string
	if program != "" {
		out, _ := exec.Command(program, "-h").CombinedOutput() // it ends with 2
		help = string(out)
		for _, m := range helpOption.FindAllStringSubmatch(help, -1) {
			takes[m[1]] = true
		}
	}
	all := map[string][]int{} // projects by the option, one count for each root
	projects, commands, work := make([]int, len(roots)), make([]int, len(roots)), make([]int, len(roots))
	for i, root := range roots {
		dirs, err := os.ReadDir(filepath.Join(root, "p"))
		if err != nil {
			return err
		}
		for _, dir := range dirs {
			found, err := projectCommands(filepath.Join(root, "p", dir.Name()), false)
			if err != nil {
				return err
			}
			if len(found) == 0 {
				continue
			}
			projects[i]++
			commands[i] += len(found)
			given := map[string]bool{}
			for _, run := range found {
				for n, w := range run.words {
					if n == 0 && w == "build" || option.MatchString(w) {
						if name, _, _ := strings.Cut(w, "="); name != "--watch" && name != "--poll" {
							w = name
						}
						given[w] = true
					}
				}
			}
			ok, counted := true, map[string]bool{}
			for o := range given {
				row := "`" + o + "`"
				if long := longOption[o]; long != "" {
					row = "`" + long + "`, `" + o + "`"
				}
				for short, long := range longOption {
					if o == long {
						row = "`" + long + "`, `" + short + "`"
					}
				}
				if all[row] == nil {
					all[row] = make([]int, len(roots))
				}
				if !counted[row] {
					counted[row] = true
					all[row][i]++
				}
				if name := strings.TrimLeft(o, "-"); !takes[name] && !(o == "build" && strings.Contains(help, program+" build")) {
					ok = false
				}
			}
			if ok {
				work[i]++
			} else if show > 0 {
				show--
				for _, run := range found {
					fmt.Printf("%s\t%s\n", dir.Name(), run)
				}
			}
		}
	}
	row := func(name string, counts []int) {
		fmt.Printf("| %s |", name)
		for _, n := range counts {
			fmt.Printf(" %d |", n)
		}
		fmt.Println()
	}
	fmt.Print("\n| |")
	for _, root := range roots {
		fmt.Printf(" %s |", filepath.Base(root))
	}
	fmt.Println("\n|---|" + strings.Repeat("---:|", len(roots)))
	row("commands", commands)
	row("projects with one", projects)
	if program != "" {
		row("of these, "+filepath.Base(program)+" takes all options", work)
	}
	sum := func(o string) (n int) {
		for _, c := range all[o] {
			n += c
		}
		return n
	}
	for _, o := range slices.SortedFunc(maps.Keys(all), func(a, b string) int {
		return cmp.Or(cmp.Compare(sum(b), sum(a)), cmp.Compare(a, b))
	}) {
		row(o, all[o])
	}
	return nil
}

// listCommands prints the commands of all projects, one in a line: the
// project's folder, the file, and the words after Tailwind's command.
func listCommands(root string) error {
	dirs, err := os.ReadDir(filepath.Join(root, "p"))
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		found, err := projectCommands(filepath.Join(root, "p", dir.Name()), true)
		if err != nil {
			return err
		}
		for _, run := range found {
			fmt.Printf("%s\t%s\n", dir.Name(), run)
		}
	}
	return nil
}

// tailwindRun is one place that runs Tailwind's command.
type tailwindRun struct {
	file  string
	words []string
}

func (r tailwindRun) String() string {
	out := r.file + "\t"
	for i, w := range r.words {
		if i > 0 {
			out += " "
		}
		if strings.ContainsAny(w, " \t") || w == "" {
			w = "'" + w + "'"
		}
		out += w
	}
	return out
}

// projectCommands returns the commands in the files of one project.
func projectCommands(dir string, all bool) ([]tailwindRun, error) {
	var out []tailwindRun
	return out, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !starts.MatchString(d.Name()) || !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > 1<<20 {
			return err
		}
		text, err := os.ReadFile(path)
		if err == nil && bytes.Contains(bytes.ToLower(text), []byte("tailwind")) {
			file, _ := filepath.Rel(dir, path)
			for _, words := range tailwindCommands(string(text), all) {
				out = append(out, tailwindRun{filepath.ToSlash(file), words})
			}
		}
		return err
	})
}
