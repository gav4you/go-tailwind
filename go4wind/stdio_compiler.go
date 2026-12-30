package go4wind

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// The calls for programs that use the parts of Tailwind 4 one by one, as those of npm
// tailwindcss, @tailwindcss/node and @tailwindcss/oxide.

// nodeCompiler is a stylesheet that was compiled for a program. One call at a time uses it.
type nodeCompiler struct {
	sync.Mutex
	*tailwind4.Compiler
	// canonicalizers have found out much with the first class name, which they keep.
	canonicalizers map[tailwind4.CanonicalizeOptions]*tailwind4.Canonicalizer
	link           *nodeLink // to the plugins that the program has, or nil

	// To make it again when a plugin turns out to need Node
	request stdioRequest
	answers map[fileQuestion]stdioRequest // the program has said this then
	classes map[string]bool               // that it was given
}

// build adds class names and returns the CSS of all of them.
func (c *nodeCompiler) build(classes []string) (string, error) {
	css, err := c.Build(classes)
	if err == nil && nodejs.MayMove() {
		if c.classes == nil {
			c.classes = map[string]bool{}
		}
		for _, class := range classes {
			c.classes[class] = true
		}
	}
	return css, err
}

// again makes the compiler once more, with what loads in Node now.
func (c *nodeCompiler) again(s *stdio) error {
	made, err := s.compile(c.request, func(q fileQuestion) (stdioRequest, error) {
		answer, ok := c.answers[q]
		if !ok {
			return answer, fmt.Errorf("go4wind: the program can't be asked for %s any more", q.Name)
		}
		return answer, nil
	})
	if err != nil {
		return err
	}
	next, err := madeBefore[*nodeCompiler](s, made.ID)
	if err != nil {
		return err
	}
	s.objects.mu.Lock()
	delete(s.objects.made, made.ID)
	s.objects.mu.Unlock()
	c.Compiler, c.link, c.canonicalizers = next.Compiler, next.link, nil
	_, err = c.Build(slices.Sorted(maps.Keys(c.classes)))
	return err
}

// nodeScanner finds class names for a program.
type nodeScanner struct {
	sync.Mutex
	sources []tailwind4.Source
	seen    map[string]bool // the names that a call has returned
	files   []string        // those that the last scan has read
}

// keep gives something a number, by which later calls name it.
func (s *stdio) keep(made any) int {
	s.objects.mu.Lock()
	defer s.objects.mu.Unlock()
	if s.objects.made == nil {
		s.objects.made = map[int]any{}
	}
	s.objects.last++
	s.objects.made[s.objects.last] = made
	return s.objects.last
}

func (s *stdio) callRelease(req stdioRequest) (any, error) {
	var args struct{ ID int }
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	s.objects.mu.Lock()
	defer s.objects.mu.Unlock()
	delete(s.objects.made, args.ID)
	return nil, nil
}

// madeBefore returns what has the number id. It is gone if the program was started again.
func madeBefore[T any](s *stdio, id int) (made T, err error) {
	s.objects.mu.Lock()
	defer s.objects.mu.Unlock()
	made, ok := s.objects.made[id].(T)
	if !ok {
		return made, errors.New("go4wind: the program has ended since this was made")
	}
	return made, nil
}

// compilerCall makes a call of a function for a compiler. Its arguments have the number of
// that as id.
func compilerCall[T any](f func(c *nodeCompiler, args T) (any, error)) func(*stdio, stdioRequest) (any, error) {
	return func(s *stdio, req stdioRequest) (any, error) {
		c, args, err := argumentsFor[*nodeCompiler, T](s, req)
		if err != nil {
			return nil, err
		}
		c.Lock()
		defer c.Unlock()
		if c.link != nil {
			c.link.Lock()
			defer c.link.Unlock()
			c.link.request = req.ID
		}
		var result any
		try := func() (err error) {
			result, err = f(c, args)
			return err
		}
		if err = guard(try); nodejs.Again(err) {
			if err = c.again(s); err == nil {
				err = guard(try)
			}
		}
		return result, err
	}
}

func scannerCall[T any](f func(c *nodeScanner, args T) (any, error)) func(*stdio, stdioRequest) (any, error) {
	return func(s *stdio, req stdioRequest) (any, error) {
		c, args, err := argumentsFor[*nodeScanner, T](s, req)
		if err != nil {
			return nil, err
		}
		c.Lock()
		defer c.Unlock()
		return f(c, args)
	}
}

func argumentsFor[M, T any](s *stdio, req stdioRequest) (made M, args T, err error) {
	var of struct{ ID int }
	if err = errors.Join(json.Unmarshal(req.Args, &of), json.Unmarshal(req.Args, &args)); err == nil {
		made, err = madeBefore[M](s, of.ID)
	}
	return made, args, err
}

// nodeCompile has the options of the function compile, those of the npm packages.
type nodeCompile struct {
	CSS string `json:"css"`
	// Nodes is the stylesheet as objects, in place of CSS.
	Nodes json.RawMessage `json:"nodes"`
	Base  string          `json:"base"`
	From  string          `json:"from"`
	// Polyfills has the bits of `Polyfills`, and all without it.
	Polyfills *int `json:"polyfills"`
	// LoadsStylesheets and LoadsModules say that the program has functions which load what
	// the stylesheet names. Otherwise go4wind looks for the files.
	LoadsStylesheets bool `json:"loadsStylesheets"`
	LoadsModules     bool `json:"loadsModules"`
	// FindsFiles says that it has functions which only find them, for names of its own.
	FindsFiles bool `json:"findsFiles"`
	RebaseURLs bool `json:"rebaseUrls"`
	// Link has a number for the link to the functions of plugins that LoadsModules gives.
	Link int `json:"link"`
}

type nodeCompiled struct {
	ID       int          `json:"id"`
	Link     int          `json:"link"` // the number of the nodeLink here
	Features int          `json:"features"`
	Sources  []nodeSource `json:"sources"`
	Root     any          `json:"root"` // a nodeSource, "none" or nil
	Files    []string     `json:"files"`
	Warnings []string     `json:"warnings"`
}

type nodeSource struct {
	Base    string `json:"base"`
	Pattern string `json:"pattern"`
	Negated bool   `json:"negated"`
}

// loadedSheet is a stylesheet that a program has found.
type loadedSheet struct {
	Path    string `json:"path"`
	Base    string `json:"base"`
	Content string `json:"content"`
}

func (s *stdio) callCompile(req stdioRequest) (any, error) {
	answers := map[fileQuestion]stdioRequest{}
	made, err := s.compile(req, func(q fileQuestion) (stdioRequest, error) {
		answer, err := s.askFor(stdioQuestion{req.ID, q})
		if err == nil {
			answers[q] = answer
		}
		return answer, err
	})
	if err != nil {
		return nil, err
	}
	c, err := madeBefore[*nodeCompiler](s, made.ID)
	if err != nil {
		return nil, err
	}
	c.answers = answers
	return made, nil
}

// compile asks the program with ask for what it has to load.
func (s *stdio) compile(req stdioRequest, ask func(fileQuestion) (stdioRequest, error)) (answer nodeCompiled, err error) {
	var args nodeCompile
	if err := req.arguments(&args); err != nil {
		return answer, err
	}
	files := []string{}
	var link *nodeLink
	find := func(kind, id, base string) (string, error) {
		if !args.FindsFiles {
			return id, nil
		}
		found, err := ask(fileQuestion{Kind: kind, Name: id, Base: base})
		return cmp.Or(filepath.FromSlash(found.Found), id), err
	}
	o := tailwind4.Options{Base: args.Base, From: args.From, RebaseURLs: args.RebaseURLs, LoadsBuiltIn: args.LoadsStylesheets}
	if args.Polyfills != nil {
		const atProperty, colorMix = 1, 2
		o.NoPropertyFallback, o.NoColorMixFallback = *args.Polyfills&atProperty == 0, *args.Polyfills&colorMix == 0
	}
	o.LoadStylesheet = func(id, base string) (tailwind4.Stylesheet, error) {
		if !args.LoadsStylesheets {
			id, err := find("css", id, base)
			if err != nil {
				return tailwind4.Stylesheet{}, err
			}
			sheet, err := tailwind4.LoadFile(id, base)
			if err == nil && sheet.Path != "" && !sheet.IsBuiltIn() {
				files = append(files, sheet.Path)
			}
			return sheet, err
		}
		found, err := ask(fileQuestion{Kind: "stylesheet", Name: id, Base: base})
		if err != nil || found.Sheet == nil {
			return tailwind4.Stylesheet{}, errOr(err, "The program returned no stylesheet for `%s`", id)
		}
		return tailwind4.Stylesheet{Path: found.Sheet.Path, Base: found.Sheet.Base, Content: found.Sheet.Content}, nil
	}
	o.LoadModule = func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		// Those that go4wind has in Go need no file
		isOurs := r.Kind == tailwind4.PluginModule && slices.Contains(tailwind4.PluginNames(), r.ID)
		if !isOurs && !args.LoadsModules {
			var err error
			if r.ID, err = find("js", r.ID, r.Base); err != nil {
				return tailwind4.Module{}, err
			}
		}
		r.ReadFile = func(name string) ([]byte, error) {
			text, err := jsmodule.FromDisk(name)
			if err == nil {
				files = append(files, name)
			}
			return text, err
		}
		if !isOurs && args.LoadsModules {
			return s.loadGiven(r, ask, func() *nodeLink {
				if link == nil {
					link = s.newLink(args.Link, req.ID, true)
				}
				return link
			})
		}
		if s.o.LoadModule != nil {
			return s.o.LoadModule(r)
		}
		return tailwind4.LoadModule(r)
	}
	var c *tailwind4.Compiler
	if args.Nodes != nil {
		c, err = tailwind4.CompileNodes(args.Nodes, o)
	} else {
		c, err = tailwind4.Compile(args.CSS, o)
	}
	if err != nil {
		return answer, err
	}
	answer = nodeCompiled{Features: c.Features(), Sources: []nodeSource{}, Files: sorted(files), Warnings: append([]string{}, c.Warnings()...)}
	for _, source := range c.Sources() {
		answer.Sources = append(answer.Sources, nodeSource(source))
	}
	if root := c.Root(); root != nil {
		answer.Root = "none"
		if !root.None {
			answer.Root = map[string]string{"base": root.Base, "pattern": root.Pattern}
		}
	}
	answer.ID = s.keep(&nodeCompiler{Compiler: c, link: link, request: req})
	if link != nil {
		answer.Link = s.keep(link)
	}
	return answer, nil
}

// errOr returns err, or a new error if that is nil.
func errOr(err error, format string, args ...any) error {
	if err != nil {
		return err
	}
	return fmt.Errorf(format, args...)
}

type classesArgument struct {
	Classes []string `json:"classes"`
}

type noArguments struct{}

func callCSS(c *nodeCompiler, args classesArgument) (any, error) { return c.build(args.Classes) }

func callNodes(c *nodeCompiler, args classesArgument) (any, error) {
	if _, err := c.build(args.Classes); err != nil {
		return nil, err
	}
	return c.Nodes(), nil
}

// nodeMap is a source map before its mappings are written as text. Each place has the
// numbers of [tailwind4.MappedPlace].
type nodeMap struct {
	Files  []nodeMapFile `json:"files"`
	Places [][5]int      `json:"places"`
}

type nodeMapFile struct {
	URL     string `json:"url"`
	Content string `json:"content"`
}

func callSourceMap(c *nodeCompiler, _ noArguments) (any, error) {
	m := c.SourceMap()
	made := nodeMap{Files: []nodeMapFile{}, Places: [][5]int{}}
	for _, f := range m.Files {
		made.Files = append(made.Files, nodeMapFile{f.Path, f.Text})
	}
	for _, p := range m.Places() {
		made.Places = append(made.Places, [5]int{p.Line, p.Column, p.File, p.FromLine, p.FromColumn})
	}
	return made, nil
}

// callWriteSourceMap returns a nodeMap as the text of a ".map" file.
func (s *stdio) callWriteSourceMap(req stdioRequest) (any, error) {
	var args nodeMap
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	var files []tailwind4.File
	for _, f := range args.Files {
		files = append(files, tailwind4.File{Path: f.URL, Text: f.Content})
	}
	var places []tailwind4.MappedPlace
	for _, p := range args.Places {
		places = append(places, tailwind4.MappedPlace{Line: p[0], Column: p[1], File: p[2], FromLine: p[3], FromColumn: p[4]})
	}
	slices.SortStableFunc(places, func(a, b tailwind4.MappedPlace) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return tailwind4.NewSourceMap(files, places).String(), nil
}

func callClassOrder(c *nodeCompiler, args classesArgument) (any, error) {
	return c.ClassOrder(args.Classes)
}

func callClassCSS(c *nodeCompiler, args classesArgument) (any, error) {
	return c.ClassCSS(args.Classes)
}

func callClassTree(c *nodeCompiler, args classesArgument) (any, error) {
	return c.ClassTree(args.Classes)
}

func callClassList(c *nodeCompiler, _ noArguments) (any, error) {
	type modifiers struct {
		Modifiers []string `json:"modifiers"`
	}
	list := [][2]any{}
	for _, class := range c.ClassEntries() {
		list = append(list, [2]any{class.Name, modifiers{append([]string{}, class.Modifiers...)}})
	}
	return list, nil
}

func callCanonicalize(c *nodeCompiler, args struct {
	classesArgument
	Rem               float64 `json:"rem"`
	Collapse          bool    `json:"collapse"`
	LogicalToPhysical bool    `json:"logicalToPhysical"`
	Each              bool    `json:"each"` // each class alone, with a list for each
}) (any, error) {
	options := tailwind4.CanonicalizeOptions{Rem: args.Rem, Collapse: args.Collapse, LogicalToPhysical: args.LogicalToPhysical}
	z := c.canonicalizers[options]
	if z == nil {
		z = c.Canonicalizer(options)
		if c.canonicalizers == nil {
			c.canonicalizers = map[tailwind4.CanonicalizeOptions]*tailwind4.Canonicalizer{}
		}
		c.canonicalizers[options] = z
	}
	if args.Each {
		found := make([][]string, len(args.Classes))
		for i := range args.Classes {
			found[i] = z.Classes(args.Classes[i : i+1])
		}
		return found, nil
	}
	return z.Classes(args.Classes), nil
}

func callThemeValue(c *nodeCompiler, args struct {
	Path   string
	Inline bool
}) (any, error) {
	value, ok, err := c.ThemeValue(args.Path, args.Inline)
	if !ok {
		return nil, err
	}
	return value, err
}

func callTheme(c *nodeCompiler, _ noArguments) (any, error) {
	return map[string]any{"prefix": c.Prefix(), "entries": c.Theme(), "keyframes": c.Keyframes()}, nil
}

type namespacesArgument struct{ Namespaces []string }

func callThemeNames(c *nodeCompiler, args namespacesArgument) (any, error) {
	return c.ThemeNames(args.Namespaces), nil
}

func callThemeNamespace(c *nodeCompiler, args struct{ Namespace string }) (any, error) {
	return c.ThemeNamespace(args.Namespace), nil
}

func callResolveTheme(c *nodeCompiler, args struct {
	Name               *string
	Namespaces, Nested []string
	Inline             bool
}) (any, error) {
	return c.ResolveTheme(args.Name, args.Namespaces, args.Inline, args.Nested), nil
}

func callVariants(c *nodeCompiler, _ noArguments) (any, error) { return c.VariantEntries(), nil }

func callVariantSelectors(c *nodeCompiler, args struct{ Name, Value, Modifier string }) (any, error) {
	selectors, err := c.VariantSelectors(args.Name, args.Value, args.Modifier)
	return append([]string{}, selectors...), err
}

func callVariantOrder(c *nodeCompiler, _ noArguments) (any, error) { return c.VariantOrder() }

func callParseClass(c *nodeCompiler, args struct{ Class string }) (any, error) {
	candidates, err := c.ParseClass(args.Class)
	return append([]map[string]any{}, candidates...), err
}

func callParseVariant(c *nodeCompiler, args struct{ Variant string }) (any, error) {
	return c.ParseVariant(args.Variant)
}

func callPrintClass(c *nodeCompiler, args struct{ Candidate json.RawMessage }) (any, error) {
	return c.PrintClass(args.Candidate)
}

func callPrintVariant(c *nodeCompiler, args struct{ Variant json.RawMessage }) (any, error) {
	return c.PrintVariant(args.Variant)
}

func callCompileCandidate(c *nodeCompiler, args struct {
	Candidate        json.RawMessage
	RespectImportant bool
}) (any, error) {
	rules, err := c.CompileCandidate(args.Candidate, args.RespectImportant)
	return append([]tailwind4.CompiledRule{}, rules...), err
}

func (s *stdio) callRebaseURLs(req stdioRequest) (any, error) {
	var args struct{ Value, From, To string }
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	return tailwind4.RebaseURLs(args.Value, args.From, args.To), nil
}

// callOptimize is the function optimize of npm @tailwindcss/node.
func (s *stdio) callOptimize(req stdioRequest) (any, error) {
	var args struct {
		CSS      string   `json:"css"`
		Minify   bool     `json:"minify"`
		Browsers []string `json:"browsers"`
	}
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	older, err := lightningcss.ParseBrowsers(args.Browsers)
	if err != nil {
		return nil, err
	}
	return lightningcss.Optimize(args.CSS, args.Minify, older)
}

func (s *stdio) callScanner(req stdioRequest) (any, error) {
	var args struct {
		Sources []nodeSource `json:"sources"`
	}
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	made := &nodeScanner{seen: map[string]bool{}}
	for _, source := range args.Sources {
		made.sources = append(made.sources, tailwind4.Source(source))
	}
	if _, err := scanner.Find(made.sources, jsmodule.FromDisk); err != nil {
		return nil, err
	}
	return s.keep(made), nil
}

// callScan returns the class names in the files, and in all texts of before.
func callScan(c *nodeScanner, _ noArguments) (any, error) {
	files, err := scanner.New(c.sources)
	if err != nil {
		return nil, err
	}
	for _, name := range files.Scan() {
		c.seen[name] = true
	}
	c.files = files.Files()
	all := make([]string, 0, len(c.seen))
	for name := range c.seen {
		all = append(all, name)
	}
	slices.Sort(all)
	return all, nil
}

// nodeText is a file or a text to look for class names in.
type nodeText struct {
	File      *string `json:"file"`
	Content   *string `json:"content"`
	Extension string  `json:"extension"`
}

// callScanTexts returns the class names that no call has returned before. Of files, only
// those count that the sources name.
func callScanTexts(c *nodeScanner, args struct{ Input []nodeText }) (any, error) {
	var allowed map[string]bool
	names := []string{}
	for _, in := range args.Input {
		var text []byte
		switch {
		case in.Content != nil:
			text = []byte(*in.Content)
		case in.File != nil:
			if allowed == nil {
				found, err := scanner.Find(c.sources, jsmodule.FromDisk)
				if err != nil {
					return nil, err
				}
				allowed = map[string]bool{}
				for _, file := range found.Files {
					allowed[found.RealPath(file)] = true
				}
			}
			file := realPath(*in.File)
			if !allowed[file] {
				continue
			}
			text, _ = jsmodule.FromDisk(file)
		}
		for _, name := range scanner.Extract(text, in.Extension) {
			if !c.seen[name] {
				c.seen[name] = true
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names, nil
}

// callScanned returns what a scanner knows of its files.
func callScanned(c *nodeScanner, _ noArguments) (any, error) {
	found, err := scanner.Find(c.sources, jsmodule.FromDisk)
	if err != nil {
		return nil, err
	}
	globs := []nodeGlob{}
	for _, g := range found.Globs() {
		globs = append(globs, nodeGlob{g.Folder, g.Pattern})
	}
	sources := []nodeGlob{}
	for _, g := range scanner.Normalized(c.sources, jsmodule.FromDisk) {
		sources = append(sources, nodeGlob{g.Folder, g.Pattern})
	}
	return map[string]any{"files": append([]string{}, found.Files...), "scannedFiles": append([]string{}, c.files...), "globs": globs, "normalizedSources": sources}, nil
}

type nodeGlob struct {
	Base    string `json:"base"`
	Pattern string `json:"pattern"`
}

func (s *stdio) callPositions(req stdioRequest) (any, error) {
	var args nodeText
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	var text string
	switch {
	case args.Content != nil:
		text = *args.Content
	case args.File != nil:
		read, err := jsmodule.FromDisk(*args.File)
		if err != nil {
			return nil, err
		}
		text = strings.ToValidUTF8(string(read), "\ufffd")
	}
	return scanner.Positions(text), nil
}
