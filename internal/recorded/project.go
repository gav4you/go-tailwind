package recorded

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A Project is one of testdata/tailwind4/projects, with what npm @tailwindcss/cli makes of it:
// see reference/tailwind4/make-cli-fixtures.mjs.
type Project struct {
	Dir, Input       string // Input is empty if the project has none
	Minify, Optimize bool
	CSS, Error       string
}

var projectFile = regexp.MustCompile(`(?m)^-- (.+) --\n`)

// ReadProject reads a project, and writes its files to the folder.
func ReadProject(path, folder string) (p Project, err error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	starts := projectFile.FindAllStringSubmatchIndex(text, -1)
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		switch name, content := text[at[2]:at[3]], text[at[1]:end]; name {
		case "want.css":
			p.CSS = content
		case "error":
			p.Error = content
		default:
			file := filepath.Join(folder, name)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return p, err
			}
			if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
				return p, err
			}
		}
	}

	p.Dir = folder
	for _, line := range strings.Split(text[:starts[0][0]], "\n") {
		if dir, ok := strings.CutPrefix(line, "dir: "); ok {
			p.Dir = filepath.Join(folder, dir)
		}
		if input, ok := strings.CutPrefix(line, "input: "); ok {
			p.Input = filepath.Join(folder, input)
		}
		p.Minify = p.Minify || line == "flag: --minify"
		p.Optimize = p.Optimize || line == "flag: --optimize"
	}
	return p, nil
}
