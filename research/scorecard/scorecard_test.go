package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScorecard checks the real data, and that the tables are made from it.
func TestScorecard(t *testing.T) {
	c, err := load(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range c.check() {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	files, err := c.files()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		if got, _ := os.ReadFile(filepath.Join(c.dir, name)); string(got) != want {
			t.Errorf("%s is out of date: go run ./scorecard write", name)
		}
	}
	if len(c.history) == 0 {
		t.Fatal("history.csv is empty: go run ./scorecard record")
	}
	// The newest line of an area is its score of now. Without that a score could
	// change and nobody would see when.
	now := map[string]float64{}
	newest := c.history[len(c.history)-1].date
	for _, r := range c.history {
		if r.date == newest {
			now[r.side+"/"+r.area] = r.score
		}
	}
	for _, s := range c.sides() {
		for _, a := range s.Areas {
			if math.Abs(now[s.Name+"/"+a.Name]-a.Score) > 0.01 {
				t.Errorf("%s, %s: the score is %.2f, and the last one in history.csv is %.2f: go run ./scorecard record", s.Name, a.Name, a.Score, now[s.Name+"/"+a.Name])
			}
		}
	}
}

func TestPull(t *testing.T) {
	for _, test := range []struct {
		scores []float64
		want   float64
	}{
		{[]float64{100, 100}, 100},
		{[]float64{100, 100, 100, 0}, 37.5}, // not 75
		{[]float64{50, 50}, 50},
		{[]float64{0, 0}, 0},
		{nil, 0},
	} {
		if got := pull(test.scores); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("pull(%v) = %v, want %v", test.scores, got, test.want)
		}
	}
}

func TestPercent(t *testing.T) {
	for score, want := range map[float64]string{
		0: "0%", 0.01: "0.1%", 37.5: "37.5%", 50: "50%", 99.98: "99.9%", 100: "100%", 100 * 2316. / 2321: "99.7%",
	} {
		if got := percent(score); got != want {
			t.Errorf("percent(%v) = %s, want %s", score, got, want)
		}
	}
}

func TestWeight(t *testing.T) {
	for _, test := range []struct {
		gap  gap
		want float64
	}{
		{gap{}, 1},
		{gap{Votes: 19}, 1},
		{gap{Votes: 20}, 2},
		{gap{Votes: 50}, 3},
		{gap{Votes: 1, Stars: 1000}, 2},
		{gap{Stars: 5000}, 3},
		{gap{Projects: [2]int{29, 1000}}, 1},
		{gap{Projects: [2]int{30, 1000}}, 2},
		{gap{Projects: [2]int{1, 10}}, 3},
	} {
		if got := test.gap.weight(); got != test.want {
			t.Errorf("weight of %+v is %v, want %v", test.gap, got, test.want)
		}
	}
}

// TestCheck makes one mistake at a time in good data.
func TestCheck(t *testing.T) {
	data := func() *card {
		return &card{
			dir: ".",
			matching: matchingData{Areas: []*matchArea{{ID: "a", Name: "A", Sections: []*matchSection{{
				Name: "S", Counts: "things", Have: 1, Of: 2, Full: "All", Missing: "One", Work: "small", How: "Count", Measured: "2026-12-28",
			}}}}},
			gaps: gapData{Made: "2026-12-28", Areas: []*gapArea{{ID: "g", Name: "G"}}, Gaps: []*gap{{
				Area: "g", Section: "S", Need: "N", Tailwind: "No", Go4wind: "no", How: "H", Work: "small", Checked: "docs", Sources: []string{"issue 1"},
			}}},
		}
	}
	if errs := data().check(); len(errs) > 0 {
		t.Fatal(errs)
	}
	for want, change := range map[string]func(*card, *matchSection, *gap){
		"makes no score":       func(_ *card, s *matchSection, _ *gap) { s.Have = 3 },
		"has work left":        func(_ *card, s *matchSection, _ *gap) { s.Have = 2 },
		"what is missing":      func(_ *card, s *matchSection, _ *gap) { s.Missing = "" },
		"what 100% means":      func(_ *card, s *matchSection, _ *gap) { s.Full = "" },
		"is no date":           func(_ *card, s *matchSection, _ *gap) { s.Measured = "today" },
		"was not measured":     func(_ *card, s *matchSection, _ *gap) { s.NotMeasured = "Later" },
		"what waits":           func(_ *card, s *matchSection, _ *gap) { s.Waiting = &waiting{Have: 1, Pulls: []int{1}} },
		"there is no area":     func(_ *card, _ *matchSection, g *gap) { g.Area = "x" },
		"has no gaps":          func(c *card, _ *matchSection, _ *gap) { c.gaps.Areas = append(c.gaps.Areas, &gapArea{ID: "h"}) },
		"yes, partly or no":    func(_ *card, _ *matchSection, g *gap) { g.Go4wind = "maybe" },
		"is filled":            func(_ *card, _ *matchSection, g *gap) { g.Go4wind = "yes" },
		"small, medium":        func(_ *card, _ *matchSection, g *gap) { g.Work = "" },
		"part is known":        func(_ *card, _ *matchSection, g *gap) { g.Checked = "" },
		"has no source":        func(_ *card, _ *matchSection, g *gap) { g.Sources = nil },
		"there is no question": func(_ *card, _ *matchSection, g *gap) { g.Sources = []string{"Q9999"} },
		"none of the short":    func(_ *card, _ *matchSection, g *gap) { g.Sources = []string{"somewhere"} },
		"is there twice":       func(c *card, _ *matchSection, g *gap) { c.gaps.Gaps = append(c.gaps.Gaps, g) },
		"3 of 2 projects":      func(_ *card, _ *matchSection, g *gap) { g.Projects = [2]int{3, 2} },
		"have to be there":     func(_ *card, _ *matchSection, g *gap) { g.How = "" },
	} {
		c := data()
		change(c, c.matching.Areas[0].Sections[0], c.gaps.Gaps[0])
		var all strings.Builder
		for _, err := range c.check() {
			all.WriteString(err.Error() + "\n")
		}
		if !strings.Contains(all.String(), want) {
			t.Errorf("no error with %q, but:\n%s", want, all.String())
		}
	}
}

// Another tool has no folder to look a source up in, so it gets whole addresses.
func TestExport(t *testing.T) {
	c, err := load(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range c.export().Sides {
		for _, a := range side.Areas {
			for _, s := range a.Sections {
				for _, g := range s.Gaps {
					if g.Weight == 0 || len(g.Links) != len(g.Sources) {
						t.Errorf("%s: weight %v, and %d addresses for %d sources", g.Need, g.Weight, len(g.Links), len(g.Sources))
					}
					for _, l := range g.Links {
						if !strings.HasPrefix(l.URL, "https://") || l.Name == "" {
							t.Errorf("%s: the source %+v", g.Need, l)
						}
					}
				}
			}
		}
	}
}
