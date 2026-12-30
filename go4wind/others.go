package go4wind

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// others knows the classes that a project has from Tailwind besides those of
// the stylesheet that is checked. A class that one of these has is no mistake,
// since it is not known which of them a page loads:
//
//   - the project's other stylesheets, each with a theme of its own
//   - Tailwind's script, for the pages that make their CSS in the browser
//   - daisyUI and the like, from a server
//
// What a page loads that stands alone is only for that page.
type others struct {
	*missing
	looked bool
	have   []origin
	isFor  func(file string) bool // for the page that find is at
	unread []unread
	// madeFrom are the files of the configs and the plugins that were read for this
	madeFrom deps
}

// origin has classes from elsewhere.
type origin struct {
	isFor func(file string) bool  // nil if every page can have them
	has   func(class string) bool // nil for a framework whose classes are not known
}

// unread is a config that Tailwind 4 does not read, because no stylesheet names it.
type unread struct {
	file string
	has  func(class string) bool
}

// has reports whether a class in a file can be from elsewhere.
func (ot *others) has(file, class string, f classcheck.Finding) bool {
	ot.find()
	return slices.ContainsFunc(ot.have, func(from origin) bool {
		if from.isFor != nil && !from.isFor(file) {
			return false
		}
		if from.has == nil {
			return !f.Slip && !strings.ContainsAny(class, ":[(")
		}
		return from.has(class)
	})
}

// config returns the config that has a class and that Tailwind 4 does not read, or "".
func (ot *others) config(class string) string {
	if ot.version == 3 {
		return ""
	}
	ot.find()
	for _, u := range ot.unread {
		if u.has(class) {
			return u.file
		}
	}
	return ""
}

// find looks for them in the files of the project.
func (ot *others) find() {
	if ot.looked {
		return
	}
	ot.looked, ot.madeFrom = true, deps{}
	var configs []string
	has3 := ot.version == 3
	pages := map[string]bool{} // what they load, with its config
	ot.o.walk(func(file string, copied bool) {
		name := filepath.ToSlash(file)
		config := configRe.MatchString(path.Base(name))
		isInput := ot.inputs[name] && !(config && ot.version == 4) // that is only looked at for the version
		if copied || isInput || ot.isTest(name) || !config && !filekind.IsStylesheet(name) && !filekind.IsCode(name) {
			return
		}
		text, err := os.ReadFile(file)
		ot.isFor = nil
		switch {
		case err != nil:
		case config && !filekind.HasLongLine(text):
			configs = append(configs, file)
		case filekind.IsStylesheet(name):
			if !bytes.Contains(text, []byte("tailwind")) {
				return
			}
			switch s, _ := filekind.FindSign(string(text)); s.Kind {
			case filekind.Loads3:
				has3 = true
			case filekind.Loads4:
				ot.add(func() (*classcheck.Checker, error) { return ot.checker4(string(text), filepath.Dir(file)) })
			}
		case !mayLoad(string(text)):
		case isAlone(name, string(text)):
			ot.isFor = func(file string) bool { return filepath.ToSlash(file) == name }
			ot.page(name, string(text), map[string]bool{})
		default:
			ot.page(name, string(text), pages)
		}
	})
	ot.isFor = nil
	if !has3 { // a project that moved to Tailwind 4 can have a config that is left over
		for _, file := range configs {
			if c, err := try(func() (*classcheck.Checker, error) { return ot.checkerWith(file) }); err == nil {
				ot.unread = append(ot.unread, unread{file, exists(c)})
			}
		}
		return
	}
	if len(configs) == 0 && ot.version == 4 {
		ot.add(func() (*classcheck.Checker, error) { return ot.checker3("", nil) })
	}
	for _, file := range configs {
		ot.add(func() (*classcheck.Checker, error) { return ot.checker3(file, ot.madeFrom.read) })
	}
}

// add adds the classes of a stylesheet. One that cannot be made has none.
func (ot *others) add(load func() (*classcheck.Checker, error)) {
	if c, err := try(load); err == nil {
		ot.have = append(ot.have, origin{ot.isFor, exists(c)})
	}
}

func exists(c *classcheck.Checker) func(class string) bool {
	return func(class string) bool {
		exists, err := try(func() (bool, error) { return c.Exists(class), nil })
		return exists && err == nil
	}
}

// try calls f, and returns a panic in it as an error: a config that is not
// checked can ask for what go4wind does not have.
func try[T any](f func() (T, error)) (out T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("go4wind: %v", r)
		}
	}()
	return f()
}

func noOwn(string) bool { return false }

// checker3 is for a config of Tailwind 3, or its default one if file is "".
func (ot *others) checker3(file string, readFile func(string) ([]byte, error), plugins ...string) (*classcheck.Checker, error) {
	o := Options{Dir: ot.o.Dir, ConfigPath: file, ReadConfig: ot.o.ReadConfig, Plugins: plugins}
	if file == "" {
		readFile = func(string) ([]byte, error) { return nil, os.ErrNotExist }
	}
	cfg, _, err := o.readConfig("", readFile)
	if err != nil {
		return nil, err
	}
	return classcheck.Tailwind3(cfg, tailwind.NewContext(cfg), noOwn), nil
}

// checker4 is for a stylesheet of Tailwind 4 in a folder. It does without those
// that it imports and that are not there.
func (ot *others) checker4(css, dir string) (*classcheck.Checker, error) {
	load := ot.o.LoadModule
	if load == nil {
		load = tailwind4.LoadModule
	}
	inGo := &goFiles{folders: []string{dir, ot.o.Dir}, read: jsmodule.FromDisk, noGo: true}
	compiled, err := tailwind4.Compile(css, tailwind4.Options{
		Base: dir,
		LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
			sheet, _, err := inGo.load(id, base)
			if err != nil {
				return tailwind4.Stylesheet{Base: base}, nil
			}
			return sheet, nil
		},
		LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			r.ReadFile = ot.madeFrom.read
			return load(r)
		},
	})
	if err != nil {
		return nil, err
	}
	return classcheck.Tailwind4(compiled, noOwn), nil
}

// checkerWith is for the stylesheet that is checked, with a config that it does not name.
func (ot *others) checkerWith(config string) (*classcheck.Checker, error) {
	css, err := ot.o.readInput(os.ReadFile)
	if err != nil {
		return nil, err
	}
	return ot.checker4(css+"\n"+ot.atConfig(config), ot.o.inputDir())
}

// atConfig returns the line that makes the stylesheet load a config.
func (ot *others) atConfig(config string) string {
	name := config
	if rel, err := filepath.Rel(realSlashPath(ot.o.inputDir()), realSlashPath(config)); err == nil {
		name = filepath.ToSlash(rel)
		if !strings.HasPrefix(name, "../") {
			name = "./" + name
		}
	}
	return "@config " + strconv.Quote(name) + ";"
}

// ---- what pages load from a server ----

var (
	// Tailwind's script, for version 3 and 4
	script3Re = lazyregexp.New(`//cdn\.tailwindcss\.com[\w./-]*(?:\?plugins=([\w,-]*))?`)
	script4Re = lazyregexp.New(`/@tailwindcss/browser\b`)
	// Its config, in the page or in a script
	configIsRe = lazyregexp.New(`tailwind\.config\s*=\s*`)
	themeIsRe  = lazyregexp.New(`(?s)<style\b[^>]*type=["']text/tailwindcss["'][^>]*>(.*?)</style>`)

	// frameworks have classes that look like Tailwind's.
	frameworks = []string{"@coreui", "@tabler", "bootstrap", "bulma", "daisyui", "flowbite", "fomantic-ui", "foundation-sites", "franken-ui",
		"materialize", "mdb-ui-kit", "mdbootstrap", "popui", "semantic-ui", "tachyons", "tailwindcss", "tw-elements", "twitter-bootstrap"}
	frameworkRe = lazyregexp.New(`//[\w.:-]+/(?:[^\s"'<>]*/)?(` + strings.Join(frameworks, "|") + `)(?:-css)?(@[^\s"'<>/]*)?(/[^\s"'<>]*\.css)?["'\s>?)]`)
)

var (
	documentRe = lazyregexp.New(`(?i)<html[\s>]`)
	// partsRe matches templates, and scripts that get something: htmx, Datastar, fetch and import.
	partsRe     = lazyregexp.New(`\{\{|\{%|<%|\bhx-|@(?:get|post|put|patch|delete)\(|\bfetch\(|\binnerHTML\b|\bimport\b[^;"'` + "`" + `]*["'` + "`" + `]\.`)
	scriptSrcRe = lazyregexp.New(`(?i)<script\b[^>]*\ssrc\s*=\s*["']?([^\s"'>]*)`)
)

// mayLoad reports whether page can find something in a text. It takes less time than the
// expressions.
func mayLoad(text string) bool {
	return strings.Contains(text, "tailwind") || slices.ContainsFunc(frameworks, func(name string) bool { return strings.Contains(text, "/"+name) })
}

// isAlone reports whether a page is a whole document that gets nothing from the other files
// of the project, as a mock-up is: it is no template, and no script adds something to it.
func isAlone(name, text string) bool {
	return (strings.HasSuffix(name, ".html") || strings.HasSuffix(name, ".htm")) && documentRe.MatchString(text) && !partsRe.MatchString(text) &&
		!slices.ContainsFunc(scriptSrcRe.FindAllStringSubmatch(text, -1), func(m []string) bool { return !strings.Contains(m[1], "//") })
}

// page adds what a page loads. seen has what others load.
func (ot *others) page(name, text string, seen map[string]bool) {
	text = classfind.WithoutComments(text)
	isNew := func(what string) bool {
		if seen[what] {
			return false
		}
		seen[what] = true
		return true
	}
	if m := script3Re.FindStringSubmatch(text); m != nil && isNew("3 "+m[1]) {
		plugins := slices.DeleteFunc(strings.Split(m[1], ","), func(name string) bool { return !slices.Contains(tailwind.PluginNames(), name) })
		ot.add(func() (*classcheck.Checker, error) { return ot.checker3("", nil, plugins...) })
	}
	for _, m := range configIsRe.FindAllStringIndex(text, -1) {
		if config := object(text[m[1]:]); config != "" && isNew(config) {
			read := func(string) ([]byte, error) { return []byte("module.exports = " + config), nil }
			ot.add(func() (*classcheck.Checker, error) { return ot.checker3(filepath.FromSlash(name)+".js", read) })
		}
	}
	if script4Re.MatchString(text) {
		css := `@import "tailwindcss";`
		for _, m := range themeIsRe.FindAllStringSubmatch(text, -1) {
			css += "\n" + m[1]
		}
		if isNew(css) {
			ot.add(func() (*classcheck.Checker, error) { return ot.checker4(css, ot.o.Dir) })
		}
	}
	for _, m := range frameworkRe.FindAllStringSubmatch(text, -1) {
		framework, version, sheet := m[1], m[2], m[3]
		if version == "" && sheet == "" || !isNew(framework+version) {
			continue
		}
		switch framework {
		case "tailwindcss":
			ot.add(func() (*classcheck.Checker, error) { return ot.checker3("", nil) })
		case "daisyui":
			ot.daisyUI(version)
		default:
			ot.have = append(ot.have, origin{isFor: ot.isFor})
		}
	}
}

// daisyUI adds the classes of a version of daisyUI, without Tailwind's own.
func (ot *others) daisyUI(version string) {
	add := func(with, without func() (*classcheck.Checker, error)) {
		if c, err := try(with); err == nil {
			if tailwinds, err := try(without); err == nil {
				ot.have = append(ot.have, origin{ot.isFor, func(class string) bool { return c.Exists(class) && !tailwinds.Exists(class) }})
			}
		}
	}
	if !strings.HasPrefix(version, "@5") {
		add(func() (*classcheck.Checker, error) { return ot.checker3("", nil, "daisyui") },
			func() (*classcheck.Checker, error) { return ot.checker3("", nil) })
	}
	if !strings.HasPrefix(version, "@4") {
		add(func() (*classcheck.Checker, error) {
			return ot.checker4(`@import "tailwindcss"; @plugin "daisyui";`, ot.o.Dir)
		},
			func() (*classcheck.Checker, error) { return ot.checker4(`@import "tailwindcss";`, ot.o.Dir) })
	}
}

// object returns the JavaScript object that src starts with, "" when it does not
// end.
func object(src string) string {
	depth := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case '"', '\'', '`':
			for i++; i < len(src) && src[i] != c; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case '/':
			end := ""
			if strings.HasPrefix(src[i:], "//") {
				end = "\n"
			} else if strings.HasPrefix(src[i:], "/*") {
				end = "*/"
			}
			if end != "" {
				n := strings.Index(src[i+2:], end)
				if n < 0 {
					return ""
				}
				i += 2 + n + len(end) - 1
			}
		}
		if depth == 0 {
			return src[:min(i+1, len(src))]
		}
	}
	return ""
}
