package main

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

var (
	codeBlock = regexp.MustCompile("(?ms)^[ \t]*```.*?^[ \t]*```[ \t]*$")
	codeSpan  = regexp.MustCompile("`[^`\n]+`")
	heading   = regexp.MustCompile(`(?m)^#{1,6} (.+)$|<a name="([^"]+)">`)
	link      = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)
	address   = regexp.MustCompile(`https://github\.com/gav4you/go4wind[\w./?=#-]*`)
	conflict  = regexp.MustCompile(`(?m)^(<{7}|>{7}) .*`)
)

// anchors returns the addresses that GitHub gives the headings of a Markdown file,
// and those that the file sets itself.
func anchors(text string) map[string]bool {
	found := map[string]bool{}
	for _, m := range heading.FindAllStringSubmatch(codeBlock.ReplaceAllString(text, ""), -1) {
		title := strings.Map(func(r rune) rune {
			switch {
			case r == ' ':
				return '-'
			case r == '-', r == '_', unicode.IsLetter(r), unicode.IsDigit(r):
				return unicode.ToLower(r)
			}
			return -1
		}, link.ReplaceAllString(m[1], "$1"))
		name := title + m[2]
		for n := 1; found[name]; n++ {
			name = title + "-" + strconv.Itoa(n)
		}
		found[name] = true
	}
	return found
}

// TestLinks follows the links from one file of the repository to another, and the
// addresses of the documentation in its code, such as those in messages. It also
// finds the marks that a merge left in a page.
func TestLinks(t *testing.T) {
	root := os.DirFS("../..")
	if _, err := fs.Stat(root, "research"); err != nil {
		t.Skip("this is the module without the rest of the repository")
	}
	pages := map[string]map[string]bool{} // the anchors of each page that a link leads to
	follow := func(file, target string) {
		to, anchor, _ := strings.Cut(target, "#")
		if own, ok := strings.CutPrefix(to, "https://github.com/gav4you/go4wind"); ok {
			page, isPage := strings.CutPrefix(own, "/blob/main/")
			form, isForm := strings.CutPrefix(own, "/issues/new?template=")
			switch {
			case own == "":
				to = "README.md"
			case isPage:
				to = page
			case isForm:
				to = ".github/ISSUE_TEMPLATE/" + form
			default:
				return
			}
		} else if strings.Contains(to, ":") {
			return
		} else if to == "" {
			to = file
		} else {
			to = path.Join(path.Dir(file), to)
		}
		if _, err := fs.Stat(root, to); err != nil {
			t.Errorf("%s: %s leads to no file", file, target)
			return
		}
		if anchor == "" || path.Ext(to) != ".md" {
			return
		}
		if pages[to] == nil {
			pages[to] = anchors(read(t, "../../"+to))
		}
		if !pages[to][anchor] {
			t.Errorf("%s: %s leads to no heading", file, target)
		}
	}
	err := fs.WalkDir(root, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == ".git" || name == "node_modules" || name == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		switch path.Ext(file) {
		case ".md":
			text := codeSpan.ReplaceAllString(codeBlock.ReplaceAllString(read(t, "../../"+file), ""), "")
			for _, m := range link.FindAllStringSubmatch(text, -1) {
				follow(file, m[2])
			}
			if mark := conflict.FindString(text); mark != "" {
				t.Errorf("%s has a conflict that nobody solved: %s", file, mark)
			}
		case ".go", ".js", ".cjs", ".yml":
			for _, target := range address.FindAllString(read(t, "../../"+file), -1) {
				follow(file, target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
