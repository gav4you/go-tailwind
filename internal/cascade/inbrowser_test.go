package cascade

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestInBrowser compares what this package says about the elements of random pages with random
// stylesheets with what a browser makes of them. In half of them it doesn't know everything
// about the elements. It needs Chrome or Chromium, which CHROME can name, and runs only with a
// seed for the pages in BROWSER_SEED. With CASCADE_RECORD it writes the file for TestRecorded.
func TestInBrowser(t *testing.T) {
	seed, err := strconv.ParseUint(os.Getenv("BROWSER_SEED"), 10, 64)
	if err != nil {
		t.Skip("there is no seed in BROWSER_SEED")
	}
	r := &random{rand.New(rand.NewPCG(seed, 5))}
	pages := make([]*page, 2000)
	if os.Getenv("CASCADE_RECORD") != "" {
		pages = pages[:200]
	}
	for i := range pages {
		pages[i] = r.page(i%2 == 1)
	}
	for some := range slices.Chunk(pages, 400) { // more at once need much memory
		ask(t, some)
	}
	report(t, pages)
	if os.Getenv("CASCADE_RECORD") == "" {
		return
	}
	var out bytes.Buffer
	z, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err := json.NewEncoder(z).Encode(pages); err != nil {
		t.Fatal(err)
	}
	z.Close()
	if err := os.WriteFile("../../testdata/cascade.json.gz", out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

type random struct{ *rand.Rand }

func (r *random) of(all ...string) string  { return all[r.IntN(len(all))] }
func (r *random) pick(words string) string { return r.of(strings.Fields(words)...) }
func (r *random) is(one, of int) bool      { return r.IntN(of) < one }

const classNames = "a b c d e f g"

func (r *random) page(isPartly bool) *page {
	p := &page{On: Screen{Width: float64(300 + 100*r.IntN(10)), IsDark: r.is(1, 2)}, CSS: r.css()}
	var element func(tag string, depth int) *node
	element = func(tag string, depth int) *node {
		n := &node{Tag: tag, Attrs: map[string]string{}}
		for range r.IntN(4) {
			name := r.pick(classNames)
			switch {
			case slices.Contains(slices.Concat(n.Classes, n.Perhaps, n.Hidden), name):
			case isPartly && r.is(1, 5):
				if n.Perhaps = append(n.Perhaps, name); r.is(1, 2) {
					n.Also = append(n.Also, name)
				}
			case isPartly && r.is(1, 12):
				if n.IsOpen = true; r.is(1, 2) {
					n.Hidden = append(n.Hidden, name)
				}
			default:
				n.Classes = append(n.Classes, name)
			}
		}
		for _, name := range strings.Fields(classNames) {
			if n.IsOpen && !slices.Contains(n.Hidden, name) && r.is(1, 2) {
				n.Without = append(n.Without, name)
			}
		}
		if r.is(1, 8) {
			n.Attrs["id"] = r.pick("x y z")
		}
		if r.is(1, 6) {
			n.Attrs["data-on"] = r.of("", "1", "one two", "en-us")
		}
		if r.is(1, 8) {
			n.Attrs["style"] = strings.Join(strings.Fields(r.sets(0)), " ")
		}
		if tag == "a" && r.is(2, 3) {
			n.Attrs["href"] = "#"
		}
		for _, name := range []string{"id", "data-on", "style"} {
			if _, ok := n.Attrs[name]; ok && isPartly && r.is(1, 6) {
				n.Secret = append(n.Secret, name)
			}
		}
		for depth > 0 && tag != "input" && r.is(2, 3) {
			in := r.pick("div p a span button input section")
			if tag == "p" || tag == "button" || tag == "span" || tag == "a" {
				in = "span" // others end it, or can't be in it
			}
			n.In = append(n.In, element(in, depth-1))
		}
		return n
	}
	p.Root = element("html", 0)
	body := element("body", 0)
	for range 2 + r.IntN(3) {
		body.In = append(body.In, element(r.pick("div div section p a button input"), 3))
	}
	p.Root.In = []*node{body}
	return p
}

// ---- a stylesheet ----

func (r *random) css() string {
	var out strings.Builder
	if r.is(1, 3) {
		out.WriteString("@layer " + r.of("one, two", "two, one.in, one", "two") + ";\n")
	}
	for range 1 + r.IntN(14) {
		out.WriteString(r.rule(2))
	}
	if r.is(1, 3) {
		fmt.Fprintf(&out, "@property --p { syntax: \"*\"; inherits: %s; %s }\n", r.of("true", "false"), r.of("", "initial-value: red;"))
	}
	return out.String()
}

func (r *random) rule(depth int) string {
	switch r.IntN(12) {
	case 0:
		if depth > 0 {
			return "@layer " + r.of("one", "two", "one.in", "") + " {\n" + r.rule(depth-1) + r.rule(depth-1) + "}\n"
		}
	case 1:
		if depth > 0 {
			return "@media " + r.media() + " {\n" + r.rule(depth-1) + "}\n"
		}
	case 2:
		if depth > 0 {
			return "@supports " + r.of("(color: red)", "not (color: red)", "(display: grid) and (color: red)", "((-moz-orient: inline) or (-webkit-hyphens: none))") + " {\n" + r.rule(depth-1) + "}\n"
		}
	}
	return r.selectors() + " {\n" + r.sets(depth) + "}\n"
}

func (r *random) media() string {
	return r.of("(prefers-color-scheme: dark)", "(prefers-color-scheme: light)", "(min-width: 700px)", "(max-width: 40rem)", "(width >= 600px)", "(400px <= width < 900px)",
		"not all and (min-width: 700px)", "print", "screen", "(hover: hover)", "screen and (min-width: 500px), print", "(min-width: 500px) and (prefers-color-scheme: dark)",
		"not (prefers-color-scheme: dark)", "(width < 50em)", "(prefers-reduced-motion: reduce)", "only screen and (width > 800px)", "(min-width: 400px) or (print)")
}

func (r *random) selectors() string {
	all := []string{r.selector()}
	for r.is(1, 4) {
		all = append(all, r.selector())
	}
	return strings.Join(all, ", ")
}

func (r *random) selector() string {
	out := r.compound()
	for r.is(1, 3) {
		out += r.of(" ", " ", " ", " > ", ">", " + ", " ~ ") + r.compound()
	}
	if r.is(1, 25) {
		out += r.of("::before", ":hover", "::placeholder", ":focus-visible")
	}
	return out
}

func (r *random) compound() string {
	if r.is(1, 12) {
		return r.pick(":root html body *")
	}
	out := r.of("", "", "", "div", "p", "a", "span", "button", "input", "section")
	for out == "" || r.is(1, 4) {
		switch r.IntN(14) {
		default:
			out += "." + r.pick(classNames)
		case 0:
			out += "#" + r.pick("x y z")
		case 1:
			out += r.of("[data-on]", "[data-on='1']", "[data-on~=two]", "[data-on|=en]", "[data-on^=o]", "[data-on$='s']", "[data-on*=\"e\"]", "[id=x]", "[class~=a]", "[DATA-ON]", "[data-on='ONE two' i]")
		case 2:
			out += r.of(":is", ":where") + "(" + r.selectors() + ")"
		case 3:
			out += ":not(" + r.of("."+r.pick(classNames), r.compound(), "."+r.pick(classNames)+" *", ":hover") + ")"
		case 4:
			out += r.of(":link", ":any-link", ":enabled", ":disabled", ":optional", ":root")
		}
	}
	return out
}

func (r *random) sets(depth int) string {
	var out strings.Builder
	for range 1 + r.IntN(3) {
		end := ";\n"
		if r.is(1, 8) {
			end = " !important;\n"
		}
		switch r.IntN(9) {
		case 0, 1, 2:
			out.WriteString("color: " + r.color(2) + end)
		case 3, 4:
			out.WriteString("background-color: " + r.color(2) + end)
		case 5:
			out.WriteString("background: " + r.of("none", r.color(1), "url(x.png) "+r.oneColor(0), "linear-gradient(red, blue)", "0 0 / 10px "+r.oneColor(1), "none, "+r.oneColor(1), "no-repeat") + end)
		case 6, 7:
			out.WriteString(r.pick("--v --w --p") + ": " + r.of(r.color(1), r.color(1), "initial", "0 0", "255 0 0", "") + end)
		case 8:
			out.WriteString(r.of("opacity: .5", "opacity: 25%", "color-scheme: dark", "color-scheme: light dark", "color-scheme: light", "display: none", "visibility: hidden", "all: unset", "color: nothing", "color-scheme: normal", "opacity: inherit") + end)
		}
	}
	if depth > 0 && r.is(1, 8) {
		out.WriteString(r.of("&", "& ", "", ".a &", "&.b", "> ", "&:is(.c, .d)", "+ ") + r.of(".a", ".b", ":not(.d)") + " {\n" + r.sets(depth-1) + "}\n")
	}
	if depth > 0 && r.is(1, 10) {
		out.WriteString("@media " + r.media() + " {\n" + r.sets(depth-1) + "}\n")
	}
	return out.String()
}

// color returns a color, or a word that every property can have.
func (r *random) color(depth int) string {
	if r.is(1, 20) {
		return r.pick("inherit initial unset revert revert-layer")
	}
	return r.oneColor(depth)
}

func (r *random) oneColor(depth int) string {
	switch n := r.IntN(19); {
	case n < 6 || depth == 0:
		return r.of("red", "#00ff00", "#123", "#1234", "rgb(10 20 30 / 0.5)", "rgba(1, 2, 3, .4)", "hsl(120 50% 40%)", "oklch(0.7 0.1 200)", "oklch(62.3% 0.214 259.815)", "lab(50% 40 20)", "white", "Black", "hwb(90 10% 20%)", "color(srgb 0.5 0.2 0.1 / 20%)", "color(display-p3 0.4 0.6 0.4)")
	case n < 10:
		return "var(" + r.pick("--v --w --p") + r.of("", "", ", "+r.oneColor(depth-1), ", ", ","+r.oneColor(depth-1)) + ")"
	case n < 11:
		return "rgb(var(" + r.pick("--v --w") + ") / 0.5)"
	case n < 13:
		return r.pick("currentcolor transparent currentColor")
	case n < 16:
		return "color-mix(in " + r.of("oklab", "srgb", "oklch") + ", " + r.oneColor(depth-1) + " " + r.of("50%", "20%", "") + ", " + r.oneColor(depth-1) + ")"
	case n < 17:
		return "light-dark(" + r.oneColor(depth-1) + ", " + r.oneColor(depth-1) + ")"
	case n < 18:
		return r.pick("canvas canvastext CanvasText linktext buttonface ButtonText field fieldtext mark marktext")
	}
	return "rgb(from " + r.oneColor(depth-1) + " r g b / 0.3)"
}

const script = `
const pages = JSON.parse(document.querySelector("script").textContent), answers = [];
let error = "";
try {
	for (const page of pages) {
		const frame = document.createElement("iframe");
		frame.style.cssText = "border: 0; height: 300px; width: " + page.Width + "px; color-scheme: " + (page.IsDark ? "dark" : "light");
		document.body.append(frame);
		const doc = frame.contentDocument, view = frame.contentWindow;
		doc.open(); doc.write("<!doctype html>" + page.HTML); doc.close();
		if (view.matchMedia("(prefers-color-scheme: dark)").matches != page.IsDark) throw "the frame has another theme";
		const probe = document.createElement("i");
		document.body.append(probe);
		const srgb = color => {
			probe.style.color = "color(from " + color + " srgb r g b / alpha)";
			return getComputedStyle(probe).color;
		};
		answers.push([...doc.querySelectorAll("[data-n]")].map(e => {
			const s = view.getComputedStyle(e);
			return {Color: srgb(s.color), Background: srgb(s.backgroundColor), Image: s.backgroundImage, Opacity: s.opacity, Scheme: s.colorScheme, Display: s.display, Visibility: s.visibility};
		}));
		frame.remove(); probe.remove();
	}
} catch (e) { error = String(e); }
const out = document.createElement("pre");
out.textContent = JSON.stringify({Answers: answers, Error: error});
document.body.append(out);
`

// ask puts the answers of the browser into the pages.
func ask(t *testing.T, pages []*page) {
	t.Helper()
	type question struct {
		HTML   string
		Width  float64
		IsDark bool
	}
	var questions []question
	for _, p := range pages {
		text := strings.Replace(p.html(), ">", "><head><style>\n"+p.CSS+"</style></head>", 1)
		questions = append(questions, question{text, p.On.Width, p.On.IsDark})
	}
	text, err := json.Marshal(questions)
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
	args := []string{"--headless", "--dump-dom", "--user-data-dir=" + filepath.Join(dir, "profile"), "--hide-scrollbars",
		"--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4", "--no-first-run", "--disable-background-networking", "--disable-component-update", "--disable-gpu"}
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
		Answers [][]answer
		Error   string
	}
	_, answers, _ := strings.Cut(string(out), "<pre>")
	answers, _, ok := strings.Cut(answers, "</pre>")
	if err != nil || !ok {
		t.Fatalf("the browser gives no answer: %v\n%s", err, stderr.String())
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(answers)), &result); err != nil || result.Error != "" {
		t.Fatal(err, result.Error)
	}
	for i, p := range pages {
		p.Answers = result.Answers[i]
	}
}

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
