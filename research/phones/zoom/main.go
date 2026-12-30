// Zoom measures when Safari on an iPhone zooms in at a field, whether it zooms out again, and whether
// the live preview says so. It taps fields in the iPhone simulator of a Mac, through Safari's own driver:
//
//	sudo safaridriver --enable
//	go run ./phones/zoom
//
// Chrome never zooms in there. With its driver, this shows what the page says in Chrome while it acts
// as a phone:
//
//	WEBDRIVER=chromedriver go run ./phones/zoom
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp/go4winddev"
)

const (
	line = `<meta name="viewport" content="width=device-width, initial-scale=1">`
	text = `Some text around it, so that there is something to see on this page.`
)

// sized is a field whose text has that many pixels.
func sized(size string) string { return fmt.Sprintf(`<input class="f" style="font-size: %spx">`, size) }

type page struct{ what, head, field string }

func pages() (all []page) {
	for _, size := range []string{"10", "12", "13", "13.3333", "14", "14.4", "14.5", "14.6", "15", "15.2", "15.9", "16", "18"} {
		all = append(all, page{"input, " + size + " pixels", line, sized(size)})
	}
	for _, kind := range []string{"password", "email", "number", "search", "tel", "url", "date", "time"} {
		all = append(all, page{kind + ", 12 pixels", line, strings.Replace(sized("12"), "<input", `<input type="`+kind+`"`, 1)})
	}
	return append(all,
		page{"textarea, 12 pixels", line, `<textarea class="f" style="font-size: 12px"></textarea>`},
		page{"select, 12 pixels", line, `<select class="f" style="font-size: 12px"><option>One</option><option>Two</option></select>`},
		page{"contenteditable, 12 pixels", line, `<div contenteditable class="f" style="font-size: 12px; border: 1px solid">Text</div>`},
		page{"a field without a size", line, `<input class="f">`},
		page{"text-sm", line, `<input class="f border text-sm">`},
		page{"text-base md:text-sm", line, `<input class="f border text-base md:text-sm">`},
		page{"daisyUI, input", line, `<input class="f input">`},
		page{"daisyUI, input input-xs", line, `<input class="f input input-xs">`},
		page{"daisyUI, input text-xs", line, `<input class="f input text-xs">`},
		page{"daisyUI, a label around it", line, `<label class="input">Mail <input class="f"></label>`},
		page{"daisyUI, textarea", line, `<textarea class="f textarea"></textarea>`},
		page{"daisyUI, select", line, `<select class="f select"><option>One</option><option>Two</option></select>`},
		page{"readonly, 12 pixels", line, strings.Replace(sized("12"), "<input", "<input readonly", 1)},
		page{"16 pixels with the focus, else 12", line + `<style>.g { font-size: 12px } .g:focus { font-size: 16px }</style>`, `<input class="f g">`},
		page{"the same, only for iPhones", line + `<style>.g { font-size: 12px } @supports (-webkit-touch-callout: none) { .g:focus { font-size: 16px } }</style>`, `<input class="f g">`},
		page{"in a fixed box, 12 pixels", line, `<div style="position: fixed; inset: auto 0 0; padding: 1rem; background: #ddd">` + sized("12") + `</div>`},
		page{"maximum-scale=1, 12 pixels", strings.Replace(line, "=1", "=1, maximum-scale=1", 1), sized("12")},
		page{"user-scalable=no, 12 pixels", strings.Replace(line, "=1", "=1, user-scalable=no", 1), sized("12")},
		page{"no line for phones, 12 pixels", "", sized("12")},
		page{"no line for phones, 40 pixels", "", sized("40")},
	)
}

type driver struct{ url string }

func (d *driver) do(method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		json.NewEncoder(&body).Encode(in)
	}
	req, err := http.NewRequest(method, d.url+path, &body)
	if err != nil {
		return err
	}
	res, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var answer struct{ Value json.RawMessage }
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%.400s", answer.Value)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer.Value, out)
}

type state struct {
	Scale, Width, Left, Layout, Size float64
	Has                              bool
	Browser, Says, Events            string
}

func (d *driver) look() (s state) {
	if err := d.do("POST", "/execute/sync", map[string]any{"args": []any{}, "script": `const f = document.querySelector('.f'), v = visualViewport;
		return { scale: v.scale, width: v.width, left: v.offsetLeft, layout: document.documentElement.clientWidth,
			size: parseFloat(getComputedStyle(f).fontSize), has: document.activeElement === f, browser: navigator.userAgent, events: (window.all ?? []).join(' ') + ' height ' + v.height,
			says: document.querySelector('pre[role]')?.firstChild.data ?? '' };`}, &s); err != nil {
		fmt.Println("  look:", err)
	}
	return s
}

func (d *driver) eval(script string) {
	if err := d.do("POST", "/execute/sync", map[string]any{"args": []any{}, "script": script}, nil); err != nil {
		fmt.Println("  eval:", err)
	}
}

// tap puts a finger on an element and lifts it again. The command for a click is not enough in
// Safari on an iPhone: a script gives the focus then, and for that Safari never zooms in.
func (d *driver) tap(selector string) error {
	var element map[string]string
	if err := d.do("POST", "/element", map[string]any{"using": "css selector", "value": selector}, &element); err != nil {
		return err
	}
	finger := map[string]any{"type": "pointer", "id": "finger", "parameters": map[string]any{"pointerType": "touch"}, "actions": []any{
		map[string]any{"type": "pointerMove", "duration": 0, "origin": element, "x": 0, "y": 0},
		map[string]any{"type": "pointerDown", "button": 0},
		map[string]any{"type": "pause", "duration": 60},
		map[string]any{"type": "pointerUp", "button": 0},
	}}
	return d.do("POST", "/actions", map[string]any{"actions": []any{finger}}, nil)
}

func main() {
	all := pages()
	if n, _ := strconv.Atoi(os.Getenv("FIRST")); n > 0 {
		all = all[:n]
	}
	dir, err := os.MkdirTemp("", "zoom")
	if err != nil {
		log.Fatal(err)
	}
	input := filepath.Join(dir, "input.css")
	if err := os.WriteFile(input, []byte(`@import "tailwindcss" source(none);
@plugin "daisyui";
@source inline("border text-xs text-sm text-base md:text-sm input input-xs textarea select");
`), 0o644); err != nil {
		log.Fatal(err)
	}
	styles := go4winddev.New(context.Background(), "/styles/", go4wind.Options{Input: input})
	http.Handle("GET /styles/", styles)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var i int
		fmt.Sscanf(r.URL.Path, "/%d", &i)
		p := all[i%len(all)]
		fmt.Fprintf(w, `<!doctype html><html lang="en"><head><title>Zoom</title>%s%s<script>window.all = []; for (const type of ['touchstart', 'touchend', 'mousedown', 'mouseup', 'click', 'focusin', 'focusout']) addEventListener(type, (e) => all.push(type + (e.isTrusted ? '' : '(script)') + ':' + e.target.localName), true)</script></head><body style="font: 16px sans-serif; margin: 1rem"><h1>%s</h1><p>%s</p>%s<p>%[4]s</p></body></html>`, styles.Tags(), p.head, p.what, text, p.field)
	})
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:8123", nil)) }()

	want := map[string]any{"browserName": "safari", "platformName": "ios", "safari:useSimulator": true, "safari:deviceType": "iPhone"}
	if udid := os.Getenv("PHONE"); udid != "" {
		want["safari:deviceUDID"] = udid
	}
	cmd := exec.Command("safaridriver", "-p", "4723")
	isChrome := os.Getenv("WEBDRIVER") != ""
	if isChrome {
		cmd = exec.Command(os.Getenv("WEBDRIVER"), "--port=4723")
		options := map[string]any{
			"args":            []string{"--headless=new", "--no-sandbox"},
			"mobileEmulation": map[string]any{"deviceMetrics": map[string]any{"width": 390, "height": 844, "pixelRatio": 3, "touch": true}},
		}
		if name := os.Getenv("BROWSER"); name != "" {
			options["binary"] = name
		}
		want = map[string]any{"goog:chromeOptions": options}
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		log.Fatal(err)
	}
	defer cmd.Process.Kill()
	d := &driver{"http://127.0.0.1:4723"}
	for range 60 {
		if d.do("GET", "/status", nil, nil) == nil {
			break
		}
		time.Sleep(time.Second)
	}
	var session struct {
		SessionID    string
		Capabilities map[string]any
	}
	for try := range 3 {
		err := d.do("POST", "/session", map[string]any{"capabilities": map[string]any{"alwaysMatch": want}}, &session)
		if err == nil {
			break
		}
		fmt.Println("session:", err)
		if try == 2 {
			os.Exit(1)
		}
		time.Sleep(10 * time.Second)
	}
	fmt.Println(session.Capabilities)
	d.url += "/session/" + session.SessionID
	defer d.do("DELETE", "", nil, nil)

	fmt.Printf("%-36s %6s %8s %8s %8s %8s %8s %8s\n", "", "text", "before", "tapped", "left", "after 4s", "script", "width")
	for i, p := range all {
		row := func(open string, focus func()) (before, during, after state) {
			if err := d.do("POST", "/url", map[string]any{"url": open}, nil); err != nil {
				fmt.Println("  open:", err)
				return
			}
			time.Sleep(700 * time.Millisecond)
			before = d.look()
			focus()
			time.Sleep(1800 * time.Millisecond)
			during = d.look()
			d.eval("document.activeElement.blur()")
			time.Sleep(4 * time.Second)
			return before, during, d.look()
		}
		address := fmt.Sprintf("http://127.0.0.1:8123/%d", i)
		before, during, after := row(address, func() {
			if err := d.tap(".f"); err != nil {
				fmt.Println("  tap:", err)
			}
		})
		if i == 0 {
			fmt.Println(before.Browser)
		}
		// Nobody taps, a script gives it the focus.
		byScript := during
		if i%4 == 0 {
			_, byScript, _ = row(address+"?script", func() { d.eval("document.querySelector('.f').focus()") })
		}
		note := ""
		if i < 2 || !during.Has && i < 8 {
			fmt.Println("  events:", during.Events)
		}
		if !during.Has {
			note = "  the field has no focus"
		}
		if zooms, says := during.Scale > before.Scale+0.001, strings.Contains(during.Says, "On an iPhone"); zooms != says && !isChrome {
			note += fmt.Sprintf("  THE PAGE SAYS %q", during.Says)
		} else if says {
			note += "  and it says so"
		}
		fmt.Printf("%-36s %6.2f %8.3f %8.3f %8.1f %8.3f %8.3f %8.0f%s\n", p.what, during.Size, before.Scale, during.Scale, during.Left, after.Scale, byScript.Scale, during.Layout, note)
	}
}
