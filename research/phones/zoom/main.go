// Zoom measures when Safari on an iPhone zooms in at a field, whether it zooms out again, and whether
// the live preview says so. It needs the iPhone simulator of a Mac, and something that taps in it as a
// finger does: WebDriverAgent (https://github.com/appium/WebDriverAgent), which listens on port 8100.
// Safari's own driver can't. Its taps give a field no focus.
//
//	PHONE=UDID go run ./phones/zoom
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
	"errors"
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

// watcher is in each page. It tells how the page looks before somebody taps the field, while that has
// the focus, and four seconds after it has lost it. Then it goes to the next page.
const watcher = `<script>
	const field = document.querySelector('.f'), view = visualViewport, page = +location.pathname.slice(1);
	const tell = when => fetch('/look?when=' + when, { method: 'POST', body: JSON.stringify({ page, when, scale: view.scale, width: view.width, left: view.offsetLeft,
		layout: document.documentElement.clientWidth, size: parseFloat(getComputedStyle(field).fontSize), browser: navigator.userAgent,
		says: document.querySelector('pre[role]')?.firstChild.data ?? '' }) });
	addEventListener('load', () => setTimeout(tell, 500, 'before'));
	field.addEventListener('focus', () => setTimeout(async () => {
		await tell('during');
		field.blur();
		setTimeout(tell, 4000, 'after');
	}, 1800), { once: true });
	if (location.search) setTimeout(() => field.focus(), 1500);
</script>`

type look struct {
	Page                             int
	When                             string
	Scale, Width, Left, Layout, Size float64
	Browser, Says                    string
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
	req.Header.Set("Content-Type", "application/json")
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

// tap finds the field and puts a finger on it.
func (d *driver) tap(using, value string) error {
	var element map[string]string
	if err := d.do("POST", "/element", map[string]any{"using": using, "value": value}, &element); err != nil {
		return err
	}
	for _, id := range element {
		return d.do("POST", "/element/"+id+"/click", map[string]any{}, nil)
	}
	return errors.New("there is no field")
}

func main() {
	all := pages()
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
	looks := make(chan look, 100)
	http.HandleFunc("POST /look", func(w http.ResponseWriter, r *http.Request) {
		var l look
		if err := json.NewDecoder(r.Body).Decode(&l); err == nil {
			looks <- l
		}
	})
	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.URL.Path[1:])
		if err != nil || i >= len(all) {
			http.NotFound(w, r)
			return
		}
		p := all[i]
		field := strings.Replace(p.field, `class="f`, `aria-label="probe" class="f`, 1)
		fmt.Fprintf(w, `<!doctype html><html lang="en"><head><title>Zoom</title>%s%s</head><body style="font: 16px sans-serif; margin: 1rem"><h1>%s</h1><p>%s</p>%s<p>%[4]s</p>%[6]s</body></html>`, styles.Tags(), p.head, p.what, text, field, watcher)
	})
	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:8123", nil)) }()

	d := &driver{"http://127.0.0.1:8100"}
	want := map[string]any{}
	open := func(url string) error {
		return exec.Command("xcrun", "simctl", "openurl", os.Getenv("PHONE"), url).Run()
	}
	using, value, isChrome := "accessibility id", "probe", os.Getenv("WEBDRIVER") != ""
	if isChrome {
		d.url, using, value = "http://127.0.0.1:4723", "css selector", ".f"
		cmd := exec.Command(os.Getenv("WEBDRIVER"), "--port=4723")
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			log.Fatal(err)
		}
		defer cmd.Process.Kill()
		options := map[string]any{
			"args":            []string{"--headless=new", "--no-sandbox"},
			"mobileEmulation": map[string]any{"deviceMetrics": map[string]any{"width": 390, "height": 844, "pixelRatio": 3, "touch": true}},
		}
		if name := os.Getenv("BROWSER"); name != "" {
			options["binary"] = name
		}
		want = map[string]any{"goog:chromeOptions": options}
		open = func(url string) error { return d.do("POST", "/url", map[string]any{"url": url}, nil) }
	} else if err := open("http://127.0.0.1:8123/0"); err != nil {
		log.Fatal(err)
	}
	for range 60 {
		if d.do("GET", "/status", nil, nil) == nil {
			break
		}
		time.Sleep(time.Second)
	}
	var session struct{ SessionID string }
	if err := d.do("POST", "/session", map[string]any{"capabilities": map[string]any{"alwaysMatch": want}}, &session); err != nil {
		log.Fatal(err)
	}
	d.url += "/session/" + session.SessionID
	defer d.do("DELETE", "", nil, nil)

	// wait returns the next look at a page, or none after a while.
	wait := func(page int, when string, atMost time.Duration) (l look, ok bool) {
		late := time.After(atMost)
		for {
			select {
			case l = <-looks:
				if l.Page == page && l.When == when {
					return l, true
				}
			case <-late:
				return look{}, false
			}
		}
	}
	fmt.Printf("%-36s %6s %8s %8s %8s %8s %8s %8s\n", "", "text", "before", "tapped", "left", "after 4s", "script", "width")
	for i, p := range all {
		row := func(url string, focus func() error) (before, during, after look, note string) {
			if err := open(url); err != nil {
				return before, during, after, "  open: " + err.Error()
			}
			before, ok := wait(i, "before", 30*time.Second)
			if !ok {
				return before, during, after, "  the page didn't load"
			}
			if err := focus(); err != nil {
				return before, during, after, "  tap: " + err.Error()
			}
			if during, ok = wait(i, "during", 10*time.Second); !ok {
				return before, during, after, "  the field has no focus"
			}
			after, _ = wait(i, "after", 10*time.Second)
			return before, during, after, ""
		}
		address := fmt.Sprintf("http://127.0.0.1:8123/%d", i)
		before, during, after, note := row(address, func() error { return d.tap(using, value) })
		if i == 0 {
			fmt.Println(before.Browser)
		}
		// Nobody taps, a script gives it the focus.
		var byScript look
		if i%4 == 0 {
			_, byScript, _, _ = row(address+"?script", func() error { return nil })
		}
		if note != "" {
			fmt.Printf("%-36s %6.2f %8.3f%s\n", p.what, before.Size, before.Scale, note)
			continue
		}
		if zooms, says := during.Scale > before.Scale+0.001, strings.Contains(during.Says, "On an iPhone"); zooms != says && !isChrome {
			note = fmt.Sprintf("  THE PAGE SAYS %q", during.Says)
		} else if says {
			note = "  and it says so"
		}
		fmt.Printf("%-36s %6.2f %8.3f %8.3f %8.1f %8.3f %8.3f %8.0f%s\n", p.what, during.Size, before.Scale, during.Scale, during.Left, after.Scale, byScript.Scale, during.Layout, note)
	}
}
