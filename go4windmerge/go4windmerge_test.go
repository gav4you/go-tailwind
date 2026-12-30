package go4windmerge_test

import (
	"fmt"
	"go/build"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/lightningcss"
)

// stylesheet returns what Tailwind makes for some classes. The input says which
// version it is for.
func stylesheet(t testing.TB, input string, classes ...string) string {
	t.Helper()
	dir := t.TempDir()
	o := go4wind.Options{Dir: dir, Input: filepath.Join(dir, "input.css"), Candidates: strings.Fields(strings.Join(classes, " "))}
	for name, text := range map[string]string{
		"input.css":  input,
		"daisyui.js": `module.exports = { plugins: [require("daisyui")] }`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	res, err := go4wind.Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return res.CSS
}

// minified returns a stylesheet as Tailwind 4 minifies it, and Next.js.
func minified(t testing.TB, css string) string {
	t.Helper()
	css, err := lightningcss.Optimize(css, true, lightningcss.Browsers{})
	if err != nil {
		t.Fatal(err)
	}
	return css
}

const (
	tailwind3 = "@tailwind base; @tailwind components; @tailwind utilities;"
	tailwind4 = `@import "tailwindcss" source(none);`
)

// A list is a list of classes and what is left of it. Without a second one, all
// is left.
type list [2]string

// checkLists merges each list with the stylesheet for all their classes, as it is
// and minified.
func checkLists(t *testing.T, input string, lists []list) {
	t.Helper()
	var all []string
	for _, l := range lists {
		all = append(all, l[0])
	}
	css := stylesheet(t, input, all...)
	for _, css := range []string{css, minified(t, css)} {
		m := go4windmerge.New(css)
		for _, l := range lists {
			want := l[1]
			if want == "" {
				want = l[0]
			}
			if got := m.Merge(l[0]); got != want {
				t.Errorf("%q became %q, want %q", l[0], got, want)
			}
			if got := m.Merge(strings.Fields(l[0])...); got != want {
				t.Errorf("%q, one by one, became %q, want %q", l[0], got, want)
			}
		}
	}
}

// both are lists that are the same for Tailwind 3 and 4.
var both = []list{
	{"p-2 p-4", "p-4"},
	{"p-4 p-2", "p-2"},
	{"p-[3px] p-2", "p-2"},
	{"p-2 p-[3px]", "p-[3px]"},
	{"text-lg font-bold [font:12px_serif]", "[font:12px_serif]"},
	{"[font:12px_serif] text-lg"},

	// A class goes when later ones set all its sides, alone or together.
	{"px-2 p-4", "p-4"},
	{"p-4 px-2"},
	{"p-4 px-2 py-1", "px-2 py-1"},
	{"p-4 px-2 pt-1"},
	{"p-4 px-2 pt-1 pb-3", "px-2 pt-1 pb-3"},
	{"px-4 pl-8"},
	{"pl-8 px-4", "px-4"},
	{"px-2 pl-4 pr-6", "pl-4 pr-6"},
	{"m-4 -m-2", "-m-2"},
	{"mx-2 mx-auto", "mx-auto"},
	{"m-2 p-2"},
	{"inset-0 top-4"},
	{"top-4 inset-0", "inset-0"},
	{"inset-x-0 left-4 right-4", "left-4 right-4"},
	{"rounded-md rounded-t-none"},
	{"rounded-t-md rounded-md", "rounded-md"},
	{"rounded-tl-md rounded-t-lg", "rounded-t-lg"},
	{"rounded-lg rounded-t-md rounded-b-none", "rounded-t-md rounded-b-none"},
	{"border border-b-4"},
	{"border-b-4 border", "border"},
	{"border-2 border-dashed border-red-500"},
	{"border-red-500 border-2 border-blue-500", "border-2 border-blue-500"},
	{"w-4 h-4 size-6", "size-6"},
	{"size-6 w-4"},
	{"size-6 w-4 h-4", "w-4 h-4"},
	{"gap-2 gap-x-4"},
	{"gap-x-4 gap-2", "gap-2"},
	{"overflow-hidden overflow-x-auto"},
	{"overflow-x-auto overflow-hidden", "overflow-hidden"},

	// The left side can be the first or the last one, whatever the page says.
	{"pl-4 ps-2"},
	{"ps-2 pl-4"},
	{"ps-2 px-4", "px-4"},
	{"pl-4 pr-4 ps-2 pe-2", "ps-2 pe-2"},

	// The same property under other conditions is another thing.
	{"p-4 hover:p-2"},
	{"hover:p-2 p-4"},
	{"hover:p-2 hover:p-4", "hover:p-4"},
	{"md:p-2 lg:p-4"},
	{"md:hover:p-2 hover:md:p-4", "hover:md:p-4"},
	{"focus:hover:p-2 hover:focus:p-4", "hover:focus:p-4"},
	{"dark:p-2 p-4"},
	{"dark:p-2 dark:p-4", "dark:p-4"},
	{"group-hover:p-2 group-hover:p-4", "group-hover:p-4"},
	{"group-hover:p-2 peer-hover:p-4"},
	{"group-hover:p-2 hover:p-4"},
	{"peer-checked:p-2 peer-checked:p-4", "peer-checked:p-4"},
	{"data-[state=open]:p-2 data-[state=closed]:p-4"},
	{"data-[state=open]:p-2 data-[state=open]:p-4", "data-[state=open]:p-4"},
	{"before:p-2 p-4"},
	{"before:p-2 before:p-4", "before:p-4"},
	{"placeholder:text-red-500 placeholder:text-blue-500", "placeholder:text-blue-500"},
	{"[&>svg]:size-4 [&>svg]:size-6", "[&>svg]:size-6"},
	{"[&>svg]:size-4 [&>p]:size-6"},

	// Names that look alike and names that don't.
	{"text-red-500 text-lg"},
	{"text-red-500 text-lg text-blue-500", "text-lg text-blue-500"},
	{"text-sm text-lg", "text-lg"},
	{"text-center text-lg text-red-500"},
	{"bg-red-500 bg-center bg-cover"},
	{"bg-red-500 bg-blue-500/50", "bg-blue-500/50"},
	{"flex block", "block"},
	{"hidden md:flex"},
	{"hidden flex", "flex"},
	{"static absolute", "absolute"},
	{"font-bold font-mono"},
	{"font-bold font-medium", "font-medium"},
	{"flex-1 flex-col"},
	{"flex-1 grow-0"},
	{"grow-0 flex-1", "flex-1"},
	{"grid-cols-2 grid-cols-4 md:grid-cols-6", "grid-cols-4 md:grid-cols-6"},
	{"justify-center items-center"},
	{"items-center place-items-start", "place-items-start"},
	{"underline line-through", "line-through"},
	{"truncate whitespace-normal"},
	{"opacity-50 opacity-100", "opacity-100"},
	{"z-10 z-50", "z-50"},
	{"space-x-2 space-x-4", "space-x-4"},
	{"space-x-2 space-y-4"},
	{"divide-x divide-red-500"},
	{"list-disc list-decimal list-inside", "list-decimal list-inside"},

	// Classes that work together stay together.
	{"shadow-lg ring-2"},
	{"shadow-lg shadow-none", "shadow-none"},
	{"shadow-lg shadow-red-500"},
	{"shadow-red-500 shadow-lg"},
	{"ring-2 ring-red-500 ring-blue-500", "ring-2 ring-blue-500"},
	{"blur-sm brightness-50"},
	{"blur-sm blur-lg brightness-50", "blur-lg brightness-50"},
	{"translate-x-2 translate-y-2"},
	{"translate-x-2 -translate-x-4", "-translate-x-4"},
	{"rotate-45 scale-50"},
	{"rotate-45 rotate-90", "rotate-90"},
	{"scale-50 scale-x-75"},
	{"scale-x-75 scale-50", "scale-50"},
	{"border-4 border-dashed border", "border-dashed border"},
	{"border-4 border border-dashed", "border border-dashed"},
	{"from-red-500 via-blue-500 to-green-500"},
	{"from-red-500 to-green-500 from-blue-500", "to-green-500 from-blue-500"},
	{"via-red-500 via-blue-500", "via-blue-500"},
	{"tabular-nums slashed-zero"},
	{"tabular-nums proportional-nums", "proportional-nums"},
	{"touch-pan-x touch-pinch-zoom"},
	{"snap-x snap-mandatory"},

	// What comes with a class, such as the time of a transition, doesn't replace a
	// class that is only for that.
	{"transition duration-300"},
	{"duration-300 transition"},
	{"duration-300 transition-colors duration-500", "transition-colors duration-500"},
	{"transition transition-colors", "transition-colors"},
	{"transition transition-colors duration-300", "transition-colors duration-300"},
	{"transition duration-300 transition-colors ease-in", "duration-300 transition-colors ease-in"},
	{"transition transition-none", "transition-none"},
	{"text-sm leading-6"},
	{"text-sm leading-6 leading-8", "text-sm leading-8"},
	{"text-sm leading-6 text-lg/8", "text-lg/8"},
	{"text-sm text-lg leading-6", "text-lg leading-6"},
	// The line height of a size goes with it.
	{"text-sm text-[13px]", "text-[13px]"},
	{"text-sm/7 text-[13px]", "text-[13px]"},

	{"line-clamp-3 line-clamp-none", "line-clamp-none"},
	{"line-clamp-3 line-clamp-2", "line-clamp-2"},
	{"sr-only not-sr-only"},
	{"absolute w-4 sr-only", "sr-only"},
	{"focus:not-sr-only sr-only"},

	// The rest stays where it is. Of a class that is there twice, the last one does.
	{"mark p-2 js-open p-4 mark-2", "mark js-open p-4 mark-2"},
	{"peer p-2 group/item text-sm"},
	{"p-2 flex p-2", "flex p-2"},
	{"mark flex mark", "flex mark"},
	{"hover:unknown hover:p-2"},
}

func TestTailwind3(t *testing.T) {
	checkLists(t, tailwind3, both)
	checkLists(t, tailwind3, []list{
		{"!p-2 p-4"},
		{"!p-2 !p-4", "!p-4"},
		{"hover:!p-2 hover:!p-4", "hover:!p-4"},
		{"leading-6 text-sm", "text-sm"},
		{"bg-opacity-50 bg-red-500"},
		{"bg-red-500 bg-opacity-50"},
		{"outline-none outline outline-2", "outline outline-2"},
		{"outline outline-2 outline-none", "outline-none"},
		{"transform translate-x-2", "translate-x-2"},
		{"flex-shrink-0 shrink", "shrink"},
		{"bg-gradient-to-r bg-gradient-to-b", "bg-gradient-to-b"},
		{"bg-gradient-to-r from-red-500 to-blue-500 bg-none", "from-red-500 to-blue-500 bg-none"},
	})
}

func TestTailwind4(t *testing.T) {
	checkLists(t, tailwind4, both)
	checkLists(t, tailwind4, []list{
		{"p-2! p-4"},
		{"p-2! p-4!", "p-4!"},
		{"!p-2 p-4!", "p-4!"},
		{"px-(--space) px-4", "px-4"},
		{"px-4 px-(--space)", "px-(--space)"},
		// The line height of leading-6 counts, whatever the order.
		{"leading-6 text-sm"},
		{"text-sm/7 text-lg", "text-lg"},
		{"bg-linear-to-r bg-none", "bg-none"},
		{"bg-linear-to-r bg-radial", "bg-radial"},
		{"bg-linear-to-r from-red-500 to-blue-500 bg-none", "from-red-500 to-blue-500 bg-none"},
		{"bg-linear-to-r from-red-500 bg-radial to-blue-500", "from-red-500 bg-radial to-blue-500"},
		{"bg-red-500 bg-linear-to-r"},
		{"scale-3d scale-50"},
		{"scale-50 scale-3d"},
		{"scale-3d scale-50 scale-3d", "scale-50 scale-3d"},
		{"translate-z-4 translate-2"},
		{"translate-z-4 translate-x-2 translate-z-6", "translate-x-2 translate-z-6"},
		{"rotate-x-45 transform-none", "transform-none"},
		{"mask-t-from-50% mask-b-from-50%"},
		{"mask-t-from-50% mask-none", "mask-none"},
		{"inset-shadow-sm shadow-lg"},
		{"text-shadow-lg text-shadow-none", "text-shadow-none"},
		{"drop-shadow-lg drop-shadow-red-500 blur-sm"},
		{"drop-shadow-lg drop-shadow-red-500 blur-sm drop-shadow-xl", "drop-shadow-red-500 blur-sm drop-shadow-xl"},
		{"*:p-2 **:p-4"},
		{"*:p-2 *:p-4", "*:p-4"},
		{"not-hover:p-2 hover:p-4"},
		{"has-checked:p-2 p-4"},
		{"@md:p-2 @lg:p-4"},
		{"@md:p-2 @md:p-4", "@md:p-4"},
		{"supports-[display:grid]:p-2 p-4"},
		{"starting:opacity-0 opacity-100"},
	})
}

// Tailwind's plugin for long texts, and go4wind/typography.css in place of it.
func TestTypographyClasses(t *testing.T) {
	for _, from := range []string{`@plugin "@tailwindcss/typography";`, `@import "go4wind/typography.css";`} {
		checkLists(t, tailwind4+from, []list{
			{"prose prose-lg dark:prose-invert"},
			{"prose-lg prose"},
			{"prose-sm prose-lg", "prose-lg"},
			{"prose-lg prose-sm", "prose-sm"},
			{"prose-xl prose-base prose-2xl", "prose-2xl"},
			{"prose md:prose-lg lg:prose-xl md:prose-sm", "prose lg:prose-xl md:prose-sm"},
			{"prose prose-lg text-xl max-w-none text-red-500"},
			{"prose-red prose-blue", "prose-blue"},
			{"prose-slate prose-blue"},
			{"prose-blue prose-slate", "prose-slate"},
			{"prose-slate prose-invert"},
			{"[--tw-prose-links:red] prose-blue", "prose-blue"},
			{"prose-a:underline prose-headings:mt-0 prose-a:no-underline", "prose-headings:mt-0 prose-a:no-underline"},
		})
	}
}

// The classes of go4wind/extra.css, next to Tailwind's.
func TestExtraClasses(t *testing.T) {
	checkLists(t, tailwind4+`@import "go4wind/extra.css";`, []list{
		{"rounded-lg rounded-inherit", "rounded-inherit"},
		{"rounded-inherit rounded-t-lg"},
		{"rounded-t-lg rounded-inherit", "rounded-inherit"},
		{"size-4 h-inherit"},
		{"h-inherit size-4", "size-4"},
		{"p-4 pb-safe"},
		{"pb-safe px-safe p-4", "p-4"},
		{"pb-4 pb-safe-or-4", "pb-safe-or-4"},
		{"font-medium font-450", "font-450"},
		{"font-450 font-medium", "font-medium"},
		{"text-sm leading-6 leading-inherit", "text-sm leading-inherit"},
		{"shadow-md shadow-up-md", "shadow-up-md"},
		{"transition-colors duration-300 transition-fade", "duration-300 transition-fade"},
		{"grid-cols-3 grid-cols-auto-fill-64", "grid-cols-auto-fill-64"},
		{"col-span-2 row-start-3 grid-area-1/1", "grid-area-1/1"},
		{"grid-area-1/1 col-span-2"},
		{"grid-area-1/1 grid-area-2/2", "grid-area-2/2"},
		{"corner-t-bevel corner-squircle", "corner-squircle"},
		{"corner-squircle corner-t-bevel"},
		{"corner-tl-bevel corner-t-notch", "corner-t-notch"},
		{"text-stroke-2 text-stroke-red-500"},
		{"text-stroke-red-500 text-stroke-blue-500", "text-stroke-blue-500"},
		{"clear-icon:hidden clear-icon:block", "clear-icon:block"},
		{"hover-none:p-2 hover:p-4 hover-none:p-1", "hover:p-4 hover-none:p-1"},
	})
}

// The classes of an app's own, and its settings.
func TestOwnStyles(t *testing.T) {
	const own = `
		@layer components {
			.card { @apply p-4 rounded-lg bg-red-500; }
			.card-small { @apply p-2 rounded-md bg-blue-500; }
			.badge { padding: 2px; }
		}
		@layer utilities {
			.pad { padding: 7px; }
		}`
	lists := []list{
		{"card p-2"},
		{"p-2 card"},
		{"p-2 pad", "pad"},
		{"pad p-2", "p-2"},
	}
	t.Run("Tailwind 3", func(t *testing.T) {
		checkLists(t, tailwind3+own+".bare { padding: 3px }", append(lists, []list{
			// Its stylesheets have no layers, but the components come first. A utility
			// wins against those, and "bare" against the utilities.
			{"p-2 badge flex"},
			{"badge p-2", "p-2"},
			{"bare p-2", "p-2"},
			{"p-2 bare", "bare"},
			{"card card-small", "card-small"},
			{"card badge"},
		}...))
	})
	t.Run("Tailwind 4", func(t *testing.T) {
		const more = `
			.bare { padding: 3px }
			@utility tall { height: 99px; @apply p-4; }
			@utility both { padding: 5px; }
			.both { color: red }
			.bare .p-3 { margin: 0 }`
		checkLists(t, tailwind4+own+more, append(lists, []list{
			{"card card-small"},
			// A utility wins against this one, and loses against the next.
			{"badge p-2"},
			{"bare p-2"},
			{"p-2 bare"},
			{"h-4 tall"},
			{"tall h-4 p-2", "h-4 p-2"},
			// This one has a rule outside of the layer too, and the next only one for elements that have to be inside of another.
			{"both p-2"},
			{"p-3 p-2", "p-2"},
		}...))
	})
	t.Run("a prefix", func(t *testing.T) {
		checkLists(t, `@import "tailwindcss" prefix(tw) source(none);`, []list{
			{"tw:p-2 tw:p-4", "tw:p-4"},
			{"tw:hover:p-2 tw:p-4"},
			{"tw:shadow-lg tw:ring-2 tw:shadow-none", "tw:ring-2 tw:shadow-none"},
			{"tw:text-sm tw:leading-6 tw:text-red-500"},
			{"tw:text-sm tw:text-lg", "tw:text-lg"},
			{"p-2 tw:p-4"},
		})
	})
	t.Run("all important", func(t *testing.T) {
		checkLists(t, `@import "tailwindcss" important source(none);`, []list{
			{"p-2 p-4", "p-4"},
			{"p-2! p-4", "p-4"},
			{"leading-6 text-sm"},
		})
	})
	t.Run("a theme", func(t *testing.T) {
		checkLists(t, tailwind4+`@theme { --color-brand: #123; --text-tiny: 5px; --spacing-page: 3rem; }`, []list{
			{"bg-red-500 bg-brand", "bg-brand"},
			{"text-brand text-tiny"},
			{"text-sm text-brand text-red-500", "text-sm text-red-500"},
			{"px-page p-4", "p-4"},
		})
	})
}

// daisyUI has components of the same kind, such as the colors of a button.
func TestDaisyUI(t *testing.T) {
	lists := []list{
		{"btn btn-primary btn-secondary", "btn btn-secondary"},
		{"btn btn-sm btn-lg", "btn btn-lg"},
		{"btn btn-primary btn-sm"},
		{"w-full loading loading-lg flex"},
		{"grid rounded-box"},
		{"btn p-4 bg-red-500"},
		{"p-4 bg-red-500 btn"},
		{"badge badge-info badge-error", "badge badge-error"},
		{"rounded-box rounded-lg", "rounded-lg"},
		{"card card-body p-4"},
		{"alert alert-info alert-success", "alert alert-success"},
	}
	lists5 := append(slices.Clone(lists), []list{
		{"list-row list-col-grow list-col-wrap"},
		{"input input-sm input-lg", "input input-lg"},
		{"loading loading-spinner loading-dots", "loading loading-dots"},
	}...)
	t.Run("5", func(t *testing.T) {
		checkLists(t, tailwind4+`@plugin "daisyui";`, lists5)
	})
	t.Run("5, corrected", func(t *testing.T) {
		const own = `@layer components { .card { margin: 1px } .old-red { color: red } .old-blue { color: blue } }`
		checkLists(t, tailwind4+`@import "go4wind/fixes.css"; @plugin "daisyui"; @plugin "@tailwindcss/typography";`+own, append(lists5, []list{
			{"prose-lg prose-sm", "prose-sm"},
			{"prose prose-invert"},
			{"old-red old-blue", "old-blue"}, // the project's own, as with Tailwind 3
			{"old-red text-blue-500", "text-blue-500"},
			{"text-blue-500 old-red"},
		}...))
	})
	t.Run("4", func(t *testing.T) {
		checkLists(t, `@config "./daisyui.js";`+tailwind3, lists)
	})
}

func TestExplain(t *testing.T) {
	m := go4windmerge.New(stylesheet(t, tailwind4+`@plugin "daisyui";`,
		"p-4 px-2 py-1 pt-3 flex text-sm/7 leading-6 text-lg btn-primary btn-error transition transition-none"))
	for _, tt := range []struct{ list, want string }{
		{"p-4 flex mark", "[]"},
		{"p-4 px-2 flex py-1", "[{p-4 [px-2 py-1]}]"},
		{"p-4 px-2 py-1 pt-3", "[{p-4 [px-2 py-1]}]"},
		{"px-2 p-4 py-1 p-4", "[{px-2 [p-4]} {p-4 [p-4]} {py-1 [p-4]}]"},
		{"mark mark flex", "[{mark [mark]}]"},
		{"text-sm/7 leading-6 text-lg", "[{text-sm/7 [text-lg]}]"},
		{"btn-primary btn-error", "[{btn-primary [btn-error]}]"},
		{"transition transition-none", "[{transition [transition-none]}]"},
	} {
		if got := fmt.Sprint(m.Explain(tt.list)); got != tt.want {
			t.Errorf("%q: %s, want %s", tt.list, got, tt.want)
		}
		if got := fmt.Sprint(m.Explain(strings.Fields(tt.list)...)); got != tt.want {
			t.Errorf("%q, one by one: %s, want %s", tt.list, got, tt.want)
		}
	}
}

func TestLists(t *testing.T) {
	m := go4windmerge.New(".p-2{padding:.5rem}.p-4{padding:1rem}")
	for _, tt := range []struct {
		lists []string
		want  string
	}{
		{nil, ""},
		{[]string{""}, ""},
		{[]string{"", "p-2", ""}, "p-2"},
		{[]string{" p-2\n\t p-4 ", "", "mark"}, "p-4 mark"},
		{[]string{"  mark  "}, "mark"},
		{[]string{"content-['a\u00a0b']\n p-2", "a\u0085p-2\fp-4\r"}, "content-['a\u00a0b'] a\u0085p-2 p-4"}, // as in a browser
	} {
		if got := m.Merge(tt.lists...); got != tt.want {
			t.Errorf("Merge(%q) = %q, want %q", tt.lists, got, tt.want)
		}
	}
}

// The classes can come from outside of the app, so a long list may not take long.
func TestLongList(t *testing.T) {
	m := go4windmerge.New(".p-2{padding:.5rem}.p-4{padding:1rem}")
	took := func(names int) time.Duration {
		var list strings.Builder
		for i := range names {
			fmt.Fprintf(&list, "mark-%d p-2 ", i)
		}
		start := time.Now()
		got := m.Merge(list.String(), list.String(), "p-4")
		d := time.Since(start)
		if want := strings.ReplaceAll(list.String(), "p-2 ", "") + "p-4"; got != want {
			t.Errorf("%d bytes became %d, want %d", 2*list.Len(), len(got), len(want))
		}
		return d
	}
	// 500 names tell how fast the machine is. 200 times as many take some 500 times as
	// long, and 40,000 times if each name looks through all others. The clock of Windows
	// can miss less than a millisecond.
	short, long := max(took(500), time.Millisecond), took(100_000)
	if long > 5_000*short {
		t.Errorf("took %v, and only %v with 500 names", long, short)
	}
}

// A Merger without a stylesheet still joins lists.
func TestNil(t *testing.T) {
	for _, m := range []*go4windmerge.Merger{nil, go4windmerge.New("")} {
		if got, want := m.Merge("p-2 mark", "p-4 mark"), "p-2 p-4 mark"; got != want {
			t.Errorf("Merge = %q, want %q", got, want)
		}
		if got, want := m.Explain("p-2 mark", "p-4 mark"), []go4windmerge.Replaced{{Class: "mark", By: []string{"mark"}}}; !reflect.DeepEqual(got, want) {
			t.Errorf("Explain = %v, want %v", got, want)
		}
	}
}

func TestConcurrent(t *testing.T) {
	m := go4windmerge.New(stylesheet(t, tailwind4, "p-2 p-4 flex block text-sm text-lg shadow-lg ring-2"))
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				if got := m.Merge("p-2 flex text-sm shadow-lg", "p-4 block text-lg ring-2"); got != "shadow-lg p-4 block text-lg ring-2" {
					t.Errorf("Merge = %q", got)
				}
				if got := m.Explain("p-2 flex", "p-4"); len(got) != 1 {
					t.Errorf("Explain = %v", got)
				}
			}
		}()
	}
	wg.Wait()
}

// The package is for production binaries, so nothing of the CSS engine may get in.
func TestImports(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range pkg.Imports {
		if strings.Contains(path, ".") {
			t.Errorf("imports %s, which is not in the standard library", path)
		}
	}
}

// button has the classes of one in shadcn/ui, in the colors of Tailwind.
const button = "inline-flex h-9 shrink-0 items-center justify-center gap-2 rounded-md bg-red-500 px-4 py-2 text-sm " +
	"font-medium whitespace-nowrap text-white transition-all outline-none hover:bg-red-600 focus-visible:border-blue-500 " +
	"focus-visible:ring-[3px] focus-visible:ring-blue-500/50 disabled:pointer-events-none disabled:opacity-50 " +
	"dark:bg-red-700 [&_svg]:size-4 [&_svg]:shrink-0"

func BenchmarkMerge(b *testing.B) {
	m := go4windmerge.New(stylesheet(b, tailwind4, button, "bg-blue-500 px-8"))
	b.ReportAllocs()
	for b.Loop() {
		if m.Merge(button, "bg-blue-500 px-8") == "" {
			b.Fatal("nothing is left")
		}
	}
}

// The stylesheet has the classes of TestPairs, so it is that of a large app.
func BenchmarkNew(b *testing.B) {
	names, err := os.ReadFile("../testdata/merge/tailwind4.txt")
	if err != nil {
		b.Fatal(err)
	}
	css := stylesheet(b, tailwind4, string(names))
	b.SetBytes(int64(len(css)))
	for b.Loop() {
		go4windmerge.New(css)
	}
}
