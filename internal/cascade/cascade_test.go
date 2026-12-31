package cascade

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestRecorded compares what this package says about the elements of random pages with what
// Chrome said. TestInBrowser writes the file.
func TestRecorded(t *testing.T) {
	f, err := os.Open("../../testdata/cascade.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var pages []*page
	if err := json.NewDecoder(r).Decode(&pages); err != nil {
		t.Fatal(err)
	}
	report(t, pages)
}

// report fails with the shortest page for each property that this package has something else for.
func report(t *testing.T, pages []*page) {
	t.Helper()
	compared, known, wrong := 0, 0, map[string][]string{}
	for _, p := range pages {
		for _, f := range p.compare() {
			switch compared++; f.is {
			case "":
				known++
			case "unknown":
			default:
				wrong[f.prop] = append(wrong[f.prop], fmt.Sprintf("%s of element %d: %s\n%s", f.prop, f.element, f.is, p))
			}
		}
	}
	t.Logf("%d compared, and %d of them are known", compared, known)
	for prop, all := range wrong {
		slices.SortStableFunc(all, func(a, b string) int { return len(a) - len(b) })
		t.Errorf("%s is wrong %d times, such as %s", prop, len(all), all[0])
	}
	if known*10 < compared*7 {
		t.Error("too little is known")
	}
}

// ---- pages ----

type page struct {
	CSS     string
	On      Screen
	Root    *node
	Answers []answer // of a browser, one for each element
}

// node is an element, and what of it this package isn't told.
type node struct {
	Tag     string
	Classes []string          `json:",omitempty"`
	Perhaps []string          `json:",omitempty"` // those that it hears of as classes under a condition
	Also    []string          `json:",omitempty"` // those of Perhaps that the element has in the browser
	IsOpen  bool              `json:",omitempty"` // it hears that there can be others
	Hidden  []string          `json:",omitempty"` // and these are
	Without []string          `json:",omitempty"` // it hears that these are not
	Attrs   map[string]string `json:",omitempty"`
	Secret  []string          `json:",omitempty"` // the attributes that it only hears can be there
	In      []*node           `json:",omitempty"`
}

// answer is what a browser says about an element.
type answer struct {
	Color, Background, Image, Opacity, Scheme, Display, Visibility string
}

func (p *page) String() string {
	return "<style>\n" + p.CSS + "</style>\n" + p.html() + fmt.Sprintf("on %+v", p.On)
}

func (p *page) html() string {
	var out strings.Builder
	number := 0
	var write func(n *node, indent string)
	write = func(n *node, indent string) {
		fmt.Fprintf(&out, "%s<%s data-n=\"%d\"", indent, n.Tag, number)
		number++
		if classes := slices.Concat(n.Classes, n.Also, n.Hidden); len(classes) > 0 {
			fmt.Fprintf(&out, " class=\"%s\"", strings.Join(classes, " "))
		}
		var names []string
		for name := range n.Attrs {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Fprintf(&out, " %s=\"%s\"", name, html.EscapeString(n.Attrs[name]))
		}
		if out.WriteString(">"); n.Tag != "input" {
			out.WriteString("\n")
			for _, one := range n.In {
				write(one, indent+" ")
			}
			out.WriteString(indent + "</" + n.Tag + ">")
		}
		out.WriteString("\n")
	}
	write(p.Root, "")
	return out.String()
}

// elements returns what this package hears about them.
func (p *page) elements() (all []*Element) {
	var add func(n *node, around, before *Element) *Element
	add = func(n *node, around, before *Element) *Element {
		e := &Element{Tag: n.Tag, Around: around, Before: before, Classes: n.Classes, Perhaps: n.Perhaps, IsOpen: n.IsOpen, Without: map[string]bool{}, Attrs: map[string]Attr{}}
		for _, name := range n.Without {
			e.Without[name] = true
		}
		for name, value := range n.Attrs {
			if e.Attrs[name] = (Attr{Value: value, Is: Yes}); slices.Contains(n.Secret, name) {
				e.Attrs[name] = Attr{Is: Maybe, IsOpen: true}
			}
		}
		all = append(all, e)
		var last *Element
		if n.Tag == "html" {
			last = &Element{Tag: "head", Around: e} // it has the stylesheet
		}
		for _, one := range n.In {
			last = add(one, e, last)
		}
		return e
	}
	add(p.Root, nil, nil)
	return all
}

// ---- comparing ----

type finding struct {
	prop    string
	element int
	is      string // what is wrong, or "unknown", or ""
}

func (p *page) compare() (all []finding) {
	nodes, err := tailwind4.ParseNodes(p.CSS)
	if err != nil {
		return []finding{{"stylesheet", 0, err.Error()}}
	}
	sheet := Read([]string{"color", "background-color", "background-image", "opacity", "color-scheme", "display", "visibility"}, Source{Nodes: nodes})
	styles := map[*Element]*Style{}
	for i, e := range p.elements() {
		style, is := sheet.Style(e, styles[e.Around], p.On), p.Answers[i]
		styles[e] = style
		add := func(prop, want, got string, isKnown bool) {
			f := finding{prop: prop, element: i}
			switch {
			case !isKnown:
				f.is = "unknown"
			case got != want:
				f.is = got + ", but in a browser " + want
				for _, h := range style.hits[prop] {
					f.is += fmt.Sprintf("\n  %q, which is for it: %d, weight %v, important: %v, browser's: %v", h.Value, h.is, h.weight, h.IsImportant, h.IsBrowsers)
				}
			}
			all = append(all, f)
		}
		color := func(prop, want string) {
			c, _, ok := style.Color(prop)
			theirs, isRead := readColor(want)
			if !isRead {
				all = append(all, finding{prop, i, "not read: " + want})
				return
			}
			if ok && isNear(c, theirs) {
				c = theirs
			}
			add(prop, fmt.Sprintf("%.3f", theirs), fmt.Sprintf("%.3f", c), ok)
		}
		word := func(prop, want, unset string) {
			v := style.Get(prop)
			if !v.IsSet {
				v.Text = unset
			}
			add(prop, want, v.Text, !v.IsUnknown)
		}
		isNone := func(text string) string { return strconv.FormatBool(strings.Trim(text, "none, ") == "") }
		color("color", is.Color)
		color("background-color", is.Background)
		word("visibility", is.Visibility, "visible")
		word("color-scheme", is.Scheme, "normal")
		image, display := style.Get("background-image"), style.Get("display")
		add("background-image", isNone(is.Image), strconv.FormatBool(!image.IsSet), !image.IsUnknown)
		add("display", isNone(is.Display), strconv.FormatBool(display.Text == "none"), !display.IsUnknown)
		opacity, ok := style.Opacity()
		add("opacity", is.Opacity, strconv.FormatFloat(opacity, 'g', 4, 64), ok)
	}
	return all
}

// readColor reads one as the script of the test writes it: "color(srgb 1 0.5 0 / 0.5)".
func readColor(text string) (c Color, ok bool) {
	text = strings.TrimSuffix(strings.TrimPrefix(text, "color(srgb "), ")")
	numbers := []float64{0, 0, 0, 1}
	for i, word := range strings.Fields(strings.ReplaceAll(text, "/", " ")) {
		if word == "none" {
			word = "0"
		}
		n, err := strconv.ParseFloat(word, 64)
		if err != nil || i > 3 {
			return c, false
		}
		numbers[i] = min(max(n, 0), 1)
	}
	return Color{numbers[0], numbers[1], numbers[2], numbers[3]}, true
}

func isNear(a, b Color) bool {
	if a.A < 0.004 && b.A < 0.004 {
		return true
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.03 }
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B) && near(a.A, b.A)
}
