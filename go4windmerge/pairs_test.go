package go4windmerge_test

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4windmerge"
)

// A difference is a group of pairs that a Merger doesn't treat as npm's
// tailwind-merge does.
type difference struct {
	first, later string // expressions for the names
	pairs        int
	why          string
}

// TestPairs compares with npm's tailwind-merge what is left of two classes, for
// all pairs of more than a thousand classes of all kinds. The files with its results
// are made by reference/make-merge-fixtures.cjs.
func TestPairs(t *testing.T) {
	for _, tt := range []struct {
		name, input string
		stays, goes []difference // where the first class stays only here, and only there
	}{
		{"tailwind3", tailwind3, stays3, goes3},
		{"tailwind4", tailwind4, stays4, goes4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var npm struct {
				Version           string
				Classes, Replaced []string
			}
			readJSON(t, "../testdata/merge/"+tt.name+".json.gz", &npm)
			css := stylesheet(t, tt.input, npm.Classes...)
			m, small := go4windmerge.New(css), go4windmerge.New(minified(t, css))
			counts := map[*difference]int{}
			unknown := 0
			for i, first := range npm.Classes {
				for j, later := range npm.Classes {
					if i == j {
						continue
					}
					left := m.Merge(first, later)
					goes := left == later
					if !goes && left != first+" "+later {
						t.Fatalf("%s %s became %s", first, later, left)
					}
					if got := small.Merge(first, later); got != left {
						t.Errorf("%s %s became %s, but %s with the minified stylesheet", first, later, left, got)
					}
					for k := 0; goes && k < 4; k++ { // some of the other classes don't change that
						other := npm.Classes[(7*i+13*j+101*k)%len(npm.Classes)]
						for _, list := range []string{later + " " + other, other + " " + later} {
							if left := m.Merge(first, list); other != first && strings.HasPrefix(left, first+" ") {
								t.Errorf("%s %s became %s", first, list, left)
							}
						}
					}
					if goes == (npm.Replaced[i][j] == '1') {
						continue
					}
					known := tt.stays
					if goes {
						known = tt.goes
					}
					if d := find(known, first, later); d != nil {
						counts[d]++
					} else if unknown++; unknown <= 20 {
						t.Errorf("%s %s became %s, unlike with tailwind-merge %s", first, later, left, npm.Version)
					}
				}
			}
			if unknown > 20 {
				t.Errorf("and so on, in all %d pairs", unknown)
			}
			for _, list := range [][]difference{tt.stays, tt.goes} {
				for i := range list {
					if d := &list[i]; counts[d] != d.pairs {
						t.Errorf("%d pairs differ, not %d, for %s %s: %s", counts[d], d.pairs, d.first, d.later, d.why)
					}
				}
			}
		})
	}
}

// find returns the first group that a pair is in.
func find(all []difference, first, later string) *difference {
	for i := range all {
		if d := &all[i]; whole(d.first).MatchString(first) && whole(d.later).MatchString(later) {
			return d
		}
	}
	return nil
}

var expressions = map[string]*regexp.Regexp{}

func whole(expression string) *regexp.Regexp {
	e := expressions[expression]
	if e == nil {
		e = regexp.MustCompile("^-?(?:" + expression + ")$")
		expressions[expression] = e
	}
	return e
}

func readJSON(t *testing.T, path string, data any) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(data); err != nil {
		t.Fatal(err)
	}
}

var stays3 = []difference{
	{`leading-.*`, `text-.*`, 16, "a size such as text-[13px] has no line height"},
	{`break-.*`, `break-.*`, 7, "one is for word-break, the other for overflow-wrap"},
	{`truncate`, `text-.*`, 2, "truncate also sets overflow and white-space"},
	{`decoration-.*`, `decoration-.*`, 12, "one is for the color of a line, the other for the ends of a box"},
	{`sr-only`, `not-sr-only`, 1, "sr-only takes the border away, too"},
}

var goes3 = []difference{
	{`\[.*`, `.*`, 58, "npm's doesn't compare [padding:2px] with other classes"},
	{`.*`, `\[.*`, 55, "the same, the other way round"},
	{`.*`, `sr-only`, 96, "sr-only sets all of that"},
	{`(overflow|whitespace|text)-.*`, `truncate`, 22, "truncate sets it, too"},
	{`overflow-.*`, `line-clamp-.*`, 40, "line-clamp-3 sets it, too"},
	{`(text|overflow)-(clip|ellipsis)`, `(text|overflow)-(clip|ellipsis)`, 4, "overflow-ellipsis is the old name of text-ellipsis"},
	{`(flex-)?(grow|shrink).*`, `(flex|grow|shrink).*`, 48, "flex-grow is the old name of grow"},
	{`(box-)?decoration-.*`, `(box-)?decoration-.*`, 8, "decoration-clone is the old name of box-decoration-clone"},
	{`transform.*`, `(translate|scale|rotate|skew|transform)-.*`, 83, "each of them does what transform does"},
	{`(translate|scale|rotate|skew|transform)-.*`, `transform(-.*)?`, 27, "transform-none takes all of it away"},
	{`scale-.*`, `scale-.*`, 15, "scale-50 sets both, scale-x and scale-y"},
	{`(items|justify|content|self)-.*`, `place-.*`, 236, "place-items-start sets items and justify-items"},
	{`(ms|me|ps|pe|start|end|scroll-ms|scroll-me|scroll-ps|scroll-pe)-.*`, `(mx|px|inset-x|scroll-mx|scroll-px)-.*`, 134, "px-4 sets both sides, whatever the direction of the text"},
	{`border-[se](-.*)?`, `border-x(-.*)?`, 32, "so does border-x"},
	{`border-[xy](-.*)?`, `border(-.*)?`, 44, "border is for all sides"},
	{`rounded-(ss|se|es|ee)(-.*)?`, `rounded-[tb](-.*)?`, 64, "rounded-t is for both upper corners"},
	{`backdrop-.*`, `backdrop-.*`, 59, "backdrop-filter-none takes all of it away"},
	{`(filter|blur|brightness|contrast|drop-shadow|grayscale|hue-rotate|invert|saturate|sepia).*`, `(filter|blur|brightness|contrast|drop-shadow|grayscale|hue-rotate|invert|saturate|sepia).*`, 71, "filter-none takes all of it away"},
	{`outline-.*`, `outline-none`, 8, "outline-none sets it, too"},
	{`contain-.*`, `contain-.*`, 38, "npm's doesn't compare these"},
	{`columns-.*`, `columns-.*`, 12, "nor these"},
	{`max-h-.*`, `max-h-.*`, 4, "nor max-h-none"},
	{`row-.*`, `row-.*`, 6, "nor row-span-full"},
}

var stays4 = []difference{
	{`leading-.*`, `text-.*`, 36, "the line height of leading-6 is there for all sizes"},
	{`font-.*`, `font-.*`, 22, "npm's takes font-[Inter] for a weight"},
	{`break-.*`, `break-.*`, 7, "one is for word-break, the other for overflow-wrap"},
	{`outline-hidden`, `outline-.*`, 5, "outline-hidden is also for forced colors"},
	{`(ease|duration)-.*`, `(ease|duration)-initial`, 7, "that only takes the variable away"},
	{`sr-only`, `not-sr-only`, 1, "sr-only takes the border away, too"},
	{`justify-baseline`, `(justify|place-content)-.*`, 20, "Tailwind has no such class any more"},
	{`justify-.*`, `justify-baseline`, 10, "the same, the other way round"},
}

var goes4 = []difference{
	{`\[.*`, `.*`, 65, "npm's doesn't compare [padding:2px] with other classes"},
	{`.*`, `\[.*`, 68, "the same, the other way round"},
	{`mask-.*`, `mask-.*`, 962, "npm's only compares masks of the same kind"},
	{`font-.*`, `font-.*`, 8, "npm's takes font-[Inter] for a weight"},
	{`overflow-.*`, `line-clamp-.*`, 40, "line-clamp-3 sets it, too"},
	{`(break|wrap)-.*`, `(break|wrap)-.*`, 9, "both are for overflow-wrap"},
	{`(transform|skew|rotate)(-.*)?`, `(transform|skew|rotate)-.*`, 105, "all of them set transform"},
	{`scale-.*`, `scale-.*`, 49, "scale-50 sets both, scale-x and scale-y"},
	{`translate-3d`, `translate-z-.*`, 5, "translate-z-4 does what translate-3d does"},
	{`rounded-(ss|se|es|ee)(-.*)?`, `rounded-[tb](-.*)?`, 36, "rounded-t is for both upper corners"},
	{`backdrop-.*`, `backdrop-.*`, 28, "backdrop-filter-[blur(3px)] takes all others away"},
	{`(filter|blur|brightness|contrast|drop-shadow|grayscale|hue-rotate|invert|saturate|sepia).*`, `(filter|blur|brightness|contrast|drop-shadow|grayscale|hue-rotate|invert|saturate|sepia).*`, 36, "and so does filter-[blur(3px)]"},
}
