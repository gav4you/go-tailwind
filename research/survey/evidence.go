package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/research/modules"
)

// The facts of a project are the parts of its files that tell how it is set up
// with Tailwind.
type facts struct {
	Module, Version, Time string
	Problem               string `json:",omitempty"`

	Stylesheets []text   `json:",omitempty"` // what Tailwind reads
	Built       []text   `json:",omitempty"` // what it wrote, with its version
	Configs     []string `json:",omitempty"`
	Versions    []text   `json:",omitempty"` // of tailwindcss, in package.json and in lock files
	Commands    []text   `json:",omitempty"` // lines that download or run it
	Pages       []text   `json:",omitempty"` // lines that load it in the browser
}

// A text is what one file says.
type text struct{ Path, Text string }

var (
	readsTailwind = regexp.MustCompile(`@tailwind\b|@apply\b|@import\s+(url\()?["'](tailwindcss|~?@?tailwind)|@(plugin|source|theme|config|custom-variant|variant|utility|reference|screen|responsive)\b`)
	lockedVersion = []*regexp.Regexp{
		regexp.MustCompile(`"(?:node_modules/)?tailwindcss": \{\s*"version": "([^"]+)"`), // npm
		regexp.MustCompile(`(?m)^"?tailwindcss@[^\n]*:\n\s+version:? "?([\w.-]+)`),       // yarn
		regexp.MustCompile(`(?m)^\s+'?/?tailwindcss[@/](\d[\w.-]*)[^\n]*:`),              // pnpm
		regexp.MustCompile(`"tailwindcss": \["tailwindcss@([\w.-]+)"`),                   // bun
	}
)

// evidence prints the facts of every project with Tailwind in a survey, one
// JSON object on each line.
func evidence(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return err
	}
	tailwind := slices.Index(rows[0], "tailwind")
	rows = slices.DeleteFunc(rows[1:], func(row []string) bool { return row[tailwind] == "" })
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	for _, found := range parallel(rows, func(row []string) *facts { return lookUp(row[0], row[1]) }) {
		if err := out.Encode(found); err != nil {
			return err
		}
	}
	return nil
}

func lookUp(module, version string) *facts {
	found := &facts{Module: module, Version: version}
	m, err := modules.Load(module, version)
	if err != nil {
		found.Problem = err.Error()
		return found
	}
	found.Time = m.Time.UTC().Format("2006-01-02")
	pages := 0
	for _, file := range m.Files {
		name := m.Name(file)
		if strings.Contains(name, "node_modules/") || strings.Contains(name, "vendor/") {
			continue
		}
		base, size := path.Base(name), int64(file.UncompressedSize64)
		switch ext := path.Ext(base); {
		case slices.Contains([]string{".css", ".pcss", ".scss", ".postcss", ".less"}, ext):
			start := modules.Read(file, 4<<10)
			if match := banner.FindStringSubmatch(start); match != nil {
				found.Built = append(found.Built, text{name, match[1]})
			} else if size < 200<<10 {
				if all := modules.Read(file, size); readsTailwind.MatchString(all) {
					found.Stylesheets = append(found.Stylesheets, text{name, all[:min(len(all), 32<<10)]})
				}
			}
		case strings.HasPrefix(base, "tailwind") && slices.Contains([]string{".js", ".cjs", ".mjs", ".ts", ".cts", ".mts", ".json"}, ext) && strings.Contains(base, "config"):
			found.Configs = append(found.Configs, name)
		case base == "package.json" && size < 200<<10:
			var list struct{ Dependencies, DevDependencies map[string]string }
			if json.Unmarshal([]byte(modules.Read(file, size)), &list) != nil {
				break
			}
			for _, dependencies := range []map[string]string{list.Dependencies, list.DevDependencies} {
				for _, dependency := range []string{"tailwindcss", "@tailwindcss/cli", "@tailwindcss/vite", "@tailwindcss/postcss"} {
					if v := dependencies[dependency]; v != "" {
						found.Versions = append(found.Versions, text{name, dependency + " " + v})
					}
				}
			}
		case slices.Contains([]string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "npm-shrinkwrap.json"}, base) && size < 8<<20:
			all := modules.Read(file, size)
			for _, pattern := range lockedVersion {
				if match := pattern.FindStringSubmatch(all); match != nil {
					found.Versions = append(found.Versions, text{name, match[1]})
					break
				}
			}
		case (buildFile.MatchString(file.Name) || ext == ".go" && strings.Contains(base, "tailwind") || strings.HasPrefix(strings.ToLower(base), "readme")) && size < 200<<10:
			for line := range strings.Lines(modules.Read(file, size)) {
				if strings.Contains(strings.ToLower(line), "tailwind") {
					found.Commands = append(found.Commands, text{name, strings.TrimRight(line[:min(len(line), 500)], "\r\n")})
				}
			}
		case slices.Contains([]string{".templ", ".html", ".tmpl", ".gohtml", ".tpl", ".htm"}, ext) && pages < 200:
			pages++
			for line := range strings.Lines(modules.Read(file, 64<<10)) {
				if browserScript.MatchString(line) {
					found.Pages = append(found.Pages, text{name, strings.TrimSpace(line[:min(len(line), 500)])})
					break
				}
			}
		}
	}
	return found
}
