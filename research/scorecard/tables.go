package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	begin = "<!-- scores -->"
	end   = "<!-- /scores -->"
)

// files makes the three files that show the data: README.md, where only the part
// between the two marks is made, matching.md and gaps.md.
func (c *card) files() (map[string]string, error) {
	readme, err := os.ReadFile(filepath.Join(c.dir, "README.md"))
	if err != nil {
		return nil, err
	}
	before, rest, ok := strings.Cut(string(readme), begin)
	_, after, ok2 := strings.Cut(rest, end)
	if !ok || !ok2 {
		return nil, fmt.Errorf("README.md has no part between %s and %s", begin, end)
	}
	sides := c.sides()
	return map[string]string{
		"README.md":   before + begin + "\n" + c.overview(sides) + end + after,
		"matching.md": c.matchingPage(sides[0]),
		"gaps.md":     c.gapsPage(sides[1]),
	}, nil
}

func (c *card) overview(sides []*sideScore) string {
	var b strings.Builder
	for i, s := range sides {
		page := []string{"matching.md", "gaps.md"}[i]
		fmt.Fprintf(&b, "\n### %s: %s\n\n", s.Name, percent(s.Score))
		if i == 1 {
			var filled int
			for _, g := range c.gaps.Gaps {
				if g.Go4wind == "yes" {
					filled++
				}
			}
			fmt.Fprintf(&b, "%d gaps are on the list, made on %s. go4wind fills %d of them. The list can never be complete.\n\n", len(c.gaps.Gaps), c.gaps.Made, filled)
		}
		b.WriteString("| Area | Score | Before | With what waits | Weakest section |\n|---|---:|---:|---:|---|\n")
		for _, a := range s.Areas {
			before := ""
			if r, ok := c.before(s.Name, a.Name); ok {
				before = percent(r.score)
			}
			soon := ""
			if percent(a.Soon) != percent(a.Score) {
				soon = percent(a.Soon)
			}
			weakest := a.Weakest.Name + ", " + percent(a.Weakest.Score)
			if a.Weakest.Score == 100 {
				weakest = "none"
			}
			fmt.Fprintf(&b, "| [%s](%s#%s) | %s | %s | %s | %s |\n", a.Name, page, anchor(a.Name), percent(a.Score), before, soon, weakest)
		}
	}
	return b.String()
}

const madeFrom = "<!-- Made from %s by go run ./scorecard write. Change it there. -->\n\n"

func (c *card) matchingPage(s *sideScore) string {
	var b strings.Builder
	fmt.Fprintf(&b, madeFrom, "matching.json")
	b.WriteString("# Matching Tailwind\n\nHow much of what Tailwind has go4wind has too. [How the scores are made](README.md#how-the-scores-are-made).\n")
	for _, a := range s.Areas {
		fmt.Fprintf(&b, "\n## %s\n\n**%s.** %s\n\n", a.Name, percent(a.Score), a.About)
		b.WriteString("| Section | Score | Counted | What is missing | Work |\n|---|---:|---|---|---|\n")
		for _, x := range a.Sections {
			m := x.Match
			if m.NotMeasured != "" {
				fmt.Fprintf(&b, "| %s | not measured | %s | %s | |\n", x.Name, m.Counts, m.NotMeasured)
				continue
			}
			missing := m.Missing
			if m.Waiting != nil {
				missing = strings.TrimSuffix(missing, ".") + ". " + percent(x.Soon) + " with " + pulls(m.Waiting.Pulls) + ", not merged yet"
			}
			fmt.Fprintf(&b, "| %s | %s | %s of %s %s | %s | %s |\n", x.Name, percent(x.Score), number(m.Have), number(m.Of), m.Counts, missing, m.Work)
		}
		b.WriteString("\n")
		for _, x := range a.Sections {
			m := x.Match
			if m.NotMeasured != "" {
				fmt.Fprintf(&b, "- **%s:** measure it with %s.\n", x.Name, m.How)
				continue
			}
			fmt.Fprintf(&b, "- **%s** is at 100%% when: %s. Measured on %s. How: %s.\n", x.Name, lower(m.Full), m.Measured, m.How)
			for _, has := range []string{"yes", "partly", "no"} {
				var names []string
				for _, y := range m.List {
					if y.Has == has {
						names = append(names, y.Name)
					}
				}
				if len(names) > 0 {
					fmt.Fprintf(&b, "  - %s: %s\n", map[string]string{"yes": "There", "partly": "In part", "no": "Missing"}[has], strings.Join(names, ", "))
				}
			}
		}
	}
	writeLeftOut(&b, c.matching.LeftOut)
	return b.String()
}

func (c *card) gapsPage(s *sideScore) string {
	var b strings.Builder
	fmt.Fprintf(&b, madeFrom, "gaps.json")
	fmt.Fprintf(&b, "# Beating Tailwind\n\nWhat people need and Tailwind doesn't give them, and whether go4wind does. Made on %s from Tailwind's open reports and wishes, from tools that others have made because of a gap, from CSS that browsers have, and from [the questions](../README.md) about real Go projects. It can never be complete.\n\n", c.gaps.Made)
	b.WriteString("- **Counts** is 3 for a gap that is about many, 2 for some, and 1 for few or when nobody has counted. [The rule](README.md#how-the-scores-are-made).\n")
	b.WriteString("- **Work** is for what is missing. **Switch** says that a solution changes the CSS that go4wind shares with Tailwind, so it has to be something that people switch on.\n")
	for _, a := range s.Areas {
		fmt.Fprintf(&b, "\n## %s\n\n**%s.** %s\n", a.Name, percent(a.Score), a.About)
		for _, x := range a.Sections {
			fmt.Fprintf(&b, "\n### %s: %s\n\n", x.Name, percent(x.Score))
			b.WriteString("| What people need | Tailwind | go4wind | How | Counts | Work | Source |\n|---|---|---|---|---:|---|---|\n")
			gaps := slices.Clone(x.Gaps)
			slices.SortStableFunc(gaps, func(p, q *gap) int {
				if d := answers[p.Go4wind] - answers[q.Go4wind]; d != 0 {
					return int(2 * d)
				}
				return int(q.weight() - p.weight())
			})
			for _, g := range gaps {
				work := g.Work
				if g.Switch {
					work += ", switch"
				}
				how := g.How
				if g.Waiting > 0 {
					how += ". Built in " + pulls([]int{g.Waiting}) + ", not merged yet"
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %.0f | %s | %s |\n", g.Need, g.Tailwind, g.Go4wind, how, g.weight(), work, c.sources(g))
			}
		}
	}
	writeLeftOut(&b, c.gaps.LeftOut)
	return b.String()
}

func writeLeftOut(b *strings.Builder, list []leftOut) {
	b.WriteString("\n## Left out\n\nThese can't sensibly reach 100%, so they count for nothing:\n\n")
	for _, x := range list {
		fmt.Fprintf(b, "- **%s:** %s.\n", x.What, x.Why)
	}
}

// sources gives the links of a gap with what was counted there.
func (c *card) sources(g *gap) string {
	var out []string
	for _, s := range g.Sources {
		l, _ := c.source(s)
		out = append(out, "["+l.Name+"]("+l.URL+")")
	}
	if g.Votes > 0 {
		out = append(out, plural(g.Votes, "vote"))
	}
	if g.Stars > 0 {
		out = append(out, number(float64(g.Stars))+" stars")
	}
	if g.Projects[1] > 0 {
		out = append(out, fmt.Sprintf("%s of %s projects", number(float64(g.Projects[0])), number(float64(g.Projects[1]))))
	}
	return strings.Join(out, ", ")
}

var (
	numbered = regexp.MustCompile(`^(discussion|issue|pull|intellisense|typography|forms|prettier) (\d+)$`)
	question = regexp.MustCompile(`^Q(\d+)$`)

	repositories = map[string]string{
		"discussion":   "tailwindcss/discussions/",
		"issue":        "tailwindcss/issues/",
		"pull":         "tailwindcss/pull/",
		"intellisense": "tailwindcss-intellisense/issues/",
		"typography":   "tailwindcss-typography/issues/",
		"forms":        "tailwindcss-forms/issues/",
		"prettier":     "prettier-plugin-tailwindcss/issues/",
	}
)

// source makes a link of a source: "discussion 11669" and the like in Tailwind's
// repositories, "Q44" in the research log, or a whole address.
func (c *card) source(s string) (link, error) {
	if m := numbered.FindStringSubmatch(s); m != nil {
		return link{s, "https://github.com/tailwindlabs/" + repositories[m[1]] + m[2]}, nil
	}
	if m := question.FindStringSubmatch(s); m != nil {
		id, _ := strconv.Atoi(m[1])
		files, _ := filepath.Glob(filepath.Join(c.dir, "..", "questions", fmt.Sprintf("%03d-*.md", id)))
		if len(files) != 1 {
			return link{}, fmt.Errorf("there is no question %s", s)
		}
		return link{s, "../questions/" + filepath.Base(files[0])}, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return link{}, fmt.Errorf("the source %q is no address, and none of the short forms", s)
	}
	name := strings.TrimPrefix(u.Host, "www.")
	path := strings.Trim(u.Path, "/")
	switch parts := strings.Split(path, "/"); {
	case name == "github.com" && len(parts) >= 2:
		name = parts[1]
		if len(parts) > 2 {
			name = parts[len(parts)-1]
		}
	case name == "developer.mozilla.org":
		name = parts[len(parts)-1]
	}
	return link{name, s}, nil
}

func pulls(ids []int) string {
	var out []string
	for _, id := range ids {
		out = append(out, fmt.Sprintf("[#%d](https://github.com/gav4you/go-tailwind/pull/%d)", id, id))
	}
	if n := len(out) - 1; n > 0 {
		return strings.Join(out[:n], ", ") + " and " + out[n]
	}
	return strings.Join(out, "")
}

func plural(n int, thing string) string {
	if n != 1 {
		thing += "s"
	}
	return number(float64(n)) + " " + thing
}

// number writes 336085 as 336,085.
func number(n float64) string {
	s := strconv.FormatFloat(n, 'f', -1, 64)
	whole, _, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func lower(s string) string {
	if strings.HasPrefix(s, "`") || strings.HasPrefix(s, "Tailwind") {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// anchor is the address that GitHub gives to a heading.
func anchor(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}
