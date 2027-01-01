package intellisense

import (
	"io/fs"
	"math/rand"
	"strings"
	"testing"
)

// TestBrokenTexts asks about texts that are put together at random. While somebody writes, an
// editor has texts with all kinds of mistakes. Nothing may stop at them, and all places that
// come back have to be in the text.
func TestBrokenTexts(t *testing.T) {
	parts := strings.Split("@apply |@theme {|@theme inline {|}|{|;|:|/|[|]|(|)|\"|'|`|<|>|\n| |class=\"|class='|class={ \"|</p>|"+
		"@source \"|@source not inline(\"{a,b|@import \"|@reference '|@config \"./|@plugin \"|@utility tab-* {|tab-size: --value(|--modifier(|--theme(|theme(|theme(colors.red|var(--color-|"+
		"--spacing(|--alpha(|@layer |@variant |@custom-variant x (|@screen |@tailwind |hover:|group-hover/|bg-red-500/|bg-[|bg-[#ff|text-|!|-mt-|*|**:|data-[x=|min-[|"+
		"😀|é|\\|\\31 |/*|*/|//|<style>|</style>|<script>|</script>|{ children... }|calc(1rem + |oklch(|\x00|\xff|\r\n|#{|$x|&|flex|p-4|p-4 p-4|btn|spacing[0.5]|spacing.0.5|&quot;|"+
		"{{|{{ if .X }}|{{ end }}|fmt.Sprintf(\"|Class(\"|templ.KV(\"|%s", "|")
	starts := map[string]string{
		"a.html": "", "a.css": "", "a.scss": "", "a.sass": "", "a.vue": "<style>", "a.tsx": "<p className=\"", "a.gohtml": "<p class=\"",
		"a.go": "package a\n\nvar x = \"", "a.templ": "package a\n\ntempl a() {\n\t<p class=\"",
	}
	three, four := systems(t)
	four.SetOwn(map[string]string{"btn": "a.css"})
	r := rand.New(rand.NewSource(1))
	for name, start := range starts {
		for i := range 150 {
			var b strings.Builder
			b.WriteString(start)
			for range 1 + r.Intn(20) {
				b.WriteString(parts[r.Intn(len(parts))])
			}
			text, s := b.String(), []*System{three, four}[i%2]
			is := func(what string, start, end int) {
				if start < 0 || end < start || end > len(text) {
					t.Fatalf("Tailwind %d, %s: %s from %d to %d in %q", s.Version, name, what, start, end, text)
				}
			}
			d := NewDocument(name, "", text, &Settings{})
			for _, p := range s.Problems(d, "/no/such/folder") {
				is(p.Code, p.Start, p.End)
				for _, repair := range p.Repairs {
					for _, e := range repair.Edits {
						is("repair", e.Start, e.End)
					}
				}
			}
			for _, m := range s.Marks(d) {
				is("color", m.Start, m.End)
			}
			for _, l := range s.Links(d, "/no/such/folder", func(string, string) string { return "/a" }) {
				is("link", l.Start, l.End)
			}
			for _, l := range s.Remarks(d) {
				is("remark", l.Start, l.End)
			}
			for range 3 {
				at := r.Intn(len(text) + 1)
				if h, ok := s.Hover(d, at); ok {
					is("hover", h.Start, h.End)
				}
				found, ok := s.Suggest(d, at, SuggestOptions{Snippets: true, ReadDir: func(string) []fs.DirEntry { return nil }})
				if ok {
					is("suggestion", found.Start, found.End)
					is("suggestion", found.End, found.After)
				}
			}
			RulesFor("btn", text)
		}
	}
}
