package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// unreleased returns what no release has yet, each with the ways to write it in the
// documentation. now are the lines for all that there is, released those of v1.txt.
func unreleased(now []string, released string) map[string]*regexp.Regexp {
	found := map[string]*regexp.Regexp{}
	add := func(name, pattern string) { found[name] = regexp.MustCompile(pattern) }
	for _, line := range now {
		if strings.Contains(released, "\n"+line+"\n") {
			continue
		}
		// Such as "command go4wind, -diff bool" and "package go4wind, type Options struct, Dir string"
		of, what, _ := strings.Cut(line, ", ")
		kind, name, _ := strings.Cut(of, " ")
		words := strings.FieldsFunc(what, func(r rune) bool { return strings.ContainsRune(" ,(", r) })
		switch {
		case kind == "plugin":
			name, _, _ = strings.Cut(name, " ")
			if !strings.Contains(released, "\nplugin "+name+" ") {
				add(name, "`"+regexp.QuoteMeta(name)+"`")
			}
		case !strings.Contains(released, "\n"+of+", "): // all of a command or a package
			add(name, `\b`+name+`\b`)
		case kind == "command":
			if option := words[0]; !strings.Contains(released, ", "+option+" ") {
				add(option, "(^|[ `|])-?"+option+`\b`)
			}
		case words[0] == "method": // method (*Styles) Merge(...string) string
			// Errors have a method that tests call too, and a function can have the same name
			if name := words[2]; name != "Error" && !strings.Contains(released, ", func "+name+"(") {
				add(name, "[.`]"+name+`\b`)
			}
		case strings.Contains(what, " struct, "): // type Options struct, Dir string
			if field := words[3]; !strings.Contains(released, " struct, "+field+" ") {
				add(field, "`"+field+`\b|\b`+field+`:`)
			}
		default: // func Diff(Options, string) (DiffResult, error)
			add(name+"."+words[1], `\b`+name+`\.`+words[1]+`\b`)
		}
	}
	return found
}

// TestDocs fails when the documentation describes something that no release has, and
// doesn't say so. GitHub shows the documentation of main, and people install the
// latest release.
func TestDocs(t *testing.T) {
	_, now, err := compare("../..")
	if err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(text), "\r\n", "\n")
	}
	found := unreleased(now, read("v1.txt"))
	if len(found) == 0 {
		return
	}
	next := regexp.MustCompile(`(?m)^## v(\d+\.\d+)\.\d+ \(not released yet\)`).FindStringSubmatch(read("../../CHANGELOG.md"))
	if next == nil {
		t.Fatal("CHANGELOG.md has no section for the next version, and there is something new")
	}
	pages, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	heading := regexp.MustCompile(`(?m)^#{1,6} `)
	for _, page := range append(pages, "../../README.md") {
		sections := heading.Split(read(page), -1)
		said := map[string]bool{} // what the page is about, if its beginning says it
		if start := sections[1]; filepath.Base(page) != "README.md" && strings.Contains(start, "ersion "+next[1]) {
			for name, pattern := range found {
				said[name] = pattern.MatchString(start)
			}
		}
		for _, section := range sections {
			fenced := false
			for _, line := range strings.Split(section, "\n") {
				if strings.HasPrefix(line, "```") {
					fenced = !fenced
				}
				// The section can say it for all its lines. But each row of a table is about
				// something else, and what the README tells people to type has to work.
				says := section
				if line != "" && line[0] == '|' || filepath.Base(page) == "README.md" && (fenced || strings.HasPrefix(line, "    ")) {
					says = line
				}
				if strings.Contains(says, "ersion "+next[1]) {
					continue
				}
				for name, pattern := range found {
					if !said[name] && pattern.MatchString(line) {
						t.Errorf("%s: no release has %s yet, so say \"From version %s on\" where it is described, and leave it out of the README's first steps:\n%s", filepath.Base(page), name, next[1], line)
					}
				}
			}
		}
	}
}
