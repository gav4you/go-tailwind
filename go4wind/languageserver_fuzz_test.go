//go:build go1.25

package go4wind

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/lsp"
)

// editorFile is a file of a project that somebody has open in an editor, with the texts that
// it can have. "" is for none. The project starts with the first one.
type editorFile struct {
	name  string
	texts []string
}

// editorFiles returns the files of a project that aren't pages.
func editorFiles(version int) []editorFile {
	common := []editorFile{
		{"go.mod", []string{"module example.com/app\n", ""}},
		{"static/site.css", []string{".card { margin: 3px }\n.sm\\:own { top: 0 }\n", "", ".card-title, .flexx { color: red }\n", ".card { margin: "}},
		{"colors.json", []string{`{ "brand": "#112233" }`, `{ "brand": "#445566", "other": "red" }`, `{ "brand": "gold", "pages": ["./admin/*.html"] }`, "", "{"}},
		{"plugin.js", []string{
			"module.exports = ({ addUtilities }) => addUtilities({ '.own': { top: 0 } })\n",
			"module.exports = ({ addUtilities, addVariant }) => { addUtilities({ '.own': { left: 0, color: 'red' }, '.own-b': { top: 0 } }); addVariant('third', '&:nth-child(3)') }\n",
			"module.exports = {", "",
		}},
	}
	if version == 3 {
		config := func(more string) string {
			return "module.exports = { content: ['./views/**/*', './web/*.{tsx,vue}'], theme: { extend: { colors: require('./colors.json') } }, " + more + " }\n"
		}
		return append([]editorFile{
			{"app.css", []string{
				"@tailwind base;\n@tailwind components;\n@tailwind utilities;\n@layer components { .btn { @apply p-4 text-brand; } }\n",
				"@import './theme.css';\n@tailwind utilities;\n.btn { @apply flexx p-4 px-2 }\n",
				"@config './admin/tailwind.config.js';\n@tailwind utilities;\n",
				"@tailwind utilities;\n.btn { color: theme('colors.brand') }\n@screen md { .btn { top: 0 } }\n",
				"@tailwind utilities;\n.btn { color: theme('colors.brnd') }\n",
				"@tailwind utilities;\n.btn {", "",
			}},
			{"theme.css", []string{".theme { @apply underline }\n", "@layer utilities { .own-c { top: 0 } }\n", "@layer utilities {", ""}},
			{"tailwind.config.js", []string{
				config("plugins: [require('./plugin')]"), config("prefix: 'tw-'"), config("darkMode: 'class', corePlugins: { float: false }"), config("content: ['./views/*.html']"), config("content: require('./colors.json').pages || ['./views/*.html']"), "module.exports = {", "",
			}},
			{"admin/tailwind.config.js", []string{"", "module.exports = { content: ['./*.html'], theme: { colors: { admin: 'red' } } }\n", "module.exports = { content: ['../views/*.html'] }\n"}},
			{"admin/app.css", []string{"", "@tailwind utilities;\n", "@import '../app.css';\n"}},
		}, common...)
	}
	return append([]editorFile{
		{"app.css", []string{
			"@import \"tailwindcss\";\n@import './theme.css';\n@plugin './plugin.js';\n.btn { @apply p-4 text-brand; }\n",
			"@import \"tailwindcss\" source('./views');\n@source './web/*.tsx';\n@theme { --color-brand: #ff0000; --breakpoint-xs: 20rem }\n",
			"@import \"tailwindcss\" prefix(tw);\n@config './tailwind.config.js';\n",
			"@import \"tailwindcss\";\n@import './theme.css';\n.btn { @apply flexx p-4 px-2; @variant dark { top: 0 } }\n",
			"@import \"tailwindcss\";\n@source not inline('flex');\n@source './missing';\n.btn { color: theme(colors.brnd); margin: --spacing(2) }\n",
			"@tailwind utilities;\n@reference './theme.css';\n", "@import \"tailwindcss\";\n.btn {", ".btn { color: red }\n", "",
		}},
		{"theme.css", []string{
			"@theme { --color-brand: #112233; --color-other: var(--color-brand); }\n",
			"@theme { --spacing: 3px; --color-*: initial; --color-brand: gold }\n@custom-variant dark (&:where(.dark, .dark *));\n",
			"@utility own-* { tab-size: --value(integer); }\n@utility card { top: 0 }\n@config './tailwind.config.js';\n",
			"@source './admin/*.html';\n@theme { --color-brand: #112233; }\n", "@theme {", "@theme { --color-brand: }\n", "",
		}},
		{"tailwind.config.js", []string{
			"module.exports = { theme: { extend: { colors: require('./colors.json') } }, plugins: [require('./plugin')] }\n",
			"module.exports = { content: ['./admin/*.html'], darkMode: 'selector', theme: { colors: { brand: 'blue' } } }\n", "module.exports = {", "",
		}},
		{"parts/button.css", []string{"@reference '../app.css';\n.part { @apply p-4 text-brand own; }\n", "", "@reference '../theme.css';\n.part { @apply bg-brand flex; }\n", ".part { @apply flex; }\n"}},
		{"admin/app.css", []string{"", "@import \"tailwindcss\";\n@theme { --color-admin: red }\n", "@import \"tailwindcss\" source('../views');\n@theme { --color-admin: blue }\n"}},
		{"package.json", []string{"", "{}", `{ "devDependencies": { "tailwindcss": "^4.0.0" } }`}},
	}, common...)
}

// editorPages are the pages. The last ones aren't there at the start.
var editorPages = []string{"views/a.html", "views/b.templ", "views/c.go", "web/d.tsx", "web/e.vue", "admin/f.html", "views/deep/g.html", "views/new.html", "web/new.tsx", "static/new.html"}

var editorClasses = append([]string{"before:content-['«\u00a0']", "after:content-['😀']", "own\u3000flex"}, strings.Fields("flex flexx p-4 px-2 p-[16px] mt-2 mb-2 w-4 h-4 btn card card-title own own-3 own-b own-c text-brand bg-other text-admin tw:flex tw-flex "+
	"hover:btn hover:p-4 dark:p-2 md:flex xs:flex third:flex sm:own truncate contents outline-none sticky overflow-hidden form-input rounded [color:red] bg-[#ff0000] "+
	"decoration-clone break-words flex-grow float-left border-1 theme part hidden group-hover:block opacity-0 invisible space-x-2 !p-2 p-2! [&_p]:mt-1 underline md:own Flex text-sm text-lg")...)

// editorSettingsOf are settings that somebody can have, besides those of the rules.
var editorSettingsOf = []string{
	``, `"validate": false, `, `"rootFontSize": 10, "showPixelEquivalents": false, `, `"classFunctions": ["cn"], "classAttributes": ["data-class"], `, `"files": {"exclude": ["admin/**"]}, `,
	`"experimental": {"configFile": "app.css"}, `, `"experimental": {"classRegex": ["\"([^\"]*)\""]}, `, `"includeLanguages": {"go": "html"}, "colorDecorators": false, `, `"classFunctions": ["["], `,
	`"experimental": {"configFile": {"admin/app.css": "admin/**", "app.css": ["views/**", "**/*.css"]}}, `,
}

// editorLints are the settings of the rules. The shorter forms of names are not in most of
// them: a new server takes half a second to know them.
var editorLints = []string{
	`{"suggestCanonicalClasses": "ignore", "suggestFewerClasses": "ignore"}`, `{"suggestCanonicalClasses": "ignore", "suggestFewerClasses": "ignore", "unknownClass": "hint", "cssConflict": "error"}`,
	`{"suggestCanonicalClasses": "ignore", "suggestFewerClasses": "ignore", "invalidApply": "ignore", "buildError": "warning"}`, `{}`,
}

// FuzzEditor: whatever somebody does in an editor and with the files of a project, the
// language server says the same as one that is started then. Once everything is saved, it
// shows the same mistakes in the pages as go4wind check. The choices say what happens.
// reference/fuzz/hunt.mjs looks for some that make a difference, and so does this with
//
//	EDITOR_SEED=any EDITOR_COUNT=1000 go test ./go4wind -run FuzzEditor
//
// The time is not the real one, so nobody has to wait until the server has looked at a document.
func FuzzEditor(f *testing.F) {
	sessions := 8
	seed := [32]byte{0, 1}
	if s := os.Getenv("EDITOR_SEED"); s != "" {
		copy(seed[2:31], s)
		sessions, _ = strconv.Atoi(os.Getenv("EDITOR_COUNT"))
	}
	for i := range sessions {
		choices := make([]byte, 200)
		seed[0], seed[31] = byte(i), byte(i>>8)
		rand.NewChaCha8(seed).Read(choices)
		f.Add(choices)
	}
	f.Fuzz(func(t *testing.T, choices []byte) {
		t.Parallel()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		synctest.Test(t, func(t *testing.T) {
			newEditorSession(t, dir, choices[:min(len(choices), 1000)]).run()
		})
	})
}

// TestEditorAfterChanges has what FuzzEditor found, in as few steps as it takes. The project is
// one for Tailwind 4, with the first text of each file.
func TestEditorAfterChanges(t *testing.T) {
	t.Parallel()
	const reference = "@reference '../app.css';\n.part { @apply p-4 text-brand own; }\n"
	const admin = "@import \"tailwindcss\";\n@theme { --color-admin: red }\n"
	for name, steps := range map[string]func(*editorSession){
		// Before the server puts the classes in cn(…) in order, it builds their CSS. That notes the
		// names without any, and they looked like ones that the stylesheet excludes
		"classes after sorting": func(s *editorSession) {
			s.show("web/d.tsx", `<p className="flex">{cn("p-4 flex card")}</p>`)
			s.compare()
			s.write("web/d.tsx", written{0, 0, " "})
		},
		// A stylesheet with @reference has a project of its own
		"no reference": func(s *editorSession) {
			s.show("parts/button.css", reference)
			s.compare()
			s.write("parts/button.css", written{0, strings.Index(reference, ".part"), ""})
		},
		"no reference on the disk": func(s *editorSession) {
			s.show("parts/button.css", reference)
			s.compare()
			s.another("parts/button.css", ".part { @apply flex; }\n")
		},
		"a new reference": func(s *editorSession) {
			s.another("parts/button.css", ".part { @apply flex; }\n")
			s.show("parts/button.css", ".part { @apply flex; }\n")
			s.compare()
			s.write("parts/button.css", written{0, 0, "@reference '../app.css';\n"})
			s.keep("parts/button.css", false)
		},
		// The server looks for the projects two times, and its clock can say the same both times
		"two searches at once": func(s *editorSession) {
			s.show("admin/f.html", `<p class="text-admin">`)
			s.compare()
			s.another("admin/app.css", "@import \"tailwindcss\";\n@theme { --color-admin: red }\n")
			s.client.request("textDocument/hover", s.client.at("admin/f.html", 0, 0))
			s.another("admin/app.css", "")
		},
		// Nobody knows where the classes of a project are that has always had a mistake. So a page
		// can seem to be in it
		"a mistake that is gone": func(s *editorSession) {
			s.another("app.css", "@import \"tailwindcss\" source('./views');\n@plugin './plugin.js';\n")
			s.another("plugin.js", "")
			s.another("admin/app.css", admin)
			s.show("admin/f.html", `<p class="text-admin">`)
			s.isIn("admin/f.html", "app.css")
			s.another("plugin.js", "module.exports = () => {}\n")
		},
		// Only if it says so itself
		"a mistake in another project": func(s *editorSession) {
			s.another("plugin.js", "")
			s.another("admin/app.css", strings.Replace(admin, ";", " source('../views');", 1))
			s.show("views/a.html", `<p class="text-admin">`)
			s.isIn("views/a.html", "admin/app.css")
			s.another("plugin.js", "module.exports = () => {}\n")
		},
		// What somebody writes in a stylesheet can be a mistake in the one that imports it
		"a theme that is not saved": func(s *editorSession) {
			s.showSaved("theme.css")
			s.showSaved("app.css")
			s.compare()
			s.write("theme.css", written{1, 6, "t"})
		},
		"a theme that is closed": func(s *editorSession) {
			s.show("theme.css", "")
			s.showSaved("app.css")
			s.compare()
			s.leave("theme.css")
		},
		// If it had none before, that is known
		"a new mistake": func(s *editorSession) {
			s.show("views/a.html", `<p class="text-admin">`)
			s.compare()
			s.another("plugin.js", "")
			s.another("admin/app.css", admin)
			s.show("admin/f.html", `<p class="text-admin">`)
			s.isIn("admin/f.html", "admin/app.css")
			s.another("plugin.js", "module.exports = () => {}\n")
		},
		// The stylesheet of another project names the folder of the page now, or no longer
		"other sources": func(s *editorSession) {
			s.another("admin/app.css", admin)
			s.show("views/a.html", `<p class="text-admin">`)
			s.compare()
			s.another("admin/app.css", strings.Replace(admin, ";", " source('../views');", 1))
			s.compare()
			s.another("admin/app.css", admin)
		},
		// Two stylesheets name a page that nobody has saved yet, and one of them looks for its files
		// again after that
		"a page that is new": func(s *editorSession) {
			s.another("app.css", "@import \"tailwindcss\" source(none);\n@source './pages/*.html';\n")
			s.another("admin/app.css", "@import \"tailwindcss\" source(none);\n@source '../pages/*.html';\n@config './tailwind.config.js';\n@theme { --color-admin: red }\n")
			s.another("admin/tailwind.config.js", "module.exports = {}\n")
			s.show("pages/new.html", `<p class="text-admin">`)
			s.compare()
			s.keep("pages/new.html", false)
			s.another("admin/tailwind.config.js", "module.exports = { theme: {} }\n")
		},
		"a page that another stylesheet names": func(s *editorSession) {
			s.another("app.css", "@import \"tailwindcss\" source('./views');\n")
			s.another("admin/app.css", "@import \"tailwindcss\" source(none);\n@source '../pages/*.html';\n@theme { --color-admin: red }\n")
			s.show("pages/new.html", `<p class="text-admin">`)
			s.isIn("pages/new.html", "app.css")
			s.keep("pages/new.html", false)
			s.isIn("pages/new.html", "admin/app.css")
		},
		// No stylesheet names the config, so no build reads the plugin
		"a plugin of an old config": func(s *editorSession) {
			const plugin = "module.exports = (api) => api.addUtilities({ '.own': { top: 0 } })\n"
			s.another("app.css", "@import \"tailwindcss\";\n")
			s.another("tailwind.config.js", "module.exports = { plugins: [require('./plugin.js')] }\n")
			s.another("plugin.js", plugin)
			s.show("views/a.html", `<p class="md:own">`)
			s.compare()
			s.another("plugin.js", strings.Replace(plugin, "Utilities", "Base", 1))
		},
		// The editor doesn't say that a file changed that the config reads
		"other sources in secret": func(s *editorSession) {
			s.another("app.css", "@import \"tailwindcss\" prefix(tw);\n@config './tailwind.config.js';\n")
			s.another("tailwind.config.js", "module.exports = { content: require('./colors.json') }\n")
			s.another("colors.json", "[]")
			s.another("admin/app.css", admin)
			s.show("views/a.html", `<p class="contents flex">`)
			s.show("admin/f.html", `<p class="contents flex">`)
			s.compare()
			s.another("colors.json", `["./admin/*.html"]`)
		},
		"a stylesheet in secret": func(s *editorSession) {
			s.another("app.css", "")
			s.another("tailwind.config.js", "")
			s.show("views/a.html", `<p class="text-admin flexx">`)
			s.isIn("views/a.html", "")
			time.Sleep(10 * time.Second)
			s.did("app.css is another one, and nobody tells the editor")
			s.save("app.css", admin)
		},
		// A stylesheet in the folder of a front end can name pages outside of it
		"a new page elsewhere": func(s *editorSession) {
			s.another("app.css", "")
			s.another("admin/package.json", "{}")
			s.another("admin/app.css", "@import \"tailwindcss\" source(none);\n@source '../pages/*.html';\n")
			s.another("pages/a.html", `<p class="flexx">`)
			s.show("pages/new.html", `<p class="flexx">`)
			s.compare()
			s.keep("pages/new.html", false)
		},
		"styles in a page elsewhere": func(s *editorSession) {
			s.another("app.css", "")
			s.another("admin/package.json", "{}")
			s.another("admin/app.css", "@import \"tailwindcss\" source(none);\n@source '../pages/*.html';\n")
			s.another("pages/b.html", `<p class="flexx">`)
			s.show("pages/a.html", `<p class="flexx">`)
			s.showSaved("pages/b.html")
			s.compare()
			s.write("pages/a.html", written{0, 0, "<style>.flexx { color: red }</style>"})
			s.keep("pages/a.html", false)
		},
		// Files change twice, and no document of the project is open the first time
		"another change without a document": func(s *editorSession) {
			s.show("views/a.html", `<p class="flexx">`)
			s.compare()
			s.leave("views/a.html")
			s.another("static/site.css", "")
			time.Sleep(10 * time.Second)
			s.another("static/site.css", ".flexx { color: red }\n")
			s.show("views/a.html", `<p class="flexx">`)
		},
		// The settings change while the server looks at a document
		"a look with old settings": func(s *editorSession) {
			s.show("views/a.html", `<p class="flexx">`)
			s.compare()
			s.settings = `{"validate": false}`
			s.server.do(func() {
				d := s.server.docs[s.client.uri("views/a.html")]
				s.server.look(d)
				time.Sleep(time.Second) // what it finds has to wait
				s.server.newSettings(json.RawMessage(s.settings), nil)
				s.server.look(d)
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			synctest.Test(t, func(t *testing.T) {
				s := newEditorSession(t, dir, nil)
				steps(s)
				s.compare()
			})
		})
	}
}

// changingProject is a project whose files change. The choices say what is in them, and what
// happens. steps is that in words.
type changingProject struct {
	t       *testing.T
	dir     string
	version int // of Tailwind
	choices []byte
	files   []editorFile
	saves   int
	steps   []string
}

func newChangingProject(t *testing.T, dir string, choices []byte) *changingProject {
	p := &changingProject{t: t, dir: dir, choices: choices}
	p.version = 4 - p.next(2)
	p.files = editorFiles(p.version)
	for _, file := range p.files {
		p.save(file.name, file.texts[0])
	}
	for _, name := range editorPages[:len(editorPages)-3] {
		p.save(name, p.page(name))
	}
	return p
}

// editorSession is somebody who works on a project with an editor.
type editorSession struct {
	*changingProject
	settings string
	client   *editorClient
	server   *editorServer
	open     map[string]*openText
	isHasty  bool // things happen while the server still works on others
}

// openText is what somebody sees of a file in an editor.
type openText struct {
	text    string
	version int
}

func newEditorSession(t *testing.T, dir string, choices []byte) *editorSession {
	s := &editorSession{changingProject: newChangingProject(t, dir, choices), open: map[string]*openText{}}
	s.isHasty = s.next(4) == 0
	s.settings = `{"lint": ` + s.pick(editorLints...) + `}`
	s.did("Tailwind %d, with the settings %s, hasty: %v, after these steps:", s.version, s.settings, s.isHasty)
	s.client, s.server = s.start()
	return s
}

func (p *changingProject) next(n int) int {
	if len(p.choices) == 0 {
		return 0
	}
	c := int(p.choices[0])
	p.choices = p.choices[1:]
	if n > 256 && len(p.choices) > 0 {
		c = c<<8 | int(p.choices[0])
		p.choices = p.choices[1:]
	}
	return c % n
}

func (p *changingProject) pick(from ...string) string { return from[p.next(len(from))] }

func (p *changingProject) did(format string, args ...any) {
	p.steps = append(p.steps, fmt.Sprintf(format, args...))
}

// story returns the steps, without the folder that all paths are in.
func (p *changingProject) story() string {
	return strings.ReplaceAll(strings.Join(p.steps, "\n"), p.dir, "")
}

func (p *changingProject) path(name string) string {
	return filepath.Join(p.dir, filepath.FromSlash(name))
}

// save writes a file to the disk, or removes it.
func (p *changingProject) save(name, text string) {
	if text == "" {
		os.Remove(p.path(name))
		return
	}
	os.MkdirAll(filepath.Dir(p.path(name)), 0o755)
	if err := os.WriteFile(p.path(name), []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
	// Nobody saves a file twice within the smallest step that its time can have
	p.saves++
	at := time.Date(2001, 1, 1, 0, 0, p.saves, 0, time.UTC)
	if err := os.Chtimes(p.path(name), at, at); err != nil {
		p.t.Fatal(err)
	}
}

// classes returns some class names.
func (p *changingProject) classes() (all []string) {
	for range 1 + p.next(5) {
		all = append(all, p.pick(editorClasses...))
	}
	return all
}

// page returns some text for a page.
func (p *changingProject) page(name string) string {
	list := func() string {
		all := p.classes()
		return strings.Join(all, " ")
	}
	switch filepath.Ext(name) {
	case ".templ":
		return "package views\n\ntempl B() {\n\t<p class=\"" + list() + "\">é</p>\n\t<button class={ \"" + list() + "\", templ.KV(\"" + list() + "\", true) }></button>\n}\n"
	case ".go":
		return "package views\n\nvar class = \"" + list() + "\"\n\nfunc f() string { return \"" + list() + "\" }\n"
	case ".tsx":
		return "export const D = () => <p className=\"" + list() + "\">{cn(\"" + list() + "\")}</p>\n"
	case ".vue":
		return "<template><p class=\"" + list() + "\"></p></template>\r\n<style scoped>\r\n.e { @apply " + list() + "; }\r\n</style>\r\n"
	}
	return "<div class=\"" + list() + "\">\n  <p class='" + list() + "'>\U0001f600</p><i class=\"" + list() + "\"></i>\n</div>\n<style>.hero { color: red }</style>\n"
}

// start starts a language server.
func (s *editorSession) start() (c *editorClient, server *editorServer) {
	c = connectEditorTo(s.t, s.dir, map[string]json.RawMessage{"tailwindCSS": json.RawMessage(s.settings)}, func(in io.Reader, out io.Writer) error {
		server = newEditorServer(Options{}, EditorOptions{Fold: 20, Colors: true}, in, out)
		return server.run()
	})
	s.t.Cleanup(c.stop)
	uri := lsp.URIOf(s.dir)
	c.request("initialize", fmt.Sprintf(`{"rootUri": %q, "workspaceFolders": [{"uri": %q, "name": "project"}], "capabilities": %s}`, uri, uri, allCapabilities))
	c.tell("initialized", `{}`)
	return c, server
}

// isBroken reports whether a server knows a project with a mistake that stops all of it. Then it
// goes by what it knows from before, which a new one doesn't.
func (s *editorServer) isBroken() bool {
	return slices.ContainsFunc(s.allProjects(), func(p *editorProject) bool {
		c := s.finder.projects[p]
		return p.isBefore || c != nil && c.isBefore
	})
}

func (s *editorSession) openIn(c *editorClient, name string) {
	text := s.open[name]
	raw, _ := json.Marshal(map[string]any{"textDocument": map[string]any{"uri": c.uri(name), "languageId": editorLanguages[filepath.Ext(name)], "version": text.version, "text": text.text}})
	c.tell("textDocument/didOpen", string(raw))
}

// watched tells the editor's server that a file is another one now, if it wants to know that.
func (s *editorSession) watched(name string) {
	base := filepath.Base(name)
	if filepath.Ext(name) == ".css" || base == "package.json" || base == "go.mod" || strings.HasPrefix(base, "tailwind") {
		kind := 2
		if _, err := os.Stat(s.path(name)); err != nil {
			kind = 3
		}
		s.client.tell("workspace/didChangeWatchedFiles", fmt.Sprintf(`{"changes": [{"uri": %q, "type": %d}]}`, s.client.uri(name), kind))
	}
}

func (s *editorSession) run() {
	for len(s.choices) > 0 {
		s.step()
		if !s.isHasty {
			time.Sleep(time.Millisecond) // which goes by once nothing else is left to do
		}
		if s.next(3) == 0 {
			s.compare()
		}
		if s.next(4) == 0 {
			time.Sleep(time.Duration(s.next(256)) * 20 * time.Millisecond)
		}
	}
	s.compare()
	s.compareWithCheck()
}

// step does one thing.
func (s *editorSession) step() {
	names := slices.Sorted(maps.Keys(s.open))
	what := s.next(12)
	if len(names) == 0 && what < 7 {
		what = 7
	}
	switch what {
	case 0, 1, 2, 3, 4:
		name := s.pick(names...)
		text := s.open[name].text
		var parts []written
		for range 1 + s.next(2) {
			lines := lsp.NewText(text, false)
			start := lines.Offset(lines.Position(s.next(len(text) + 1)))
			end := start
			if s.next(2) == 0 {
				end = max(start, lines.Offset(lines.Position(start+s.next(12))))
			}
			part := written{start, end, s.pick("", " ", "\n", "\r\n", "\"", "'", "<", ">", "{", "}", "-", ":", "x", "é", "\U0001f600", "/* ", "@apply ", " class=\"", s.pick(editorClasses...), s.pick(editorClasses...)+" ", " "+s.pick(editorClasses...))}
			text = part.in(text)
			parts = append(parts, part)
		}
		s.write(name, parts...)
	case 5:
		if name := s.pick(names...); s.open[name].text != "" {
			s.keep(name, s.next(2) == 0)
		}
	case 6:
		s.leave(s.pick(names...))
	case 7, 8:
		name := s.pick(editorPages...)
		if s.next(3) == 0 {
			name = s.files[s.next(len(s.files))].name
		}
		if s.open[name] != nil || editorLanguages[filepath.Ext(name)] == "" {
			return
		}
		if text, err := os.ReadFile(s.path(name)); err == nil {
			s.show(name, string(text))
		} else if slices.Contains(editorPages, name) {
			s.show(name, s.page(name))
		}
	case 9, 10:
		file := s.files[s.next(len(s.files))]
		s.another(file.name, s.pick(file.texts...))
	case 11:
		lint := editorLints[0]
		if s.next(8) == 0 {
			lint = s.pick(editorLints...)
		}
		s.set(`{` + s.pick(editorSettingsOf...) + `"lint": ` + lint + `}`)
	}
}

// written is a part of a document that somebody writes in place of another one.
type written struct {
	start, end int
	text       string
}

func (w written) in(text string) string { return text[:w.start] + w.text + text[w.end:] }

// show opens a document with this text, which need not be the one on the disk.
func (s *editorSession) show(name, text string) {
	s.did("open %s: %q", name, text)
	s.open[name] = &openText{text, 1}
	s.openIn(s.client, name)
}

// showSaved opens a document as it is on the disk.
func (s *editorSession) showSaved(name string) {
	text, err := os.ReadFile(s.path(name))
	if err != nil {
		s.t.Error(err)
	}
	s.show(name, string(text))
}

// write changes an open document, each part after the one before.
func (s *editorSession) write(name string, parts ...written) {
	d := s.open[name]
	var changes []any
	for _, part := range parts {
		s.did("write %q in place of %q in %s, at %d", part.text, d.text[part.start:part.end], name, part.start)
		changes = append(changes, map[string]any{"text": part.text, "range": lsp.NewText(d.text, false).Range(part.start, part.end)})
		d.text = part.in(d.text)
	}
	d.version++
	raw, _ := json.Marshal(map[string]any{"textDocument": map[string]any{"uri": s.client.uri(name), "version": d.version}, "contentChanges": changes})
	s.client.tell("textDocument/didChange", string(raw))
}

// keep saves an open document. Some editors say twice that they did.
func (s *editorSession) keep(name string, twice bool) {
	s.did("save %s", name)
	s.save(name, s.open[name].text)
	s.client.tell("textDocument/didSave", s.client.about(name))
	if twice {
		s.watched(name)
	}
}

// leave closes a document.
func (s *editorSession) leave(name string) {
	s.did("close %s", name)
	s.client.tell("textDocument/didClose", s.client.about(name))
	delete(s.open, name)
}

// another has another program write a file.
func (s *editorSession) another(name, text string) {
	s.did("%s is %q now", name, text)
	s.save(name, text)
	s.watched(name)
}

// set gives the editor other settings.
func (s *editorSession) set(settings string) {
	s.did("the settings are %s now", settings)
	s.settings = settings
	s.client.mu.Lock()
	s.client.settings["tailwindCSS"] = json.RawMessage(settings)
	s.client.mu.Unlock()
	s.client.tell("workspace/didChangeConfiguration", `{"settings": null}`)
}

// state shows what projects a server knows, and which one each document is in.
func (s *editorServer) state() string {
	var b strings.Builder
	about := func(p *editorProject) string {
		if p == nil {
			return "none"
		}
		c := s.finder.projects[p]
		checked := "not checked"
		if c != nil {
			checked = fmt.Sprint("checked, ", c.err)
		}
		return fmt.Sprintf("%p input %s config %s version %d own %v loaded %v err %v %s", p, s.nameOf(p.o.Input), s.nameOf(p.o.ConfigPath), p.o.Version, p.isOwn, p.system != nil, p.err, checked)
	}
	for _, p := range s.allProjects() {
		fmt.Fprintln(&b, about(p))
	}
	for _, uri := range slices.Sorted(maps.Keys(s.docs)) {
		fmt.Fprintln(&b, s.nameOf(s.docs[uri].file), "is in", about(s.docs[uri].project))
	}
	return b.String()
}

// compare asks the server and a new one the same.
func (s *editorSession) compare() {
	names := slices.Sorted(maps.Keys(s.open))
	time.Sleep(2 * time.Second)
	for _, name := range names {
		// An editor asks for something all the time. That is when the server looks whether
		// the files are others that it is told nothing about, such as those of a plugin
		s.client.request("textDocument/hover", s.client.at(name, 0, 0))
	}
	fresh, server := s.start()
	defer fresh.stop()
	for _, name := range names {
		s.openIn(fresh, name)
	}
	time.Sleep(10 * time.Second)
	synctest.Wait()
	if server.isBroken() {
		return
	}
	same := func(name, what, got, want string) {
		if got == want {
			return
		}
		from := 0
		for from < min(len(got), len(want)) && got[from] == want[from] {
			from++
		}
		from = max(0, from-200)
		s.t.Fatalf("%s\n%s of %s: from byte %d\n%.700s\nwant\n%.700s\nin\n%s\n%s\n---- a new one:\n%s", s.story(), what, name, from, got[from:], want[from:], s.open[name].text, s.server.state(), server.state())
	}
	for _, name := range names {
		same(name, "problems", s.client.lastProblems(name), fresh.lastProblems(name))
	}
	for _, name := range names {
		ask := func(method, params string) string {
			got := string(s.client.request(method, params))
			same(name, method+" "+params, got, string(fresh.request(method, params)))
			return got
		}
		about := s.client.about(name)
		for _, method := range []string{"textDocument/documentColor", "textDocument/documentLink", "textDocument/codeLens", "textDocument/foldingRange", "textDocument/semanticTokens/full"} {
			ask(method, about)
		}
		text := lsp.NewText(s.open[name].text, false)
		for _, only := range []string{`{"diagnostics": []}`, `{"diagnostics": [], "only": ["source"]}`} {
			raw, _ := json.Marshal(text.Range(0, len(text.Content)))
			ask("textDocument/codeAction", strings.TrimSuffix(about, "}")+`, "range": `+string(raw)+`, "context": `+only+`}`)
		}
		for i := range 6 {
			p := text.Position(s.next(len(text.Content) + 1))
			method := "textDocument/hover"
			if i%2 == 0 {
				method = "textDocument/completion"
			}
			ask(method, s.client.at(name, p.Line, p.Character))
		}
		raw, _ := json.Marshal(map[string]any{"uri": s.client.uri(name), "classLists": []string{strings.Join(editorClasses[:s.next(len(editorClasses))], " ")}})
		ask("@/tailwindCSS/sortSelection", string(raw))
	}
}

// compareWithCheck saves all documents, opens the other pages, and compares what the editor shows
// with what go4wind check says.
func (s *editorSession) compareWithCheck() {
	s.set(`{"lint": ` + editorLints[0] + `}`)
	for _, name := range slices.Sorted(maps.Keys(s.open)) {
		if s.open[name].text == "" {
			s.leave(name)
		} else {
			s.keep(name, true)
		}
	}
	for _, name := range editorPages {
		if text, err := os.ReadFile(s.path(name)); err == nil && s.open[name] == nil {
			s.show(name, string(text))
		}
	}
	time.Sleep(10 * time.Second)
	for name := range s.open {
		s.client.request("textDocument/hover", s.client.at(name, 0, 0))
	}
	time.Sleep(10 * time.Second)
	synctest.Wait()
	if s.server.isBroken() {
		return
	}
	of := func(file string) string {
		name, _ := filepath.Rel(s.dir, realFile(file))
		return filepath.ToSlash(name)
	}
	pages := map[*editorProject][]string{}
	for name := range s.open {
		if p := s.server.docs[s.client.uri(name)].project; p != nil && slices.Contains(editorPages, name) {
			pages[p] = append(pages[p], name)
		}
	}
	for p, names := range pages {
		var mistake error // in a rule, which the editor goes on without
		res, err := checkLike(nil, p.o, CheckOptions{}, &mistake)
		if err != nil {
			if !strings.Contains(err.Error(), "no classes to check") { // with a config without content
				s.t.Errorf("%s\ncheck says: %v", s.story(), err)
			}
			continue
		}
		said := map[string][]string{}
		for _, one := range res.Problems {
			said[of(one.File)] = append(said[of(one.File)], fmt.Sprintf("%d:%d %s", one.Line, one.Column, one.Message))
		}
		for _, name := range names {
			if !slices.ContainsFunc(res.Files, func(file string) bool { return of(file) == name }) {
				continue
			}
			if slices.ContainsFunc(said[name], func(what string) bool { return strings.Contains(what, "no pattern in") }) {
				continue // the check looks no further there
			}
			// The editor has a rule of its own for classes without effect, and the check
			// knows the whole pages that a component of templ is in
			skip := func(what string) bool {
				return strings.Contains(what, " has no effect next to ") || filepath.Ext(name) == ".templ" && layoutProblemRe.MatchString(what)
			}
			s.client.lastProblems(name)
			var shown []string
			lines := strings.Split(strings.ReplaceAll(s.open[name].text, "\r\n", "\n"), "\n")
			for _, d := range s.client.shown[name].Diagnostics {
				if _, ok := saidByCheck[d.Code]; ok {
					before := utf16.Encode([]rune(lines[d.Range.Start.Line]))[:d.Range.Start.Character]
					shown = append(shown, fmt.Sprintf("%d:%d %s", d.Range.Start.Line+1, len(utf16.Decode(before))+1, d.Message))
				}
			}
			sorted := func(list []string) string {
				list = slices.DeleteFunc(list, skip)
				slices.Sort(list)
				return strings.Join(list, "\n")
			}
			if got, want := sorted(shown), sorted(said[name]); got != want {
				s.t.Errorf("%s\nin %s the editor shows\n%s\nand go4wind check -i %s says\n%s\nin\n%s", s.story(), name, got, of(p.main()), want, s.open[name].text)
			}
		}
	}
}

var layoutProblemRe = regexp.MustCompile(`never sticks|keyboard focus|cuts nothing off|needs a mouse`)

// isIn looks whether an open document is in the project of a stylesheet, or in none.
func (s *editorSession) isIn(name, sheet string) {
	s.t.Helper()
	time.Sleep(3 * time.Second)
	in := make(chan string, 1)
	s.server.do(func() {
		if p := s.server.docs[s.client.uri(name)].project; p != nil {
			in <- s.server.nameOf(p.o.Input)
		}
		close(in)
	})
	if got := <-in; got != sheet {
		s.t.Errorf("%s\n%s is in the project of %q, not %q", s.story(), name, got, sheet)
	}
}

// lastProblems returns the problems that the editor shows in a file now.
func (c *editorClient) lastProblems(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	problems := c.problemsOf(c.uri(name))
	for len(problems) > 0 {
		c.shown[name] = <-problems
	}
	return problemsIn(c.shown[name])
}
