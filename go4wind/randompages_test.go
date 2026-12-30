package go4wind

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file makes the pages for TestInBrowser.

// randomPages makes pages and lists of classes.
type randomPages struct {
	*rand.Rand
	version int
	css     string // what the stylesheet has behind Tailwind
	config  string // of Tailwind 3, in place of the usual one
}

// markup is a piece of HTML in which each start tag has a line of its own, so that the line of
// a message says which element it is about.
type markup []string

func (p markup) String() string { return strings.Join(p, "\n") }

// elem returns an element with others in it.
func elem(tag string, classes []string, in ...markup) markup {
	start := "<" + tag
	if len(classes) > 0 {
		start += ` class="` + strings.Join(classes, " ") + `"`
	}
	p := markup{start + ">"}
	for _, line := range slices.Concat(in...) {
		p = append(p, "\t"+line)
	}
	if name, _, _ := strings.Cut(tag, " "); name != "img" && name != "input" {
		p = append(p, "</"+name+">")
	}
	return p
}

// pick returns one of these words.
func (r randomPages) pick(words string) string { return oneOf(r, strings.Fields(words)) }

func oneOf[T any](r randomPages, all []T) T { return all[r.IntN(len(all))] }

// some returns one of these words in so many of 100 cases.
func (r randomPages) some(percent int, words string) []string {
	if r.IntN(100) >= percent {
		return nil
	}
	return []string{r.pick(words)}
}

// mixed returns these classes, each once and in any order.
func (r randomPages) mixed(all ...[]string) []string {
	classes := slices.Concat(all...)
	slices.Sort(classes)
	classes = slices.Compact(classes)
	r.Shuffle(len(classes), func(i, j int) { classes[i], classes[j] = classes[j], classes[i] })
	return classes
}

// box returns the classes for an element that is somewhere around a long text, or next to
// it. In a container are others.
func (r randomPages) box(isContainer bool) []string {
	var display []string
	if isContainer {
		display = r.some(65, `flex flex flex flex flex inline-flex grid grid grid inline-grid block inline-block inline contents
			flow-root table md:flex sm:grid lg:flex md:block md:inline-flex md:grid`)
	}
	var inside []string
	switch how := strings.Join(display, ""); {
	case strings.Contains(how, "flex"):
		const row = `flex-col flex-col flex-row flex-wrap items-center items-center items-start items-end items-stretch items-baseline
			justify-between justify-center gap-2 gap-4 md:flex-row sm:flex-col md:items-center lg:items-start`
		inside = append(r.some(60, row), r.some(30, row)...)
	case strings.Contains(how, "grid"):
		grid := `grid-cols-1 grid-cols-2 grid-cols-3 md:grid-cols-2 sm:grid-cols-1 lg:grid-cols-4 grid-cols-[1fr_auto] grid-cols-[auto_1fr]
			grid-cols-[200px_minmax(0,1fr)] grid-cols-[200px_1fr] grid-cols-[minmax(0,1fr)_auto] grid-cols-[1fr_2fr] grid-cols-none
			grid-flow-col auto-cols-fr auto-cols-auto auto-cols-min auto-cols-max gap-2 items-center justify-center`
		if !strings.Contains(how, ":") { // new browsers have a use for these in a block as well
			grid += " justify-items-start justify-items-center justify-items-stretch place-items-center place-items-start"
		}
		inside = append(r.some(75, grid), r.some(35, grid)...)
	}
	position := r.some(12, "relative relative absolute fixed sticky md:absolute sm:relative")
	if position != nil {
		position = append(position, r.some(60, "left-0 right-0 inset-0 inset-x-0 left-4 top-0 inset-x-4")...)
	}
	return r.mixed(display, inside, position,
		r.some(40, `flex-1 flex-1 flex-1 flex-auto flex-none flex-initial grow shrink-0 shrink basis-1/2 basis-full basis-0 basis-64 basis-auto
			self-start self-center self-stretch col-span-2 col-span-full md:flex-1 md:shrink-0 sm:flex-none lg:grow`),
		r.some(40, `w-full w-full w-full w-1/2 w-64 w-auto w-fit w-max w-min w-screen min-w-0 min-w-0 min-w-full min-w-fit min-w-max min-w-min
			min-w-64 max-w-xs max-w-full max-w-[50%] max-w-fit max-w-none max-w-md max-w-screen-lg md:w-64 md:w-auto sm:max-w-xs lg:min-w-0
			md:w-full md:max-w-none w-[50vw] w-[200px] max-w-prose`),
		r.some(15, `overflow-hidden overflow-hidden overflow-x-auto overflow-clip overflow-visible overflow-y-auto overflow-auto
			overflow-x-hidden md:overflow-hidden md:overflow-visible`),
		r.some(8, "mx-auto ml-auto mr-auto m-auto m-4 mx-2 -mx-4 ms-auto md:mx-auto md:ml-0"),
		r.some(3, "float-left float-right float-none md:float-left clear-both"),
		r.some(25, `p-4 px-2 border rounded text-sm font-bold h-8 space-x-2 divide-y leading-6 table-fixed table-auto whitespace-normal
			whitespace-nowrap text-center box-content size-10 @container`))
}

// text returns a long text that is to be cut off, so many elements deep. isLine says that only
// parts of a line may be around it, and isPressed that a link or a button is.
func (r randomPages) text(depth int, isLine, isPressed bool) markup {
	if depth == 0 {
		tag := r.pick("p p p span span div div a h2 button")
		if isLine && tag != "a" || isPressed && (tag == "a" || tag == "button") {
			tag = "span"
		}
		how := strings.Split(oneOf(r, []string{"truncate", "truncate", "truncate", "truncate", "truncate block", "truncate inline",
			"truncate inline-block", "truncate md:flex", "md:truncate", "text-ellipsis overflow-hidden whitespace-nowrap"}), " ")
		return elem(tag, r.mixed(how, r.box(false)), markup{"{{ .Name }}"})
	}
	tag := r.pick("div div div div div section a span ul table label p button fieldset main nav")
	if isLine && !slices.Contains([]string{"span", "a", "label", "button"}, tag) || isPressed && slices.Contains([]string{"a", "button", "label"}, tag) {
		tag = "span"
	}
	isPressed = isPressed || tag == "a" || tag == "button" || tag == "label"
	switch tag {
	case "ul":
		in := []markup{elem("li", r.box(true), r.amid(r.text(depth-1, false, isPressed), false, isPressed)...)}
		if r.IntN(3) == 0 {
			in = append(in, elem("li", r.box(true), markup{"another one"}))
		}
		return elem(tag, r.box(true), in...)
	case "table":
		cell := elem("td", r.box(false), r.amid(r.text(depth-1, false, isPressed), false, isPressed)...)
		row := elem("tr", nil, elem("td", nil, markup{"1"}), cell, elem("td", r.box(false), markup{"end"}))
		return elem(tag, r.box(true), elem("tbody", nil, row))
	case "label", "p", "button":
		isLine = true
	case "span":
		isLine = isLine || r.IntN(3) > 0
	}
	return elem(tag, r.box(true), r.amid(r.text(depth-1, isLine, isPressed), isLine, isPressed)...)
}

// amid returns an element with others before and after it.
func (r randomPages) amid(p markup, isLine, isPressed bool) []markup {
	all := []markup{p}
	for range r.IntN(3) {
		others := []markup{
			{"text"}, elem("img", []string{"size-8", "shrink-0"}), elem("img", []string{"size-8", "shrink-0"}),
			elem("span", r.box(false), markup{"3 days"}), elem("b", nil, markup{"bold"}),
		}
		if !isLine {
			others[4] = elem("div", r.box(true), markup{"a few words"})
		}
		if !isPressed {
			others = append(others, elem("button", []string{"px-2"}, markup{"Go"}), elem("input", []string{"w-10"}))
		}
		if other := oneOf(r, others); r.IntN(2) == 0 {
			all = append(all, other)
		} else {
			all = append([]markup{other}, all...)
		}
	}
	return all
}

// scrolling returns a page with something that is to stick, so many elements deep, and
// with a long text next to it.
func (r randomPages) scrolling(depth int) markup {
	const (
		displays = `flex flex flex flex grid grid inline-flex inline-grid block inline-block flow-root contents inline md:flex lg:block sm:grid md:inline-block`
		insides  = `flex-col flex-col flex-col flex-col flex-row flex-wrap items-start items-start items-center items-end items-stretch items-baseline
			md:flex-row lg:flex-col md:items-start sm:items-stretch gap-2 grid-rows-[auto_1fr] grid-rows-1 grid-rows-2 grid-rows-[4rem_1fr] grid-rows-none
			grid-rows-[minmax(0,1fr)] auto-rows-fr auto-rows-min auto-rows-auto grid-cols-2 place-items-start place-items-center`
		heights = `h-screen h-screen h-full h-full h-64 h-auto h-fit h-1/2 h-[50vh] min-h-screen min-h-screen min-h-screen min-h-0 min-h-full max-h-screen
			max-h-screen max-h-96 max-h-full max-h-none max-h-fit size-full md:h-screen lg:h-64 md:h-auto lg:max-h-screen sm:h-full max-h-[80vh] md:max-h-none`
		overflows = `overflow-hidden overflow-hidden overflow-hidden overflow-auto overflow-auto overflow-x-auto overflow-x-auto overflow-x-hidden
			overflow-x-hidden overflow-y-auto overflow-y-auto overflow-y-scroll overflow-scroll overflow-clip overflow-x-clip overflow-y-hidden overflow-y-clip
			overflow-visible overflow-y-visible md:overflow-hidden md:overflow-auto lg:overflow-visible sm:overflow-x-auto lg:overflow-clip`
		items = `flex-1 flex-1 flex-1 flex-1 flex-auto flex-none flex-initial grow shrink-0 shrink-0 basis-0 basis-64 basis-full basis-1/2 basis-auto self-start
			self-start self-stretch self-center self-end md:flex-1 lg:shrink-0 md:self-start row-span-2 col-span-2`
		others = `p-4 border rounded-lg w-full w-64 max-w-xs min-w-0 float-left float-right aspect-video aspect-square aspect-auto @container text-sm bg-white
			space-y-2 divide-y shadow`
	)
	without := func(classes []string, re string) []string {
		return slices.DeleteFunc(classes, regexp.MustCompile(re).MatchString)
	}
	next := func() []string { // what can be next to it. With a height by what is around it, it can make that scroll, and next to something that scrolls Check says nothing
		classes := r.mixed(r.some(50, displays), r.some(30, insides), r.some(30, heights), r.some(30, overflows), r.some(35, items), r.some(25, others))
		return without(classes, `-full$|/2$|^aspect-|overflow-(?:[xy]-)?(?:auto|scroll)$`)
	}
	box := func() []string {
		position := r.some(10, "relative relative relative absolute fixed md:absolute")
		if position != nil {
			position = append(position, r.some(60, "top-0 top-0 inset-0 inset-x-0 inset-y-0 bottom-0 top-full left-0")...)
		}
		return r.mixed(r.some(50, displays), r.some(45, insides), r.some(20, insides), r.some(25, heights), r.some(8, heights), r.some(30, overflows), r.some(5, overflows),
			r.some(35, items), r.some(25, others), position)
	}
	var in func(depth int) markup
	in = func(depth int) markup {
		if depth == 0 {
			how, side := r.some(100, "sticky sticky sticky sticky md:sticky lg:sticky")[0], r.pick("top-0 top-0 top-4 top-16 bottom-0 bottom-0 bottom-4 inset-y-0")
			text := elem("p", []string{"h-[3000px]", "shrink-0"}, markup{"a long text"})
			it := elem(r.pick("div div header h2 nav p a span")+" data-target", r.mixed([]string{how, side, "h-10", "shrink-0"}, r.some(40, "z-10 bg-white p-4 self-start border-b flex lg:static w-full")), markup{"Name"})
			all := []markup{it, text}
			if strings.HasPrefix(side, "bottom") {
				all = []markup{text, it}
			}
			return elem("div", r.mixed(r.some(20, "p-2 space-y-4 relative bg-white rounded border w-full block")), all...)
		}
		switch tag := r.pick("div div div div div div main section article ul table fieldset details label dialog li td"); tag {
		case "ul":
			return elem(tag, box(), elem("li", box(), in(depth-1)))
		case "table", "td":
			row := elem("tr", nil, elem("td", box(), in(depth-1)))
			if tag == "td" {
				return elem("table", nil, row)
			}
			return elem(tag, box(), elem("tbody", nil, row))
		case "details": // what is in one is no item of it
			return elem(tag+" open", without(box(), `flex|grid`), in(depth-1))
		case "dialog": // a script can open one so that it is no higher than the screen. So Check says nothing about it
			return elem(tag+" open", without(box(), `overflow`), in(depth-1))
		case "li":
			return elem("ul", nil, elem(tag, box(), in(depth-1)))
		default:
			all := []markup{in(depth - 1)}
			if r.IntN(3) == 0 {
				all = append(all, elem(r.pick("div p aside footer"), next(), markup{"more"}))
			}
			if r.IntN(4) == 0 {
				all = append([]markup{elem(r.pick("div p aside header"), next(), markup{"before"})}, all...)
			}
			return elem(tag, box(), all...)
		}
	}
	page := r.mixed(r.some(50, "min-h-screen min-h-screen h-full h-screen bg-white antialiased overflow-x-hidden overflow-x-hidden overflow-hidden"), r.some(30, "flex flex-col overflow-x-hidden grid"), r.some(20, "flex-col"))
	return elem("html", r.some(30, "h-full h-full overflow-x-hidden bg-gray-50 min-h-full"), elem("body", page, in(depth)))
}

// hovered returns something that is hidden until the mouse gets there.
func (r randomPages) hovered() markup {
	const (
		hides = "opacity-0 opacity-0 opacity-0 opacity-0 opacity-0 hidden hidden invisible pointer-events-none md:opacity-0 max-md:opacity-0 sm:hidden md:invisible max-sm:hidden"
		shows = `group-hover:opacity-100 group-hover:opacity-100 group-hover:opacity-100 group-hover:block group-hover:flex group-hover:inline-flex
			group-hover:visible group-hover:pointer-events-auto hover:opacity-100 peer-hover:opacity-100 md:group-hover:opacity-100
			group-hover:opacity-50 hover:visible hover:flex group-hover:grid`
		others = `group-focus-within:opacity-100 focus:opacity-100 focus-visible:opacity-100 focus-within:opacity-100 active:opacity-100
			md:opacity-100 opacity-100 opacity-50 md:visible max-md:opacity-100 disabled:opacity-100 group-active:opacity-100
			[@media(hover:none)]:opacity-100 group-hover:pointer-events-none focus:visible group-focus:opacity-100 peer-focus:opacity-100
			focus:pointer-events-auto group-focus-within:flex sm:block md:block group-hover:opacity-0 focus-visible:outline-2 focus-visible:block
			hover:pointer-events-auto group-focus-within:visible aria-expanded:opacity-100 data-[open]:flex`
		looks = "absolute right-2 transition-opacity duration-200 rounded p-1 text-sm flex inline-flex text-red-600 hover:text-red-700 items-center bg-white ml-auto"
	)
	classes := r.mixed([]string{r.pick(hides), r.pick(shows)}, r.some(25, hides), r.some(25, shows), r.some(30, others), r.some(10, others), r.some(50, looks), r.some(30, looks))
	name, group := markup{"Name"}, []string{"group"}
	if r.IntN(3) == 0 {
		name = elem(`a href="/z"`, []string{"peer"}, name)
	} else {
		for i, class := range classes {
			classes[i] = strings.Replace(class, "peer-", "group-", 1)
		}
	}
	if r.IntN(6) == 0 {
		group[0] = "group/item"
		for i, class := range classes {
			classes[i] = regexp.MustCompile(`group-(hover|focus-within|focus|active):`).ReplaceAllString(class, "group-$1/item:")
		}
	}
	target := oneOf(r, []markup{
		elem("button", classes, markup{"Delete"}), elem("button", classes, markup{"Delete"}), elem("button", classes, markup{"Delete"}),
		elem(`a href="/x"`, classes, markup{"More"}), elem(`input type="checkbox"`, classes),
		elem("div", classes, elem("button", nil, markup{"Edit"}), elem(`a href="/y"`, nil, markup{"Open"})),
		elem("span", classes, elem("button", r.some(50, "p-1 rounded text-sm opacity-50 hover:opacity-100 focus:opacity-100"), markup{"Edit"})),
	})
	around := strings.Fields(oneOf(r, []string{"", "", "", "", "", "", "", "md:hidden", "lg:hidden", "max-md:hidden", "hidden md:flex", "opacity-0 md:opacity-100", "invisible lg:visible"}))
	return elem("main", around, elem("div", append(group, r.some(40, "flex relative rounded p-2 items-center")...), name, target))
}

// focused returns something that the keyboard gets to, without the browser's outline.
func (r randomPages) focused() markup {
	const (
		hides = `focus:outline-none focus:outline-none focus:outline-none outline-none outline-none focus-visible:outline-none focus:outline-hidden
			outline-hidden focus-visible:outline-hidden outline-0 focus:outline-0 hover:outline-none`
		shows = `focus:ring-2 focus:ring-blue-500 focus-visible:ring-2 focus:ring-0 focus:border-blue-500 focus:bg-gray-100 focus:underline
			focus:text-white focus-visible:outline-2 focus-visible:outline focus:outline-2 focus:outline focus-visible:outline-blue-500
			focus:outline-offset-2 focus:shadow-lg focus:shadow-none focus:z-10 focus:border-transparent focus:opacity-100 focus:ring-offset-2
			focus:ring-transparent md:focus:ring-2 hover:focus:ring-2 active:focus:ring-2 focus-visible:outline-dashed focus:outline-solid
			focus:scale-105 focus-visible:outline-4 focus:outline-transparent focus-within:ring-2 focus:transition focus:ring-1 focus:ring-inset
			focus:font-bold`
		looks = `rounded bg-blue-600 text-white px-4 py-2 hover:bg-blue-700 border border-gray-300 shadow ring-1 ring-gray-300 outline-2 outline
			outline-blue-500 outline-offset-2 text-sm font-medium transition active:bg-blue-800 disabled:opacity-50 opacity-0 hover:underline
			hover:outline-2 hover:ring-2 md:px-6 outline-dashed outline-transparent`
	)
	classes := r.mixed([]string{r.pick(hides)}, r.some(15, hides), r.some(45, shows), r.some(15, shows), r.some(60, looks), r.some(60, looks), r.some(60, looks))
	target := oneOf(r, []markup{
		elem("button", classes, markup{"Save"}), elem("button", classes, markup{"Save"}), elem("button", classes, markup{"Save"}),
		elem(`a href="/x"`, classes, markup{"More"}), elem(`input type="`+r.pick("checkbox radio range file color submit")+`"`, classes),
		elem("select", classes, elem("option", nil, markup{"1"})), elem("details", nil, elem("summary", classes, markup{"More"}), markup{"text"}),
	})
	return elem("main", nil, elem("div", r.some(12, "focus-within:ring-2 group focus-within:bg-white p-4 rounded has-[:focus]:ring-2"), target))
}

// field returns a form field with classes for what a browser draws around or in one.
func (r randomPages) field() markup {
	const (
		colors = `border-gray-300 border-red-500 ring-blue-500 text-blue-600 text-red-500 bg-red-500 focus:border-blue-500 focus:ring-blue-500
			focus:text-blue-600 border-current ring-current bg-current outline-current shadow-current outline-blue-500 border-t-red-500
			border-x-blue-500 border-transparent ring-offset-red-500 checked:bg-blue-600 checked:border-blue-600 placeholder:text-red-500`
		looks = `border border-2 border-t border-b-2 border-0 border-dashed ring-1 ring-2 ring-4 focus:ring-2 focus:border-2 focus:border outline outline-2
			focus:outline-2 focus:outline outline-dashed focus:outline-none appearance-none accent-red-500 ring-inset ring-offset-2 shadow shadow-md
			shadow-none ring-0 drop-shadow-md focus:shadow-lg`
		others = `rounded rounded-md rounded-full w-full h-4 w-4 p-2 px-3 py-2 block mt-1 text-sm font-bold bg-white bg-gray-100 cursor-pointer
			opacity-50 disabled:opacity-50 size-5 focus:bg-white m-2 underline italic`
	)
	classes := r.mixed([]string{r.pick(colors)}, r.some(60, colors), r.some(30, colors), r.some(35, looks), r.some(15, looks), r.some(60, others), r.some(40, others))
	switch tag := r.pick("input input text checkbox checkbox checkbox radio email date select textarea"); tag {
	case "input":
		return elem(`input value="a text"`, classes)
	case "textarea":
		return elem(tag, classes, markup{"a text"})
	case "select":
		return elem(tag, classes, elem("option", nil, markup{"1"}))
	case "checkbox", "radio":
		return elem(`input type="`+tag+`"`+oneOf(r, []string{"", " checked"}), classes)
	default:
		return elem(`input value="a text" type="`+tag+`"`, classes)
	}
}

var shadeRe = regexp.MustCompile(`-(?:50|[1-9]00|950)$`)

// sample has many of Tailwind's classes.
type sample struct {
	all  []string
	css  string              // the stylesheet for them
	with map[string][]string // those that set a property
	*values
}

func (r randomPages) sample(t *testing.T) sample {
	var all []string
	for _, class := range r.allClasses(t) {
		if !shadeRe.MatchString(class) || strings.HasSuffix(class, "-red-500") { // most are colors
			all = append(all, class)
		}
	}
	r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	all = append(all[:1200], strings.Fields(`w-[3px] m-[3px] px-[3px] inset-x-[3px] text-[13px] text-[red] border-[3px] border-[red] border-t-[3px]
		[color:red] [padding:2px] [padding-left:2px] [border-style:dotted] [box-shadow:none] [transition-property:opacity] [line-height:2] [--x:1]
		rotate-[3deg] skew-x-[3deg] blur-[3px] shadow-[0_0_3px_red] bg-[red] bg-[length:10px] bg-[url(/a.png)] bg-black/50 grid-cols-[1fr_auto]
		leading-[3] ring-[3px] decoration-[3px] decoration-[red] outline-[red] space-y-[3px] divide-x-[3px] duration-[2s] content-['x']
		flex-[2] rounded-tl-[3px] line-clamp-[3] scroll-m-[3px] transform-[rotate(3deg)] filter-[blur(3px)] backdrop-filter-[blur(3px)]
		shadow-(--x) bg-(--x) text-(color:--x) p-(--x) inset-shadow-sm/50 drop-shadow-lg/50 inset-ring-[3px] mask-[url(/a.png)] mask-t-from-[3px]`)...)
	css := r.build(t, []markup{elem("div", all)})
	v, err := (&checker{missing: &missing{version: r.version}}).values(css, all)
	if err != nil {
		t.Fatal(err)
	}
	all = slices.DeleteFunc(all, func(class string) bool { return len(v.classes[class].sets) == 0 })
	with := map[string][]string{}
	for _, class := range all {
		for _, d := range v.classes[class].sets {
			with[d.Prop] = append(with[d.Prop], class)
		}
	}
	return sample{all, css, with, v}
}

// lists returns lists of classes, many of which set the same properties, and the stylesheet
// for all of them.
func (r randomPages) lists(t *testing.T, count int) (lists [][]string, css string) {
	from := r.sample(t)
	for range count {
		list := []string{oneOf(r, from.all)}
		for range 1 + r.IntN(4) {
			next := oneOf(r, from.all)
			if r.IntN(5) > 0 {
				next = oneOf(r, from.with[oneOf(r, from.classes[oneOf(r, list)].sets).Prop])
			}
			if !slices.Contains(list, next) {
				list = append(list, next)
			}
		}
		lists = append(lists, list)
	}
	return lists, from.css
}

// own returns elements with classes of Tailwind and one of the project's own, and a rule for
// each of these: .own0 for the first one, .own1 for the second.
func (r randomPages) own(t *testing.T, count int) (pages []markup, rules []string) {
	declarations := strings.Split(strings.Join(strings.Fields(`margin: 0; margin: 1rem 2rem; margin-left: auto; margin-inline: auto; margin-block: 0;
		padding: 0; padding: 1px 2px 3px; padding-top: 0; padding-inline: 1rem; padding-block-start: 1rem; border: none; border: 0; border: 1px solid red;
		border-top: 2px solid; border-color: red; border-width: 2px; border-style: dashed; border-bottom-color: blue; border-radius: 4px; border-radius: 0;
		border-top-left-radius: 9px; border-start-start-radius: 9px; border-collapse: collapse; border-spacing: 2px; font: inherit; font: 700 14px/1.5 sans-serif;
		font-size: 14px; font-weight: 700; font-family: serif; font-style: italic; line-height: 1.2; letter-spacing: 1px; color: inherit; color: red;
		background: none; background: red; background: url(/b.png) no-repeat; background-color: red; background-image: none; background-size: cover;
		background-position: center; display: flex; display: block; display: none; flex: 1; flex: none; flex-direction: column; flex-flow: row wrap; flex-grow: 1;
		inset: 0; top: 0; left: 0; inset-inline: 0; position: relative; position: absolute; float: left; z-index: 1; order: 1; list-style: none;
		list-style-type: square; text-decoration: none; text-decoration: underline; text-decoration-color: red; text-transform: uppercase; text-align: center;
		text-shadow: none; text-indent: 1rem; white-space: nowrap; word-break: break-all; overflow-wrap: anywhere; hyphens: none; vertical-align: top;
		outline: none; outline: 2px solid red; outline-offset: 1px; outline-color: red; transition: all .2s; transition: none; transition: opacity .3s ease-in;
		transition-duration: 1s; animation: none; transform: none; transform: rotate(3deg); transform-origin: top; translate: 1px 2px; rotate: 3deg; scale: 2;
		box-shadow: none; box-shadow: 0 0 3px red; width: 100%; width: auto; max-width: 80ch; min-width: 0; height: auto; min-height: 100%; aspect-ratio: 1;
		box-sizing: content-box; overflow: hidden; overflow-x: auto; overscroll-behavior: none; gap: 1rem; row-gap: 1rem; columns: 2; column-gap: 0;
		grid-template-columns: 1fr 1fr; grid-column: 1 / 3; grid-area: 1 / 2; grid-row-start: 2; align-items: center; justify-content: center; place-items: center;
		place-content: start; align-self: end; justify-self: end; place-self: center; opacity: .5; visibility: hidden; filter: none; filter: blur(2px);
		backdrop-filter: none; mix-blend-mode: multiply; isolation: isolate; cursor: pointer; pointer-events: none; user-select: none; appearance: none;
		resize: none; object-fit: cover; fill: red; stroke: red; stroke-width: 2; accent-color: red; caret-color: red; will-change: auto; touch-action: none;
		scroll-margin: 1rem; scroll-padding-top: 1rem; scroll-behavior: smooth; scroll-snap-type: x mandatory; table-layout: fixed; mask: none; mask-image: none;
		clip-path: none; contain: layout; content: none; all: unset; all: revert`), " "), "; ")
	from := r.sample(t)
	props := slices.Sorted(maps.Keys(from.with))
	for i := range count {
		var sets []string
		for range 1 + r.IntN(3) {
			sets = append(sets, oneOf(r, declarations))
		}
		var classes []string
		for range 1 + r.IntN(5) {
			prop, _, _ := strings.Cut(oneOf(r, sets), ":")
			class := oneOf(r, from.all)
			if start, _, _ := strings.Cut(prop, "-"); r.IntN(8) > 0 { // border-color is near border, and margin near margin-top
				near := slices.DeleteFunc(slices.Clone(props), func(name string) bool { return name != start && !strings.HasPrefix(name, start+"-") })
				if len(near) > 0 {
					class = oneOf(r, from.with[oneOf(r, near)])
				}
			}
			if !slices.Contains(classes, class) {
				classes = append(classes, class)
			}
		}
		name := "own" + strconv.Itoa(i)
		pages = append(pages, elem(r.pick("div div div p a ul button input img h1"), append(classes, name), markup{"text", "<b>two</b>"}))
		rules = append(rules, "."+name+" { "+strings.Join(sets, "; ")+" }")
	}
	return pages, rules
}

// allClasses returns the classes that Tailwind has without a config.
func (r randomPages) allClasses(t *testing.T) []string {
	if r.version == 3 {
		cfg, err := tailwind.ResolveConfig(nil)
		if err != nil {
			t.Fatal(err)
		}
		return tailwind.NewContext(cfg).ClassList()
	}
	compiled, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return compiled.ClassList()
}

// themed returns the stylesheet and the config of a project with a dark theme, or with one that
// is always dark. isOnPage says that a page chooses it, and not the system.
func (r randomPages) themed() (out randomPages, isOnPage bool) {
	mark := oneOf(r, []string{"", "", ".dark", ".dark", ".dark", `[data-theme="dark"]`})
	out, isOnPage = r, mark != ""
	inDark := func(selector, sets string) string {
		if mark == "" {
			return "@media (prefers-color-scheme: dark) { " + selector + " { " + sets + " } }\n"
		}
		if selector == ":root" {
			return mark + " { " + sets + " }\n"
		}
		return mark + " " + selector + " { " + sets + " }\n"
	}
	var css strings.Builder
	light, dark := "--paper: #fff; --ink: #18181b; --panel: #f4f4f5;", "--paper: #09090b; --ink: #fafafa; --panel: rgb(39 39 42 / 0.6);"
	if r.IntN(3) == 0 { // always dark
		light = dark
		dark = ""
	}
	css.WriteString(":root { " + light + " }\n")
	if dark != "" {
		css.WriteString(inDark(":root", dark))
	}
	if r.version == 4 {
		inline := r.pick("inline inline static")
		css.WriteString("@theme " + inline + " { --color-paper: var(--paper); --color-ink: var(--ink); --color-panel: var(--panel); --color-night: #101018; --color-snow: oklch(98% 0.01 280); }\n")
		switch {
		case mark == ".dark" && r.IntN(2) == 0:
			css.WriteString("@custom-variant dark (&:is(.dark *));\n")
		case mark != "":
			css.WriteString("@custom-variant dark (&:where(" + mark + ", " + mark + " *));\n")
		}
	} else {
		how := "'media'"
		switch {
		case mark == ".dark":
			how = oneOf(r, []string{"'class'", "'selector'"})
		case mark != "":
			how = oneOf(r, []string{"['class', '" + mark + "']", "['selector', '" + mark + "']"})
		}
		out.config = "module.exports = { content: ['./pages/*.html'], darkMode: " + how + `, theme: { extend: { colors: {
			paper: 'var(--paper)', ink: 'var(--ink)', panel: 'var(--panel)', night: '#101018', snow: 'hsl(240 60% 98%)' } } } }`
	}
	rules := []string{
		"body { @apply bg-paper text-ink; }\n", "body { @apply bg-paper text-ink; }\n", "body { color: var(--ink); background: var(--paper); }\n",
		"html { color: var(--ink); background-color: var(--paper); }\n", "body { @apply bg-white text-gray-900 dark:bg-gray-950 dark:text-white; }\n",
		"body { color: #e5e7eb; background-color: #030712; }\n", "html, body { background: #0a0a0a; color: rgb(237 237 237); }\n",
		":root { color: rgba(255, 255, 255, 0.87); background-color: #242424; }\n", "body { color: #111827; }\n" + inDark("body", "color: #f9fafb; background: #111827;"), "", "",
	}
	base := oneOf(r, rules)
	if r.IntN(3) > 0 {
		base = "@layer base {\n" + base + "}\n"
	}
	css.WriteString(base)
	field := oneOf(r, []string{
		".field { @apply border bg-transparent text-white; }\n", ".field { @apply border bg-panel text-ink; }\n", ".field { background: #1f2937; color: #fff; }\n",
		".field { @apply bg-white text-gray-900 dark:bg-gray-800 dark:text-gray-100; }\n", ".field { background: transparent; }\n" + inDark(".field", "background: rgb(255 255 255 / 0.05);"),
		".field { color: inherit; }\n.field:hover { color: white; }\n",
	})
	if r.IntN(3) > 0 {
		field = "@layer components {\n" + field + "}\n"
	}
	css.WriteString(field)
	if r.IntN(6) == 0 {
		css.WriteString(oneOf(r, []string{
			"select { background-color: #111827; }\n", "option { color: black; }\n", "select option { background: #1f2937; color: white; }\n", "option { background-color: var(--paper); }\n",
			"input, select { @apply text-ink; }\n", inDark("select", "background-color: #1f2937;"), inDark("option", "background-color: #1f2937;"), inDark(".field option", "color: #000;"),
		}))
	}
	out.css = css.String()
	return out, isOnPage
}

var someTagRe = regexp.MustCompile(`^<\w+`)

// dark returns a page with lists and date fields.
func (r randomPages) dark() markup {
	texts := `text-white text-white text-white text-gray-100 text-gray-200 text-gray-300 text-gray-400 text-gray-500 text-gray-900 text-black text-white/80 text-white/50
		text-inherit text-current text-ink text-ink text-snow text-night text-amber-200 text-sky-100 text-red-500 text-[#eee] text-[color:var(--ink)]
		dark:text-white dark:text-white dark:text-gray-200 dark:text-gray-500 dark:text-black dark:text-snow dark:text-[#ddd] hover:text-white md:text-white focus:text-black`
	backs := `bg-transparent bg-transparent bg-transparent bg-white bg-black bg-gray-950 bg-gray-900 bg-gray-800/50 bg-white/5 bg-white/5 bg-white/10 bg-white/20 bg-black/20
		bg-black/60 bg-paper bg-panel bg-night bg-night/60 bg-snow bg-gray-50 bg-blue-600 bg-indigo-500/15 bg-inherit bg-none bg-[#111827]
		dark:bg-gray-800 dark:bg-gray-900 dark:bg-white/10 dark:bg-white/5 dark:bg-transparent dark:bg-white dark:bg-night dark:bg-[#1a1a1a] hover:bg-gray-700 md:bg-gray-900`
	others := "p-2 rounded border border-gray-300 dark:border-gray-700 w-full text-sm shadow-sm focus:ring-2 appearance-none focus:outline-none field field"
	if r.version == 3 {
		texts += " text-opacity-50 text-opacity-10"
		backs += " bg-opacity-10 bg-opacity-10 bg-opacity-50 dark:bg-opacity-20"
	}
	look := func(percent int) []string {
		return r.mixed(r.some(percent, texts), r.some(percent/3, texts), r.some(percent, backs), r.some(percent/3, backs))
	}
	field := func() markup {
		classes := r.mixed(look(70), r.some(60, others), r.some(30, others))
		fixed := oneOf(r, []string{"", "", "", "", "", "", "", " disabled", " readonly", ` disabled=""`, ` readonly="readonly"`})
		switch r.IntN(6) {
		case 0:
			return elem(`input type="`+r.pick("date date datetime-local time month week")+`"`+fixed, classes)
		case 1:
			return elem(r.pick("input textarea")+fixed, classes)
		}
		var options []markup
		for i := range 1 + r.IntN(3) {
			var own []string
			if r.IntN(6) == 0 {
				own = look(60)
			}
			options = append(options, elem("option", own, markup{strconv.Itoa(i)}))
		}
		if r.IntN(12) == 0 {
			options = []markup{elem(`optgroup label="A"`, look(20), options...)}
		}
		return elem("select"+fixed, classes, options...)
	}
	var in []markup
	for range 1 + r.IntN(3) {
		some := []markup{field()}
		for range r.IntN(3) {
			around := oneOf(r, []string{"div", "div", "div", "section", "main", "fieldset", "dialog open", "div popover"})
			some = []markup{elem(around, r.mixed(look(20), r.some(50, others)), some...)}
		}
		in = append(in, some...)
	}
	page := elem("html", look(15), elem("body", look(35), in...))
	inDialog := "" // how the line starts that ends it
	for i, line := range page {
		start := line[:len(line)-len(strings.TrimLeft(line, "\t"))]
		tag := someTagRe.FindString(line[len(start):])
		if inDialog == "" && (strings.Contains(line, "<dialog") || strings.Contains(line, " popover")) {
			inDialog = start + "</"
		}
		if inDialog != "" && strings.HasPrefix(line, inDialog) {
			inDialog = ""
		}
		if tag != "" && tag != "<option" && tag != "<optgroup" && (inDialog != "" || slices.Contains([]string{"<select", "<input", "<textarea", "<body"}, tag)) {
			page[i] = fmt.Sprintf(`%s%s data-n="%d"%s`, start, tag, i+1, line[len(start)+len(tag):])
		}
	}
	return page
}
