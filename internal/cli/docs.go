package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gav4you/go4wind/docs"
	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/skills"
)

const docsUsage = `Usage: %[1]s docs [-o file] [pages]

Prints the documentation of this version, in Markdown. Without a page it lists them.

  %[1]s docs config           prints a page
  %[1]s docs config#plugins   prints a part of one
  %[1]s docs all              prints everything in one text
  %[1]s docs skill            prints a skill, from which AI assistants learn how to use
                             %[1]s

  -o, -output file
      write it to a file (default: standard output)
`

// docPages are the pages of the documentation, in the order of the README.
var docPages = []string{"moving", "command", "config", "themes", "typography", "extra-classes", "fixes", "go", "front-ends", "editors", "assistants", "explain", "check", "upgrade", "canonicalize", "sort", "limits"}

const repository = "https://github.com/gav4you/go4wind"

// docsStart is how the text with all pages begins, before the list of them.
const docsStart = `# go4wind

go4wind makes the stylesheet of a project with Tailwind CSS 3 or 4 as Tailwind's own command does, and it needs no Node. This is all of its documentation in one text. The version is %s.

These commands add it to a project with a go.mod, and write what a new project needs:

    go get -tool github.com/gav4you/go4wind/cmd/go4wind@latest
    go tool go4wind init

Then "go tool go4wind" is what the pages call go4wind. ` + repository + `#install has other ways to install it.

These are the pages and their parts:
`

// runDocs prints pages of the documentation and returns the exit status.
func runDocs(_ go4wind.Options, args []string, stdout, stderr io.Writer) int {
	f := NewFlags()
	output := f.String("o, output", "", "`file` to write it to")
	names, err := f.Parse(args)
	if err == flag.ErrHelp {
		fmt.Fprintf(stdout, docsUsage, command)
		return 0
	}
	var texts []string
	for _, name := range names {
		if err != nil {
			break
		}
		var text string
		text, err = docsFor(name)
		texts = append(texts, text)
	}
	if err != nil {
		return Misused(stderr, command+" docs", err)
	}
	if len(names) == 0 {
		run := howToRun()
		texts = []string{fmt.Sprintf("These are the pages of the documentation and their parts. Print one with\n\"%s docs config\" or \"%[1]s docs config#plugins\", or everything with\n\"%[1]s docs all\". What AI assistants should know first is in\n\"%[1]s docs skill\".\n%s", run, listOfPages())}
	}
	if err := save(*output, strings.Join(texts, "\n\n")+"\n", stdout); err != nil {
		fmt.Fprintf(stderr, "%s docs: %v\n", command, err)
		return 1
	}
	return 0
}

// listOfPages returns the names of the pages, with their titles and the names of their parts.
func listOfPages() string {
	var b strings.Builder
	for _, name := range docPages {
		for _, p := range partsOf(readPage(name)) {
			switch p.level {
			case 1:
				fmt.Fprintf(&b, "\n%s: %s\n", name, p.title)
			case 2:
				fmt.Fprintf(&b, "  #%s\n", p.name)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// docsFor returns what a name stands for: all pages, one, a part of one, or the skill for AI
// assistants. The address of a page is a name too, such as those in the messages of go4wind.
func docsFor(name string) (string, error) {
	if name == "skill" {
		// The version says later whether the copy in a project is an old one
		text := strings.ReplaceAll(skills.Go4wind, "\r\n", "\n")
		text = strings.Replace(text, "\n---\n", "\nmetadata:\n  version: "+strconv.Quote(ownVersion())+"\n---\n", 1)
		return strings.TrimSpace(text), nil
	}
	if name == "all" {
		texts := []string{fmt.Sprintf(docsStart, versions()) + listOfPages()}
		for _, page := range docPages {
			texts = append(texts, readPage(page))
		}
		return strings.Join(texts, "\n\n"), nil
	}
	page, part, hasPart := strings.Cut(name, "#")
	page = strings.TrimSuffix(page[strings.LastIndexByte(page, '/')+1:], ".md")
	if slices.Contains(docPages, page) {
		text := readPage(page)
		if !hasPart {
			return text, nil
		}
		parts := partsOf(text)
		i := slices.IndexFunc(parts, func(p docPart) bool { return p.name == part })
		if i < 0 {
			var names []string
			for _, p := range parts[1:] {
				names = append(names, "#"+p.name)
			}
			return "", fmt.Errorf("the page %s has no part #%s. Its parts are %s", page, part, strings.Join(names, ", "))
		}
		return parts[i].text, nil
	}

	// The name of a part alone
	var found []string
	var text string
	for _, other := range docPages {
		for _, p := range partsOf(readPage(other))[1:] {
			if p.name == part || !hasPart && p.name == page {
				found = append(found, other+"#"+p.name)
				text = p.text
			}
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("there is no page %q. The pages are %s, all is for all of them, and skill for the one for AI assistants", name, strings.Join(docPages, ", "))
	case 1:
		return text, nil
	}
	return "", errors.New("several pages have that part: " + strings.Join(found, ", "))
}

var linkBackRe = regexp.MustCompile(`(?m)^\[All pages\]\(.*\)\n\n`)

// readPage returns the text of a page. Links to the rest of the repository are addresses in it.
func readPage(name string) string {
	b, err := docs.Pages.ReadFile(name + ".md")
	if err != nil {
		panic(err)
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	text = linkBackRe.ReplaceAllString(text, "")
	return strings.TrimSpace(strings.ReplaceAll(text, "](../", "]("+repository+"/blob/main/"))
}

// docPart is a heading of a page and what belongs to it.
type docPart struct {
	level       int    // 1 for the title of the page
	title, name string // name is the end of the address that GitHub gives it
	text        string
}

var headingRe = regexp.MustCompile("(?m)^(#{1,6}) (.+)$|^[ \t]*```")

// partsOf returns the parts of a page, first the page itself.
func partsOf(text string) (parts []docPart) {
	var starts []int
	isCode := false
	for _, m := range headingRe.FindAllStringSubmatchIndex(text, -1) {
		if m[2] < 0 {
			isCode = !isCode
		} else if !isCode {
			title := text[m[4]:m[5]]
			name := addressOf(title)
			for n := 1; slices.ContainsFunc(parts, func(p docPart) bool { return p.name == name }); n++ {
				name = addressOf(title) + "-" + strconv.Itoa(n)
			}
			parts = append(parts, docPart{level: m[3] - m[2], title: title, name: name})
			starts = append(starts, m[0])
		}
	}
	for i := range parts {
		end := len(text)
		for j := i + 1; j < len(parts); j++ {
			if parts[j].level <= parts[i].level {
				end = starts[j]
				break
			}
		}
		parts[i].text = strings.TrimSpace(text[starts[i]:end])
	}
	return parts
}

// addressOf returns the end of the address that GitHub gives a heading.
func addressOf(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-', r == '_', unicode.IsLetter(r), unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}
