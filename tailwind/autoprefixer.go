package tailwind

// Port of autoprefixer (MIT, Andrey Sitnik) as bundled in tailwindcss 3's
// peers/index.js, which produced the official reference sheet: lib/prefixes.js,
// processor.js, prefixer.js, declaration.js, value.js, old-value.js,
// selector.js, old-selector.js, at-rule.js, resolution.js, supports.js,
// brackets.js, transition.js, browsers.js (prefix lookup), utils.js, vendor.js
// and the hacks in lib/hacks/. fraction.js (MIT, Robert Eisele) is ported for
// resolution queries. The browser data is exported once by
// reference/export-autoprefixer.cjs into autoprefixer_data.json (caniuse-lite
// data, CC BY 4.0). Warnings are not reproduced (they do not change output).
// Add-side code for IE grid is not ported: only /* autoprefixer grid: on */ asks
// for it, which is an error where there is something to add.

import (
	"cmp"
	_ "embed"
	"math"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jssort"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

//go:embed autoprefixer_data.json
var autoprefixerJSON []byte

// ---------------------------------------------------------------- data

// An apFeature is a property, a value, a selector or an at-rule that has a prefix in some browsers.
type apFeature struct {
	name     string
	needs    *apNeeds
	props    []string // that a value belongs to
	selector bool
	mistakes []string // prefixes that no browser had, but stylesheets have
}

// apNeeds are the browsers that need a prefix. Many features have the same.
type apNeeds struct {
	browsers []apBrowsers
	prefixes []string // of these browsers
	notes    []string // the prefixes with their notes
}

// apBrowsers are versions of a browser that follow each other.
type apBrowsers struct {
	versions []apVersion
	note     string // what autoprefixer puts after their prefix, such as 2009
}

type apAgent struct {
	name     string
	versions []apVersion
}

type apVersion struct {
	name     string
	index    int    // its place among all versions of all browsers
	prefix   string // such as -webkit-
	released bool
	date     float64 // when, in seconds since 1970
	usage    float64 // its share of all browsers, in percent
}

type apDataT struct {
	selected       []string // what browserslist's defaults select
	dead           []string // and its queries dead
	firefoxESR     []string // and Firefox ESR
	agents         map[string]*apAgent
	agentNames     []string
	versions       int          // how many there are, of all browsers
	allPrefixes    []string     // Browsers.prefixes(): uniq, longest first
	features       []*apFeature // in autoprefixer's order
	featureQueries []apBrowsers // which have @supports
}

var loadAPData = sync.OnceValue(func() *apDataT {
	v, err := ParseJSON(autoprefixerJSON)
	if err != nil {
		panic(err)
	}
	o := v.(*Obj)
	d := &apDataT{agents: map[string]*apAgent{}}
	strs := func(x any) []string {
		var out []string
		if a, ok := x.([]any); ok {
			for _, e := range a {
				out = append(out, e.(string))
			}
		}
		return out
	}
	sel, _ := o.Get("selected")
	d.selected = strs(sel)
	dead, _ := o.Get("dead")
	d.dead = strs(dead)
	esr, _ := o.Get("firefoxESR")
	d.firefoxESR = strs(esr)
	ag, _ := o.Get("agents")
	type browser struct{ name, version string }
	places := map[browser]int{} // among the versions of the browser
	var order []string
	for _, e := range ag.([]any) {
		t := e.([]any)
		a := &apAgent{name: t[0].(string)}
		prefix := "-" + t[1].(string) + "-"
		exceptions, _ := t[2].(*Obj)
		for i, e := range t[3].([]any) {
			v := e.([]any)
			version := apVersion{name: v[0].(string), index: d.versions, prefix: prefix, usage: v[2].(float64)}
			version.date, version.released = v[1].(float64)
			if exceptions != nil {
				if other, ok := exceptions.Get(version.name); ok {
					version.prefix = "-" + other.(string) + "-"
				}
			}
			a.versions = append(a.versions, version)
			places[browser{a.name, version.name}] = i
			d.versions++
		}
		d.agents[a.name] = a
		d.agentNames = append(d.agentNames, a.name)
		order = append(order, prefix)
	}
	d.allPrefixes = uniqStrings(order)
	sort.SliceStable(d.allPrefixes, func(i, j int) bool { return len(d.allPrefixes[i]) > len(d.allPrefixes[j]) })
	// "chrome 4..20 2009, chrome 21"
	browsers := func(text any) (list []apBrowsers) {
		for _, some := range strings.Split(text.(string), ", ") {
			name, versions, _ := strings.Cut(some, " ")
			versions, note, _ := strings.Cut(versions, " ")
			first, last, more := strings.Cut(versions, "..")
			if !more {
				last = first
			}
			from, to := places[browser{name, first}], places[browser{name, last}]
			list = append(list, apBrowsers{d.agents[name].versions[from : to+1], note})
		}
		return list
	}
	var needs []*apNeeds
	lists, _ := o.Get("browsers")
	for _, text := range lists.([]any) {
		n := &apNeeds{browsers: browsers(text)}
		for _, some := range n.browsers {
			for _, v := range some.versions {
				n.prefixes = addString(n.prefixes, v.prefix)
				if some.note != "" {
					n.notes = addString(n.notes, v.prefix+" "+some.note)
				}
			}
		}
		needs = append(needs, n)
	}
	pf, _ := o.Get("prefixes")
	po := pf.(*Obj)
	for _, name := range po.names {
		fo := po.lookup(name).(*Obj)
		list, _ := fo.Get("browsers")
		f := &apFeature{name: name, needs: needs[int(list.(float64))]}
		if p, ok := fo.Get("props"); ok {
			f.props = strs(p)
		}
		if s, ok := fo.Get("selector"); ok {
			f.selector = s == true
		}
		if m, ok := fo.Get("mistakes"); ok {
			f.mistakes = strs(m)
		}
		d.features = append(d.features, f)
	}
	fq, _ := o.Get("featureQueriesSupported")
	d.featureQueries = browsers(fq)
	return d
})

// addString adds a string to a short list that doesn't have it.
func addString(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

func uniqStrings(a []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func (d *apDataT) withPrefix(value string) bool {
	for _, p := range d.allPrefixes {
		if strings.Contains(value, p) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- regexps

// jsWS is JavaScript's \s, and jsDot its dot.
const (
	jsWS  = `[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`
	jsDot = `[^\n\r\x{2028}\x{2029}]`
)

// jsRe is the Go source of a JS regexp, where \s and the dot are the ones of JS. In a
// character class only \s changes, and in (?s:…) the dot stays.
func jsRe(src string) string {
	inner := jsWS[1 : len(jsWS)-1]
	var b strings.Builder
	inClass := false
	depth, dotAll := 0, 0 // how many groups are open, up to the one with (?s:
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\\' && i+1 < len(src):
			if src[i+1] == 's' {
				if inClass {
					b.WriteString(inner)
				} else {
					b.WriteString(jsWS)
				}
			} else {
				b.WriteByte(c)
				b.WriteByte(src[i+1])
			}
			i++
			continue
		case inClass:
			inClass = c != ']'
		case c == '[':
			inClass = true
		case c == '(':
			depth++
			if dotAll == 0 && strings.HasPrefix(src[i:], "(?s:") {
				dotAll = depth
			}
		case c == ')':
			if depth == dotAll {
				dotAll = 0
			}
			depth--
		case c == '.' && dotAll == 0:
			b.WriteString(jsDot)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

var apReCache sync.Map // of *regexp.Regexp by source

func apRe(src string) *regexp.Regexp {
	if r, ok := apReCache.Load(src); ok {
		return r.(*regexp.Regexp)
	}
	r := regexp.MustCompile(jsRe(src))
	apReCache.Store(src, r)
	return r
}

// utilsRegexp is autoprefixer's utils.regexp, for apRe: the expression for a word in a
// value. The word is an expression as well.
func utilsRegexp(word string) string {
	return `(?i)(^|[\s,(])(` + word + `($|[\s(,]))`
}

func vendorPrefix(prop string) string {
	if !strings.HasPrefix(prop, "-") { // most have none
		return ""
	}
	return apRe(`^-\w+-`).FindString(prop)
}

func vendorUnprefixed(prop string) string { return prop[len(vendorPrefix(prop)):] }

func removeNote(s string) string {
	if !strings.Contains(s, " ") {
		return s
	}
	return strings.Split(s, " ")[0]
}

// ---------------------------------------------------------------- node state

type apKV struct{ k, v string }

type apState struct {
	disabledSet, disabled, selfDisabled bool
	gridSet                             bool
	grid                                string // "false", "true", "autoplace"
	prefixSet                           bool
	prefix                              string // "" = false
	cascade                             bool
	max                                 int
	values                              []apKV
	prefixeds                           map[string][]apKV
}

func (s *apState) clone() *apState {
	c := *s
	c.values = append([]apKV(nil), s.values...)
	if s.prefixeds != nil {
		c.prefixeds = map[string][]apKV{}
		for k, v := range s.prefixeds {
			c.prefixeds[k] = append([]apKV(nil), v...)
		}
	}
	return &c
}

func st(n *Node) *apState {
	if n.ap == nil {
		n.ap = &apState{}
	}
	return n.ap
}

// apClone is Prefixer.clone: a deep copy without the per-node prefix and
// value caches, with overrides applied by the caller.
func apClone(n *Node) *Node {
	c := n.Clone()
	var reset func(x *Node)
	reset = func(x *Node) {
		if x.ap != nil {
			x.ap.prefixSet, x.ap.prefix, x.ap.values = false, "", nil
		}
		for _, ch := range x.Nodes {
			reset(ch)
		}
	}
	reset(c)
	return c
}

// rawBefore is node.raw("before"), which infers it for a node without its own.
func rawBefore(n *Node) string {
	if n.BeforeSet {
		return n.Before
	}
	return new(stringifier).rawStr(n, "before", "")
}

// apInsertBefore is postcss Container#insertBefore; Node.InsertBefore
// implements Container#normalize and Root#normalize.
func apInsertBefore(parent, exist, add *Node) { parent.InsertBefore(exist, add) }

// apWalk is postcss Container#walk: children inserted before the current
// node are not visited, and removing the current node continues with the next.
func apWalk(n *Node, fn func(c *Node)) {
	n.Each(func(c *Node, _ int) bool {
		fn(c)
		if len(c.Nodes) > 0 {
			apWalk(c, fn)
		}
		return true
	})
}

func someChild(n *Node, fn func(c *Node) bool) bool {
	for _, c := range n.Nodes {
		if fn(c) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- prefixes

type apPrefixes struct {
	d         *apDataT
	selected  []bool // by the index of a version
	addDecl   map[string]*apDecl
	addValues map[string][]*apValue
	addSel    []*apSelector
	addAt     map[string]*apAtRule
	addRes    *apResolution
	rmFlag    map[string]bool
	rmValues  map[string][]*apOldValue
	rmSel     []*apOldSelector
	rmRes     *apResolution
	declCache map[string]*apDecl
	supportsP *apPrefixes
	cleanerP  *apPrefixes
}

// newAPPrefixes makes the tables for browsers such as "chrome 129".
func newAPPrefixes(d *apDataT, browsers []string) *apPrefixes {
	selected := make([]bool, d.versions)
	for _, browser := range browsers {
		name, version, _ := strings.Cut(browser, " ")
		for _, v := range d.agents[name].versions {
			if v.name == version {
				selected[v.index] = true
			}
		}
	}
	return d.prefixesFor(selected)
}

func (d *apDataT) prefixesFor(selected []bool) *apPrefixes {
	p := &apPrefixes{d: d, selected: selected, addDecl: map[string]*apDecl{}, addValues: map[string][]*apValue{},
		addAt: map[string]*apAtRule{}, rmFlag: map[string]bool{}, rmValues: map[string][]*apOldValue{}, declCache: map[string]*apDecl{}}
	p.preprocess(p.selectPrefixes())
	return p
}

// apChosen are the prefixes that a feature gets, or loses.
type apChosen struct {
	*apFeature
	prefixes []string
}

// selectPrefixes is Prefixes#select.
func (p *apPrefixes) selectPrefixes() (add, remove []apChosen) {
	needed := map[*apNeeds][]string{} // by the selected browsers
	for _, f := range p.d.features {
		needs := f.needs
		prefixes, ok := needed[needs]
		if !ok {
			for _, some := range needs.browsers {
				for _, v := range some.versions {
					if !p.selected[v.index] {
						continue
					}
					if some.note != "" {
						prefixes = addString(prefixes, v.prefix+" "+some.note)
					} else {
						prefixes = addString(prefixes, v.prefix)
					}
				}
			}
			prefixes = jssort.Sort(prefixes, func(x, y string) int {
				xl, yl := len(removeNote(x)), len(removeNote(y))
				if xl == yl {
					return len(y) - len(x)
				}
				return yl - xl
			})
			needed[needs] = prefixes
		}
		if len(prefixes) > 0 {
			add = append(add, apChosen{f, prefixes})
		}
		var others []string
		for _, list := range [][]string{needs.prefixes, f.mistakes, needs.notes} {
			for _, prefix := range list {
				if !slices.Contains(prefixes, prefix) {
					others = addString(others, prefix)
				}
			}
		}
		if len(others) > 0 {
			remove = append(remove, apChosen{f, others})
		}
	}
	return add, remove
}

// preprocess is Prefixes#preprocess.
func (p *apPrefixes) preprocess(add, remove []apChosen) {
	for _, f := range add {
		switch {
		case f.name == "@keyframes" || f.name == "@viewport":
			p.addAt[f.name] = &apAtRule{p: p, name: f.name, prefixes: f.prefixes}
		case f.name == "@resolution":
			p.addRes = &apResolution{p: p, name: f.name, prefixes: f.prefixes}
		case f.selector:
			p.addSel = append(p.addSel, newAPSelector(p, f.name, f.prefixes))
		case f.props != nil:
			v := newAPValue(p, f.name, f.prefixes)
			for _, prop := range f.props {
				p.addValues[prop] = append(p.addValues[prop], v)
			}
		default:
			p.addDecl[f.name] = newAPDecl(p, f.name, f.prefixes)
		}
	}
	for _, f := range remove {
		switch {
		case f.selector:
			s := newAPSelector(p, f.name, f.prefixes)
			for _, pr := range f.prefixes {
				p.rmSel = append(p.rmSel, s.old(pr))
			}
		case f.name == "@keyframes" || f.name == "@viewport":
			for _, pr := range f.prefixes {
				p.rmFlag["@"+pr+f.name[1:]] = true
			}
		case f.name == "@resolution":
			p.rmRes = &apResolution{p: p, name: f.name, prefixes: f.prefixes}
		case f.props != nil:
			v := newAPValue(p, f.name, nil)
			for _, pr := range f.prefixes {
				if old := v.old(pr); old != nil {
					for _, prop := range f.props {
						p.rmValues[prop] = append(p.rmValues[prop], old)
					}
				}
			}
		default:
			for _, pr := range f.prefixes {
				olds := p.decl(f.name).old(f.name, pr)
				if f.name == "align-self" {
					if a := p.addDecl[f.name]; a != nil && a.prefixes != nil {
						if pr == "-webkit- 2009" && containsStr(a.prefixes, "-webkit-") {
							continue
						} else if pr == "-webkit-" && containsStr(a.prefixes, "-webkit- 2009") {
							continue
						}
					}
				}
				for _, o := range olds {
					p.rmFlag[o] = true
				}
			}
		}
	}
}

func (p *apPrefixes) decl(prop string) *apDecl {
	if d, ok := p.declCache[prop]; ok {
		return d
	}
	d := newAPDecl(p, prop, nil)
	p.declCache[prop] = d
	return d
}

func (p *apPrefixes) normalize(prop string) string { return p.decl(prop).normalize(prop) }

func (p *apPrefixes) prefixed(prop, prefix string) string {
	prop = vendorUnprefixed(prop)
	return p.decl(prop).prefixed(prop, prefix)
}

func (p *apPrefixes) unprefixed(prop string) string {
	v := p.normalize(vendorUnprefixed(prop))
	if v == "flex-direction" {
		v = "flex-flow"
	}
	return v
}

func (p *apPrefixes) addValuesFor(prop string) []*apValue {
	g, v := p.addValues["*"], p.addValues[prop]
	if g != nil && v != nil {
		seen := map[*apValue]bool{}
		var out []*apValue
		for _, x := range append(append([]*apValue{}, g...), v...) {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
		return out
	}
	if g != nil {
		return g
	}
	return v
}

func (p *apPrefixes) rmValuesFor(prop string) []*apOldValue {
	g, v := p.rmValues["*"], p.rmValues[prop]
	if g != nil && v != nil {
		seen := map[*apOldValue]bool{}
		var out []*apOldValue
		for _, x := range append(append([]*apOldValue{}, g...), v...) {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
		return out
	}
	if g != nil {
		return g
	}
	return v
}

func (p *apPrefixes) cleaner() *apPrefixes {
	if p.cleanerP == nil {
		if !slices.Contains(p.selected, true) {
			return p
		}
		p.cleanerP = newAPPrefixes(p.d, nil)
	}
	return p.cleanerP
}

// group is Prefixes#group: walk neighbours with the same unprefixed property.
func (p *apPrefixes) group(decl *Node, step int, cb func(o *Node) bool) bool {
	rule := decl.Parent
	index := rule.Index(decl)
	length := len(rule.Nodes)
	unprefixed := p.unprefixed(decl.Prop)
	index += step
	for index >= 0 && index < length {
		other := rule.Nodes[index]
		if other.Type == DeclNode {
			if step == -1 && other.Prop == unprefixed && !p.d.withPrefix(other.Value) {
				break
			}
			if p.unprefixed(other.Prop) != unprefixed {
				break
			} else if cb(other) {
				return true
			}
			if step == 1 && other.Prop == unprefixed && !p.d.withPrefix(other.Value) {
				break
			}
		}
		index += step
	}
	return false
}

// parentPrefix is Prefixer#parentPrefix.
func (p *apPrefixes) parentPrefix(n *Node) string {
	s := st(n)
	if s.prefixSet {
		return s.prefix
	}
	var prefix string
	switch {
	case n.Type == DeclNode && strings.HasPrefix(n.Prop, "-"):
		prefix = vendorPrefix(n.Prop)
	case n.Type == RootNode || n.Parent == nil:
		prefix = ""
	case n.Type == RuleNode && strings.Contains(n.Selector, ":-") && apRe(`:(-\w+-)`).MatchString(n.Selector):
		prefix = apRe(`:(-\w+-)`).FindStringSubmatch(n.Selector)[1]
	case n.Type == AtRuleNode && strings.HasPrefix(n.Name, "-"):
		prefix = vendorPrefix(n.Name)
	default:
		prefix = p.parentPrefix(n.Parent)
	}
	if !containsStr(p.d.allPrefixes, prefix) {
		prefix = ""
	}
	s.prefixSet, s.prefix = true, prefix
	return prefix
}

func filterParent(prefixes []string, parent string) []string {
	var out []string
	for _, pr := range prefixes {
		if parent == "" || parent == removeNote(pr) {
			out = append(out, pr)
		}
	}
	return out
}

// ---------------------------------------------------------------- declarations

var apDeclKinds = func() map[string]string {
	m := map[string]string{}
	reg := func(kind string, names ...string) {
		for _, n := range names {
			m[n] = kind
		}
	}
	reg("flex", "flex", "box-flex")
	reg("order", "order", "flex-order", "box-ordinal-group")
	reg("filter", "filter")
	reg("grid-end", "grid-row-end", "grid-column-end")
	reg("animation", "animation", "animation-direction")
	reg("flex-flow", "flex-flow", "box-direction", "box-orient")
	reg("flex-grow", "flex-grow", "flex-positive")
	reg("flex-wrap", "flex-wrap")
	reg("grid-area", "grid-area")
	reg("place-self", "place-self")
	reg("grid-start", "grid-row-start", "grid-column-start")
	reg("align-self", "align-self", "flex-item-align")
	reg("appearance", "appearance")
	reg("flex-basis", "flex-basis", "flex-preferred-size")
	reg("mask-border", "mask-border", "mask-border-source", "mask-border-slice", "mask-border-width", "mask-border-outset", "mask-border-repeat",
		"mask-box-image", "mask-box-image-source", "mask-box-image-slice", "mask-box-image-width", "mask-box-image-outset", "mask-box-image-repeat")
	reg("mask-composite", "mask", "mask-composite")
	reg("align-items", "align-items", "flex-align", "box-align")
	reg("user-select", "user-select")
	reg("flex-shrink", "flex-shrink", "flex-negative")
	reg("break-props", "break-inside", "page-break-inside", "column-break-inside", "break-before", "page-break-before", "column-break-before",
		"break-after", "page-break-after", "column-break-after")
	reg("writing-mode", "writing-mode")
	reg("border-image", "border-image")
	reg("align-content", "align-content", "flex-line-pack")
	reg("border-radius", "border-radius")
	for _, v := range []string{"top", "bottom"} {
		for _, h := range []string{"left", "right"} {
			reg("border-radius", "border-"+v+"-"+h+"-radius", "border-radius-"+v+h)
		}
	}
	reg("block-logical", "border-block-start", "border-block-end", "margin-block-start", "margin-block-end", "padding-block-start", "padding-block-end",
		"border-before", "border-after", "margin-before", "margin-after", "padding-before", "padding-after")
	reg("grid-template", "grid-template")
	reg("inline-logical", "border-inline-start", "border-inline-end", "margin-inline-start", "margin-inline-end", "padding-inline-start", "padding-inline-end",
		"border-start", "border-end", "margin-start", "margin-end", "padding-start", "padding-end")
	reg("grid-row-align", "grid-row-align")
	reg("transform-decl", "transform", "transform-origin")
	reg("flex-direction", "flex-direction", "box-direction", "box-orient")
	reg("image-rendering", "image-rendering", "interpolation-mode")
	reg("backdrop-filter", "backdrop-filter")
	reg("background-clip", "background-clip")
	reg("text-decoration", "text-decoration")
	reg("justify-content", "justify-content", "flex-pack", "box-pack")
	reg("background-size", "background-size")
	reg("grid-row-column", "grid-row", "grid-column")
	reg("grid-rows-columns", "grid-template-rows", "grid-template-columns", "grid-rows", "grid-columns")
	reg("grid-column-align", "grid-column-align")
	reg("overscroll-behavior", "overscroll-behavior", "scroll-chaining")
	reg("grid-template-areas", "grid-template-areas")
	reg("print-color-adjust", "print-color-adjust", "color-adjust")
	reg("text-emphasis-position", "text-emphasis-position")
	reg("text-decoration-skip-ink", "text-decoration-skip-ink", "text-decoration-skip")
	return m
}()

var borderRadiusToMozilla, borderRadiusToNormal = func() (map[string]string, map[string]string) {
	a, b := map[string]string{}, map[string]string{}
	for _, v := range []string{"top", "bottom"} {
		for _, h := range []string{"left", "right"} {
			normal, moz := "border-"+v+"-"+h+"-radius", "border-radius-"+v+h
			a[normal], b[moz] = moz, normal
		}
	}
	return a, b
}()

type apDecl struct {
	p        *apPrefixes
	name     string
	kind     string
	prefixes []string
}

func newAPDecl(p *apPrefixes, name string, prefixes []string) *apDecl {
	d := &apDecl{p: p, name: name, kind: apDeclKinds[name], prefixes: prefixes}
	if prefixes != nil {
		switch d.kind {
		case "appearance", "backdrop-filter", "background-clip":
			var m []string
			for _, pr := range prefixes {
				if pr == "-ms-" {
					pr = "-webkit-"
				}
				m = append(m, pr)
			}
			d.prefixes = uniqStrings(m)
		}
	}
	return d
}

func flexSpec(prefix string) (string, string) {
	spec := ""
	switch prefix {
	case "-webkit- 2009", "-moz-":
		spec = "2009"
	case "-ms-":
		spec = "2012"
	case "-webkit-":
		spec = "final"
	}
	if prefix == "-webkit- 2009" {
		prefix = "-webkit-"
	}
	return spec, prefix
}

func (d *apDecl) prefixed(prop, prefix string) string {
	spec, fp := flexSpec(prefix)
	switch d.kind {
	case "flex":
		if spec == "2009" {
			return fp + "box-flex"
		}
		return fp + prop
	case "order":
		if spec == "2009" {
			return fp + "box-ordinal-group"
		}
		if spec == "2012" {
			return fp + "flex-order"
		}
		return fp + prop
	case "flex-grow":
		if spec == "2009" {
			return fp + "box-flex"
		}
		if spec == "2012" {
			return fp + "flex-positive"
		}
		return fp + prop
	case "grid-start":
		r := prefix + prop
		if prefix == "-ms-" {
			r = strings.Replace(r, "-start", "", 1)
		}
		return r
	case "align-self":
		if spec == "2012" {
			return fp + "flex-item-align"
		}
		return fp + prop
	case "flex-basis":
		if spec == "2012" {
			return fp + "flex-preferred-size"
		}
		return fp + prop
	case "mask-border":
		r := prefix + prop
		if prefix == "-webkit-" {
			r = strings.Replace(r, "border", "box-image", 1)
		}
		return r
	case "align-items":
		if spec == "2009" {
			return fp + "box-align"
		}
		if spec == "2012" {
			return fp + "flex-align"
		}
		return fp + prop
	case "flex-shrink":
		if spec == "2012" {
			return fp + "flex-negative"
		}
		return fp + prop
	case "break-props":
		return prefix + "column-" + prop
	case "align-content":
		if spec == "2012" {
			return fp + "flex-line-pack"
		}
		return fp + prop
	case "border-radius":
		if prefix == "-moz-" {
			if m, ok := borderRadiusToMozilla[prop]; ok {
				return prefix + m
			}
			return prefix + prop
		}
		return prefix + prop
	case "block-logical":
		if strings.Contains(prop, "-start") {
			return prefix + strings.Replace(prop, "-block-start", "-before", 1)
		}
		return prefix + strings.Replace(prop, "-block-end", "-after", 1)
	case "inline-logical":
		return prefix + strings.Replace(prop, "-inline", "", 1)
	case "grid-row-align":
		return prefix + "grid-row-align"
	case "image-rendering":
		if prefix == "-ms-" {
			return "-ms-interpolation-mode"
		}
		return prefix + prop
	case "justify-content":
		if spec == "2009" {
			return fp + "box-pack"
		}
		if spec == "2012" {
			return fp + "flex-pack"
		}
		return fp + prop
	case "grid-rows-columns":
		if prefix == "-ms-" {
			return prefix + strings.Replace(prop, "template-", "", 1)
		}
		return prefix + prop
	case "grid-column-align":
		return prefix + "grid-column-align"
	case "print-color-adjust":
		if prefix == "-moz-" {
			return "color-adjust"
		}
		return prefix + "print-color-adjust"
	case "overscroll-behavior":
		return prefix + "scroll-chaining"
	}
	return prefix + prop
}

func (d *apDecl) normalize(prop string) string {
	switch d.kind {
	case "flex", "flex-grow":
		return "flex"
	case "order":
		return "order"
	case "grid-start":
		return strings.Replace(prop, "-start", "", 1)
	case "align-self", "grid-row-align":
		return "align-self"
	case "flex-basis":
		return "flex-basis"
	case "mask-border":
		return strings.Replace(d.name, "box-image", "border", 1)
	case "align-items":
		return "align-items"
	case "flex-shrink":
		return "flex-shrink"
	case "break-props":
		if strings.Contains(prop, "inside") {
			return "break-inside"
		}
		if strings.Contains(prop, "before") {
			return "break-before"
		}
		return "break-after"
	case "align-content":
		return "align-content"
	case "border-radius":
		if n, ok := borderRadiusToNormal[prop]; ok {
			return n
		}
		return prop
	case "block-logical":
		if strings.Contains(prop, "-before") {
			return strings.Replace(prop, "-before", "-block-start", 1)
		}
		return strings.Replace(prop, "-after", "-block-end", 1)
	case "inline-logical":
		return apRe(`(margin|padding|border)-(start|end)`).ReplaceAllString(prop, "${1}-inline-${2}")
	case "flex-direction":
		return "flex-direction"
	case "image-rendering":
		return "image-rendering"
	case "justify-content":
		return "justify-content"
	case "grid-rows-columns":
		return apRe(`^grid-(rows|columns)`).ReplaceAllString(prop, "grid-template-${1}")
	case "grid-column-align":
		return "justify-self"
	case "print-color-adjust":
		return "print-color-adjust"
	case "overscroll-behavior":
		return "overscroll-behavior"
	}
	return prop
}

func (d *apDecl) old(prop, prefix string) []string {
	if d.kind == "flex-direction" {
		spec, fp := flexSpec(prefix)
		if spec == "2009" {
			return []string{fp + "box-orient", fp + "box-direction"}
		}
	}
	return []string{d.prefixed(prop, prefix)}
}

var textDecorationBasic = []string{"none", "underline", "overline", "line-through", "blink", "inherit", "initial", "unset"}

func (d *apDecl) check(decl *Node) bool {
	v := decl.Value
	switch d.kind {
	case "filter":
		return !strings.Contains(strings.ToLower(v), "alpha(") && !strings.Contains(v, "DXImageTransform.Microsoft") && !strings.Contains(v, "data:image/svg+xml")
	case "animation":
		for _, w := range apRe(`\s+`).Split(v, -1) {
			l := strings.ToLower(w)
			if l == "reverse" || l == "alternate-reverse" {
				return false
			}
		}
		return true
	case "grid-start":
		return !strings.Contains(v, "/") && !strings.Contains(v, "span")
	case "align-self":
		return decl.Parent != nil && !someChild(decl.Parent, func(c *Node) bool { return c.Type == DeclNode && strings.HasPrefix(c.Prop, "grid-") })
	case "grid-row-align", "grid-column-align":
		return !strings.Contains(v, "flex-") && v != "baseline"
	case "image-rendering":
		return v == "pixelated"
	case "background-clip":
		return strings.ToLower(v) == "text"
	case "text-decoration":
		for _, w := range apRe(`\s+`).Split(v, -1) {
			if !containsStr(textDecorationBasic, w) {
				return true
			}
		}
		return false
	}
	return true
}

var (
	flexOldValues         = map[string]string{"auto": "1", "none": "0"}
	alignOldValues        = map[string]string{"flex-end": "end", "flex-start": "start"}
	alignContentOldValues = map[string]string{"flex-end": "end", "flex-start": "start", "space-around": "distribute", "space-between": "justify"}
)

func mapOr(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}

// set is Declaration#set and the hacks' overrides; nil means "do not add".
func (d *apDecl) set(decl *Node, prefix string) *Node {
	spec, _ := flexSpec(prefix)
	base := func() *Node { decl.Prop = d.prefixed(decl.Prop, prefix); return decl }
	switch d.kind {
	case "flex":
		if spec == "2009" {
			first := "undefined" // which autoprefixer writes for `flex: ;`
			if values := listSpace(decl.Value); len(values) > 0 {
				first = values[0]
			}
			decl.Value = mapOr(flexOldValues, first)
			return base()
		}
		if spec == "2012" {
			c := listSpace(decl.Value)
			if len(c) == 3 && c[2] == "0" {
				decl.Value = strings.Join(append(c[:2:2], "0px"), " ")
			}
		}
		return base()
	case "order":
		if spec == "2009" && apRe(`\d`).MatchString(decl.Value) {
			n, _ := parseInt(decl.Value, 0)
			decl.Value = jsmath.Format(n + 1) // NaN for calc(1 * -1)
		}
		return base()
	case "flex-wrap":
		if spec != "2009" {
			return base()
		}
		return nil
	case "align-self":
		if spec == "2012" {
			decl.Value = mapOr(alignOldValues, decl.Value)
			return base()
		}
		if spec == "final" {
			return base()
		}
		return nil
	case "flex-basis", "flex-shrink":
		if spec == "2012" || spec == "final" {
			return base()
		}
		return nil
	case "align-items":
		if spec == "2009" || spec == "2012" {
			decl.Value = mapOr(alignOldValues, decl.Value)
		}
		return base()
	case "user-select":
		if prefix == "-ms-" && decl.Value == "contain" {
			decl.Value = "element"
		}
		return base()
	case "break-props":
		if decl.Prop == "break-inside" && decl.Value == "avoid-column" || decl.Value == "avoid-page" {
			decl.Value = "avoid"
		}
		return base()
	case "border-image":
		decl.Value = apRe(`\s+fill(\s)`).ReplaceAllString(decl.Value, "${1}")
		// JS String#replace without g replaces only the first match.
		return base()
	case "align-content":
		if spec == "2012" {
			decl.Value = mapOr(alignContentOldValues, decl.Value)
			return base()
		}
		if spec == "final" {
			return base()
		}
		return nil
	case "transform-decl":
		decl = base()
		if prefix == "-ms-" {
			decl.Value = apRe(`(?i)rotatez`).ReplaceAllString(decl.Value, "rotate")
		}
		return decl
	case "image-rendering":
		if prefix != "-ms-" {
			return base()
		}
		decl.Prop, decl.Value = "-ms-interpolation-mode", "nearest-neighbor"
		return decl
	case "justify-content":
		if spec == "2009" || spec == "2012" {
			v := mapOr(alignContentOldValues, decl.Value)
			decl.Value = v
			if spec != "2009" || v != "distribute" {
				return base()
			}
		} else if spec == "final" {
			return base()
		}
		return nil
	case "background-size":
		v := strings.ToLower(decl.Value)
		if prefix == "-webkit-" && !strings.Contains(v, " ") && v != "contain" && v != "cover" {
			decl.Value = decl.Value + " " + decl.Value
		}
		return base()
	case "overscroll-behavior":
		if decl.Value == "auto" {
			decl.Value = "chained"
		} else if decl.Value == "none" || decl.Value == "contain" {
			decl.Value = "none"
		}
		return base()
	case "text-emphasis-position":
		if prefix == "-webkit-" {
			decl.Value = replaceFirstRe(apRe(`(?i)\s*(right|left)\s*`), decl.Value, "")
		}
		return base()
	case "text-decoration-skip-ink":
		if decl.Prop == "text-decoration-skip-ink" && decl.Value == "auto" {
			decl.Prop, decl.Value = prefix+"text-decoration-skip", "ink"
			return decl
		}
		return base()
	}
	return base()
}

// replaceFirstRe is JS String#replace with a non-global regexp.
func replaceFirstRe(re *regexp.Regexp, s, repl string) string {
	loc := re.FindStringSubmatchIndex(s)
	if loc == nil {
		return s
	}
	var dst []byte
	dst = re.ExpandString(dst, repl, s, loc)
	return s[:loc[0]] + string(dst) + s[loc[1]:]
}

func (d *apDecl) needCascade(decl *Node) bool {
	s := st(decl)
	if !s.cascade {
		s.cascade = strings.Contains(rawBefore(decl), "\n")
	}
	return s.cascade
}

func (d *apDecl) maxPrefixed(prefixes []string, decl *Node) int {
	s := st(decl)
	if s.max != 0 {
		return s.max
	}
	m := 0
	for _, pr := range prefixes {
		if l := len(removeNote(pr)); l > m {
			m = l
		}
	}
	s.max = m
	return m
}

func (d *apDecl) calcBefore(prefixes []string, decl *Node, prefix string) string {
	diff := d.maxPrefixed(prefixes, decl) - len(removeNote(prefix))
	before := rawBefore(decl)
	if diff > 0 {
		before += strings.Repeat(" ", diff)
	}
	return before
}

func (d *apDecl) isAlready(decl *Node, prefixed string) bool {
	f := func(o *Node) bool { return o.Prop == prefixed }
	return d.p.group(decl, -1, f) || d.p.group(decl, 1, f)
}

func (d *apDecl) otherPrefixes(value, prefix string) bool {
	for _, other := range d.p.d.allPrefixes {
		if other == prefix {
			continue
		}
		if strings.Contains(value, other) {
			return strings.Contains(replaceFirstRe(apRe(`var\([^)]+\)`), value, ""), other)
		}
	}
	return false
}

func (d *apDecl) setBefore(n *Node, before string) { n.Before, n.BeforeSet = before, true }

func (d *apDecl) defaultInsert(decl *Node, prefix string, prefixes []string) bool {
	cloned := d.set(apClone(decl), prefix)
	if cloned == nil {
		return false
	}
	if someChild(decl.Parent, func(c *Node) bool {
		return c.Type == DeclNode && c.Prop == cloned.Prop && c.Value == cloned.Value
	}) {
		return false
	}
	if d.needCascade(decl) {
		d.setBefore(cloned, d.calcBefore(prefixes, decl, prefix))
	}
	apInsertBefore(decl.Parent, decl, cloned)
	return true
}

var maskCompositeOld = map[string]string{"add": "source-over", "exclude": "xor", "intersect": "source-in", "subtract": "source-out"}

func (d *apDecl) insert(decl *Node, prefix string, prefixes []string) bool {
	switch d.kind {
	case "grid-end", "grid-area", "place-self", "grid-template", "grid-row-column", "grid-rows-columns", "grid-template-areas":
		if prefix == "-ms-" {
			noGridForIE(decl)
		}
	case "flex-flow", "flex-direction":
		spec, fp := flexSpec(prefix)
		if spec != "2009" {
			return d.defaultInsert(decl, fp, prefixes)
		}
		var orient, dir string
		v := decl.Value
		if d.kind == "flex-flow" {
			var values []string
			for _, x := range apRe(`\s+`).Split(v, -1) {
				if x != "wrap" && x != "nowrap" {
					values = append(values, x)
				}
			}
			if len(values) == 0 {
				return false
			}
			v = values[0]
		}
		if someChild(decl.Parent, func(c *Node) bool { return c.Prop == fp+"box-orient" || c.Prop == fp+"box-direction" }) {
			return false
		}
		if d.kind == "flex-direction" && (v == "inherit" || v == "initial" || v == "unset") {
			orient, dir = v, v
		} else {
			orient, dir = "vertical", "normal"
			if strings.Contains(v, "row") {
				orient = "horizontal"
			}
			if strings.Contains(v, "reverse") {
				dir = "reverse"
			}
		}
		for _, pv := range [][2]string{{fp + "box-orient", orient}, {fp + "box-direction", dir}} {
			c := apClone(decl)
			c.Prop, c.Value = pv[0], pv[1]
			if d.needCascade(decl) {
				d.setBefore(c, d.calcBefore(prefixes, decl, fp))
			}
			apInsertBefore(decl.Parent, decl, c)
		}
		return true
	case "mask-composite":
		return d.insertMaskComposite(decl, prefix, prefixes)
	case "user-select":
		if decl.Value == "all" && prefix == "-ms-" {
			return false
		} else if decl.Value == "contain" && (prefix == "-moz-" || prefix == "-webkit-") {
			return false
		}
	case "break-props":
		if decl.Prop == "break-inside" && (apRe(`(?i)region`).MatchString(decl.Value) || apRe(`(?i)page`).MatchString(decl.Value)) {
			return false
		}
	case "writing-mode":
		if prefix == "-ms-" {
			cloned := d.set(apClone(decl), prefix)
			if d.needCascade(decl) {
				d.setBefore(cloned, d.calcBefore(prefixes, decl, prefix))
			}
			direction := "ltr"
			for _, c := range decl.Parent.Nodes {
				if c.Prop == "direction" && (c.Value == "rtl" || c.Value == "ltr") {
					direction = c.Value
				}
			}
			ms := map[string]map[string]string{
				"ltr": {"horizontal-tb": "lr-tb", "vertical-lr": "tb-lr", "vertical-rl": "tb-rl"},
				"rtl": {"horizontal-tb": "rl-tb", "vertical-lr": "bt-lr", "vertical-rl": "bt-rl"},
			}
			cloned.Value = mapOr(ms[direction], decl.Value)
			apInsertBefore(decl.Parent, decl, cloned)
			return true
		}
	case "transform-decl":
		contain3d := false
		if decl.Prop != "transform-origin" {
			for _, f := range []string{"matrix3d", "translate3d", "translateZ", "scale3d", "scaleZ", "rotate3d", "rotateX", "rotateY", "perspective"} {
				if strings.Contains(decl.Value, f+"(") {
					contain3d = true
				}
			}
		}
		if prefix == "-ms-" {
			inKeyframes := false
			for p := decl.Parent; p != nil; p = p.Parent {
				if p.Type == AtRuleNode && p.Name == "keyframes" {
					inKeyframes = true
				}
			}
			if !contain3d && !inKeyframes {
				return d.defaultInsert(decl, prefix, prefixes)
			}
			return false
		} else if prefix == "-o-" {
			if !contain3d {
				return d.defaultInsert(decl, prefix, prefixes)
			}
			return false
		}
	}
	return d.defaultInsert(decl, prefix, prefixes)
}

func (d *apDecl) insertMaskComposite(decl *Node, prefix string, prefixes []string) bool {
	re := apRe(`(?i)\s+(add|exclude|intersect|subtract)\b\s*(,)`)
	isComposite := decl.Prop == "mask-composite"
	var values []string
	var locs [][]int
	if isComposite {
		values = strings.Split(decl.Value, ",")
	} else {
		// JS: /\s+(add|...)\b(?!\))\s*(?=[,])/gi; RE2 has no lookaround, so
		// match with the comma and check the "(?!\))" by hand.
		for _, m := range re.FindAllStringSubmatchIndex(decl.Value, -1) {
			word := decl.Value[m[2]:m[3]]
			if m[3] < len(decl.Value) && decl.Value[m[3]] == ')' {
				continue
			}
			locs = append(locs, []int{m[0], m[4]})
			values = append(values, decl.Value[m[0]:m[4]])
			_ = word
		}
	}
	var trimmed []string
	for _, v := range values {
		if t := jsTrim(v); t != "" {
			trimmed = append(trimmed, t)
		}
	}
	has := len(trimmed) > 0
	var compositeDecl *Node
	if has {
		compositeDecl = apClone(decl)
		var mapped []string
		for _, v := range trimmed {
			mapped = append(mapped, mapOr(maskCompositeOld, v))
		}
		compositeDecl.Value = strings.Join(mapped, ", ")
		if containsStr(trimmed, "intersect") {
			compositeDecl.Value += ", xor"
		}
		compositeDecl.Prop = prefix + "mask-composite"
	}
	if isComposite {
		if !has {
			return false
		}
		if d.needCascade(decl) {
			d.setBefore(compositeDecl, d.calcBefore(prefixes, decl, prefix))
		}
		apInsertBefore(decl.Parent, decl, compositeDecl)
		return true
	}
	cloned := apClone(decl)
	cloned.Prop = prefix + cloned.Prop
	if has {
		var b strings.Builder
		last := 0
		for _, l := range locs {
			b.WriteString(decl.Value[last:l[0]])
			last = l[1]
		}
		b.WriteString(decl.Value[last:])
		cloned.Value = b.String()
	}
	if d.needCascade(decl) {
		d.setBefore(cloned, d.calcBefore(prefixes, decl, prefix))
	}
	apInsertBefore(decl.Parent, decl, cloned)
	if !has {
		return true
	}
	if d.needCascade(decl) {
		d.setBefore(compositeDecl, d.calcBefore(prefixes, decl, prefix))
	}
	apInsertBefore(decl.Parent, decl, compositeDecl)
	return true
}

// add is Declaration#add.
func (d *apDecl) add(decl *Node, prefix string, prefixes []string) bool {
	prefixed := d.prefixed(decl.Prop, prefix)
	if d.isAlready(decl, prefixed) || d.otherPrefixes(decl.Value, prefix) {
		return false
	}
	return d.insert(decl, prefix, prefixes)
}

// baseProcess is Prefixer#process.
func (d *apDecl) baseProcess(decl *Node) []string {
	if !d.check(decl) {
		return nil
	}
	parent := d.p.parentPrefix(decl)
	var added []string
	for _, pr := range filterParent(d.prefixes, parent) {
		if d.add(decl, pr, append(append([]string{}, added...), pr)) {
			added = append(added, pr)
		}
	}
	return added
}

// process is Declaration#process.
func (d *apDecl) process(decl *Node) {
	if !d.needCascade(decl) {
		d.baseProcess(decl)
		return
	}
	prefixes := d.baseProcess(decl)
	if len(prefixes) == 0 {
		return
	}
	// restoreBefore
	lines := strings.Split(rawBefore(decl), "\n")
	min := lines[len(lines)-1]
	d.p.group(decl, -1, func(o *Node) bool {
		a := strings.Split(rawBefore(o), "\n")
		if l := a[len(a)-1]; len(l) < len(min) {
			min = l
		}
		return false
	})
	lines[len(lines)-1] = min
	d.setBefore(decl, strings.Join(lines, "\n"))
	d.setBefore(decl, d.calcBefore(prefixes, decl, ""))
}

// ---------------------------------------------------------------- values

// An apOldValue is a value with a prefix that no selected browser needs. A stylesheet
// has few of them, so the expressions for them are compiled when it has one.
type apOldValue struct {
	unprefixed, prefixed, str string
	re                        string // for apRe
}

func newOldValue(unprefixed, prefixed, str, re string) *apOldValue {
	return &apOldValue{unprefixed, prefixed, cmp.Or(str, prefixed), cmp.Or(re, utilsRegexp(regexp.QuoteMeta(prefixed)))}
}

func (o *apOldValue) check(value string) bool {
	return strings.Contains(value, o.str) && apRe(o.re).MatchString(value)
}

var apValueKinds = map[string]string{
	"linear-gradient": "gradient", "repeating-linear-gradient": "gradient", "radial-gradient": "gradient", "repeating-radial-gradient": "gradient",
	"max-content": "intrinsic", "min-content": "intrinsic", "fit-content": "intrinsic", "fill": "intrinsic", "fill-available": "intrinsic", "stretch": "intrinsic",
	"pixelated": "pixelated", "image-set": "image-set", "cross-fade": "cross-fade",
	"display-flex": "display-flex", "inline-flex": "display-flex",
	"display-grid": "display-grid", "inline-grid": "display-grid",
	"filter": "filter-value", "filter-function": "filter-value",
}

type apValue struct {
	p        *apPrefixes
	name     string
	kind     string
	prefixes []string
}

func newAPValue(p *apPrefixes, name string, prefixes []string) *apValue {
	v := &apValue{p: p, name: name, kind: apValueKinds[name], prefixes: prefixes}
	switch name {
	case "display-flex":
		v.name = "flex"
	case "display-grid":
		v.name = "grid"
	case "filter-function":
		v.name = "filter"
	}
	return v
}

func (v *apValue) regexp() *regexp.Regexp {
	if v.kind == "intrinsic" {
		return apRe(`(?i)(^|[\s,(])(` + regexp.QuoteMeta(v.name) + `($|[\s),]))`)
	}
	return apRe(utilsRegexp(regexp.QuoteMeta(v.name)))
}

func (v *apValue) isStretch() bool {
	return v.name == "stretch" || v.name == "fill" || v.name == "fill-available"
}

func (v *apValue) check(decl *Node) bool {
	if v.kind == "display-flex" || v.kind == "display-grid" {
		return decl.Prop == "display" && decl.Value == v.name
	}
	return strings.Contains(decl.Value, v.name) && v.regexp().MatchString(decl.Value)
}

func (v *apValue) displayFlexPrefixed(prefix string) string {
	spec, fp := flexSpec(prefix)
	value := "undefined" // JS: prefix + undefined
	switch spec {
	case "2009":
		value = "inline-box"
		if v.name == "flex" {
			value = "box"
		}
	case "2012":
		value = "inline-flexbox"
		if v.name == "flex" {
			value = "flexbox"
		}
	case "final":
		value = v.name
	}
	return fp + value
}

func (v *apValue) old(prefix string) *apOldValue {
	switch v.kind {
	case "gradient":
		if prefix == "-webkit-" {
			typ := "radial"
			switch v.name {
			case "linear-gradient":
				typ = "linear"
			case "repeating-linear-gradient":
				typ = "repeating-linear"
			case "repeating-radial-gradient":
				typ = "repeating-radial"
			}
			re := utilsRegexp(`-webkit-(` + typ + `-gradient|gradient\(\s*` + typ + `)`)
			return newOldValue(v.name, prefix+v.name, "-gradient", re)
		}
	case "intrinsic":
		prefixed := prefix + v.name
		if v.isStretch() {
			if prefix == "-moz-" {
				prefixed = "-moz-available"
			} else if prefix == "-webkit-" {
				prefixed = "-webkit-fill-available"
			}
		}
		return newOldValue(v.name, prefixed, "", `(?i)(^|[\s,(])(`+regexp.QuoteMeta(prefixed)+`($|[\s),]))`)
	case "pixelated":
		if prefix == "-webkit-" {
			return newOldValue(v.name, "-webkit-optimize-contrast", "", "")
		}
		if prefix == "-moz-" {
			return newOldValue(v.name, "-moz-crisp-edges", "", "")
		}
	case "display-flex":
		return newOldValue(v.name, v.displayFlexPrefixed(prefix), "", "")
	}
	return newOldValue(v.name, prefix+v.name, "", "")
}

// replace returns the value with the prefix applied. Gradients have their own
// gradients.
func (v *apValue) replace(s, prefix string) string {
	re := v.regexp()
	switch v.kind {
	case "intrinsic":
		if prefix == "-moz-" && v.isStretch() {
			return re.ReplaceAllString(s, "${1}-moz-available${3}")
		}
		if prefix == "-webkit-" && v.isStretch() {
			return re.ReplaceAllString(s, "${1}-webkit-fill-available${3}")
		}
	case "pixelated":
		if prefix == "-webkit-" {
			return re.ReplaceAllString(s, "${1}-webkit-optimize-contrast")
		}
		if prefix == "-moz-" {
			return re.ReplaceAllString(s, "${1}-moz-crisp-edges")
		}
	case "image-set":
		fixed := re.ReplaceAllString(s, "${1}"+prefix+"${2}")
		if prefix == "-webkit-" {
			fixed = apRe(`(?i)("[^"]+"|'[^']+')(\s+\d+\w)`).ReplaceAllString(fixed, "url(${1})${2}")
		}
		return fixed
	case "cross-fade":
		var parts []string
		for _, value := range listSpace(s) {
			if !strings.HasPrefix(value, v.name+"(") {
				parts = append(parts, value)
				continue
			}
			close := strings.LastIndex(value, ")")
			after := value[close+1:]
			args := value[len(v.name)+1 : close]
			if prefix == "-webkit-" {
				if m := apRe(`\d*.?\d+%?`).FindString(args); m != "" {
					args = jsTrim(args[len(m):])
					args += ", " + m
				} else {
					args += ", 0.5"
				}
			}
			parts = append(parts, prefix+v.name+"("+args+")"+after)
		}
		return strings.Join(parts, " ")
	case "display-flex":
		return v.displayFlexPrefixed(prefix)
	}
	return re.ReplaceAllString(s, "${1}"+prefix+"${2}")
}

func setValue(decl *Node, prefix, value string) {
	s := st(decl)
	for i := range s.values {
		if s.values[i].k == prefix {
			s.values[i].v = value
			return
		}
	}
	s.values = append(s.values, apKV{prefix, value})
}

func getValue(decl *Node, prefix string) (string, bool) {
	if decl.ap == nil {
		return "", false
	}
	for _, kv := range decl.ap.values {
		if kv.k == prefix {
			return kv.v, true
		}
	}
	return "", false
}

func (v *apValue) add(decl *Node, prefix string) {
	webkit := strings.HasPrefix(prefix, "-webkit-")
	switch prop := decl.Prop; v.kind {
	case "intrinsic":
		if strings.Contains(prop, "grid") && prefix != "-webkit-" {
			return
		}
	case "gradient":
		if (strings.Contains(prop, "mask") || prop == "list-style" || prop == "list-style-image" || prop == "content") && !webkit {
			return
		}
	}
	value, ok := getValue(decl, prefix)
	if !ok || value == "" {
		value = decl.source(decl.Value)
	}
	for {
		before := value
		if v.kind != "gradient" {
			value = v.replace(value, prefix)
		} else if value, ok = v.gradients(value, prefix); !ok {
			return
		}
		if value == before {
			break
		}
	}
	setValue(decl, prefix, value)
}

func (v *apValue) process(decl *Node) {
	if !v.check(decl) {
		return
	}
	parent := v.p.parentPrefix(decl)
	for _, pr := range filterParent(v.prefixes, parent) {
		v.add(decl, pr)
	}
}

// valueSave is Value.save.
func valueSave(p *apPrefixes, decl *Node) {
	if decl.ap == nil {
		return
	}
	for _, kv := range append([]apKV(nil), decl.ap.values...) {
		prefix, value := kv.k, kv.v
		if value == decl.Value {
			continue
		}
		propPrefix := vendorPrefix(decl.Prop)
		if propPrefix == "-pie-" {
			continue
		}
		if propPrefix == prefix {
			decl.Value = value
			continue
		}
		prefixed := p.prefixed(decl.Prop, prefix)
		rule := decl.Parent
		if someChild(rule, func(c *Node) bool { return c.Type == DeclNode && c.Prop == prefixed }) {
			continue
		}
		space := apRe(`\s+`)
		trimmed := replaceFirstRe(space, value, " ")
		if someChild(rule, func(c *Node) bool {
			return c.Type == DeclNode && c.Prop == decl.Prop && replaceFirstRe(space, c.Value, " ") == trimmed
		}) {
			continue
		}
		cloned := apClone(decl)
		cloned.Value = value
		apInsertBefore(rule, decl, cloned)
	}
}

// ---------------------------------------------------------------- selectors

type apSelector struct {
	p        *apPrefixes
	name     string
	kind     string
	prefixes []string
}

var apSelectorKinds = map[string]string{":autofill": "autofill", ":fullscreen": "fullscreen", "::placeholder": "placeholder",
	":placeholder-shown": "placeholder-shown", "::file-selector-button": "file-selector-button"}

func newAPSelector(p *apPrefixes, name string, prefixes []string) *apSelector {
	s := &apSelector{p: p, name: name, kind: apSelectorKinds[name], prefixes: prefixes}
	if prefixes != nil && (s.kind == "autofill" || s.kind == "file-selector-button") {
		var m []string
		for range prefixes {
			m = append(m, "-webkit-")
		}
		s.prefixes = uniqStrings(m)
	}
	return s
}

func (s *apSelector) possible() []string {
	if s.kind == "placeholder" {
		return append(append([]string{}, s.p.d.allPrefixes...), "-moz- old", "-ms- old")
	}
	return s.p.d.allPrefixes
}

func (s *apSelector) prefixedName(prefix string) string {
	switch s.kind {
	case "fullscreen":
		if prefix == "-webkit-" {
			return ":-webkit-full-screen"
		}
		if prefix == "-moz-" {
			return ":-moz-full-screen"
		}
		return ":" + prefix + "fullscreen"
	case "placeholder":
		switch prefix {
		case "-webkit-":
			return "::-webkit-input-placeholder"
		case "-ms-":
			return "::-ms-input-placeholder"
		case "-ms- old":
			return ":-ms-input-placeholder"
		case "-moz- old":
			return ":-moz-placeholder"
		}
		return "::" + prefix + "placeholder"
	case "placeholder-shown":
		if prefix == "-ms-" {
			return ":-ms-input-placeholder"
		}
		return ":" + prefix + "placeholder-shown"
	case "file-selector-button":
		if prefix == "-webkit-" {
			return "::-webkit-file-upload-button"
		}
		return "::" + prefix + "file-selector-button"
	case "autofill":
		if prefix == "-webkit-" {
			return ":-webkit-autofill"
		}
		return ":" + prefix + "autofill"
	}
	i := 0
	for i < len(s.name) && !isWordByte(s.name[i]) {
		i++
	}
	return s.name[:i] + prefix + s.name[i:]
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (s *apSelector) regexp(name string) *regexp.Regexp {
	return apRe(`(?i)(^|[^:"'=])` + regexp.QuoteMeta(name))
}

// in says if a selector has the name of s, with or without a prefix.
func (s *apSelector) in(selector, name string) bool {
	return strings.Contains(selector, name) && s.regexp(name).MatchString(selector)
}

func (s *apSelector) replace(selector, prefix string) string {
	return s.regexp(s.name).ReplaceAllString(selector, "${1}"+strings.ReplaceAll(s.prefixedName(prefix), "$", "$$"))
}

func (s *apSelector) check(rule *Node) bool { return s.in(rule.Selector, s.name) }

func (s *apSelector) prefixeds(rule *Node) []apKV {
	stt := st(rule)
	if stt.prefixeds != nil {
		if v, ok := stt.prefixeds[s.name]; ok {
			return v
		}
	} else {
		stt.prefixeds = map[string][]apKV{}
	}
	var out []apKV
	if strings.Contains(rule.Selector, ",") {
		var toProcess []string
		for _, el := range listComma(rule.Selector) {
			if strings.Contains(el, s.name) {
				toProcess = append(toProcess, el)
			}
		}
		for _, pr := range s.possible() {
			var parts []string
			for _, el := range toProcess {
				parts = append(parts, s.replace(el, pr))
			}
			out = append(out, apKV{pr, strings.Join(parts, ", ")})
		}
	} else {
		for _, pr := range s.possible() {
			out = append(out, apKV{pr, s.replace(rule.Selector, pr)})
		}
	}
	stt.prefixeds[s.name] = out
	return out
}

func (s *apSelector) already(rule *Node, prefixeds []apKV, prefix string) bool {
	parent := rule.Parent
	for i := parent.Index(rule) - 1; i >= 0; i-- {
		before := parent.Nodes[i]
		if before.Type != RuleNode {
			return false
		}
		some := false
		for _, kv := range prefixeds {
			if before.Selector == kv.v {
				if prefix == kv.k {
					return true
				}
				some = true
				break
			}
		}
		if !some {
			return false
		}
	}
	return false
}

func (s *apSelector) add(rule *Node, prefix string) {
	prefixeds := s.prefixeds(rule)
	if s.already(rule, prefixeds, prefix) {
		return
	}
	var sel string
	for _, kv := range prefixeds {
		if kv.k == prefix {
			sel = kv.v
		}
	}
	cloned := apClone(rule)
	cloned.Selector = sel
	apInsertBefore(rule.Parent, rule, cloned)
}

func (s *apSelector) process(rule *Node) {
	if !s.check(rule) {
		return
	}
	parent := s.p.parentPrefix(rule)
	for _, pr := range filterParent(s.prefixes, parent) {
		s.add(rule, pr)
	}
}

// An apOldSelector is a selector with a prefix that no selected browser needs.
type apOldSelector struct {
	*apSelector
	prefix, prefixed string
}

func (s *apSelector) old(prefix string) *apOldSelector {
	return &apOldSelector{s, prefix, s.prefixedName(prefix)}
}

func (o *apOldSelector) check(rule *Node) bool {
	return o.in(rule.Selector, o.prefixed) && !o.isHack(rule)
}

func (o *apOldSelector) isHack(rule *Node) bool {
	rules := rule.Parent.Nodes
	for i := rule.Parent.Index(rule) + 1; i < len(rules); i++ {
		before := rules[i].Selector
		if rules[i].Type != RuleNode || before == "" {
			return true
		}
		if o.in(before, o.name) {
			return false
		}
		if !slices.ContainsFunc(o.possible(), func(prefix string) bool { return o.in(before, o.prefixedName(prefix)) }) {
			return true
		}
	}
	return true
}

// ---------------------------------------------------------------- at-rules

type apAtRule struct {
	p        *apPrefixes
	name     string
	prefixes []string
}

func (a *apAtRule) process(rule *Node) {
	parent := a.p.parentPrefix(rule)
	for _, pr := range a.prefixes {
		if parent != "" && parent != pr {
			continue
		}
		prefixed := pr + rule.Name
		if someChild(rule.Parent, func(c *Node) bool {
			return c.Type == AtRuleNode && c.Name == prefixed && c.Params == rule.Params
		}) {
			continue
		}
		cloned := apClone(rule)
		cloned.Name = prefixed
		apInsertBefore(rule.Parent, rule, cloned)
	}
}

type apResolution struct {
	p        *apPrefixes
	name     string
	prefixes []string
	bad      []string
}

func resolutionPrefixName(prefix, name string) string {
	if prefix == "-moz-" {
		return name + "--moz-device-pixel-ratio"
	}
	return prefix + name + "-device-pixel-ratio"
}

var commaSpaceRe = lazyregexp.New(jsRe(`,\s*`))

func editList(value string, cb func(origin []string) []string) string {
	changed := cb(listComma(value))
	join := commaSpaceRe.FindString(value)
	if join == "" {
		join = ", "
	}
	return strings.Join(changed, join)
}

func (r *apResolution) clean(rule *Node) {
	if r.bad == nil {
		for _, pr := range r.prefixes {
			r.bad = append(r.bad, resolutionPrefixName(pr, "min"), resolutionPrefixName(pr, "max"))
		}
	}
	rule.Params = editList(rule.Params, func(qs []string) []string {
		var out []string
		for _, q := range qs {
			ok := true
			for _, b := range r.bad {
				if strings.Contains(q, b) {
					ok = false
				}
			}
			if ok {
				out = append(out, q)
			}
		}
		return out
	})
}

func (r *apResolution) process(rule *Node) {
	parent := r.p.parentPrefix(rule)
	prefixes := r.prefixes
	if parent != "" {
		prefixes = []string{parent}
	}
	re := apRe(`(?i)(min|max)-resolution\s*:\s*\d*\.?\d+(dppx|dpcm|dpi|x)`)
	split := apRe(`(?i)(min|max)-resolution(\s*:\s*)(\d*\.?\d+)(dppx|dpcm|dpi|x)`)
	rule.Params = editList(rule.Params, func(origin []string) []string {
		var out []string
		for _, q := range origin {
			if !strings.Contains(q, "min-resolution") && !strings.Contains(q, "max-resolution") {
				out = append(out, q)
				continue
			}
			for _, pr := range prefixes {
				out = append(out, re.ReplaceAllStringFunc(q, func(str string) string {
					m := split.FindStringSubmatch(str)
					f := fracParse(m[3])
					switch m[4] {
					case "dpi":
						f = f.div(fracInt(96))
					case "dpcm":
						f = f.mul(fracNumber(2.54)).div(fracInt(96))
					}
					f = f.simplify()
					// JS: prefixName + colon + value calls Fraction#valueOf.
					val := jsmath.Format(f.value())
					if pr == "-o-" {
						val = strconv.FormatInt(f.n, 10) + "/" + strconv.FormatInt(f.d, 10)
					}
					return resolutionPrefixName(pr, m[1]) + m[2] + val
				}))
			}
			out = append(out, q)
		}
		return uniqStrings(out)
	})
}

// ---------------------------------------------------------------- @supports

// brackets.js: nested slices of strings and sub-lists.
type brNode struct {
	str  string
	list []*brNode
	isL  bool
}

// brParse reads the parameters of an @supports rule.
func brParse(rule *Node) []*brNode {
	s := rule.Params
	cur := &brNode{isL: true, list: []*brNode{{}}}
	stack := []*brNode{cur}
	from := 0 // the start of the last string
	for i := range len(s) {
		if s[i] != '(' && s[i] != ')' {
			continue
		}
		cur.list[len(cur.list)-1].str = s[from:i]
		from = i + 1
		if s[i] == '(' {
			next := &brNode{isL: true, list: []*brNode{{}}}
			cur.list = append(cur.list, next)
			if stack = append(stack, next); len(stack) > 1+maxBrackets {
				tooManyBrackets(s)
			}
			cur = next
			continue
		}
		if stack = stack[:len(stack)-1]; len(stack) == 0 {
			rule.fail("There is a closing bracket too many in \"@supports %s\"", s)
		}
		cur = stack[len(stack)-1]
		cur.list = append(cur.list, &brNode{})
	}
	cur.list[len(cur.list)-1].str = s[from:]
	return stack[0].list
}

func brStringify(ast []*brNode) string {
	var b strings.Builder
	for _, i := range ast {
		if i.isL {
			b.WriteString("(" + brStringify(i.list) + ")")
		} else {
			b.WriteString(i.str)
		}
	}
	return b.String()
}

type apSupports struct {
	all  *apPrefixes
	rule *Node // the one that process works on
}

func (s *apSupports) prefixer() *apPrefixes {
	if s.all.supportsP == nil {
		selected := make([]bool, len(s.all.selected))
		for _, some := range s.all.d.featureQueries {
			for _, v := range some.versions {
				selected[v.index] = s.all.selected[v.index]
			}
		}
		s.all.supportsP = s.all.d.prefixesFor(selected)
	}
	return s.all.supportsP
}

func (s *apSupports) parse(str string) (string, string) {
	parts := strings.Split(str, ":")
	prop, value := parts[0], ""
	if len(parts) > 1 {
		value = parts[1]
	}
	return jsTrim(prop), jsTrim(value)
}

func (s *apSupports) isProp(n *brNode) bool {
	return n.isL && len(n.list) == 1 && !n.list[0].isL
}

func (s *apSupports) disabled(prop, value string) bool {
	if prop == "display" && strings.Contains(value, "grid") {
		return true
	}
	if strings.Contains(prop, "grid") || prop == "justify-items" {
		return true
	}
	return false
}

func (s *apSupports) prefixed(str string) []*Node {
	prop, value := s.parse(str)
	if prop == "" {
		s.rule.fail("There is no property in \"(%s)\" of @supports", str) // the original stops here too
	}
	rule := &Node{Type: RuleNode, Selector: "a"}
	decl := &Node{Type: DeclNode, Prop: prop, Value: value, BeforeSet: true}
	rule.Append(decl)
	if s.disabled(prop, value) {
		return rule.Nodes
	}
	px := s.prefixer()
	if d := px.addDecl[prop]; d != nil && d.prefixes != nil {
		d.process(decl)
	}
	// JS: for (let decl of rule.nodes) over the live array, with
	// values("add", rule.first.prop) read on each pass.
	for i := 0; i < len(rule.Nodes); i++ {
		n := rule.Nodes[i]
		for _, v := range px.addValuesFor(rule.Nodes[0].Prop) {
			v.process(n)
		}
		valueSave(s.all, n)
	}
	return rule.Nodes
}

func (s *apSupports) normalize(nodes []*brNode) []*brNode {
	var f []*brNode
	for _, n := range nodes {
		if !n.isL && n.str == "" {
			continue
		}
		f = append(f, n)
	}
	if len(f) > 0 && !f[0].isL {
		first := jsTrim(f[0].str)
		if strings.Contains(first, ":") || first == "selector" || first == "not selector" {
			return []*brNode{{str: brStringify(f)}}
		}
	}
	for i, n := range f {
		if n.isL {
			f[i] = &brNode{isL: true, list: s.normalize(n.list)}
		}
	}
	return f
}

func (s *apSupports) toRemove(str, all string) bool {
	prop, value := s.parse(str)
	unprefixed := s.all.unprefixed(prop)
	cleaner := s.all.cleaner()
	// !isHack(all, unprefixed): the unprefixed property also appears in the query
	if cleaner.rmFlag[prop] && apRe(`(\(|\s)`+regexp.QuoteMeta(unprefixed)+`:`).MatchString(all) {
		return true
	}
	for _, c := range cleaner.rmValuesFor(unprefixed) {
		if c.check(value) {
			return true
		}
	}
	return false
}

func (s *apSupports) isNot(n *brNode) bool {
	return n != nil && !n.isL && apRe(`(?i)not\s*`).MatchString(n.str)
}

func (s *apSupports) isOr(n *brNode) bool {
	return n != nil && !n.isL && apRe(`(?i)\s*or\s*`).MatchString(n.str)
}

func (s *apSupports) remove(nodes []*brNode, all string) []*brNode {
	at := func(i int) *brNode {
		if i < 0 || i >= len(nodes) {
			return nil
		}
		return nodes[i]
	}
	i := 0
	for i < len(nodes) {
		if !s.isNot(at(i-1)) && s.isProp(nodes[i]) && s.isOr(at(i+1)) {
			if s.toRemove(nodes[i].list[0].str, all) {
				nodes = append(nodes[:i], nodes[i+2:]...)
				continue
			}
			i += 2
			continue
		}
		if nodes[i].isL {
			nodes[i] = &brNode{isL: true, list: s.remove(nodes[i].list, all)}
		}
		i++
	}
	return nodes
}

func (s *apSupports) add(nodes []*brNode) []*brNode {
	out := make([]*brNode, len(nodes))
	for i, n := range nodes {
		switch {
		case s.isProp(n):
			pref := s.prefixed(n.list[0].str)
			if len(pref) > 1 {
				conv := []*brNode{{str: ""}}
				for _, d := range pref {
					conv = append(conv, &brNode{isL: true, list: []*brNode{{str: d.Prop + ": " + d.Value}}}, &brNode{str: " or "})
				}
				conv[len(conv)-1] = &brNode{str: ""}
				out[i] = &brNode{isL: true, list: conv}
			} else {
				out[i] = n
			}
		case n.isL:
			out[i] = &brNode{isL: true, list: s.add(n.list)}
		default:
			out[i] = n
		}
	}
	return out
}

func (s *apSupports) cleanBrackets(nodes []*brNode) []*brNode {
	out := make([]*brNode, len(nodes))
	for i, n := range nodes {
		if !n.isL {
			out[i] = n
			continue
		}
		if len(n.list) == 1 && n.list[0].isL {
			out[i] = &brNode{isL: true, list: s.cleanBrackets(n.list[0].list)}
			continue
		}
		out[i] = &brNode{isL: true, list: s.cleanBrackets(n.list)}
	}
	return out
}

func (s *apSupports) process(rule *Node) {
	s.rule = rule
	ast := brParse(rule)
	ast = s.normalize(ast)
	ast = s.remove(ast, rule.Params)
	ast = s.add(ast)
	ast = s.cleanBrackets(ast)
	rule.Params = brStringify(ast)
}

// ---------------------------------------------------------------- transition

type apTransition struct{ p *apPrefixes }

type vpParam struct{ nodes []*vpNode }

func (t *apTransition) parse(value string) []*vpParam {
	var out []*vpParam
	cur := &vpParam{}
	for _, n := range vpParse(value) {
		cur.nodes = append(cur.nodes, n)
		if n.typ == "div" && n.value == "," {
			out = append(out, cur)
			cur = &vpParam{}
		}
	}
	out = append(out, cur)
	var f []*vpParam
	for _, p := range out {
		if len(p.nodes) > 0 {
			f = append(f, p)
		}
	}
	return f
}

func (t *apTransition) findProp(param *vpParam) string {
	prop := param.nodes[0].value
	if len(prop) > 0 && prop[0] >= '0' && prop[0] <= '9' {
		for i, tok := range param.nodes {
			if i != 0 && tok.typ == "word" {
				return tok.value
			}
		}
	}
	return prop
}

func (t *apTransition) div(params []*vpParam) *vpNode {
	for _, p := range params {
		for _, n := range p.nodes {
			if n.typ == "div" && n.value == "," {
				return n
			}
		}
	}
	return &vpNode{typ: "div", value: ",", after: " "}
}

// stringify mutates params like the JS (it appends dividers to them).
func (t *apTransition) stringify(params []*vpParam) string {
	if len(params) == 0 {
		return ""
	}
	var nodes []*vpNode
	for _, p := range params {
		if p.nodes[len(p.nodes)-1].typ != "div" {
			p.nodes = append(p.nodes, t.div(params))
		}
		nodes = append(nodes, p.nodes...)
	}
	if nodes[0].typ == "div" {
		nodes = nodes[1:]
	}
	if len(nodes) > 0 && nodes[len(nodes)-1].typ == "div" {
		nodes = nodes[:len(nodes)-1]
	}
	return vpStringify(nodes)
}

func (t *apTransition) cleanFromUnprefixed(params []*vpParam, prefix string) []*vpParam {
	var remove []string
	for _, p := range params {
		if prop := t.findProp(p); strings.HasPrefix(prop, prefix) {
			remove = append(remove, t.p.unprefixed(prop))
		}
	}
	var out []*vpParam
	for _, p := range params {
		prop := t.findProp(p)
		vp := vendorPrefix(prop)
		if !containsStr(remove, prop) && (vp == prefix || vp == "") {
			out = append(out, p)
		}
	}
	return out
}

func (t *apTransition) cleanOtherPrefixes(params []*vpParam, prefix string) []*vpParam {
	var out []*vpParam
	for _, p := range params {
		if c := vendorPrefix(t.findProp(p)); c == "" || c == prefix {
			out = append(out, p)
		}
	}
	return out
}

func (t *apTransition) clone(origin, name string, param *vpParam) *vpParam {
	res := &vpParam{}
	changed := false
	for _, n := range param.nodes {
		if !changed && n.typ == "word" && n.value == origin {
			res.nodes = append(res.nodes, &vpNode{typ: "word", value: name})
			changed = true
		} else {
			res.nodes = append(res.nodes, n)
		}
	}
	return res
}

func (t *apTransition) already(decl *Node, prop, value string) bool {
	return someChild(decl.Parent, func(c *Node) bool { return c.Type == DeclNode && c.Prop == prop && c.Value == value })
}

func (t *apTransition) cloneBefore(decl *Node, prop, value string) {
	if !t.already(decl, prop, value) {
		c := decl.Clone()
		c.Prop, c.Value = prop, value
		apInsertBefore(decl.Parent, decl, c)
	}
}

func (t *apTransition) ruleVendorPrefixes(decl *Node) []string {
	parent := decl.Parent
	if parent.Type != RuleNode || !strings.Contains(parent.Selector, ":-") {
		return nil
	}
	var out []string
	for _, s := range t.p.d.allPrefixes {
		if strings.Contains(parent.Selector, ":"+s) {
			out = append(out, s)
		}
	}
	return out
}

func (t *apTransition) add(decl *Node) {
	vendorPrefixes := t.ruleVendorPrefixes(decl)
	declPrefixes := vendorPrefixes
	if declPrefixes == nil {
		if a := t.p.addDecl[decl.Prop]; a != nil && a.prefixes != nil {
			declPrefixes = a.prefixes
		}
	}
	params := t.parse(decl.Value)
	var names []string
	for _, p := range params {
		names = append(names, t.findProp(p))
	}
	for _, n := range names {
		if strings.HasPrefix(n, "-") {
			return
		}
	}
	var added []*vpParam
	for _, param := range params {
		prop := t.findProp(param)
		if strings.HasPrefix(prop, "-") {
			continue
		}
		prefixer := t.p.addDecl[prop]
		if prefixer == nil || prefixer.prefixes == nil {
			continue
		}
		for _, prefix := range prefixer.prefixes {
			if vendorPrefixes != nil {
				ok := false
				for _, vp := range vendorPrefixes {
					if strings.Contains(prefix, vp) {
						ok = true
					}
				}
				if !ok {
					continue
				}
			}
			prefixed := t.p.prefixed(prop, prefix)
			if prefixed != "-ms-transform" && !containsStr(names, prefixed) {
				added = append(added, t.clone(prop, prefixed, param))
			}
		}
	}
	params = append(params, added...)
	value := t.stringify(params)
	webkitClean := t.stringify(t.cleanFromUnprefixed(params, "-webkit-"))
	if containsStr(declPrefixes, "-webkit-") {
		t.cloneBefore(decl, "-webkit-"+decl.Prop, webkitClean)
	}
	t.cloneBefore(decl, decl.Prop, webkitClean)
	if containsStr(declPrefixes, "-o-") {
		t.cloneBefore(decl, "-o-"+decl.Prop, t.stringify(t.cleanFromUnprefixed(params, "-o-")))
	}
	for _, prefix := range declPrefixes {
		if prefix != "-webkit-" && prefix != "-o-" {
			t.cloneBefore(decl, prefix+decl.Prop, t.stringify(t.cleanOtherPrefixes(params, prefix)))
		}
	}
	if value != decl.Value && !t.already(decl, decl.Prop, value) {
		c := decl.Clone()
		apInsertBefore(decl.Parent, decl, c)
		decl.Value = value
	}
}

func (t *apTransition) remove(decl *Node) {
	var params []*vpParam
	for _, p := range t.parse(decl.Value) {
		if !t.p.rmFlag[t.findProp(p)] {
			params = append(params, p)
		}
	}
	value := t.stringify(params)
	if decl.Value == value {
		return
	}
	if len(params) == 0 {
		decl.Remove()
		return
	}
	double := someChild(decl.Parent, func(c *Node) bool { return c.Type == DeclNode && c.Prop == decl.Prop && c.Value == value })
	smaller := someChild(decl.Parent, func(c *Node) bool {
		return c != decl && c.Type == DeclNode && c.Prop == decl.Prop && len(c.Value) > len(value)
	})
	if double || smaller {
		decl.Remove()
		return
	}
	decl.Value = value
}

// ---------------------------------------------------------------- processor

var (
	ignoreNextRe = lazyregexp.New(jsRe(`(?i)(!\s*)?autoprefixer:\s*ignore\s+next`))
	controlRe    = lazyregexp.New(jsRe(`(?i)(!\s*)?autoprefixer:\s*(off|on)`))
	gridRe       = lazyregexp.New(jsRe(`(?i)(!\s*)?autoprefixer\s*grid:\s*(on|off|(no-)?autoplace)`))
)

// aboutPrefixes reports whether a comment can match one of these, which few do.
func aboutPrefixes(comment string) bool {
	return strings.Contains(strings.ToLower(comment), "autoprefixer")
}

type apProcessor struct{ p *apPrefixes }

func prevNode(n *Node) *Node {
	if n.Parent == nil {
		return nil
	}
	i := n.Parent.Index(n)
	if i <= 0 {
		return nil
	}
	return n.Parent.Nodes[i-1]
}

func (pr *apProcessor) disabled(n *Node) bool {
	if n == nil {
		return false
	}
	s := st(n)
	if s.disabledSet {
		return s.disabled
	}
	if n.Parent != nil {
		if p := prevNode(n); p != nil && p.Type == CommentNode && aboutPrefixes(p.Text) && ignoreNextRe.MatchString(p.Text) {
			s.disabledSet, s.disabled, s.selfDisabled = true, true, true
			return true
		}
	}
	value, valueSet := false, false
	if len(n.Nodes) > 0 || n.Type == RuleNode || (n.Type == AtRuleNode && n.HasBody) || n.Type == RootNode {
		status, statusSet := false, false
		for _, c := range n.Nodes {
			if c.Type != CommentNode || !aboutPrefixes(c.Text) {
				continue
			}
			if controlRe.MatchString(c.Text) && !statusSet {
				status, statusSet = apRe(`(?i)on`).MatchString(c.Text), true
			}
		}
		if statusSet {
			value, valueSet = !status, true
		}
	}
	if !valueSet {
		if n.Parent != nil {
			pd := pr.disabled(n.Parent)
			if n.Parent.ap != nil && n.Parent.ap.selfDisabled {
				value = false
			} else {
				value = pd
			}
		} else {
			value = false
		}
	}
	s.disabledSet, s.disabled = true, value
	return value
}

// gridArea returns the first grid-area for which autoprefixer's insertAreas could
// have something to do, or nil.
func gridArea(root *Node) *Node {
	var area *Node
	template := false
	apWalk(root, func(n *Node) {
		if n.Type == DeclNode {
			template = template || strings.HasSuffix(n.Prop, "grid-template") || strings.HasSuffix(n.Prop, "grid-template-areas")
			if area == nil && n.Prop == "grid-area" {
				area = n
			}
		}
	})
	if !template {
		return nil
	}
	return area
}

func noGridForIE(decl *Node) {
	decl.fail("go4wind can't write %s for Internet Explorer, which \"autoprefixer grid\" asks for. No other browser needs it, so take that comment out", decl.Prop)
}

func (pr *apProcessor) gridStatus(n *Node) string {
	if n == nil {
		return "false"
	}
	s := st(n)
	if s.gridSet {
		return s.grid
	}
	value := ""
	if len(n.Nodes) > 0 || n.Type == RuleNode || (n.Type == AtRuleNode && n.HasBody) || n.Type == RootNode {
		status := ""
		for _, c := range n.Nodes {
			if c.Type != CommentNode || !aboutPrefixes(c.Text) || !gridRe.MatchString(c.Text) || status != "" {
				continue
			}
			switch {
			case apRe(`(?i):\s*autoplace`).MatchString(c.Text):
				status = "autoplace"
			case apRe(`(?i)no-autoplace`).MatchString(c.Text):
				status = "true"
			case apRe(`(?i)on`).MatchString(c.Text):
				status = "true"
			default:
				status = "false"
			}
		}
		value = status
	}
	if n.Type == AtRuleNode && n.Name == "supports" && strings.Contains(n.Params, "grid") && strings.Contains(n.Params, "auto") {
		value = "false"
	}
	if value == "" {
		if n.Parent != nil {
			pg := pr.gridStatus(n.Parent)
			if n.Parent.ap != nil && n.Parent.ap.selfDisabled {
				value = "false"
			} else {
				value = pg
			}
		} else if env, ok := os.LookupEnv("AUTOPREFIXER_GRID"); ok {
			value = "true"
			if env == "autoplace" {
				value = "autoplace"
			}
		} else {
			value = "false"
		}
	}
	s.gridSet, s.grid = true, value
	return value
}

func (pr *apProcessor) disabledDecl(n *Node) bool {
	if n.Type == DeclNode && pr.gridStatus(n) == "false" {
		if strings.Contains(n.Prop, "grid") || n.Prop == "justify-items" {
			return true
		}
	}
	return pr.disabled(n)
}

func (pr *apProcessor) disabledValue(n *Node) bool {
	if pr.gridStatus(n) == "false" && n.Type == DeclNode && n.Prop == "display" && strings.Contains(n.Value, "grid") {
		return true
	}
	if n.Type == DeclNode && n.Prop == "content" {
		return true
	}
	return pr.disabled(n)
}

func (pr *apProcessor) displayType(decl *Node) string {
	for _, c := range decl.Parent.Nodes {
		if c.Prop != "display" {
			continue
		}
		if strings.Contains(c.Value, "flex") {
			return "flex"
		}
		if strings.Contains(c.Value, "grid") {
			return "grid"
		}
	}
	return ""
}

func (pr *apProcessor) add(root *Node) {
	p := pr.p
	supports := &apSupports{all: p}
	apWalk(root, func(n *Node) {
		if n.Type != AtRuleNode {
			return
		}
		switch {
		case n.Name == "keyframes":
			if !pr.disabled(n) && p.addAt["@keyframes"] != nil {
				p.addAt["@keyframes"].process(n)
			}
		case n.Name == "viewport":
			if !pr.disabled(n) && p.addAt["@viewport"] != nil {
				p.addAt["@viewport"].process(n)
			}
		case n.Name == "supports":
			if !pr.disabled(n) {
				supports.process(n)
			}
		case n.Name == "media" && strings.Contains(n.Params, "-resolution"):
			if !pr.disabled(n) && p.addRes != nil {
				p.addRes.process(n)
			}
		}
	})
	apWalk(root, func(n *Node) {
		if n.Type != RuleNode || pr.disabled(n) {
			return
		}
		for _, s := range p.addSel {
			s.process(n)
		}
	})
	gridOn := pr.gridStatus(root) != "false" && p.addDecl["grid-area"] != nil && p.addDecl["grid-area"].prefixes != nil
	transition := &apTransition{p: p}
	apWalk(root, func(decl *Node) {
		if decl.Type != DeclNode || pr.disabledDecl(decl) {
			return
		}
		prop, value := decl.Prop, decl.Value
		switch {
		case prop == "color-adjust":
		case prop == "grid-row-span", prop == "grid-column-span":
			return
		case prop == "display" && value == "box":
			return
		case prop == "text-emphasis-position":
		case prop == "text-decoration-skip" && value == "ink":
		default:
			if gridOn && pr.gridStatus(decl) != "false" {
				insideGrid := someChild(decl.Parent, func(c *Node) bool {
					if c.Type != DeclNode {
						return false
					}
					return c.Prop == "display" && apRe(`(inline-)?grid`).MatchString(c.Value) ||
						strings.HasPrefix(c.Prop, "grid-template") || apRe(`^grid-([A-z]+-)?gap`).MatchString(c.Prop)
				})
				switch {
				case apRe(`^(align|justify|place)-items$`).MatchString(prop) && insideGrid:
				case apRe(`^(align|justify|place)-content$`).MatchString(prop) && insideGrid:
				case prop == "display" && value == "contents":
					return
				case prop == "grid-gap":
				case prop == "grid-auto-columns", prop == "grid-auto-rows", prop == "grid-auto-flow":
					return
				case strings.Contains(value, "auto-fit"), strings.Contains(value, "auto-fill"):
					return
				}
			}
		}
		switch prop {
		case "transition", "transition-property":
			transition.add(decl)
		case "align-self":
			if pr.displayType(decl) != "grid" {
				if a := p.addDecl["align-self"]; a != nil && a.prefixes != nil {
					a.process(decl)
				}
			}
			if pr.gridStatus(decl) != "false" {
				if a := p.addDecl["grid-row-align"]; a != nil && a.prefixes != nil {
					a.process(decl)
				}
			}
		case "justify-self":
			if pr.gridStatus(decl) != "false" {
				if a := p.addDecl["grid-column-align"]; a != nil && a.prefixes != nil {
					a.process(decl)
				}
			}
		case "place-self":
			if a := p.addDecl["place-self"]; a != nil && a.prefixes != nil && pr.gridStatus(decl) != "false" {
				a.process(decl)
			}
		default:
			if a := p.addDecl[prop]; a != nil && a.prefixes != nil {
				a.process(decl)
			}
		}
	})
	if pr.gridStatus(root) != "false" {
		if area := gridArea(root); area != nil {
			noGridForIE(area)
		}
	}
	apWalk(root, func(decl *Node) {
		if decl.Type != DeclNode || pr.disabledValue(decl) {
			return
		}
		unprefixed := p.unprefixed(decl.Prop)
		for _, v := range p.addValuesFor(unprefixed) {
			v.process(decl)
		}
		valueSave(p, decl)
	})
}

func (pr *apProcessor) reduceSpaces(decl *Node) {
	if pr.p.group(decl, -1, func(*Node) bool { return true }) {
		return
	}
	parts := strings.Split(rawBefore(decl), "\n")
	prevMin := len(parts[len(parts)-1])
	diff := -1
	pr.p.group(decl, 1, func(o *Node) bool {
		parts := strings.Split(rawBefore(o), "\n")
		last := len(parts) - 1
		if len(parts[last]) > prevMin {
			if diff == -1 {
				diff = len(parts[last]) - prevMin
			}
			// JS slice(0, -diff); diff 0 would empty the string (slice(0, -0)).
			if diff == 0 {
				parts[last] = ""
			} else if diff <= len(parts[last]) {
				parts[last] = parts[last][:len(parts[last])-diff]
			} else {
				parts[last] = ""
			}
			o.Before, o.BeforeSet = strings.Join(parts, "\n"), true
		}
		return false
	})
}

func (pr *apProcessor) withHackValue(decl *Node) bool {
	return decl.Prop == "-webkit-background-clip" && decl.Value == "text" ||
		decl.Prop == "-webkit-box-orient" && someChild(decl.Parent, func(c *Node) bool { return c.Prop == "-webkit-line-clamp" })
}

func (pr *apProcessor) remove(root *Node) {
	p := pr.p
	apWalk(root, func(n *Node) {
		if n.Type != AtRuleNode {
			return
		}
		if p.rmFlag["@"+n.Name] {
			if !pr.disabled(n) {
				n.Remove()
			}
		} else if n.Name == "media" && strings.Contains(n.Params, "-resolution") && p.rmRes != nil {
			p.rmRes.clean(n)
		}
	})
	apWalk(root, func(n *Node) {
		if n.Type != RuleNode || pr.disabled(n) {
			return
		}
		for _, c := range p.rmSel {
			if c.check(n) {
				n.Remove()
				return
			}
		}
	})
	transition := &apTransition{p: p}
	apWalk(root, func(decl *Node) {
		if decl.Type != DeclNode || pr.disabled(decl) {
			return
		}
		rule := decl.Parent
		unprefixed := p.unprefixed(decl.Prop)
		if decl.Prop == "transition" || decl.Prop == "transition-property" {
			transition.remove(decl)
			if decl.Parent == nil {
				return
			}
		}
		if p.rmFlag[decl.Prop] {
			notHack := p.group(decl, 1, func(o *Node) bool { return p.normalize(o.Prop) == unprefixed })
			if unprefixed == "flex-flow" {
				notHack = true
			}
			if decl.Prop == "-webkit-box-orient" {
				if !someChild(decl.Parent, func(c *Node) bool { return c.Prop == "flex-direction" || c.Prop == "flex-flow" }) {
					return
				}
			}
			if notHack && !pr.withHackValue(decl) {
				if strings.Contains(rawBefore(decl), "\n") {
					pr.reduceSpaces(decl)
				}
				rule.RemoveChild(decl)
				return
			}
		}
		for _, c := range p.rmValuesFor(unprefixed) {
			if !c.check(decl.Value) {
				continue
			}
			u := c.unprefixed
			if p.group(decl, 1, func(o *Node) bool { return strings.Contains(o.Value, u) }) {
				rule.RemoveChild(decl)
				return
			}
		}
	})
}

// Autoprefix runs autoprefixer (remove, then add) for browserslist's default
// browsers.
func Autoprefix(root *Node) {
	d := loadAPData()
	autoprefixWith(newAPPrefixes(d, d.selected), root)
}

func autoprefixWith(p *apPrefixes, root *Node) {
	pr := &apProcessor{p: p}
	pr.remove(root)
	pr.add(root)
}

// ---------------------------------------------------------------- fraction.js

type frac struct{ s, n, d int64 }

func gcd64(a, b int64) int64 {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	for {
		a %= b
		if a == 0 {
			return b
		}
		b %= a
		if b == 0 {
			return a
		}
	}
}

func newFrac(n, d int64) frac {
	if d == 0 {
		fail("Division by Zero")
	}
	s := int64(1)
	if n < 0 {
		s, n = -1, -n
	}
	a := gcd64(n, d)
	return frac{s, n / a, d / a}
}

func fracInt(n int64) frac { return newFrac(n, 1) }

// fracParse is fraction.js parsing of a decimal string like "1.5" or ".5".
func fracParse(str string) frac {
	toks := apRe(`\d+|.`).FindAllString(str, -1)
	A := 0
	var v, w, x, y, z int64 = 0, 0, 0, 1, 1
	atoi := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	get := func(i int) string {
		if i < len(toks) {
			return toks[i]
		}
		return ""
	}
	if len(toks) == A+1 {
		w = atoi(toks[A])
		A++
	} else if get(A+1) == "." || get(A) == "." {
		if get(A) != "." {
			v = atoi(toks[A])
			A++
		}
		A++
		if A+1 == len(toks) {
			w = atoi(toks[A])
			y = int64(math.Pow(10, float64(len(toks[A]))))
			A++
		}
	}
	d := y * z
	n := x + d*v + z*w
	return newFrac(n, d)
}

// fracNumber is fraction.js parsing of a JS number (Stern-Brocot).
func fracNumber(p1 float64) frac {
	var n, d float64 = 0, 1
	var A, B, C, D float64 = 0, 1, 1, 1
	N := 1e7
	z := 1.0
	if math.Mod(p1, 1) == 0 {
		n = p1
	} else {
		if p1 >= 1 {
			z = math.Pow(10, math.Floor(1+math.Log(p1)/math.Ln10))
			p1 /= z
		}
		for B <= N && D <= N {
			M := (A + C) / (B + D)
			if p1 == M {
				if B+D <= N {
					n, d = A+C, B+D
				} else if D > B {
					n, d = C, D
				} else {
					n, d = A, B
				}
				break
			}
			if p1 > M {
				A += C
				B += D
			} else {
				C += A
				D += B
			}
			if B > N {
				n, d = C, D
			} else {
				n, d = A, B
			}
		}
		n *= z
	}
	return newFrac(int64(n), int64(d))
}

func (f frac) mul(o frac) frac { return newFrac(f.s*o.s*f.n*o.n, f.d*o.d) }
func (f frac) div(o frac) frac { return newFrac(f.s*o.s*f.n*o.d, f.d*o.n) }
func (f frac) add(o frac) frac { return newFrac(f.s*f.n*o.d+o.s*o.n*f.d, f.d*o.d) }
func (f frac) sub(o frac) frac { return newFrac(f.s*f.n*o.d-o.s*o.n*f.d, f.d*o.d) }
func (f frac) inverse() frac   { return newFrac(f.s*f.d, f.n) }
func (f frac) abs() frac       { return newFrac(f.n, f.d) }
func (f frac) value() float64  { return float64(f.s) * float64(f.n) / float64(f.d) }

func (f frac) continued() []int64 {
	a, b := f.n, f.d
	var res []int64
	for {
		res = append(res, a/b)
		t := a % b
		a, b = b, t
		if a == 1 {
			break
		}
	}
	return res
}

func (f frac) simplify() frac {
	eps := 1e-3
	abs := f.abs()
	cont := abs.continued()
	for i := 1; i < len(cont); i++ {
		s := newFrac(cont[i-1], 1)
		for k := i - 2; k >= 0; k-- {
			s = s.inverse().add(fracInt(cont[k]))
		}
		if math.Abs(s.sub(abs).value()) < eps {
			return s.mul(fracInt(f.s))
		}
	}
	return f
}
