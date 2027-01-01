package tailwind4

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// These tests are about go4wind/extra.css, which has more classes than Tailwind.

const (
	defaultInput = `@import "tailwindcss";`
	extraInput   = defaultInput + `@import "go4wind/extra.css";`
)

func compiled(t *testing.T, css string) *Compiler {
	t.Helper()
	c, err := Compile(css, Options{Base: t.TempDir(), LoadStylesheet: LoadFile, LoadModule: LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestExtra compares what is made of the stylesheet with npm's Tailwind, which can read it
// too.
func TestExtra(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/extra.json.gz", &data)
	for _, r := range data.Cases {
		t.Run(r.Test, r.check)
	}
}

// TestExtraIsOff: without the import none of its classes is there, and the import alone
// changes nothing. When this fails with a new version of Tailwind, that has one of the
// classes itself. Then the one in the stylesheet can go, if both do the same.
func TestExtraIsOff(t *testing.T) {
	without, with := compiled(t, defaultInput), compiled(t, extraInput)
	tailwinds := without.ClassList()
	isTailwinds := map[string]bool{}
	for _, class := range tailwinds {
		isTailwinds[class] = true
	}
	ours := 0
	for _, class := range with.ClassList() {
		if isTailwinds[class] {
			continue
		}
		ours++
		if without.HasClass(class) {
			t.Errorf("Tailwind has %s itself", class)
		}
	}
	if ours < 2000 {
		t.Errorf("only %d classes are new", ours)
	}
	for _, variant := range with.Variants() {
		if !slices.Contains(without.Variants(), variant) && without.HasClass(variant+":flex") {
			t.Errorf("Tailwind has %s: itself", variant)
		}
	}
	want, err := without.Build(tailwinds)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := with.Build(tailwinds); err != nil || got != want {
		t.Errorf("the import alone changes something: %v, %s", err, difference(got, want))
	}
}

var (
	firstCell   = regexp.MustCompile("(?m)^\\| (`[^|]*`) \\|")
	lastCell    = regexp.MustCompile("(?m)\\| (`[^|`]*`) \\|$")
	inCode      = regexp.MustCompile("`([^`]+)`")
	utilityRule = regexp.MustCompile(`(?ms)^@utility ([\w-]+?)(-\*)? \{\n(.*?)^\}`)
	variantRule = regexp.MustCompile(`(?m)^@custom-variant ([\w-]+) `)
	themeKey    = regexp.MustCompile(`(?m)^  --([\w-]+):`)
	literal     = regexp.MustCompile(`'([\w-]+)'`)
	anyValue    = regexp.MustCompile(`--value\((?:[^)]*[ (])?(?:number|integer|ratio|--[\w-]+-\*)`)
)

// TestExtraDocs: the tables of docs/extra-classes.md have all classes of the stylesheet,
// and no others. Of those with a number or a value of the theme, one is enough.
func TestExtraDocs(t *testing.T) {
	text, err := os.ReadFile("../docs/extra-classes.md")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ReplaceAll(string(text), "\r\n", "\n")
	without, with := compiled(t, defaultInput), compiled(t, extraInput)
	onPage := map[string]bool{}
	for _, cell := range append(firstCell.FindAllStringSubmatch(page, -1), lastCell.FindAllStringSubmatch(page, -1)...) {
		for _, code := range inCode.FindAllStringSubmatch(cell[1], -1) {
			for _, class := range newBudget(0).expandBraces(code[1]) {
				onPage[class] = true
				if !with.HasClass(class) {
					t.Errorf("the page has %s, which is no class", class)
				} else if without.HasClass(class) {
					t.Errorf("the page has %s, which is Tailwind's", class)
				}
			}
		}
	}

	needed := map[string]bool{}
	needs := func(class string) {
		if needed[class] = true; !onPage[class] {
			t.Errorf("%s is not on the page", class)
		}
	}
	sheet, _ := PackageStylesheet("go4wind/extra.css")
	css := cssComment.ReplaceAllString(strings.ReplaceAll(sheet.Content, "\r\n", "\n"), "")
	theme, _, _ := strings.Cut(css, "\n}\n")
	for _, key := range themeKey.FindAllStringSubmatch(theme, -1) {
		needs(strings.Replace(key[1], "transition-property-", "transition-", 1))
	}
	var values []string // the names of the utilities that take a number, or a value of the theme
	utilities := utilityRule.FindAllStringSubmatch(css, -1)
	for _, u := range utilities {
		name, takesValue, body := u[1], u[2] != "", u[3]
		if !takesValue {
			needs(name)
			continue
		}
		for _, value := range literal.FindAllStringSubmatch(body, -1) {
			needs(name + "-" + value[1])
		}
		if anyValue.MatchString(body) {
			values = append(values, name+"-")
		}
	}
	variants := variantRule.FindAllStringSubmatch(css, -1)
	for _, v := range variants {
		values = append(values, v[1]+":")
	}

	// What is left on the page are the examples for these
	examples := slices.DeleteFunc(slices.Sorted(maps.Keys(onPage)), func(class string) bool { return needed[class] })
	slices.SortStableFunc(values, func(a, b string) int { return len(b) - len(a) }) // font-variant- before font-
	for _, name := range values {
		count := len(examples)
		examples = slices.DeleteFunc(examples, func(class string) bool { return strings.HasPrefix(class, name) })
		if len(examples) == count {
			t.Errorf("no %s… is on the page", name)
		}
	}
	if count := strings.Count(css, "\n@"); count != len(utilities)+len(variants)+1 || count < 150 {
		t.Errorf("this test sees %d utilities and %d variants, and there are %d rules", len(utilities), len(variants), count)
	}
}
