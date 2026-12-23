package tailwind

import (
	"maps"
	"os"
	"slices"
	"strings"
)

// Builder builds one input stylesheet again and again while its candidates
// change. The rules of a candidate are generated once, and candidates that
// come and go without generating any cost no build at all. The output is
// always the one BuildWith gives for the same candidates.
//
// A Builder is not safe for concurrent use.
type Builder struct {
	cfg  *Config
	css  string
	opts Options
	kept *kept

	last  *Context        // the Context that generated the last good build's rules
	rules map[string]bool // the candidates seen since then: whether they generate rules
	used  []string        // those the last build generated rules for
	out   string
	said  []string // what the last good build warned about
}

// kept is what the builds of a Builder share.
type kept struct {
	base     *Context  // as the plugins and the sheet's @layer rules left it: each build runs on a fork
	config   *[]string // what configCandidates found
	ctx      *Context  // the last to generate rules
	matches  map[string][]*match
	prefixes *apPrefixes
}

// NewBuilder returns a Builder for a config and an input stylesheet. It reads
// each file that the stylesheet imports only once: when one changes, make a new
// Builder.
func NewBuilder(cfg *Config, inputCSS string, opts Options) *Builder {
	opts.ReadFile = readOnce(opts.ReadFile)
	return &Builder{cfg: cfg, css: inputCSS, opts: opts, kept: &kept{}}
}

func readOnce(read func(string) ([]byte, error)) func(string) ([]byte, error) {
	if read == nil {
		read = os.ReadFile
	}
	type file struct {
		data []byte
		err  error
	}
	files := map[string]file{}
	return func(path string) ([]byte, error) {
		f, ok := files[path]
		if !ok {
			f.data, f.err = read(path)
			files[path] = f
		}
		return f.data, f.err
	}
}

// Build returns the stylesheet for the candidates. If the same ones generate
// rules as in the last build, it returns that build's string, and warns about
// the same.
func (b *Builder) Build(candidates []string) (css string, err error) {
	defer catchBuildError(&err) // from a plugin that generating asks
	if len(b.rules) > 2*len(candidates)+10000 {
		b.last = nil // most of what is kept is out of use: start over
	}
	k := b.kept
	if b.last == nil {
		k.matches = map[string][]*match{}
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
	k.ctx = nil
	c := &Context{cfg: b.cfg, opts: b.opts, kept: k}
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
	if b.last = k.ctx; b.last != nil {
		b.used, b.out, b.said = b.generating(candidates), out, said
	}
	return out, nil
}

// generating returns the candidates that generate rules, in order. It asks
// the last build's Context, which also has what the input CSS registered.
func (b *Builder) generating(candidates []string) []string {
	var out []string
	for _, cand := range candidates {
		ok, seen := b.rules[cand]
		if !seen {
			ok = !b.last.notClassCache[cand] && len(b.last.matchesOf(cand)) > 0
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
	n := c
	switch k := c.kept; {
	case k != nil: // a Builder's sheet is always the same
		if k.base == nil {
			k.base = newContext(c.cfg, layers)
		}
		n = k.base.fork()
	case c.offs == nil || len(layers) > 0: // not one of NewContext, or not enough
		n = newContext(c.cfg, layers)
	}
	n.opts, n.kept = c.opts, c.kept
	return n
}

// fork returns a copy of the Context for one build, so that what the build
// registers in it does not reach the next.
func (c *Context) fork() *Context {
	f := *c
	f.candidateRuleMap = cloneLists(c.candidateRuleMap)
	f.offs = &offsets{
		next:                maps.Clone(c.offs.next),
		reservedVariantBits: c.offs.reservedVariantBits,
		variantOffsets:      maps.Clone(c.offs.variantOffsets),
		variantOrder:        slices.Clip(c.offs.variantOrder),
	}
	f.variantList = slices.Clip(c.variantList)
	f.variantFns = cloneLists(c.variantFns)
	f.variantFnOrder = slices.Clip(c.variantFnOrder)
	f.variantMap = cloneLists(c.variantMap)
	f.variantOptions = maps.Clone(c.variantOptions)
	f.classList = slices.Clip(c.classList)
	f.notClassCache = maps.Clone(c.notClassCache)
	f.classCache = map[string]bool{}
	f.classMatches = map[string][]*match{}
	f.candidateRuleCache = map[string][]*sortedRule{}
	return &f
}

// cloneLists copies a map of lists. Appending to a list of the copy does not
// write to the original's.
func cloneLists[T any](m map[string][]T) map[string][]T {
	out := make(map[string][]T, len(m))
	for k, l := range m {
		out[k] = slices.Clip(l)
	}
	return out
}

// matchesOf is resolveMatches, with the matches of earlier builds reused.
func (c *Context) matchesOf(candidate string) []*match {
	if c.kept == nil {
		return c.resolveMatches(candidate)
	}
	if ms, ok := c.kept.matches[candidate]; ok {
		return ms
	}
	ms := c.resolveMatches(candidate)
	if len(ms) > 0 && c.standsAlone(candidate) {
		c.kept.matches[candidate] = ms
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

// autoprefix is Autoprefix, with the prefix tables of earlier builds reused.
func (c *Context) autoprefix(root *Node) {
	if c.kept == nil {
		Autoprefix(root)
		return
	}
	if c.kept.prefixes == nil {
		c.kept.prefixes = newAPPrefixes(loadAPData(), loadAPData().selected)
	}
	autoprefixWith(c.kept.prefixes, root)
}
