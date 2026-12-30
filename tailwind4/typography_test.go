package tailwind4

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/lightningcss"
)

// These tests are about go4wind/typography.css: the styles of Tailwind's typography plugin, as a
// stylesheet for version 4.

const (
	typographyInput = defaultInput + `@import "go4wind/typography.css";`
	pluginInput     = defaultInput + `@plugin "@tailwindcss/typography";`
)

// TestTypography compares what is made of the stylesheet with npm's Tailwind, which can read a copy
// of it.
func TestTypography(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/typography.json.gz", &data)
	for _, r := range data.Cases {
		t.Run(r.Test, r.check)
	}
}

// TestTypographyIsOff: without the import there is no prose, and the import alone changes nothing.
func TestTypographyIsOff(t *testing.T) {
	without, with := compiled(t, defaultInput), compiled(t, typographyInput)
	tailwinds := without.ClassList()
	ours := 0
	for _, class := range with.ClassList() {
		if slices.Contains(tailwinds, class) {
			continue
		}
		if ours++; without.HasClass(class) {
			t.Errorf("Tailwind has %s itself", class)
		}
	}
	if ours < 29 {
		t.Errorf("only %d classes are new", ours)
	}
	for _, variant := range with.Variants() {
		if !slices.Contains(without.Variants(), variant) && without.HasClass(variant+":flex") {
			t.Errorf("Tailwind has %s: itself", variant)
		}
	}
	want, err := without.Build(tailwinds)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := with.Build(tailwinds); err != nil || got != want {
		t.Errorf("the import alone changes something: %v, %s", err, difference(got, want))
	}
}

// TestTypographyAndPlugin: who has the plugin and the import gets to know, because then the plugin's
// styles still count.
func TestTypographyAndPlugin(t *testing.T) {
	const plugin, both = `@plugin "@tailwindcss/typography"`, typographyInput + `@plugin "@tailwindcss/typography"`
	for css, want := range map[string]int{
		both + ";":                    1,
		both + ` { target: legacy; }`: 1,
		defaultInput + plugin + `; @reference "go4wind/typography";`:            1,
		defaultInput + plugin + ";":                                             0,
		typographyInput:                                                         0,
		typographyInput + `@plugin "@tailwindcss/forms";`:                       0,
		typographyInput + `@plugin "@tailwindcss/typography" { className: x; }`: 0,
	} {
		if got := compiled(t, css).Warnings(); len(got) != want {
			t.Errorf("%s: %q", css, got)
		}
	}
}

// TestTypographyLook: in random texts, each property of each element is the same as with the
// plugin, and so are those of ::before, ::after and ::marker.
func TestTypographyLook(t *testing.T) {
	names := strings.Fields("prose")
	for _, name := range compiled(t, pluginInput).ClassList() {
		if strings.HasPrefix(name, "prose-") {
			names = append(names, name, "prose "+name)
		}
	}
	if len(names) != 1+2*28 {
		t.Errorf("the plugin has other classes: %s", names)
	}
	names = append(names, "prose md:prose-lg dark:prose-invert", "prose prose-sm md:prose-xl prose-slate", "prose prose-stone prose-blue dark:prose-invert",
		"prose prose-lg max-w-none text-sm text-red-500 leading-7", "container prose", "container prose max-w-none", "prose prose-invert prose-zinc")
	for i, class := range names {
		t.Run(class, func(t *testing.T) {
			t.Parallel()
			ours, plugins := cascadeOf(t, typographyInput, class), cascadeOf(t, pluginInput, class)
			r := rand.New(rand.NewPCG(1, uint64(i)))
			compared := 0
			for range 10 {
				for e := range randomText(r, class, nil).all() {
					got, want := ours.styles(e), plugins.styles(e)
					for property := range merged(got, want) {
						if compared++; !sameValue(got[property], want[property]) {
							t.Fatalf("%s of %s is %q, and with the plugin %q", property, e, got[property], want[property])
						}
					}
				}
			}
			if compared == 0 {
				t.Error("nothing was compared")
			}
		})
	}
}

// TestTypographyVariants: prose-a: and the like are for the same elements as with the plugin, and
// prose-inline-code: is for code that is in no block.
func TestTypographyVariants(t *testing.T) {
	variants := map[string]string{}
	for _, variant := range compiled(t, typographyInput).Variants() {
		if name, ok := strings.CutPrefix(variant, "prose-"); ok {
			variants[name] = "prose-" + name
		}
	}
	for _, variant := range compiled(t, pluginInput).Variants() {
		if name, ok := strings.CutPrefix(variant, "prose-"); ok && variants[name] == "" {
			t.Errorf("there is no prose-%s:", name)
		}
	}
	if len(variants) != 34 {
		t.Errorf("there are %d variants", len(variants))
	}
	for name := range variants {
		class, plugins := "prose-"+name+":[--x:1]", "prose-"+strings.TrimPrefix(name, "inline-")+":[--x:1]"
		ours, theirs := cascadeOf(t, typographyInput, class), cascadeOf(t, pluginInput, plugins)
		r := rand.New(rand.NewPCG(1, 2))
		found := 0
		for range 30 {
			for e := range randomText(r, class+" "+plugins, nil).all() {
				got, want := ours.styles(e)["--x"], theirs.styles(e)["--x"]
				if name == "inline-code" && e.isIn("pre") {
					want = ""
				}
				if got != want {
					t.Fatalf("%s is for %s: %q, and with the plugin %q", class, e, got, want)
				}
				if got != "" {
					found++
				}
			}
		}
		if found == 0 {
			t.Errorf("%s was for nothing on these pages", class)
		}
	}
}

// TestTypographyClassesWin: a class on an element of the text wins against prose, the sizes and the
// variants on the text. With the plugin the order in the stylesheet decides, so that m-3 does
// nothing on a paragraph, and nothing helps against md:prose-lg.
func TestTypographyClassesWin(t *testing.T) {
	const text = "prose prose-lg md:prose-xl dark:prose-invert prose-p:my-9 prose-headings:text-blue-500 prose-code:before:content-['x']"
	inText := strings.Fields("m-3 my-2 mt-1 p-0 px-7 text-sm/6 text-red-500 font-light no-underline border-0 bg-white list-none max-w-xs before:content-none")
	css := cascadeOf(t, typographyInput, text+" "+strings.Join(inText, " "))
	wants := map[string]map[string]string{}
	for _, class := range inText {
		alone := cascadeOf(t, defaultInput, class).styles(&element{tag: "i", classes: []string{class}})
		if len(alone) == 0 {
			t.Fatalf("%s does nothing", class)
		}
		wants[class] = alone
	}
	r := rand.New(rand.NewPCG(1, 2))
	compared := 0
	for range 100 {
		for e := range randomText(r, text, inText).all() {
			if len(e.classes) != 1 || wants[e.classes[0]] == nil {
				continue
			}
			got := css.styles(e)
			for property, want := range wants[e.classes[0]] {
				if compared++; got[property] != want {
					t.Fatalf("%s of %s is %q, not %q", property, e, got[property], want)
				}
			}
		}
	}
	if compared < 500 {
		t.Errorf("only %d values were compared", compared)
	}
}

// TestTypographyAdditions: what a project adds to the classes counts, whatever it is, and next to
// the other classes too.
func TestTypographyAdditions(t *testing.T) {
	paragraph := &element{tag: "p"}
	for _, tt := range []struct {
		css, class, tag, property, want string
	}{
		// It wins against the class itself and against a size, also where Tailwind would put it before these
		{`@utility prose { :where(& p) { position: relative; margin: 0; } }`, "prose", "p", "margin-top", "0"},
		{`@utility prose { :where(& p) { position: relative; margin: 0; } }`, "prose prose-lg", "p", "margin-top", "0"},
		{`@utility prose { visibility: visible; max-width: 80ch; }`, "prose", "", "max-width", "80ch"},
		{`@utility prose { :where(& code)::before { content: none; } }`, "prose", "code", "::before content", "none"},
		{`@utility prose { max-width: 80ch; }`, "prose container", "", "max-width", "80ch"},
		{`@utility prose { max-width: 80ch; margin-inline: auto; }`, "prose max-w-none", "", "max-width", "none"},
		{`@utility prose-lg { :where(& p) { margin-top: 0; } }`, "prose prose-lg", "p", "margin-top", "0"},
		{`@utility prose-lg { :where(& p) { margin-top: 0; } }`, "prose md:prose-lg", "p", "margin-top", "0"},
		// An element with a class of its own still wins
		{`@utility prose { :where(& p) { margin: 0; } }`, "prose", "p.mt-1", "margin-top", "var(--spacing)"},
		// Colors
		{`@utility prose { --tw-prose-links: red; }`, "prose", "", "--tw-prose-links", "red"},
		{`@utility prose { --tw-prose-links: red; --tw-prose-invert-links: tan; }`, "prose prose-blue", "", "--tw-prose-links", "red"},
		{`@utility prose { --tw-prose-links: red; --tw-prose-invert-links: tan; }`, "prose prose-invert", "", "--tw-prose-links", "tan"},
		{`@utility prose { --tw-prose-links: red; --tw-prose-invert-links: tan; }`, "prose dark:prose-invert", "", "--tw-prose-links", "tan"},
		{`@utility prose { --tw-prose-links: red; --tw-prose-invert-links: tan; max-width: 80ch; }`, "prose prose-invert", "", "--tw-prose-links", "tan"},
		{`@utility prose-brand { --tw-prose-links: red; --tw-prose-invert-links: tan; }`, "prose prose-brand", "", "--tw-prose-links", "red"},
		{`@utility prose-brand { --tw-prose-links: red; --tw-prose-invert-links: tan; }`, "prose prose-slate prose-brand", "", "--tw-prose-links", "red"},
		{`@utility prose-brand { --tw-prose-links: red; --tw-prose-invert-links: tan; }`, "prose prose-brand prose-invert", "", "--tw-prose-links", "tan"},
		{``, "prose prose-invert [--tw-prose-links:red]", "", "--tw-prose-links", "red"},
		{``, "prose prose-invert prose-red", "", "--tw-prose-links", "oklch(63.7% .237 25.331)"}, // red-500, and red-600 with the plugin
		// The theme has the grays and the colors of the links, which the plugin takes from Tailwind's
		{`@theme { --color-gray-900: tan; }`, "prose", "p a", "color", "tan"},
		{`@theme { --color-*: initial; }`, "prose", "p a", "color", "#101828"},
	} {
		css := cascadeOf(t, typographyInput+tt.css, tt.class+" mt-1")
		e := &element{tag: "article", classes: strings.Fields(tt.class)}
		for tag := range strings.FieldsSeq(tt.tag) {
			tag, class, _ := strings.Cut(tag, ".")
			e.add(paragraph.copy()) // so that it isn't the first
			e = e.add(&element{tag: tag, classes: strings.Fields(class)})
			e.parent.add(paragraph.copy())
		}
		got := css.styles(e)[tt.property]
		root := e
		for root.parent != nil {
			root = root.parent
		}
		for strings.HasPrefix(got, "var(--tw-prose-") {
			got = css.styles(root)[strings.TrimSuffix(got[len("var("):], ")")]
		}
		if got != tt.want {
			t.Errorf("%s\n%s: %s of <%s> is %s, not %s", tt.css, tt.class, tt.property, tt.tag, got, tt.want)
		}
	}
}

// TestTypographyOrder: what a project adds to one of the classes comes after the class, also if
// Tailwind would put it in front of nearly all others.
func TestTypographyOrder(t *testing.T) {
	sheet, _ := PackageStylesheet("go4wind/typography.css")
	names := map[string]bool{}
	for _, name := range regexp.MustCompile(`@utility ([\w-]+)`).FindAllStringSubmatch(sheet.Content, -1) {
		names[name[1]] = true
	}
	delete(names, "prose-invert") // which comes after the colors that a project adds
	for name := range names {
		css, err := compiled(t, typographyInput+"@utility "+name+" { visibility: visible; position: relative; }").Build([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		_, css, _ = strings.Cut(css, "@layer utilities {")
		class, after, _ := strings.Cut(css, "visibility: visible;\n    position: relative;")
		if !strings.Contains(class, ";") || !strings.HasPrefix(strings.TrimSpace(after), "}") {
			t.Errorf("what is added to %s comes first:%s", name, css)
		}
	}
	if len(names) != 28 {
		t.Errorf("there are %d classes", len(names))
	}
}

// TestTypographyColors: a color that the theme doesn't have is the one of Tailwind's own theme.
func TestTypographyColors(t *testing.T) {
	sheet, _ := PackageStylesheet("go4wind/typography.css")
	theme := compiled(t, defaultInput)
	colors := regexp.MustCompile(`--theme\(--color-([\w-]+), (#\w+)\)`).FindAllStringSubmatch(sheet.Content, -1)
	if len(colors) < 200 {
		t.Errorf("there are only %d colors", len(colors))
	}
	for _, color := range colors {
		value, _ := theme.ds.theme.get("--color-" + color[1])
		if is, _ := culori.Parse(value); is.Hex() != color[2] {
			t.Errorf("%s is %s in the theme, which is %s, and not %s", color[1], value, is.Hex(), color[2])
		}
	}
}

// TestTypographyDocs: docs/typography.md has all classes, variants and colors of the stylesheet, and
// its examples do what it says.
func TestTypographyDocs(t *testing.T) {
	text, err := os.ReadFile("../docs/typography.md")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ReplaceAll(string(text), "\r\n", "\n")
	blocks := regexp.MustCompile("(?s)```(\\w+)\n(.*?)```")
	onPage := map[string]bool{}
	for _, code := range inCode.FindAllStringSubmatch(blocks.ReplaceAllString(page, ""), -1) {
		for _, name := range newBudget(0).expandBraces(code[1]) {
			onPage[name] = true
		}
	}
	sheet, _ := PackageStylesheet("go4wind/typography.css")
	needed := map[string]bool{"lead": true, "not-prose": true}
	for _, name := range regexp.MustCompile(`@(?:utility|custom-variant) ([\w-]+)`).FindAllStringSubmatch(sheet.Content, -1) {
		needed[name[1]] = true
	}
	for _, color := range regexp.MustCompile(`--tw-prose-invert-([\w-]+):`).FindAllStringSubmatch(sheet.Content, -1) {
		needed["--tw-prose-"+color[1]] = true
	}
	delete(needed, "--tw-prose-links") // which is in an example
	for name := range needed {
		if !onPage[name] {
			t.Errorf("%s is not on the page", name)
		}
	}
	for name := range onPage {
		isExample := name == "prose-brand" || strings.ContainsAny(name, ":.@; ")
		if (strings.HasPrefix(name, "prose") || strings.HasPrefix(name, "--tw-prose")) && !needed[name] && !isExample {
			t.Errorf("the page has %s, which there is not", name)
		}
	}
	if len(needed) < 80 {
		t.Errorf("there are only %d names", len(needed))
	}

	var additions []string
	for _, block := range regexp.MustCompile("(?s)```css\n(.*?)```").FindAllStringSubmatch(page, -1) {
		if strings.HasPrefix(block[1], "@import") {
			if block[1] = strings.ReplaceAll(block[1], "\n", ""); block[1] != typographyInput {
				t.Errorf("the page has %s", block[1])
			}
			continue
		}
		additions = append(additions, block[1])
	}
	if len(additions) != 2 {
		t.Fatalf("%d examples", len(additions))
	}
	css := cascadeOf(t, typographyInput+strings.Join(additions, "")+"@utility prose-brand { --tw-prose-links: red; --tw-prose-invert-links: tan; }", "prose prose-lg prose-invert prose-brand")
	for _, tt := range []struct{ class, tag, property, want string }{
		{"prose", "", "--tw-prose-links", "oklch(54.6% .245 262.881)"},                       // blue-600
		{"prose prose-lg prose-invert", "", "--tw-prose-links", "oklch(70.7% .165 254.624)"}, // blue-400
		{"prose prose-brand", "", "--tw-prose-links", "red"},
		{"prose prose-brand prose-invert", "", "--tw-prose-links", "tan"},
		{"prose", "code", "background-color", "var(--color-gray-100)"},
		{"prose prose-lg", "code", "::before content", "none"},
		{"prose", "code", "::after content", "none"},
		{"prose", "code", "padding-top", ".125rem"},
		{"prose", "pre code", "background-color", "#0000"},
		{"prose", "pre code", "padding-top", "0"},
	} {
		e := &element{tag: "article", classes: strings.Fields(tt.class)}
		root := e
		for tag := range strings.FieldsSeq(tt.tag) {
			e = e.add(&element{tag: tag})
		}
		got := css.styles(e)[tt.property]
		if name, isVariable := strings.CutPrefix(got, "var(--tw-prose-invert"); isVariable {
			got = css.styles(root)["--tw-prose-invert"+strings.TrimSuffix(name, ")")]
		}
		if got != tt.want {
			t.Errorf("%s of <%s> in %s is %s, not %s", tt.property, tt.tag, tt.class, got, tt.want)
		}
	}
}

// element is one of a small document, for tests that ask what a stylesheet makes of it.
type element struct {
	tag     string
	classes []string
	typ     string // the attribute type
	parent  *element
	inner   []*element
	index   int // among those with the same parent
}

func (e *element) add(inner *element) *element {
	inner.parent, inner.index = e, len(e.inner)
	e.inner = append(e.inner, inner)
	return inner
}

func (e *element) copy() *element { c := *e; return &c }

func (e *element) isIn(tag string) bool {
	return e.parent != nil && (e.parent.tag == tag || e.parent.isIn(tag))
}

// all are the element and what is in it.
func (e *element) all() func(yield func(*element) bool) {
	return func(yield func(*element) bool) { e.each(yield) }
}

func (e *element) each(yield func(*element) bool) bool {
	if !yield(e) {
		return false
	}
	for _, i := range e.inner {
		if !i.each(yield) {
			return false
		}
	}
	return true
}

// String is the way to the element, such as body > article.prose > p:1.
func (e *element) String() string {
	s := e.tag
	for _, class := range e.classes {
		s += "." + class
	}
	if e.typ != "" {
		s += "[" + e.typ + "]"
	}
	if e.parent != nil {
		s = fmt.Sprintf("%s > %s:%d/%d", e.parent, s, e.index+1, len(e.parent.inner))
	}
	return s
}

// randomText is a page with a text that has the classes. Some elements in it have one of inText.
func randomText(r *rand.Rand, classes string, inText []string) *element {
	tags := strings.Fields("p p p p a a strong em ol ol ul ul li li li li dl dt dd hr blockquote blockquote h1 h2 h2 h3 h4 h5 h6 img picture video kbd code code pre pre " +
		"table thead tbody tfoot tr tr th td td td figure figcaption div div span section")
	root := &element{tag: "body"}
	var fill func(e *element, depth int)
	fill = func(e *element, depth int) {
		for range r.IntN(5) {
			tag := tags[r.IntN(len(tags))]
			switch { // more of what belongs together than chance would give
			case depth == 0 && r.IntN(3) == 0:
				tag = []string{"ol", "ul"}[r.IntN(2)]
			case e.tag == "li" && r.IntN(2) == 0:
				tag = "p"
			case (e.tag == "h1" || e.tag == "h2" || e.tag == "h3" || e.tag == "h4") && r.IntN(2) == 0:
				tag = []string{"code", "strong"}[r.IntN(2)]
			case (e.tag == "ol" || e.tag == "ul") && r.IntN(4) > 0:
				tag = "li"
			case e.tag == "tr" && r.IntN(4) > 0:
				tag = []string{"td", "th"}[r.IntN(2)]
			case (e.tag == "thead" || e.tag == "tbody" || e.tag == "tfoot") && r.IntN(4) > 0:
				tag = "tr"
			case e.tag == "pre" && r.IntN(4) > 0:
				tag = "code"
			case e.tag == "picture" && r.IntN(4) > 0:
				tag = "img"
			}
			inner := e.add(&element{tag: tag})
			switch {
			case r.IntN(8) == 0:
				inner.classes = []string{"lead"}
			case r.IntN(25) == 0:
				inner.classes = []string{"not-prose"}
			case len(inText) > 0 && r.IntN(3) == 0:
				inner.classes = []string{inText[r.IntN(len(inText))]}
			}
			if tag == "ol" && r.IntN(2) == 0 {
				inner.typ = []string{"A", "a", "I", "i", "1"}[r.IntN(5)]
			}
			if depth < 6 {
				fill(inner, depth+1)
			}
		}
	}
	for range 3 {
		fill(root.add(&element{tag: "article", classes: strings.Fields(classes)}), 0)
	}
	return root
}

// matcher says whether a selector is for an element.
type matcher func(e *element) bool

// cascade are the rules of a stylesheet in the order in which they count. All media queries hold.
type cascade struct {
	rules []cascadeRule
	theme map[string]string
}

type cascadeRule struct {
	matches      matcher
	weight       int    // classes * 1000 + tags
	pseudo       string // such as "::before "
	declarations [][2]string
}

// cascadeOf compiles a stylesheet and builds it with the classes.
func cascadeOf(t *testing.T, css, classes string) cascade {
	t.Helper()
	out, err := compiled(t, css).Build(strings.Fields(classes))
	if err != nil {
		t.Fatal(err)
	}
	if out, err = lightningcss.Optimize(out, false, lightningcss.Browsers{}); err != nil { // without nesting
		t.Fatal(err)
	}
	return cascadeFrom(t, out)
}

func cascadeFrom(t *testing.T, css string) cascade {
	c := cascade{theme: map[string]string{}}
	var walk func(nodes []*node)
	walk = func(nodes []*node) {
		for _, n := range nodes {
			switch {
			case n.kind == atRuleNode && n.name == "@layer" && n.params == "theme":
				for _, d := range n.nodes[0].nodes {
					c.theme[d.property] = d.value
				}
			case n.kind == atRuleNode && (n.name == "@layer" && n.params == "utilities" || n.name == "@media" || n.name == "@supports"):
				walk(n.nodes)
			case n.kind == ruleNode:
				r := cascadeRule{}
				for _, d := range n.nodes {
					r.declarations = append(r.declarations, longhands(d.property, d.value)...)
				}
				for _, selector := range segment(n.selector, ',') {
					selector = strings.TrimSpace(selector)
					element := pseudoElement.ReplaceAllString(selector, "")
					if r.pseudo = ""; element != selector {
						r.pseudo = "::" + strings.Trim(selector[len(element):], ":") + " "
					}
					reader := selectorReader{t: t, text: element}
					r.matches, r.weight = reader.selector()
					c.rules = append(c.rules, r)
				}
			}
		}
	}
	walk(fixes{}.parseCSS(css))
	slices.SortStableFunc(c.rules, func(a, b cascadeRule) int { return a.weight - b.weight })
	return c
}

// styles are the values that the element gets. Those of its pseudo-elements have the name in front.
func (c cascade) styles(e *element) map[string]string {
	out := map[string]string{}
	for _, r := range c.rules {
		if r.matches(e) {
			for _, d := range r.declarations {
				out[r.pseudo+d[0]] = d[1]
			}
		}
	}
	for property, value := range out {
		if strings.Contains(property, "--tw-prose") {
			out[property] = c.resolve(value)
		}
	}
	return out
}

// resolve puts the colors of the theme in place of its variables.
func (c cascade) resolve(value string) string {
	value = themeColor.ReplaceAllStringFunc(value, func(use string) string {
		m := themeColor.FindStringSubmatch(use)
		return cmp.Or(c.theme[m[1]], m[2])
	})
	if plain, ok := lightningcss.PlainColor(value); ok && strings.HasPrefix(value, "color-mix(") {
		return plain
	}
	return value
}

var pseudoElement = regexp.MustCompile(`::?(before|after|marker)$`)

var themeColor = regexp.MustCompile(`var\((--color-[\w-]+)(?:, (#\w+))?\)`)

var (
	allSides  = []string{"top", "right", "bottom", "left"}
	logical   = regexp.MustCompile(`-(inline|block)(-start|-end)?`)
	ofLogical = map[string][]string{"-inline": {"left", "right"}, "-block": {"top", "bottom"}, "-inline-start": {"left"}, "-inline-end": {"right"}, "-block-start": {"top"}, "-block-end": {"bottom"}}
)

// longhands are the declarations that one stands for, for all sides of a box, in a text that goes
// from left to right.
func longhands(property, value string) (all [][2]string) {
	kind, _, _ := strings.Cut(property, "-")
	if kind != "margin" && kind != "padding" && kind != "border" || property == "border-radius" || strings.HasPrefix(value, "var(") {
		return [][2]string{{property, value}}
	}
	sides, values := allSides, segment(value, ' ')
	if m := logical.FindString(property); m != "" {
		sides, property = ofLogical[m], strings.Replace(property, m, "", 1)
	} else {
		for _, side := range allSides {
			if strings.Contains(property, "-"+side) {
				sides, property = []string{side}, strings.Replace(property, "-"+side, "", 1)
			}
		}
	}
	for i, side := range sides {
		for i >= len(values) { // the opposite side has the same, if it isn't said
			i = max(i-2, 0)
		}
		all = append(all, [2]string{strings.Replace(property, kind, kind+"-"+side, 1), values[i]})
	}
	return all
}

// selectorReader makes matchers of selectors, as far as these stylesheets have them.
type selectorReader struct {
	t    *testing.T
	text string
}

func (s *selectorReader) selector() (matcher, int) {
	m, weight := s.compound()
	for s.text != "" {
		before, combinator := m, byte(' ')
		if s.text = strings.TrimLeft(s.text, " "); strings.IndexByte(">+", s.text[0]) >= 0 {
			combinator = s.text[0]
			s.text = strings.TrimLeft(s.text[1:], " ")
		}
		last, w := s.compound()
		weight += w
		m = func(e *element) bool {
			if !last(e) || e.parent == nil {
				return false
			}
			switch combinator {
			case '>':
				return before(e.parent)
			case '+':
				return e.index > 0 && before(e.parent.inner[e.index-1])
			}
			for e = e.parent; e != nil; e = e.parent {
				if before(e) {
					return true
				}
			}
			return false
		}
	}
	return m, weight
}

var onePartOfSelector = regexp.MustCompile(`^(?:(\*)|([a-z][a-z0-9]*)|\.((?:\\.|[\w-])+)|\[(\w+)(~?=)"([^"]*)"( s)?\]|:([a-z-]+))`)

func (s *selectorReader) compound() (matcher, int) {
	var all []matcher
	weight := 0
	for s.text != "" && strings.IndexByte(" >+", s.text[0]) < 0 {
		m := onePartOfSelector.FindStringSubmatch(s.text)
		if m == nil {
			s.t.Fatalf("this test doesn't know the selector %s", s.text)
		}
		s.text = s.text[len(m[0]):]
		tag, class, attribute, isWord, value, exact, pseudo := m[2], strings.ReplaceAll(m[3], `\`, ""), m[4], m[5] == "~=", m[6], m[7] != "", m[8]
		switch {
		case tag != "":
			weight++
			all = append(all, func(e *element) bool { return e.tag == tag })
		case class != "":
			weight += 1000
			all = append(all, func(e *element) bool { return slices.Contains(e.classes, class) })
		case attribute == "class" && isWord:
			weight += 1000
			all = append(all, func(e *element) bool { return slices.Contains(e.classes, value) })
		case attribute == "type" && !isWord: // in HTML, A is a here as well
			weight += 1000
			all = append(all, func(e *element) bool { return e.typ == value || !exact && strings.EqualFold(e.typ, value) })
		case pseudo == "is" || pseudo == "where" || pseudo == "not":
			end := len(s.text)
			for depth, i := 0, 0; i < len(s.text); i++ {
				if s.text[i] == '(' {
					depth++
				} else if s.text[i] == ')' {
					if depth--; depth == 0 {
						end = i
						break
					}
				}
			}
			var list []matcher
			most := 0
			for _, one := range segment(s.text[1:end], ',') {
				reader := selectorReader{t: s.t, text: strings.TrimSpace(one)}
				m, w := reader.selector()
				list, most = append(list, m), max(most, w)
			}
			if s.text = s.text[end+1:]; pseudo != "where" {
				weight += most
			}
			all = append(all, func(e *element) bool {
				return slices.ContainsFunc(list, func(m matcher) bool { return m(e) }) != (pseudo == "not")
			})
		case pseudo == "first-child", pseudo == "last-child", pseudo == "first-of-type", pseudo == "last-of-type":
			weight += 1000
			all = append(all, func(e *element) bool {
				if e.parent == nil {
					return true
				}
				others := e.parent.inner[:e.index]
				if strings.HasPrefix(pseudo, "last") {
					others = e.parent.inner[e.index+1:]
				}
				return len(others) == 0 || strings.HasSuffix(pseudo, "type") && !slices.ContainsFunc(others, func(o *element) bool { return o.tag == e.tag })
			})
		case m[1] == "":
			s.t.Fatalf("this test doesn't know the selector %s", m[0])
		}
	}
	return func(e *element) bool {
		return !slices.ContainsFunc(all, func(m matcher) bool { return !m(e) })
	}, weight
}

func merged(a, b map[string]string) map[string]string {
	all := maps.Clone(a)
	maps.Copy(all, b)
	return all
}

var cssNumber = regexp.MustCompile(`-?\d*\.?\d+(?:e-?\d+)?`)

// sameValue compares two values, whose numbers may be rounded: the plugin has 1.1111111em for 40/36.
func sameValue(a, b string) bool {
	if a == b {
		return true
	}
	x, y := cssNumber.FindAllString(a, -1), cssNumber.FindAllString(b, -1)
	if len(x) != len(y) || cssNumber.ReplaceAllString(a, "0") != cssNumber.ReplaceAllString(b, "0") {
		return false
	}
	for i := range x {
		m, _ := strconv.ParseFloat(x[i], 64)
		n, _ := strconv.ParseFloat(y[i], 64)
		if math.Abs(m-n) > 2e-5 {
			return false
		}
	}
	return true
}
