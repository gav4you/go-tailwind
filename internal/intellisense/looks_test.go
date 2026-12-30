package intellisense

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestFolds tests which lists of 20 characters or more an editor can hide: those between « and ».
func TestFolds(t *testing.T) {
	three, four := systems(t)
	settings := &Settings{ClassRegex: []Pattern{{Container: regexp.MustCompile(`one (.*?) end`)}, {Container: regexp.MustCompile(`two (.*?) stop`)}, {Container: regexp.MustCompile(`@apply ([^;]*);`)}}}
	for _, c := range []struct{ name, text string }{
		// The length is in characters, not in bytes
		{"a.html", `<p class="«p-4 px-2 m-1 text-sm»">20</p><p class="p-4 px-2 m-1 flex-1">19</p><p class="größe übergröße"></p>`},
		// An attribute has classes, also if go4wind knows none of them
		{"a.html", `<p class="«navbar navbar-light navbar-wide»"></p>`},
		// The ends of the lines around a list are part of it
		{"a.html", "<p class=\"«\n\tflex items-center\n\tgap-2\n»\"></p>"},
		{"a.html", "<p class=\"«flex items-center\n\tgap-2 px-4»\"></p>"},
		{"a.html", "<p class=\" «flex items-center gap-2» \"></p>"},
		{"a.html", `<p class="«flex content-['x'] before:bg-[url('/a.png')]» "></p>`},
		{"a.html", `<p class="«flex w-[calc(100% - 1px)] gap-2»"></p>`},
		{"a.html", `<p class="«flex items-center gap-2» x[0]; px-4"></p>`},
		{"a.css", ".a { @apply «flex items-center gap-2»; }\n.b {\n  @apply «flex\n    items-center gap-2»;\n}\n.c { @apply p-4; }"},
		{"a.vue", "<p class=\"p-4\"></p>\n<style>\n.a { @apply «flex items-center gap-2»; }\n</style>"},
		// What a template fills in is part of it
		{"a.gohtml", `<p class="«flex {{ if eq .Size "lg" }}p-4{{ end }} gap-2»"></p>`},
		{"a.gohtml", `<p class="«flex bg-{{ .Color }} {{ .More }} gap-2»"></p>`},
		{"a.gohtml", `<p class="«flex {{ cn "flex items-center gap-2" }} gap-2»"></p>`},
		{"a.svelte", `<p class="«flex {isOpen ? 'block' : 'hidden'} gap-2»"></p>`},
		{"a.jsx", "<p className={`«flex ${isOpen ? \"block\" : \"hidden\"} gap-2»`} />"},
		// Each string has a list of its own, and code stays
		{"a.vue", `<p :class="isOpen ? '«flex items-center gap-2»' : '«flex-col items-center gap-2»'"></p>`},
		{"a.jsx", `<p className={clsx("«flex items-center gap-2»", isOpen && "p-4", { "«text-red-500 underline»": wrong })} />`},
		{"a.go", `package a; var class = "«flex items-center gap-2» " + size + " «flex items-center gap-4»"`},
		{"a.go", "package a\n\nvar a = \"?class=\" + b()\n\nfunc b() string { return c() }\n\nfunc flex() string { return \"d\" }\n\nvar e = \"f\""},
		{"a.go", "package a\n\nvar sizes = map[string]string{\n\t\"sm\": \"text-sm\",\n\t\"md\": \"text-lg\",\n\t\"lg\": \"text-xl\",\n}\n"},
		{"a.go", `package a; var a, b = "«flex items-center gap-2»", "«btn btn-large text-fancy group»"`},
		// Such a text in code can also be about something else
		{"a.go", `package a; var class = "The flex class is for a row-like box"`},
		{"a.go", `package a; var a = "static block-level hidden table"`},
		{"a.go", `package a; var a = "a p-4 in the text of a page"`},
		{"a.go", `package a; var a = "«group/item peer/item p-4 a-b c-d»"`},
		// The start of a string isn't always found: here the first " is a regular expression
		{"a.js", "s.replace(/\"/g, 1), x(`p-4`), y(`«mt-1 «shrink-0 rounded-full border-2»» ${on ? \"a\" : \"b\"}`)"},
		// The patterns in the settings can find a list in another one, and two that cross
		{"a.txt", "one «flex gap-4 two «p-4 px-2 items-center» stop m-4» end"},
		{"a.txt", "one «flex gap-4 two p-4 px-2 items-center» end m-2 m-1 stop"},
	} {
		text := strings.NewReplacer("«", "", "»", "").Replace(c.text)
		for _, s := range []*System{three, four} {
			s.SetOwn(map[string]string{"btn-large": "a.css", "text-fancy": "a.css"})
			opened, closed := map[int]int{}, map[int]int{}
			for _, f := range s.Folds(NewDocument(c.name, "", text, settings), 20) {
				opened[f.Start]++
				closed[f.End]++
			}
			var b strings.Builder
			for i := range len(text) + 1 {
				b.WriteString(strings.Repeat("»", closed[i]) + strings.Repeat("«", opened[i]) + text[i:min(i+1, len(text))])
			}
			if got := b.String(); got != c.text {
				t.Errorf("Tailwind %d, %s: got\n%s\nwant\n%s", s.Version, c.name, got, c.text)
			}
		}
	}
}

// TestPieces tests which parts of the names in a text have a color: v for a variant, n for a name,
// x for a value, ! and o for a class of the project's own.
func TestPieces(t *testing.T) {
	three, four := systems(t)
	kinds := map[PieceKind]string{VariantPiece: "v", NamePiece: "n", ValuePiece: "x", ImportantPiece: "!", OwnPiece: "o"}
	for _, c := range []struct{ name, text, want string }{
		{"a.html", `<p class="md:hover:bg-brand/50 flexx p-4 text-fancy group"></p>`, "v:md:hover: n:bg-brand x:/50 n:p-4 o:text-fancy o:group"},
		{"a.html", `<p class="w-1/2 w-[20px] bg-[#fff]/20 bg-red-500/50 text-sm/[20px] !p-4"></p>`,
			"n:w-1/2 n:w- x:[20px] n:bg- x:[#fff]/20 n:bg-red-500 x:/50 n:text-sm x:/[20px] !:! n:p-4"},
		// In code, a text can be about something else
		{"a.go", `package a; var a = "flex p-4 m-x"`, "n:flex n:p-4"},
		{"a.go", `package a; var a = "a flex-like table in the block"`, ""},
		// The same text is in two lists here, one from its quotes and one from the backquotes
		{"a.js", "s.replace(/\"/g), y(`mt-1 shrink-0 rounded-full border-2 p-4 m-4 ${on ? \"a\" : \"b\"}`)", "n:mt-1 n:shrink-0 n:rounded-full n:border-2 n:p-4 n:m-4"},
	} {
		for _, s := range []*System{three, four} {
			s.SetOwn(map[string]string{"btn-large": "a.css", "text-fancy": "a.css"})
			var got []string
			for _, p := range s.Pieces(NewDocument(c.name, "", c.text, nil)) {
				got = append(got, kinds[p.Kind]+":"+c.text[p.Start:p.End])
			}
			if got := strings.Join(got, " "); got != c.want {
				t.Errorf("Tailwind %d, %s: got %s, want %s", s.Version, c.text, got, c.want)
			}
		}
	}
}

// TestFindWithPattern: with the setting classRegex a list is read as a browser does. A no-break
// space is a part of a name.
func TestFindWithPattern(t *testing.T) {
	settings := &Settings{ClassRegex: []Pattern{{Container: regexp.MustCompile(`(?s)Class\((.*?)\)`)}}}
	const text = "Class(p-4 [--x:a\u00a0b]\n\tm-2\fflex\r\ngrid)"
	var got []string
	for _, l := range settings.Find("a.txt", text) {
		for _, w := range l.Words {
			got = append(got, w.Text)
			if !strings.HasPrefix(text[w.Pos:], w.Text) {
				t.Errorf("%q isn't at %d", w.Text, w.Pos)
			}
		}
	}
	if want := []string{"p-4", "[--x:a\u00a0b]", "m-2", "flex", "grid"}; !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	// The lists that it finds without the setting stay, also one with as many names as pieces of names
	lists := settings.Find("a.gohtml", `<p class="p-4 bg-{{ .Color }}">Class(m-2)</p><p class="{{ .Class }}">`)
	if len(lists) != 2 || len(lists[0].Words) != 1 || lists[0].Words[0].Text != "p-4" || lists[1].Words[0].Text != "m-2" {
		t.Errorf("got %+v", lists)
	}
}

// TestBlanked: what is not in a stylesheet doesn't count, and its lines stay.
func TestBlanked(t *testing.T) {
	const text = "<p>\r\n<style>\n.a { top: 0 } /* one\ntwo */ // three\n.b { content: \"//\" }\n</style>\n<p>"
	start, end := strings.Index(text, "<style>")+len("<style>"), strings.Index(text, "</style>")
	for slashes, want := range map[bool]string{
		false: "   \r\n       \n.a { top: 0 }       \n       // three\n.b { content: \"//\" }\n        \n   ",
		true:  "   \r\n       \n.a { top: 0 }       \n               \n.b { content: \"//\" }\n        \n   ",
	} {
		if got := blanked(text, start, end, slashes); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}
