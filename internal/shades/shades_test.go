package shades

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestOf(t *testing.T) {
	for color, want := range map[string]string{
		"#3f3cbb": "#f7f9ff #edf1fd #d9e1fc #bac8fa #7d8bf3 #5f66eb #5354e3 #4643cd #3736a2 #25245c #16133f",
		"#FACC15": "#fefadf #fdf3ae #fce260 #f6c300 #cc8400 #ac6400 #9c5600 #864807 #6c380f #472106 #2f1100",
		"#0a7":    "#eefdf6 #d6f9e7 #aaf1d0 #61dfae #00a876 #008660 #007756 #03644a #08503c #023227 #001e16",
		"#0b1f3a": "#f5fafe #eaf2fa #d2e4f4 #a9ceeb #5f98cf #4278b6 #3769a6 #2c598f #254770 #172c48 #061934",
		"#64748b": "#f8fafb #edf1f6 #dbe3eb #becbd8 #8495aa #67778e #5a697f #4b596e #39465b #212c3e #101a2b",
		"#0f0":    "#ebffe7 #caffc3 #6eff66 #13e900 #20ab00 #128900 #0b7900 #036700 #005204 #003403 #001f01",
		"#e60076": "#fff7fb #fdedf5 #fcd8eb #fdb4da #f855a6 #e50075 #cc0061 #af0051 #881243 #590728 #3b0017",
		"#ea4c89": "#fff7fa #fcedf3 #fad9e7 #f8b7d2 #ef629a #d9306c #c3275b #a5224d #802141 #551027 #3b0015",
		"#888":    "#f9f9f9 #f1f1f1 #e2e2e2 #c9c9c9 #939393 #757575 #686868 #585858 #464646 #2b2b2b #191919",
	} {
		got, err := Of(color)
		if err != nil || strings.Join(got[:], " ") != want {
			t.Errorf("%s has %s, %v, want %s", color, strings.Join(got[:], " "), err, want)
		}
	}
	gray, _ := Of("#888")
	for _, color := range []string{"#000", "#ffffff", "#010101", "#fefefe"} {
		if got, err := Of(color); got != gray || err != nil {
			t.Errorf("%s has %s, %v, and not the grays", color, got, err)
		}
	}
	for _, color := range []string{"", "#", "3f3cbb", "#3f3cb", "#3f3cbb80", "#3f3cbg", "#+f3cbb", "#3f_cbb", "red", "#ff", "#ffff"} {
		want := fmt.Sprintf("a color has to be like #3f3cbb, not %q", color)
		if _, err := Of(color); err == nil || err.Error() != want {
			t.Errorf("%q: %v", color, err)
		}
		if _, err := Place(color); err == nil || err.Error() != want {
			t.Errorf("%q has a place, or %v", color, err)
		}
	}
}

func TestPlace(t *testing.T) {
	for color, want := range map[string]int{"#ffffff": 0, "#000": 1000, "#3f3cbb": 746, "#ff0": 65, "#767676": 498, "#fefefe": 9, "#010101": 998} {
		if got, err := Place(color); got != want || err != nil {
			t.Errorf("%s is at %d, %v, want %d", color, got, err, want)
		}
	}
	for _, color := range []string{"#3f3cbb", "#ffff00", "#777777"} {
		shades, _ := Of(color)
		for i, shade := range shades {
			if got, _ := Place(shade); math.Abs(float64(got-Steps[i])) > 3 {
				t.Errorf("%d of %s is at %d", Steps[i], color, got)
			}
		}
	}
}

// TestRule: what the documentation says of numbers that are 400, 500 and 700 apart goes for any two
// colors. SHADES=all tries all 16.7 million that there are, which takes 8 minutes on 4 processors.
// The first time it found blues that random colors had not.
func TestRule(t *testing.T) {
	colors := append(make([]int, 0, 20000), 0x0016bb, 0x020983, 0x001776) // see rgb.darker
	for _, r := range []int{0, 1, 127, 128, 254, 255} {
		for _, g := range []int{0, 1, 127, 128, 254, 255} {
			for _, b := range []int{0, 1, 127, 128, 254, 255} {
				colors = append(colors, r<<16|g<<8|b)
			}
		}
	}
	random := rand.New(rand.NewPCG(1, 2))
	for len(colors) < cap(colors) {
		colors = append(colors, random.IntN(1<<24))
	}
	if os.Getenv("SHADES") == "all" {
		colors = colors[:0]
		for c := range 1 << 24 {
			colors = append(colors, c)
		}
	}
	// The contrast that each number has on white. Of the colors themselves only those with a number count
	type span struct{ low, high float64 }
	shades, places := map[int]span{0: {1, 1}, 1000: {21, 21}}, map[int]span{}
	add := func(spans map[int]span, n int, s span) {
		if old, ok := spans[n]; ok {
			s = span{min(s.low, old.low), max(s.high, old.high)}
		}
		spans[n] = s
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for worker := range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ofShades, ofPlaces := map[int]span{}, map[int]span{}
			for i := worker; i < len(colors); i += runtime.GOMAXPROCS(0) {
				color := fmt.Sprintf("#%06x", colors[i])
				own, err := Of(color)
				place, err2 := Place(color)
				if err != nil || err2 != nil {
					t.Error(err, err2)
					return
				}
				for i, shade := range own {
					on := onWhite(shade)
					add(ofShades, Steps[i], span{on, on})
				}
				on := onWhite(color)
				add(ofPlaces, place, span{on, on})
			}
			mu.Lock()
			defer mu.Unlock()
			for n, s := range ofShades {
				add(shades, n, s)
			}
			for n, s := range ofPlaces {
				add(places, n, s)
			}
		}()
	}
	wg.Wait()
	least := map[int]float64{400: 3, 500: 4.5, 700: 7}
	found := map[int]float64{400: 21, 500: 21, 700: 21}
	check := func(n, m int, a, b span) {
		if n > m {
			n, m, a, b = m, n, b, a
		}
		for apart := range least {
			if m-n >= apart {
				found[apart] = min(found[apart], b.low/a.high)
			}
		}
	}
	for n, a := range shades {
		for m, b := range shades {
			check(n, m, a, b)
		}
		for m, b := range places {
			check(n, m, a, b)
		}
	}
	for apart, want := range least {
		if found[apart] < want {
			t.Errorf("two that are %d apart have a contrast of %.3f, want %v", apart, found[apart], want)
		}
	}
	t.Logf("%d colors: 400 apart have %.3f or more, 500 apart %.3f, 700 apart %.3f", len(colors), found[400], found[500], found[700])
}

// onWhite is the contrast on white by the text of WCAG 2.2, for a color as #3f3cbb.
func onWhite(color string) float64 {
	var c [3]float64
	for i := range c {
		n, _ := strconv.ParseUint(color[1+2*i:3+2*i], 16, 8)
		if c[i] = float64(n) / 255; c[i] <= 0.04045 {
			c[i] /= 12.92
		} else {
			c[i] = math.Pow((c[i]+0.055)/1.055, 2.4)
		}
	}
	return (1 + 0.05) / (0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] + 0.05)
}

// TestPalettes: the table has the colors of Tailwind's own theme.
func TestPalettes(t *testing.T) {
	css, err := os.ReadFile("../../tailwind4/css/theme.css")
	if err != nil {
		t.Fatal(err)
	}
	number := func(s string) float64 {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	var all [][]oklch
	var names []string
	for _, m := range regexp.MustCompile(`--color-([a-z]+)-(\d+): oklch\(([\d.]+)% ([\d.]+) ([\d.]+|none)\);`).FindAllStringSubmatch(string(css), -1) {
		if m[2] == "50" {
			all, names = append(all, nil), append(names, m[1])
		}
		c := oklch{light: math.Round(number(m[3])*10) / 1000, chroma: number(m[4])}
		if m[5] != "none" {
			c.hue = math.Round(number(m[5])*10) / 10
		}
		all[len(all)-1] = append(all[len(all)-1], c)
	}
	if len(all) < 18 || names[17] != "slate" {
		t.Fatalf("Tailwind's colors are %q", names)
	}
	for i, palette := range append(palettes[:], slate) {
		for k, c := range palette {
			if want := all[i][k]; c != want && (i < 17 || c != oklch{want.light, want.chroma, 0}) {
				t.Errorf("%s-%d is %v, want %v", names[i], Steps[k], c, want)
			}
		}
	}
}
