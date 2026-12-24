package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResearchLog checks the real log.
func TestResearchLog(t *testing.T) {
	l, err := load("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range l.check() {
		t.Error(err)
	}
	readme, err := l.readme()
	if err != nil {
		t.Fatal(err)
	}
	if old, _ := os.ReadFile(filepath.Join("..", "README.md")); string(old) != readme {
		t.Error("the tables in README.md are out of date: go run ./rlog index")
	}
}

func TestSameURL(t *testing.T) {
	tests := []struct {
		a, b string
		same bool
	}{
		{"https://github.com/a-h/templ/issues/740", "http://www.github.com/A-H/templ/issues/740/", true},
		{"https://github.com/a-h/templ/issues/740#issue-1", "https://github.com/a-h/templ/issues/740", true},
		{"https://github.com/a-h/templ/issues/740#issuecomment-2", "https://github.com/a-h/templ/issues/740", false},
		{"https://github.com/a-h/templ/pull/740", "https://github.com/a-h/templ/issues/740", true},
		{"https://github.com/a-h/templ/blob/HEAD/cmd/main.go", "https://github.com/a-h/templ/blob/v0.3.1/cmd/main.go#L7", true},
		{"https://github.com/a-h/templ/blob/HEAD/cmd/main.go", "https://github.com/a-h/templ/blob/HEAD/main.go", false},
		{"https://example.com/post?utm_source=x", "https://example.com/post", true},
		{"https://news.ycombinator.com/item?id=1", "https://news.ycombinator.com/item?id=2", false},
		{"data/builds.csv", "data/sizes.csv", false},
	}
	for _, test := range tests {
		if got := sameURL(test.a) == sameURL(test.b); got != test.same {
			t.Errorf("%s and %s: same is %v, want %v", test.a, test.b, got, test.same)
		}
	}
}

func TestSimilarity(t *testing.T) {
	tests := []struct {
		a, b string
		same bool
	}{
		{"How do Go projects install Tailwind?", "How does a Go project install Tailwind", true},
		{"What slows down large builds?", "Which large builds are slow, and what slows them down?", true},
		{"How do Go projects install Tailwind?", "How large is the standalone program?", false},
	}
	for _, test := range tests {
		if got := similarity(test.a, test.b); (got >= tooSimilar) != test.same {
			t.Errorf("%q and %q: %.2f", test.a, test.b, got)
		}
	}
}

func TestAskAndAdd(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("questions", 0o755); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		args []string
		err  string // "" when the step works
	}{
		{[]string{"ask", "-from", "test", "-reach", "5", "-impact", "4", "-effort", "2", "How do projects install the program?"}, ""},
		{[]string{"ask", "-from", "test", "-reach", "1", "-impact", "1", "-effort", "1", "How does a project install the program"}, "there already"},
		{[]string{"ask", "-from", "test", "-reach", "9", "-impact", "1", "-effort", "1", "Who reads this?"}, "from 1 to 5"},
		{[]string{"add", "-q", "1", "-kind", "issue", "https://example.com/1", "Title", "Says"}, ""},
		{[]string{"add", "-q", "1", "-kind", "issue", "https://www.example.com/1/", "Title", "Says"}, "S1 already"},
		{[]string{"add", "-q", "1", "-kind", "issue", "https://example.org/copy-of-1", "title", "Says"}, "S1 and S2 have the same title"},
		{[]string{"add", "-q", "7", "-kind", "issue", "https://example.com/2", "Title", "Says"}, "there is no Q7"},
		{[]string{"add", "-q", "1", "-kind", "rumour", "https://example.com/2", "Title", "Says"}, "none of"},
	}
	for _, step := range steps {
		err := run(step.args)
		if step.err == "" && err != nil || step.err != "" && (err == nil || !strings.Contains(err.Error(), step.err)) {
			t.Errorf("%q: got %v, want %q", step.args, err, step.err)
		}
	}
	l, err := load(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.questions) != 1 || len(l.sources) != 1 {
		t.Errorf("%d questions and %d sources, want one of each", len(l.questions), len(l.sources))
	}
}

func TestCloseNeedsEvidence(t *testing.T) {
	closed := func() *question {
		return &question{ID: 1, File: "001-a.md", Text: "A?", Status: "closed", Reach: 1, Impact: 1, Effort: 1, From: "test", Opened: "2026-01-01",
			Closed: "2026-01-02", Because: "answered", Decision: "drop", Outcome: "No.", Reopen: "Someone asks.", Body: "No, says S1."}
	}
	var sources []*source
	for i := 1; i <= exhaustedAfter; i++ {
		sources = append(sources, &source{ID: i, URL: strings.Repeat("a", i), Kind: "issue", Title: strings.Repeat("T", i), Read: "2026-01-01", Questions: []int{1}, Says: "S"})
	}
	tests := []struct {
		change func(*question)
		err    string
	}{
		{func(q *question) {}, ""},
		{func(q *question) { q.Decision = "" }, "ends in the decision"},
		{func(q *question) { q.Reopen = "" }, "reopen"},
		{func(q *question) { q.Body = "No." }, "needs evidence"},
		{func(q *question) { q.Body = "No, says S9." }, "no source S9"},
		{func(q *question) { q.Because = "bored" }, "answered or exhausted"},
		{func(q *question) { q.Because = "exhausted" }, ""},
	}
	for i, test := range tests {
		q := closed()
		test.change(q)
		l := &researchLog{questions: []*question{q}, sources: sources}
		var got []string
		for _, err := range l.check() {
			got = append(got, err.Error())
		}
		if text := strings.Join(got, "\n"); test.err == "" && text != "" || !strings.Contains(text, test.err) {
			t.Errorf("%d: got %q, want %q", i, text, test.err)
		}
	}
	sources[exhaustedAfter-1].New = true
	q := closed()
	q.Because = "exhausted"
	l := &researchLog{questions: []*question{q}, sources: sources}
	if errs := l.check(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "still added something") {
		t.Errorf("a source that added something: %v", errs)
	}
}
