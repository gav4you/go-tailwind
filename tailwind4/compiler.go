// Package tailwind4 is a port of the compiler of Tailwind CSS 4.3.5: it makes
// the CSS for a stylesheet and the class names that a project uses.
//
//	c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
//	css, err := c.Build([]string{"flex", "md:hover:bg-red-500/50"})
//
// It gives the same CSS as the npm package, byte for byte. Package scanner finds
// the class names in files, and package go4wind builds a stylesheet for a project
// with both.
//
// Plugins and configs for `@plugin` and `@config` can be written in Go
// ([RegisterPlugin]), or in JavaScript that is plain enough to read without an
// engine ([LoadModule]).
//
// # Compatibility
//
// Releases of version 1 keep what plugins and configs need: [RegisterPlugin],
// [PluginNames], [LoadModule], [ModuleRequest], [ModuleKind] with its constants, and
// [Module]. The rest is for package go4wind and the module go4windjs, and any release
// can change it.
package tailwind4

import (
	"embed"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

// Port of index.ts. The at-rules that a stylesheet can use are in
// stylesheet.go.

// Version is the version of Tailwind CSS that this package is a port of.
const Version = "4.3.5"

// Options are the options of [Compile].
type Options struct {
	// Base is the folder of the stylesheet. The paths in it start from there.
	Base string

	// From is the file of the stylesheet, or a name for it. With it the messages
	// about mistakes say where they are, and SourceMap has something to say.
	From string

	// LoadStylesheet reads a stylesheet that another one imports, such as
	// "./button.css". base is the folder of the other one. LoadFile finds them as
	// the Tailwind CLI does. The stylesheets of Tailwind itself are built in: it is
	// not called for those. PackageStylesheet has some of other npm packages.
	LoadStylesheet func(id, base string) (Stylesheet, error)

	// LoadModule loads the plugin or config that a `@plugin` or `@config` names.
	// The function LoadModule finds them as the Tailwind CLI does, and reads those
	// that need no JavaScript engine. The one in package go4windjs has an engine.
	LoadModule func(ModuleRequest) (Module, error)

	// BeforeModules, if it is set, is called before the first plugin or config is loaded,
	// which can take seconds, with where to look for class names: what the Root and Sources
	// of the Compiler will be, but for what a config adds. A program can begin to read the
	// files then. It is not called for a stylesheet that has no use for class names.
	BeforeModules func(root *Root, sources []Source)

	// RebaseURLs makes the relative addresses in url(…) start from Base also in
	// the stylesheets that this one imports, for programs that look there for the
	// images and fonts. npm @tailwindcss/postcss and @tailwindcss/vite do so, but
	// not the Tailwind CLI.
	RebaseURLs bool

	// NoPropertyFallback leaves out the rules for browsers that do not know
	// `@property`. They are for all elements, which is an error in a CSS module.
	NoPropertyFallback bool

	// MaxCSS is about how many bytes of CSS the stylesheet and the class names can
	// make before Compile and Build stop with an error, besides 100 times their own
	// length. 0 means 100 MB. A few lines can make more than any computer can hold,
	// so a program that builds stylesheets from what others write needs less.
	MaxCSS int

	goesOn bool // see cssText
}

// loaders are what a stylesheet is read with.
type loaders struct {
	stylesheet    loadStylesheet
	module        func(ModuleRequest) (Module, error)
	beforeModules func(*Root, []Source)
	budget        *budget
	replaced      map[int]*tailwind.PluginDef // see usePort
	open          *[]*Place                   // see Compiler.OpenImports
	unclosed      *[]*Place                   // see Compiler.Unclosed
	on            *switches
	fixes
}

// Compiler makes the CSS for class names. It must not be used by more than one
// goroutine at a time.
type Compiler struct {
	input string  // the stylesheet as it was given to Compile
	file  *File   // which has it, or nil when it has no name
	files []*File // those of the tree that was given to CompileTree
	*stylesheet
	unclosed []*Place

	start      startOfBuilds
	known      int                          // how many class names it had seen after the first build
	candidates orderedMap[string, struct{}] // the class names so far
	changed    bool                         // there are class names from the stylesheet
	rules      int                          // how many rules the last build had for them
	inOrder    *node                        // the place for the utilities, unless it is in a rule. See isInAtRules
	built      bool
	tree       []*node // what the last build made, and its CSS
	css        string

	suggested []*suggestedClass // once somebody asked for them
}

// startOfBuilds is what a stylesheet has before the first build.
type startOfBuilds struct {
	variants int             // how many were read
	invalid  map[string]bool // the class names that make nothing
	budget   budget
	rules    []*node // in place of those for class names
}

// maxRemembered is how many class names a Compiler remembers besides twice those of the
// first build: while files are edited, there are others all the time.
const maxRemembered = 10_000

// Compile reads a stylesheet. If the mistake in it is a declaration, a comment, an `@apply` or a
// condition, it returns a Compiler along with the error, for programs that can say something about
// the rest of the stylesheet, as an editor does. What the stylesheet defines is the same without
// these.
func Compile(css string, options Options) (c *Compiler, err error) {
	c, err = options.read(css)
	if e, ok := err.(*Error); ok && e.inDeclaration {
		options.goesOn = true
		if c, _ = options.read(css); c != nil {
			c.mistakes.first = err
		}
	}
	return c, err
}

func (o Options) read(css string) (c *Compiler, err error) {
	defer catch(&err)
	var unclosed *Place
	c = o.compile(func(f fixes) (ast []*node) {
		ast, unclosed = Stylesheet{Content: css, Path: o.From, goesOn: o.goesOn}.parse(f, nil)
		return ast
	}, css)
	if c.input = css; o.From != "" {
		c.file = newFile(o.From, css)
	}
	if unclosed != nil {
		c.unclosed = append(c.unclosed, unclosed)
	}
	return c, c.mistakes.first
}

// CompileTree reads a stylesheet that PostCSS has parsed, as Compile does. It does not change the
// tree.
func CompileTree(t *Tree, options Options) (c *Compiler, err error) {
	defer catch(&err)
	var texts []string
	for _, file := range t.Files {
		texts = append(texts, file.Text)
	}
	c = options.compile(t.parse, texts...)
	c.files = t.Files
	return c, c.mistakes.first
}

// parseFunc reads a stylesheet. It returns new nodes each time.
type parseFunc func(fixes) []*node

// compile reads a stylesheet that was made from texts.
func (o Options) compile(parse parseFunc, texts ...string) *Compiler {
	// Whether to correct the mistakes of Tailwind has to be known before the first line is
	// read, but an `@import` says so. Where one of the texts has its name, that is likely
	var wrong *thrown
	if slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, corrections) }) {
		c, isImported, problem := o.tryToCompile(fixes{true}, parse, texts)
		if isImported {
			return c.or(problem)
		}
		wrong = problem
	}
	c, isImported, problem := o.tryToCompile(fixes{}, parse, texts)
	if isImported {
		c, _, problem = o.tryToCompile(fixes{true}, parse, texts)
	} else if problem != nil && wrong != nil {
		problem = wrong // it says more, for example about a comment that nothing ends
	}
	return c.or(problem)
}

// or returns the compiler, or throws what is wrong with its stylesheet.
func (c *Compiler) or(wrong *thrown) *Compiler {
	if wrong != nil {
		panic(*wrong)
	}
	return c
}

// importsFixes is thrown by a build without the corrections when the stylesheet wants them.
type importsFixes struct{}

// tryToCompile reads a stylesheet with or without the corrections of Tailwind's mistakes.
// It says whether the stylesheet imports them, and stops there if it doesn't have them.
func (o Options) tryToCompile(f fixes, parse parseFunc, texts []string) (c *Compiler, isImported bool, wrong *thrown) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case importsFixes:
			isImported = true
		case thrown:
			wrong = &r
		default:
			panic(r)
		}
	}()
	c = o.compileWithPorts(f, parse, texts, &isImported)
	return c, isImported, nil
}

// compileWithPorts reads a stylesheet. When a plugin has to be replaced by its port, it
// does so once more.
func (o Options) compileWithPorts(f fixes, parse parseFunc, texts []string, isImported *bool) *Compiler {
	replaced := map[int]*tailwind.PluginDef{}
	for {
		c, use := o.compileWith(f, replaced, parse, texts, isImported)
		if c != nil {
			return c
		}
		// The plugins after this one can have other numbers now
		maps.DeleteFunc(replaced, func(i int, _ *tailwind.PluginDef) bool { return i > use.index })
		replaced[use.index] = use.port
	}
}

func (o Options) compileWith(f fixes, replaced map[int]*tailwind.PluginDef, parse parseFunc, texts []string, isImported *bool) (c *Compiler, use usePort) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		var ok bool
		if use, ok = r.(usePort); !ok {
			panic(r)
		}
	}()
	budget := newBudget(o.MaxCSS)
	for _, text := range texts {
		budget.allow(text)
	}
	known, on := map[string]bool{}, &switches{}
	load := func(id, base string) (sheet Stylesheet, err error) {
		if css, name, ok := f.builtIn(id); ok {
			sheet = Stylesheet{Content: css, Base: "tailwindcss", Path: name, isBuiltIn: true}
		} else if on.turn(id) {
			// There is no such file
		} else if strings.TrimSuffix(id, ".css") == corrections {
			if *isImported = true; !f.corrected {
				panic(importsFixes{})
			}
		} else if o.LoadStylesheet == nil {
			throw("No `LoadStylesheet` option to import `%s` with", id)
		} else {
			if sheet, err = o.LoadStylesheet(id, base); err != nil && strings.HasPrefix(id, "go4wind/") {
				throw("There is no stylesheet `%s`. This version of go4wind has %s", id, ownStylesheets())
			}
			if o.RebaseURLs && !sheet.isBuiltIn {
				sheet.rebaseTo = o.Base
			}
		}
		if o.From == "" {
			sheet.Path = ""
		}
		sheet.goesOn = o.goesOn
		if !known[sheet.Content] {
			known[sheet.Content] = true
			budget.allow(sheet.Content)
		}
		return sheet, err
	}
	polyfills := atPropertyPolyfill | colorMixPolyfill
	if o.NoPropertyFallback {
		polyfills = colorMixPolyfill
	}
	var unclosed []*Place
	c = compile(parse(f), o.Base, loaders{load, o.LoadModule, o.BeforeModules, budget, replaced, nil, &unclosed, on, f}, polyfills)
	c.unclosed = unclosed
	if on.shadowRoot {
		c.polyfills |= forShadowRoot
	}
	return c, use
}

// IsEmpty reports whether there is nothing of Tailwind in the stylesheet, so that
// Build changes nothing.
func (c *Compiler) IsEmpty() bool { return c.features == 0 }

// IsPlain reports whether there is nothing of Tailwind in the stylesheet but
// imports and a theme. npm @tailwindcss/vite leaves such a one as it is.
func (c *Compiler) IsPlain() bool { return c.features&^(usesImport|usesTheme) == 0 }

// HasUtilities reports whether the stylesheet has a place for the rules of class
// names, a `@tailwind utilities`.
func (c *Compiler) HasUtilities() bool { return c.features&usesUtilities != 0 }

// HasClasses reports whether the last build has a rule for one of its class names.
func (c *Compiler) HasClasses() bool { return c.rules > 0 }

// Sources returns the places that the stylesheet names to find class names in.
func (c *Compiler) Sources() []Source { return slices.Clone(c.sources) }

// Warnings returns what Tailwind says about the configs and plugins.
func (c *Compiler) Warnings() []string { return slices.Clone(c.warnings) }

// Unclosed returns the place of each `(` that nothing closes, as in
// `@media (width >= 640px {`. That rule and what comes after it in the same file are not
// in the CSS, and Tailwind itself doesn't say so. It returns nothing when
// [Options.From] was not set.
func (c *Compiler) Unclosed() []*Place {
	if c.IsEmpty() {
		return nil
	}
	return slices.Clone(c.unclosed)
}

// LateImports returns the places of the `@import` rules in the last build that
// browsers pass over, because other rules come before them or around them. Each one
// after `@import "tailwindcss"` is such a rule, because Tailwind's own rules are in the
// place of that.
func (c *Compiler) LateImports() (places []*Place) {
	isLate := false
	var find func(nodes []*node)
	find = func(nodes []*node) {
		for _, n := range nodes {
			isAtRule := n.kind == atRuleNode
			switch {
			case isAtRule && n.name == "@import":
				if isLate {
					places = append(places, n.src)
				}
			case n.kind == commentNode, isAtRule && n.name == "@charset", isAtRule && n.name == "@layer" && len(n.nodes) == 0:
			default:
				isLate = true
				find(n.nodes)
			}
		}
	}
	find(c.tree)
	return places
}

// OpenImports returns the places of the `@import` and `@reference` rules without a
// semicolon at the end. Such a rule goes on with the one after it, as in
// `@import "tailwindcss" .a { color: red }`, so that browsers pass over both.
func (c *Compiler) OpenImports() []*Place { return slices.Clone(c.open) }

// Root returns the folder that the stylesheet names to find class names in, or
// nil when it names none.
func (c *Compiler) Root() *Root { return c.root.clone() }

func (r *Root) clone() *Root {
	if r == nil {
		return nil
	}
	root := *r
	return &root
}

// switches are what a stylesheet turns on with an `@import` of a file that there is not, with
// or without ".css". npm's Tailwind stops at such an import, so no stylesheet that it builds
// comes out in another way here. Tailwind's extension for editors goes on without the file.
// Another one is corrections, which has to be known before the first line is read.
type switches struct {
	shadowRoot bool // "go4wind/shadow-root": it goes into a shadow root, see forShadowRoot
	theme      bool // "go4wind/theme": a theme can do more, see readTheme
	typography bool // "go4wind/typography", which is a file, and has the classes of a plugin

	scopedBase bool           // "go4wind/preflight" in a `@scope`, see fixes.scopedImport
	bases      []*foundImport // of Tailwind's base styles for the whole page
}

// turn turns on what an import is for. It returns false if there is a file for it, or if it is
// for something else.
func (s *switches) turn(id string) bool {
	switch strings.TrimSuffix(id, ".css") {
	case "go4wind/shadow-root":
		s.shadowRoot = true
	case "go4wind/theme":
		s.theme = true
	case "go4wind/typography":
		s.typography = true
		return false
	case scopedBase:
		throw("`%s` has to be in a `@scope` that says for which part of the page it is, as in `@scope (.app) { @import \"go4wind/preflight.css\"; }`", id)
	default:
		return false
	}
	return true
}

//go:embed css
var packageCSS embed.FS

// builtIn returns a stylesheet of the npm package, and its name, such as
// "tailwindcss/theme.css".
func (f fixes) builtIn(id string) (css, name string, ok bool) {
	file, ok := strings.CutPrefix(strings.TrimSuffix(id, ".css"), "tailwindcss/")
	switch {
	case id == "tailwindcss":
		file = "index"
	case !ok || !slices.Contains([]string{"index", "theme", "preflight", "utilities"}, file):
		return "", "", false
	}
	text, err := packageCSS.ReadFile("css/" + file + ".css")
	return f.baseStyles(string(text)), "tailwindcss/" + file + ".css", err == nil
}

// otherPackages are the stylesheets of other npm packages that are built in, and those
// that go4wind has itself, by their names in an `@import`. The files are in css/.
var otherPackages = map[string]string{
	"go4wind/extra":          "go4wind/extra.css",
	"go4wind/extra.css":      "go4wind/extra.css",
	"go4wind/typography":     "go4wind/typography.css",
	"go4wind/typography.css": "go4wind/typography.css",
	"shadcn/tailwind.css":    "shadcn/tailwind.css",
	"tw-animate-css":         "tw-animate-css/tw-animate.css",
	"tw-animate-css/prefix":  "tw-animate-css/tw-animate-prefix.css",
}

// ownStylesheets lists what can be imported from go4wind itself.
func ownStylesheets() string {
	names := []string{"`" + corrections + ".css`", "`" + scopedBase + ".css`", "`go4wind/shadow-root.css`", "`go4wind/theme.css`"}
	for name := range otherPackages {
		if strings.HasPrefix(name, "go4wind/") && strings.HasSuffix(name, ".css") {
			names = append(names, "`"+name+"`")
		}
	}
	slices.Sort(names)
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// PackageNames returns the npm packages with a stylesheet that is built in, besides
// tailwindcss.
func PackageNames() []string {
	var names []string
	for _, file := range otherPackages {
		if name, _, _ := strings.Cut(file, "/"); name != "go4wind" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// PackageStylesheet returns the stylesheet that is built in for an `@import` of an npm
// package other than tailwindcss, or of "go4wind/extra.css", which has more classes than
// Tailwind, or "go4wind/typography.css", which has styles for long texts. LoadFile has it for
// projects without the package. ok is false for all others.
func PackageStylesheet(id string) (sheet Stylesheet, ok bool) {
	file, ok := otherPackages[id]
	if !ok {
		return sheet, false
	}
	text, err := packageCSS.ReadFile("css/" + file)
	return Stylesheet{Content: string(text), Base: path.Dir(file), Path: file, isBuiltIn: true}, err == nil
}

func compile(ast []*node, base string, load loaders, polyfills polyfills) *Compiler {
	c := &Compiler{stylesheet: readStylesheet(ast, base, load, polyfills)}
	if isInAtRules(c.ast, c.utilities) {
		c.inOrder = c.utilities
	}
	c.start = startOfBuilds{variants: len(c.ds.parsedVariants.entries), invalid: maps.Clone(c.ds.invalid), budget: *c.ds.budget}
	if c.utilities != nil {
		c.start.rules = c.utilities.nodes
	}
	c.addInline()
	return c
}

// addInline adds the class names from the stylesheet.
func (c *Compiler) addInline() {
	for _, class := range c.inline {
		if !c.ds.invalid[class] {
			c.candidates.set(class, struct{}{})
			c.changed = true
		}
	}
}

// Build returns the CSS for all class names that it was given so far. Names
// that are not Tailwind's are ignored.
//
// A name that starts with `--` is a variable of the theme that is used outside
// the stylesheet, so that it must be in the CSS.
func (c *Compiler) Build(classes []string) (css string, err error) {
	defer catch(&err)

	// There is nothing of Tailwind in the stylesheet
	if c.features == 0 {
		return c.input, nil
	}

	if c.utilities != nil {
		c.update(classes)
	}
	if !c.built {
		most := 2 * c.ds.budget.max // there is as much already, and these steps change all of it
		c.tree = c.ds.optimizeAST(c.ast, c.inOrder, c.polyfills, &budget{max: most})
		p := printer{most: most}
		p.print(c.tree)
		c.css = p.String()
		c.built = true
	}
	return c.css, nil
}

// BuildOnly is like Build, but for these class names only: it forgets the ones that it was
// given before. It returns what a new Compiler for the same stylesheet would, in less time.
// Warnings still has those of earlier builds.
func (c *Compiler) BuildOnly(classes []string) (css string, err error) {
	if c.utilities != nil {
		if c.known == 0 {
			c.known = len(c.ds.parsed)
		}
		if len(c.ds.parsed) > 2*c.known+maxRemembered || c.ds.budget.made > c.ds.budget.max/2 {
			c.ds.dropClasses()
			*c.ds.budget, c.known = c.start.budget, 0
		}
		c.ds.forget(c.start.variants, maps.Clone(c.start.invalid))
		c.candidates.clear()
		c.utilities.nodes, c.rules, c.changed, c.built = c.start.rules, 0, false, false
		c.components.set(nil, nil)
		c.addInline()
	}
	return c.Build(classes)
}

// update makes the rules for new class names, if there are any.
func (c *Compiler) update(classes []string) {
	changed, usesVariables := c.changed, false
	c.changed = false
	for _, class := range classes {
		if c.ds.invalid[class] {
			continue
		}
		if variable, ok := c.ds.usedVariable(class); ok {
			usesVariables = c.ds.theme.markUsed(variable) || usesVariables
		} else if !c.candidates.has(class) {
			c.candidates.set(class, struct{}{})
			changed = true
		}
	}
	if !changed && !usesVariables {
		return
	}

	rules := c.ds.compileCandidates(c.candidates.keys(), true, func(class string) { c.ds.invalid[class] = true })
	// Rules are only ever added, so with the same number of them they are the same. But what
	// is in `@tailwind utilities { … }` goes with the first class name, also when it has none
	hasBody := c.inOrder != nil && c.rules == 0 && len(c.utilities.nodes) > 0
	if !usesVariables && !hasBody && len(rules) == c.rules {
		return
	}
	c.rules = len(rules)
	var components []*node
	c.utilities.nodes = make([]*node, 0, len(rules))
	for _, r := range rules {
		// Of declarations with `!important` those in the first layer win, so these stay
		if r.isComponent && !r.isImportant {
			components = append(components, r.node)
		} else {
			c.utilities.nodes = append(c.utilities.nodes, r.node)
		}
	}
	c.components.set(components, c.utilities.src)
	c.built = false
}
