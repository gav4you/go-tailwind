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
// (RegisterPlugin), or in JavaScript that is plain enough to read without an
// engine (LoadModule). There are no source maps yet.
//
// # Compatibility
//
// Releases of version 1 keep what plugins and configs need: RegisterPlugin,
// PluginNames, LoadModule, ModuleRequest, ModuleKind with its constants, and
// Module. The rest is for package go4wind and the module go4windjs, and any release
// can change it.
package tailwind4

import (
	"embed"
	"slices"
	"strings"
)

// Port of index.ts. The at-rules that a stylesheet can use are in
// stylesheet.go.

// Version is the version of Tailwind CSS that this package is a port of.
const Version = "4.3.5"

// Options are the options of Compile.
type Options struct {
	// Base is the folder of the stylesheet. The paths in it start from there.
	Base string

	// LoadStylesheet reads a stylesheet that another one imports, such as
	// "./button.css". base is the folder of the other one. LoadFile finds them as
	// the Tailwind CLI does. The stylesheets of Tailwind itself are built in: it is
	// not called for those.
	LoadStylesheet func(id, base string) (Stylesheet, error)

	// LoadModule loads the plugin or config that a `@plugin` or `@config` names.
	// The function LoadModule finds them as the Tailwind CLI does, and reads those
	// that need no JavaScript engine. The one in package go4windjs has an engine.
	LoadModule func(ModuleRequest) (Module, error)
}

// loaders are what a stylesheet is read with.
type loaders struct {
	stylesheet func(id, base string) (Stylesheet, error)
	module     func(ModuleRequest) (Module, error)
	unclosed   *[]Unclosed // see Compiler.Unclosed
}

// note adds a `(` that nothing closes, unless it is -1.
func (l loaders) note(path string, unclosed int) {
	if unclosed >= 0 {
		*l.unclosed = append(*l.unclosed, Unclosed{path, unclosed})
	}
}

// Unclosed is a `(` that nothing closes.
type Unclosed struct {
	Path string // Stylesheet.Path, or "" for the stylesheet that Compile was given
	Pos  int    // where it is in that, in bytes
}

// Compiler makes the CSS for class names. It must not be used by more than one
// goroutine at a time.
type Compiler struct {
	input string // the stylesheet as it was given
	*stylesheet
	unclosed []Unclosed

	candidates orderedMap[string, struct{}] // the class names so far
	changed    bool                         // there are class names from the stylesheet
	rules      int                          // how many rules the last build had for them
	built      bool
	css        string
}

// Compile reads a stylesheet.
func Compile(css string, options Options) (c *Compiler, err error) {
	defer catch(&err)
	load := func(id, base string) (Stylesheet, error) {
		if css, ok := builtIn(id); ok {
			return Stylesheet{Content: css, Base: "tailwindcss"}, nil
		}
		if options.LoadStylesheet == nil {
			throw("No `LoadStylesheet` option to import `%s` with", id)
		}
		return options.LoadStylesheet(id, base)
	}
	var unclosed []Unclosed
	c = compile(css, options.Base, loaders{load, options.LoadModule, &unclosed}, atPropertyPolyfill|colorMixPolyfill)
	c.unclosed = unclosed
	return c, nil
}

// Sources returns the places that the stylesheet names to find class names in.
func (c *Compiler) Sources() []Source { return slices.Clone(c.sources) }

// Warnings returns what Tailwind says about the configs and plugins.
func (c *Compiler) Warnings() []string { return slices.Clone(c.warnings) }

// Unclosed returns each `(` between the rules that nothing closes, as in
// `@media (width >= 640px {`. That rule and what comes after it in the same file are not
// in the CSS, and Tailwind itself doesn't say so.
func (c *Compiler) Unclosed() []Unclosed {
	if c.features == 0 { // Build returns the stylesheet as it is
		return nil
	}
	return slices.Clone(c.unclosed)
}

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

// builtIn returns a stylesheet of the npm package.
func builtIn(id string) (string, bool) {
	switch id {
	case "tailwindcss", "tailwindcss/index", "tailwindcss/index.css":
		id = "index"
	case "tailwindcss/theme", "tailwindcss/theme.css":
		id = "theme"
	case "tailwindcss/preflight", "tailwindcss/preflight.css":
		id = "preflight"
	case "tailwindcss/utilities", "tailwindcss/utilities.css":
		id = "utilities"
	default:
		return "", false
	}
	css, err := packageCSS.ReadFile("css/" + id + ".css")
	return string(css), err == nil
}

func compile(css, base string, load loaders, polyfills polyfills) *Compiler {
	c := &Compiler{input: css, stylesheet: readStylesheet(css, base, load, polyfills)}
	for _, class := range c.inline {
		if !c.ds.invalid[class] {
			c.candidates.set(class, struct{}{})
			c.changed = true
		}
	}
	return c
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
		c.css = toCSS(c.ds.optimizeAST(c.ast, c.polyfills))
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
	c.utilities.nodes = rules
	c.built = false
}
