package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go-tailwind/internal/recorded"
)

// maxReport is a little less than what GitHub takes as the text of an issue.
const maxReport = 60_000

// markdown writes the comparison for people.
func (c *comparison) markdown() string {
	e := engineFor(c.Major)
	r := &report{}
	switch {
	case c.passes():
		r.add("The engine in %s is the same as %s, apart from the known gaps. The repository has what npm tailwindcss %s records.", code(e.folder+"/"), releaseLink(c.Version), c.Version)
	case c.Version == c.Engine:
		r.add("The engine in %s names %s, but not everything is the same as with npm tailwindcss %s.", code(e.folder+"/"), releaseLink(c.Version), c.Version)
	default:
		came := ""
		if c.Date != "" {
			came = " came out on " + c.Date + ", and it"
		}
		r.add("%s%s is newer than the engine in %s, which matches %s. This is what the engine makes today, compared with the new version.", releaseLink(c.Version), came, code(e.folder+"/"), c.Engine)
	}
	for _, p := range c.Problems {
		r.add("**%s failed**, so something is missing here.\n\n%s", code(p.Step), fence("", p.Output))
	}
	if len(c.Suites) > 0 {
		r.add("%s", c.table())
	}
	if c.Version == c.Engine {
		c.addFiles(r, "The scripts in the repository write these files in another way. A minus is what the repository has, and a plus what they write, where the first difference is.")
	} else {
		r.add("%s", c.changes(*e))
	}
	for _, s := range c.Suites {
		s.addDifferences(r)
	}
	c.addTests(r)
	if c.Version != c.Engine {
		r.add("## How to bring the engine to %s\n\n%s\n\nThe first command names the new version everywhere, installs it, and writes the data and the recordings. The changes in Tailwind's source are then ported to Go by hand, until the tests pass. In the pull request the comparison runs again, and it has to find the engine the same as npm tailwindcss %[1]s before the merge.",
			c.Version, fence("sh", "go run ./tools/releases update "+c.Version+"\ngo test ./... && (cd gotwjs && go test ./...)"))
	}
	if c.Run != "" {
		r.add("The whole report is with [the run that made it](%s).", c.Run)
	}
	return r.String()
}

// A report is a text in sections that stays short enough for GitHub.
type report struct{ strings.Builder }

func (r *report) add(format string, args ...any) {
	section := fmt.Sprintf(format, args...)
	if section == "" {
		return
	}
	if r.Len()+len(section) > maxReport {
		title, _, _ := strings.Cut(section, "\n")
		section = strings.TrimSpace(title) + "\n\nThis part is too long to show here."
	}
	r.WriteString(section + "\n\n")
}

// table says how much was compared.
func (c *comparison) table() string {
	var b strings.Builder
	b.WriteString("| Compared | Number | Not the same | Known gaps |\n|---|--:|--:|--:|\n")
	unread := 0
	for _, s := range c.Suites {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", s.Name, number(s.Size), number(s.differs()), number(s.Known))
		unread += s.Unread
	}
	if c.TestsRan > 0 {
		n := 0
		for _, f := range c.Tests {
			n += f.Failed
		}
		fmt.Fprintf(&b, "| Other tests, with the new recordings | %s | %s | |\n", number(c.TestsRan), number(n))
	}
	if unread > 0 {
		fmt.Fprintf(&b, "\n%s of the stylesheets have a config that needs a JavaScript engine. The Go tests of %s build them.", number(unread), code("gotwjs"))
	}
	return strings.TrimSpace(b.String())
}

// changes says what is new in Tailwind.
func (c *comparison) changes(e engine) string {
	var b strings.Builder
	b.WriteString("## What Tailwind changed\n\n")
	if c.Changelog != "" {
		const most = 12_000
		text := plain(c.Changelog)
		if len(text) > most {
			text = text[:strings.LastIndexByte(text[:most], '\n')] + "\n- …"
		}
		b.WriteString(text + "\n\n")
	}
	if len(c.Source) == 0 {
		b.WriteString("Nothing in the source that the engine is a port of.")
	} else {
		fmt.Fprintf(&b, "%s to port ([all changes](%s/compare/%s...%s)):\n\n| Source | Lines added | Removed |\n|---|--:|--:|\n",
			count(len(c.Source), "changed file", "changed files"), repository, gitRef(c.Engine), gitRef(c.Version))
		most := slices.SortedStableFunc(slices.Values(c.Source), func(a, b changedFile) int {
			return cmp.Compare(b.Added+b.Removed, a.Added+a.Removed)
		})
		for i, f := range most {
			if i == 40 {
				fmt.Fprintf(&b, "| and %d more | | |\n", len(most)-i)
				break
			}
			fmt.Fprintf(&b, "| %s | %d | %d |\n", code(f.Name), f.Added, f.Removed)
		}
	}
	var others []string
	for _, d := range c.Dependencies {
		others = append(others, fmt.Sprintf("%s %s instead of %s", code(d.Name), d.New, d.Old))
	}
	if len(others) > 0 {
		fmt.Fprintf(&b, "\n\nTailwind now comes with %s, which the engine has a port of too.", strings.Join(others, ", "))
	}
	var data []string
	for _, f := range c.Files {
		if strings.HasPrefix(f.Name, e.folder+"/") {
			data = append(data, code(f.Name))
		}
	}
	if len(data) > 0 {
		fmt.Fprintf(&b, "\n\nThe scripts write new data for the engine: %s.", strings.Join(data, ", "))
	}
	return strings.TrimSpace(b.String())
}

func (c *comparison) addFiles(r *report, intro string) {
	if len(c.Files) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("## Files\n\n" + intro + "\n")
	for i, f := range c.Files {
		if i == 30 {
			fmt.Fprintf(&b, "\nAnd %d more.\n", len(c.Files)-i)
			break
		}
		fmt.Fprintf(&b, "\n%s\n\n%s\n", code(f.Name), fence("diff", "- "+strconv.Quote(f.Old)+"\n+ "+strconv.Quote(f.New)))
	}
	r.add("%s", b.String())
}

func (s suiteResult) addDifferences(r *report) {
	if len(s.New)+len(s.Fixed) == 0 {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n", s.Name)
	if len(s.New) > 0 {
		b.WriteString("\nLines with a minus are from the engine, and lines with a plus from Tailwind.")
		if len(s.New[0].Groups) > 0 {
			b.WriteString(" Each example is for all class names that look like it, with the number of them that are not the same.")
		}
		b.WriteString("\n")
	}
	for i, x := range s.New {
		if b.Len() > maxReport/3 {
			fmt.Fprintf(&b, "\nAnd %s more.\n", number(len(s.New)-i))
			break
		}
		if len(x.Groups) == 0 {
			var all []string
			for _, d := range x.Differences[:min(2, len(x.Differences))] {
				all = append(all, diff(d))
			}
			if more := len(x.Differences) - len(all) + x.More; more > 0 {
				all = append(all, fmt.Sprintf("  and %d more", more))
			}
			b.WriteString("\n" + details(x.Name, fence("diff", strings.Join(all, "\n"))))
			continue
		}
		for _, g := range x.Groups {
			if b.Len() > maxReport/3 {
				b.WriteString("\nAnd more.\n")
				break
			}
			title := fmt.Sprintf("%s: %s of %s", code(g.Like), number(g.Count), number(g.Of))
			if g.Like == "" {
				title = fmt.Sprintf("Others: %s", number(g.Count))
			}
			fmt.Fprintf(&b, "\n%s\n\n%s\n", title, fence("diff", diff(g.Example)))
		}
	}
	if len(s.Fixed) > 0 {
		b.WriteString("\nThese are the same as Tailwind now, but still in the engine's list of known gaps:\n\n")
		for _, name := range s.Fixed {
			b.WriteString("- " + code(name) + "\n")
		}
	}
	r.add("%s", b.String())
}

func (c *comparison) addTests(r *report) {
	if len(c.Tests) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("## Other tests\n\nThese fail with the new recordings. The output is that of the first failure in each.\n")
	for i, f := range c.Tests {
		if b.Len() > maxReport/4 {
			fmt.Fprintf(&b, "\nAnd %d more.\n", len(c.Tests)-i)
			break
		}
		name := strings.TrimPrefix(f.Package, "github.com/gav4you/go-tailwind/")
		if f.Test != "" {
			name += "." + f.Test
		}
		if f.Of > 1 {
			name += fmt.Sprintf(" (%s of %s)", number(f.Failed), number(f.Of))
		}
		lines := strings.Split(f.Output, "\n")
		for i, line := range lines {
			if len(line) > 300 {
				lines[i] = strings.ToValidUTF8(line[:300], "") + "…"
			}
		}
		if len(lines) > 15 {
			lines = append(lines[:15], "…")
		}
		b.WriteString("\n" + details(name, fence("", strings.Join(lines, "\n"))))
	}
	r.add("%s", b.String())
}

// diff shows a difference as what has to change in the engine.
func diff(d recorded.Difference) string {
	var b strings.Builder
	if d.Rule != "" {
		b.WriteString("  " + strings.Join(strings.Fields(d.Rule), " ") + "\n")
	}
	if d.Moved() {
		return b.String() + "  the same, but in another place"
	}
	want, got := d.Short()
	return b.String() + "- " + got + "\n+ " + want
}

// ---- Markdown

func releaseLink(version string) string {
	if insiders.MatchString(version) {
		return fmt.Sprintf("Tailwind CSS at [%s](%s/tree/%[1]s), on the way to the next version,", gitRef(version), repository)
	}
	return fmt.Sprintf("[Tailwind CSS %s](%s/releases/tag/%s)", version, repository, gitRef(version))
}

// fence puts text in a code block. The line around it is longer than any that
// could end it.
func fence(language, text string) string {
	line := backticks(text, 3)
	return line + language + "\n" + strings.TrimRight(text, "\n") + "\n" + line
}

// code shows text as it is, also in a table.
func code(text string) string {
	text = strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "|", `\|`)
	line := backticks(text, 1)
	if len(line) > 1 {
		return line + " " + text + " " + line
	}
	return line + text + line
}

// backticks returns at least n, and more than text has in a row.
func backticks(text string, n int) string {
	run := 0
	for _, c := range text {
		if c != '`' {
			run = 0
			continue
		}
		run++
		n = max(n, run+1)
	}
	return strings.Repeat("`", n)
}

// details is a part of the page that opens with a click.
func details(title, text string) string {
	title = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "@", "&#64;", "#", "&#35;").Replace(title)
	return "<details><summary>" + title + "</summary>\n\n" + text + "\n\n</details>\n"
}

var (
	pullRequests = regexp.MustCompile(` ?\((?:\[#\d+\]\([^)]*\)(?:, )?)+\)`)
	links        = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mentions     = regexp.MustCompile(`(^|[\s(])([@#][\w/-]+)`)
	codeSpans    = regexp.MustCompile("`+[^`]+`+")
)

// plain is text from Tailwind's changelog without its links, so that it leaves
// no trace in their issues and mentions nobody.
func plain(text string) string {
	text = links.ReplaceAllString(pullRequests.ReplaceAllString(text, ""), "$1")
	var b strings.Builder
	at := 0
	for _, span := range append(codeSpans.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		b.WriteString(mentions.ReplaceAllString(text[at:span[0]], "$1`$2`"))
		b.WriteString(text[span[0]:span[1]])
		at = span[1]
	}
	// They are headings of a page, and here parts of a section
	return regexp.MustCompile(`(?m)^#+ `).ReplaceAllStringFunc(b.String(), func(marks string) string { return "##" + marks })
}

// number writes 12345 as 12,345.
func number(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return number(n) + " " + many
}
