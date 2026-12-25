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
// have, repeated side by side and in each other, or it repeats one thing only. GitHub
// does that every night, see reference/fuzz/hunt.mjs.
func FuzzSlowTexts(f *testing.F) {
	texts, tooLong := 5, 10*time.Minute // for the slowest machine
	if flag.Lookup("test.fuzz").Value.String() != "" {
		texts = 3000               // to begin with
		tooLong = 30 * time.Second // the slowest that we know takes 3 seconds on a PC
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
	if c.oneOf(2) {
		css, page := c.oneThing()
		o.CSS, o.Content = "@import 'tailwindcss/theme';@tailwind utilities;"+css, []string{"flex " + page}
		return o
	}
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

// slowPlaces are where one thing is repeated: § stands for it. After "class" it is in a
// class name.
var slowPlaces = strings.Split(strings.TrimSpace(`
§
§{a:b}
a§{b:c}
a{§}
a{§{b:c}}
a{&§{b:c}}
a{§:b}
a{b:§}
a{--a:§}
a:is(§){b:c}
a:not(§){b:c}
a:nth-child(§){b:c}
a[§]{b:c}
@§;
@§{a{b:c}}
@media §{a{b:c}}
@media (§){a{b:c}}
@media (width>§){a{b:c}}
@supports §{a{b:c}}
@supports (a:§){a{b:c}}
@supports selector(§){a{b:c}}
@container §{a{b:c}}
@container style(§){a{b:c}}
@layer §;
@layer §{a{b:c}}
@scope (§) to (b){a{b:c}}
@scope (a) to (§){a{b:c}}
@keyframes §{from{a:b}}
@keyframes a{§{a:b}}
@font-face{font-family:a;src:§}
@font-face{unicode-range:§}
@font-palette-values --a{font-family:a;override-colors:§}
@font-feature-values §{@styleset{a:1}}
@page §{a:b}
@property --a{syntax:"§";inherits:false;initial-value:a}
@property --a{syntax:"*";inherits:false;initial-value:§}
@property --a{syntax:"<color>";inherits:false;initial-value:§}
@counter-style a{symbols:§}
@custom-media --a §;@media (--a){a{b:c}}
@theme{--a:§}
@theme{--§:a}
@theme §{--a:b}
@theme{--color-a:§}.a{color:--alpha(var(--color-a)/50%);background:theme(colors.a/10%)}
@theme{--a:b;@keyframes a{§{b:c}}}
@utility §{a:b}
@utility u{§}
@utility v-*{a:§}
@utility v-*{a:--value(§)}
@custom-variant a (§);
@custom-variant a{§{@slot}}
a{@variant §{b:c}}
a{@apply §}
@source inline("§");
@plugin "@tailwindcss/typography"{§}
@plugin "@tailwindcss/typography"{className:§}
a{b:--alpha(§)}
a{b:--theme(§)}
a{b:--theme(--a,§)}
a{b:--spacing(§)}
a{b:theme(§)}
a{b:theme(§,1)}
a{b:theme(a,§)}
a{b:var(--a,§)}
a{b:url(§)}
a{width:calc(§)}
a{width:min(§)}
a{color:rgb(§)}
a{color:color-mix(in srgb,§)}
a{background-image:linear-gradient(§)}
a{background-image:image-set(§)}
a{transform:matrix(§)}
a{transition-timing-function:linear(§)}
class §
class [§]
class [a:§]
class [&§]:flex
class [@media(§)]:flex
class bg-[§]
class bg-(§)
class bg-red-500/[§]
class text-[§]/[§]
class w-§
class u-§
class §:flex
class flex/§
class data-[§]:flex
class supports-[§]:flex
class has-[§]:flex
class not-[§]:flex
class group-[§]:flex
class group-hover/§:flex
class min-[§]:flex
class @[§]:flex
class v-[§]
class grid-cols-[§]
class shadow-[§]
class mask-[§]
class bg-linear-[§]
class content-[§]
class prose-[§]:flex
`), "\n")

// slowProperties are those with a grammar of their own in the minifier.
var slowProperties = strings.Fields(`
all animation animation-name aspect-ratio background background-image background-position
background-size border border-color border-image border-image-slice border-radius box-shadow
clip-path color color-scheme composes container container-type cursor display filter flex font
font-family font-feature-settings grid grid-area grid-auto-flow grid-template
grid-template-areas grid-template-columns inset line-height list-style margin mask mask-border
mask-image min-width offset overflow padding position-try quotes rotate scale stroke-dasharray
text-decoration text-emphasis text-shadow transform transition transition-property
transition-timing-function translate unicode-range user-select vertical-align
view-transition-name -webkit-box-shadow -webkit-mask-composite width will-change z-index`)

// slowPieces are what CSS and class names consist of. N is a number that counts up.
var slowPieces = strings.Fields(`
a b red none auto initial and or not to from in linear infinity nan é \ \a \31
- -- _ _ _ , , / ( ) [ ] { } & : :: ; * > + ~ | || = ! ? % ^ $ .. " ' /**/ /* */ <!-- -->
1 0 .5 1e3 -1 1px 1% 1s 1x 1fr 1deg #fff #a .a @a --a "a" 'a' u+1 2n+1
N aN .aN --aN a-N N% Npx "aN_bN" (width>N)
(a) [a] {a} (a: (a:b) [a=b] {a:b} {a,b} {1..3} a:b; a{ <a> <length>
:hover ::before :is( :not( :has( :where(&) :nth-child(2n+1) @media @apply @slot;
var( var(--a) var(--a, calc( calc(1px_+_ sin( hypot( url( url(a) rgb(1_2_3) rgb(from_red_r_g_b)
oklch( color-mix(in_srgb, light-dark( linear-gradient( minmax(1px,1fr) repeat(2,1fr)
theme(a) theme( --theme(--a) --alpha(red/50%) --spacing(1) --value(integer) --value(--a-*)
hover: group- flex red-500 inline !important`)

// oneThing repeats one thing in one place as often as it fits, or puts it in itself:
// a part of an example, something in it, or a few pieces.
func (c *slowChoices) oneThing() (css, page string) {
	const size = 200_000
	var place, thing string
	parts := slowParts()
	switch c.below(5) {
	case 0:
		place, thing = "§{a:b}", c.any(parts.preludes)+c.any([]string{",", " ", ">", ""})
	case 1:
		place, thing = "a{§}", c.any(parts.lines)+";"
	case 2:
		place, thing = "§", c.any(parts.statements)
	case 3:
		text := c.any([]string{c.any(parts.preludes) + "{a:b}", "a{" + c.any(parts.lines) + "}", "class " + c.any(parts.classes)})
		tokens := slowToken.FindAllString(text, -1)
		from := c.below(len(tokens))
		to := min(len(tokens), from+1+c.below(4))
		place = strings.Join(tokens[:from], "") + "§" + strings.Join(tokens[from:], "")
		thing = strings.Join(tokens[from:to], "") + c.any([]string{"", " ", ","})
	case 4:
		if place = c.any(slowPlaces); c.oneOf(4) {
			place = "a{" + c.any(slowProperties) + ":§}"
		}
		for range 1 + c.below(4) {
			thing += c.any(slowPieces)
		}
		if !strings.HasPrefix(place, "class ") {
			thing = strings.ReplaceAll(thing, "_", " ")
		}
	}

	var closed []byte
	for _, b := range []byte(thing) {
		switch i := strings.IndexByte("([{)]}", b); {
		case i >= 3 && len(closed) > 0:
			closed = closed[:len(closed)-1]
		case i >= 0 && i < 3:
			closed = append(closed, ")]}"[i])
		}
	}
	slices.Reverse(closed)
	text := ""
	if len(closed) > 0 && !c.oneOf(4) { // in itself
		n := min([]int{12, 25, 200, 900}[c.below(4)], size/(len(thing)+len(closed)))
		text = c.count(thing, n*len(thing))
		if c.oneOf(2) { // with much in the middle
			text += c.count(c.any(slowPieces)+c.any([]string{" ", ","}), size-n*(len(thing)+len(closed)))
		}
		text += "a" + strings.Repeat(string(closed), n)
	} else {
		text = c.count(thing, size)
	}
	css = strings.ReplaceAll(place, "§", text)
	if class, ok := strings.CutPrefix(css, "class "); ok {
		class = strings.ReplaceAll(class, " ", "_")
		if c.oneOf(4) {
			return ".x{@apply " + class + "}", ""
		}
		return "", class
	}
	return css, "u v-1 v-a hover:u"
}

func (c *slowChoices) any(list []string) string { return list[c.below(len(list))] }

// count repeats a text up to a size, with a number that counts up for each N, and
// sometimes one after a name in it.
func (c *slowChoices) count(text string, size int) string {
	if !strings.Contains(text, "N") {
		tokens := slowToken.FindAllString(text, -1)
		if i := slices.IndexFunc(tokens, slowName.MatchString); i >= 0 && c.oneOf(2) {
			tokens[i] += "N"
		}
		text = strings.Join(tokens, "")
	}
	if !strings.Contains(text, "N") {
		return strings.Repeat(text, 1+size/(len(text)+1))
	}
	var b strings.Builder
	for i := 0; b.Len() < size; i++ {
		b.WriteString(strings.ReplaceAll(text, "N", strconv.Itoa(i)))
	}
	return b.String()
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
