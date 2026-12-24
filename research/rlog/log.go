package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A question is one file in questions/. The lines between the two "---" lines
// at its top are the fields below, the rest is the body.
type question struct {
	ID       int
	Text     string
	Status   string // open, active or closed
	Reach    int    // how many Go developers it is about, 1 to 5
	Impact   int    // how much the answer can change what gets built, 1 to 5
	Effort   int    // the work to answer it, 1 to 5
	From     string // where it came from
	Opened   string
	Distinct string // why it is not the same as a question that looks like it

	// Of a closed question.
	Closed   string
	Because  string // answered, or exhausted: new sources added nothing any more
	Decision string // build, drop or wait
	Outcome  string // the answer in one line
	Reopen   string // the new evidence that would open it again

	File string
	Body string
}

// score ranks the open questions: what matters most for the least work first.
func (q *question) score() float64 {
	return float64(q.Reach*q.Impact) / float64(q.Effort)
}

// A source is one row of sources.csv: something that was read, run or measured.
type source struct {
	ID        int
	URL       string // or, for a measurement, the path of its result in this folder
	Kind      string
	Title     string
	Published string // as exact as it is known: 2026, 2026-04 or 2026-04-25
	Read      string
	Questions []int
	New       bool // it added something that the log didn't have
	Says      string
}

var sourceKinds = []string{"article", "discussion", "docs", "forum", "issue", "measurement", "package", "repository"}

var sourceHeader = []string{"id", "url", "kind", "title", "published", "read", "questions", "new", "says"}

// exhaustedAfter is how many sources in a row have to add nothing before a
// question counts as exhausted.
const exhaustedAfter = 5

// tooSimilar is the share of words two questions may have in common.
const tooSimilar = 0.5

type researchLog struct {
	dir       string
	questions []*question
	sources   []*source
}

func load(dir string) (*researchLog, error) {
	l := &researchLog{dir: dir}
	files, err := filepath.Glob(filepath.Join(dir, "questions", "*.md"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		q, err := parseQuestion(string(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		q.File = filepath.Base(file)
		l.questions = append(l.questions, q)
	}
	data, err := os.ReadFile(l.sourcesFile())
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	l.sources, err = parseSources(data)
	if err != nil {
		return nil, fmt.Errorf("sources.csv: %w", err)
	}
	return l, nil
}

func (l *researchLog) sourcesFile() string { return filepath.Join(l.dir, "sources.csv") }

func parseQuestion(text string) (*question, error) {
	head, body, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(text, "---\n") {
		return nil, errors.New("has no fields between two --- lines")
	}
	q := &question{Body: strings.TrimSpace(body)}
	for line := range strings.SplitSeq(head, "\n") {
		key, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		if !ok {
			return nil, fmt.Errorf("not a field: %q", line)
		}
		var err error
		switch key {
		case "id":
			q.ID, err = strconv.Atoi(value)
		case "question":
			q.Text = value
		case "status":
			q.Status = value
		case "reach":
			q.Reach, err = strconv.Atoi(value)
		case "impact":
			q.Impact, err = strconv.Atoi(value)
		case "effort":
			q.Effort, err = strconv.Atoi(value)
		case "from":
			q.From = value
		case "opened":
			q.Opened = value
		case "distinct":
			q.Distinct = value
		case "closed":
			q.Closed = value
		case "because":
			q.Because = value
		case "decision":
			q.Decision = value
		case "outcome":
			q.Outcome = value
		case "reopen":
			q.Reopen = value
		default:
			return nil, fmt.Errorf("unknown field %q", key)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return q, nil
}

func (q *question) String() string {
	var b strings.Builder
	b.WriteString("---\n")
	field := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", key, value)
		}
	}
	field("id", strconv.Itoa(q.ID))
	field("question", q.Text)
	field("status", q.Status)
	field("reach", strconv.Itoa(q.Reach))
	field("impact", strconv.Itoa(q.Impact))
	field("effort", strconv.Itoa(q.Effort))
	field("from", q.From)
	field("opened", q.Opened)
	field("distinct", q.Distinct)
	field("closed", q.Closed)
	field("because", q.Because)
	field("decision", q.Decision)
	field("outcome", q.Outcome)
	field("reopen", q.Reopen)
	b.WriteString("---\n")
	if q.Body != "" {
		b.WriteString("\n" + q.Body + "\n")
	}
	return b.String()
}

func parseSources(data []byte) ([]*source, error) {
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || !slices.Equal(rows[0], sourceHeader) {
		return nil, fmt.Errorf("the first line has to be %s", strings.Join(sourceHeader, ","))
	}
	var sources []*source
	for i, row := range rows[1:] {
		s := &source{URL: row[1], Kind: row[2], Title: row[3], Published: row[4], Read: row[5], New: row[7] == "yes", Says: row[8]}
		if s.ID, err = strconv.Atoi(strings.TrimPrefix(row[0], "S")); err != nil {
			return nil, fmt.Errorf("row %d: id: %w", i+2, err)
		}
		if s.Questions, err = parseIDs(row[6]); err != nil {
			return nil, fmt.Errorf("S%d: questions: %w", s.ID, err)
		}
		if row[7] != "yes" && row[7] != "no" {
			return nil, fmt.Errorf("S%d: new has to be yes or no", s.ID)
		}
		sources = append(sources, s)
	}
	return sources, nil
}

func (l *researchLog) writeSources() error {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write(sourceHeader)
	for _, s := range l.sources {
		added := "no"
		if s.New {
			added = "yes"
		}
		w.Write([]string{fmt.Sprintf("S%d", s.ID), s.URL, s.Kind, s.Title, s.Published, s.Read, joinIDs(s.Questions), added, s.Says})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return os.WriteFile(l.sourcesFile(), b.Bytes(), 0o644)
}

func parseIDs(text string) ([]int, error) {
	var ids []int
	for _, field := range strings.Fields(strings.ReplaceAll(text, ",", " ")) {
		id, err := strconv.Atoi(strings.TrimPrefix(field, "Q"))
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func joinIDs(ids []int) string {
	var parts []string
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("Q%d", id))
	}
	return strings.Join(parts, " ")
}

// sameURL gives the form in which two addresses of the same page are equal.
func sameURL(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" {
		return address
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	path := strings.TrimSuffix(u.Path, "/")
	query := u.Query()
	for key := range query {
		if strings.HasPrefix(key, "utm_") || key == "ref" {
			query.Del(key)
		}
	}
	same := host + path
	if host == "github.com" {
		same = strings.ToLower(same) // GitHub doesn't tell Owner/Repo from owner/repo
		// It shows a file under every branch, tag and commit, and a pull
		// request under issues too.
		if parts := strings.Split(same, "/"); len(parts) > 4 {
			switch parts[3] {
			case "blob", "tree", "raw", "blame":
				parts = slices.Delete(parts, 3, 5)
			case "pull":
				parts[3] = "issues"
			}
			same = strings.Join(parts, "/")
		}
	}
	if len(query) > 0 {
		same += "?" + query.Encode()
	}
	// Only a comment has an address of its own after the #.
	if strings.Contains(u.Fragment, "comment-") {
		same += "#" + u.Fragment
	}
	return same
}

var (
	word      = regexp.MustCompile(`[\p{L}\p{N}]+`)
	stopWords = strings.Fields(`a about an and any are as at be by can do does for from go golang go4wind
		has have how in into is it its of on or our should tailwind that the their them they this to use used
		we what when where which who why with would`)
)

// words gives what a question is about: its words without the common ones, and
// without a plural s.
func words(text string) map[string]bool {
	set := map[string]bool{}
	for _, w := range word.FindAllString(strings.ToLower(text), -1) {
		if slices.Contains(stopWords, w) {
			continue
		}
		if len(w) > 3 && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		set[w] = true
	}
	return set
}

// similarity is the share of words that two texts have in common, from 0 to 1.
func similarity(a, b string) float64 {
	x, y := words(a), words(b)
	common := 0
	for w := range x {
		if y[w] {
			common++
		}
	}
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	return float64(common) / float64(len(x)+len(y)-common)
}

func (l *researchLog) similar(text string) []*question {
	var found []*question
	for _, q := range l.questions {
		if q.Text != text && similarity(q.Text, text) >= tooSimilar {
			found = append(found, q)
		}
	}
	return found
}

func (l *researchLog) question(id int) *question {
	for _, q := range l.questions {
		if q.ID == id {
			return q
		}
	}
	return nil
}

func (l *researchLog) source(address string) *source {
	for _, s := range l.sources {
		if sameURL(s.URL) == sameURL(address) {
			return s
		}
	}
	return nil
}

// ranked gives the questions that are not closed, the one to take next first.
func (l *researchLog) ranked() []*question {
	var open []*question
	for _, q := range l.questions {
		if q.Status != "closed" {
			open = append(open, q)
		}
	}
	slices.SortStableFunc(open, func(a, b *question) int {
		if (a.Status == "active") != (b.Status == "active") {
			if a.Status == "active" {
				return -1
			}
			return 1
		}
		if a.score() != b.score() {
			if a.score() > b.score() {
				return -1
			}
			return 1
		}
		return a.ID - b.ID
	})
	return open
}

var sourceRef = regexp.MustCompile(`\bS(\d+)\b`)

// check returns everything in the log that breaks its rules.
func (l *researchLog) check() []error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	sources := map[int]*source{}
	addresses, titles := map[string]int{}, map[string]int{}
	for _, s := range l.sources {
		if sources[s.ID] != nil {
			fail("S%d is there twice", s.ID)
		}
		sources[s.ID] = s
		if first, ok := addresses[sameURL(s.URL)]; ok {
			fail("S%d and S%d are the same source: %s", first, s.ID, s.URL)
		} else {
			addresses[sameURL(s.URL)] = s.ID
		}
		// An article can be on a site and in the repository that the site is made of.
		if first, ok := titles[strings.ToLower(s.Title)]; ok {
			fail("S%d and S%d have the same title, so they are the same source, or one of them needs another title: %s", first, s.ID, s.Title)
		} else {
			titles[strings.ToLower(s.Title)] = s.ID
		}
		if !slices.Contains(sourceKinds, s.Kind) {
			fail("S%d: the kind %q is none of %s", s.ID, s.Kind, strings.Join(sourceKinds, ", "))
		}
		if s.Title == "" || s.Says == "" {
			fail("S%d has no title, or doesn't say what is in it", s.ID)
		}
		if _, err := time.Parse(time.DateOnly, s.Read); err != nil {
			fail("S%d: read has to be a date: %q", s.ID, s.Read)
		}
		if s.Kind == "measurement" {
			if _, err := os.Stat(filepath.Join(l.dir, filepath.FromSlash(s.URL))); err != nil {
				fail("S%d: there is no result %s", s.ID, s.URL)
			}
		}
		if len(s.Questions) == 0 {
			fail("S%d belongs to no question", s.ID)
		}
		for _, id := range s.Questions {
			if l.question(id) == nil {
				fail("S%d: there is no Q%d", s.ID, id)
			}
		}
	}

	ids := map[int]string{}
	for _, q := range l.questions {
		if ids[q.ID] != "" {
			fail("Q%d is both %s and %s", q.ID, ids[q.ID], q.File)
		}
		ids[q.ID] = q.File
		if !strings.HasPrefix(q.File, fmt.Sprintf("%03d-", q.ID)) {
			fail("%s: the name has to start with %03d-", q.File, q.ID)
		}
		if q.Text == "" || q.From == "" || q.Opened == "" {
			fail("%s: question, from and opened have to be there", q.File)
		}
		for _, n := range []int{q.Reach, q.Impact, q.Effort} {
			if n < 1 || n > 5 {
				fail("%s: reach, impact and effort go from 1 to 5", q.File)
				break
			}
		}
		for _, other := range l.similar(q.Text) {
			if other.ID < q.ID && q.Distinct == "" {
				fail("%s asks the same as %s; say in the field distinct why it doesn't, or drop one", q.File, other.File)
			}
		}
		for _, ref := range sourceRef.FindAllStringSubmatch(q.Body, -1) {
			id, _ := strconv.Atoi(ref[1])
			if s := sources[id]; s == nil {
				fail("%s: there is no source S%d", q.File, id)
			} else if !slices.Contains(s.Questions, q.ID) {
				fail("%s uses S%d, which doesn't list Q%d", q.File, id, q.ID)
			}
		}
		switch q.Status {
		case "open", "active":
			if q.Decision != "" || q.Closed != "" {
				fail("%s has a decision, but is not closed", q.File)
			}
		case "closed":
			errs = append(errs, l.checkClosed(q)...)
		default:
			fail("%s: the status is open, active or closed, not %q", q.File, q.Status)
		}
	}
	return errs
}

func (l *researchLog) checkClosed(q *question) []error {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf(q.File+": "+format, args...))
	}
	if q.Decision != "build" && q.Decision != "drop" && q.Decision != "wait" {
		fail("a closed question ends in the decision build, drop or wait, not %q", q.Decision)
	}
	if q.Closed == "" || q.Outcome == "" || q.Reopen == "" {
		fail("a closed question has the fields closed, outcome and reopen")
	}
	var own []*source
	for _, s := range l.sources {
		if slices.Contains(s.Questions, q.ID) {
			own = append(own, s)
		}
	}
	switch q.Because {
	case "answered":
		if len(sourceRef.FindAllString(q.Body, -1)) == 0 {
			fail("an answer needs evidence: name its sources, such as S1")
		}
	case "exhausted":
		if len(own) < exhaustedAfter {
			fail("exhausted needs %d sources in a row that add nothing", exhaustedAfter)
			break
		}
		for _, s := range own[len(own)-exhaustedAfter:] {
			if s.New {
				fail("not exhausted: S%d still added something", s.ID)
			}
		}
	default:
		fail("a question is closed because it is answered or exhausted, not %q", q.Because)
	}
	return errs
}
