// Phones tries the live preview of go4winddev in the browser of a phone: Chrome in
// Android's emulator, or Safari in the iPhone simulator. The phone has to be running.
//
//	go build -o phones ./phones
//	./phones android
//	./phones iphone
//
// The page says what it shows as soon as that changes. So this can measure how long the
// phone takes to show an edit: while someone looks at the page, after the browser was in
// the background, and after its connection died. And what a page says that is too wide, or that the
// phone shows small.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windhttp/go4winddev"
)

const home = `<!doctype html>
<html lang="en">
<head><meta name="viewport" content="width=device-width">{{ .Styles }}</head>
<body class="p-8 text-2xl bg-white">
<h1 id="t">First text</h1>
<script>
  // Only what is new, and only in front of someone: a phone in the background lets
  // requests hang, and a browser has few connections, so the page would wait for them.
  let said = '', when = 0;
  setInterval(() => {
    const says = JSON.stringify({
      text: t.textContent,
      color: getComputedStyle(document.body).color,
      notice: document.querySelector('pre[role]')?.textContent ?? '',
      page: {{ .Visit }},
      browser: navigator.userAgent,
    });
    if (document.hidden || says === said && Date.now() < when + 1000) return;
    if (navigator.sendBeacon('/shows', says)) [said, when] = [says, Date.now()];
  }, 50)
</script>
</body>
</html>
`

// shown is what the page says.
type shown struct {
	Text, Color, Notice, Browser string
	Page                         int // how many pages the app had made
}

// app is the program that someone works on, in the current folder.
func app() {
	styles := go4winddev.New(context.Background(), "/styles/", go4wind.Options{Input: "input.css"})
	http.Handle("GET /styles/", styles)
	visits := 0
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		visits++
		t := template.Must(template.ParseFiles("templates/home.html"))
		t.Execute(w, map[string]any{"Styles": styles.Tags(), "Visit": visits})
	})
	http.HandleFunc("POST /shows", func(w http.ResponseWriter, r *http.Request) {
		says, _ := io.ReadAll(r.Body)
		fmt.Printf("shows %s\n", says)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// phone is what this can do with one. Nothing is there for what it can't.
type phone struct {
	url                                                   string
	ready, leave, back, sleep, wake, offline, online, cut []string
	open                                                  func(url string) []string
	picture                                               string // writes a PNG to its output
}

var phones = map[string]phone{
	"android": {
		url: "http://10.0.2.2:8080/", // the computer that the emulator runs on
		ready: []string{
			`adb shell 'echo "chrome --disable-fre --no-first-run --no-default-browser-check" > /data/local/tmp/chrome-command-line'`,
			`adb shell am set-debug-app --persistent com.android.chrome`,
			`adb shell getprop ro.build.version.release`,
			`adb shell dumpsys package com.android.chrome | grep versionName`,
		},
		open: func(url string) []string {
			return []string{"adb shell am start -a android.intent.action.VIEW -d " + url + " com.android.chrome"}
		},
		leave:   []string{"adb shell am start -a android.settings.SETTINGS"},
		back:    []string{"adb shell am start -n com.android.chrome/com.google.android.apps.chrome.Main"},
		sleep:   []string{"adb shell input keyevent KEYCODE_SLEEP"},
		wake:    []string{"adb shell input keyevent KEYCODE_WAKEUP", "adb shell wm dismiss-keyguard"},
		offline: []string{"adb shell cmd connectivity airplane-mode enable"},
		online:  []string{"adb shell cmd connectivity airplane-mode disable"},
		picture: "adb exec-out screencap -p",
	},
	"iphone": {
		url:     "http://localhost:8080/",
		ready:   []string{"xcrun simctl list devices booted"},
		open:    func(url string) []string { return []string{"xcrun simctl openurl booted " + url} },
		leave:   []string{"xcrun simctl launch booted com.apple.Preferences"},
		back:    []string{"xcrun simctl launch booted com.apple.mobilesafari"},
		picture: "xcrun simctl io booted screenshot --type=png /tmp/phone.png >&2 && cat /tmp/phone.png",
	},
	// The browser of this computer, to try this program itself.
	"none": {url: "http://127.0.0.1:8080/", open: func(url string) []string { return []string{os.Getenv("BROWSER") + " " + url + " >/dev/null 2>&1 &"} }},
}

func sh(commands ...string) string {
	var out strings.Builder
	for _, c := range commands {
		b, err := exec.Command("sh", "-c", c).CombinedOutput()
		out.Write(b)
		if err != nil {
			fmt.Printf("  %s: %v: %.300s\n", c, err, b)
		}
	}
	return out.String()
}

// cut lets the packets of all connections to the app disappear that are open now. New ones work.
// The result takes that back.
func cut() (undo func()) {
	var ports []string
	if runtime.GOOS == "darwin" {
		for _, m := range regexp.MustCompile(`:(\d+)->\S+:8080 `).FindAllStringSubmatch(sh("lsof -nP -iTCP:8080 -sTCP:ESTABLISHED"), -1) {
			ports = append(ports, m[1])
		}
		rules := "pass all\n"
		for _, p := range ports {
			rules += fmt.Sprintf("block drop quick proto tcp from any port %s to any port 8080\nblock drop quick proto tcp from any port 8080 to any port %[1]s\n", p)
		}
		os.WriteFile("/tmp/pf.conf", []byte(rules), 0o644)
		sh("sudo pfctl -q -e -f /tmp/pf.conf")
		fmt.Println("  cut", len(ports), "connections")
		return func() { sh("sudo pfctl -q -d") }
	}
	for _, m := range regexp.MustCompile(`:(\d+)\s+\S+:8080\b`).FindAllStringSubmatch(sh("ss -Htn state established '( dport = :8080 )'"), -1) {
		ports = append(ports, m[1])
	}
	var undos []string
	for _, p := range ports {
		for _, rule := range []string{"INPUT -i lo -p tcp --sport " + p + " --dport 8080 -j DROP", "INPUT -i lo -p tcp --sport 8080 --dport " + p + " -j DROP"} {
			sh("sudo iptables -I " + rule)
			undos = append(undos, "sudo iptables -D "+rule)
		}
	}
	fmt.Println("  cut", len(ports), "connections")
	return func() { sh(undos...) }
}

func main() {
	name := cmp.Or(append(os.Args, "", "")[1])
	if name == "app" {
		app()
	}
	p, ok := phones[name]
	if !ok {
		log.Fatal("usage: phones android|iphone")
	}
	folder, err := os.MkdirTemp("", "phones")
	if err != nil {
		log.Fatal(err)
	}
	put := func(file, text string) {
		file = filepath.Join(folder, file)
		os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	put("templates/home.html", home)
	put("input.css", "@import \"tailwindcss\";\n")

	var mu sync.Mutex
	var last shown
	var at time.Time
	now := func() (shown, time.Time) { mu.Lock(); defer mu.Unlock(); return last, at }
	self, _ := os.Executable()
	var cmd *exec.Cmd
	start := func() {
		cmd = exec.Command(self, "app")
		cmd.Dir = folder
		cmd.Stderr = os.Stderr
		out, _ := cmd.StdoutPipe()
		if err := cmd.Start(); err != nil {
			log.Fatal(err)
		}
		go func() {
			lines := bufio.NewScanner(out)
			for lines.Scan() {
				if says, ok := bytes.CutPrefix(lines.Bytes(), []byte("shows ")); ok {
					var s shown
					if json.Unmarshal(says, &s) == nil {
						mu.Lock()
						last, at = s, time.Now()
						mu.Unlock()
					}
				}
			}
		}()
	}
	stop := func() { cmd.Process.Kill(); cmd.Wait() }
	// until says how long it takes until the page shows that.
	until := func(what string, limit time.Duration, f func(shown) bool) bool {
		from := time.Now()
		for time.Since(from) < limit {
			if s, when := now(); when.After(from) && f(s) {
				fmt.Printf("%-46s %6d ms, page %d\n", what, when.Sub(from).Milliseconds(), s.Page)
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		s, when := now()
		if when.IsZero() {
			fmt.Printf("%-46s NEVER in %v. No page has said anything yet\n", what, limit)
			return false
		}
		fmt.Printf("%-46s NEVER in %v. Last word %v ago: %+v\n", what, limit, time.Since(when).Round(time.Second), s)
		return false
	}
	n := 0
	text := func() string { return fmt.Sprintf("Text %d", n) }
	edit := func() { n++; put("templates/home.html", strings.Replace(home, "First text", text(), 1)) }
	current := func(s shown) bool { return s.Text == text() }
	picture := func(name string) {
		if p.picture == "" || os.Getenv("PICTURES") == "" {
			return
		}
		b, err := exec.Command("sh", "-c", p.picture).Output()
		if err == nil {
			b, err = small(b)
		}
		if err != nil {
			fmt.Println("  no picture:", err)
			return
		}
		for text := base64.StdEncoding.EncodeToString(b); text != ""; {
			line := text[:min(len(text), 4000)]
			text = text[len(line):]
			fmt.Println("picture", name, line)
		}
	}

	fmt.Print(sh(p.ready...))
	start()
	time.Sleep(time.Second)
	// A browser that starts for the first time may greet you instead of opening the page.
	for range 4 {
		sh(p.open(p.url)...)
		if until("opened", 45*time.Second, func(s shown) bool { return s.Text == "First text" }) {
			break
		}
		picture("greeting")
	}
	time.Sleep(3 * time.Second)
	s, _ := now()
	fmt.Println(s.Browser)

	put("input.css", "@import \"tailwindcss\";\nbody { color: rgb(1, 2, 3) }\n")
	until("new styles", 20*time.Second, func(s shown) bool { return s.Color == "rgb(1, 2, 3)" })
	time.Sleep(time.Second)
	edit()
	until("a template", 20*time.Second, current)
	time.Sleep(time.Second)
	put("input.css", "@import \"tailwindcss\";\nbody { color: rgb(1, 2, 3) }\n.x { @apply nothing-here }\n")
	until("a mistake", 20*time.Second, func(s shown) bool { return strings.Contains(s.Notice, "did not build") })
	time.Sleep(time.Second)
	picture("mistake")
	put("input.css", "@import \"tailwindcss\";\nbody { color: rgb(1, 2, 3) }\n")
	until("the mistake is gone", 20*time.Second, func(s shown) bool { return s.Notice == "" })
	time.Sleep(time.Second)
	stop()
	edit()
	start()
	until("the app was restarted", 30*time.Second, current)
	time.Sleep(2 * time.Second)
	picture("page")
	put("templates/home.html", strings.Replace(home, `<h1 id="t">`,
		`<nav class="flex gap-6">`+strings.Repeat(`<a class="px-4 whitespace-nowrap">A link</a>`, 6)+`</nav><h1 id="t">`, 1))
	until("a page that is too wide", 30*time.Second, func(s shown) bool { return strings.Contains(s.Notice, "wider than the window") })
	s, _ = now()
	fmt.Println(s.Notice)
	time.Sleep(time.Second)
	picture("wide")
	edit()
	until("and one that fits", 30*time.Second, func(s shown) bool { return current(s) && s.Notice == "" })
	put("templates/home.html", strings.Replace(home, `<meta name="viewport" content="width=device-width">`, "", 1))
	until("a page that it shows small", 30*time.Second, func(s shown) bool { return strings.Contains(s.Notice, "very small") })
	s, _ = now()
	fmt.Println(s.Notice)
	time.Sleep(time.Second)
	picture("small")
	edit()
	until("and one with the line", 30*time.Second, func(s shown) bool { return current(s) && s.Notice == "" })

	for _, wait := range []time.Duration{5 * time.Second, 60 * time.Second} {
		if p.leave == nil {
			break
		}
		sh(p.leave...)
		time.Sleep(wait / 2)
		edit()
		time.Sleep(wait / 2)
		sh(p.back...)
		until(fmt.Sprintf("back after %v in another app", wait), 60*time.Second, current)
		time.Sleep(2 * time.Second)
	}
	if p.leave != nil {
		sh(p.leave...)
		time.Sleep(20 * time.Second)
		stop()
		edit()
		time.Sleep(time.Second)
		start()
		time.Sleep(10 * time.Second)
		sh(p.back...)
		until("back, and the app was restarted meanwhile", 60*time.Second, current)
		time.Sleep(2 * time.Second)
	}
	if p.sleep != nil {
		sh(p.sleep...)
		time.Sleep(30 * time.Second)
		edit()
		time.Sleep(30 * time.Second)
		sh(p.wake...)
		until("awake after a minute", 60*time.Second, current)
		time.Sleep(2 * time.Second)
	}
	if p.offline != nil {
		sh(p.offline...)
		time.Sleep(5 * time.Second)
		edit()
		time.Sleep(5 * time.Second)
		sh(p.online...)
		until("back after 10 s without a network", 60*time.Second, current)
		time.Sleep(2 * time.Second)
	}
	if name != "none" || os.Getenv("CUT") != "" {
		undo := cut()
		time.Sleep(time.Second)
		edit()
		until("an edit after its connections died", 90*time.Second, current)
		undo()
		time.Sleep(2 * time.Second)
	}
	edit()
	until("and one more edit", 30*time.Second, current)
	stop()
}

// small makes a picture that is no wider than 360.
func small(b []byte) ([]byte, error) {
	from, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	size := from.Bounds().Size()
	n := (size.X + 359) / 360
	to := image.NewRGBA(image.Rect(0, 0, size.X/n, size.Y/n))
	for y := range size.Y / n {
		for x := range size.X / n {
			var sum [3]uint32
			for i := range n * n {
				r, g, b, _ := from.At(from.Bounds().Min.X+x*n+i%n, from.Bounds().Min.Y+y*n+i/n).RGBA()
				sum[0], sum[1], sum[2] = sum[0]+r>>8, sum[1]+g>>8, sum[2]+b>>8
			}
			d := uint32(n * n)
			to.Set(x, y, color.RGBA{uint8(sum[0] / d), uint8(sum[1] / d), uint8(sum[2] / d), 255})
		}
	}
	var out bytes.Buffer
	err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, to)
	return out.Bytes(), err
}
