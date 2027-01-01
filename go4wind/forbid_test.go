package go4wind

import (
	"slices"
	"strings"
	"testing"
)

// TestCheckForbid has rules that a project can have for its classes.
func TestCheckForbid(t *testing.T) {
	t.Parallel()
	const (
		page  = "\n-- a.html --\n"
		four  = "\n-- in.css --\n@import \"tailwindcss\";"
		three = "\n-- tailwind.config.js --\nmodule.exports = { content: ['./*.html'] }"
		free  = `<p class="text-[11px] md:text-[11px] !text-[11px] -mt-[3px] text-sm bg-[#0a7]/50 data-[state=open]:flex [&_svg]:p-4 [color:red] md:dark:p-4 grid-cols-[1fr_2fr]">`
	)
	for _, tt := range []struct {
		files, forbid, ignore, want string
		only                        string // the version, if it is only for one
	}{
		// Without them, and with ones that are for no class
		{page + free, "", "", "", ""},
		{page + free, "text-lg text-[12px] ext-[* text- sm hover:* :*", "", "", ""},

		// Values that are not in the theme. Those of a variant are no matter.
		{page + free, "*-[*", "", "text-[11px] md:text-[11px] !text-[11px] -mt-[3px] bg-[#0a7]/50 grid-cols-[1fr_2fr]", ""},
		{page + free, "*-[*", "grid-cols-[* md:*", "text-[11px] !text-[11px] -mt-[3px] bg-[#0a7]/50", ""},
		{page + free, "text-[* *-[#*", "", "text-[11px] md:text-[11px] !text-[11px] bg-[#0a7]/50", ""},
		{page + free, "mt-* -mt-[3px]", "", "-mt-[3px]", ""},
		{page + free, "mt-*", "-mt-*", "", ""},
		{page + free, "[*]", "", "[color:red]", ""},
		{page + `<p class="text-[11px] text-sm/[17px] bg-black/[0.35] [color:red] [&_svg]:p-4 md:p-4">`, "*[*", "", "text-[11px] text-sm/[17px] bg-black/[0.35] [color:red]", ""},
		{page + `<p class="before:content-['\201C'] p-4"></p><script>html.match(/class="([^"]+)"/); html.match(/class="(btn-[^"]+)"/)</script>`, "*[*", "", `before:content-['\201C']`, ""},
		{page + `<p class="[&amp;_a]:text-[9px] text=[11px] data-side=left:m-[1px] p-4 md:p-4">`, "*[*", "", "[&amp;_a]:text-[9px] text=[11px] data-side=left:m-[1px]", ""},
		{page + `<p class="bg-(--brand) p-4">`, "*-(*", "", "bg-(--brand)", four},

		// Variants, a !, and a class by its name
		{page + free, "dark:*", "", "md:dark:p-4", ""},
		{page + free, "dark:p-4 dark:md:p-4", "", "md:dark:p-4", ""},
		{page + free, "dark:md:hover:*", "", "", ""},
		{page + free, "*-[*]:*", "", "data-[state=open]:flex", ""},
		{page + free, "[*]:*", "", "[&_svg]:p-4", ""},
		{page + free, "!* text-sm", "", "!text-[11px] text-sm", ""},
		{page + `<p class="flex! text-[11px]! p-4">`, "*! text-[*", "", "flex! text-[11px]!", four},

		// Classes of the project's own, and those that are nowhere
		{page + `<style>.card { top: 0 }</style><p class="card card-old btn p-4 js-x">`, "card* btn", "", "card card-old btn", ""},

		// A mistake is one first
		{page + `<p class="w-[calc(100% - 2rem)] bg-brand p-4">`, "*-[* bg-*", "", "w-[calc(100% - 2rem)] bg-brand", ""},

		// In code, where a text is only a list of classes when others are in it. The one with
		// c:d is in no pattern, but Tailwind took it for a class once and does not any more
		{"\n-- a.go --\npackage a\n\nvar bindClass = `[sizeClass, colorClass]`\nvar itemClass = `p-4 [--Size1:2px] [data-side='left'] [data-on='a'][data-b='c:d'] [LI:hover] md:[color:red]`\n", "*[*", "", "[--Size1:2px] [data-on='a'][data-b='c:d'] md:[color:red]", four},
		{"\n-- a.go --\npackage a\n\nconst cardClass = `text-[11px] p-4`\n\nvar note = `see a-[1] or text-[2]`\n", "*-[*", "", "text-[11px]", four},
	} {
		for _, version := range []string{four, three} {
			if tt.only != "" && tt.only != version {
				continue
			}
			o := Options{Dir: writeProject(t, tt.files+version).Dir}
			res, err := Check(o, CheckOptions{Forbid: strings.Fields(tt.forbid), Ignore: strings.Fields(tt.ignore)})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range res.Problems {
				got = append(got, p.Class)
			}
			if got := strings.Join(got, " "); got != tt.want {
				t.Errorf("Tailwind %d, forbid %s, ignore %s\ngot  %s\nwant %s", res.Version, tt.forbid, tt.ignore, got, tt.want)
			}
		}
	}

	o := writeProject(t, page+`<p class="p-4 md:text-[11px] text-[1px]">`+"\n"+`<p class="p-4 text-[calc(1px + 2px)] bg-muted">`+four)
	want(t, problems(t, Options{Dir: o.Dir}, CheckOptions{Forbid: []string{"text-*", "text-[*", "bg-*"}}), `
a.html:1:15: "md:text-[11px]" is forbidden by "text-*"
a.html:1:30: "text-[1px]" is forbidden by "text-*"
a.html:2:15: "text-[calc(1px + 2px)]" has a space in it; did you mean "text-[calc(1px_+_2px)]"?
a.html:2:38: unknown class "bg-muted": the theme has no color "muted"
`)
}

// TestForbidWithPrefix: a pattern can have Tailwind's prefix or not.
func TestForbidWithPrefix(t *testing.T) {
	for _, tt := range []struct{ files, want string }{
		{"\n-- in.css --\n@import \"tailwindcss\" prefix(tw);\n-- a.html --\n<p class=\"tw:md:text-[1px] tw:-mt-[2px] tw:p-4\">", "tw:md:text-[1px] tw:-mt-[2px]"},
		{"\n-- tailwind.config.js --\nmodule.exports = { prefix: 'tw-', content: ['./*.html'] }\n-- a.html --\n<p class=\"md:tw-text-[1px] !tw-text-[3px] -tw-mt-[2px] tw-p-4\">", "md:tw-text-[1px] !tw-text-[3px] -tw-mt-[2px]"},
	} {
		o := Options{Dir: writeProject(t, tt.files).Dir}
		for _, forbid := range [][]string{{"text-[*", "mt-[*"}, {"tw:text-[*", "tw-text-[*", "-mt-[*", "-tw-mt-[*"}} {
			res, err := Check(o, CheckOptions{Forbid: forbid})
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(slices.Collect(func(yield func(string) bool) {
				for _, p := range res.Problems {
					yield(p.Class)
				}
			}), " ")
			if got != tt.want {
				t.Errorf("%s\n%q: got %s, want %s", tt.files, forbid, got, tt.want)
			}
		}
	}
}

// TestCheckLeftOut: the theme leaves utilities out, so the pages that use them have a problem.
func TestCheckLeftOut(t *testing.T) {
	const css = `
-- in.css --
@import "tailwindcss";
@import "go4wind/theme.css";
@theme { --utility-float-*: initial; --utility-container: initial; }
@utility container { width: 70rem; }
@layer components { .card { top: 0 } }
-- a.html --
<p class="float-left md:float-right! container card p-4 floot-left clear-both">
`
	o := Options{Dir: writeProject(t, css).Dir}
	want(t, problems(t, o, CheckOptions{}), `
a.html:1:11: "float-left" has no CSS, because "--utility-float-*: initial" in the theme leaves it out
a.html:1:22: "md:float-right!" has no CSS, because "--utility-float-*: initial" in the theme leaves it out
`)

	// Many of them have one cause
	o = Options{Dir: writeProject(t, css+strings.Repeat(`<p class="float-left clear-both p-4"></p>`+"\n", 30)).Dir}
	res, err := Check(o, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := `all 32 problems have one cause: the theme leaves the classes out, with "--utility-float-*: initial"`; !slices.Contains(res.Remarks, want) {
		t.Errorf("%q\nwant %q", res.Remarks, want)
	}
}
