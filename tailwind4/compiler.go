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

	// LoadsBuiltIn makes LoadStylesheet read the stylesheets of Tailwind itself too.
	LoadsBuiltIn bool

	// LoadModule loads the plugin or config that a `@plugin` or `@config` names.
	// The function LoadModule finds them as the Tailwind CLI does, and reads those
	// that need no JavaScript engine. The one in package go4windjs has an engine.
	LoadModule func(ModuleRequest) (Module, error)

	// RebaseURLs makes the relative addresses in url(…) start from Base also in
	// the stylesheets that this one imports, for programs that look there for the
	// images and fonts. npm @tailwindcss/postcss and @tailwindcss/vite do so, but
	// not the Tailwind CLI.
	RebaseURLs bool

	// NoPropertyFallback leaves out the rules for browsers that do not know
	// `@property`. They are for all elements, which is an error in a CSS module.
	NoPropertyFallback bool

	// NoColorMixFallback leaves out the colors for browsers that do not know `color-mix()`.
	NoColorMixFallback bool

	// MaxCSS is about how many bytes of CSS the stylesheet and the class names can
	// make before Compile and Build stop with an error, besides 100 times their own
	// length. 0 means 100 MB. A few lines can make more than any computer can hold,
	// so a program that builds stylesheets from what others write needs less.
	MaxCSS int
}

// loaders are what a stylesheet is read with.
type loaders struct {
	stylesheet loadStylesheet
	module     func(ModuleRequest) (Module, error)
	budget     *budget
	replaced   map[int]*tailwind.PluginDef // see usePort
	open       *[]*Place                   // see Compiler.OpenImports
	unclosed   *[]*Place                   // see Compiler.Unclosed
}

// Compiler makes the CSS for class names. It must not be used by more than one
// goroutine at a time.
type Compiler struct {
	input string  // the stylesheet as it was given to Compile
	file  *File   // which has it, or nil when it has no name
	files []*File // those of the tree that was given to CompileTree
	*stylesheet
	unclosed []*Place

	candidates orderedMap[string, struct{}] // the class names so far
	changed    bool                         // there are class names from the stylesheet
	rules      int                          // how many rules the last build had for them
	built      bool
	tree       []*node // what the last build made, and its CSS
	css        string
	start      *start // nil before the first build
}

// Compile reads a stylesheet.
func Compile(css string, options Options) (c *Compiler, err error) {
	defer catch(&err)
	var unclosed *Place
	c = options.compile(func() (ast []*node) {
		ast, unclosed = Stylesheet{Content: css, Path: options.From}.parse(nil)
		return ast
	}, css)
	if c.input = css; options.From != "" {
		c.file = newFile(options.From, css)
	}
	if unclosed != nil {
		c.unclosed = append(c.unclosed, unclosed)
	}
	return c, nil
}

// CompileTree reads a stylesheet that PostCSS has parsed. It does not change the
// tree.
func CompileTree(t *Tree, options Options) (c *Compiler, err error) {
	defer catch(&err)
	var texts []string
	for _, file := range t.Files {
		texts = append(texts, file.Text)
	}
	c = options.compile(t.parse, texts...)
	c.files = t.Files
	return c, nil
}

// compile reads a stylesheet that was made from texts. When a plugin has to be replaced
// by its port, it does so once more.
func (o Options) compile(parse func() []*node, texts ...string) *Compiler {
	replaced := map[int]*tailwind.PluginDef{}
	for {
		c, use := o.compileWith(replaced, parse(), texts)
		if c != nil {
			return c
		}
		// The plugins after this one can have other numbers now
		maps.DeleteFunc(replaced, func(i int, _ *tailwind.PluginDef) bool { return i > use.index })
		replaced[use.index] = use.port
	}
}

func (o Options) compileWith(replaced map[int]*tailwind.PluginDef, ast []*node, texts []string) (c *Compiler, use usePort) {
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
	known := map[string]bool{}
	load := func(id, base string) (sheet Stylesheet, err error) {
		if css, name, ok := builtIn(id); ok && !o.LoadsBuiltIn {
			sheet = Stylesheet{Content: css, Base: "tailwindcss", Path: name, isBuiltIn: true}
		} else if o.LoadStylesheet == nil {
			throw("No `LoadStylesheet` option to import `%s` with", id)
		} else {
			sheet, err = o.LoadStylesheet(id, base)
			if o.RebaseURLs && !sheet.isBuiltIn {
				sheet.rebaseTo = o.Base
			}
		}
		if o.From == "" {
			sheet.Path = ""
		}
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
	if o.NoColorMixFallback {
		polyfills &^= colorMixPolyfill
	}
	var unclosed []*Place
	c = compile(ast, o.Base, loaders{load, o.LoadModule, budget, replaced, nil, &unclosed}, polyfills)
	c.unclosed = unclosed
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
func (c *Compiler) Root() *Root {
	if c.root == nil {
		return nil
	}
	root := *c.root
	return &root
}

//go:embed css
var packageCSS embed.FS

// builtIn returns a stylesheet of the npm package, and its name, such as
// "tailwindcss/theme.css".
func builtIn(id string) (css, name string, ok bool) {
	file, ok := strings.CutPrefix(strings.TrimSuffix(id, ".css"), "tailwindcss/")
	switch {
	case id == "tailwindcss":
		file = "index"
	case !ok || !slices.Contains([]string{"index", "theme", "preflight", "utilities"}, file):
		return "", "", false
	}
	text, err := packageCSS.ReadFile("css/" + file + ".css")
	return string(text), "tailwindcss/" + file + ".css", err == nil
}

// otherPackages are the stylesheets of other npm packages that are built in, and the one
// that go4wind has itself, by their names in an `@import`. The files are in css/.
var otherPackages = map[string]string{
	"go4wind/extra":         "go4wind/extra.css",
	"go4wind/extra.css":     "go4wind/extra.css",
	"shadcn/tailwind.css":   "shadcn/tailwind.css",
	"tw-animate-css":        "tw-animate-css/tw-animate.css",
	"tw-animate-css/prefix": "tw-animate-css/tw-animate-prefix.css",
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
// Tailwind. LoadFile has it for projects without the package. ok is false for all others.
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
	for _, class := range c.inline {
		if !c.ds.invalid[class] {
			c.candidates.set(class, struct{}{})
			c.changed = true
		}
	}
	return c
}

// start is what a Compiler has before its first build, except for what builds don't change.
type start struct {
	candidates     orderedMap[string, struct{}]
	parsed         map[string][]*candidate
	parsedVariants orderedMap[string, *variant]
	compiled       map[compiledKey][]compiledRule
	invalid        map[string]bool
	tracked        map[string]bool
	unused         []*themeValue
	budget         budget
	warnings       int
	inside         []*node // what `@tailwind utilities` has in it, which it only keeps when there are no classes
}

func (c *Compiler) newStart() *start {
	s := &start{
		candidates:     c.candidates.clone(),
		parsed:         maps.Clone(c.ds.parsed),
		parsedVariants: c.ds.parsedVariants.clone(),
		compiled:       maps.Clone(c.ds.compiled),
		invalid:        maps.Clone(c.ds.invalid),
		tracked:        maps.Clone(c.ds.tracked),
		budget:         *c.ds.budget,
		warnings:       len(c.warnings),
	}
	if c.utilities != nil {
		s.inside = c.utilities.nodes
	}
	for _, v := range c.theme.values.all() {
		if v.options&themeUsed == 0 {
			s.unused = append(s.unused, v)
		}
	}
	return s
}

// Reset makes the next build one for its class names alone, as if the stylesheet was
// compiled again. It takes no time, while a plugin can need a second to set itself up. It
// must not be called after a build that failed.
func (c *Compiler) Reset() {
	s := c.start
	if s == nil {
		return
	}
	c.start = nil // the next build makes one, because it writes to these
	c.candidates, c.changed, c.rules, c.built = s.candidates, s.candidates.len() > 0, 0, false
	if c.utilities != nil {
		c.utilities.nodes = s.inside
	}
	ds := c.ds
	ds.parsed, ds.parsedVariants, ds.compiled, ds.order = s.parsed, s.parsedVariants, s.compiled, nil
	ds.invalid, ds.tracked, *ds.budget = s.invalid, s.tracked, s.budget
	for _, v := range s.unused {
		v.options &^= themeUsed
	}
	c.warnings = slices.Clip(c.warnings[:s.warnings])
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
	if c.start == nil {
		c.start = c.newStart()
	}

	if c.utilities != nil {
		c.update(classes)
	}
	if !c.built {
		most := 2 * c.ds.budget.max // there is as much already, and these steps change all of it
		c.tree = c.ds.optimizeAST(c.ast, c.polyfills, &budget{max: most})
		p := printer{most: most}
		p.print(c.tree)
		c.css = p.String()
		c.built = true
	}
	return c.css, nil
}

// update makes the rules for new class names, if there are any.
func (c *Compiler) update(classes []string) {
	changed, usesVariables := c.changed, false
	c.changed = false
	for _, class := range classes {
		if c.ds.invalid[class] {
			continue
		}
		if strings.HasPrefix(class, "--") {
			usesVariables = c.ds.theme.markUsed(class) || usesVariables
		} else if !c.candidates.has(class) {
			c.candidates.set(class, struct{}{})
			changed = true
		}
	}
	if !changed && !usesVariables {
		return
	}

	rules := c.ds.compileCandidates(c.candidates.keys(), true, func(class string) { c.ds.invalid[class] = true })
	// Rules are only ever added, so with the same number of them they are the same
	if !usesVariables && len(rules) == c.rules {
		return
	}
	c.rules = len(rules)
	c.utilities.nodes = make([]*node, len(rules))
	for i, r := range rules {
		c.utilities.nodes[i] = r.node
	}
	c.built = false
}
