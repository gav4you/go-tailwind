package go4wind

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckContrary checks lists of classes that contradict each other.
func TestCheckContrary(t *testing.T) {
	o := writeProject(t, `
-- app.css --
@import "tailwindcss";
-- views/hidden.templ --
package views

templ Hidden() {
	<p class="hidden inline-flex"></p>
	<p class="inline-flex hidden"></p>
	<p class="hidden table md:inline-block"></p>
	<p class="hidden md:inline-flex"></p>
	<p class="hidden inline-flex [&.hidden]:hidden"></p>
	<p class="hidden flex">a script shows it</p>
	<p class="opacity-0 opacity-100">and another one hides it</p>
}
-- views/home.templ --
package views

templ Home(open bool, class string) {
	<h1 class="text-white bg-clip-text text-transparent">the last one loses</h1>
	<h2 class="text-transparent text-white">it wins</h2>
	<p class="px-2 py-1 p-2 md:mt-2
		mt-4 md:mt-1">é</p>
	<p class="mt-2 mt-1 mt-2 mt-1"></p>
	<p class="px-3 { "px-2" } hover:px-2 px-2!"></p>
	<p class={ "px-3", "px-2", templ.KV("mt-2 mt-1", open) }></p>
	<p class={ utils.TwMerge("px-3 px-2", class), cn(name("a"), "px-3 px-2"), utils.CN("px-3 px-2") }>they are merged</p>
	<p class="truncate overflow-hidden w-full w-[100%]">they set the same</p>
	<p class="sticky relative"></p>
	<p class="flex block"></p>
	<p class="flex inline"></p>
	<p class="inline flex"></p>
	<p class="bg-red-500 bg-green-500 bg-blue-500 bg-black text-white text-red-500">all that there is</p>
	<p class="rounded-lg rounded btn"></p>
	<p class="space-y-4 space-y-2"></p>
	<p class="text-[13px] text-sm">its line height counts</p>
	<p class="text-sm text-[13px]"></p>
}
-- views/list.go --
package views

var rowClass = "px-3 px-2"
var path = "M 7 h30 v14 h-12 v50 h-8 v-50 h-10"
`)
	const reported = `
4 views/hidden.templ:4:12: "hidden" has no effect next to "inline-flex", which comes later in Tailwind's CSS
4 views/hidden.templ:5:24: "hidden" has no effect next to "inline-flex", which comes later in Tailwind's CSS
4 views/hidden.templ:6:12: "hidden" has no effect next to "table", which comes later in Tailwind's CSS
3 4 views/home.templ:4:37: "text-transparent" has no effect next to "text-white", which comes later in Tailwind's CSS
3 4 views/home.templ:6:22: "p-2" has no effect next to "px-2" and "py-1", which come later in Tailwind's CSS
3 4 views/home.templ:7:8: "md:mt-1" has no effect next to "md:mt-2", which comes later in Tailwind's CSS
3 4 views/home.templ:8:27: "mt-1" has no effect next to "mt-2", which comes later in Tailwind's CSS
3 4 views/home.templ:10:44: "mt-1" has no effect next to "mt-2", which comes later in Tailwind's CSS
3 views/home.templ:15:17: "inline" has no effect next to "flex", which comes later in Tailwind's CSS
4 views/home.templ:16:19: "flex" has no effect next to "inline", which comes later in Tailwind's CSS
3 4 views/home.templ:18:23: "rounded" has no effect next to "rounded-lg", which comes later in Tailwind's CSS
3 4 views/home.templ:19:22: "space-y-2" has no effect next to "space-y-4", which comes later in Tailwind's CSS
3 views/home.templ:21:20: "text-[13px]" has no effect next to "text-sm", which comes later in Tailwind's CSS
3 4 views/list.go:3:22: "px-2" has no effect next to "px-3", which comes later in Tailwind's CSS
`
	for version, o := range map[string]Options{
		"3": {Dir: o.Dir, ConfigPath: o.ConfigPath, Content: []string{"./views/*"}},
		"4": {Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css")},
	} {
		all, some := "", ""
		for _, line := range strings.SplitAfter(reported, "\n") {
			versions, problem, _ := strings.Cut(line, "views/")
			if strings.Contains(versions, version) {
				all += "views/" + problem
				if !strings.Contains(problem, `"hidden"`) && !strings.Contains(problem, `mt-2"`) {
					some += "views/" + problem
				}
			}
		}
		want(t, problems(t, o, CheckOptions{}), all)
		want(t, problems(t, o, CheckOptions{Ignore: []string{"hidden", "mt-2"}}), some)
	}
}
