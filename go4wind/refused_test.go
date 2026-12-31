package go4wind

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// Each line is a class that no browser takes as it is, and what is said about it.
const (
	refused = `
w-[20] 20 has no unit; did you mean "w-[20px]" or "w-20"?
max-w-[300] 300 has no unit; did you mean "max-w-[300px]"?
mx-[-4] -4 has no unit; did you mean "mx-[-4px]" or "-mx-4"?
-mx-[4] 4 has no unit; did you mean "-mx-[4px]" or "-mx-4"?
p-[0_10_20] 10 has no unit; did you mean "p-[0_10px_20px]"?
md:hover:!h-[20] 20 has no unit; did you mean "md:hover:!h-[20px]" or "md:hover:!h-20"?
data-[x=1]:w-[200] 200 has no unit; did you mean "data-[x=1]:w-[200px]"?
[&_p]:w-[200] 200 has no unit; did you mean "[&_p]:w-[200px]"?
[width:500] 500 has no unit; did you mean "[width:500px]"?
rounded-[8] 8 has no unit; did you mean "rounded-[8px]"?
text-[14] 14 has no unit; did you mean "text-[14px]"?
text-[length:14] 14 has no unit; did you mean "text-[length:14px]"?
bg-[position:10_20] 10 has no unit; did you mean "bg-[position:10px_20px]"?
shadow-[0_2_4_#000] 2 has no unit; did you mean "shadow-[0_2px_4px_#000]"?
drop-shadow-[0_2_4_#000] 2 has no unit; did you mean "drop-shadow-[0_2px_4px_#000]"?
blur-[4] 4 has no unit; did you mean "blur-[4px]"?
translate-x-[4] 4 has no unit; did you mean "translate-x-[4px]" or "translate-x-4"?
rotate-[45] 45 has no unit; did you mean "rotate-[45deg]"?
skew-x-[10] 10 has no unit; did you mean "skew-x-[10deg]"?
duration-[300] 300 has no unit; did you mean "duration-[300ms]"?
delay-[0] 0 has no unit; did you mean "delay-[0ms]"?
grid-rows-[1] 1 has no unit; did you mean "grid-rows-[1fr]"?
grid-cols-[200_1fr] 200 has no unit; did you mean "grid-cols-[200px_1fr]"?
tracking-[0.2] 0.2 has no unit; did you mean "tracking-[0.2em]"?
w-[calc(100%-20)] 20 has no unit; did you mean "w-[calc(100%-20px)]"?
h-[max(0,50vh-1rem)] 0 has no unit; did you mean "h-[max(0px,50vh-1rem)]"?
h-[70xp] there is no unit "xp"; did you mean "h-[70px]"?
pt-[2swh] there is no unit "swh"; did you mean "pt-[2svh]"?
w-[calc(100%-8pxx)] there is no unit "pxx"; did you mean "w-[calc(100%-8px)]"?
w-[10pixels] there is no unit "pixels"
w-[calc(var(--p)+5p)] there is no unit "p"; did you mean "w-[calc(var(--p)+5px)]"?
h-[calc(1rem+5e)] there is no unit "e"; did you mean "h-[calc(1rem+5em)]"?
p-[5xp_5xp] there is no unit "xp"; did you mean "p-[5px_5px]"?
w-[5xp_5px] there is no unit "xp"
outline-offset-[max(0,10rem-1xp)] 0 has no unit
hover:[webkit-mask-image:none] there is no property "webkit-mask-image"; did you mean "hover:[-webkit-mask-image:none]"?
min-h-[100vh-84px] they only calculate in calc(); did you mean "min-h-[calc(100vh-84px)]"?
w-[100%_-_2_*_8px] they only calculate in calc(); did you mean "w-[calc(100%_-_2_*_8px)]"?
min-h-[calc-100vh-4rem-1px] "calc-100vh-4rem-1px" has to be a calc(); did you mean "min-h-[calc(100vh-4rem-1px)]"?
h-[cal(100vh-10vh)] "cal(100vh-10vh)" has to be a calc(); did you mean "h-[calc(100vh-10vh)]"?
rounded-[full] "full" is a name that only Tailwind has; did you mean "rounded-full"?
md:h-[screen] "screen" is a name that only Tailwind has; did you mean "md:h-screen"?
w-[1/2] "1/2" is a name that only Tailwind has; did you mean "w-1/2"?
text-[sm] "sm" is a name that only Tailwind has; did you mean "text-sm"?
transition-[colors] "colors" is a name that only Tailwind has; did you mean "transition-colors"?
bg-[##F8F8F8] a color has only one "#"; did you mean "bg-[#F8F8F8]"?
border-['#E3E3E3'] a color has no quotes; did you mean "border-[#E3E3E3]"?
bg-[#12345] a color has 3, 4, 6 or 8 digits from 0 to f behind its #
bg-[linear-gradient(red,blue),var(--x,#fff)] background-image takes no color; did you mean "[background:linear-gradient(red,blue),var(--x,#fff)]"?
transition-[opacity_transform] the names need a comma between them; did you mean "transition-[opacity,transform]"?
will-change-[opacity_transform] the names need a comma between them; did you mean "will-change-[opacity,transform]"?
transition-[opacity_1s_ease] transition-property only takes the names of properties; did you mean "[transition:opacity_1s_ease]"?
[transition:opacity_1s_infinite] "infinite" is only for animations; did you mean "[transition:opacity_1s]"?
[background-repeat:no-repeat,padding-box] background-repeat has no "padding-box"; did you mean "[background-repeat:no-repeat]"?
font-[10px] "10px" is no weight; did you mean "text-[10px]"?
leading-[-1px] line-height can't be less than 0
p-[-4px] padding can't be less than 0
`
	refusedIn3 = `
transition-[--x_1s] transition-property only takes the names of properties
mx-[23.25] 23.25 has no unit; did you mean "mx-[23.25px]"?
font-[var(--fonts)] Tailwind takes it for a weight, and the variable holds the names of fonts; did you mean "font-[family-name:var(--fonts)]"?
text-[var(--font-size)] Tailwind takes it for a color, and the variable holds a size; did you mean "text-[length:var(--font-size)]"?
bg-[url(/a.png),#fff] background-image takes no color; did you mean "[background:url(/a.png),#fff]"?
`
	refusedIn4 = `
transition-[--x_1s] transition-property only takes the names of properties; did you mean "[transition:--x_1s]"?
mx-[23.25] 23.25 has no unit; did you mean "mx-[23.25px]" or "mx-23.25"?
w-[20]! 20 has no unit; did you mean "w-[20px]!" or "w-20!"?
rotate-[0] 0 has no unit; did you mean "rotate-[0deg]"?
inset-shadow-[0_1_2_#000] 1 has no unit; did you mean "inset-shadow-[0_1px_2px_#000]"?
font-[var(--fonts)] Tailwind takes it for a weight, and the variable holds the names of fonts; did you mean "font-(family-name:--fonts)"?
font-(--fonts) Tailwind takes it for a weight, and the variable holds the names of fonts; did you mean "font-(family-name:--fonts)"?
text-(--font-size) Tailwind takes it for a color, and the variable holds a size; did you mean "text-(length:--font-size)"?
bg-[url(/a.png),#fff] background-color takes no image; did you mean "[background:url(/a.png),#fff]"?
bg-black/150 an opacity can't be more than 100
bg-[#123456]/150 an opacity can't be more than 100
hover:text-black/[50] an opacity in brackets is a part of 1; did you mean "hover:text-black/50"?
col-span-0 a span can't be 0
row-start-0 the lines of a grid are counted from 1
content-[don't] its CSS can't be read
`
	// Browsers take these, but for rotate-[0_0_1_45deg] with Tailwind 3.
	taken = `w-[20px] w-[0] m-[0] w-[calc(100%-20px)] w-[calc(100vh-var(--x))] h-[calc(var(--x,0)+3.5rem)] w-[calc(100%/3-2*4px)] w-[calc((100%-(2-1)*2rem)/2)] w-[min(100%,20rem)] grid-cols-[repeat(2,minmax(0,1fr))] opacity-[calc(1-0.5)] w-[calc(100%*(1-0.25))]
		bg-[rgb(0_0_0/calc(1-0.5))] h-[100dvh] w-[fit-content] w-[.5rem] w-[1e3px] p-[10px_20px] m-[100%-20px]
		z-[4] leading-[1.2] scale-[1.2] flex-[2] opacity-[0.5] aspect-[16/9] font-[450] stroke-[2] line-clamp-[3] columns-[3] order-[13] col-[1/3] tracking-[0]
		[zoom:1.5] [tab-size:4] [order:3] [flex:2] [line-height:1.2] [font-weight:450] [grid-area:1/2/3/4] [animation-iteration-count:3] [mask-image:linear-gradient(#000,transparent)]
		bg-[url('/70xp.png')] bg-[url(/2swh.png)] content-['500'] content-['('] content-['don\'t'] [&_.a\(b]:flex [-webkit-mask-image:none] [--x:500] [--x:70xp] grid-cols-[1fr_auto] grid-cols-[repeat(2,1fr)] grid-cols-[subgrid] text-[#abc] bg-[#abcd]
		shadow-[0_0_#000] shadow-[0_2px_4px_#000] duration-[0.3s] rotate-[1turn] rotate-[0_0_1_45deg] translate-x-[50%] blur-[0] text-[14px]/[20] text-[var(--color)] font-[var(--weight)] bg-[linear-gradient(red,blue),url(/a.png)]
		transition-[width] transition-[width,height] will-change-[transform] [transition:opacity_1s_ease,color_1s] [background-repeat:no-repeat,repeat-x] [background-repeat:repeat_no-repeat]
		-mx-[4px] mt-[-4px] tracking-[-0.02em] bg-black/100 bg-black/50 bg-black/[0.5] bg-black/[1] bg-black/[50%] w-1/2 inset-[1px_2px] grow-0 col-start-1`
)

// TestCheckValues: there is a message for a value that no browser takes, and none for others.
func TestCheckValues(t *testing.T) {
	t.Parallel()
	const variables = `:root { --fonts: "Geist Mono", monospace; --font-size: 10px; --color: #123; --weight: 450; }`
	for version, table := range map[int]string{3: refused + refusedIn3, 4: refused + refusedIn4} {
		t.Run(fmt.Sprint("Tailwind ", version), func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"in.css": "@import \"tailwindcss\";\n" + variables}
			if version == 3 {
				files = map[string]string{"in.css": "@tailwind utilities;\n" + variables, "tailwind.config.json": `{"content": ["*.html"]}`}
			}
			var page, expected strings.Builder
			for i, line := range strings.Split(strings.Trim(strings.ReplaceAll(table, "\n\n", "\n"), "\n"), "\n") {
				class, why, _ := strings.Cut(line, " ")
				fmt.Fprintf(&page, "<p class=\"%s\">\n", class)
				fmt.Fprintf(&expected, "a.html:%d:11: \"%s\" has a value that browsers ignore, because %s\n", i+1, class, why)
			}
			for _, class := range strings.Fields(taken) {
				fmt.Fprintf(&page, "<p class=\"%s\">\n", class)
			}
			files["a.html"] = page.String()
			p := newProject(t, files)
			o := Options{Dir: p.dir, Input: p.path("in.css")}
			if version == 3 {
				o.ConfigPath = p.path("tailwind.config.json")
			}
			want(t, problems(t, o, CheckOptions{}), expected.String())
		})
	}
}

// TestCheckRightValues: there is no message about what a real stylesheet has, but for its own
// mistakes, and for a variable that is right as [font-size:…].
func TestCheckRightValues(t *testing.T) {
	const mistakes = "[transition-duration:0] duration-[0] [transition-delay:0] delay-[0] text-[var(--microtip-font-size,_13px)]"
	names := map[string]string{} // of Tailwind's classes, by property
	for name := range strings.FieldsSeq(`w:width h:height min-w:min-width max-w:max-width min-h:min-height max-h:max-height m:margin mt:margin-top ml:margin-left p:padding pt:padding-top pl:padding-left gap:gap
		inset:inset top:top left:left text:font-size text:color leading:line-height tracking:letter-spacing bg:background-color bg:background-image bg:background-position bg:background-size border:border-color
		border:border-width rounded:border-radius shadow:box-shadow transition:transition-property duration:transition-duration delay:transition-delay animate:animation grid-cols:grid-template-columns
		grid-rows:grid-template-rows font:font-weight font:font-family basis:flex-basis flex:flex opacity:opacity z:z-index origin:transform-origin fill:fill stroke:stroke stroke:stroke-width aspect:aspect-ratio`) {
		name, property, _ := strings.Cut(name, ":")
		names[property] = name
	}
	b, err := os.ReadFile("../testdata/lightningcss/decls.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Parallel()
	var all [][]string
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	var page strings.Builder
	for _, d := range all {
		property, value, _ := strings.Cut(d[0], ":")
		if strings.ContainsAny(value, "\"\\") {
			continue
		}
		value = strings.ReplaceAll(strings.ReplaceAll(value, "_", `\_`), " ", "_")
		fmt.Fprintf(&page, "<p class=\"[%s:%s]\">\n", property, value)
		if name := names[property]; name != "" {
			fmt.Fprintf(&page, "<p class=\"%s-[%s]\">\n", name, value)
		}
	}
	for version, css := range map[int]string{3: "@tailwind utilities;", 4: `@import "tailwindcss";`} {
		t.Run(fmt.Sprint("Tailwind ", version), func(t *testing.T) {
			t.Parallel()
			p := newProject(t, map[string]string{"in.css": css, "tailwind.config.json": `{"content": ["*.html"]}`, "a.html": page.String()})
			o := Options{Dir: p.dir, Input: p.path("in.css")}
			if version == 3 {
				o.ConfigPath = p.path("tailwind.config.json")
			}
			res, err := Check(o, CheckOptions{})
			if err != nil {
				t.Fatal(err)
			}
			var found []string
			for _, p := range res.Problems {
				if strings.Contains(p.Message, " has a value that browsers ignore") {
					found = append(found, p.Class)
				}
			}
			want(t, strings.Join(found, " "), mistakes)
		})
	}
	if n := strings.Count(page.String(), "\n"); n < 3000 {
		t.Errorf("only %d classes", n)
	}
}

// TestCheckValuesInFiles: what is around a class with a wrong value.
func TestCheckValuesInFiles(t *testing.T) {
	t.Parallel()
	const page = `<p class="w-4 w-[500] text-[##fff]">`
	const w, color = `"w-[500]" has a value that browsers ignore, because 500 has no unit; did you mean "w-[500px]"?`,
		`"text-[##fff]" has a value that browsers ignore, because a color has only one "#"; did you mean "text-[#fff]"?`
	for name, test := range map[string]struct {
		files  map[string]string
		ignore []string
		want   string
	}{
		// w-4 has an effect, although w-[500] comes later in Tailwind's CSS
		"HTML": {files: map[string]string{"a.html": page}, want: "a.html:1:15: " + w + "\na.html:1:23: " + color + "\n"},
		"a stylesheet that was built": {
			files: map[string]string{"a.html": page, "dist/app.css": `.w-4{width:1rem}.w-\[500\]{width:500}.text-\[\#\#fff\]{color:##fff}`},
			want:  "a.html:1:15: " + w + "\na.html:1:23: " + color + "\n",
		},
		// There a number is right, and the color isn't
		"React Native": {
			files: map[string]string{"a.jsx": "import { View } from 'react-native'\nexport default () => <View className=\"w-[500] text-[##fff]\" />\n"},
			want:  "a.jsx:2:47: " + color + "\n",
		},
		// The browser puts the color in when it has chosen the declaration with the opacity
		"a color from a variable": {
			files: map[string]string{"a.html": `<p class="text-brand/150">`, "in.css": "@import \"tailwindcss\";\n@theme inline { --color-brand: var(--brand); }\n:root { --brand: #123; }"},
			want:  "a.html:1:11: \"text-brand/150\" has a value that browsers ignore, because an opacity can't be more than 100\n",
		},
		// It works, although Tailwind adds width: 500
		"a class of the project": {
			files: map[string]string{"a.html": page, "in.css": "@import \"tailwindcss\";\n@utility w-* { width: calc(--value([number]) * 1px); }"},
			want:  "a.html:1:23: " + color + "\n",
		},
		"classes to ignore": {files: map[string]string{"a.html": page}, ignore: []string{"w-[*"}, want: "a.html:1:23: " + color + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.files["in.css"] = cmp.Or(test.files["in.css"], `@import "tailwindcss";`)
			p := newProject(t, test.files)
			want(t, problems(t, Options{Dir: p.dir, Input: p.path("in.css")}, CheckOptions{Ignore: test.ignore}), test.want)
		})
	}
}

// TestCheckGoesOn: a class whose CSS can't be read again doesn't end the check.
func TestCheckGoesOn(t *testing.T) {
	t.Parallel()
	for version, classes := range map[int][]string{
		3: {"[@media_)x]:flex", "[--cell-size:--spacing(8)]", "w-[calc(1px+--spacing(2))]", "bg-[--alpha(red/50%)]", "[--x:--theme(y)]"},
		4: {"[a(b:c]", "[a)b:c]", "[a)b(c:d]", "content-[don't]", "[a;b:c]", "p-[1px/*x*_/] [color:red/*x*/]"},
	} {
		for _, class := range classes {
			files := map[string]string{"a.html": `<button class="outline-none p-4 p-2 ` + class + `">`, "in.css": `@import "tailwindcss";`}
			if version == 3 {
				files["in.css"], files["tailwind.config.json"] = "@tailwind utilities;", `{"content": ["*.html"]}`
			}
			p := newProject(t, files)
			got := problems(t, Options{Dir: p.dir, Input: p.path("in.css")}, CheckOptions{})
			if !strings.Contains(got, "hides the keyboard focus") || !strings.Contains(got, `"p-2" has no effect`) {
				t.Errorf("Tailwind %d, %s: got %s", version, class, got)
			}
			if isText := class[0] == '['; isText && strings.Contains(got, "can't be read") {
				t.Errorf("%s can be any text: got %s", class, got)
			}
		}
	}
}

// TestValueKinds: the properties take what refused.go says, going by all that a browser has. It
// runs only when CHROME names one.
func TestValueKinds(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	var all []string
	kinds := []struct {
		name      string
		isFor     *lazyregexp.Regexp
		one, none []string // of these it takes at least one, and of those none
	}{
		{"lengthRe", lengthRe, []string{"10px", "0 10px"}, []string{"10", "0 10", "1s", "1deg"}},
		{"oneLengthRe", oneLengthRe, []string{"10px"}, []string{"10px 20px", "1s", "1deg"}},
		{"positiveRe", positiveRe, []string{"10px"}, []string{"-10px"}},
		{"noPercentRe", noPercentRe, []string{"10px", "0 10px"}, []string{"10%", "0 10%"}},
		{"timeRe", timeRe, []string{"1s"}, []string{"0", "1", "10px"}},
		{"angleRe", angleRe, []string{"1deg"}, []string{"0", "1", "10px"}},
		{"colorRe", colorRe, []string{"#fff"}, []string{"##fff", "'#fff'", "10px"}},
		{"hasColorsRe", hasColorsRe, []string{"#fff", "#fff #fff", "0 0 #fff", "drop-shadow(0 0 #fff)"}, []string{"##fff", "'#fff'"}},
	}
	for _, k := range kinds {
		all = append(append(all, k.one...), k.none...)
	}
	found := map[string]int{}
	for _, answer := range (question{Width: 800, Look: "properties", Groups: [][]string{all}}).ask(t) {
		isTaken := func(value string) bool { return slices.Contains(answer[1:], value) }
		for _, k := range kinds {
			if !k.isFor.MatchString(answer[0]) {
				continue
			}
			found[k.name]++
			if !slices.ContainsFunc(k.one, isTaken) || slices.ContainsFunc(k.none, isTaken) {
				t.Errorf("%s is wrong about %s, which takes %q", k.name, answer[0], answer[1:])
			}
		}
	}
	for _, k := range kinds {
		if found[k.name] == 0 {
			t.Errorf("%s matches nothing", k.name)
		}
	}
	t.Log(found)
}

// value returns a value for a class. hasOneMistake is false when it can have more than one, or
// be nonsense, so that nobody can say what is meant.
func (r randomPages) value(root string) (value string, hasOneMistake bool) {
	bare := func() string { return r.pick("0 0 1 1 2 4 10 14 20 45 100 200 500 0.5 .5 1.5 23.25 -1 -4 -0.5") }
	number := func() string {
		return bare() + strings.TrimSuffix(r.pick("- - - px px px rem em % % vh vw dvh fr deg ms s turn ch xp pxx vhh swh rme"), "-")
	}
	color := func() string {
		return r.pick("#fff #000 #abcd #12345 #ggg ##fff '#fff' red blue rgb(0_0_0) rgba(0,0,0,.5) hsl(0_0%_0%) transparent currentColor var(--color) white")
	}
	name := func() string { return r.pick("opacity transform color width all ease 0s 300ms linear infinite none") }
	image := func() string {
		return r.pick("linear-gradient(red,blue) radial-gradient(#fff,transparent_70%) url(/a.png) none")
	}
	switch r.IntN(14) {
	case 0, 1, 2, 3:
		return number(), true
	case 4:
		return number() + r.pick("_ _ ,") + number(), true
	case 5: // anything
		sum := number() + r.pick("- - _-_ + _+_ * /") + number()
		return fmt.Sprintf(r.pick("%s %s calc(%s) calc(%s) calc-%s cal(%s) min(%s,10px) calc(%s-var(--size))"), sum), false
	case 6, 7: // what people calculate
		sum := r.pick("100% 100vh 50vw 100dvh 10rem 20px")
		switch r.IntN(3) {
		case 0:
			sum += r.pick("/2 /3 *2 *1.5")
		case 1:
			sum += r.pick("- - _-_ + _+_") + strings.TrimPrefix(bare(), "-") + strings.TrimSuffix(r.pick("- px px rem % vh xp pxx vhh swh rme"), "-")
		default:
			sum = strings.TrimPrefix(bare(), "-") + r.pick("- + _+_") + sum
		}
		return fmt.Sprintf(r.pick("%s %s calc(%s) calc(%s) calc(%s) calc-%s cal(%s) min(%s,10px) max(0,%s) clamp(1rem,%s,50rem) calc(%s-var(--size))"), sum), true
	case 8:
		return r.pick("full screen auto fit-content min-content max-content sm xl 2xl colors shadow prose none inherit 1/2 3/4 inset"), true
	case 9:
		return color(), true
	case 10:
		return image() + strings.TrimSuffix(r.pick("- , , _")+r.pick("- "+image()+" "+color()), "-"), true
	case 11:
		return name() + r.pick("_ _ ,") + name(), true
	case 12:
		return r.pick("0 0 inset_0") + "_" + number() + "_" + strings.TrimPrefix(number(), "-") + "_" + color(), strings.Contains(root, "shadow")
	default:
		return r.pick("var(--color) var(--size) var(--fonts) var(--weight) var(--unknown) var(--unknown,4px) var(--unknown,#fff) var(--font-size) var(--text-x)"), true
	}
}

// compareValues has classes with values in brackets, many of them wrong. A message is only
// about one with a declaration that the browser throws away, and it takes all of the classes
// that the message has in its place.
func (r randomPages) compareValues(t *testing.T) (d disagreement) {
	const roots = `w h min-w max-w min-h max-h m mx -mt p px py gap gap-x space-x inset top -left rounded rounded-t border border-x text text text bg bg bg font leading
		tracking indent shadow drop-shadow blur backdrop-blur translate-x -translate-y rotate skew-x scale z opacity order flex grow shrink basis columns grid-cols grid-rows col
		row col-start aspect duration delay ease transition transition will-change animate origin object outline outline-offset underline-offset decoration ring ring-offset
		divide-x fill stroke from via to accent caret scroll-mt scroll-px border-spacing line-clamp content cursor brightness hue-rotate list align size`
	const props = `width height margin margin-top padding inset gap font-size line-height letter-spacing border-width border-radius color background-color background-image background
		background-size background-repeat transition transition-property transition-duration animation-delay transform translate rotate opacity z-index flex-basis grid-template-columns
		box-shadow outline-width text-indent font-weight fill stroke will-change mask-image mask-size aspect-ratio columns column-width zoom tab-size order perspective`
	r.css = `:root { --color: #123; --size: 10px; --fonts: "Geist Mono", monospace; --weight: 450; --font-size: 10px; --text-x: 12px; }`
	var pages []markup
	isClear := map[string]bool{} // what can be meant
	for range 6000 {
		root := r.pick(roots)
		value, hasOneMistake := r.value(root)
		class := root + "-[" + value + "]"
		switch r.IntN(10) {
		case 0:
			root = r.pick(props)
			value, hasOneMistake = r.value(root)
			class = "[" + root + ":" + value + "]"
		case 1:
			class = r.pick("col-span-0 row-span-0 col-start-0 col-0 bg-red-500/150 text-black/101 bg-black/[50] bg-black/[1] border-white/50 bg-black/100 w-1/2 font-(--fonts) text-(--font-size) text-(--color) font-(--weight) w-(--size)")
		}
		pages, isClear[class] = append(pages, elem("p", []string{class})), hasOneMistake
	}
	res, err := Check(r.project(t, pages), CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]string{} // about these classes
	for _, p := range res.Problems {
		if strings.Contains(p.Message, " has a value that browsers ignore, because ") {
			said[p.Class] = p.Message
			for _, s := range p.Suggestions {
				pages = append(pages, elem("p", []string{s}))
			}
		}
	}
	// What the classes set
	css := r.build(t, pages)
	nodes, err := nodesOf(css)
	if err != nil {
		t.Fatal(err)
	}
	sets := map[string][]string{}
	var read func(nodes []*tailwind4.TreeNode, class string)
	read = func(nodes []*tailwind4.TreeNode, class string) {
		for _, n := range nodes {
			switch {
			case n.Type == "rule":
				if m := oneClassRe.FindStringSubmatch(n.Selector); m != nil {
					class = classfind.Unescape(m[1])
				}
				read(n.Nodes, class)
			case n.Type == "atrule":
				read(n.Nodes, class)
			case n.Type == "decl" && class != "" && !strings.HasPrefix(n.Prop, "--"):
				sets[class] = append(sets[class], n.Prop+":"+n.Value)
			}
		}
	}
	read(nodes, "")
	q := question{CSS: css, Width: 1280, Look: "declarations"}
	for class, all := range sets {
		q.Groups = append(q.Groups, append([]string{class}, all...))
	}
	refused := map[string]string{}
	for i, answers := range q.ask(t) {
		refused[q.Groups[i][0]] = strings.Join(slices.DeleteFunc(answers, func(s string) bool { return s == "" }), "; ")
	}
	// With Tailwind 4 the variables of this one have a type, so a wrong value is lost before
	// there is a declaration, and the others are calculated already.
	hasTypes := func(class string) bool { return r.version == 4 && strings.HasPrefix(class, "border-spacing-") }
	silent := map[string]bool{}
	for class, message := range said {
		d.compared++
		if refused[class] == "" && !hasTypes(class) {
			d.add(fmt.Sprintf("It takes %q", sets[class]), markup{class}, message)
		}
	}
	for _, p := range res.Problems {
		for _, s := range p.Suggestions {
			if isClear[p.Class] && said[p.Class] != "" && refused[s] != "" && !hasTypes(s) {
				d.add("It doesn't take "+refused[s], markup{s}, p.Message)
			}
		}
	}
	for class, what := range refused {
		if what != "" && said[class] == "" {
			silent[class+" → "+what] = true
		}
	}
	t.Logf("%d of %d classes have something that the browser throws away, and Check says nothing about %d of them", len(said)+len(silent), len(sets), len(silent))
	return d
}
