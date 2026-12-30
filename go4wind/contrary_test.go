package go4wind

import (
	"path/filepath"
	"slices"
	"strconv"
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
	<p class="sticky relative top-0"></p>
	<p class="flex block"></p>
	<p class="flex inline"></p>
	<p class="inline flex"></p>
	<p class="bg-red-500 bg-green-500 bg-blue-500 bg-black text-white text-red-500">all that there is</p>
	<p class="rounded-lg rounded btn"></p>
	<p class="space-y-4 space-y-2"></p>
	<p class="text-[13px] text-sm">its line height counts</p>
	<p class="text-sm text-[13px]"></p>
	<p class="filter-none blur-sm hover:blur-md"></p>
	<p class="filter-none blur-sm hover:grayscale">blurred under the mouse</p>
	<p class="filter-none blur-sm !grayscale">always blurred</p>
	<p class="bg-none bg-gradient-to-r from-red-500 md:to-blue-500"></p>
	<p class="[line-height:2] leading-6 text-lg"></p>
	<p class="inline-flex inline-block"></p>
	<p class="mix-blend-plus-darker mix-blend-multiply">most browsers don't know the first</p>
	<p class="[break-before:all] break-before-column">here too</p>
	<p class="[break-before:page] break-before-column"></p>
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
3 4 views/home.templ:22:24: "blur-sm" has no effect next to "filter-none", which comes later in Tailwind's CSS
3 4 views/home.templ:25:20: "bg-gradient-to-r" has no effect next to "bg-none", which comes later in Tailwind's CSS
3 4 views/home.templ:26:28: "leading-6" has no effect next to "[line-height:2]", which comes later in Tailwind's CSS
3 views/home.templ:30:32: "break-before-column" has no effect next to "[break-before:page]", which comes later in Tailwind's CSS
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

// TestCheckSpaceInName: in a browser only a few characters separate two classes. Others that look
// the same are a part of a name.
func TestCheckSpaceInName(t *testing.T) {
	t.Parallel()
	for _, space := range []string{"\u00a0", "\u3000", "\u0085", "\v"} {
		o := writeProject(t, strings.ReplaceAll(`
-- app.css --
@import "tailwindcss";
-- views/a.html --
<p class="before:content-['␣'] px-2 py-1 p-2"></p>
<p class="content-['a␣c'] content-['a␣b']"></p>
<input type="checkbox" class="before:content-['␣'] border-red-500">
<p><span class="[--x:a␣block␣b] truncate">{{.Name}}</span></p>
`, "␣", space))
		for _, o := range []Options{{Dir: o.Dir, Content: []string{"./views/*"}}, {Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css")}} {
			want(t, problems(t, o, CheckOptions{}), strings.ReplaceAll(`
views/a.html:1:42: "p-2" has no effect next to "px-2" and "py-1", which come later in Tailwind's CSS
views/a.html:2:27: "content-['a␣b']" has no effect next to "content-['a␣c']", which comes later in Tailwind's CSS
views/a.html:3:52: "border-red-500" has no effect, because a browser draws checkboxes itself; load the plugin @tailwindcss/forms
views/a.html:4:4: "truncate" cuts nothing off, because this <span> is a part of a line of text; add "block"
`, "␣", strings.Trim(strconv.Quote(space), `"`)))
		}
	}
}

// TestCheckCondition checks classes that are there under a condition and lose against
// those that are always there.
func TestCheckCondition(t *testing.T) {
	o := writeProject(t, `
-- app.css --
@import "tailwindcss";
-- views/tabs.templ --
package views

templ Tabs(on bool, err string, class string) {
	<a class={ "border-transparent", templ.KV("border-blue-600", on) }>never blue</a>
	<a class={ templ.KV("text-white", on), "px-2 text-gray-500" }>white</a>
	<a class={ "border-transparent", templ.KV("border-blue-600", on), templ.KV("border-transparent", !on) }>a condition for both</a>
	<a class={ templ.Classes("bg-white", templ.KV("p-4 bg-red-50", err != "")) }>never red</a>
	<a class={ utils.TwMerge("bg-white", templ.KV("bg-red-50", err != "")) }>it is merged</a>
	<a class={ button("bg-white", templ.KV("bg-red-50", err != "")) }>it can be merged</a>
	<a class="cursor-pointer" :class="{ 'opacity-50 cursor-not-allowed': busy }">always a pointer</a>
	<a class="cursor-pointer" x-bind:class="busy ? 'cursor-not-allowed' : ''">always a pointer</a>
	<a class="cursor-pointer" :class="{ 'cursor-not-allowed': busy, 'cursor-pointer': !busy }">Alpine takes the other one away</a>
	<a class="cursor-pointer" data-class="{'cursor-not-allowed': $busy}">always a pointer</a>
	<a class="cursor-pointer" x-transition:enter="cursor-not-allowed" iconClass={ "cursor-not-allowed" }>for something else</a>
	<a class="cursor-pointer" if on { class="cursor-not-allowed" }>the second attribute does not count</a>
	<a class="inline-flex p-2" :class="on || 'hidden'">Tailwind 4 has hidden first</a>
	<Button class={ "bg-white", templ.KV("bg-red-50", on) } iconClass="px-3 px-2">a component can merge them</Button>
	@button.Button(button.Props{Class: "px-3 px-2"})
	<a class={ merged(templ.Classes("bg-white", templ.KV("bg-red-50", on))) }>it is merged</a>
}

func field(err bool) string {
	inputClass := "w-full border-gray-300"
	if err {
		inputClass += " border-amber-500"
	}
	return Input(Class(inputClass))
}

func merged(err bool) string {
	classes := templ.Classes("border-gray-300", templ.KV("border-amber-500", err))
	return utils.TwMerge(classes)
}

func other(err bool) string {
	class := "border-gray-300"
	if err {
		class = "border-zinc-300"
	}
	class += " border-amber-500"
	return class
}
-- views/page.html --
<p class="p-4 bg-white {{if .Bad}}bg-red-50{{else if .Good}}bg-green-50 p-2{{end}} mt-2">white</p>
<p class="{{if .Bad}}bg-red-50{{else}}bg-white{{end}}">one of them</p>
<p class="{{range .Classes}}bg-red-50{{end}} text-lg md:bg-white">at different sizes</p>
-- views/App.tsx --
const Tab = ({ on, size }) => (
	<div className={`+"`font-medium ${on ? 'font-bold' : 'font-light'} ${size}`"+`}>
		<p className={clsx("font-medium", on && "font-bold", { "font-light": !on })}>medium</p>
		<p className={cn("font-medium", on && "font-bold")}>it is merged</p>
		<Card className={clsx("font-medium", on && "font-bold")} />
	</div>
)
const sizeClasses = { sm: "text-sm", lg: "text-lg" }
-- views/Tab.svelte --
<p class="font-medium" class:font-bold={on}>medium</p>
`)
	const reported = `
views/App.tsx:2:39: "font-bold" has no effect next to "font-medium", which is always there and comes later in Tailwind's CSS
views/App.tsx:2:53: "font-light" has no effect next to "font-medium", which is always there and comes later in Tailwind's CSS
views/App.tsx:3:44: "font-bold" has no effect next to "font-medium", which is always there and comes later in Tailwind's CSS
views/App.tsx:3:59: "font-light" has no effect next to "font-medium", which is always there and comes later in Tailwind's CSS
views/Tab.svelte:1:30: "font-bold" has no effect next to "font-medium", which is always there and comes later in Tailwind's CSS
views/page.html:1:35: "bg-red-50" has no effect next to "bg-white", which is always there and comes later in Tailwind's CSS
views/page.html:1:61: "bg-green-50" has no effect next to "bg-white", which is always there and comes later in Tailwind's CSS
views/page.html:1:73: "p-2" has no effect next to "p-4", which is always there and comes later in Tailwind's CSS
views/tabs.templ:4:45: "border-blue-600" has no effect next to "border-transparent", which is always there and comes later in Tailwind's CSS
views/tabs.templ:7:53: "bg-red-50" has no effect next to "bg-white", which is always there and comes later in Tailwind's CSS
views/tabs.templ:10:50: "cursor-not-allowed" has no effect next to "cursor-pointer", which is always there and comes later in Tailwind's CSS
views/tabs.templ:11:50: "cursor-not-allowed" has no effect next to "cursor-pointer", which is always there and comes later in Tailwind's CSS
views/tabs.templ:13:42: "cursor-not-allowed" has no effect next to "cursor-pointer", which is always there and comes later in Tailwind's CSS
views/tabs.templ:16:44: "hidden" has no effect next to "inline-flex", which is always there and comes later in Tailwind's CSS
views/tabs.templ:25:19: "border-amber-500" has no effect next to "border-gray-300", which is always there and comes later in Tailwind's CSS
`
	for version, o := range map[string]Options{
		"3": {Dir: o.Dir, ConfigPath: o.ConfigPath, Content: []string{"./views/*"}},
		"4": {Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css")},
	} {
		all := reported
		if version == "3" {
			lines := strings.SplitAfter(reported, "\n")
			all = strings.Join(slices.DeleteFunc(lines, func(line string) bool { return strings.Contains(line, `"hidden"`) }), "")
		}
		want(t, problems(t, o, CheckOptions{}), all)
	}
}

// TestCheckLayerOfComponents: with the corrections of Tailwind's mistakes the components of plugins are
// in a layer of their own, and the checks find the same.
func TestCheckLayerOfComponents(t *testing.T) {
	for _, line := range []string{"", `@import "go4wind/fixes.css"; `} {
		o := writeProject(t, `
-- app.css --
@import "tailwindcss"; `+line+`@plugin "daisyui"; @plugin "./plugin.js";
-- plugin.js --
module.exports = ({ addComponents }) => addComponents({
	'.shelf': { display: 'flex' }, '.thin': { 'min-width': '0' }, '.sticky-head': { position: 'sticky' },
})
-- home.templ --
package views

templ Home(name string) {
	<b class="btn btn-primary btn-error p-4"></b>
	<b class="btn p-4 px-2"></b>
	<div class="shelf"><div class="flex-1"><p class="truncate">{ name }</p></div></div>
	<div class="shelf"><div class="flex-1 thin"><p class="truncate">{ name }</p></div></div>
	<div class="sticky-head">{ name }</div>
}
`)
		o = Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css")}
		want(t, strings.ReplaceAll(filepath.ToSlash(problems(t, o, CheckOptions{})), filepath.ToSlash(o.Dir)+"/", ""), `
home.templ:4:28: "btn-error" has no effect next to "btn-primary", which comes later in Tailwind's CSS
home.templ:6:21: "truncate" in line 6 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
home.templ:8:2: "sticky-head" never sticks, because it has no side to stick to; add "top-0" or another one
`)
	}
}
