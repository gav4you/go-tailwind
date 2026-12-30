package go4wind

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/internal/lsp"
)

// folded returns a text as an editor shows it that hides all folds, with … in their place.
func (c *editorClient) folded(name, text string) string {
	c.t.Helper()
	var folds []lsp.FoldingRange
	if err := json.Unmarshal(c.request("textDocument/foldingRange", c.about(name)), &folds); err != nil {
		c.t.Fatal(err)
	}
	doc, shown := lsp.NewText(text, false), 0
	var b strings.Builder
	for _, f := range folds {
		if f.Kind != "region" {
			c.t.Errorf("a fold is of the kind %q", f.Kind)
		}
		end := 1 << 20 // whole lines, but for the first one
		from, to := lsp.Position{Line: f.StartLine, Character: end}, lsp.Position{Line: f.EndLine, Character: end}
		if f.StartCharacter != nil && f.EndCharacter != nil {
			from.Character, to.Character = *f.StartCharacter, *f.EndCharacter
		}
		if start := doc.Offset(from); start >= shown { // others are in one that is hidden
			b.WriteString(text[shown:start] + "…")
			shown = doc.Offset(to)
		}
	}
	return b.String() + text[shown:]
}

func TestEditorFolds(t *testing.T) {
	dir := writeProject(t, `
-- app.css --
@import "tailwindcss";
-- a.html --
<p></p>
`).Dir
	for _, x := range []struct{ name, language, text, inside, lines string }{
		{"a.templ", "templ", `package a

templ A() {
	<div class="flex items-center gap-2 rounded-md px-4 py-2">ö: <b class="flex">x</b></div>
	<button
		class="
			flex items-center gap-2
			hover:bg-gray-100
		"
		id="x"
	>
	<p class="flex items-center
		gap-2 px-4">Text</p>
	<p class="flex items-center

		hover:bg-gray-100
		gap-2 px-4">Text</p>
	<p title="Grün" class={ "flex items-center gap-2", templ.KV("text-red-500 font-bold", wrong) }></p>
}
`, `package a

templ A() {
	<div class="…">ö: <b class="flex">x</b></div>
	<button
		class="…"
		id="x"
	>
	<p class="…">Text</p>
	<p class="…">Text</p>
	<p title="Grün" class={ "…", templ.KV("…", wrong) }></p>
}
`, `package a

templ A() {
	<div class="flex items-center gap-2 rounded-md px-4 py-2">ö: <b class="flex">x</b></div>
	<button
		class="…
		"
		id="x"
	>
	<p class="flex items-center
		gap-2 px-4">Text</p>
	<p class="flex items-center…
		gap-2 px-4">Text</p>
	<p title="Grün" class={ "flex items-center gap-2", templ.KV("text-red-500 font-bold", wrong) }></p>
}
`},
		{"b.css", "css", ".a {\n  @apply flex items-center gap-2 px-4;\n}\n.b {\n  @apply flex items-center\n    hover:bg-gray-100\n    gap-2 px-4;\n}\n.c {\n  @apply flex;\n}\n",
			".a {\n  @apply …;\n}\n.b {\n  @apply …;\n}\n.c {\n  @apply flex;\n}\n",
			".a {\n  @apply flex items-center gap-2 px-4;\n}\n.b {\n  @apply flex items-center…\n    gap-2 px-4;\n}\n.c {\n  @apply flex;\n}\n"},
	} {
		for _, editor := range []struct{ name, can, want string }{
			{"part of a line", `{"textDocument": {"foldingRange": {}}}`, x.inside},
			{"whole lines", `{"textDocument": {"foldingRange": {"lineFoldingOnly": true}}}`, x.lines},
		} {
			c := startEditor(t, Options{}, dir, editor.can, nil, EditorOptions{Fold: 20})
			c.open(x.name, x.language, x.text)
			if got := c.folded(x.name, x.text); got != editor.want {
				t.Errorf("%s, %s: got\n%s\nwant\n%s", x.name, editor.name, got, editor.want)
			}
		}
		c := startEditor(t, Options{}, dir, allCapabilities, nil)
		c.open(x.name, x.language, x.text)
		if got := c.folded(x.name, x.text); got != x.text {
			t.Errorf("without the option:\n%s", got)
		}
	}
}

// colored returns the parts of the class names in a text with their types, a line for each name.
func (c *editorClient) colored(name, text string) string {
	c.t.Helper()
	var tokens lsp.SemanticTokens
	if err := json.Unmarshal(c.request("textDocument/semanticTokens/full", c.about(name)), &tokens); err != nil {
		c.t.Fatal(err)
	}
	var b strings.Builder
	doc, end := lsp.NewText(text, false), -1
	var at lsp.Position
	for data := range slices.Chunk(tokens.Data, 5) {
		if data[0] > 0 {
			at = lsp.Position{Line: at.Line + data[0]}
		}
		at.Character += data[1]
		start := doc.Offset(at)
		if start != end && end >= 0 {
			b.WriteByte('\n')
		} else if end >= 0 {
			b.WriteByte(' ')
		}
		end = doc.Offset(lsp.Position{Line: at.Line, Character: at.Character + data[2]})
		fmt.Fprintf(&b, "%s=%s", pieceTypes[data[3]], text[start:end])
	}
	return b.String()
}

func TestEditorColors(t *testing.T) {
	const refreshing = `{"workspace": {"semanticTokens": {"refreshSupport": true}}, "textDocument": {}}`
	for _, x := range []struct{ name, files, text, want string }{
		{"Tailwind 4", `
-- app.css --
@import "tailwindcss" source(none);
@source "./a.html";
@source not inline("p-9");
@theme { --color-brand: #123456; }
@utility cta { color: red; }
.card { color: red; }
`, `<p title="ä𝒳" class="md:hover:bg-brand/50 text-sm/6 w-1/2 flx -mt-2 p-4! !m-4
 card group/item hover:cta grid-cols-[200px_1fr] w-(--size) [&>p]:[mask-type:alpha] bg-red-500/50 aspect-16/9 p-9 text-brand"></p>`, `
keyword=md:hover: property=bg-brand number=/50
property=text-sm number=/6
property=w-1/2
property=-mt-2
property=p-4 operator=!
operator=! property=m-4
class=card
class=group/item
keyword=hover: property=cta
property=grid-cols- number=[200px_1fr]
property=w- number=(--size)
keyword=[&>p]: number=[mask-type:alpha]
property=bg-red-500 number=/50
property=aspect-16/9
property=text-brand`},
		{"Tailwind 4 with a prefix", `
-- app.css --
@import "tailwindcss" prefix(tw) source(none);
.flex { color: red; }
`, `<p class="tw:hover:p-4 tw:flex! flex p-4"></p>`, `
keyword=tw:hover: property=p-4
keyword=tw: property=flex operator=!
class=flex`},
		{"Tailwind 3", `
-- tailwind.config.js --
module.exports = { content: ['./a.html'], prefix: 'tw-', blocklist: ['tw-m-1'] }
-- app.css --
@tailwind components; @tailwind utilities;
@layer components { .tw-card { color: red } }
`, `<p class="sm:!tw-p-4 hover:-tw-mt-2 tw-bg-red-500/50 tw-w-1/2 p-4 hover:tw-card tw-group tw-m-1 tw-bg-[#fff]/20 group-hover/x:tw-flex"></p>`, `
keyword=sm: operator=! property=tw-p-4
keyword=hover: property=-tw-mt-2
property=tw-bg-red-500 number=/50
property=tw-w-1/2
keyword=hover: property=tw-card
class=tw-group
property=tw-bg- number=[#fff]/20
keyword=group-hover/x: property=tw-flex`},
	} {
		t.Run(x.name, func(t *testing.T) {
			dir := writeProject(t, x.files+"-- a.html --\n"+x.text+"\n").Dir
			c := startEditor(t, Options{}, dir, refreshing, nil, EditorOptions{Colors: true})
			c.open("a.html", "html", x.text)
			// The project's own classes are known a little later, and the editor hears of it
			got := ""
			for got = c.colored("a.html", x.text); got != strings.TrimPrefix(x.want, "\n"); got = c.colored("a.html", x.text) {
				select {
				case <-c.recolored:
				case <-time.After(10 * time.Second):
					t.Fatalf("got\n%s\nwant%s", got, x.want)
				}
			}
		})
	}

	// Without the option there are none, and only an editor that can ask again is told to
	for _, x := range []struct {
		can           string
		colors, again bool
	}{{refreshing, true, true}, {refreshing, false, false}, {allCapabilities, true, false}} {
		c := startEditor(t, Options{}, writeProject(t, `
-- app.css --
@import "tailwindcss";
-- a.html --
<p class="flex text-brand"></p>
`).Dir, x.can, nil, EditorOptions{Colors: x.colors})
		c.openFile("a.html")
		c.shows("a.html", `
1:16-26 unknownClass: unknown class "text-brand": the theme has no color "brand"
`)
		if got := c.colored("a.html", c.file("a.html")); (got != "") != x.colors {
			t.Errorf("%+v: %s", x, got)
		}
		for len(c.recolored) > 0 {
			<-c.recolored
		}
		c.save("app.css", "@import \"tailwindcss\";\n@theme { --color-brand: red; }\n", false)
		c.shows("a.html", "")
		if again := len(c.recolored) > 0; again != x.again {
			t.Errorf("%+v: %t", x, again)
		}
	}
}

// TestEditorLooksAreOff: an editor that hears of folds or colors doesn't use its own any more.
func TestEditorLooksAreOff(t *testing.T) {
	dir := writeProject(t, "\n-- app.css --\n@import \"tailwindcss\";\n").Dir
	for _, x := range []struct {
		eo            EditorOptions
		folds, colors bool
	}{{}, {eo: EditorOptions{Fold: 1}, folds: true}, {eo: EditorOptions{Colors: true}, colors: true}} {
		c := connectEditor(t, Options{}, dir, nil, x.eo)
		var answer struct{ Capabilities map[string]any }
		if err := json.Unmarshal(c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "capabilities": {}}`, lsp.URIOf(dir))), &answer); err != nil {
			t.Fatal(err)
		}
		c.stop()
		folds, colors := answer.Capabilities["foldingRangeProvider"], answer.Capabilities["semanticTokensProvider"]
		if (folds == true) != x.folds || (colors != nil) != x.colors {
			t.Errorf("%+v: folds %v, colors %v", x.eo, folds, colors)
		}
	}
}
