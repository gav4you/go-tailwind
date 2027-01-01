package tailwind

import (
	"maps"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// Builder builds one input stylesheet again and again while its candidates
// change. The rules of a candidate are generated once, and candidates that
// come and go without generating any cost no build at all. The output is
// always the one [BuildWith] gives for the same candidates.
//
// A Builder is not safe for concurrent use.
type Builder struct {
	cfg  *Config
	css  string
	opts Options

	runs  *pluginRuns // shared with the Builders of Sheet
	plain *kept       // for stylesheets without @layer rules, shared in the same way
	kept  *kept       // for this one: plain or its own, nil before the first build

	ctx   *Context        // the last to generate rules
	last  *Context        // the Context that generated the last good build's rules
	rules map[string]bool // the candidates seen since then: whether they generate rules or a warning
	used  []string        // those of the last build that did
	out   string
	said  []string // what the last good build warned about
}

// kept is what the builds of a Builder share.
type kept struct {
	base     *Context  // as the plugins and the sheet's @layer rules left it: each build runs on a fork
	config   *[]string // what configCandidates found
	matches  map[string][]*match
	prefixes map[string]*apPrefixes // by the browsers they are for
}

// pluginRuns has the Contexts as the plugins of a config leave them. Those of all its
// stylesheets are forks of these. A plugin can take seconds, such as one that makes a class of
// each icon in a set, and Tailwind runs it once too.
type pluginRuns struct {
	of   [2]*Context  // the second one with Context.command
	warn func(string) // of the first Builder: what plugins say while they run is not for one stylesheet
}

// context returns the Context for a config, which is always the same one. opts are those of the
// first stylesheet that needs it.
func (r *pluginRuns) context(cfg *Config, opts Options, command bool) *Context {
	at := 0
	if command {
		at = 1
	}
	for i, ran := range r.of {
		if ran != nil && (i == at || !ran.asksCommand) {
			return ran
		}
	}
	opts.Warn = r.warn
	r.of[at] = newContext(cfg, opts, command)
	return r.of[at]
}

// NewBuilder returns a [Builder] for a config and an input stylesheet. It reads
// each file that the stylesheet imports only once: when one changes, make a new
// Builder.
func NewBuilder(cfg *Config, inputCSS string, opts Options) *Builder {
	return &Builder{cfg: cfg, css: inputCSS, opts: opts.readingOnce(), runs: &pluginRuns{warn: opts.Warn}, plain: &kept{}}
}

// Sheet returns a [Builder] for another input stylesheet with the same config.
// The two share the work that depends only on the config, so don't use them at the
// same time. The plugins of the config run once for both, and what they warn about
// then goes to the Warn of the first [Builder]. If the new stylesheet has no @layer
// rules, it can also `@apply` the classes in those of b's stylesheet, if b has built
// that.
func (b *Builder) Sheet(inputCSS string, opts Options) *Builder {
	plain := b.plain
	if b.kept != nil && b.kept.base != nil {
		plain = b.kept
	}
	if opts.PostCSS != b.opts.PostCSS || opts.PostCSSVersion != b.opts.PostCSSVersion {
		plain = &kept{}
	}
	return &Builder{cfg: b.cfg, css: inputCSS, opts: opts.readingOnce(), runs: b.runs, plain: plain}
}

// Context is [NewContext] for the config of b. The two share what [Builder.Sheet] says.
func (b *Builder) Context() *Context {
	c := b.runs.context(b.cfg, Options{}, false).fork()
	c.opts = Options{}
	return c
}

// readingOnce returns the options with a ReadFile that reads a file only once.
func (o Options) readingOnce() Options {
	read := o.ReadFile
	if read == nil {
		read = jsmodule.FromDisk
	}
	type file struct {
		data []byte
		err  error
	}
	files := map[string]file{}
	o.ReadFile = func(path string) ([]byte, error) {
		f, ok := files[path]
		if !ok {
			f.data, f.err = read(path)
			files[path] = f
		}
		return f.data, f.err
	}
	return o
}

// Build returns the stylesheet for the candidates. If the same ones generate
// rules as in the last build, it returns that build's string, and warns about
// the same.
func (b *Builder) Build(candidates []string) (css string, err error) {
	defer catchBuildError(&err) // from a plugin that generating asks
	if len(b.rules) > 2*len(candidates)+10000 {
		b.last = nil // most of what is kept is out of use: start over
		b.kept.matches = nil
	}
	if b.last == nil {
		b.rules = map[string]bool{}
	} else {
		candidates = b.generating(candidates)
		if slices.Equal(candidates, b.used) {
			for _, message := range b.said {
				b.opts.Warn(message)
			}
			return b.out, nil
		}
	}
	b.ctx = nil
	c := &Context{cfg: b.cfg, opts: b.opts, builder: b}
	var said []string
	if warn := b.opts.Warn; warn != nil {
		c.opts.Warn = func(message string) {
			said = append(said, message)
			warn(message)
		}
	}
	out, err := c.Build(b.css, candidates)
	if err != nil {
		return "", err
	}
	// Without a @tailwind directive no Context generated rules. Then there is
	// none to ask about new candidates, and the next build is another first.
	if b.last = b.ctx; b.last != nil {
		b.used, b.out, b.said = b.generating(candidates), out, said
	}
	return out, nil
}

// generating returns the candidates that generate rules, or a warning because
// they are ambiguous, in order. It asks the last build's Context, which also has
// what the input CSS registered.
func (b *Builder) generating(candidates []string) []string {
	var out []string
	for _, cand := range candidates {
		ok, seen := b.rules[cand]
		if !seen {
			ok = !b.last.notClassCache[cand] && len(b.last.matchesOf(cand)) > 0 || b.last.ambiguous[cand]
			b.rules[cand] = ok
		}
		if ok {
			out = append(out, cand)
		}
	}
	slices.Sort(out)
	return out
}

// withPlugins returns the Context that builds a sheet: it has the config's
// plugins and then these, which stand for the sheet's @layer rules. They
// belong to the sheet, not to the next Build of c.
func (c *Context) withPlugins(layers []Plugin) *Context {
	b := c.builder
	if b == nil {
		if c.offs == nil || len(layers) > 0 { // not one of NewContext, or not enough
			c = newContext(c.config(), c.opts, !c.opts.PostCSS)
			c.addLayers(layers)
		}
		return c
	}
	if b.kept == nil { // its sheet is always the same
		if b.kept = b.plain; len(layers) > 0 {
			b.kept = &kept{}
		}
	}
	if b.kept.base == nil {
		base := b.runs.context(b.cfg, c.opts, !c.opts.PostCSS)
		if len(layers) > 0 {
			base = base.fork()
			base.ownEntries()
			base.addLayers(layers)
		}
		b.kept.base = base
	}
	n := b.kept.base.fork()
	n.opts, n.builder = c.opts, b
	return n
}

// addLayers adds the @layer rules of a stylesheet, as the last plugins (createContext with a
// root).
func (c *Context) addLayers(layers []Plugin) {
	api := c.api()
	for _, add := range layers {
		add(api)
	}
}

// ownEntries copies what addLayers writes to, for a fork.
func (c *Context) ownEntries() {
	entries := make(map[string][]*pluginEntry, len(c.candidateRuleMap))
	for name, list := range c.candidateRuleMap {
		entries[name] = slices.Clip(list)
	}
	c.candidateRuleMap = entries
}

// fork returns a copy of the Context for one build, so that what the build
// registers in it does not reach the next. The large maps are the same: only plugins
// write to them, except for ownVariants, and a small stylesheet takes half the time.
func (c *Context) fork() *Context {
	f := *c
	f.isShared = true
	f.offs = &offsets{
		next:                maps.Clone(c.offs.next),
		reservedVariantBits: c.offs.reservedVariantBits,
		variantOffsets:      c.offs.variantOffsets,
		variantOrder:        slices.Clip(c.offs.variantOrder),
	}
	f.variantList = slices.Clip(c.variantList)
	f.variantFnOrder = slices.Clip(c.variantFnOrder)
	f.classList = slices.Clip(c.classList)
	f.notClassCache = maps.Clone(c.notClassCache)
	f.ambiguous = map[string]bool{}
	f.classCache = map[string]bool{}
	f.classMatches = map[string][]*match{}
	f.candidateRuleCache = map[string][]*sortedRule{}
	return &f
}

// ownVariants copies the maps that a build writes to for a variant such as [&>*]. Until it
// has one, a fork uses those of the Context that it comes from.
func (c *Context) ownVariants() {
	if c.isShared {
		c.isShared = false
		c.variantMap = maps.Clone(c.variantMap)
		c.offs.variantOffsets = maps.Clone(c.offs.variantOffsets)
	}
}

// matchesOf is resolveMatches, with the matches of earlier builds reused.
func (c *Context) matchesOf(candidate string) []*match {
	if c.builder == nil {
		return c.resolveMatches(candidate)
	}
	k := c.builder.kept
	if ms, ok := k.matches[candidate]; ok {
		return ms
	}
	ms := c.resolveMatches(candidate)
	if len(ms) > 0 && c.standsAlone(candidate) {
		if k.matches == nil {
			k.matches = map[string][]*match{}
		}
		k.matches[candidate] = ms
	}
	return ms
}

// standsAlone reports whether a candidate's matches are the same in every
// build. Those of arbitrary variants and arbitrary properties are not: their
// place in the order depends on what the build generated before them.
func (c *Context) standsAlone(candidate string) bool {
	for _, part := range c.splitWithSeparator(candidate) {
		if strings.HasPrefix(strings.TrimPrefix(part, "!"), "[") {
			return false
		}
	}
	return true
}

// autoprefix is Autoprefix for the project's browsers, with the prefix tables
// of earlier builds reused.
func (c *Context) autoprefix(root *Node) {
	browsers := c.browsers(c.opts.From)
	if c.builder == nil {
		autoprefixWith(newAPPrefixes(loadAPData(), browsers), root)
		return
	}
	k, key := c.builder.kept, strings.Join(browsers, ",")
	if k.prefixes[key] == nil {
		if k.prefixes == nil {
			k.prefixes = map[string]*apPrefixes{}
		}
		k.prefixes[key] = newAPPrefixes(loadAPData(), browsers)
	}
	autoprefixWith(k.prefixes[key], root)
}
