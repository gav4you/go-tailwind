package tailwind

// Port of cssnano 6.1 (MIT, Ben Briggs) as bundled in tailwindcss 3's
// peers/index.js, where Tailwind's command runs it for --minify: its default
// preset without css-declaration-sorter. Its tables are exported by
// reference/export-cssnano.cjs into cssnano_data.json.
//
// Each method in cssnanoSteps is one of its plugins. This file has those that
// change rules, cssnano_values.go those that change values.
//
// On CSS that makes no sense, such as steps() without arguments, some plugins
// stop with a TypeError. Here they leave it as it is.

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

//go:embed cssnano_data.json
var cssnanoJSON []byte

type cssnanoData struct {
	// Supported has the versions of each browser that support a feature of
	// caniuse, as the first and the last of each run of them.
	Supported map[string]map[string][][2]string
	// Pseudos has the feature that a pseudo-class or a pseudo-element is.
	Pseudos map[string]string
	// FromInitial has the initial value of a property where that is shorter
	// than "initial", ToInitial where it is longer.
	FromInitial, ToInitial map[string]string
	// ColorNames has the hex code of each colour, and the name that this code
	// gets.
	ColorNames map[string][2]string
}

var loadCSSNanoData = sync.OnceValue(func() *cssnanoData {
	d := new(cssnanoData)
	if err := json.Unmarshal(cssnanoJSON, d); err != nil {
		panic(err)
	}
	return d
})

// browserSupport is what some browsers support.
type browserSupport struct {
	*cssnanoData
	browsers  []string
	features  map[string]bool // of caniuse, as far as someone asked
	selectors map[string]bool
}

func newBrowserSupport(browsers []string) *browserSupport {
	return &browserSupport{loadCSSNanoData(), browsers, map[string]bool{}, map[string]bool{}}
}

// cssnano minifies a stylesheet for some browsers.
type cssnano struct {
	*browserSupport
	// projectSupport is for the browsers of the project, if they are not the
	// same. The original asks about them in one place.
	projectSupport *browserSupport
	// What the plugins ask about the browsers when they start.
	hasInitial, hasAlphaHex, hasTransparent bool
	hasIE11, hasAllBug, hasUnicodeBug       bool
	postcss                                 postcssVersion
}

var cssnanoSteps = []func(m *cssnano, root *Node){
	(*cssnano).discardComments,
	(*cssnano).minifyGradients,
	(*cssnano).reduceInitial,
	(*cssnano).minifySVGs,
	(*cssnano).normalizeDisplayValues,
	(*cssnano).reduceTransforms,
	(*cssnano).minifyColors,
	(*cssnano).normalizeTimingFunctions,
	(*cssnano).reduceCalc,
	(*cssnano).convertValues,
	(*cssnano).orderValues,
	(*cssnano).minifySelectors,
	(*cssnano).minifyParams,
	(*cssnano).normalizeCharset,
	(*cssnano).discardOverridden,
	(*cssnano).normalizeStrings,
	(*cssnano).normalizeUnicode,
	(*cssnano).minifyFontValues,
	(*cssnano).normalizeURLs,
	(*cssnano).normalizeRepeatStyle,
	(*cssnano).normalizePositions,
	(*cssnano).normalizeWhitespace,
	(*cssnano).mergeLonghand,
	(*cssnano).discardDuplicates,
	(*cssnano).mergeRules,
	(*cssnano).discardEmpty,
	(*cssnano).uniqueSelectors,
	(*cssnano).rawCache,
}

// minify runs cssnano on a stylesheet.
func (c *Context) minify(root *Node) {
	m := c.newCSSNano()
	for _, step := range cssnanoSteps {
		step(m, root)
	}
}

func (c *Context) newCSSNano() *cssnano {
	project := newBrowserSupport(c.browsers(c.opts.From))
	m := &cssnano{browserSupport: project, projectSupport: project, postcss: c.postcss()}
	if st, err := os.Stat(cmp.Or(c.opts.From, ".")); err == nil && st.IsDir() {
		// Without the name of a stylesheet, cssnano looks for a config from its
		// own folder up, and finds the one of the package tailwindcss.
		m.browserSupport = newBrowserSupport(c.browsersOr(func() map[string][]string {
			return map[string][]string{"defaults": {"> 1%", "not edge <= 18", "not ie 11", "not op_mini all"}}
		}))
	}
	m.hasInitial = m.supports("css-initial-value")
	m.hasAlphaHex = m.supports("css-rrggbbaa")
	m.hasTransparent = !m.hasBrowser("ie 8", "ie 9")
	m.hasIE11 = m.hasBrowser("ie 11")
	m.hasAllBug = m.hasBrowser("ie 10", "ie 11")
	m.hasUnicodeBug = slices.ContainsFunc(m.browsers, func(b string) bool {
		name, version, _ := strings.Cut(b, " ")
		n, err := strconv.Atoi(version)
		return name == "ie" || name == "edge" && err == nil && n <= 15
	})
	return m
}

func (b *browserSupport) hasBrowser(names ...string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return slices.Contains(b.browsers, name) })
}

// supports reports whether all the browsers support a feature in full
// (caniuse-api's isSupported).
func (b *browserSupport) supports(feature string) bool {
	supported, ok := b.features[feature]
	if !ok {
		supported = browsersSupport(b.browsers, b.Supported[feature])
		b.features[feature] = supported
	}
	return supported
}

func browsersSupport(browsers []string, supported map[string][][2]string) bool {
	for _, b := range browsers {
		name, version, _ := strings.Cut(b, " ")
		agent := loadAPData().agents[name]
		if agent == nil {
			return false
		}
		at := func(version string) int {
			return slices.IndexFunc(agent.versions, func(v apVersion) bool { return v.name == version })
		}
		i := at(version)
		if i < 0 || !slices.ContainsFunc(supported[name], func(run [2]string) bool { return at(run[0]) <= i && i <= at(run[1]) }) {
			return false
		}
	}
	return true
}

// ---- the tree ----

// walkLive calls f for all nodes below n, each before those in it, until it
// returns false (Container#walk). Unlike Walk it goes by what f changed.
func (n *Node) walkLive(f func(c *Node) bool) bool {
	return n.Each(func(c *Node, _ int) bool { return f(c) && (len(c.Nodes) == 0 || c.walkLive(f)) })
}

// eachDecl calls f for the declarations below n, as walkLive does.
func (n *Node) eachDecl(f func(d *Node)) {
	n.Each(func(c *Node, _ int) bool {
		if c.Type == DeclNode {
			f(c)
		} else {
			c.eachDecl(f)
		}
		return true
	})
}

// utf16Len is the length of a string in JavaScript.
func utf16Len(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= 0xf0: // two units
			n += 2
		case c < 0x80 || c >= 0xc0:
			n++
		}
	}
	return n
}

// sortedSet sorts strings as JavaScript does and takes out those that repeat.
func sortedSet(list []string) []string {
	list = uniqStrings(list)
	slices.SortStableFunc(list, compareUTF16)
	return list
}

func compareUTF16(a, b string) int {
	switch {
	case a == b:
		return 0
	case utf16Less(a, b):
		return -1
	}
	return 1
}

// ---- postcss-discard-comments ----

// withoutComments takes the comments out of a text, but not those that start
// with "!", and leaves one space between its words.
func withoutComments(s, separator string) string {
	var b strings.Builder
	for {
		start, end := strings.Index(s, "/*"), -1
		if start >= 0 {
			end = strings.Index(s[start+2:], "*/")
		}
		if end < 0 { // the original never ends when it finds only a start
			b.WriteString(s)
			break
		}
		b.WriteString(s[:start])
		if s = s[start:]; s[2] == '!' {
			b.WriteString(s[:end+4])
		} else {
			b.WriteString(separator)
		}
		s = s[end+4:]
	}
	return strings.Join(listSpace(b.String()), " ")
}

func (m *cssnano) discardComments(root *Node) {
	root.walkLive(func(n *Node) bool {
		if n.Type == CommentNode {
			if !strings.HasPrefix(jsTrim(n.Text), "!") {
				n.Remove()
			}
			return true
		}
		if n.BetweenSet {
			n.Between = withoutComments(n.Between, " ")
		}
		if n.OpenSet {
			n.Open = withoutComments(n.Open, " ")
		}
		switch n.Type {
		case DeclNode:
			if n.RawText != "" {
				n.Value = withoutComments(n.source(n.Value), " ")
				n.RawText, n.RawOf = "", ""
			}
			if n.ImportantRaw == "" {
				n.Value = withoutComments(n.Value, " ")
			} else if n.ImportantRaw = withoutComments(n.ImportantRaw, " "); !strings.Contains(n.ImportantRaw, "/*") {
				n.ImportantRaw = "!important"
			}
		case RuleNode:
			n.RawText = withoutComments(n.RawText, "")
		case AtRuleNode:
			if n.AfterName != "" {
				if n.AfterName = withoutComments(n.AfterName, " "); n.AfterName != "" {
					n.AfterName = " " + n.AfterName
				}
				n.AfterName += " "
			}
			n.RawText = withoutComments(n.RawText, " ")
		}
		return true
	})
}

// ---- postcss-minify-params ----

func (m *cssnano) minifyParams(root *Node) {
	root.walkLive(func(n *Node) bool {
		if name := strings.ToLower(n.Name); n.Type == AtRuleNode && n.Params != "" && (name == "media" || name == "supports") {
			if n.Params = m.minifiedParams(name, n.Params); n.Params == "" {
				n.AfterName, n.AfterNameSet = "", true
			}
		}
		return true
	})
}

func (m *cssnano) minifiedParams(name, params string) string {
	top := vpParse(params)
	at := func(i int) *vpNode {
		if i < 0 || i >= len(top) {
			return nil
		}
		return top[i]
	}
	remove := func(n *vpNode) {
		if n != nil {
			n.typ, n.value = "word", ""
		}
	}
	vpWalkUp(top, func(n *vpNode, i int) {
		switch n.typ {
		case "div":
			n.before, n.after = "", ""
		case "function":
			n.before, n.after = "", ""
			if len(n.nodes) > 0 && len(n.nodes) < 3 && n.nodes[0].typ == "word" && strings.HasPrefix(n.nodes[0].value, "--") {
				n.after = " "
			}
			if len(n.nodes) > 4 && isAspectRatio(n.nodes[0].value) {
				a, b := jsmath.Number(n.nodes[2].value), jsmath.Number(n.nodes[4].value)
				if divisor := gcd(a, b); a == a && b == b && divisor != 0 {
					n.nodes[2].value, n.nodes[4].value = jsmath.Format(a/divisor), jsmath.Format(b/divisor)
				}
			}
		case "space":
			n.value = " "
		default:
			if name != "media" || strings.ToLower(n.value) != "all" || at(i-2) != nil {
				return
			}
			next := at(i + 2)
			if !m.hasAllBug || next != nil {
				remove(n)
			}
			if next != nil && strings.ToLower(next.value) == "and" {
				remove(next)
				remove(at(i + 1))
				remove(at(i + 3))
			}
		}
	})
	var list []string
	for _, arg := range vpArguments(top) {
		list = append(list, vpStringify(arg))
	}
	return strings.Join(sortedSet(list), ",")
}

// isAspectRatio reports whether -aspect-ratio comes after three characters, as in
// min-aspect-ratio.
func isAspectRatio(feature string) bool {
	before, _, found := strings.Cut(strings.ToLower(feature), "-aspect-ratio")
	return found && utf16Len(before) == 3
}

func gcd(a, b float64) float64 {
	for b != 0 && !math.IsNaN(b) {
		a, b = b, math.Mod(a, b)
	}
	return a
}

// ---- postcss-normalize-charset ----

// normalizeCharset keeps the first @charset if there is something in the
// stylesheet that is not ASCII.
func (m *cssnano) normalizeCharset(root *Node) {
	var charset *Node
	needed := false
	root.walkLive(func(n *Node) bool {
		if n.Type == AtRuleNode && n.Name == "charset" {
			if charset == nil {
				charset = n
			}
			n.Remove()
		} else if !needed && n.Parent == root {
			// Printing a node also infers the root's raws, which count in
			// ruleLength: the first one is always printed.
			needed = !isASCII(n.String())
		}
		return true
	})
	if needed && charset != nil {
		root.Prepend(charset)
	}
}

// ---- postcss-discard-overridden ----

// discardOverridden keeps the last one of @keyframes with the same name.
func (m *cssnano) discardOverridden(root *Node) {
	type scoped struct {
		rule  *Node
		scope string
	}
	var rules []scoped
	last := map[string]*Node{}
	root.WalkAtRules(func(n *Node) {
		name := strings.ToLower(n.Name)
		if name = vendorUnprefixed(name); name != "keyframes" && name != "counter-style" {
			return
		}
		scope := strings.ToLower(n.Name) + "|" + n.Params
		for p := n.Up(); p != nil; p = p.Up() {
			if name := vendorUnprefixed(strings.ToLower(p.Name)); name == "media" || name == "supports" {
				scope = p.Name + " " + p.Params + "|" + scope
			}
		}
		last[scope] = n
		rules = append(rules, scoped{n, scope})
	})
	for _, r := range rules {
		if last[r.scope] != r.rule {
			r.rule.Remove()
		}
	}
}

// ---- postcss-normalize-whitespace ----

var ie9HackRe = lazyregexp.New(jsRe(`\s*(\\9)\s*`))

func (m *cssnano) normalizeWhitespace(root *Node) {
	root.walkLive(func(n *Node) bool {
		if n.Type == CommentNode {
			return true
		}
		n.Before = strings.Map(func(r rune) rune {
			if r < 0x10000 && isJSSpace(uint16(r)) {
				return -1
			}
			return r
		}, n.Before)
		if n.Type != DeclNode {
			n.Open, n.OpenSet = "", true
			n.After, n.AfterSet = "", true
			n.Semi, n.SemiSet = false, true
			return true
		}
		if n.Important {
			n.ImportantRaw, n.ImportantRawSet = "!important", true
		}
		if at := ie9HackRe.FindStringIndex(n.Value); at != nil {
			n.Value = n.Value[:at[0]] + `\9` + n.Value[at[1]:]
		}
		n.Value = reduceSpaces(n.Value)
		if n.Value == "" && strings.HasPrefix(n.Prop, "--") {
			n.Value = " "
		}
		if n.Before != "" {
			if i := n.Parent.Index(n); i > 0 && n.Parent.Nodes[i-1].Type != RuleNode {
				n.Before = strings.ReplaceAll(n.Before, ";", "")
			}
		}
		n.Between, n.BetweenSet = ":", true
		return true
	})
	root.After, root.AfterSet = "", true
}

func reduceSpaces(value string) string {
	nodes := vpParse(value)
	calc := func(n *vpNode, _ int) bool {
		if n.typ == "space" {
			n.value = " "
		} else if n.typ == "function" && !isVariableFunction(n) {
			n.before, n.after = "", ""
		}
		return true
	}
	vpWalk(nodes, func(n *vpNode, i int) bool {
		if n.typ == "div" {
			n.before, n.after = "", ""
		}
		calc(n, i)
		if n.typ == "function" && strings.ToLower(n.value) == "calc" {
			vpWalk(n.nodes, calc)
			return false
		}
		return true
	})
	return vpStringify(nodes)
}

// ---- postcss-discard-duplicates ----

func (m *cssnano) discardDuplicates(root *Node) { dedupe(root) }

func dedupe(root *Node) {
	// Rules and at-rules can be many. So for each one, those are at hand that
	// have the same selector, or the same name and params.
	type head struct {
		kind       NodeType
		name, text string
	}
	headOf := func(n *Node) head { return head{n.Type, n.Name, n.Selector + n.Params} }
	alike := map[head][]*Node{}
	for _, n := range root.Nodes {
		if n.Type == RuleNode || n.Type == AtRuleNode {
			alike[headOf(n)] = append(alike[headOf(n)], n)
		}
	}
	// The position goes down by one each time, as it does in the original, also
	// when nodes before it are gone. So some come up once more.
	for i := len(root.Nodes) - 1; i >= 0; i-- {
		if i >= len(root.Nodes) {
			continue
		}
		last := root.Nodes[i]
		if last.orphan {
			continue
		}
		dedupe(last)
		if last.Type == DeclNode {
			dedupeNode(last, root, i-1)
			continue
		}
		before := alike[headOf(last)]
		for _, n := range slices.Backward(before[:max(0, slices.Index(before, last))]) {
			switch {
			case n.Parent != root:
			case n.Type == RuleNode:
				dedupeRule(last, n)
			case sameNodes(n, last):
				n.Remove()
			}
		}
	}
}

// dedupeRule takes the declarations of a rule out of one before it that has the
// same selector.
func dedupeRule(last, n *Node) {
	last.Each(func(c *Node, _ int) bool {
		if c.Type == DeclNode {
			dedupeNode(c, n, len(n.Nodes)-1)
		}
		return true
	})
	if !slices.ContainsFunc(n.Nodes, func(c *Node) bool { return c.Type != CommentNode }) {
		n.Remove()
	}
}

// dedupeNode removes the nodes that equal last from the one at position i of
// parent on, backwards.
func dedupeNode(last, parent *Node, i int) {
	for ; i >= 0; i-- {
		if i < len(parent.Nodes) && sameNodes(parent.Nodes[i], last) {
			parent.Nodes[i].Remove()
		}
	}
}

// sameNodes reports whether b, which comes later, makes a superfluous.
func sameNodes(a, b *Node) bool {
	if a.Type != b.Type || a.importance() != b.importance() {
		return false
	}
	switch a.Type {
	case RuleNode:
		if a.Selector != b.Selector {
			return false
		}
	case AtRuleNode:
		if a.Name != b.Name || a.Params != b.Params || !sameRaw(a.Before, a.BeforeSet, b.Before, b.BeforeSet) ||
			!sameRaw(a.AfterName, a.AfterNameSet, b.AfterName, b.AfterNameSet) {
			return false
		}
		if a.HasBody != b.HasBody {
			// The original takes "@layer a {…}" for the same as "@layer a;", and
			// its styles get lost when that comes later.
			return len(a.Nodes) == 0
		}
	case DeclNode:
		if a.Prop != b.Prop || a.Value != b.Value || !sameRaw(a.Before, a.BeforeSet, b.Before, b.BeforeSet) {
			return false
		}
	}
	return slices.EqualFunc(a.Nodes, b.Nodes, sameNodes)
}

// importance tells apart what cssnano does: undefined, false and true.
func (n *Node) importance() int {
	switch {
	case n.Important:
		return 2
	case n.ImportantSet:
		return 1
	}
	return 0
}

func sameRaw(a string, aSet bool, b string, bSet bool) bool {
	return aSet == bSet && jsTrim(a) == jsTrim(b)
}

// ---- postcss-discard-empty ----

func (m *cssnano) discardEmpty(root *Node) { discardEmpty(root) }

func discardEmpty(n *Node) {
	n.Each(func(c *Node, _ int) bool {
		discardEmpty(c)
		empty := false
		switch c.Type {
		case DeclNode:
			empty = c.Value == "" && !strings.HasPrefix(c.Prop, "--")
		case RuleNode:
			empty = c.Selector == "" || len(c.Nodes) == 0
		case AtRuleNode:
			empty = len(c.Nodes) == 0 && (c.Params == "" || c.HasBody && c.Name != "layer")
		}
		if empty {
			c.Remove()
		}
		return true
	})
}

// ---- postcss-unique-selectors ----

func (m *cssnano) uniqueSelectors(root *Node) {
	root.walkLive(func(n *Node) bool {
		if n.Type != RuleNode {
			return true
		}
		n.RawText, n.RawOf = "", ""
		if changesWhenRead(n.Selector) {
			if selector, ok := spParse(n.Selector); ok {
				n.Selector = selector.String()
			}
		}
		n.Selector = strings.Join(sortedSet(n.selectors(m.postcss)), ",")
		n.SetSelectors(n.selectors(m.postcss))
		return true
	})
}

// changesWhenRead reports whether a selector that minifySelectors wrote can become
// another one when it is read and written again. The original does that with all.
func changesWhenRead(selector string) bool {
	last := byte(0)
	for i := range len(selector) {
		c := selector[i]
		switch c {
		case '|':
			return true
		case '(':
			if last == ')' || last == ']' {
				return true
			}
		case ')', ',':
			if isSpace(last) {
				return true
			}
		}
		last = c
	}
	return false
}

// ---- cssnano-util-raw-cache ----

func (m *cssnano) rawCache(root *Node) {
	root.cache = maps.Clone(cssnanoRaws)
}

var cssnanoRaws = map[string]any{
	"colon": ":", "indent": "", "beforeDecl": "", "beforeRule": "", "beforeOpen": "",
	"beforeClose": "", "beforeComment": "", "after": "", "emptyBody": "",
	"commentLeft": "", "commentRight": "",
}
