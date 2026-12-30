package go4windhttp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
)

// testWidePages looks at what an open page says when it is wider than its window, and that is as
// narrow as a phone. It is a part of TestLiveInBrowser.
func testWidePages(t *testing.T, program string, seed uint64) {
	b := openBrowser(t, program)
	defer b.close()
	if err := b.do("POST", "/window/rect", map[string]any{"width": 500, "height": 800}, nil); err != nil {
		t.Fatal(err)
	}
	css := wideStyles(t)
	t.Run("hint", func(t *testing.T) { testHint(t, b, css) })
	t.Run("random", func(t *testing.T) { testRandomPages(t, b, css, seed) })
}

// testRandomPages follows the hints in random pages, without the two times two seconds that it takes
// each of them to show. Scrollbars take no room, as on a phone: where one box that scrolls is in
// another, it depends on what was there before whether Chrome makes room for one.
func testRandomPages(t *testing.T, b *driver, css string, seed uint64) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, "<!doctype html>\n<html><head><title>go4wind</title><style>%s\n* { scrollbar-width: none }</style></head><body></body></html>", css)
	}))
	defer srv.Close()
	if err := b.open(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	only, err := strconv.Atoi(os.Getenv("LIVE_PAGE"))
	isOne := err == nil
	compared, wrong, named := 0, 0, 0
	for i := range 150 {
		if isOne && i != only {
			continue
		}
		p := &widePage{Rand: rand.New(rand.NewPCG(seed, uint64(i))), browser: b}
		err := p.run()
		compared += p.steps
		named += p.named
		if err != nil {
			wrong++
			t.Errorf("LIVE_SEED=%d LIVE_PAGE=%d: %v\n%s", seed, i, err, strings.Join(p.log, "\n"))
		} else if isOne {
			t.Log(strings.Join(p.log, "\n"))
		}
	}
	t.Logf("%d compared, %d wrong, %d with no more than the name of the element", compared, wrong, named)
}

// open loads a page.
func (d *driver) open(url string) error {
	if err := d.do("POST", "/url", map[string]any{"url": url}, nil); err != nil {
		return err
	}
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		var isThere bool
		err := d.eval("return document.readyState === 'complete' && location.href === arguments[0]", &isThere, url)
		if isThere {
			return nil
		}
		if time.Since(start) > 10*time.Second {
			return cmp.Or(err, errors.New("the page does not load"))
		}
	}
}

// ---- the hint in a page ----

// testHint goes the whole way, from the app to what someone sees.
func testHint(t *testing.T, b *driver, css string) {
	src := &testSource{changes: make(chan bool), told: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	styles := Live(ctx, "/styles/", src)
	src.set(css, nil, false)
	row := `<nav id="row" class="flex gap-6">` + strings.Repeat(`<a class="px-4 whitespace-nowrap">A link in a row</a>`, 5) + `</nav>`
	bodies := map[string]string{
		"/wide":   "<body>" + row + "</body>",
		"/other":  `<body><p>Another page with the same row</p>` + row + "</body>",
		"/fits":   "<body><p>Some text</p></body>",
		"/hidden": `<body class="overflow-x-hidden">` + row + "</body>",
		"/field":  "<body>" + row + `<input></body>`,

		"/login": `<body><p>Some text</p>` +
			`<input name="email" class="border text-sm"><textarea name="note" class="border text-base md:text-sm"></textarea>` +
			`<input name="code" class="for-iphones"><input name="again" class="border text-sm"></body>`,
		"/plain": `<body><input name="kind" type="search" class="small"><p>Some text</p>` +
			`<div contenteditable name="text" class="small">Some text</div>` +
			`<input name="day" type="date" class="small"><select name="list" class="small"><option>One</option></select></body>`,
	}
	mux := http.NewServeMux()
	mux.Handle("/styles/", styles)
	const forPhones = `<meta name="viewport" content="width=device-width, initial-scale=1">`
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path, line := r.URL.Path, ""
		if rest, ok := strings.CutPrefix(path, "/phone"); ok {
			path, line = rest, forPhones
		} else if rest, ok := strings.CutPrefix(path, "/fixed"); ok {
			path, line = rest, strings.Replace(forPhones, "=1", "=1, maximum-scale=1", 1)
		}
		if bodies[path] == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'") // with this the script can't add any <style>
		fmt.Fprintf(w, "<!doctype html>\n<html><head><title>go4wind</title>%s%s</head>%s</html>", line, styles.Tags(), bodies[path])
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer srv.CloseClientConnections() // the page is still listening

	// look returns what the page shows, and as what it tells someone who can't see it.
	look := func() (text, role string) {
		t.Helper()
		var s struct{ Text, Role string }
		if err := b.eval(`const e = document.querySelector('pre[role]');
			return e && getComputedStyle(e).display !== 'none' ? { text: e.firstChild.data, role: e.getAttribute('role') } : {}`, &s); err != nil {
			t.Fatal(err)
		}
		return s.Text, s.Role
	}
	says := func(what, want, role string) {
		t.Helper()
		for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
			text, as := look()
			if strings.Contains(text, want) && as == role {
				return
			}
			if time.Since(start) > 5*pulse {
				t.Fatalf("%s: the page says %q as %q, not %q as %q", what, text, as, want, role)
			}
		}
	}
	saysNothing := func(what string) {
		t.Helper()
		time.Sleep(3 * pulse) // the script looks twice before it says something
		if text, _ := look(); text != "" {
			t.Fatalf("%s: the page says %q", what, text)
		}
	}
	open := func(path string) {
		t.Helper()
		if err := b.open(srv.URL + path); err != nil {
			t.Fatal(err)
		}
	}
	size := func(width int) {
		t.Helper()
		if err := b.do("POST", "/window/rect", map[string]any{"width": width, "height": 800}, nil); err != nil {
			t.Fatal(err)
		}
	}
	hint := `<nav id="row" class="flex gap-6">` + "\n\n" + `With "flex-wrap" it fits.`

	open("/fits")
	saysNothing("a page that fits")
	open("/hidden")
	saysNothing("a page that nobody can move")
	open("/wide")
	says("a page that is too wide", hint, "status")
	src.set(css, errors.New("an error in the styles"), false)
	says("an error in the styles", "an error in the styles", "alert")
	src.set(css, nil, false)
	says("no more error", hint, "status")
	size(1200)
	saysNothing("a wide window")
	size(500)
	says("a narrow window again", hint, "status")
	if err := b.click("pre[role] button"); err != nil {
		t.Fatal(err)
	}
	saysNothing("someone closed it")
	open("/other")
	saysNothing("the same on another page")

	var isApple bool
	if err := b.eval("sessionStorage.clear(); return /^Apple/.test(navigator.vendor)", &isApple); err != nil {
		t.Fatal(err)
	}
	if isApple { // it would scroll to the field
		open("/field")
		if err := b.eval("document.querySelector('input').focus()", nil); err != nil {
			t.Fatal(err)
		}
		saysNothing("someone is writing")
		if err := b.eval("document.activeElement.blur()", nil); err != nil {
			t.Fatal(err)
		}
		says("someone has finished writing", hint, "status")
	}

	if !b.isChromium { // the others can't be a phone
		return
	}
	if err := b.devTools("Emulation.setDeviceMetricsOverride", map[string]any{
		"width": 390, "height": 844, "screenWidth": 390, "screenHeight": 844, "deviceScaleFactor": 3, "mobile": true,
	}); err != nil {
		t.Fatal(err)
	}
	defer b.devTools("Emulation.clearDeviceMetricsOverride", nil)
	// On such a page what the script says is large enough to read all the same.
	isReadable := func(what string) {
		t.Helper()
		var size float64
		if err := b.eval("return parseFloat(getComputedStyle(document.querySelector('pre[role]')).fontSize) * visualViewport.scale", &size); err != nil {
			t.Fatal(err)
		}
		if size < 13 || size > 15 {
			t.Errorf("%s: the text is %v pixels high on the phone, not 14", what, size)
		}
	}
	small := "A phone shows this page 980 pixels wide and very small, because its <head> lacks\n\n" + forPhones
	open("/phone/fits")
	saysNothing("a page for phones")
	open("/phone/wide")
	says("a page for phones that is too wide", hint, "status")
	isReadable("a page for phones")
	open("/wide")
	says("a page that is not for phones", small, "status")
	isReadable("a page that is not for phones")
	src.set(css, errors.New("an error in the styles"), false)
	says("an error on a small page", "an error in the styles", "alert")
	isReadable("an error on a small page")
	src.set(css, nil, false)
	says("no more error on a small page", small, "status")
	if err := b.click("pre[role] button"); err != nil {
		t.Fatal(err)
	}
	open("/fits")
	saysNothing("someone closed it on another page")

	// An iPhone would make the page larger at a field with small text.
	if err := b.devTools("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	defer b.devTools("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": false})
	tap := func(name string) {
		t.Helper()
		if err := b.click("[name=" + name + "]"); err != nil {
			t.Fatal(err)
		}
	}
	tapFor := func(what, name string) { // about these it says something at once, or never
		t.Helper()
		tap(name)
		time.Sleep(pulse / 5)
		if text, _ := look(); text != "" {
			t.Fatalf("%s: the page says %q", what, text)
		}
	}
	email := `because its text has 14 pixels and not 16:` + "\n\n" + `<input name="email" class="border text-sm">` + "\n\n" +
		`With "text-base md:text-sm" in place of "text-sm" it stays as it is.`
	open("/phone/login")
	saysNothing("nobody tapped a field")
	tapFor("a field with larger text", "note")
	tapFor("a field whose text is larger on an iPhone", "code")
	tap("email")
	says("a field with small text", email, "status")
	tap("note")
	says("the page is still larger", email, "status")
	src.set(css, errors.New("an error in the styles"), false)
	says("an error after the field", "an error in the styles", "alert")
	src.set(css, nil, false)
	says("no more error after the field", email, "status")
	if err := b.click("pre[role] button"); err != nil {
		t.Fatal(err)
	}
	tapFor("someone closed it, and it is the same field again", "email")
	tap("again")
	says("another field", `<input name="again"`, "status")
	if err := b.eval("document.querySelector('[name=again]').className = 'border'", nil); err != nil {
		t.Fatal(err)
	}
	says("its text is larger now", "", "")
	open("/phone/plain")
	tap("kind")
	says("a field without a class for its size", `<input name="kind" class="small">`+"\n\n"+`With "text-base" it stays as it is.`, "status")
	open("/phone/plain?again")
	tapFor("a date", "day")
	tapFor("a list", "list")
	tap("text")
	says("a text that can be changed", `<div name="text" class="small">`, "status")
	open("/fixed/plain")
	tapFor("a page that no phone makes larger", "kind")
}

// ---- random pages ----

// A box is an element of a random page.
type box struct {
	tag     string
	classes []string
	attrs   string
	text    string
	in      []*box
	id      int
}

// widePage is a random page in the browser, and the one who follows its hints.
type widePage struct {
	*rand.Rand
	browser *driver
	body    *box
	dir     string // "rtl" for a page in Hebrew or Arabic
	last    int    // the number of the last box
	log     []string
	steps   int
	named   int // how often a hint had no advice
}

// wideShown is what the browser says about the page.
type wideShown struct {
	Hint          string
	Width, Window float64
	Changed       string
}

var (
	wideName   = regexp.MustCompile(`^<[\w-]+ id="b(\d+)"`)
	wideAdvice = regexp.MustCompile(`^With "([^"]+)"(?:, or "\[[^"]+" in Tailwind 3,)?(?: in place of "([^"]+)")? (it|this part) fits`)
	wideAround = regexp.MustCompile(`^In a box with "([^"]+)" (it|this part) fits`)
)

// wideLook puts a page into the browser, and asks the functions of live.js for its hint. They must leave
// everything as it was, with nothing on its slow way back: in these pages every change takes a second.
// Whoever is writing in a field goes on writing, and a browser can take a moment to find that the field
// is gone. In Safari they never look while someone is, so there it is a button that has the focus. The
// clock stands still, because the functions stop when they take too long.
//
// When something is not back in its place, they draw the page from nothing. That is rare, so in every
// second step <body> says that it has moved. Then the page also has animations, some endless and some
// that have ended, and all that is new fades in. Nothing of that may begin again. In Safari only this
// counts then, and not where the boxes are: some heights are others there after each change of a color.
var wideLook = func() string {
	_, code, _ := strings.Cut(liveJS, "  const isSafari = ")
	code, _, _ = strings.Cut(code, "  function connect()")
	return `const [isSafari, whyWide] = (() => {
			const performance = { now: () => 0 };
			const isSafari = ` + code + `
			return [isSafari, whyWide];
		})();
		const [body, dir, step] = arguments, view = document.scrollingElement, isFromNothing = step % 2;
		document.adoptedStyleSheets = []; // Safari keeps the one from the step before
		document.body.outerHTML = body;
		view.dir = dir;
		view.className = '` + wideSlow + `' + (isFromNothing ? ' ` + wideMoves + `' : '');
		const look = async () => {
			document.querySelector(isSafari ? 'button' : 'input, button')?.focus({ preventScroll: true });
			for (const e of document.querySelectorAll('.overflow-x-auto')) e.scrollLeft = dir ? -7 : 7;
			view.scrollLeft = dir ? -5 : 5;
			const animations = () => document.getAnimations();
			for (const a of animations()) {
				if (a.transitionProperty || a.effect.getTiming().iterations === 1) a.finish();
				else a.currentTime = 1e5;
			}
			let x = 0;
			if (isFromNothing) document.body.getBoundingClientRect = () => new DOMRect(x++, 0, 9, 9);
			const boxes = isSafari && isFromNothing ? [] : [...document.querySelectorAll('*')];
			const state = () => [
				isSafari || document.adoptedStyleSheets.length,
				'focus on ' + document.activeElement.id,
				view.outerHTML,
				animations().map((a) => [a.transitionProperty ?? a.animationName, a.effect.target.id, Math.round(a.currentTime / 1e4)].join(' ')).sort().join(),
				...boxes.map((e) => {
					const { x, y, width, height } = Element.prototype.getBoundingClientRect.call(e);
					return e.id + ': ' + [x, y, width, height, e.scrollLeft].map(Math.round);
				}),
			];
			const before = state();
			const width = view.scrollWidth, window = view.clientWidth;
			const hint = width > window + 1 ? whyWide(view) ?? 'nobody can move it' : '';
			if (step === 1) await new Promise((done) => setTimeout(done, 50));
			const after = state();
			return { hint, width, window, changed: before.flatMap((s, i) => (after[i] === s ? [] : s + ' → ' + after[i])).join('; ') };
		};
		// A picture has a width only once it is there, also one in a data: address.
		return Promise.all([...document.images].map((i) => i.decode().catch(() => {}))).then(look);`
}()

func (p *widePage) run() error {
	if p.IntN(6) == 0 {
		p.dir = "rtl"
	}
	p.body = p.box("body", p.oneOf("", "p-4", "bg-white", "min-h-screen"))
	for range 1 + p.IntN(4) {
		p.body.in = append(p.body.in, p.part(0))
	}
	var before wideShown
	said := map[string]bool{}
	expect := ""
	for {
		p.steps++
		page := p.body.html()
		p.log = append(p.log, strings.TrimSpace(p.dir+" "+page))
		var s wideShown
		if err := p.browser.eval(wideLook, &s, page, p.dir, p.steps); err != nil {
			return err
		}
		p.log = append(p.log, fmt.Sprintf("%v of %v pixels: %q", s.Width, s.Window, s.Hint))
		over := s.Width - s.Window
		switch {
		case s.Changed != "":
			return fmt.Errorf("the look changed the page: %s", s.Changed)
		case expect == "it" && over > 1:
			return errors.New("the page does not fit, although the hint says so")
		case expect == "this part" && s.Width > before.Width+1:
			return errors.New("the page got wider")
		case over <= 1:
			return nil
		case s.Hint == "" || s.Hint == "nobody can move it":
			return fmt.Errorf("the page is too wide, and says nothing: %s", s.Hint)
		case said[s.Hint]:
			return errors.New("the hint is the same once more")
		case p.steps > 100:
			return errors.New("the page has more and more hints")
		}
		said[s.Hint] = true
		before = s
		name, advice, _ := strings.Cut(s.Hint, "\n\n")
		m := wideName.FindStringSubmatch(name)
		if m == nil {
			return errors.New("the hint names no element of the page")
		}
		id, _ := strconv.Atoi(m[1])
		b, around := p.body.find(id)
		if b == nil {
			return errors.New("there is no such element")
		}
		if m := wideAdvice.FindStringSubmatch(advice); m != nil {
			old := strings.Fields(m[2])
			if slices.ContainsFunc(old, func(c string) bool { return !slices.Contains(b.classes, c) }) {
				return errors.New("the element does not have this class")
			}
			b.classes = slices.DeleteFunc(b.classes, func(c string) bool { return slices.Contains(old, c) })
			b.classes = append(b.classes, strings.Fields(m[1])...)
			expect = m[3]
		} else if m := wideAround.FindStringSubmatch(advice); m != nil {
			scroller := p.box("div", m[1])
			scroller.in = []*box{b}
			around.in[slices.Index(around.in, b)] = scroller
			// It takes the place in a grid.
			isPlace := func(c string) bool { return strings.HasPrefix(c, "col-span-") }
			if i := slices.IndexFunc(b.classes, isPlace); i >= 0 {
				scroller.classes = append(scroller.classes, b.classes[i])
				b.classes = slices.Delete(b.classes, i, i+1)
			}
			expect = m[2]
		} else if advice == "" || strings.HasPrefix(advice, "Nothing makes room for it, because it is absolute.") {
			p.named++
			// Whoever wrote the page finds another way, or does without it.
			if around == nil {
				return errors.New("the hint names the whole page, without a way out")
			}
			around.in = slices.DeleteFunc(around.in, func(in *box) bool { return in == b })
			expect = "" // the others can take its place
		} else {
			return errors.New("this advice is not known")
		}
	}
}

func (p *widePage) box(tag string, classes ...string) *box {
	p.last++
	return &box{tag: tag, classes: strings.Fields(strings.Join(classes, " ")), id: p.last}
}

func (b *box) html() string {
	var s strings.Builder
	fmt.Fprintf(&s, `<%s id="b%d" class="%s"%s>%s`, b.tag, b.id, html.EscapeString(strings.Join(b.classes, " ")), b.attrs, b.text)
	for _, b := range b.in {
		s.WriteString(b.html())
	}
	if b.tag != "img" && b.tag != "input" {
		s.WriteString("</" + b.tag + ">")
	}
	return s.String()
}

// find returns the box with a number, and the one around it.
func (b *box) find(id int) (found, around *box) {
	if b.id == id {
		return b, nil
	}
	for _, in := range b.in {
		if found, around := in.find(id); found != nil {
			return found, cmp.Or(around, b)
		}
	}
	return nil, nil
}

func (p *widePage) oneOf(list ...string) string { return list[p.IntN(len(list))] }

// wideClasses are what the pages have, apart from what the hints say. In braces it is one of them,
// as in @source inline.
var wideClasses = []string{
	"bg-white", "min-h-screen", "sr-only", "relative", "absolute", "fixed", "contents", "flex", "grid", "hidden",
	"inline-flex", "inline-block", "table", "table-auto", "truncate", "whitespace-nowrap", "container", "border",
	"flex-1", "flex-col", "flex-nowrap", "flex-wrap", "shrink-0", "items-center", "justify-between", "justify-center",
	"ml-auto", "mx-auto", "top-0", "left-{0,40,64,1/2}", "right-0", "inset-0", "translate-x-full", "-translate-x-1/2", "col-span-{2,6}",
	"overflow-{hidden,auto,x-auto,x-hidden}",
	"gap-{2,6,12}", "space-x-8", "text-{xs,sm,6xl,8xl}",
	"w-{full,fit,screen,16,64,72,96,120,200,[600px],[50rem]}", "min-w-{full,0,64,120,160,[600px]}", "max-w-{none,xs,lg,3xl,7xl}",
	"grid-cols-{1,2,3,5,12}",
}

// wideLater are the classes that a hint can put md: in front of.
var wideLater = []string{
	"ml-{12,64,72}", "mx-{4,12,24}", "p-{4,8,20}", "px-{3,4,12,24}", "pl-{20,64}", "-mx-4",
	"w-{full,fit,screen,64,72,96,120,200,[600px],[50rem]}", "min-w-{full,64,120,160,[600px]}", "grid-cols-{1,2,3,5,12}", "truncate",
}

// wideSlow has the classes with which every change takes a second, and wideMoves those for what moves.
const (
	wideSlow  = "transition-all **:transition-all duration-1000 **:duration-1000"
	wideMoves = "**:starting:opacity-0 **:nth-3:animate-pulse **:nth-4:animate-[pulse_1s]"
)

// wideStyles returns a stylesheet of Tailwind 4 with all of them.
func wideStyles(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var input strings.Builder
	fmt.Fprintln(&input, `@import "tailwindcss" source(none);`)
	for _, c := range slices.Concat(wideClasses, wideLater, strings.Fields(wideSlow+" "+wideMoves), []string{
		"min-w-0", "max-w-full", "whitespace-normal", "break-words", "wrap-anywhere",
	}) {
		fmt.Fprintf(&input, "@source inline(\"%s\");\n", c)
	}
	for _, c := range wideLater {
		fmt.Fprintf(&input, "@source inline(\"md:%s\");\n", c)
	}
	input.WriteString(`@source inline("border {,md:}text-{sm,base}");
@layer components {
	.small { font-size: 0.8rem }
	.for-iphones {
		font-size: 0.875rem;
		@media (pointer: coarse) {
			@supports (-webkit-touch-callout: none) { &:focus { font-size: 1rem } }
		}
	}
}
`)
	file := filepath.Join(dir, "input.css")
	if err := os.WriteFile(file, []byte(input.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := go4wind.Build(go4wind.Options{Input: file})
	if err != nil {
		t.Fatal(err)
	}
	return res.CSS
}

// part returns a part of a page, such as a header, a card or a table.
func (p *widePage) part(depth int) *box {
	if depth > 3 || p.IntN(4) == 0 {
		return p.leaf()
	}
	in := func(b *box, n int) *box {
		for range n {
			b.in = append(b.in, p.part(depth+1))
		}
		return b
	}
	switch p.IntN(12) {
	case 0, 1, 2: // a row of links or buttons
		row := p.box(p.oneOf("div", "nav", "header"), p.oneOf("flex", "flex", "flex", "inline-flex"),
			p.oneOf("", "gap-2", "gap-6", "gap-12", "space-x-8"), p.oneOf("", "items-center", "justify-between", "justify-center"),
			p.oneOf("", "", "ml-auto", "flex-nowrap", "px-4", "w-full"))
		for range 2 + p.IntN(6) {
			item := p.leaf()
			if p.IntN(3) == 0 {
				item.classes = append(item.classes, p.oneOf("shrink-0", "flex-1", "whitespace-nowrap", "ml-auto"))
			}
			row.in = append(row.in, item)
		}
		return row
	case 3: // room for a sidebar
		row := p.box("div", p.oneOf("", "flex", "flex min-h-screen"))
		side := p.box("aside", p.oneOf("fixed top-0 left-0", "hidden", "absolute left-0"), "w-64")
		side.in = append(side.in, p.leaf())
		row.in = append(row.in, side, in(p.box("main", p.oneOf("ml-64", "ml-72", "pl-64"), p.oneOf("", "flex-1", "flex-1 p-8")), 1+p.IntN(2)))
		return row
	case 4: // a card with a width of its own
		return in(p.box("div", p.oneOf("w-96", "w-120", "w-[600px]", "min-w-120", "min-w-[600px]", "w-full mx-12", "w-full", "w-screen", "max-w-lg", "w-fit", "w-64"),
			p.oneOf("", "p-4", "p-8", "p-20", "mx-auto", "border", "-mx-4", "relative")), 1+p.IntN(3))
	case 5: // a table
		table := p.box("table", p.oneOf("", "min-w-full", "w-full", "table-auto", "min-w-160"))
		body := p.box("tbody")
		table.in = append(table.in, body)
		columns := 2 + p.IntN(7)
		for range 1 + p.IntN(3) {
			tr := p.box("tr")
			for range columns {
				td := p.box("td", p.oneOf("", "px-3", "px-4", "whitespace-nowrap"))
				td.text = p.oneOf("Name", "Some text", "2026-12-30", "someone@example.org")
				if p.IntN(6) == 0 {
					label := p.box("span", "sr-only")
					label.text = "Only for screen readers"
					td.in = append(td.in, label)
				}
				tr.in = append(tr.in, td)
			}
			body.in = append(body.in, tr)
		}
		if p.IntN(2) == 0 {
			return table
		}
		around := p.box("div", p.oneOf("overflow-x-auto", "overflow-auto", "overflow-hidden", "overflow-x-hidden", "border"), p.oneOf("", "relative"))
		around.in = append(around.in, table)
		return around
	case 6, 7: // columns
		grid := p.box("div", "grid", p.oneOf("grid-cols-2", "grid-cols-3", "grid-cols-5", "grid-cols-12", "grid-cols-1", ""), p.oneOf("", "gap-2", "gap-6"))
		in(grid, 2+p.IntN(5))
		if p.IntN(3) == 0 {
			wide := grid.in[p.IntN(len(grid.in))]
			wide.classes = append(wide.classes, p.oneOf("col-span-2", "col-span-6"))
		}
		return grid
	case 8: // something that shows only at times
		around := p.box("div", "relative", p.oneOf("", "inline-block", "ml-auto w-16"))
		around.in = append(around.in, p.leaf())
		menu := p.box("div", "absolute", p.oneOf("left-0", "left-40", "right-0", "left-64", "left-1/2 -translate-x-1/2", "right-0 translate-x-full"),
			p.oneOf("w-64", "w-96", "w-[600px]"))
		around.in = append(around.in, in(menu, 1))
		return around
	case 9:
		return in(p.box("div", "contents"), 1+p.IntN(2))
	case 10:
		return in(p.box("div", "flex flex-col", p.oneOf("", "items-center", "gap-6")), 1+p.IntN(3))
	}
	return in(p.box(p.oneOf("section", "div", "main"), p.oneOf("", "container mx-auto px-4", "p-4", "max-w-7xl mx-auto", "px-24", "overflow-hidden")), 1+p.IntN(3))
}

// leaf returns a text, a picture or the like.
func (p *widePage) leaf() *box {
	switch p.IntN(10) {
	case 0:
		b := p.box("h1", p.oneOf("text-6xl", "text-8xl", "text-sm"))
		b.text = p.oneOf("Welcome", "Internationalization", "Some words in a row")
		return b
	case 1:
		b := p.box("img", p.oneOf("", "w-64", "w-[600px]", "max-w-none"))
		b.attrs = ` alt="" src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='` + p.oneOf("80", "700") + `' height='20'/%3E"`
		return b
	case 2:
		b := p.box("pre")
		b.text = "go run github.com/example/project/cmd/tool@latest -input file.css"
		return b
	case 3:
		b := p.box("input", p.oneOf("", "w-full", "w-96", "w-[600px]", "min-w-64"))
		return b
	case 4:
		b := p.box("code", p.oneOf("", "text-xs"))
		b.text = "https://example.org/a/rather/long/address/that/no/browser/breaks/by/itself"
		return b
	case 5, 6:
		b := p.box("a", p.oneOf("", "px-4", "px-12", "whitespace-nowrap", "whitespace-nowrap px-4"))
		b.text = p.oneOf("Home", "Our products", "Sign in", "Documentation and help")
		return b
	}
	b := p.box(p.oneOf("p", "span", "div", "button"), p.oneOf("", "truncate", "text-sm", "px-4"))
	b.text = p.oneOf("Some text", "A sentence that is a bit longer than all others here, so that it takes some lines", "Yes")
	return b
}
