// Command notice writes the file NOTICE: the projects that go4wind is ported from,
// as CREDITS.md lists them, with the licence texts in licenses/. Whoever passes on a
// program with their code in it has to pass on these texts too, and tools that
// collect licences look for a file of this name.
//
//	go run ./tools/notice
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const header = `go4wind
Copyright 2026 gav4you

go4wind is under the Apache License 2.0, except for its minifier in
internal/lightningcss, which is under the Mozilla Public License 2.0. The source
code of both is at https://github.com/gav4you/go4wind.

Most of it is ported from the projects below. If you pass on a program that has
the package go4wind, go4windcolor, go4windhttp/go4winddev, tailwind or tailwind4 in it,
pass on these notices too. The packages go4windhttp and go4windmerge need none of them.
`

func main() {
	text, err := notice(".")
	if err == nil {
		err = os.WriteFile("NOTICE", []byte(text), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "notice:", err)
		os.Exit(1)
	}
}

var (
	// A project in a table of CREDITS.md, with its version, copyright and use.
	rowRe  = regexp.MustCompile(`(?m)^\| (.*?\[(.+?)\]\((.+?)\).*?) \| .*? \| (.*?) \| .* \|$`)
	linkRe = regexp.MustCompile(`\[(.+?)\]\(.+?\)`)
	// The name of its licence text, if that is not the name of the project.
	fileRe = regexp.MustCompile("[;,]? ?`([^`]+)\\.txt`")
)

// notice returns what NOTICE has to say about the project in a folder.
func notice(root string) (string, error) {
	credits, err := os.ReadFile(filepath.Join(root, "CREDITS.md"))
	if err != nil {
		return "", err
	}
	type licence struct {
		text     string
		projects []string
	}
	var licences []*licence
	byText := map[string]*licence{}
	unused := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(root, "licenses", "*.txt"))
	if err != nil {
		return "", err
	}
	for _, file := range files {
		unused[filepath.Base(file)] = true
	}
	for _, section := range strings.Split(string(credits), "\n## ") {
		if strings.HasPrefix(section, "go4windjs/") {
			continue // Go modules, which come with their own licences
		}
		for _, row := range rowRe.FindAllStringSubmatch(section, -1) {
			title, name, address, copyright := row[1], row[2], row[3], row[4]
			if strings.Contains(title, "CC0-1.0") {
				continue // asks for no notice
			}
			file := strings.ToLower(strings.NewReplacer("@", "", "/", "-", " ", "-").Replace(name)) + ".txt"
			if m := fileRe.FindStringSubmatch(title); m != nil {
				file = m[1] + ".txt"
			}
			text, err := os.ReadFile(filepath.Join(root, "licenses", file))
			if err != nil {
				return "", fmt.Errorf("the licence of %s in CREDITS.md: %w", name, err)
			}
			delete(unused, file)

			title = linkRe.ReplaceAllString(fileRe.ReplaceAllString(title, ""), "$1")
			title = strings.NewReplacer("**", "", "`", "", " ()", "").Replace(title)
			project := title + "\n" + address + "\nCopyright: " + linkRe.ReplaceAllString(copyright, "$1") + "\n"

			// Some projects have the same text, but for its line breaks and the s in https.
			same := strings.ReplaceAll(strings.Join(strings.Fields(string(text)), " "), "http:", "https:")
			l := byText[same]
			if l == nil {
				l = &licence{text: strings.Trim(string(text), "\n")}
				byText[same] = l
				licences = append(licences, l)
			}
			if !strings.Contains(strings.Join(l.projects, ""), project) {
				l.projects = append(l.projects, project)
			}
		}
	}
	for file := range unused {
		return "", fmt.Errorf("licenses/%s: CREDITS.md has no project with this licence", file)
	}
	var b strings.Builder
	b.WriteString(header)
	for _, l := range licences {
		b.WriteString("\n" + strings.Repeat("=", 80) + "\n\n" + strings.Join(l.projects, "\n") + "\n" + l.text + "\n")
	}
	return b.String(), nil
}
