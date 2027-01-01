package go4wind

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestCheckFollowed has wrong classes in places of their own that a name in a class attribute
// leads to, and words there that are none.
func TestCheckFollowed(t *testing.T) {
	o := writeProject(t, `
-- views/button.templ --
package views

var sizes = map[Size]string{Small: "text-smm", Large: "text-lg"}

func lookOf(kind string) string {
	switch kind {
	case "ghost":
		return "é bg-transparnt"
	case "link":
		return "bg-" + color(kind) + "-500 undrline"
	}
	return base
}

func color(kind string) string { return "teal" }

templ Button(p Props) {
	<button class={ "flex p-2", sizes[p.Size], lookOf(p.Kind), p.Kind }>{ children... }</button>
	<b class={ "p-2", hints[p.Kind], p.Rounded }></b>
}

templ Page() {
	@Button(Props{Kind: "ghost"})
	@Button(Props{Rounded: "rounded-fulll", Name: "rounded-fulll"})
}
-- views/looks.templ --
package views

const base = "font-bol"

var names = []string{"font-bol", "text-smm"}

var hints = map[string]string{"ghost": "ghost", "link": "hidden"}
`)
	const all = `
views/button.templ:3:37: unknown class "text-smm"; did you mean "text-sm"?
views/button.templ:8:13: unknown class "bg-transparnt"; did you mean "bg-transparent"?
views/button.templ:10:11: "bg-teal-500" is put together at run time, so Tailwind does not see it; write it out in full
views/button.templ:10:38: unknown class "undrline"; did you mean "underline"?
views/button.templ:24:26: unknown class "rounded-fulll"; did you mean "rounded-full"?
views/looks.templ:3:15: unknown class "font-bol"; did you mean "font-bold"?
`
	want(t, problems(t, o, CheckOptions{}), all)
	// One file gets the same messages when it is checked alone, although the names are in the other
	button, looks, _ := strings.Cut(all, "views/looks")
	want(t, problems(t, o, CheckOptions{Files: []string{filepath.Join(o.Dir, "views", "button.templ")}}), button)
	want(t, problems(t, o, CheckOptions{Files: []string{filepath.Join(o.Dir, "views", "looks.templ")}}), "\nviews/looks"+looks)
	res, err := Check(o, CheckOptions{Forbid: []string{"text-lg", "hidden"}, Ignore: []string{"text-smm", "font-*", "rounded-*", "bg-*"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range res.Problems {
		got = append(got, p.Class)
	}
	if got, want := strings.Join(got, " "), "text-lg undrline hidden"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestCheckFollowedImports is about names from other files, in React and with Tailwind 4.
func TestCheckFollowedImports(t *testing.T) {
	o := writeProject(t, `
-- package.json --
{}
-- app.css --
@import "tailwindcss";
-- src/button.tsx --
import { sizes, colorOf } from "./looks"

const places = { middle: "itms-center", start: "" }

export const Button = ({ size, color, place }) => (
  <button className={cn("flex", sizes[size], colorOf(color), places[place])} title={titles.first} />
)

const titles = { first: "text-smm" }
-- src/looks.ts --
export const sizes: Record<Size, string> = { small: "text-smm", large: "text-lg" }

export function colorOf(color: Color): string {
  return color === "main" ? "bg-main" : "bg-red-500 text-white"
}

export const names = { small: "text-smm" }
`)
	o.Input, o.ConfigPath, o.Content = filepath.Join(o.Dir, "app.css"), "", nil
	const all = `
src/button.tsx:3:27: unknown class "itms-center"; did you mean "items-center"?
src/looks.ts:1:54: unknown class "text-smm"; did you mean "text-sm"?
src/looks.ts:4:30: unknown class "bg-main": the theme has no color or image "main"
`
	want(t, problems(t, o, CheckOptions{}), all)
	_, looks, _ := strings.Cut(all, "src/looks")
	want(t, problems(t, o, CheckOptions{Files: []string{filepath.Join(o.Dir, "src", "looks.ts")}}), "\nsrc/looks"+looks)
	res, err := Check(o, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Classes != 7 { // flex, itms-center, text-smm, text-lg, bg-main, bg-red-500 and text-white
		t.Errorf("%d classes, want 7", res.Classes)
	}
}

// TestCheckFollowedDocs takes docs/check.md at its word.
func TestCheckFollowedDocs(t *testing.T) {
	text, err := os.ReadFile("../docs/check.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```templ\\r?\\n(var sizes = .*?)```\\s+(views/button.templ:[^\\r\\n]+)").FindStringSubmatch(string(text))
	if m == nil {
		t.Fatal("docs/check.md has no table with sizes")
	}
	o := writeProject(t, "\n-- views/button.templ --\npackage views\n\n"+m[1])
	want(t, problems(t, o, CheckOptions{}), "\n"+m[2]+"\n")
}
