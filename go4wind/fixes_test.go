package go4wind

import (
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestFixes: the import for the corrections of Tailwind's mistakes works in files, in texts and
// in all plugins for Node builds. There is no file for it. What it corrects is tested in
// package tailwind4.
func TestFixes(t *testing.T) {
	t.Parallel()
	const css = "@import \"tailwindcss\";\n@import \"go4wind/fixes.css\";\n@plugin \"./plugin.js\";\n@source \"../extra.css\";\n.card { @apply hover:max-w-md btn; }"
	const page = `<p class="btn hover:underline shadow-sm/20" style="color: VAR(--color-red-500)">`
	files := map[string]string{
		"css/app.css": css, "a.html": page, "extra.css": "a { color: Var(--color-blue-500) }",
		"css/plugin.js": "module.exports = ({ addComponents }) => addComponents({ '.btn': { padding: '3px' } })",
	}
	p := newProject(t, files)
	name := p.path("css/app.css")
	want, err := Build(Options{Dir: p.dir, Input: name, Minify: true})
	if err != nil || len(want.Warnings) > 0 {
		t.Fatalf("error %v, warnings %q", err, want.Warnings)
	}
	for _, part := range []string{
		"--color-blue-500:",      // that is only in the other stylesheet
		":where(a,abbr,acronym,", // the base styles
		"@layer components{.btn{padding:3px}}",
		"@media (hover:hover) or (min-device-width:1200px){.hover\\:underline:hover{text-decoration-line:underline}}",
		".card:hover{max-width:var(--container-md)}",
	} {
		if !strings.Contains(want.CSS, part) {
			t.Errorf("%s is not in\n%s", part, want.CSS)
		}
	}

	b := startStdio(t, Options{})
	for tool, req := range map[string]stdioRequest{
		"PostCSS": {Tree: treeOf(t, css, name)},
		"Vite":    {CSS: css, Vite: &viteRequest{File: name, Environment: "client"}},
		"webpack": {CSS: css, Webpack: &webpackRequest{File: name}},
		"Bun":     {CSS: css, Bundler: &bundlerRequest{}},
	} {
		req.From, req.Dir, req.Optimize, req.Minify = name, p.dir, true, true
		got := b.askWith(req, func(q fileQuestion) string {
			if tool != "Vite" || q.Name != "./plugin.js" { // Vite can know another place for a file
				t.Errorf("%s: it asks where %s is", tool, q.Name)
			}
			return p.path("css/plugin.js")
		})
		if got.Error != nil || strings.TrimSpace(got.CSS) != strings.TrimSpace(want.CSS) {
			t.Errorf("%s: %+v, CSS\n%s\nwant\n%s", tool, got.Error, got.CSS, want.CSS)
		}
	}
}

// TestFixesWatched: the corrections come and go with the line for them, also what they change
// about files that stay the same.
func TestFixesWatched(t *testing.T) {
	const css, line = "@import \"tailwindcss\";\n@source \"./other.css\";\n", "@import \"go4wind/fixes.css\";\n"
	p := newProject(t, map[string]string{"app.css": css, "a.html": "p-1", "other.css": "a { color: VAR(--color-blue-500) }"})
	events := p.watch(NewBuilder(Options{Dir: p.dir, Input: p.path("app.css")}))
	want := func(changed string, isCorrected bool) {
		t.Helper()
		e := next(t, events)
		p.check(e, changed, "", "p-1")
		for _, part := range []string{":where(a, abbr", "--color-blue-500:"} {
			if strings.Contains(e.CSS, part) != isCorrected {
				t.Errorf("after %s, %q is there: %v, in\n%s", changed, part, !isCorrected, e.CSS)
			}
		}
	}
	want("", false)
	p.write("app.css", css+line)
	want("app.css", true)
	p.write("app.css", css)
	want("app.css", false)
	p.write("app.css", line+css)
	want("app.css", true)
}

// TestFixesNeedTailwind4: with Tailwind 3 the message says what is wrong.
func TestFixesNeedTailwind4(t *testing.T) {
	p := newProject(t, map[string]string{"app.css": "@import \"go4wind/fixes.css\";\n@tailwind base;", "a.html": ""})
	_, err := Build(Options{Dir: p.dir, Input: p.path("app.css"), Content: []string{"*.html"}})
	if err == nil || !strings.HasSuffix(err.Error(), " The stylesheets of go4wind itself are only for Tailwind 4.") {
		t.Errorf("error %v", err)
	}
}

// TestFixesInBrowser: in Chrome, the corrected base styles change only what they are to change.
// It runs only when CHROME names a browser.
func TestFixesInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	q := question{Width: 1000, Look: "other stylesheet"}
	for _, sheet := range []struct {
		css  *string
		line string
	}{{&q.CSS, ""}, {&q.Other, `@import "go4wind/fixes.css";`}} {
		c, err := tailwind4.Compile(`@import "tailwindcss";`+sheet.line, tailwind4.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if *sheet.css, err = c.Build(nil); err != nil {
			t.Fatal(err)
		}
	}

	var pieces []string
	add := func(before, names, after string) {
		for _, name := range strings.Fields(names) {
			pieces = append(pieces, before+name+after)
		}
	}
	// All that shows something and has no other place to be in
	add("<", `a abbr acronym address article aside audio b bdi bdo big blockquote button canvas center cite code data dd del details
		dfn dir div dl dt em embed fieldset figcaption figure font footer form h1 h2 h3 h4 h5 h6 header hgroup hr i iframe img ins kbd label
		legend li listing main map mark marquee menu meter nav nobr object ol optgroup option output p picture plaintext pre progress q rb rp rt
		rtc ruby s samp search section slot small span strike strong sub summary sup table time tt u ul var video xmp`, " open>x")
	add("<input type=", "button checkbox file image radio reset submit", ">")
	add("<table><", "colgroup thead tbody tfoot tr td th", ">x")
	isSame := len(pieces)
	add("<input type=", "date datetime-local email month number password search tel text time url week", ">")
	pieces = append(pieces, "<textarea></textarea>", "<select></select>", "<input type=color>")
	hasBackground := len(pieces)
	others := map[string]string{
		"<dialog open>x</dialog>":                     "margin",
		"<div popover>x</div>":                        "margin",
		"<x-card style='border-width: 1px'></x-card>": "border",
		"<x-card><template shadowrootmode=open><style>:host { margin: 1px; padding: 2px; border: 3px solid }</style></template></x-card>": "margin padding border",
		"<math><mtable><mtr><mtd><mi>x</mi></mtd></mtr></mtable></math>":                                                                  "border",
	}
	for piece := range others {
		pieces = append(pieces, piece)
	}
	q.Groups = [][]string{pieces}
	for i, answer := range q.ask(t)[0] {
		changed := map[string]bool{}
		for _, change := range strings.Split(answer, "; ") {
			name, _, _ := strings.Cut(change, ":")
			switch property, _, _ := strings.Cut(name, "-"); property {
			case "margin", "padding", "border", "background":
				changed[property] = true
			case "height", "width", "block", "inline", "perspective", "transform": // which follow from them
			default:
				changed[name] = true
			}
		}
		want := others[pieces[i]]
		if i >= isSame && i < hasBackground {
			want = "background"
		}
		for _, property := range strings.Fields(want) {
			if !changed[property] {
				t.Errorf("%s: it has the same %s", pieces[i], property)
			}
			delete(changed, property)
		}
		if delete(changed, ""); len(changed) > 0 {
			t.Errorf("%s: %s", pieces[i], answer)
		}
	}
}
