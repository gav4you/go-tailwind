package gotw

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
)

// PostCSSPlugin is the source of the PostCSS plugin that lets a Node build use
// go4wind in place of tailwindcss. It is a CommonJS module without
// dependencies, for a file such as gotw.cjs.
//
//go:embed postcss.cjs
var PostCSSPlugin string

// Stdio builds the stylesheets that a Node build asks for, until in ends. It is
// what PostCSSPlugin starts and talks to, over standard input and output:
// requests and answers are lines of JSON. The requests say which stylesheet and
// config to use; the rest is as in o, with the PostCSS pipeline.
//
// The command gotw has it as -stdio. A program of your own can call it to give
// the Node build a config or plugins that are written in Go.
func Stdio(o Options, in io.Reader, out io.Writer) error {
	o.Pipeline = PostCSS
	if err := o.check(); err != nil {
		return err
	}
	s := stdio{o: o, projects: map[projectKey]*stdioProject{}}
	dec, enc := json.NewDecoder(in), json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	for {
		var req stdioRequest
		if err := dec.Decode(&req); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if err := enc.Encode(s.answer(req)); err != nil {
			return err
		}
	}
}

// Projects keep the PostCSS plugin that an older gotw wrote. So a field can be
// added to these, but none changed or taken away.
type stdioRequest struct {
	ID     int    `json:"id"`
	CSS    string `json:"css"`
	From   string `json:"from"`   // the file CSS is from
	Dir    string `json:"dir"`    // where the Node build runs
	Config string `json:"config"` // "" for the one in Dir
}

type stdioAnswer struct {
	ID  int    `json:"id"`
	CSS string `json:"css"`
	// Sources has the tailwind.Node.SourceOffset of each node in CSS.
	Sources  []int    `json:"sources"`
	Warnings []string `json:"warnings"`
	// Files and Globs are what the stylesheet depends on besides its own text.
	Files []string    `json:"files"`
	Globs []stdioGlob `json:"globs"`
	Error *stdioError `json:"error,omitempty"`
}

type stdioGlob struct {
	Dir  string `json:"dir"`
	Glob string `json:"glob"`
}

type stdioError struct {
	Reason string `json:"reason"`
	Offset int    `json:"offset"` // where in the request's CSS, or -1
}

type stdio struct {
	o        Options
	projects map[projectKey]*stdioProject
}

// projectKey is what decides which config a stylesheet gets.
type projectKey struct{ dir, config, at string }

// stdioProject is a config with its content, which a Builder without a
// stylesheet of its own keeps up to date, and the stylesheets built with it.
type stdioProject struct {
	*Builder
	base   *tailwind.Builder      // has what the stylesheets share
	sheets map[string]*stdioSheet // those with a @tailwind rule, by file
	said   map[string]bool        // the warnings about the config that an answer had
}

type stdioSheet struct {
	css      string
	engine   *tailwind.Builder
	sources  []int // of its last build
	warnings []string
}

func (s *stdio) answer(req stdioRequest) stdioAnswer {
	a := stdioAnswer{ID: req.ID, Sources: []int{}, Warnings: []string{}, Files: []string{}, Globs: []stdioGlob{}}
	if at := s.tailwind4At(req); at >= 0 {
		a.Error = &stdioError{isTailwind4, at}
		return a
	}
	if err := guard(func() error { return s.build(req, &a) }); err != nil {
		a.Error = &stdioError{Reason: err.Error(), Offset: -1}
		var place *tailwind.BuildError
		if errors.As(err, &place) {
			a.Error.Reason, a.Error.Offset = place.Place()
		}
		var needsEngine *tailwind.UnsupportedError
		if errors.As(err, &needsEngine) {
			a.Error.Reason += "\nThe command gotwjs has one, in Go too. The option `command` of the PostCSS plugin runs it: https://github.com/gav4you/go4wind#in-a-node-build"
		}
	}
	return a
}

const isTailwind4 = "This is for Tailwind CSS 4, which the PostCSS plugin can't build yet. The command gotw can: https://github.com/gav4you/go4wind#tailwind-4\nIf the stylesheet is for Tailwind CSS 3, name its config with the option `config`."

// tailwind4At returns where a stylesheet for Tailwind 4 says that it is one, or
// -1. With a named config it is always for Tailwind 3.
func (s *stdio) tailwind4At(req stdioRequest) int {
	if s.o.Version != 0 || s.o.ConfigPath != "" || s.o.Config != nil || req.Config != "" {
		return -1
	}
	if best, _ := filekind.FindSign(req.CSS); best.Kind.Version() == 4 {
		return best.At
	}
	return -1
}

func (s *stdio) build(req stdioRequest, a *stdioAnswer) error {
	p, err := s.project(req)
	if err != nil {
		return err
	}
	isNew, err := p.loadConfig()
	a.Files = append(a.Files, p.watched()...)
	if err != nil {
		return err
	}
	if isNew {
		p.base = tailwind.NewBuilder(p.cfg, "", tailwind.Options{})
		p.sheets, p.said = map[string]*stdioSheet{}, map[string]bool{}
	}
	about := p.cfg.Warnings

	// Only @tailwind rules need the classes in the content.
	candidates := p.o.Candidates
	generates := strings.Contains(req.CSS, "@tailwind") || strings.Contains(req.CSS, "tailwindcss/")
	if generates && candidates == nil {
		if len(p.cfg.Content)+len(p.cfg.RawContent) == 0 {
			about = append(slices.Clip(about), noContent)
		}
		for _, c := range tailwind.ContentPaths(p.o.Dir, p.cfg.Content) {
			if c.Glob == "" {
				a.Files = append(a.Files, c.Base)
			} else {
				a.Globs = append(a.Globs, stdioGlob{c.Base, c.Glob})
			}
		}
		l := p.look(true)
		if l.err != nil {
			return l.err
		}
		p.rev++
		if err := p.loadContent(&l); err != nil {
			return err
		}
		candidates = p.content.Candidates()
		if libs := p.libs.last; libs != nil {
			about = append(slices.Clip(about), libs.warnings...)
			a.Files = append(a.Files, p.libs.watched()...)
		}
	}
	sheet := p.sheets[req.From]
	if sheet == nil || sheet.css != req.CSS {
		sheet = p.sheet(req)
	}
	delete(p.sheets, req.From)
	sheet.warnings = nil
	if a.CSS, err = sheet.engine.Build(candidates); err != nil {
		return err
	}
	a.Sources = append(a.Sources, sheet.sources...)
	for _, w := range about {
		if !p.said[w] {
			p.said[w] = true
			a.Warnings = append(a.Warnings, w)
		}
	}
	a.Warnings = append(a.Warnings, sheet.warnings...)
	if generates {
		p.sheets[req.From] = sheet
	}
	return nil
}

// project returns the config and content for a request.
func (s *stdio) project(req stdioRequest) (*stdioProject, error) {
	at, err := tailwind.AtConfig(req.CSS, req.From, jsmodule.FromDisk)
	if err != nil {
		return nil, err
	}
	key := projectKey{req.Dir, req.Config, at}
	p := s.projects[key]
	if p == nil {
		o := s.o
		o.Dir = req.Dir
		if req.Config != "" {
			o.ConfigPath, o.Config = req.Config, nil
		}
		if o.ConfigPath != "" && !filepath.IsAbs(o.ConfigPath) {
			o.ConfigPath = filepath.Join(o.Dir, o.ConfigPath)
		}
		p = &stdioProject{Builder: NewBuilder(o)}
		p.at, p.bundled = at, true
		s.projects[key] = p
	}
	return p, nil
}

func (p *stdioProject) sheet(req stdioRequest) *stdioSheet {
	s := &stdioSheet{css: req.CSS}
	s.engine = p.base.Sheet(req.CSS, tailwind.Options{
		PostCSS: true,
		From:    req.From,
		Bundled: true,
		Warn:    func(message string) { s.warnings = append(s.warnings, message) },
		Tree: func(root *tailwind.Node) {
			s.sources = nil
			root.Walk(func(n *tailwind.Node) bool {
				if n.Type != tailwind.RootNode {
					s.sources = append(s.sources, n.SourceOffset())
				}
				return true
			})
		},
	})
	return s
}

// watched returns the files of the config that a dev server has to watch.
func (p *stdioProject) watched() []string {
	var out []string
	for path, s := range p.config {
		if s.read && !strings.Contains(filepath.ToSlash(path), "/node_modules/") {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}
