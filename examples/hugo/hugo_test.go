// Package hugo tests the guide in README.md with the site that it is about.
// The tests that need Hugo are skipped when there is none; the workflow "Hugo"
// has it.
package hugo

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These commands and lines are in the guide.
const (
	build  = "gotw -i assets/css/main.css -o assets/css/site.css"
	watch  = build + " -watch"
	theme4 = "gotw -i themes/NAME/assets/css/main.css -o assets/css/site.css"
	theme3 = `gotw -c themes/NAME/tailwind.config.js -content "./{layouts,content,themes}/**/*.{html,js,md}" -i themes/NAME/assets/css/main.css -o assets/css/site.css`

	importTheme = "@import \"../../themes/NAME/assets/css/main.css\";\n@source \"../..\";"
)

// TestGuide checks that each file is in the guide as it is in the example, and
// that the guide has the commands and lines that these tests use.
func TestGuide(t *testing.T) {
	guide := read(t, "README.md")
	link := regexp.MustCompile(`\]\(((?:site|tailwind3)/[^)]+)\)`)
	blocks := regexp.MustCompile("(?s)\n```[a-z-]*\n(.+?\n)```\n").FindAllStringSubmatchIndex(guide, -1)
	if len(blocks) != 6 {
		t.Errorf("found %d files, want 6", len(blocks))
	}
	for _, block := range blocks {
		// The text before a file links to it
		links := link.FindAllStringSubmatch(guide[:block[0]], -1)
		file := links[len(links)-1][1]
		if code := guide[block[2]:block[3]]; !strings.Contains(read(t, file), code) {
			t.Errorf("%s is not like this:\n%s", file, code)
		}
	}
	plain := regexp.MustCompile("\n {4,}").ReplaceAllString(guide, "\n")
	for _, text := range []string{build, watch, theme4, theme3, importTheme} {
		if !strings.Contains(plain, "\n"+text+"\n") {
			t.Errorf("the guide lacks this:\n%s", text)
		}
	}
}

// TestStylesheet builds the stylesheet of the site. It has to be the same as
// the one by Tailwind's own command (reference/make-mixed-fixtures.cjs for
// version 3, reference/tailwind4/make-cli-fixtures.mjs for version 4).
func TestStylesheet(t *testing.T) {
	bothVersions(t, func(t *testing.T, s *site) {
		s.run(build)
		if got, want := s.read("assets/css/site.css"), read(t, fmt.Sprintf("testdata/tailwind%d.css", s.tailwind)); got != want {
			t.Errorf("Tailwind writes another stylesheet than gotw:\n%s", got)
		}
	})
}

// TestPublish follows "Publish it".
func TestPublish(t *testing.T) {
	needHugo(t)
	bothVersions(t, func(t *testing.T, s *site) {
		s.fail("hugo", "assets/css/site.css is missing: run gotw first")
		builds := []string{build}
		if s.tailwind == 4 {
			builds = append(builds, build+" -minify")
		}
		for _, build := range builds {
			s.run(build)
			s.run("hugo")
			css := s.read("assets/css/site.css")
			for _, page := range []string{"index.html", "posts/moss/index.html"} {
				if link, got := s.stylesheet(page); got != css {
					t.Errorf("%s: %s links to %s, which is not what gotw wrote", build, page, link)
				}
			}
		}
		// A class that is gone from the site, but not from the old pages
		s.edit("layouts/home.html", "font-medium ", "")
		s.run(build)
		if strings.Contains(s.read("assets/css/site.css"), ".font-medium") {
			t.Error("the stylesheet still has a class that only the old pages in public have")
		}
	})

	t.Run("site.css in git", func(t *testing.T) {
		s := newSite(t, 4)
		s.edit(".gitignore", "/assets/css/site.css\n", "")
		s.write("assets/css/main.css", s.read("assets/css/main.css")+"@source not \"./site.css\";\n")
		s.run(build)
		s.edit("layouts/home.html", "text-slate-500", "")
		s.run(build)
		if strings.Contains(s.read("assets/css/site.css"), "--color-slate-500") {
			t.Error("the stylesheet still has a variable that only the last one used")
		}
	})

	// The guide warns of this. Once it no longer happens, the guide can say so.
	t.Run("Hugo's minify", func(t *testing.T) {
		if hugoVersion(t) < 173 {
			t.Skip("some older versions leave alone what is in a @layer")
		}
		s := newSite(t, 4)
		s.edit("layouts/_partials/css.html", "| fingerprint", "| minify | fingerprint")
		s.edit("layouts/page.html", "prose", "prose rotate-0")
		s.run(build)
		s.run("hugo")
		if _, css := s.stylesheet("index.html"); !strings.Contains(css, ".rotate-0{rotate:0}") {
			t.Error("Hugo's minify keeps the unit of rotate: 0deg now")
		}
	})
}

// TestWork follows "Work on the site": it edits the site while gotw and Hugo
// run side by side, and asks the server for the page and the stylesheet.
func TestWork(t *testing.T) {
	needHugo(t)
	bothVersions(t, func(t *testing.T, s *site) {
		s.start(watch)
		s.wait(func() string {
			if _, err := os.Stat(s.path("assets/css/site.css")); err != nil {
				return err.Error()
			}
			return ""
		})
		address := freeAddress(t)
		host, port, _ := net.SplitHostPort(address)
		s.start("hugo server --bind " + host + " --port " + port)
		serves := func(path, want string) {
			t.Helper()
			s.wait(func() string {
				if got := get("http://" + address + path); !strings.Contains(got, want) {
					return fmt.Sprintf("%s lacks %s:\n%s", path, want, got)
				}
				return ""
			})
		}
		serves("/posts/moss/", `<link rel="stylesheet" href="/css/site.css">`)
		serves("/css/site.css", ".prose")

		s.edit("layouts/page.html", "prose", "prose mt-[13px]")
		serves("/posts/moss/", "prose mt-[13px]")
		serves("/css/site.css", `.mt-\[13px\]`)

		s.edit("content/posts/moss.md", "{.text-leaf}", "{.text-leaf .tracking-wide}")
		serves("/posts/moss/", `class="text-leaf tracking-wide"`)
		serves("/css/site.css", ".tracking-wide")

		s.write("content/posts/lichen.md", "---\ntitle: Lichen\n---\n\n## Colours {.text-orange-700}\n")
		serves("/posts/lichen/", `class="text-orange-700"`)
		serves("/css/site.css", ".text-orange-700")

		if s.tailwind == 3 {
			s.edit("tailwind.config.js", "#2f7d4f", "#123456")
			serves("/css/site.css", "rgb(18 52 86")
		} else {
			s.edit("assets/css/main.css", "#2f7d4f", "#123456")
			serves("/css/site.css", "--color-leaf: #123456")
		}
	})
}

// TestThemes follows "Themes", with a small theme.
func TestThemes(t *testing.T) {
	needHugo(t)
	const (
		config = "baseURL = \"https://example.org/\"\ntitle = \"Field notes\"\ndisableKinds = [\"taxonomy\", \"term\", \"section\"]\n"
		post   = "---\ntitle: Moss\n---\n\n## Where to look {.text-other}\n"
		page   = "<head>{{ partial \"css.html\" . }}</head>\n<body class=\"text-theme\">{{ .Content }}</body>\n"
		inNode = "{{ with resources.Get \"css/main.css\" | css.PostCSS }}<link rel=\"stylesheet\" href=\"{{ .RelPermalink }}\">{{ end }}\n"
	)
	partial := read(t, "site/layouts/_partials/css.html")

	// test runs f in a site with the theme in this folder. After that, Hugo's
	// stylesheet has to have the class of the theme and that of the page.
	test := func(name string, version int, folder string, f func(*site)) {
		t.Run(fmt.Sprintf("Tailwind %d, %s", version, name), func(t *testing.T) {
			s := &site{t, filepath.Join(t.TempDir(), "site"), version}
			s.write("hugo.toml", config+"theme = \"NAME\"\n")
			s.write("content/posts/moss.md", post)
			s.write(folder+"/layouts/all.html", page)
			s.write(folder+"/layouts/_partials/css.html", inNode)
			if version == 3 {
				s.write(folder+"/tailwind.config.js", "module.exports = {\n  content: ['./layouts/**/*.html'],\n  theme: { extend: { colors: { theme: '#111', other: '#222' } } },\n}\n")
				s.write(folder+"/assets/css/main.css", "@tailwind utilities;\n")
			} else {
				s.write(folder+"/layouts/_partials/css.html", strings.Replace(inNode, "PostCSS", "TailwindCSS", 1))
				s.write(folder+"/assets/css/main.css", "@import \"tailwindcss\";\n@theme { --color-theme: #111; --color-other: #222; }\n")
			}
			f(s)
			s.run("hugo")
			_, css := s.stylesheet("posts/moss/index.html")
			for _, class := range []string{".text-theme", ".text-other"} {
				if !strings.Contains(css, class) {
					t.Errorf("the stylesheet lacks %s:\n%s", class, css)
				}
			}
		})
	}

	for version, command := range map[int]string{3: theme3, 4: theme4} {
		test("finished stylesheet", version, "themes/NAME", func(s *site) {
			const finished = "css/compiled/main.css"
			s.write("themes/NAME/layouts/_partials/css.html", strings.ReplaceAll(partial, "css/site.css", finished))
			s.write("themes/NAME/assets/"+finished, ".text-theme { color: #111 }\n")
			s.run(strings.Replace(command, "css/site.css", finished, 1))
		})
		test("a call that needs Node", version, "themes/NAME", func(s *site) {
			if version == 4 && hugoVersion(s.T) >= 165 {
				s.fail("hugo", `access denied: "tailwindcss" is not whitelisted`)
			}
			s.write("layouts/_partials/css.html", partial)
			s.run(command)
		})
		test("Hugo module", version, "../theme", func(s *site) {
			const module = "github.com/OWNER/NAME"
			s.write("../theme/go.mod", "module "+module+"\n\ngo 1.24\n")
			s.write("go.mod", "module example.org/site\n\ngo 1.24\n\nrequire "+module+" v0.0.0\n\nreplace "+module+" => ../theme\n")
			s.write("hugo.toml", config+"[[module.imports]]\npath = \""+module+"\"\n")
			s.write("layouts/_partials/css.html", partial)
			s.run("hugo mod vendor")
			s.run(strings.NewReplacer("themes/NAME", "_vendor/"+module, "themes", "_vendor").Replace(command))
		})
	}
	test("source(none)", 4, "themes/NAME", func(s *site) {
		s.edit("themes/NAME/assets/css/main.css", `"tailwindcss"`, `"tailwindcss" source(none)`)
		s.write("assets/css/main.css", importTheme)
		s.write("layouts/_partials/css.html", partial)
		s.run(build)
	})
}

// TestBuildStats follows "Classes that a template puts together".
func TestBuildStats(t *testing.T) {
	needHugo(t)
	bothVersions(t, func(t *testing.T, s *site) {
		s.edit("layouts/page.html", "prose", `prose text-{{ .Params.color }}-700`)
		s.write("content/posts/lichen.md", "---\ntitle: Lichen\ncolor: orange\n---\n")
		s.write("hugo.toml", s.read("hugo.toml")+"\n[build.buildStats]\nenable = true\n")
		if s.tailwind == 3 {
			s.edit("tailwind.config.js", "content: [", "content: ['./hugo_stats.json', ")
		}
		s.run(build)
		s.run("hugo")
		if strings.Contains(s.read("assets/css/site.css"), ".text-orange-700") {
			t.Error("the class was found without Hugo")
		}
		s.run(build)
		s.run("hugo")
		if _, css := s.stylesheet("posts/lichen/index.html"); !strings.Contains(css, ".text-orange-700") {
			t.Error("the stylesheet lacks the class that Hugo listed")
		}
	})
	t.Run("in the stylesheet", func(t *testing.T) {
		s := newSite(t, 4)
		s.write("assets/css/main.css", s.read("assets/css/main.css")+"@source inline(\"text-{red,green}-700\");\n")
		s.run(build)
		for _, class := range []string{".text-red-700", ".text-green-700"} {
			if !strings.Contains(s.read("assets/css/site.css"), class) {
				t.Errorf("the stylesheet lacks %s", class)
			}
		}
	})
}

// gotw is the command, built for these tests.
var gotw string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "hugo-example-")
	if err == nil {
		gotw = filepath.Join(dir, "gotw")
		if runtime.GOOS == "windows" {
			gotw += ".exe"
		}
		var out []byte
		if out, err = exec.Command("go", "build", "-o", gotw, "../../cmd/gotw").CombinedOutput(); err != nil {
			err = fmt.Errorf("%w\n%s", err, out)
		}
	}
	code := 1
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

func needHugo(t *testing.T) {
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("this test needs Hugo")
	}
}

// hugoVersion returns the 165 of version 0.165.1.
func hugoVersion(t *testing.T) (minor int) {
	out, err := exec.Command("hugo", "version").Output()
	if _, err2 := fmt.Sscanf(string(out), "hugo v0.%d.", &minor); err != nil || err2 != nil {
		t.Fatalf("hugo version: %q, %v, %v", out, err, err2)
	}
	return minor
}

// site is a Hugo site in a temporary folder.
type site struct {
	*testing.T
	dir      string
	tailwind int // the version
}

func bothVersions(t *testing.T, test func(*testing.T, *site)) {
	for _, version := range []int{3, 4} {
		t.Run(fmt.Sprint("Tailwind ", version), func(t *testing.T) { test(t, newSite(t, version)) })
	}
}

// newSite copies the example.
func newSite(t *testing.T, version int) *site {
	s := &site{t, t.TempDir(), version}
	s.copy("site")
	if version == 3 {
		s.copy("tailwind3")
	}
	return s
}

func (s *site) copy(from string) {
	s.Helper()
	files := os.DirFS(from)
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := fs.ReadFile(files, name)
		if err == nil {
			s.write(name, string(text))
		}
		return err
	})
	if err != nil {
		s.Fatal(err)
	}
}

func (s *site) path(name string) string { return filepath.Join(s.dir, filepath.FromSlash(name)) }

func (s *site) read(name string) string {
	s.Helper()
	return read(s.T, s.path(name))
}

func (s *site) write(name, text string) {
	s.Helper()
	if err := os.MkdirAll(filepath.Dir(s.path(name)), 0o755); err != nil {
		s.Fatal(err)
	}
	if err := os.WriteFile(s.path(name), []byte(text), 0o644); err != nil {
		s.Fatal(err)
	}
}

// edit replaces a text that the file has once.
func (s *site) edit(name, old, new string) {
	s.Helper()
	text := s.read(name)
	if n := strings.Count(text, old); n != 1 {
		s.Fatalf("%s has %q %d times", name, old, n)
	}
	s.write(name, strings.Replace(text, old, new, 1))
}

// stylesheet returns the address in the page's link to its stylesheet, and the
// stylesheet, after checking its hash.
func (s *site) stylesheet(page string) (link, css string) {
	s.Helper()
	found := regexp.MustCompile(`<link rel="stylesheet" href="/([^"]+)" integrity="sha256-([^"]+)" crossorigin="anonymous">`).FindStringSubmatch(s.read("public/" + page))
	if found == nil {
		s.Fatalf("%s has no link to a stylesheet:\n%s", page, s.read("public/"+page))
	}
	css = s.read("public/" + found[1])
	hash := sha256.Sum256([]byte(css))
	if got := base64.StdEncoding.EncodeToString(hash[:]); got != html.UnescapeString(found[2]) {
		s.Errorf("the hash of %s is %s, not %s", found[1], got, found[2])
	}
	return found[1], css
}

// command makes a command of the guide ready to run in the site's folder.
func (s *site) command(line string) *exec.Cmd {
	words := strings.Fields(strings.ReplaceAll(line, `"`, ""))
	if words[0] == "gotw" {
		words[0] = gotw
	}
	cmd := exec.Command(words[0], words[1:]...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "HUGO_CACHEDIR="+filepath.Join(filepath.Dir(gotw), "cache"))
	return cmd
}

func (s *site) run(line string) {
	s.Helper()
	if out, err := s.command(line).CombinedOutput(); err != nil {
		s.Fatalf("%s: %v\n%s", line, err, out)
	}
}

// fail runs a command that has to fail with a message.
func (s *site) fail(line, message string) {
	s.Helper()
	if out, err := s.command(line).CombinedOutput(); err == nil || !strings.Contains(string(out), message) {
		s.Errorf("%s: %v, want the message %q\n%s", line, err, message, out)
	}
}

// start runs a command until the test ends. If the test fails, it shows what
// the command printed.
func (s *site) start(line string) {
	s.Helper()
	log, err := os.CreateTemp(filepath.Dir(gotw), "log-")
	if err != nil {
		s.Fatal(err)
	}
	cmd := s.command(line)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		s.Fatal(err)
	}
	s.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		log.Close()
		if s.Failed() {
			s.Logf("%s:\n%s", line, read(s.T, log.Name()))
		}
	})
}

// wait calls problem until it returns none.
func (s *site) wait(problem func() string) {
	s.Helper()
	var last string
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if last = problem(); last == "" {
			return
		}
	}
	s.Fatal(last)
}

func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func get(address string) string {
	res, err := http.Get(address)
	if err != nil {
		return err.Error()
	}
	defer res.Body.Close()
	text, err := io.ReadAll(res.Body)
	if err != nil {
		return err.Error()
	}
	return string(text)
}

// freeAddress returns an address that no server uses.
func freeAddress(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}
