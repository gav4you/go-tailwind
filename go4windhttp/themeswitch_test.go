package go4windhttp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
)

// TestThemeSwitchInBrowser opens pages in Chrome that come in parts, with a script that takes its
// time. Each is dark from its first frame if it has to be. What someone presses counts in the
// other pages at once, and after the next load. The app allows no scripts but its own.
// It runs only when CHROME names a browser.
func TestThemeSwitchInBrowser(t *testing.T) {
	for system, want := range map[string]string{
		"light": "opens white, a press makes it black, the other one is black, opens black, a press there makes it white, the first one is white, nothing is kept",
		"dark":  "opens black, a press makes it white, the other one is white, opens white, a press there makes it black, the first one is black, nothing is kept",
	} {
		t.Run(system, func(t *testing.T) {
			styles := New("/styles/", "html{background:white}.dark{background:black}")
			styles.ThemeSwitch = true
			mux := http.NewServeMux()
			mux.HandleFunc("GET /styles/", func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(100 * time.Millisecond)
				styles.ServeHTTP(w, r)
			})
			mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Security-Policy", "default-src 'self'")
				for _, part := range []string{
					"<!DOCTYPE html><html lang=en><head><title>x</title>" + string(styles.Tags()) + "</head>",
					"<body><p>x</p>", strings.Repeat("<p>y</p>", 99), `<button data-set-theme="light,dark">z</button></body></html>`,
				} {
					fmt.Fprint(w, part)
					http.NewResponseController(w).Flush()
					time.Sleep(50 * time.Millisecond)
				}
			})
			if got := inChrome(t, mux, themeSwitchSteps, system == "dark"); got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

// inChrome opens a page with a script in Chrome, in an app that serves what mux has besides, and
// returns what the script sends to /result.
func inChrome(t *testing.T, mux *http.ServeMux, script string, isDark bool) string {
	name := os.Getenv("CHROME")
	if name == "" {
		t.Skip("there is no browser in CHROME")
	}
	result := make(chan string, 1)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<!DOCTYPE html><meta charset="utf-8"><body><script type="module">%s</script>`, script)
	})
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		result <- string(text)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	dir, err := os.MkdirTemp("", "browser") // it can still write there when it has ended
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	args := []string{"--headless=new", "--user-data-dir=" + dir, "--no-first-run", "--disable-gpu", "--disable-background-networking", "--disable-component-update"}
	if isDark {
		args = append(args, "--blink-settings=preferredColorScheme=0")
	}
	if os.Getuid() == 0 {
		args = append(args, "--no-sandbox") // it does not start otherwise
	}
	cmd := exec.CommandContext(ctx, name, append(args, srv.URL)...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer cancel()
	select {
	case got := <-result:
		return got
	case <-ctx.Done():
		t.Fatal("the browser gives no answer")
		return ""
	}
}

// themeSwitchSteps opens two pages in frames, which share what the browser keeps, as tabs do.
const themeSwitchSteps = `
const steps = []
const colorOf = (page) => ({ 'rgb(255, 255, 255)': 'white', 'rgb(0, 0, 0)': 'black' })[page.contentWindow.getComputedStyle(page.contentDocument.documentElement).backgroundColor]
const frame = () => new Promise(requestAnimationFrame)
async function until(name, is) {
	for (let i = 0; i < 300 && !is(); i++) await frame()
	if (!is()) throw new Error(name + ' takes too long')
}
// load has a page load, and returns all colors that it has as soon as there is something in it.
async function load(page, start) {
	let isLoading = true
	const loaded = new Promise((r) => (page.onload = r)).then(() => (isLoading = false))
	const colors = new Set()
	start()
	while (isLoading) {
		const { documentElement, body } = page.contentDocument ?? {}
		if (body?.firstElementChild && documentElement.lang) colors.add(colorOf(page))
		await frame()
	}
	await loaded
	return [...colors].join(' and ')
}
async function open() {
	const page = Object.assign(document.createElement('iframe'), { src: '/page' })
	steps.color = await load(page, () => document.body.append(page))
	return page
}
const press = (page) => page.contentDocument.querySelector('button').click()
try {
	const first = await open()
	steps.push('opens ' + steps.color)
	const other = await open()
	const before = colorOf(first)
	press(first)
	steps.push('a press makes it ' + colorOf(first))
	await until('the other page', () => colorOf(other) !== before)
	steps.push('the other one is ' + colorOf(other))
	steps.push('opens ' + (await load(first, () => first.contentWindow.location.reload())))
	press(other)
	steps.push('a press there makes it ' + colorOf(other))
	await until('the first page', () => colorOf(first) === before)
	steps.push('the first one is ' + colorOf(first))
	steps.push(localStorage.length ? 'something is kept' : 'nothing is kept')
} catch (error) {
	steps.push(error)
}
fetch('/result', { method: 'POST', body: steps.join(', ') })
`

// TestThemeSwitchDocsInBrowser takes the documentation at its word: with the stylesheet and the
// script that it has, each of its elements makes a page dark, in as many steps as it says.
func TestThemeSwitchDocsInBrowser(t *testing.T) {
	b, err := os.ReadFile("../docs/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	_, docs, _ := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n## A switch for the theme\n")
	docs, _, _ = strings.Cut(docs, "\n## ")
	blocks := func(kind string) (all []string) {
		for _, m := range regexp.MustCompile("(?s)```"+kind+"\n(.*?)```").FindAllStringSubmatch(docs, -1) {
			all = append(all, m[1])
		}
		return all
	}
	css, elements := blocks("css"), blocks("html")
	if len(css) != 1 || len(elements) != 2 {
		t.Fatalf("there are %q and %q", css, elements)
	}
	pages := strings.Split(strings.TrimSpace(elements[1]), "\n\n")
	for _, m := range regexp.MustCompile("(?m)^\\| `(<.*data-set-theme.*>)` \\|").FindAllStringSubmatch(docs, -1) {
		if m[1] != "<select data-set-theme>" { // it has no options there
			pages = append(pages, m[1])
		}
	}
	res, err := go4wind.BuildText(go4wind.TextOptions{CSS: `@import "tailwindcss";` + css[0], Content: append(pages, "bg-white dark:bg-black")})
	if err != nil {
		t.Fatal(err)
	}
	styles := New("/styles/", res.CSS)
	styles.ThemeSwitch = true
	mux := http.NewServeMux()
	mux.Handle("GET /styles/", styles)
	mux.HandleFunc("GET /page/{i}", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.PathValue("i"))
		if err != nil || i >= len(pages) {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">%s</head><body class="bg-white dark:bg-black">%s</body></html>`, styles.Tags(), pages[i])
	})
	const want = `button ☾ 1 ☀
select 1
button light,dark 1
button system,light,dark 2
button dark 1
checkbox 1
radio 1`
	if got := inChrome(t, mux, themeSwitchDocs, false); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// themeSwitchDocs uses the element of each page until that is dark, and counts how often.
const themeSwitchDocs = `
const lines = []
try {
	for (let i = 0; ; i++) {
		localStorage.clear()
		const page = Object.assign(document.createElement('iframe'), { src: '/page/' + i })
		const loaded = new Promise((r) => (page.onload = r))
		document.body.append(page)
		await loaded
		const { contentDocument: { body, contentType }, contentWindow } = page
		const control = body.querySelector('[data-set-theme]')
		if (!control) break
		const color = () => contentWindow.getComputedStyle(body).backgroundColor
		const text = () => [...control.querySelectorAll('span')].filter((e) => contentWindow.getComputedStyle(e).display !== 'none').map((e) => e.textContent).join('')
		if (color() !== 'rgb(255, 255, 255)') throw new Error(i + ' is ' + color())
		const line = [control.type.replace(/submit|select-one/, control.localName), text() || control.dataset.setTheme]
		let times = 0
		for (; times < 9 && color() !== 'rgb(0, 0, 0)'; times++) {
			if (control.options) control.value = 'dark'
			if (control.options) control.dispatchEvent(new contentWindow.Event('change', { bubbles: true }))
			else control.click()
		}
		lines.push([...line, times, text()].filter((part) => part !== '').join(' '))
	}
} catch (error) {
	lines.push(error)
}
fetch('/result', { method: 'POST', body: lines.join('\n') })
`
