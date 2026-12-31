package tailwind

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of getClassList and getVariants in setupContextUtils.js of tailwindcss, and of what
// Tailwind's language server asks Tailwind 3 for.

// Editor says what an editor shows about a config and a stylesheet: the CSS of each class
// name and the names to suggest. It must not be used by more than one goroutine at a time.
type Editor struct {
	base *Context
	ctx  *Context // a fork of base for what is asked
}

// maxAsked is after how many classes an Editor forgets what it knows about them.
const maxAsked = 20_000

// NewEditor returns an [Editor] for a config and an input stylesheet, whose classes in
// @layer it knows too. A stylesheet that Tailwind can't read gives an error.
func NewEditor(cfg *Config, inputCSS string, opts Options) (e *Editor, err error) {
	return NewBuilder(cfg, "", opts).Editor(inputCSS, opts)
}

// Editor is [NewEditor] with the config of b. The two share what [Builder.Sheet] says.
func (b *Builder) Editor(inputCSS string, opts Options) (e *Editor, err error) {
	defer catchBuildError(&err)
	c := &Context{cfg: b.cfg, opts: opts, builder: b.Sheet(inputCSS, opts)}
	root := c.read(inputCSS)
	base := c.withPlugins(collectLayerPlugins(root))
	base.builder = nil // which keeps what it finds out about each class
	return &Editor{base: base}, nil
}

// context returns where to look up a class.
func (e *Editor) context() *Context {
	if e.ctx == nil || len(e.ctx.classMatches)+len(e.ctx.notClassCache)-len(e.base.notClassCache) > maxAsked {
		e.ctx = e.base.fork()
	}
	return e.ctx
}

// CSS returns the rules for a class name, with its variants, the prefix and the
// separator of the config, in a root node. It returns nil for a name that is not a class or
// that the config excludes.
func (e *Editor) CSS(class string) *Node {
	root := &Node{Type: RootNode}
	func() {
		var err error
		defer catchBuildError(&err)
		c := e.context()
		c.generateRules([]string{class})
		for _, r := range c.offs.sortRules(slices.Clone(c.candidateRuleCache[class])) {
			root.Append(r.node.Clone())
		}
		c.expandApply(root)
		c.evaluateFunctions(root)
		c.substituteScreens(root)
		root.WalkAtRules(func(n *Node) {
			if n.Name == "defaults" {
				n.Remove()
			}
		})
	}()
	if len(root.Nodes) == 0 {
		return nil
	}
	return root
}

// ClassInfo is a class name to suggest, without variants.
type ClassInfo struct {
	Name string
	// Modifiers are what can follow it after a slash, such as 50 in bg-red-500/50.
	Modifiers []string
}

// Classes returns the class names to suggest: those that the config and its plugins name,
// and those in the @layer rules of the stylesheet.
func (e *Editor) Classes() []ClassInfo {
	var out []ClassInfo
	seen := map[string]bool{}
	for _, entry := range e.base.classList {
		if entry.opts == nil {
			if entry.name != notOnDemand && !seen[entry.name] {
				out = append(out, ClassInfo{Name: entry.name})
			}
			seen[entry.name] = true
			continue
		}
		modifiers := e.base.modifiersOf(entry.opts)
		var negative []ClassInfo
		for key, v := range entry.opts.values().All() {
			if v == nil {
				continue
			}
			out = append(out, ClassInfo{formatClass(entry.name, key), modifiers})
			if entry.opts.supportsNegativeValues {
				if _, ok := negateValue(v); ok {
					negative = append(negative, ClassInfo{formatClass(entry.name, "-"+key), modifiers})
				}
			}
		}
		out = append(out, negative...)
	}
	return out
}

// modifiersOf returns the names of what can follow the classes of a utility after a slash.
func (c *Context) modifiersOf(o *UtilOptions) []string {
	var modifiers []string
	if named, ok := o.modifiers.(*Obj); ok {
		modifiers = slices.Clone(named.keys())
	}
	if slices.ContainsFunc(o.types, func(t TypeSpec) bool { return t.Type == "color" }) {
		if opacity, ok := c.cfg.Theme.lookup("opacity").(*Obj); ok {
			modifiers = append(modifiers, opacity.keys()...)
		}
	}
	return modifiers
}

// ShownVariant is a variant to suggest.
type ShownVariant struct {
	Name string
	// Values are those to suggest after it and a hyphen, but without a hyphen after "@".
	// DEFAULT stands for the variant without a value.
	Values []string
	// Arbitrary says that it takes a value in brackets, as in data-[state=open].
	Arbitrary bool
}

// With is the variant with one of its values.
func (v ShownVariant) With(value string) string {
	switch {
	case value == "DEFAULT":
		return v.Name
	case v.Name == "@":
		return "@" + value
	}
	return v.Name + "-" + value
}

// ShownVariants returns the variants to suggest, in the order in which Tailwind and the
// plugins have them.
func (e *Editor) ShownVariants() []ShownVariant {
	var all []ShownVariant
	for _, name := range e.base.variantFnOrder {
		if o := e.base.variantOptions[name]; !o.isValue {
			all = append(all, ShownVariant{name, slices.Clone(o.Values.keys()), o.matchVariant})
		}
	}
	return all
}

// Selectors returns what a variant puts around a class: "&:hover" for hover, and
// "@media (min-width: 640px)" for sm.
func (e *Editor) Selectors(variant string) (selectors []string) {
	var err error
	defer catchBuildError(&err)
	const candidate = "TAILWINDPLACEHOLDER"
	c := e.context()
	o := c.variantOptions[variant]
	if o == nil {
		return nil
	}
	args := &variantArgs{}
	respectPrefix := o.isValue && !o.noPrefix
	container := &Node{Type: RootNode}
	container.Append(NewRule("." + candidate))
	before := Format(container)

	var formats [][]fmtEntry
	for _, t := range c.variantMap[variant] {
		var own []fmtEntry
		api := &variantAPI{ctx: c, clone: container, formats: &own, respectPref: respectPrefix, args: args, isShown: true}
		ret := t.fn(api)
		if len(own) > 0 {
			formats = append(formats, own)
		}
		for _, f := range ret.list {
			own = nil
			f(api)
			formats = append(formats, own)
		}
	}
	for _, f := range formats {
		selector, ok := finalizeSelector("."+candidate, formatVariantSelector(f, candidate, c.cfg.Prefix), candidate, c.cfg.Separator)
		if ok {
			selector = strings.Replace(selector, "."+candidate, "&", 1)
			selectors = append(selectors, jsTrim(strings.Replace(selector, "{ & }", "", 1)))
		}
	}
	if Format(container) == before {
		return selectors
	}

	// A function changed the rules itself
	var own []fmtEntry
	container.WalkRules(func(r *Node) {
		rebuilt := parseSelector(r.Selector)
		rebuilt.walk(func(n *selNode) bool {
			if n.kind == selClass {
				n.setClassValue(variant + c.cfg.Separator + n.value)
			}
			return true
		})
		format := strings.Replace(r.Selector, rebuilt.String(), "&", 1)
		own = append(own, fmtEntry{strings.Replace(format, candidate, "&", 1), respectPrefix})
	})
	container.WalkAtRules(func(r *Node) {
		own = append(own, fmtEntry{"@" + r.Name + " (" + r.Params + ") { & }", respectPrefix})
	})
	selector := formatVariantSelector(own, candidate, c.cfg.Prefix).String()
	return append(selectors, strings.Replace(selector, "."+candidate, "&", 1))
}

// ThemeValue returns what theme() gives for a path such as "colors.red.500", or the error
// that Tailwind stops with.
func (e *Editor) ThemeValue(path string) (value string, err error) {
	defer func() {
		if b, ok := err.(*BuildError); ok {
			err = errors.New(b.reason)
		}
	}()
	defer catchBuildError(&err)
	return e.base.themeFn(&Node{Type: DeclNode}, []string{path}), nil
}

// ThemeKey is one of the theme, or of an object in it.
type ThemeKey struct {
	Name string
	// Value is the value for a reader. Keys says how many there are in an object, which has
	// no Value. It is -1 for other values.
	Value string
	Keys  int
}

// ThemeKeys returns the keys of an object in the theme, or of the theme itself for an empty
// path: first the numbers, and the others as the config has them. ok is false if there is
// no object.
func (e *Editor) ThemeKeys(path string) (keys []ThemeKey, ok bool) {
	v, _ := lookupPath(e.base.cfg.Theme, toPath(path))
	o, ok := v.(*Obj)
	if !ok || !isPlainObject(v) {
		return nil, false
	}
	for name, v := range o.All() {
		key := ThemeKey{name, "", -1}
		if inside, ok := v.(*Obj); ok && isPlainObject(v) {
			key.Keys = inside.Len()
		} else {
			key.Value = readable(v, false)
		}
		keys = append(keys, key)
	}
	slices.SortStableFunc(keys, func(a, b ThemeKey) int {
		x, errX := strconv.ParseFloat(a.Name, 64)
		y, errY := strconv.ParseFloat(b.Name, 64)
		switch {
		case errX == nil && errY == nil:
			return cmp.Compare(x, y)
		case errX == nil:
			return -1
		case errY == nil:
			return 1
		}
		return 0
	})
	return keys, true
}

// readable writes a value of the config in one line, as JavaScript has it.
func readable(v any, isInside bool) string {
	switch v := v.(type) {
	case string:
		if isInside {
			return strconv.Quote(v)
		}
		return v
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = readable(x, true)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Obj:
		if isPlainObject(v) {
			var parts []string
			for k, x := range v.All() {
				if !identifierRe.MatchString(k) {
					k = strconv.Quote(k)
				}
				parts = append(parts, k+": "+readable(x, true))
			}
			return "{" + strings.Join(parts, ", ") + "}"
		}
	case nil, bool, float64:
		return jsString(v)
	}
	return "ƒ"
}

var identifierRe = lazyregexp.New(`^[A-Za-z_$][\w$]*$`)

// Screen is one of the theme, which @screen takes.
type Screen struct{ Name, Query string }

// Screens returns the screens of the theme with their media queries.
func (e *Editor) Screens() (screens []Screen) {
	var err error
	defer catchBuildError(&err)
	for _, s := range normalizeScreens(e.base.cfg.Theme.lookup("screens")) {
		screens = append(screens, Screen{s.name, "@media " + buildMediaQuery([]*screen{s})})
	}
	return screens
}
