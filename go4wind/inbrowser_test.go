package go4wind

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4windmerge"
)

// TestInBrowser compares what Check says about random pages with what a browser makes of
// them, and so for the lists of classes that go4windmerge makes shorter. It needs Chrome or
// Chromium, which CHROME can name, and runs only with a seed for the pages in BROWSER_SEED.
// reference/fuzz/hunt.mjs has it run every night.
func TestInBrowser(t *testing.T) {
	seed, err := strconv.ParseUint(os.Getenv("BROWSER_SEED"), 10, 64)
	if err != nil {
		t.Skip("there is no seed in BROWSER_SEED")
	}
	for _, version := range []int{3, 4} {
		for _, about := range []struct {
			name    string
			compare func(randomPages, *testing.T) disagreement
		}{
			{"classes", randomPages.compareClasses},
			{"merged", randomPages.compareMerged},
			{"own", randomPages.compareOwn},
			{"fields", randomPages.compareFields},
			{"texts", randomPages.compareTexts},
			{"sticky", randomPages.compareSticky},
			{"mouse", randomPages.compareMouse},
			{"keyboard", randomPages.compareKeyboard},
			{"values", randomPages.compareValues},
			{"scheme", randomPages.compareScheme},
		} {
			if about.name == "own" && version == 3 {
				continue // there the project's rules don't win because of a layer
			}
			t.Run(fmt.Sprintf("%s-%d", about.name, version), func(t *testing.T) {
				t.Parallel()
				d := about.compare(randomPages{Rand: rand.New(rand.NewPCG(seed, uint64(version))), version: version}, t)
				t.Logf("%s with Tailwind %d: %d compared, %d wrong, and %d times the changes are not enough", about.name, version, d.compared, len(d.wrong), d.unhelpful)
				slices.SortStableFunc(d.wrong, func(a, b string) int { return len(a) - len(b) })
				for _, one := range d.wrong[:min(3, len(d.wrong))] {
					t.Error(one)
				}
				if d.compared < 100 {
					t.Error("Check says next to nothing about these pages")
				}
				if d.unhelpful*50 > d.compared {
					t.Errorf("in %d cases the changes are not enough, such as %s", d.unhelpful, d.example)
				}
			})
		}
	}
}

// disagreement is what a browser has another opinion on.
type disagreement struct {
	compared  int
	wrong     []string
	unhelpful int    // with the changes that a message names nothing gets better
	example   string // of these, the shortest one
}

func (d *disagreement) add(what string, p markup, message string) {
	d.wrong = append(d.wrong, fmt.Sprintf("%s\n%s\n%s", message, what, p))
}

func (d *disagreement) addUnhelpful(p markup, message string) {
	d.unhelpful++
	if text := message + "\n" + p.String(); d.example == "" || len(text) < len(d.example) {
		d.example = text
	}
}

// ---- what Check says ----

// project returns a project with these pages. Their files have their numbers as names.
func (r randomPages) project(t *testing.T, pages []markup) Options {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"in.css": `@import "tailwindcss" source(none); @source "./pages";` + "\n" + r.css}
	if r.version == 3 {
		files = map[string]string{
			"in.css":             "@tailwind base; @tailwind components; @tailwind utilities;\n" + r.css,
			"tailwind.config.js": cmp.Or(r.config, "module.exports = { content: ['./pages/*.html'], future: { hoverOnlyWhenSupported: true } }"),
		}
	}
	for i, p := range pages {
		files[fmt.Sprintf("pages/%d.html", i)] = p.String()
	}
	if err := os.Mkdir(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Options{Dir: dir, Input: filepath.Join(dir, "in.css")}
}

func (r randomPages) build(t *testing.T, pages []markup) string {
	t.Helper()
	res, err := Build(r.project(t, pages))
	if err != nil {
		t.Fatal(err)
	}
	return res.CSS
}

// judged is a page that Check says something about.
type judged struct {
	markup
	problems []Problem
	after    markup // with the changes that the messages name
	css      string // what the stylesheet of this page has, if each one has its own
}

func (j judged) messages() string {
	var all []string
	if j.css != "" {
		all = append(all, j.css)
	}
	for _, p := range j.problems {
		all = append(all, fmt.Sprintf("line %d: %s", p.Line, p.Message))
	}
	return strings.Join(all, "\n")
}

// judge returns the pages with a message that has these words, and the CSS for them with
// and without the changes.
func (r randomPages) judge(t *testing.T, pages []markup, words string) (found []judged, css string) {
	t.Helper()
	res, err := Check(r.project(t, pages), CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	all := make([]judged, len(pages))
	for _, p := range res.Problems {
		if i, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(p.File), ".html")); err == nil && strings.Contains(p.Message, words) {
			all[i].problems = append(all[i].problems, p)
		}
	}
	for i, j := range all {
		if j.problems == nil {
			continue
		}
		j.markup, j.after = pages[i], slices.Clone(pages[i])
		for _, p := range j.problems {
			j.after.follow(p)
		}
		found = append(found, j)
		pages = append(pages, j.after)
	}
	return found, r.build(t, pages)
}

var quotedRe = regexp.MustCompile(`"([^"]+)"`)

func quoted(text string) (names []string) {
	for _, m := range quotedRe.FindAllStringSubmatch(text, -1) {
		names = append(names, m[1])
	}
	return names
}

// follow makes the changes that a message names, if it names any.
func (p markup) follow(problem Problem) {
	reason, advice, ok := strings.Cut(problem.Message, "; ")
	if !ok {
		return
	}
	if _, because, ok := strings.Cut(reason, "because "); ok {
		reason = because
	}
	line, names := problem.Line-1, quoted(advice)
	var add, drop []string
	switch verb, _, _ := strings.Cut(advice, " "); {
	case verb == "load": // a plugin
	case verb == "leave" && names == nil: // it, or them
		drop = quoted(reason)
	case verb == "leave":
		drop = names
	case strings.Contains(advice, " in its place"):
		add, drop = names, quoted(reason)
	case verb == "write": // one in place of the other
		add, drop = names[:1], names[1:]
	case verb == "add":
		add = strings.Fields(strings.Join(names, " "))
	default:
		panic("what to do with: " + advice)
	}
	indent := func(line int) int { return len(p[line]) - len(strings.TrimLeft(p[line], "\t")) }
	if strings.Contains(advice, " around it") {
		for at := indent(line); indent(line) >= at; {
			line--
		}
	}
	p.change(line, add, drop)
}

var classesRe = regexp.MustCompile(` class="([^"]*)"`)

// change gives the element in a line other classes.
func (p markup) change(line int, add, drop []string) {
	var classes []string
	if m := classesRe.FindStringSubmatch(p[line]); m != nil {
		classes = strings.Fields(m[1])
	}
	classes = append(slices.DeleteFunc(classes, func(class string) bool { return slices.Contains(drop, class) }), add...)
	start := strings.TrimSuffix(classesRe.ReplaceAllString(p[line], ""), ">")
	if len(classes) > 0 {
		start += ` class="` + strings.Join(classes, " ") + `"`
	}
	p[line] = start + ">"
}

// marked returns the HTML for the browser, with a mark at the element that a message is about.
func (p markup) marked(problem Problem) string {
	p = slices.Clone(p)
	p[problem.Line-1] = strings.TrimSuffix(p[problem.Line-1], ">") + " data-target>"
	return p.String()
}

// ---- and what a browser does ----

// question is what a browser is asked about groups of pieces of HTML.
type question struct {
	CSS     string     `json:"css"`
	Other   string     `json:"other"` // the stylesheet that lookWithOther compares with
	Width   int        `json:"width"` // of the screen
	Look    string     `json:"look"`  // the function in testdata/inbrowser.js that looks at them
	Groups  [][]string `json:"groups"`
	Sheets  []string   `json:"sheets"` // for "scheme"
	isPhone bool       // without a mouse
	isDark  bool       // the system has the dark theme
}

// ask returns an answer for each piece.
func (q question) ask(t *testing.T) [][]string {
	t.Helper()
	text, err := json.Marshal(q) // which writes < as \u003c
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile("../testdata/inbrowser.js")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("", "browser") // it can still write there when it has ended
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "page.html")
	page := fmt.Sprintf(`<!doctype html><meta charset="utf-8"><body><script type="application/json">%s</script><script>%s</script>`, text, script)
	if err := os.WriteFile(file, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	pointer := "primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4"
	if q.isPhone {
		pointer = "primaryHoverType=1,availableHoverTypes=1,primaryPointerType=2,availablePointerTypes=2"
	}
	if q.isDark {
		pointer += ",preferredColorScheme=0"
	}
	args := []string{"--headless", "--dump-dom", "--user-data-dir=" + filepath.Join(dir, "profile"), "--blink-settings=" + pointer, "--hide-scrollbars",
		"--no-first-run", "--disable-background-networking", "--disable-component-update", "--disable-gpu"}
	if os.Getuid() == 0 {
		args = append(args, "--no-sandbox") // it does not start otherwise
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser(t), append(args, "file:///"+strings.TrimPrefix(filepath.ToSlash(file), "/"))...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var result struct {
		Answers [][]string
		Error   string
	}
	_, answer, _ := strings.Cut(string(out), "<pre>")
	answer, _, ok := strings.Cut(answer, "</pre>")
	if err != nil || !ok {
		t.Fatalf("the browser gives no answer: %v\n%s", err, stderr.String())
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(answer)), &result); err != nil || result.Error != "" {
		t.Fatal(err, result.Error)
	}
	return result.Answers
}

// browser returns the program to start.
func browser(t *testing.T) string {
	t.Helper()
	if name := os.Getenv("CHROME"); name != "" {
		return name
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if name, err := exec.LookPath(name); err == nil {
			return name
		}
	}
	t.Fatal("there is no Chrome or Chromium. If it is in another place, say so in CHROME")
	return ""
}

// ---- comparing ----

// compareClasses has lists of classes. One that has no effect changes nothing.
func (r randomPages) compareClasses(t *testing.T) (d disagreement) {
	lists, _ := r.lists(t, 4000)
	var pages []markup
	for _, list := range lists {
		if r.IntN(3) == 0 {
			i := r.IntN(len(list))
			if list[i] = r.pick("md: lg: sm: max-sm: hover: !") + list[i]; r.version == 4 && list[i][0] == '!' {
				list[i] = list[i][1:] + "!"
			}
		}
		in := markup{"text", "<span>one</span><b>two</b>"}
		tag := r.pick("div div div a p span button ul input img h1 table textarea")
		switch tag {
		case "ul":
			in = markup{"<li>a</li><li>b</li>"}
		case "table":
			in = markup{"<tr><td>a</td><td>b</td></tr>"}
		}
		pages = append(pages, elem(tag, list, in))
	}
	found, css := r.judge(t, pages, " no effect")
	css = regexp.MustCompile(`([^\\]):hover\b`).ReplaceAllString(css, "$1.is-hover")
	for _, width := range []int{500, 1280} {
		d.compareWithout(t, question{CSS: css, Width: width, Look: "styles"}, found, "is-hover")
	}
	return d
}

// compareWithout asks what changes without the classes that have no effect. state is a class
// that an element also gets, for one such as :hover.
func (d *disagreement) compareWithout(t *testing.T, q question, found []judged, state string) {
	var messages []string
	for _, j := range found {
		for _, p := range j.problems {
			lost, _, _ := strings.Cut(p.Message, " no effect")
			for _, class := range [][]string{nil, {state}} {
				with, without := slices.Clone(j.markup), slices.Clone(j.markup)
				with.change(p.Line-1, class, nil)
				without.change(p.Line-1, class, quoted(lost))
				q.Groups, messages = append(q.Groups, []string{with.String(), without.String()}), append(messages, p.Message)
			}
		}
	}
	for i, answers := range q.ask(t) {
		if d.compared++; answers[1] != "" {
			d.add(fmt.Sprintf("Without it, on %d pixels: %s", q.Width, answers[1]), markup{q.Groups[i][0]}, messages[i])
		}
	}
}

// compareMerged has lists of classes too. What go4windmerge leaves of one looks as if each
// class were in the stylesheet at its place in the list.
func (r randomPages) compareMerged(t *testing.T) (d disagreement) {
	lists, css := r.lists(t, 4000)
	merger := go4windmerge.New(css)
	q := question{CSS: css, Width: 1280, Look: "lists"}
	for _, list := range lists {
		last := len(list) - 1
		if list[last] == "text-[13px]" {
			continue // for this one the line height of text-sm goes too, as with tailwind-merge
		}
		// A class that takes others away can go too, because of one behind it. So
		// only the last one is new
		list = append(strings.Fields(merger.Merge(list[:last]...)), list[last])
		if all, left := strings.Join(list, " "), merger.Merge(list...); left != all {
			q.Groups = append(q.Groups, []string{all, left})
		}
	}
	for i, answers := range q.ask(t) {
		if d.compared++; answers[1] != "" {
			d.add(answers[1], markup{q.Groups[i][1]}, q.Groups[i][0]+" becomes")
		}
	}
	return d
}

// compareFields has form fields without the plugin that they were written for. A checkbox has
// other styles with a class that sets its color, but is drawn in the same way.
func (r randomPages) compareFields(t *testing.T) (d disagreement) {
	var pages []markup
	for range 2000 {
		pages = append(pages, elem("p", nil, r.field()))
	}
	found, css := r.judge(t, pages, " no effect, because ")
	css = regexp.MustCompile(`([^\\]):focus(?:-visible)?\b`).ReplaceAllString(css, "$1.is-focus")
	d.compareWithout(t, question{CSS: css, Width: 1280, Look: "pixels"}, found, "is-focus")
	return d
}

var moreRe = regexp.MustCompile(` and (\d+) more of Tailwind's classes `)

// compareOwn has rules of the project's own in no layer, against which classes of Tailwind 4
// lose. A message is about all of these.
func (r randomPages) compareOwn(t *testing.T) (d disagreement) {
	pages, rules := r.own(t, 2000)
	r.css = strings.Join(rules, "\n")
	res, err := Check(r.project(t, pages), CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	q := question{CSS: r.build(t, pages), Width: 1280, Look: "styles"}
	var found []Problem
	for _, p := range res.Problems {
		if !strings.Contains(p.Message, " is in no layer") {
			continue
		}
		page := pages[p.Line-2]
		group := []string{page.String()}
		for _, class := range classesOf(page, p) {
			without := slices.Clone(page)
			without.change(0, nil, []string{class})
			group = append(group, without.String())
		}
		found, q.Groups = append(found, p), append(q.Groups, group)
	}
	for i, answers := range q.ask(t) {
		p := found[i]
		page := pages[p.Line-2]
		about, lost := 1, 0
		if more := moreRe.FindStringSubmatch(p.Message); more != nil {
			n, _ := strconv.Atoi(more[1])
			about += n
		}
		for j, class := range classesOf(page, p) {
			if strings.HasPrefix(class, "text-") && strings.Contains(answers[j+1], ": line-height is ") {
				answers[j+1] = "" // that one is left of text-lg, and no message says so
			}
			if answers[j+1] == "" {
				lost++
			}
		}
		page = append(markup{rules[p.Line-2]}, page...)
		if d.compared += about; answers[1] != "" {
			d.add("Without it: "+answers[1], page, p.Message)
		} else if lost < about {
			d.add(fmt.Sprintf("Only %d of them: %q", lost, answers[2:]), page, p.Message)
		}
	}
	return d
}

// classesOf returns Tailwind's classes of an element for compareOwn, and as the first one that
// which the message names.
func classesOf(page markup, p Problem) []string {
	classes := strings.Fields(classesRe.FindStringSubmatch(page[0])[1])
	classes = slices.DeleteFunc(classes[:len(classes)-1], func(class string) bool { return class == p.Class }) // the last one is the project's
	return append([]string{p.Class}, classes...)
}

var (
	screensRe = regexp.MustCompile(` (?:cuts nothing off|never sticks) on screens (.*?), because `)
	widthsRe  = regexp.MustCompile(`^(?:narrower than ([\d.]+)px|from ([\d.]+)px on|from ([\d.]+)px to ([\d.]+)px)$`)
)

// isFor reports whether a message is about a screen of this width.
func isFor(message string, width int) bool {
	screens := screensRe.FindStringSubmatch(message)
	if screens == nil {
		return true
	}
	return slices.ContainsFunc(regexp.MustCompile(`, | and `).Split(screens[1], -1), func(one string) bool {
		var n [4]float64
		for i, text := range widthsRe.FindStringSubmatch(one)[1:] {
			n[i], _ = strconv.ParseFloat(text, 64)
		}
		w := float64(width)
		return n[0] > 0 && w < n[0] || n[1] > 0 && w >= n[1] || n[2] > 0 && w >= n[2] && w <= n[3]
	})
}

// compareTexts has long texts that truncate does not cut off.
func (r randomPages) compareTexts(t *testing.T) (d disagreement) {
	var pages []markup
	for range 2000 {
		pages = append(pages, elem("main", nil, r.amid(r.text(1+r.IntN(4), false, false), false, false)...))
	}
	found, css := r.judge(t, pages, " cuts nothing off")
	for _, width := range []int{375, 700, 800, 1100, 1400} {
		q := question{CSS: css, Width: width, Look: "text"}
		for _, j := range found {
			q.Groups = append(q.Groups, []string{j.String(), j.after.String()})
		}
		for i, answers := range q.ask(t) {
			j := found[i]
			about := 0
			for _, p := range j.problems {
				if isFor(p.Message, width) {
					about++
				}
			}
			switch d.compared += about; {
			case about == 0:
			case answers[0] == "cut off":
				d.add(fmt.Sprintf("It is, on %d pixels", width), j.markup, j.messages())
			case answers[0] == "too long" && answers[1] == "too long":
				d.addUnhelpful(j.markup, j.messages())
			}
		}
	}
	return d
}

// compareSticky has elements that are to stick, but never do.
func (r randomPages) compareSticky(t *testing.T) (d disagreement) {
	var pages []markup
	for range 2000 {
		pages = append(pages, r.scrolling(1+r.IntN(4)))
	}
	found, css := r.judge(t, pages, " never sticks")
	for _, width := range []int{375, 700, 800, 1100} {
		q := question{CSS: css, Width: width, Look: "sticky"}
		for _, j := range found {
			q.Groups = append(q.Groups, []string{j.String(), j.after.String()})
		}
		for i, answers := range q.ask(t) {
			j := found[i]
			about := 0
			for _, p := range j.problems {
				if isFor(p.Message, width) {
					about = 1
				}
			}
			switch d.compared += about; {
			case about == 0:
			case answers[0] == "sticks":
				d.add(fmt.Sprintf("It does, on %d pixels", width), j.markup, j.messages())
			case answers[0] == "never sticks" && answers[1] == "never sticks":
				d.addUnhelpful(j.markup, fmt.Sprintf("%d pixels, %s: ", width, answers[1])+j.messages())
			}
		}
	}
	return d
}

// compareMouse has buttons that nobody sees without a mouse.
func (r randomPages) compareMouse(t *testing.T) (d disagreement) {
	var pages []markup
	for range 3000 {
		pages = append(pages, r.hovered())
	}
	found, css := r.judge(t, pages, " needs a mouse")
	var q question
	for _, j := range found {
		q.Groups = append(q.Groups, []string{j.marked(j.problems[0]), j.after.marked(j.problems[0])})
	}
	q.CSS = css + "*, ::before, ::after { transition: none !important }"
	q.Width, q.Look, q.isPhone = 390, "seen", true
	onPhone := q.ask(t)
	q.Look, q.isPhone = "seen with the focus", false
	withFocus := q.ask(t)
	for i, j := range found {
		d.compared++
		switch {
		case onPhone[i][0] != "none":
			d.add("It is seen on a phone", j.markup, j.messages())
		case onPhone[i][1] != "all":
			d.addUnhelpful(j.markup, "On a phone: "+j.messages())
		case !strings.Contains(j.messages(), "with the keyboard"):
			if withFocus[i][0] == "none" {
				d.add("Nor with the keyboard", j.markup, j.messages())
			}
		case withFocus[i][0] == "all":
			d.add("It is seen with the keyboard", j.markup, j.messages())
		case withFocus[i][1] != "all":
			d.addUnhelpful(j.markup, "With the keyboard ("+withFocus[i][1]+"): "+j.messages())
		}
	}
	return d
}

// compareKeyboard has buttons that look the same when the keyboard gets to them.
func (r randomPages) compareKeyboard(t *testing.T) (d disagreement) {
	var pages []markup
	for range 3000 {
		pages = append(pages, r.focused())
	}
	found, css := r.judge(t, pages, " keyboard focus ")
	q := question{CSS: css + "*, ::before, ::after { transition: none !important }", Width: 1280, Look: "focus"}
	for _, j := range found {
		q.Groups = append(q.Groups, []string{j.marked(j.problems[0]), j.after.marked(j.problems[0])})
	}
	for i, answers := range q.ask(t) {
		j := found[i]
		switch d.compared++; {
		case answers[0] != "":
			d.add("It shows: "+answers[0], j.markup, j.messages())
		case !strings.Contains(answers[1], "outline is none, and "):
			d.addUnhelpful(j.markup, j.messages())
		}
	}
	return d
}

// compareScheme has pages with lists and date fields, which are often dark.
func (r randomPages) compareScheme(t *testing.T) (d disagreement) {
	var found []judged
	light, dark := question{Width: 1100, Look: "scheme"}, question{Width: 1100, Look: "scheme", isDark: true}
	for sheet := range 40 {
		project, isOnPage := r.themed()
		o := project.project(t, []markup{{"<script>theme = 'dark'</script>"}})
		b := NewBuilder(o)
		if err := b.loadVersion(); err != nil {
			t.Fatal(err)
		}
		c, _, err := b.checker(CheckOptions{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		c.start(CheckOptions{})
		var pages []markup
		for range 50 {
			// Each one is a project of its own, because the rule looks at all pages of one together
			j, more := judged{markup: project.dark(), css: project.css}, ""
			if isOnPage && r.IntN(6) == 0 { // it is always in the dark theme
				j.change(0, []string{"dark"}, nil)
				j.markup[0] = strings.Replace(j.markup[0], "<html", `<html data-theme="dark"`, 1)
			}
			c.startAnew()
			file := &doc{file: realSlashPath(filepath.Join(o.Dir, "pages", "a.html")), src: j.String()}
			c.look(file)
			problems, err := c.drawn.problems(c)
			if err != nil {
				t.Fatal(err)
			}
			j.problems, j.after = problems[file.file], slices.Clone(j.markup)
			for _, p := range j.problems {
				_, advice, _ := strings.Cut(p.Message, "; ")
				switch line := quoted(advice)[0]; {
				case strings.HasPrefix(advice, "give it the class "):
					j.after.change(p.Line-1, []string{line}, nil)
				case line == "color-scheme: dark":
					more = ".dark, [data-theme=dark] { color-scheme: dark } @media (prefers-color-scheme: dark) { :root { color-scheme: dark } }"
					if strings.Contains(advice, "select *") {
						more += " :is(.dark, [data-theme=dark]) select * { background-color: canvas } @media (prefers-color-scheme: dark) { select * { background-color: canvas } }"
					}
				default:
					more = line
				}
			}
			// near is above 1 for the page as it is, and below 1 for the one with the changes. So it plays no
			// part how a browser rounds a color.
			whole := func(p markup, more string, near float64, isDark bool) string {
				p = slices.Clone(p)
				if isDark && isOnPage {
					p.change(0, []string{"dark"}, nil)
					more += `" data-theme="dark`
				}
				p[0] = strings.Replace(p[0], "<html", fmt.Sprintf(`<html data-near="%g" data-sheet="%d" data-more="%s"`, near, sheet, more), 1)
				return p.String()
			}
			both := func(isDark bool) []string {
				return []string{whole(j.markup, "", 1.03, isDark), whole(j.after, more, 0.97, isDark)}
			}
			inLight, inDark := both(false), both(true)
			if isOnPage { // somebody chooses the dark theme on a computer that has the light one
				inLight, inDark = append(inLight, inDark...), []string{}
			}
			light.Groups, dark.Groups = append(light.Groups, inLight), append(dark.Groups, inDark)
			found, pages = append(found, j), append(pages, j.markup, j.after)
		}
		light.Sheets = append(light.Sheets, project.build(t, pages))
	}
	dark.Sheets = light.Sheets
	inLight, inDark := light.ask(t), dark.ask(t)
	hidden, said := 0, 0
	for i, j := range found {
		if len(inDark[i]) == 0 {
			inLight[i], inDark[i] = inLight[i][:2], inLight[i][2:]
		}
		unseen := [allThemes][]string{strings.Fields(inLight[i][0]), strings.Fields(inDark[i][0])} // the lines
		after := [allThemes][]string{strings.Fields(inLight[i][1]), strings.Fields(inDark[i][1])}
		both := slices.Compact(slices.Sorted(slices.Values(slices.Concat(unseen[plainTheme], unseen[darkTheme]))))
		drawn := func(lines []string) []string { // without the elements in which nobody can read a text
			return slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return line[0] == '[' })
		}
		hidden += len(drawn(both))
		for _, p := range j.problems {
			theme, in, all := plainTheme, "", drawn(both)
			if strings.HasPrefix(p.Message, "in the dark theme ") {
				theme, in, all = darkTheme, " in the dark theme", drawn(unseen[darkTheme])
			}
			count := 1
			if m := moreFieldsRe.FindStringSubmatch(p.Message); m != nil {
				more, _ := strconv.Atoi(m[1])
				count += max(1, more)
			}
			d.compared++
			said += count
			switch line := strconv.Itoa(p.Line); {
			case !strings.Contains(p.Message, "<select>") && slices.Contains(both, "["+line+"]"): // nobody can read that field anyway
			case !slices.Contains(unseen[theme], line):
				d.add("One can see it"+in, j.markup, j.messages())
			case count > len(all):
				d.add(fmt.Sprintf("There are only %d", len(all)), j.markup, j.messages())
			case slices.Contains(after[theme], line):
				d.addUnhelpful(j.markup, j.messages())
			}
		}
		for theme := range after {
			if slices.ContainsFunc(after[theme], func(line string) bool { return !slices.Contains(unseen[theme], line) }) {
				d.addUnhelpful(j.markup, "This hides another one: "+j.messages())
			}
		}
	}
	t.Logf("Check finds %d of %d lists and date fields that nobody can see", said, hidden)
	return d
}

var moreFieldsRe = regexp.MustCompile(`, which corrects (?:(\d+) more fields|another field) too$`)
