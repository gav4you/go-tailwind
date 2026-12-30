package go4wind

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// PostCSSPlugin is the source of the PostCSS plugin that lets a Node build use
// go4wind in place of tailwindcss. It is a CommonJS module without
// dependencies, for a file such as go4wind.cjs.
var PostCSSPlugin string = postCSSPart + programPart

// VitePlugin is the source of the plugin that does the same for Vite, with
// Tailwind 4: it takes the place of @tailwindcss/vite. It is an ES module without
// dependencies, for a file such as go4wind.js, or go4wind.ts next to other TypeScript.
var VitePlugin string = vitePart + signalPart + programPart

// WebpackLoader is the source of the loader that does the same for webpack, Rspack
// and Turbopack, with Tailwind 4 and without PostCSS: it takes the place of
// @tailwindcss/webpack and @tailwindcss/turbopack. It is a CommonJS module without
// dependencies, for a file such as go4wind-loader.cjs.
var WebpackLoader string = webpackPart + programPart

// BunPlugin is the source of the plugin that does the same for Bun's bundler, with
// Tailwind 4: it takes the place of bun-plugin-tailwind. It works in esbuild too. It is an
// ES module without dependencies, for a file such as go4wind-tailwind.js, or
// go4wind-tailwind.ts next to other TypeScript. Bun's development server looks for
// tailwind in the name.
var BunPlugin string = bunPart + signalPart + programPart

var (
	//go:embed postcss.cjs
	postCSSPart string
	//go:embed vite.js
	vitePart string
	//go:embed webpack.cjs
	webpackPart string
	//go:embed bun.js
	bunPart string
	//go:embed signal.js
	signalPart string // what those for Vite and Bun share
	//go:embed program.js
	programPart string // what all of them start and talk to
)

// Stdio builds the stylesheets that a Node build asks for, until in ends. It is
// what [PostCSSPlugin], [VitePlugin], [WebpackLoader] and [BunPlugin] start and talk to,
// over standard input and output: requests and answers are lines of JSON. The requests
// say which stylesheet and config to use; the rest is as in o. The stylesheets are
// what tailwindcss 3 or the npm package for that tool makes in such a build, so
// o.Pipeline changes nothing.
//
// The command go4wind has it as -stdio. A program of your own can call it to give
// the Node build a config or plugins that are written in Go. While it makes a
// stylesheet, its working directory is that of the Node build, where the paths in a
// config can start.
//
// It builds several stylesheets for Tailwind 4 at the same time. So several
// goroutines call o.LoadModule, and the plugins that are written in Go. What
// o.LoadModule returns for a file is only used by one at a time.
func Stdio(o Options, in io.Reader, out io.Writer) error {
	o.Pipeline = ""
	if err := o.check(); err != nil {
		return err
	}
	s := newStdio(o, out)
	requests, ended := json.NewDecoder(in), make(chan error)
	// Each request is answered by the goroutine that has read it, and another one goes on
	// with the next. The other way round, a small stylesheet waits longer for a processor to
	// wake up than it takes to build.
	var next func()
	next = func() {
		for {
			var req stdioRequest
			if err := cmp.Or(requests.Decode(&req), s.writeError()); err != nil {
				ended <- err
				return
			}
			if !s.isFound(req) {
				answer := s.turnFor(req)
				go next()
				answer()
				return
			}
		}
	}
	go next()
	err := <-ended
	s.end()
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return cmp.Or(err, s.writeError())
}

// maxBuilds is how many stylesheets are built at the same time. Some of them only
// wait for Vite to find a file, so there can be more than processors.
const maxBuilds = 8

func newStdio(o Options, out io.Writer) *stdio {
	s := &stdio{
		o: o, out: out, turns: make(chan bool, maxBuilds),
		questions: map[int]chan stdioRequest{}, said: map[string]bool{},
		modules: sharedModules{loaded: loadedModules{}}, last: make(chan bool), projects: map[projectKey]*stdioProject{},
	}
	close(s.last)
	s.folder.left.L = &s.folder.mu
	s.folder.start, _ = os.Getwd()
	s.folder.now = s.folder.start
	return s
}

// turnFor returns a function that answers a request when there is a turn for it. Those
// that can be for Tailwind 3 stay in the order of their turns, because it matters which one
// is the first.
func (s *stdio) turnFor(req stdioRequest) (answer func()) {
	s.builds.Add(1)
	var before, answered chan bool
	if req.canBeForTailwind3() {
		before, answered = s.last, make(chan bool)
		s.last = answered
	}
	return func() {
		defer s.builds.Done()
		if before != nil {
			<-before
			defer close(answered)
		}
		s.turns <- true
		defer func() { <-s.turns }()
		s.write(s.answer(req))
	}
}

// end waits for the last answers.
func (s *stdio) end() {
	s.mu.Lock()
	for _, found := range s.questions {
		close(found)
	}
	s.questions = nil
	s.mu.Unlock()
	s.builds.Wait()
}

// write writes an answer or a question.
func (s *stdio) write(message any) error {
	var line bytes.Buffer
	enc := json.NewEncoder(&line)
	enc.SetEscapeHTML(false)
	err := enc.Encode(message)
	if err == nil {
		s.writing.Lock()
		_, err = s.out.Write(line.Bytes())
		s.writing.Unlock()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed = cmp.Or(s.failed, err)
	return err
}

// writeError returns the first error that there was. It doesn't wait for what is
// being written: the Node build may write all its requests before it reads an answer.
func (s *stdio) writeError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

// ask asks the Node build for a file, before the request with the same ID can be
// answered.
func (s *stdio) ask(q stdioQuestion) (path string, err error) {
	found, err := s.askFor(q)
	return filepath.FromSlash(found.Found), err
}

// askFor is ask with the whole answer, which can have a stylesheet in it.
func (s *stdio) askFor(q stdioQuestion) (answer stdioRequest, err error) {
	found := make(chan stdioRequest, 1)
	s.mu.Lock()
	isOver := s.questions == nil
	if !isOver {
		s.questions[q.ID] = found
	}
	s.mu.Unlock()
	if isOver {
		return answer, io.ErrUnexpectedEOF
	}
	if err := s.write(q); err != nil {
		return answer, err
	}
	switch req, ok := <-found; {
	case !ok:
		return answer, io.ErrUnexpectedEOF
	case req.Error != "":
		return answer, errors.New(req.Error)
	default:
		return req, nil
	}
}

// isFound reports whether this is no request but the answer to a question, and
// hands it on.
func (s *stdio) isFound(req stdioRequest) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.questions[req.ID]
	if ok {
		delete(s.questions, req.ID)
		found <- req
	}
	return ok
}

// Projects keep the plugins that an older go4wind wrote. So a field can be added to
// these, but none changed or taken away.
type stdioRequest struct {
	ID     int    `json:"id"`
	CSS    string `json:"css"`
	From   string `json:"from"`   // the file CSS is from
	Dir    string `json:"dir"`    // the folder of the project
	Config string `json:"config"` // "" for the one in Dir
	// Given takes the place of Config when the program has the config as an object.
	Given *givenConfig `json:"given,omitempty"`

	// Cwd is process.cwd() in the Node build. The program can run in another folder:
	// `go -C tools tool go4wind` starts it in tools.
	Cwd string `json:"cwd,omitempty"`

	// Tailwind4 says that the plugin can also build with Tailwind 4. If the
	// stylesheet is for that, the answer has only the version, and the plugin asks
	// again with the tree of the stylesheet in place of the CSS.
	Tailwind4 bool            `json:"tailwind4"`
	Tree      json.RawMessage `json:"tree,omitempty"` // a tailwind4.Tree
	// Nodes says that the plugin takes the Root of an answer in place of its CSS.
	Nodes bool `json:"nodes,omitempty"`
	// Nesting asks for what npm tailwindcss/nesting makes of CSS: "all" of it, or with another
	// plugin for the rules what comes "before" that and "after" it.
	Nesting string `json:"nesting,omitempty"`
	// PostCSS is the version of PostCSS that runs the plugin.
	PostCSS string `json:"postcss,omitempty"`
	// These are the options of npm @tailwindcss/postcss. RebaseURLs is its
	// transformAssetUrls.
	Optimize   bool `json:"optimize"`
	Minify     bool `json:"minify"`
	RebaseURLs bool `json:"rebaseUrls"`

	// Vite asks for what npm @tailwindcss/vite makes of CSS, with Tailwind 4, Webpack
	// for what @tailwindcss/webpack makes of it, and Bundler for bun-plugin-tailwind.
	Vite    *viteRequest    `json:"vite,omitempty"`
	Webpack *webpackRequest `json:"webpack,omitempty"`
	Bundler *bundlerRequest `json:"bundler,omitempty"`

	// Call names a function for a program that runs in Node, such as "build", and Args
	// has its options. See stdio_calls.go.
	Call string          `json:"call,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`

	// Found answers a stdioQuestion with the same ID: the path of the file, or ""
	// when there is none. Error is why it could not be looked for.
	Found string `json:"found,omitempty"`
	Error string `json:"error,omitempty"`
	// Sheet is the answer when that is a stylesheet, for a Call.
	Sheet *loadedSheet `json:"sheet,omitempty"`
	// Base is the folder of a plugin or config that is Found, and Module what it exports.
	Base   string `json:"base,omitempty"`
	Module any    `json:"module,omitempty"`
	// Message is the next one of a link, see stdio_links.go.
	Message *nodejs.Message `json:"message,omitempty"`
}

// canBeForTailwind3 reports whether the version is still to be found out.
func (req *stdioRequest) canBeForTailwind3() bool {
	return req.Tree == nil && req.Vite == nil && req.Webpack == nil && req.Bundler == nil && req.Call == "" && req.Nesting == ""
}

// viteRequest is what only Vite says about a stylesheet. From is the id that Vite
// has for it, which can end with a query.
type viteRequest struct {
	File        string `json:"file"`        // from which the paths in it start
	Environment string `json:"environment"` // "client", "ssr" or another one
	SourceMap   bool   `json:"sourceMap"`
}

// webpackRequest is the same for webpack. From is the name of the module, which can
// also end with a query.
type webpackRequest struct {
	File      string `json:"file"`
	SourceMap bool   `json:"sourceMap"`
}

// bundlerRequest is the same for Bun's bundler and esbuild. From is the path of the file.
type bundlerRequest struct {
	SourceMap bool `json:"sourceMap"`
	// Loaded are the files that the bundle has, for example those of packages. They have
	// classes too. Only Bun can tell.
	Loaded []string `json:"loaded,omitempty"`
}

// stdioQuestion asks a Node build for a file that a stylesheet names, because the
// build can have names of its own for folders.
type stdioQuestion struct {
	ID   int          `json:"id"`
	Find fileQuestion `json:"find"`
}

type fileQuestion struct {
	// Kind is "css" or "js" for a file. A Call also asks for a "stylesheet", for a
	// "plugin", a "config" and then the "module" of it, and for a "call" of a function.
	Kind string `json:"kind"`
	Name string `json:"name"`
	Base string `json:"base"` // the folder of the stylesheet
	// Link has the number of the link for a call, and Message what it is about.
	Link    int             `json:"link,omitempty"`
	Message *nodejs.Message `json:"message,omitempty"`
}

type stdioAnswer struct {
	ID  int    `json:"id"`
	CSS string `json:"css"`
	// Sources has the tailwind.Node.SourceOffset of each node in CSS.
	Sources []int `json:"sources"`
	// Root is a stylesheet for Tailwind 3, a postcssNode.
	Root     json.RawMessage `json:"root,omitempty"`
	Warnings []string        `json:"warnings"`
	// Files and Globs are what the stylesheet depends on besides its own text.
	Files []string    `json:"files"`
	Globs []stdioGlob `json:"globs"`
	// Missing has the folders and files that `source(…)` and `@source` name and that are not there
	// yet. After a mistake it also has the files that can end that when they come.
	Missing []string    `json:"missing,omitempty"`
	Error   *stdioError `json:"error,omitempty"`

	Version   int  `json:"version,omitempty"`   // 4, or not there
	Unchanged bool `json:"unchanged,omitempty"` // there is nothing to do in the stylesheet
	// Tree takes the place of CSS for Tailwind 4 with PostCSS, unless that is
	// optimized. Its files come after those of the request.
	Tree *tailwind4.Tree `json:"tree,omitempty"`
	Map  string          `json:"map,omitempty"` // the source map for Vite and webpack

	Result any `json:"result,omitempty"` // of a Call

	// Variables are the environment variables that a config or a plugin has asked for, in
	// this build or an earlier one.
	Variables []string `json:"variables,omitempty"`
}

type stdioGlob struct {
	Dir  string `json:"dir"`
	Glob string `json:"glob"`
}

type stdioError struct {
	Reason string `json:"reason"`
	Offset int    `json:"offset"`          // where in the request's CSS, or -1. See tailwind.BuildError.Place
	Place  []int  `json:"place,omitempty"` // where in the files of the trees, as in tailwind4.TreeNode
	// Or where for Vite and webpack. File is the From of the request, or the path of
	// a stylesheet that it imports.
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
}

type stdio struct {
	o      Options
	builds sync.WaitGroup
	turns  chan bool // one for each that is running

	folder workingFolder

	writing sync.Mutex // for out
	out     io.Writer

	mu        sync.Mutex                // for the next four
	failed    error                     // of writing
	questions map[int]chan stdioRequest // those that have no answer yet, or nil when there will be none
	sheets    []sheetBuilder            // for Tailwind 4, those that no build uses, the one that was used last at the end
	said      map[string]bool           // the warnings about libraries that an answer for Tailwind 4 had
	modules   sharedModules             // for Tailwind 4
	objects   nodeObjects               // for calls

	// For Tailwind 3, which builds one stylesheet after the other:
	last     chan bool // closed after the answer to the last request that can be for it
	projects map[projectKey]*stdioProject
}

// workingFolder is the working directory while there are builds. The program has only
// one, so builds that need another one have to wait.
type workingFolder struct {
	mu     sync.Mutex
	start  string // where the program was started
	now    string
	builds int       // that need it to stay
	left   sync.Cond // when there are none any more
}

// enter changes to the folder of a build, or to the one of the start for "". leave
// has to be called after the build.
func (f *workingFolder) enter(dir string) error {
	dir = cmp.Or(dir, f.start)
	f.mu.Lock()
	defer f.mu.Unlock()
	for f.now != dir && f.builds > 0 {
		f.left.Wait()
	}
	if f.now != dir {
		if err := os.Chdir(dir); err != nil {
			return err
		}
		f.now = dir
	}
	f.builds++
	return nil
}

func (f *workingFolder) leave() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.builds--
	if f.builds > 0 {
		return
	}
	if f.now != f.start { // Windows removes no folder that a program runs in
		os.Chdir(f.start)
		f.now = f.start
	}
	f.left.Broadcast()
}

// projectKey is what decides which config a stylesheet gets.
type projectKey struct{ dir, config, at string }

// stdioProject is a config with its content, which a Builder without a
// stylesheet of its own keeps up to date, and the stylesheets built with it.
type stdioProject struct {
	*Builder
	sheets map[string]*stdioSheet // those with a @tailwind rule, by file
	told   map[string]bool        // the warnings about the config that an answer had
	names  []string               // the candidates in the content
	edits  int                    // how often these were looked for again, as the content was another

	// A stylesheet without a @tailwind rule, such as that of a component, can
	// @apply the classes in the @layer rules of one that has it. For tailwindcss
	// that is the one that was new or changed last when the other one came first.
	layers map[string]*stdioSheet // those with a @tailwind rule, as they were without a mistake
	newest string                 // the file of the one that was new last
	mains  map[string]string      // the file of the one that a stylesheet has them from, by its own

	// For a config that the program has given:
	given []byte
	link  *nodeLink
}

type stdioSheet struct {
	css      string
	postcss  string // the version of PostCSS that the plugin runs in
	engine   *tailwind.Builder
	nodes    bool // whether the plugin takes root in place of the CSS
	warnings []string
	// Of its last build:
	built   string
	root    json.RawMessage
	sources []int
	edits   int // those of the project then
}

func (s *stdio) answer(req stdioRequest) stdioAnswer {
	var a stdioAnswer
	try := func() error {
		a = stdioAnswer{ID: req.ID, Sources: []int{}, Warnings: []string{}, Files: []string{}, Globs: []stdioGlob{}}
		return guard(func() error { return s.fill(req, &a) })
	}
	err := try()
	if nodejs.Again(err) {
		s.forget(req)
		err = try()
	}
	if req.Call == "" {
		a.Variables = jsmodule.Variables()
	}
	if err != nil {
		if a.Error == nil {
			a.Error = &stdioError{Reason: err.Error(), Offset: -1}
		}
		var place *tailwind.BuildError
		if errors.As(err, &place) {
			a.Error.Reason, a.Error.Offset = place.Place()
		}
		var needsEngine *tailwind.UnsupportedError
		if errors.As(err, &needsEngine) {
			a.Error.Reason += "\nThe command go4windjs has one, in Go too. The option `command` of this plugin runs it: https://github.com/gav4you/go4wind#in-a-node-build"
		}
	}
	return a
}

// forget makes the next request load configs and plugins again. Only those for Tailwind 3 may
// touch its projects, one after the other.
func (s *stdio) forget(req stdioRequest) {
	if req.canBeForTailwind3() {
		clear(s.projects)
		return
	}
	s.modules.Lock()
	clear(s.modules.loaded)
	s.modules.Unlock()
	s.mu.Lock()
	s.sheets = nil
	s.mu.Unlock()
}

func (s *stdio) fill(req stdioRequest, a *stdioAnswer) error {
	if err := s.folder.enter(req.Cwd); err != nil {
		return err
	}
	defer s.folder.leave()
	switch {
	case req.Call != "":
		return s.call(req, a)
	case req.Nesting != "":
		return nest(req, a)
	case req.Tree != nil:
		return s.buildTree(req, a)
	case req.Vite != nil, req.Webpack != nil, req.Bundler != nil:
		return s.buildText(req, a)
	case !req.Tailwind4:
		if at, ok := s.tailwind4At(req); ok {
			a.Error = &stdioError{Reason: needsNewPlugin, Offset: at}
			return nil
		}
	case s.isForTailwind4(req):
		a.Version, a.Unchanged = 4, !tailwind4.MayHaveTailwind(req.CSS)
		return nil
	}
	return s.build(req, a)
}

// isForTailwind4 is for the plugin for PostCSS. A config object is for Tailwind 3, but the plugin
// takes any option that it doesn't know for a part of one.
func (s *stdio) isForTailwind4(req stdioRequest) bool {
	if req.Given != nil {
		best, _ := filekind.FindSign(req.CSS)
		return best.Kind.Version() == 4
	}
	return s.optionsFor(req).versionOfSheet(req.CSS, req.From) == 4
}

const needsNewPlugin = "This is for Tailwind CSS 4, which this file with the PostCSS plugin is too old for. Write it again with `go4wind -postcss-plugin`: https://github.com/gav4you/go4wind#in-a-node-build\nIf the stylesheet is for Tailwind CSS 3, name its config with the option `config`."

// tailwind4At is for the plugin of version 1.0, which could not build with
// Tailwind 4. It reports whether a stylesheet is for that, and where it says so,
// or -1. With a named config it is always for Tailwind 3.
func (s *stdio) tailwind4At(req stdioRequest) (at int, ok bool) {
	o := s.optionsFor(req)
	if o.Version != 0 || o.isForTailwind3() {
		return -1, o.Version == 4
	}
	best, _ := filekind.FindSign(req.CSS)
	return best.At, best.Kind.Version() == 4
}

// optionsFor returns the options for the folder and the config of a request.
func (s *stdio) optionsFor(req stdioRequest) Options {
	o := s.o
	o.Dir = req.Dir
	if req.Config != "" {
		o.ConfigPath, o.Config = req.Config, nil
	}
	if o.ConfigPath != "" {
		o.ConfigPath = jsmodule.From(o.Dir, o.ConfigPath)
	}
	return o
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
		p.sheets, p.told = map[string]*stdioSheet{}, map[string]bool{}
		for _, sheet := range p.layers {
			sheet.engine = nil // which has the config of before
		}
	}
	about := p.cfg.Warnings

	// Only @tailwind rules need the classes in the content, and the build watches the
	// content of a stylesheet that has them.
	candidates := p.o.Candidates
	if candidates == nil && filekind.HasRules3(req.CSS) {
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
		if p.stale {
			p.names, p.stale = p.content.Candidates(), false
			p.edits++
		}
		candidates = p.names
		if libs := p.libs.last; libs != nil {
			about = append(slices.Clip(about), libs.warnings...)
			a.Files = append(a.Files, p.libs.watched()...)
		}
	}
	sheet, isMain := p.sheets[req.From], tailwindRules.MatchString(req.CSS)
	isSame := sheet != nil && sheet.css == req.CSS && sheet.nodes == req.Nodes && sheet.postcss == req.PostCSS
	switch {
	case !isMain:
		sheet = newSheet(p.layersFor(req.From), req.CSS, req.From, req.PostCSS, req.Nodes)
	case !isSame:
		sheet = newSheet(p.shared(), req.CSS, req.From, req.PostCSS, req.Nodes)
		p.newest = req.From
		if p.layers[req.From] == nil {
			p.layers[req.From] = sheet
		}
	}
	delete(p.sheets, req.From)
	if !isMain || !isSame || sheet.edits != p.edits {
		sheet.warnings = nil
		if sheet.built, err = sheet.engine.Build(candidates); err != nil {
			return err
		}
		sheet.edits = p.edits
	}
	if req.Nodes {
		a.Root = sheet.root
	} else {
		a.CSS, a.Sources = sheet.built, append(a.Sources, sheet.sources...)
	}
	warnings := slices.Clone(sheet.warnings)
	if i := slices.Index(warnings, tailwind.NoUtilities); i >= 0 { // Tailwind gives one of the two, once
		warnings = slices.Delete(warnings, i, i+1)
		if !slices.Contains(about, noContent) {
			about = append(slices.Clip(about), tailwind.NoUtilities)
		}
	}
	for _, w := range slices.Concat(about, p.said) {
		if !p.told[w] {
			p.told[w] = true
			a.Warnings = append(a.Warnings, w)
		}
	}
	a.Warnings = append(a.Warnings, warnings...)
	if isMain {
		p.sheets[req.From], p.layers[req.From] = sheet, sheet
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
	if req.Given != nil && at == "" {
		key.config = fmt.Sprintf("the one with the number %d", req.Given.Link)
	}
	p := s.projects[key]
	switch {
	case req.Given != nil && at == "":
		if p, err = s.give(req, key, p); err != nil {
			return nil, err
		}
	case p == nil:
		p = projectWith(s.optionsFor(req), at)
	}
	s.projects[key] = p
	return p, nil
}

// projectWith returns a project for a config. at is its file, if a stylesheet names it.
func projectWith(o Options, at string) *stdioProject {
	p := &stdioProject{Builder: NewBuilder(o), mains: map[string]string{}, layers: map[string]*stdioSheet{}}
	p.at, p.bundled = at, true
	return p
}

// tailwindRules matches the rules for which tailwindcss reads the @layer rules of a
// stylesheet. It turns these imports into @tailwind rules.
var tailwindRules = lazyregexp.New(`@tailwind|@import\s*["']tailwindcss/(base|components|utilities|screens|variants)["']`)

// layersFor returns what a stylesheet without a @tailwind rule is built with: the
// config, and the classes of another stylesheet.
func (p *stdioProject) layersFor(from string) *tailwind.Builder {
	main, ok := p.mains[from]
	if !ok {
		main = p.newest
	}
	sheet := p.layers[main]
	if sheet == nil {
		return p.shared()
	}
	p.mains[from] = main
	if sheet.engine == nil {
		sheet = newSheet(p.shared(), sheet.css, main, sheet.postcss, sheet.nodes)
		p.layers[main] = sheet
		sheet.engine.Build(nil) // its own answer has the mistakes
	}
	return sheet.engine
}

func newSheet(shared *tailwind.Builder, css, from, postcss string, nodes bool) *stdioSheet {
	s := &stdioSheet{css: css, postcss: postcss, nodes: nodes}
	s.engine = shared.Sheet(css, tailwind.Options{
		PostCSS:        true,
		PostCSSVersion: postcss,
		From:           from,
		Bundled:        true,
		Warn:           func(message string) { s.warnings = append(s.warnings, message) },
		Tree: func(root *tailwind.Node) {
			if nodes {
				s.root = asPostCSS(root)
				return
			}
			s.sources = nil
			root.Walk(func(n *tailwind.Node) bool {
				s.sources = append(s.sources, n.SourceOffset())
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
		if s.isForServer(path) {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}
