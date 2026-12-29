package tailwind

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestPlainSelectors expects the shorter ways for plain selectors to give what the parser
// of selectors does.
func TestPlainSelectors(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	parts := strings.Split(". . . # : :: - _ a b7 btn 50% 5.5% hover ::before :not(.a) :is(.a,#b) & & [a=b] [x~='&'] * | > + ~ , \\ \\: \\31 / /**/ é ( )", " ")
	parts = append(parts, " ", " ", "\t", "\n")
	usual := func(s string) bool { return selectorMistake(s) == "" && parseValidSelector(s).sels[0].String() == s }
	random := func() string {
		s := ""
		for range 1 + r.IntN(6) {
			s += parts[r.IntN(len(parts))]
		}
		return s
	}
	merged, classes, lists := 0, 0, 0
	for range 200_000 {
		parent, child := jsTrim(random()), jsTrim(random())
		if got, ok := mergePlain(parent, child); ok {
			merged++
			if mistake := selectorMistake(child); mistake != "" {
				t.Fatalf("mergePlain(%q, %q) should fail: %s", parent, child, mistake)
			}
			if want := mergeParsed(parseValidSelector(parent).sels[0], child); got != want && usual(parent) {
				t.Fatalf("mergePlain(%q, %q)\ngot  %q\nwant %q", parent, child, got, want)
			}
		}
		if plainClass(parent) {
			classes++
			if got := getClassesIgnoringNot(parent); !slices.Equal(got, []string{parent[1:]}) {
				t.Fatalf("%q has the classes %q", parent, got)
			}
		}
		// Without a comma it takes the shorter way
		if s := random(); strings.IndexByte(s, ',') < 0 && len(listComma(s+",b")) == 2 {
			lists++
			if got, want := listComma(s), listComma(s + ",b")[:1]; !slices.Equal(got, want) {
				t.Fatalf("listComma(%q)\ngot  %q\nwant %q", s, got, want)
			}
		}
	}
	if min(merged, classes, lists) < 300 {
		t.Errorf("only %d, %d and %d of them are plain", merged, classes, lists)
	}
}

// TestShorterWays compares functions with the regular expressions that they stand for.
func TestShorterWays(t *testing.T) {
	short := regexp.MustCompile(`(?i)^#([a-f\d])([a-f\d])([a-f\d])([a-f\d])?$`)
	long := regexp.MustCompile(`(?i)^#([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})([a-f\d]{2})?$`)
	r := rand.New(rand.NewPCG(7, 8))
	random := func(parts string, most int) string {
		s := ""
		for range r.IntN(most + 1) {
			all := []rune(parts)
			s += string(all[r.IntN(len(all))])
		}
		return s
	}
	hex := 0
	for range 100_000 {
		color := strings.Repeat("#", min(1, r.IntN(20))) + random("0123456789abcdefABCDEF0123456789abcdefABCDEFgG#é ", 9)
		m := short.FindStringSubmatch(color)
		for i := range m {
			m[i] += m[i]
		}
		if m == nil {
			m = long.FindStringSubmatch(color)
		}
		var want []int
		for _, digits := range m[min(1, len(m)):] {
			if digits != "" {
				n, _ := strconv.ParseInt(digits, 16, 64)
				want = append(want, int(n))
			}
		}
		if got := hexParts(color); !slices.Equal(got, want) {
			t.Fatalf("hexParts(%q) = %v, want %v", color, got, want)
		}
		if want != nil {
			hex++
		}
		s := random("aab  \t\n\v\f\r\u00a0\u2028\u0085", 6)
		if got, want := normWS(s), wsRunRe.ReplaceAllString(s, " "); got != want {
			t.Fatalf("normWS(%q) = %q, want %q", s, got, want)
		}
		s = random("---wwebkit1_é ", 9)
		if got, want := vendorUnprefixed(s), regexp.MustCompile(`^-\w+-`).ReplaceAllString(s, ""); got != want {
			t.Fatalf("vendorUnprefixed(%q) = %q, want %q", s, got, want)
		}
	}
	if hex < 5_000 {
		t.Errorf("only %d colours", hex)
	}
}
