package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The two sides are never put together: one that is far ahead would hide what
// the other lacks.
const (
	matching = "Matching Tailwind"
	beating  = "Beating Tailwind"
)

// matching.json
type matchingData struct {
	Areas   []*matchArea `json:"areas"`
	LeftOut []leftOut    `json:"left_out"`
}

type matchArea struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	About    string          `json:"about"`
	Sections []*matchSection `json:"sections"`
}

// A matchSection counts one thing. Its score is how much of Of is there.
type matchSection struct {
	Name    string    `json:"name"`
	Counts  string    `json:"counts"`            // what is counted
	Have    float64   `json:"have,omitempty"`    // with List it is worked out
	Of      float64   `json:"of,omitempty"`      //
	List    []ability `json:"list,omitempty"`    // what is counted, one by one
	Full    string    `json:"full,omitempty"`    // what 100% means
	Missing string    `json:"missing,omitempty"` // what is missing
	Work    string    `json:"work,omitempty"`    // for what is missing: small, medium or large
	// Why there is no number. Such a section has no score and counts for nothing.
	NotMeasured string   `json:"not_measured,omitempty"`
	How         string   `json:"how"` // how to count it again
	Measured    string   `json:"measured,omitempty"`
	Waiting     *waiting `json:"waiting,omitempty"`
}

type ability struct {
	Name string `json:"name"`
	Has  string `json:"has"` // yes, partly or no
}

// waiting is what is built and not merged yet. It counts only when it is merged.
type waiting struct {
	Have  float64 `json:"have"`
	Pulls []int   `json:"pulls"`
}

// gaps.json
type gapData struct {
	Made    string     `json:"made"` // when the list was made
	Areas   []*gapArea `json:"areas"`
	Gaps    []*gap     `json:"gaps"`
	LeftOut []leftOut  `json:"left_out"`
}

type gapArea struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
}

// A gap is something that people need and Tailwind doesn't give them.
type gap struct {
	Area     string `json:"area"`
	Section  string `json:"section"`
	Need     string `json:"need"`
	Tailwind string `json:"tailwind"`       // what it does today
	Go4wind  string `json:"go4wind"`        // yes, partly or no
	How      string `json:"how"`            // what go4wind does, or what a solution would be
	Work     string `json:"work,omitempty"` // for what is missing: small, medium or large
	// A solution would change the CSS that go4wind shares with Tailwind, so it has
	// to be something that people switch on.
	Switch  bool     `json:"switch,omitempty"`
	Sources []string `json:"sources"`
	// How many people or projects it is about, where somebody counted.
	Votes    int    `json:"votes,omitempty"`   // for a report or a wish, the highest number of one
	Projects [2]int `json:"projects,omitzero"` // how many of how many public projects
	Stars    int    `json:"stars,omitempty"`   // of a tool that people use because of the gap
	Checked  string `json:"checked"`           // how go4wind's part is known, see kindsOfProof
	Waiting  int    `json:"waiting,omitempty"` // the pull request that fills it

	// Worked out, for go run ./scorecard json only.
	Weight float64 `json:"weight,omitempty"`
	Links  []link  `json:"links,omitempty"`
}

// A link is a source with its address.
type link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type leftOut struct {
	What string `json:"what"`
	Why  string `json:"why"`
}

var (
	answers = map[string]float64{"yes": 1, "partly": 0.5, "no": 0}
	works   = []string{"small", "medium", "large"}

	kindsOfProof = map[string]string{
		"tried":    "both tools were run",
		"test":     "a test of go4wind keeps it",
		"research": "an answer in the research log measured it",
		"docs":     "the documentation or the code says so",
	}
)

// weight says how much a gap counts, by the largest of its numbers: 3 when it is
// about many, 1 when it is about few or nobody has counted.
func (g *gap) weight() float64 {
	w := 1.0
	at := func(n, two, three float64) {
		switch {
		case n >= three:
			w = max(w, 3)
		case n >= two:
			w = max(w, 2)
		}
	}
	at(float64(g.Votes), 20, 50)
	at(float64(g.Stars), 1000, 5000)
	if g.Projects[1] > 0 {
		at(float64(g.Projects[0])/float64(g.Projects[1]), 0.03, 0.10)
	}
	return w
}

type card struct {
	dir      string
	matching matchingData
	gaps     gapData
	history  []record
}

// A record is one line of history.csv.
type record struct {
	date, side, area string // without an area it is the whole side
	score            float64
}

func load(dir string) (*card, error) {
	c := &card{dir: dir}
	for name, to := range map[string]any{"matching.json": &c.matching, "gaps.json": &c.gaps} {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		in := json.NewDecoder(f)
		in.DisallowUnknownFields()
		err = in.Decode(to)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	for _, a := range c.matching.Areas {
		for _, s := range a.Sections {
			if s.List == nil {
				continue
			}
			s.Have, s.Of = 0, float64(len(s.List))
			for _, x := range s.List {
				s.Have += answers[x.Has]
			}
		}
	}

	f, err := os.Open(filepath.Join(dir, "history.csv"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("history.csv: %w", err)
	}
	for _, row := range rows[min(1, len(rows)):] {
		score, err := strconv.ParseFloat(row[3], 64)
		if err != nil {
			return nil, fmt.Errorf("history.csv: %w", err)
		}
		c.history = append(c.history, record{row[0], row[1], row[2], score})
	}
	return c, nil
}

// A side, an area and a section with their scores, from 0 to 100. Soon is the
// score when all that waits in pull requests is merged.
type (
	sideScore struct {
		Name  string       `json:"name"`
		Score float64      `json:"score"`
		Soon  float64      `json:"soon"`
		Areas []*areaScore `json:"areas"`
	}
	areaScore struct {
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		About    string          `json:"about"`
		Score    float64         `json:"score"`
		Soon     float64         `json:"soon"`
		Weakest  *sectionScore   `json:"-"`
		Sections []*sectionScore `json:"sections"`
	}
	sectionScore struct {
		Name  string        `json:"name"`
		Score float64       `json:"score"`
		Soon  float64       `json:"soon"`
		Match *matchSection `json:"match,omitempty"`
		Gaps  []*gap        `json:"gaps,omitempty"`
	}
)

func (c *card) sides() []*sideScore {
	m := &sideScore{Name: matching}
	for _, a := range c.matching.Areas {
		area := &areaScore{ID: a.ID, Name: a.Name, About: a.About}
		for _, s := range a.Sections {
			sec := &sectionScore{Name: s.Name, Match: s}
			if s.Of > 0 {
				sec.Score = 100 * s.Have / s.Of
				sec.Soon = sec.Score
				if s.Waiting != nil {
					sec.Soon = 100 * s.Waiting.Have / s.Of
				}
			}
			area.Sections = append(area.Sections, sec)
		}
		area.sum()
		m.Areas = append(m.Areas, area)
	}

	b := &sideScore{Name: beating}
	for _, a := range c.gaps.Areas {
		area := &areaScore{ID: a.ID, Name: a.Name, About: a.About}
		for _, g := range c.gaps.Gaps {
			if g.Area != a.ID {
				continue
			}
			i := slices.IndexFunc(area.Sections, func(s *sectionScore) bool { return s.Name == g.Section })
			if i < 0 {
				i = len(area.Sections)
				area.Sections = append(area.Sections, &sectionScore{Name: g.Section})
			}
			area.Sections[i].Gaps = append(area.Sections[i].Gaps, g)
		}
		for _, s := range area.Sections {
			var all, now, soon float64
			for _, g := range s.Gaps {
				w := g.weight()
				all += w
				now += w * answers[g.Go4wind]
				if g.Waiting > 0 {
					soon += w
				} else {
					soon += w * answers[g.Go4wind]
				}
			}
			s.Score, s.Soon = 100*now/all, 100*soon/all
		}
		area.sum()
		b.Areas = append(b.Areas, area)
	}

	sides := []*sideScore{m, b}
	for _, s := range sides {
		for _, a := range s.Areas {
			s.Score += a.Score / float64(len(s.Areas))
			s.Soon += a.Soon / float64(len(s.Areas))
		}
	}
	return sides
}

// sum puts the score of an area halfway between the average of its sections and
// the weakest of them, so that many small things that are done can't hide a
// large one that is missing.
func (a *areaScore) sum() {
	var now, soon []float64
	for _, s := range a.Sections {
		if s.Match != nil && s.Match.NotMeasured != "" {
			continue
		}
		now, soon = append(now, s.Score), append(soon, s.Soon)
		if a.Weakest == nil || s.Score < a.Weakest.Score {
			a.Weakest = s
		}
	}
	a.Score, a.Soon = pull(now), pull(soon)
}

func pull(scores []float64) float64 {
	if len(scores) == 0 {
		return 0
	}
	sum := 0.0
	for _, s := range scores {
		sum += s
	}
	return (sum/float64(len(scores)) + slices.Min(scores)) / 2
}

// percent rounds down, so that 100% always means all of it.
func percent(score float64) string {
	tenths := math.Floor(score*10 + 1e-6)
	if tenths == 0 && score > 0 {
		tenths = 1
	}
	if s := strconv.FormatFloat(tenths/10, 'f', 1, 64); !strings.HasSuffix(s, ".0") {
		return s + "%"
	}
	return strconv.FormatFloat(tenths/10, 'f', 0, 64) + "%"
}

// check says what breaks the rules of README.md.
func (c *card) check() []error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	date := func(where, s string) {
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			fail("%s: %q is no date such as 2026-12-28", where, s)
		}
	}

	names := map[string]bool{}
	for _, a := range c.matching.Areas {
		for _, s := range a.Sections {
			where := "matching.json: " + a.Name + ", " + s.Name
			if names[where] {
				fail("%s is there twice", where)
			}
			names[where] = true
			if s.Counts == "" || s.How == "" {
				fail("%s: say what is counted, and how to count it again", where)
			}
			if s.NotMeasured != "" {
				if s.Of > 0 {
					fail("%s has a number and says that it was not measured", where)
				}
				continue
			}
			if s.Of <= 0 || s.Have < 0 || s.Have > s.Of {
				fail("%s: %v of %v makes no score", where, s.Have, s.Of)
			}
			if s.Full == "" {
				fail("%s: say what 100%% means", where)
			}
			date(where, s.Measured)
			if full := s.Have == s.Of; full && s.Work != "" {
				fail("%s is complete and has work left", where)
			} else if !full && (s.Missing == "" || !slices.Contains(works, s.Work)) {
				fail("%s: say what is missing, and whether the work is small, medium or large", where)
			}
			for _, x := range s.List {
				if _, ok := answers[x.Has]; !ok {
					fail("%s, %s: %q is not yes, partly or no", where, x.Name, x.Has)
				}
			}
			if s.Waiting != nil && (s.Waiting.Have <= s.Have || s.Waiting.Have > s.Of || len(s.Waiting.Pulls) == 0) {
				fail("%s: what waits has to be more than what is there, with its pull requests", where)
			}
		}
	}

	date("gaps.json", c.gaps.Made)
	for _, a := range c.gaps.Areas {
		if !slices.ContainsFunc(c.gaps.Gaps, func(g *gap) bool { return g.Area == a.ID }) {
			fail("gaps.json: the area %s has no gaps", a.ID)
		}
	}
	for _, g := range c.gaps.Gaps {
		where := "gaps.json: " + g.Need
		if names[where] {
			fail("%s is there twice", where)
		}
		names[where] = true
		if !slices.ContainsFunc(c.gaps.Areas, func(a *gapArea) bool { return a.ID == g.Area }) {
			fail("%s: there is no area %q", where, g.Area)
		}
		if g.Section == "" || g.Need == "" || g.Tailwind == "" || g.How == "" {
			fail("%s: section, need, tailwind and how have to be there", where)
		}
		if _, ok := answers[g.Go4wind]; !ok {
			fail("%s: go4wind is yes, partly or no, not %q", where, g.Go4wind)
		}
		if g.Go4wind == "yes" && (g.Work != "" || g.Switch || g.Waiting != 0) {
			fail("%s is filled, so work, switch and waiting have to go", where)
		}
		if g.Go4wind != "yes" && !slices.Contains(works, g.Work) {
			fail("%s: the work is small, medium or large, not %q", where, g.Work)
		}
		if kindsOfProof[g.Checked] == "" {
			fail("%s: say how go4wind's part is known, not %q", where, g.Checked)
		}
		if g.Weight != 0 || g.Links != nil {
			fail("%s: weight and links are worked out, so they have to go", where)
		}
		if g.Projects[0] > g.Projects[1] {
			fail("%s: %d of %d projects", where, g.Projects[0], g.Projects[1])
		}
		if len(g.Sources) == 0 {
			fail("%s has no source", where)
		}
		for _, s := range g.Sources {
			if _, err := c.source(s); err != nil {
				fail("%s: %w", where, err)
			}
		}
	}
	return errs
}

// record adds the scores to history.csv. A second time on the same day takes the
// place of the first.
func (c *card) record(today string) error {
	c.history = slices.DeleteFunc(c.history, func(r record) bool { return r.date == today })
	for _, s := range c.sides() {
		c.history = append(c.history, record{today, s.Name, "", s.Score})
		for _, a := range s.Areas {
			c.history = append(c.history, record{today, s.Name, a.Name, a.Score})
		}
	}
	f, err := os.Create(filepath.Join(c.dir, "history.csv"))
	if err != nil {
		return err
	}
	out := csv.NewWriter(f)
	out.Write([]string{"date", "side", "area", "score"})
	for _, r := range c.history {
		out.Write([]string{r.date, r.side, r.area, strconv.FormatFloat(r.score, 'f', 2, 64)})
	}
	out.Flush()
	return errors.Join(out.Error(), f.Close())
}

// before is the score of an area on the last day before the newest one in
// history.csv, or false if there is none.
func (c *card) before(side, area string) (record, bool) {
	if len(c.history) == 0 {
		return record{}, false
	}
	newest := c.history[len(c.history)-1].date
	for _, r := range slices.Backward(c.history) {
		if r.date != newest && r.side == side && r.area == area {
			return r, true
		}
	}
	return record{}, false
}

type exported struct {
	Made    string           `json:"made"`
	Sides   []*sideScore     `json:"sides"`
	LeftOut [2][]leftOut     `json:"left_out"`
	History []exportedRecord `json:"history"`
}

type exportedRecord struct {
	Date  string  `json:"date"`
	Side  string  `json:"side"`
	Area  string  `json:"area"`
	Score float64 `json:"score"`
}

// export gives everything with its scores, and an address for each source.
func (c *card) export() exported {
	e := exported{Made: c.gaps.Made, Sides: c.sides(), LeftOut: [2][]leftOut{c.matching.LeftOut, c.gaps.LeftOut}}
	for _, g := range c.gaps.Gaps {
		g.Weight, g.Links = g.weight(), nil
		for _, s := range g.Sources {
			l, _ := c.source(s)
			if file, ok := strings.CutPrefix(l.URL, "../"); ok {
				l.URL = "https://github.com/gav4you/go-tailwind/blob/main/research/" + file
			}
			g.Links = append(g.Links, l)
		}
	}
	for _, r := range c.history {
		e.History = append(e.History, exportedRecord{r.date, r.side, r.area, r.score})
	}
	return e
}
