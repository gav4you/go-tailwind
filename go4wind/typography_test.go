package go4wind

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestTypographyCheck: go4wind check knows what is in go4wind/typography.css as it knows the plugin.
func TestTypographyCheck(t *testing.T) {
	o := writeProject(t, `
-- in.css --
@import "tailwindcss";
@import "go4wind/typography.css";
-- a.html --
<article class="prose lg:prose-xl prose-slate prose-inline-code:underline"><p class="lead"></p><p class="not-prose"></p></article>
<article class="prose prose-3xl prose-heading:mt-1 prose-sm prose-lg"></article>
`)
	want(t, problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{}), `
a.html:2:23: unknown class "prose-3xl"; did you mean "prose-2xl"?
a.html:2:33: unknown variant "prose-heading" in "prose-heading:mt-1"; did you mean "prose-headings:mt-1"?
a.html:2:61: "prose-lg" has no effect next to "prose-sm", which comes later in Tailwind's CSS
`)
}

// TestTypographyInBrowser: in Chrome too, long texts look with go4wind/typography.css as they do
// with Tailwind's plugin, for each property of all elements in random texts. And a class on an
// element or on the text wins there as if it was important. Needs CHROME, as TestInBrowser does.
func TestTypographyInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	build := func(css, classes string) string {
		c, err := tailwind4.Compile(css, tailwind4.Options{LoadStylesheet: tailwind4.LoadFile, LoadModule: tailwind4.LoadModule})
		if err != nil {
			t.Fatal(err, css)
		}
		if css, err = c.Build(strings.Fields(classes)); err != nil {
			t.Fatal(err)
		}
		return css
	}
	const (
		tailwinds = `@import "tailwindcss";`
		own       = tailwinds + `@import "go4wind/typography.css";`
		plugin    = tailwinds + `@plugin "@tailwindcss/typography";`
		important = `@import "tailwindcss" important;`
	)
	const more = "m-3 my-2 mt-1 p-0 px-7 text-sm/6 text-red-500 font-light font-sans no-underline border-4 bg-white list-none max-w-xs block flex relative"
	for _, tt := range []struct {
		text   string // the classes of the text
		inText string // and those of elements in it
		isDark bool
	}{
		{text: "prose"},
		{text: "prose prose-sm"},
		{text: "prose prose-base prose-stone"},
		{text: "prose prose-lg"},
		{text: "prose md:prose-xl dark:prose-invert"},
		{text: "prose md:prose-xl dark:prose-invert", isDark: true},
		{text: "prose prose-2xl prose-slate max-w-none"},
		{text: "prose-lg"},
		{text: "prose prose-blue text-lg container mx-auto"},
		{text: "prose prose-p:my-9 prose-headings:text-blue-500 prose-a:font-bold prose-img:rounded-xl prose-li:marker:text-red-500 prose-code:before:content-none"},
		{text: "prose", inText: more + " space-y-4"},
		{text: "prose prose-xl dark:prose-invert prose-p:my-9 prose-headings:text-blue-500 max-w-none", inText: more},
	} {
		t.Run(tt.text+" "+tt.inText, func(t *testing.T) {
			t.Parallel()
			css, other := build(own, tt.text+" "+tt.inText), build(plugin, tt.text)
			if tt.inText != "" {
				other = css + build(important, tt.inText)
			}
			r := rand.New(rand.NewPCG(1, 2))
			pages := []string{other}
			for range 25 {
				pages = append(pages, `<html xmlns="http://www.w3.org/1999/xhtml"><body>`+longText(r, tt.text, strings.Fields(tt.inText))+longText(r, tt.text, nil)+"</body></html>")
			}
			wrong := 0
			for i, answer := range (question{CSS: css, Width: 800, Look: "texts", Groups: [][]string{pages}, isDark: tt.isDark}).ask(t)[0] {
				if answer != "" {
					if wrong++; wrong == 1 {
						t.Errorf("%s\n%s", answer, pages[i])
					}
				}
			}
			if wrong > 0 {
				t.Errorf("%d of %d texts are different", wrong, len(pages)-1)
			}
		})
	}
}

// longText is a random text with all that the styles are for. Some elements in it have one of
// the classes in inText.
func longText(r *rand.Rand, classes string, inText []string) string {
	pick := func(list string) string {
		all := strings.Fields(list)
		return all[r.IntN(len(all))]
	}
	var fill func(b *strings.Builder, in string, depth int)
	fill = func(b *strings.Builder, in string, depth int) {
		if depth > 6 {
			return
		}
		for range r.IntN(5) + 1/(depth+1) {
			tag := pick("p p p p a strong em kbd code code pre ol ul dl hr blockquote h1 h2 h2 h3 h4 h5 img video picture figure table div span")
			if inner := map[string]string{
				"ol": "li", "ul": "li", "dl": "dt dd", "table": "caption thead tbody tbody tfoot", "thead": "tr", "tbody": "tr", "tfoot": "tr", "tr": "th td td",
				"pre": "code", "picture": "source img", "figure": "img pre figcaption", "li": "p p p ul ol code",
			}[in]; inner != "" && r.IntN(5) > 0 {
				tag = pick(inner)
			}
			class, attributes := "", ""
			switch n := r.IntN(25); {
			case n < 2:
				class = "lead"
			case n == 2:
				class = "not-prose"
			case n < 12 && len(inText) > 0:
				class = inText[r.IntN(len(inText))]
			}
			if tag == "ol" && r.IntN(2) == 0 {
				attributes = ` type="` + pick("A a I i 1") + `"`
			}
			fmt.Fprintf(b, `<%s class="%s"%s>`, tag, class, attributes)
			if !strings.Contains(" hr img source video ", " "+tag+" ") {
				b.WriteString("text")
				fill(b, tag, depth+1)
			}
			fmt.Fprintf(b, "</%s>", tag)
		}
	}
	var b strings.Builder
	b.WriteString(`<article class="` + classes + `">`)
	fill(&b, "article", 0)
	b.WriteString("</article>")
	return b.String()
}
