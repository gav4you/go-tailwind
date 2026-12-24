// Command rlog keeps the research log in the folder above it: the questions in
// questions/ and the sources in sources.csv. It is there so that no question is
// worked on twice, and nothing is read or added twice.
//
//	go run ./rlog find WORDS...      questions and sources with all these words
//	go run ./rlog ask -from WHERE -reach N -impact N -effort N QUESTION
//	go run ./rlog add -q 1,2 -kind KIND [-published DATE] [-nothing-new] URL TITLE SAYS
//	go run ./rlog next               the question to take now
//	go run ./rlog index              write the tables in README.md
//	go run ./rlog check              report what breaks the rules
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rlog:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("say what to do: find, ask, add, next, index or check")
	}
	l, err := load(".")
	if err != nil {
		return err
	}
	switch command, args := args[0], args[1:]; command {
	case "find":
		return l.find(args)
	case "ask":
		return l.ask(args)
	case "add":
		return l.add(args)
	case "next":
		if open := l.ranked(); len(open) > 0 {
			fmt.Printf("Q%d (%s, score %.1f): %s\n", open[0].ID, open[0].Status, open[0].score(), open[0].Text)
		}
		return nil
	case "index":
		readme, err := l.readme()
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(l.dir, "README.md"), []byte(readme), 0o644)
	case "check":
		errs := l.check()
		readme, err := l.readme()
		if err != nil {
			errs = append(errs, err)
		} else if old, _ := os.ReadFile(filepath.Join(l.dir, "README.md")); string(old) != readme {
			errs = append(errs, errors.New("the tables in README.md are out of date: go run ./rlog index"))
		}
		if len(errs) == 0 {
			fmt.Printf("%d questions and %d sources, all in order\n", len(l.questions), len(l.sources))
		}
		return errors.Join(errs...)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func (l *researchLog) find(terms []string) error {
	matches := func(texts ...string) bool {
		text := strings.ToLower(strings.Join(texts, "\n"))
		for _, term := range terms {
			if !strings.Contains(text, strings.ToLower(term)) {
				return false
			}
		}
		return true
	}
	for _, q := range l.questions {
		if matches(q.Text, q.Outcome, q.Body) {
			fmt.Printf("Q%d (%s): %s\n", q.ID, strings.TrimSpace(q.Status+" "+q.Decision), q.Text)
		}
	}
	for _, s := range l.sources {
		if matches(s.URL, s.Title, s.Says) {
			fmt.Printf("S%d (%s) %s: %s\n", s.ID, joinIDs(s.Questions), s.URL, s.Title)
		}
	}
	return nil
}

func (l *researchLog) ask(args []string) error {
	flags := flag.NewFlagSet("ask", flag.ContinueOnError)
	q := &question{Status: "open", Opened: time.Now().UTC().Format(time.DateOnly)}
	flags.StringVar(&q.From, "from", "", "where the question came from")
	flags.IntVar(&q.Reach, "reach", 0, "how many Go developers it is about, 1 to 5")
	flags.IntVar(&q.Impact, "impact", 0, "how much the answer can change what gets built, 1 to 5")
	flags.IntVar(&q.Effort, "effort", 0, "the work to answer it, 1 to 5")
	flags.StringVar(&q.Distinct, "distinct", "", "why it is not the same as a question that looks like it")
	if err := flags.Parse(args); err != nil {
		return err
	}
	q.Text = strings.Join(flags.Args(), " ")
	if found := l.similar(q.Text); len(found) > 0 && q.Distinct == "" {
		var b strings.Builder
		b.WriteString("this looks like a question that is there already; use that, or say with -distinct why it isn't the same:")
		for _, other := range found {
			fmt.Fprintf(&b, "\n  Q%d (%s): %s", other.ID, strings.TrimSpace(other.Status+" "+other.Decision), other.Text)
		}
		return errors.New(b.String())
	}
	for _, other := range l.questions {
		q.ID = max(q.ID, other.ID)
	}
	q.ID++
	q.File = fmt.Sprintf("%03d-%s.md", q.ID, slug(q.Text))
	l.questions = append(l.questions, q)
	if errs := l.check(); len(errs) > 0 {
		return errors.Join(errs...)
	}
	fmt.Printf("Q%d: questions/%s\n", q.ID, q.File)
	return os.WriteFile(filepath.Join(l.dir, "questions", q.File), []byte(q.String()), 0o644)
}

func (l *researchLog) add(args []string) error {
	flags := flag.NewFlagSet("add", flag.ContinueOnError)
	s := &source{Read: time.Now().UTC().Format(time.DateOnly)}
	ids := flags.String("q", "", "the questions it is for, such as 1,2")
	flags.StringVar(&s.Kind, "kind", "", strings.Join(sourceKinds, ", "))
	flags.StringVar(&s.Published, "published", "", "its date, as far as it is known")
	nothing := flags.Bool("nothing-new", false, "it adds nothing that the log doesn't have")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 3 {
		return errors.New("add needs an address, a title and what the source says")
	}
	s.URL, s.Title, s.Says, s.New = flags.Arg(0), flags.Arg(1), flags.Arg(2), !*nothing
	var err error
	if s.Questions, err = parseIDs(*ids); err != nil {
		return err
	}
	if old := l.source(s.URL); old != nil {
		return fmt.Errorf("that is S%d already (%s, read %s): %s\n  %s", old.ID, joinIDs(old.Questions), old.Read, old.Title, old.Says)
	}
	for _, other := range l.sources {
		s.ID = max(s.ID, other.ID)
	}
	s.ID++
	l.sources = append(l.sources, s)
	if errs := l.check(); len(errs) > 0 {
		return errors.Join(errs...)
	}
	fmt.Printf("S%d\n", s.ID)
	return l.writeSources()
}

var notInSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(text string) string {
	s := strings.Trim(notInSlug.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if len(s) > 50 {
		s = s[:50]
		s = s[:strings.LastIndex(s, "-")]
	}
	return s
}

// readme gives README.md with new tables between its marks.
func (l *researchLog) readme() (string, error) {
	data, err := os.ReadFile(filepath.Join(l.dir, "README.md"))
	if err != nil {
		return "", err
	}
	text := string(data)

	var closed, open strings.Builder
	closed.WriteString("| | Question | Answer | Decision |\n|---|---|---|---|\n")
	byDate := slices.Clone(l.questions)
	slices.SortStableFunc(byDate, func(a, b *question) int { return strings.Compare(b.Closed, a.Closed) })
	for _, q := range byDate {
		if q.Status == "closed" {
			fmt.Fprintf(&closed, "| Q%d | [%s](questions/%s) | %s | **%s** |\n", q.ID, q.Text, q.File, q.Outcome, q.Decision)
		}
	}
	open.WriteString("| | Question | Score | Reach | Impact | Effort | Where it came from |\n|---|---|---|---|---|---|---|\n")
	for _, q := range l.ranked() {
		text := fmt.Sprintf("[%s](questions/%s)", q.Text, q.File)
		if q.Status == "active" {
			text += " (now)"
		}
		fmt.Fprintf(&open, "| Q%d | %s | %.1f | %d | %d | %d | %s |\n", q.ID, text, q.score(), q.Reach, q.Impact, q.Effort, q.From)
	}

	for name, table := range map[string]string{"closed": closed.String(), "open": open.String()} {
		start, end := "<!-- "+name+" -->\n", "<!-- /"+name+" -->"
		before, rest, ok := strings.Cut(text, start)
		_, after, ok2 := strings.Cut(rest, end)
		if !ok || !ok2 {
			return "", fmt.Errorf("README.md has no place for the table %q", name)
		}
		text = before + start + table + end + after
	}
	return text, nil
}
