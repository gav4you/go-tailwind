package go4wind_test

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
)

// FuzzSlowTexts looks for texts that keep BuildText busy, or that need more memory
// than there is. It puts them together out of parts of the examples that other tests
// have, repeated side by side and in each other. GitHub does that every night, see
// reference/fuzz/hunt.mjs.
func FuzzSlowTexts(f *testing.F) {
	const tooLong = time.Minute // the slowest that we know takes 4 seconds on a PC
	texts := 5
	if flag.Lookup("test.fuzz").Value.String() != "" {
		texts = 3000 // to begin with
	}
	for i := range texts {
		choices := make([]byte, 100)
		rand.NewChaCha8([32]byte{byte(i), byte(i >> 8)}).Read(choices)
		f.Add(choices)
	}
	f.Fuzz(func(t *testing.T, choices []byte) {
		o := makeSlowText(choices)
		done := make(chan bool)
		go func() {
			defer close(done)
			_, _ = go4wind.BuildText(o) // an error is fine
		}()
		select {
		case <-done:
		case <-time.After(tooLong):
			t.Fatalf("not done after %v: %s", tooLong, describeSlowText(o))
		}
	})
}

func describeSlowText(o go4wind.TextOptions) string {
	return fmt.Sprintf("Minify %t, Optimize %t, Browsers %q, %d bytes of CSS: %.1500s\n…\n%s\n%d bytes of class names: %.500s", o.Minify, o.Optimize, o.Browsers,
		len(o.CSS), o.CSS, o.CSS[max(0, len(o.CSS)-300):], len(o.Content[0]), o.Content[0])
}

// slowParts are the parts of the examples of the tests that compare with Tailwind 4
// and with lightningcss.
var slowParts = sync.OnceValue(func() (parts struct {
	preludes   []string // of rules, before the {
	lines      []string // without a block, such as declarations
	statements []string // whole rules
	classes    []string
}) {
	read := func(path string, data any) {
		f, err := os.Open("../testdata/" + path)
		if err != nil {
			panic(err)
		}
		defer f.Close()
		var r io.Reader = f
		if strings.HasSuffix(path, ".gz") {
			if r, err = gzip.NewReader(f); err != nil {
				panic(err)
			}
		}
		if err := json.NewDecoder(r).Decode(data); err != nil {
			panic(err)
		}
	}
	type cases struct {
		Cases []struct {
			CSS, Error string
			Builds     []struct {
				Candidates []string
				Error      string
			}
		}
	}
	var tailwind, minifier cases
	var upstream [][]string
	read("tailwind4/stylesheets.json.gz", &tailwind)
	read("lightningcss/examples.json.gz", &minifier)
	read("lightningcss/upstream.json", &upstream)
	var examples []string
	for _, c := range slices.Concat(tailwind.Cases, minifier.Cases) {
		if c.Error != "" || len(c.Builds) > 0 && c.Builds[0].Error != "" {
			continue // most texts with such a part would only be an error too
		}
		examples = append(examples, c.CSS)
		for _, b := range c.Builds {
			parts.classes = append(parts.classes, b.Candidates...)
		}
	}
	for _, c := range upstream {
		examples = append(examples, c[0])
	}
	for _, css := range examples {
		tokens := slowToken.FindAllString(css, -1)
		var starts []int // of the rules around
		start := 0
		text := func(end int) string { return strings.TrimSpace(strings.Join(tokens[start:end], "")) }
		for i, token := range tokens {
			switch token {
			case "{":
				parts.preludes = append(parts.preludes, text(i))
				starts = append(starts, start)
				start = i + 1
			case ";", "}":
				parts.lines = append(parts.lines, text(i))
				start = i + 1
				if n := len(starts); token == "}" && n > 0 {
					start = starts[n-1]
					parts.statements = append(parts.statements, text(i+1))
					starts, start = starts[:n-1], i+1
				}
			}
		}
	}
	topLevel := regexp.MustCompile(`^@(utility|theme|custom-variant|import|reference|source|plugin|config)\b`)
	for _, list := range []*[]string{&parts.preludes, &parts.lines, &parts.statements, &parts.classes} {
		slices.Sort(*list)
		*list = slices.DeleteFunc(slices.Compact(*list), func(s string) bool {
			return s == "" || len(s) > 300 || list != &parts.statements && topLevel.MatchString(s)
		})
	}
	return parts
})

var (
	slowToken = regexp.MustCompile(`(?s)"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|/\*.*?\*/|\s+|[@#.]?-*(?:[\w\-]|\\.|[^\x00-\x7f])+%?\(?|.`)
	slowName  = regexp.MustCompile(`^[#.]?-*[a-zA-Z][\w-]*$`)
)

// slowChoices are random bytes. A choice takes one or two, so that a change to one
// of them changes the text only a little.
type slowChoices []byte

// below returns a number from 0 to n-1. After the last byte it is always 0.
func (c *slowChoices) below(n int) int {
	i := 0
	for most := 1; most < n && len(*c) > 0; most *= 256 {
		i = i*256 + int((*c)[0])
		*c = (*c)[1:]
	}
	return i % n
}

func (c *slowChoices) oneOf(n int) bool { return c.below(n) == 1 }

// times returns how often to repeat something of this length, up to a size.
func (c *slowChoices) times(length, size int) int {
	n := []int{1, 2, 3, 12, 16, 20, 40, 100, 900, 5000, 100_000}[c.below(11)]
	return min(n, 1+size/(length+1))
}

func makeSlowText(choices []byte) go4wind.TextOptions {
	c, parts := slowChoices(choices), slowParts()
	o := go4wind.TextOptions{Minify: c.below(2) == 0, Optimize: c.oneOf(2)}
	o.Browsers = [][]string{nil, nil, {"chrome 111"}, {"safari 12"}, {"ie 6"}, {"firefox 60", "safari 14"}}[c.below(6)]
	lines := func(most int) string {
		var b strings.Builder
		for range c.below(most + 1) {
			b.WriteString(c.part(parts.lines) + ";")
		}
		return b.String()
	}

	// Up to three rules in each other, and that again and again
	var before, after string
	for range 1 + c.below(3) {
		before += c.part(parts.preludes) + "{" + lines(2)
		after = lines(1) + "}" + after
	}
	n := c.times(len(before)+len(after), 50_000)
	css := strings.Repeat(before, n) + lines(2) + strings.Repeat(after, n)
	// In a rule that others like it follow
	if c.oneOf(2) {
		prelude := c.part(parts.preludes) + "{"
		more := prelude + lines(1) + "}"
		css = prelude + css + "}" + strings.Repeat(more, c.times(len(more), 50_000))
	}
	// As a utility that is used many times
	if c.oneOf(3) {
		css = "@utility u{" + css + "}" + c.numbered(".a{@apply u}", ".a", "")
	}
	// With definitions that need each other
	if c.oneOf(2) {
		for range 1 + c.below(2) {
			css += c.chain(c.part(parts.statements))
		}
	}
	o.CSS = "@import 'tailwindcss/theme';@tailwind utilities;" + css

	page := "flex u hover:u"
	for range c.below(3) {
		page += " " + c.part(parts.classes)
	}
	o.Content = []string{page}
	return o
}

// part returns one of the list, sometimes with something in it many times.
func (c *slowChoices) part(list []string) string {
	text := list[c.below(len(list))]
	switch c.below(8) {
	case 1:
		return c.long(text)
	case 2:
		return c.nested(text)
	}
	return text
}

// long repeats a part of the text side by side.
func (c *slowChoices) long(text string) string {
	tokens := slowToken.FindAllString(text, -1)
	ends := slowEnds(tokens)
	from := c.below(len(tokens))
	to := from
	for range 1 + c.below(6) {
		if to < len(tokens) && ends[to] > 0 {
			to = ends[to]
		}
	}
	part := strings.Join(tokens[from:to], "") + []string{"", " ", ",", "/", ":"}[c.below(5)]
	return strings.Join(tokens[:from], "") + strings.Repeat(part, c.times(len(part), 50_000)) + strings.Join(tokens[from:], "")
}

// nested puts brackets of the text, with what is before them, into themselves.
func (c *slowChoices) nested(text string) string {
	tokens := slowToken.FindAllString(text, -1)
	ends := slowEnds(tokens)
	var brackets []int
	for i, end := range ends {
		if end > i+2 {
			brackets = append(brackets, i)
		}
	}
	if len(brackets) == 0 {
		return text
	}
	i := brackets[c.below(len(brackets))]
	from, to, at := max(0, i-c.below(4)), ends[i], i+1+c.below(ends[i]-i-2)
	before, after := strings.Join(tokens[from:at], ""), strings.Join(tokens[max(at, ends[at]):to], "")
	n := c.times(len(before)+len(after), 50_000)
	return strings.Join(tokens[:from], "") + strings.Repeat(before, n) + strings.Join(tokens[at:max(at, ends[at])], "") + strings.Repeat(after, n) + strings.Join(tokens[to:], "")
}

// chain repeats a rule with a number for one of the names in it. Another name becomes
// the one of the rule before.
func (c *slowChoices) chain(rule string) string {
	var names []string
	for _, token := range slowToken.FindAllString(rule, -1) {
		if slowName.MatchString(token) {
			names = append(names, token)
		}
	}
	if len(names) == 0 {
		return rule
	}
	return c.numbered(rule, names[c.below(len(names))], names[c.below(len(names))])
}

// numbered repeats a rule with a number after the name, and with the number before
// that in place of the other name.
func (c *slowChoices) numbered(rule, name, other string) string {
	tokens := slowToken.FindAllString(rule, -1)
	var b strings.Builder
	for i := range c.times(len(rule), 50_000) {
		for _, token := range tokens {
			switch {
			case token == name:
				token += strconv.Itoa(i)
			case token == other && i > 0:
				token = name + strconv.Itoa(i-1)
			}
			b.WriteString(token)
		}
	}
	return b.String()
}

// slowEnds returns for each token where the part ends that starts with it: after the
// token itself, or after the brackets that it opens. It is 0 for a token that closes
// some, and for one whose brackets stay open.
func slowEnds(tokens []string) []int {
	ends := make([]int, len(tokens))
	var open []int
	for i, token := range tokens {
		switch token[len(token)-1] {
		case '(', '[', '{':
			open = append(open, i)
		case ')', ']', '}':
			if n := len(open); n > 0 {
				ends[open[n-1]] = i + 1
				open = open[:n-1]
			}
		default:
			ends[i] = i + 1
		}
	}
	return ends
}
