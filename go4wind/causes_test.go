package go4wind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommonCauses has pages with many problems. n of a class are in a file of
// their own.
func TestCommonCauses(t *testing.T) {
	const (
		plain = "\n-- in.css --\n@import \"tailwindcss\"; @plugin \"daisyui\";\n@layer components { .card-x { color: red } }"
		page  = `<p class="mt-2 p-4 `
	)
	for _, tt := range []struct {
		name    string
		classes string // with how many there are
		want    []string
	}{
		{"none", "", nil},
		{"few", "20 text-muted", nil},
		{"a color", "21 text-muted", []string{`all 21 problems have one cause: the theme in in.css lacks the color "muted"`}},
		{"colors", "2 bg-muted 9 text-foreground 1 hover:bg-foreground 8 border-input/50 3 flx", []string{
			`20 of the 23 problems have one cause: the theme in in.css lacks the colors "foreground", "input" and "muted"`}},
		{"more colors than a line has", "3 bg-a1 3 bg-b2 3 bg-c3 3 bg-d4 3 bg-e5 3 bg-f6 3 bg-g7 2 bg-h8", []string{
			`all 23 problems have one cause: the theme in in.css lacks the colors "a1", "b2", "c3", "d4", "e5", "f6" and 2 more`}},
		{"different ones", "5 flx 5 grd 5 hiden 5 blck 5 itms-center 5 bg-rd-500", nil},
		{"one class", "9 flx 12 hover:flx 2 grd", []string{`21 of the 23 problems have one cause: there is no class "flx"`}},
		{"one variant", "9 hovr:flex 12 hovr:grid 2 grd", []string{`21 of the 23 problems have one cause: there is no variant "hovr"`}},
		{"four causes", "9 bg-muted 8 animate-in 10 form-control 7 input-bordered 8 hover:card-x", []string{
			`17 of the 42 problems have one cause: "form-control" and "input-bordered" are from an older version of daisyUI`,
			`9 of the 42 problems have one cause: the theme in in.css lacks the color "muted"`}},
		{"a plugin", "18 animate-in 9 hover:fade-in-0 9 hover:card-x", []string{
			`27 of the 36 problems have one cause: in.css doesn't load the plugin tailwindcss-animate`,
			`9 of the 36 problems have one cause: "card-x" is no @utility, and only those work with variants`}},
		{"Tailwind 3", "12 bg-opacity-50 11 w-[--width]", []string{
			`all 23 problems have one cause: "bg-opacity-50" and "w-[--width]" are from an older version of Tailwind`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var files strings.Builder
			words := strings.Fields("1 flex " + tt.classes)
			for i := 0; i < len(words); i += 2 {
				n := 0
				for _, digit := range words[i] {
					n = n*10 + int(digit-'0')
				}
				files.WriteString("\n-- " + strings.Repeat("x", i+1) + ".html --\n" + strings.Repeat(page+words[i+1]+`"></p>`+"\n", n))
			}
			dir := writeProject(t, files.String()+plain).Dir
			t.Chdir(dir)
			res, err := Check(Options{Input: "in.css"}, CheckOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(res.Remarks, "\n"); got != strings.Join(tt.want, "\n") {
				t.Errorf("%d problems, got\n%s\nwant\n%s", len(res.Problems), got, strings.Join(tt.want, "\n"))
			}
		})
	}

	// A project that moved to Tailwind 4 and still has its config
	unread := writeProject(t, "\n-- a.templ --\n"+strings.Repeat(`<p class="flex p-4 bg-muted font-head"></p>`+"\n", 11)+
		"\n-- in.css --\n@import \"tailwindcss\";\n-- tailwind.config.js --\nmodule.exports = { theme: { extend: { colors: { muted: 'red' }, fontFamily: { head: ['a'] } } } }")
	t.Chdir(unread.Dir)
	res, err := Check(Options{Input: "in.css"}, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want(t, strings.Join(res.Remarks, "\n"), "all 22 problems have one cause: Tailwind 4 doesn't read tailwind.config.js")

	// With Tailwind 3 the colours are in the config
	o := writeProject(t, "\n-- a.templ --\n"+strings.Repeat(`<p class="flex p-4 bg-muted animate-in bg-primary/50"></p>`+"\n", 10)+
		"\n-- tailwind.config.json --\n"+`{"content": ["*.templ"], "theme": {"extend": {"colors": {"primary": "var(--primary)"}}}}`)
	t.Chdir(o.Dir)
	res, err = Check(Options{Version: 3, ConfigPath: filepath.FromSlash("tailwind.config.json")}, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want(t, strings.Join(res.Remarks, "\n"), `
10 of the 30 problems have one cause: the theme in tailwind.config.json lacks the color "muted"
10 of the 30 problems have one cause: tailwind.config.json doesn't load the plugin tailwindcss-animate
10 of the 30 problems have one cause: the color "var(--primary)" is written without <alpha-value>`)

	// Without a config there is no file to name
	if err := os.Remove("tailwind.config.json"); err != nil {
		t.Fatal(err)
	}
	res, err = Check(Options{Version: 3, Content: []string{"*.templ"}}, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want(t, strings.Join(res.Remarks, "\n")+"\n"+res.Problems[1].String(), `
20 of the 30 problems have one cause: the theme lacks the colors "muted" and "primary"
10 of the 30 problems have one cause: the plugin tailwindcss-animate is not loaded
a.templ:1:29: unknown class "animate-in": it is in the plugin tailwindcss-animate, which is not loaded`)
}
