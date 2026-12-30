package classfind

import (
	"strings"
	"testing"
	"time"
)

func TestApplied(t *testing.T) {
	for _, c := range []struct{ name, file, src, want string }{
		{"a rule", "a.css", `.a { @apply p-4 flex; color: red }`, "p-4 flex"},
		{"without a semicolon", "a.css", `.a { @apply p-4 flex }`, "p-4 flex"},
		{"at the end of the file", "a.css", `.a { @apply p-4 flex`, "p-4 flex"},
		{"two rules", "a.css", "a { @apply p-4\n\tflex; @apply m-1; } b { @apply grid }", "p-4 flex | m-1 | grid"},
		{"important", "a.css", `a { @apply p-4 flex !important; } b { @apply p-4!; }`, "p-4 flex | p-4!"},
		{"important in Sass", "a.scss", `a { @apply p-4 flex #{!important}; }`, "p-4 flex"},
		{"a value that Sass fills in", "a.scss", `a { @apply p-#{$n} flex m-#{map-get($a, "b c;")}; }`, "flex"},
		{"a value that Less fills in", "a.less", `a { @apply p-@{n} flex; }`, "flex"},
		{"a semicolon in a class", "a.css", `a { @apply content-[';'] before:content-["}"] w-[calc(1px+(2px))] bg-(--a) flex; }`,
			`content-[';'] before:content-["}"] w-[calc(1px+(2px))] bg-(--a) flex`},
		{"escapes", "a.css", `a { @apply w-1\/2 p-1\.5 content-['\'']; }`, `w-1\/2 p-1\.5 content-['\'']`},
		{"comments", "a.css", `/* @apply a; */ a { @apply p-4 /* b; */ flex; /* } */ }`, "p-4 flex"},
		{"comments of Sass", "a.scss", "// @apply a; don't\na { @apply p-4 // b; it's\n  flex; background: url(https://a.b/c); @apply m-1 }", "p-4 flex | m-1"},
		{"a comment without an end", "a.css", `a { @apply p-4 flex; } /* @apply m-1`, "p-4 flex"},
		{"in a string", "a.css", `a { content: "@apply a;"; content: '\'@apply b;' } b { @apply flex }`, "flex"},
		{"a string without an end", "a.css", "a { content: \"b;\n @apply p-4 flex }", "p-4 flex"},
		{"another rule", "a.css", `a { @applying p-4 flex; @apply; @apply ; @apply{ } }`, ""},
		{"none", "a.css", `a { color: red }`, ""},
		{"lines end a rule", "a.sass", "a\n  @apply p-4 flex\n  color: red\nb\n  @apply m-1", "p-4 flex | m-1"},
		{"Stylus", "a.styl", "a\n  @apply p-4 flex\n  color red", "p-4 flex"},
		{"Vue", "a.vue", "<template><p>@apply a b;</p></template>\n<style scoped>a { @apply p-4 flex }</style><style lang=\"sass\">\na\n  @apply m-1\n  color: red\n</style>", "p-4 flex | m-1"},
		{"a page", "a.html", "<STYLE type='text/css'>a { @apply p-4 flex; }</STYLE> <p class=\"@apply m-1\"> <style>b { @apply m-2 }", "p-4 flex"},
	} {
		lists := Applied(c.file, c.src)
		var got []string
		for _, words := range lists {
			var names []string
			for _, w := range words {
				names = append(names, w.Text)
				if c.src[w.Pos:w.Pos+len(w.Text)] != w.Text {
					t.Errorf("%s: %s isn't at %d", c.name, w.Text, w.Pos)
				}
			}
			got = append(got, strings.Join(names, " "))
		}
		if got := strings.Join(got, " | "); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
}

// What nobody would write must not stop the program, and not take long.
func TestAppliedAnything(t *testing.T) {
	parts := []string{"@apply ", "@apply", `\`, `"`, "'", "/*", "*/", "//", "#{", "@{", "[", "]", "(", ")", "{", "}", ";", "\n", " ", "flex", "<style>", "</style>", "é"}
	start := time.Now()
	for _, file := range []string{"a.css", "a.sass", "a.vue"} {
		for i := range parts {
			for j := range parts {
				for _, k := range []string{"", "@apply p-4", "<style>a { @apply p-4 " + parts[i]} {
					src := k + parts[i] + parts[j] + parts[i]
					for _, words := range Applied(file, src) {
						for _, w := range words {
							if src[w.Pos:w.Pos+len(w.Text)] != w.Text {
								t.Errorf("%q: %s isn't at %d", src, w.Text, w.Pos)
							}
						}
					}
				}
			}
		}
		for _, part := range parts {
			Applied(file, strings.Repeat(part, 1<<17))
			Applied(file, "@apply "+strings.Repeat(part, 1<<17))
		}
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}
}
