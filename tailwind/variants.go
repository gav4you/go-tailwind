package tailwind

// Variant application: ports of applyVariant (generateRules.js), parseVariant
// (setupContextUtils.js) and util/formatVariantSelector.js + pseudoElements.js.

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

type variantRet struct {
	null   bool
	isList bool
	list   []variantFn
}

type variantFn func(api *variantAPI) variantRet

type fmtEntry struct {
	format        string
	respectPrefix bool
}

type variantArgs struct {
	value    string
	hasValue bool
	modifier any // nil or string
}

type variantAPI struct {
	ctx         *Context
	clone       *Node
	formats     *[]fmtEntry
	respectPref bool
	args        *variantArgs
}

func (a *variantAPI) prepareBackup() {
	if a.clone.neededBackup {
		return
	}
	a.clone.neededBackup = true
	a.clone.WalkRules(func(r *Node) { r.originalSelector = r.Selector })
}

func (a *variantAPI) format(f string) {
	*a.formats = append(*a.formats, fmtEntry{format: f, respectPrefix: a.respectPref})
}

func (a *variantAPI) wrap(w *Node) {
	nodes := a.clone.Nodes
	a.clone.Nodes = nil
	for _, n := range nodes {
		n.Parent = nil
	}
	w.Append(nodes...)
	a.clone.Append(w)
}

// VariantCtx is what variant functions written in Go receive.
type VariantCtx struct {
	api *variantAPI
}

// Container returns the rules being varied (a root node), like JS `container`.
func (v *VariantCtx) Container() *Node {
	v.api.prepareBackup()
	return v.api.clone
}

// Modifier returns the variant modifier (nil when absent).
func (v *VariantCtx) Modifier() any { return v.api.args.modifier }

var atRuleVariantRe = lazyregexp.New(`@(\S*)( .+|[({].*)?`)
var newlinesRe = lazyregexp.New(`\n+`)
var spacesRe = lazyregexp.New(`\s+`)

func isValidVariantFormatString(f string) bool {
	return strings.HasPrefix(f, "@") || strings.Contains(f, "&")
}

func parseVariantFormatString(input string) []string {
	var parts []string
	cur := strings.Builder{}
	depth := 0
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case c == '\\':
			cur.WriteByte('\\')
			i++
			if i < len(input) {
				cur.WriteByte(input[i])
			} else {
				cur.WriteString("undefined") // what JavaScript adds; a bare \ would escape the {
			}
		case c == '{':
			depth++
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
		case c == '}':
			depth--
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, strings.TrimSpace(cur.String()))
	}
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseVariant turns a format string like "@media print { &:hover }" into a variant function.
func parseVariant(variant string) variantFn {
	variant = newlinesRe.ReplaceAllString(variant, "")
	variant = strings.TrimSpace(spacesRe.ReplaceAllString(variant, " "))
	strs := parseVariantFormatString(variant)
	type step func(api *variantAPI)
	var fns []step
	for _, s := range strs {
		s := s
		if !strings.HasPrefix(s, "@") {
			fns = append(fns, func(api *variantAPI) { api.format(s) })
			continue
		}
		m := atRuleVariantRe.FindStringSubmatch(s)
		name, params := m[1], strings.TrimSpace(m[2])
		fns = append(fns, func(api *variantAPI) {
			api.wrap(&Node{Type: AtRuleNode, Name: name, Params: params, HasBody: true})
		})
	}
	return func(api *variantAPI) variantRet {
		for i := len(fns) - 1; i >= 0; i-- {
			fns[i](api)
		}
		return variantRet{}
	}
}

type match struct {
	sort      ruleOffset
	layer     string
	options   *UtilOptions
	important bool
	varied    bool // a variant was applied (JS: collectedFormats is set)
	formats   []fmtEntry
	length    int64 // about how long the formats make the class in the selector
	node      *Node
}

// Limits for class names that would otherwise take all memory or never end. One
// such name in a scanned file is enough. Real class names stay far below them.
const (
	// maxStackedVariants is how many variants a class name can have, and
	// maxSelectorLength how long they can make a selector, as in Tailwind 4. Each
	// [&_&]: makes it twice as long.
	maxStackedVariants = 64
	maxSelectorLength  = 1_000_000

	// maxClassLength is about how much CSS all rules of a class name can have. Each
	// marker: makes two rules of one, and max-md: makes n*(n+1)/2 rules of n. The
	// most that real projects have is 1,000,000, for max-md:prose.
	maxClassLength = 10_000_000

	// ruleLength is about how long a rule is without its selector.
	ruleLength = 100
)

var arbVariantValueRe = lazyregexp.New(`(.)(-?)\[(.*)\]`)

func (c *Context) applyVariant(variant string, matches []*match) []*match {
	if len(matches) == 0 {
		return matches
	}
	args := &variantArgs{}
	{
		parts := splitAtTopLevelOnly(variant, "/")
		base, mods := parts[0], parts[1:]
		if len(mods) > 1 {
			base = base + "/" + strings.Join(mods[:len(mods)-1], "/")
			mods = mods[len(mods)-1:]
		}
		if _, ok := c.variantMap[variant]; len(mods) > 0 && !ok {
			variant = base
			args.modifier = mods[0]
			if !c.cfg.flagEnabled("generalizedModifiers") {
				return nil
			}
		}
	}
	if strings.HasSuffix(variant, "]") && !strings.HasPrefix(variant, "[") {
		if m := arbVariantValueRe.FindStringSubmatch(variant); m != nil {
			ch, sep, value := m[1], m[2], m[3]
			if ch == "@" && sep == "-" {
				return nil
			}
			if ch != "@" && sep == "" {
				return nil
			}
			variant = strings.Replace(variant, sep+"["+value+"]", "", 1)
			args.value = value
			args.hasValue = true
		}
	}
	if _, ok := c.variantMap[variant]; isArbitraryValue(variant) && !ok {
		sort := c.offs.recordVariant(variant, 1)
		selector := normalize(variant[1:len(variant)-1], "")
		sels := splitAtTopLevelOnly(selector, ",")
		if len(sels) > 1 {
			return nil
		}
		for _, s := range sels {
			if !isValidVariantFormatString(s) {
				return nil
			}
		}
		var recs []*variantTuple
		for i, s := range sels {
			recs = append(recs, &variantTuple{sort: c.offs.applyParallelOffset(sort, i), fn: parseVariant(strings.TrimSpace(s))})
		}
		c.variantMap[variant] = recs
	}
	tuplesOrig, ok := c.variantMap[variant]
	if !ok {
		return nil
	}
	isArb := isArbitraryValue(variant)
	opts := c.variantOptions[variant]
	respectPrefix := true
	if isArb || (opts != nil && opts.noPrefix) {
		respectPrefix = false
	}
	var result []*match
	var length int64 // of all in result
	// All matches share this list, as in JS: what a variant function that
	// returns a list (max-*) adds for one match is applied again for the next.
	tuples := append([]*variantTuple{}, tuplesOrig...)
	for _, m := range matches {
		if m.layer == "user" {
			continue
		}
		container := &Node{Type: RootNode}
		container.Append(m.node.Clone())
		for ti := 0; ti < len(tuples); ti++ {
			t := tuples[ti]
			src := container
			if t.container != nil {
				src = t.container
			}
			clone := src.Clone()
			var collected []fmtEntry
			api := &variantAPI{ctx: c, clone: clone, formats: &collected, respectPref: respectPrefix, args: args}
			ret := t.fn(api)
			if ret.isList {
				for idx, f := range ret.list {
					tuples = append(tuples, &variantTuple{sort: c.offs.applyParallelOffset(t.sort, idx), fn: f, container: clone.Clone()})
				}
				continue
			}
			if ret.null {
				continue
			}
			if clone.neededBackup {
				clone.neededBackup = false
				clone.WalkRules(func(r *Node) {
					before := r.originalSelector
					r.originalSelector = ""
					if before == "" || before == r.Selector {
						return
					}
					modified := r.Selector
					rb := parseSelector(before)
					rb.walk(func(n *selNode) bool {
						if n.kind == selClass {
							n.setClassValue(variant + c.cfg.Separator + n.value)
						}
						return true
					})
					collected = append(collected, fmtEntry{format: strings.Replace(modified, rb.String(), "&", 1), respectPrefix: respectPrefix})
					r.Selector = before
				})
			}
			if len(clone.Nodes) == 0 {
				continue
			}
			first := clone.Nodes[0]
			if first.tw == nil {
				first.tw = &nodeMeta{}
			}
			first.tw.ParentLayer = m.layer
			vo := &variantOption{value: nil, modifier: args.modifier}
			if args.hasValue {
				vo.value = args.value
			}
			if opts != nil {
				vo.id = opts.id
				vo.sort = opts.Sort
				if opts.value != nil {
					vo.value = opts.value
				}
			}
			nm := *m
			nm.sort = c.offs.applyVariantOffset(m.sort, t.sort, vo)
			nm.formats = append(append([]fmtEntry{}, m.formats...), collected...)
			nm.varied = true
			for _, f := range collected {
				nm.length = nm.length*int64(strings.Count(f.format, "&")) + int64(len(f.format))
				if nm.length > maxSelectorLength {
					return nil
				}
			}
			if length += nm.length + ruleLength; length > maxClassLength {
				return nil
			}
			first.Parent = nil
			nm.node = first
			result = append(result, &nm)
		}
	}
	return result
}

// ---- selector formatting ----

// formatVariantSelector builds the variant selector for candidate from the
// collected format strings (innermost first).
func formatVariantSelector(formats []fmtEntry, candidate string, prefix string) *selRoot {
	start := &selSel{}
	start.push(&selNode{kind: selClass, value: escapeClassName(candidate)})
	formatAst := &selRoot{sels: []*selSel{start}}
	for _, f := range formats {
		ast := parseSelector(f.format)
		if f.respectPrefix && prefix != "" {
			ast = parseSelector(prefixSelector(prefix, f.format, false))
		}
		handleMergePseudo(formatAst, ast)
		ast.walk(func(n *selNode) bool {
			if n.kind == selNesting {
				n.replaceWith(formatAst.sels[0].nodes...)
			}
			return true
		})
		formatAst = ast
	}
	return formatAst
}

func handleMergePseudo(selector, format *selRoot) {
	type mergeRef struct {
		pseudo *selNode
		value  string
	}
	var merges []mergeRef
	walkMerges(selector, func(n *selNode) {
		merges = append(merges, mergeRef{n, n.args[0].String()})
	})
	walkMerges(format, func(n *selNode) {
		value := n.args[0].String()
		i := slices.IndexFunc(merges, func(m mergeRef) bool { return m.value == value })
		if i < 0 {
			return
		}
		// what follows :merge() up to the next combinator goes to the merged selector
		group := &selSel{}
		var attachments []*selNode
		next := n.next()
		for ; next != nil && next.kind != selCombinator; next = next.next() {
			attachments = append(attachments, next)
			group.push(next.clone())
		}
		existing := merges[i].pseudo
		existing.parent.insertAfter(existing, &selNode{kind: selGroup, args: []*selSel{group}})
		n.remove()
		for _, a := range attachments {
			a.remove()
		}
		if next != nil {
			next.remove()
		}
	})
}

// walkMerges visits the :merge() pseudo-classes. Without parentheses one is an
// error, as in Tailwind.
func walkMerges(r *selRoot, fn func(n *selNode)) {
	r.walk(func(n *selNode) bool {
		if n.kind == selPseudo && n.value == ":merge" {
			if len(n.args) == 0 {
				panic(selectorError{})
			}
			fn(n)
		}
		return true
	})
}

// compound returns the nodes around n up to the combinators.
func compound(n *selNode) []*selNode {
	nodes := n.parent.nodes
	start := n.parent.index(n)
	end := start
	for start > 0 && nodes[start-1].kind != selCombinator {
		start--
	}
	for end < len(nodes) && nodes[end].kind != selCombinator {
		end++
	}
	return slices.Clone(nodes[start:end])
}

// finalizeSelector applies the variant selector to a rule selector. ok=false
// means that the rule has nothing to do with the candidate. As in Tailwind,
// formatAst's own nodes go where the class stands alone, so when that is the
// case in two places of one selector, unwrapping :merge() throws.
func finalizeSelector(current string, formatAst *selRoot, candidate, separator string) (string, bool) {
	parts := splitAtTopLevelOnly(candidate, separator)
	base := parts[len(parts)-1]
	if !validSelector(current) {
		panic(selectorError{})
	}
	selector := parseSelector(current)
	selector.walk(func(n *selNode) bool {
		if n.kind == selClass && n.raw != "" && strings.Contains(n.value, base) {
			n.raw = escapeClassName(unesc(n.raw))
		}
		return true
	})
	selector.sels = slices.DeleteFunc(selector.sels, func(s *selSel) bool { return !selHasClass(s, base) })
	if len(selector.sels) == 0 {
		return "", false
	}
	formatNodes := formatAst.sels[0].nodes
	selector.walk(func(n *selNode) bool {
		if n.kind != selClass || n.value != base {
			return true
		}
		parent := n.parent
		if len(parent.nodes) == 1 {
			n.replaceWith(formatNodes...)
			return true
		}
		nodes := compound(n)
		start, end := &selNode{kind: selComment}, &selNode{kind: selComment}
		parent.insertBefore(nodes[0], start)
		parent.insertAfter(nodes[len(nodes)-1], end)
		var clones []*selNode
		for _, f := range formatNodes {
			clones = append(clones, f.clone())
		}
		parent.insertBefore(nodes[0], clones...)
		n.remove()
		// sort the compound, which now ends at a combinator of the variant
		copy(parent.nodes[parent.index(start):], resortSelector(compound(start)))
		start.remove()
		end.remove()
		return true
	})
	walkMerges(selector, func(n *selNode) {
		n.replaceWith(&selNode{kind: selList, args: n.args})
	})
	for _, s := range selector.sels {
		movePseudos(s)
	}
	return selector.String(), true
}

func selHasClass(s *selSel, base string) bool {
	found := false
	s.walk(func(n *selNode) bool {
		if n.kind == selClass && n.value == base {
			found = true
			return false
		}
		return true
	})
	return found
}

func resortSelector(nodes []*selNode) []*selNode {
	cmp := func(a, b *selNode) int {
		switch {
		case a.kind == selTag && b.kind == selClass:
			return -1
		case a.kind == selClass && b.kind == selTag:
			return 1
		case a.kind == selClass && b.kind == selPseudo && strings.HasPrefix(b.value, "::"):
			return -1
		case a.kind == selPseudo && strings.HasPrefix(a.value, "::") && b.kind == selClass:
			return 1
		}
		return 0 // original order (stable)
	}
	return v8Sort(nodes, cmp)
}

// v8Sort sorts a copy of list the way V8's Array.prototype.sort (TimSort)
// does for arrays shorter than 64: the first run (a strictly descending run
// is reversed), then binary insertion. With inconsistent comparators this
// matters.
func v8Sort[T any](list []T, cmp func(a, b T) int) []T {
	out := append([]T{}, list...)
	n := len(out)
	if n < 2 {
		return out
	}
	if n >= 64 {
		// not needed by the callers (selectors are short); fall back to a stable insertion sort
		return binaryInsertion(out, 1, cmp)
	}
	run := 2
	desc := cmp(out[1], out[0]) < 0
	prev := out[1]
	for i := 2; i < n; i++ {
		o := cmp(out[i], prev)
		if desc {
			if o >= 0 {
				break
			}
		} else if o < 0 {
			break
		}
		prev = out[i]
		run++
	}
	if desc {
		for i, j := 0, run-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return binaryInsertion(out, run, cmp)
}

func binaryInsertion[T any](out []T, start int, cmp func(a, b T) int) []T {
	for i := start; i < len(out); i++ {
		x := out[i]
		lo, hi := 0, i
		for lo < hi {
			mid := lo + (hi-lo)>>1
			if cmp(x, out[mid]) < 0 {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		copy(out[lo+1:i+1], out[lo:i])
		out[lo] = x
	}
	return out
}

var elementProperties = map[string][]string{
	"::after": {"terminal", "jumpable"}, "::backdrop": {"terminal", "jumpable"}, "::before": {"terminal", "jumpable"},
	"::cue": {"terminal"}, "::cue-region": {"terminal"}, "::first-letter": {"terminal", "jumpable"},
	"::first-line": {"terminal", "jumpable"}, "::grammar-error": {"terminal"}, "::marker": {"terminal", "jumpable"},
	"::part": {"terminal", "actionable"}, "::placeholder": {"terminal", "jumpable"}, "::selection": {"terminal", "jumpable"},
	"::slotted": {"terminal"}, "::spelling-error": {"terminal"}, "::target-text": {"terminal"},
	"::file-selector-button": {"terminal", "actionable"},
	"::deep":                 {"actionable"}, "::v-deep": {"actionable"}, "::ng-deep": {"actionable"},
	":after": {"terminal", "jumpable"}, ":before": {"terminal", "jumpable"},
	":first-letter": {"terminal", "jumpable"}, ":first-line": {"terminal", "jumpable"},
	":where": {}, ":is": {}, ":has": {},
}

func pseudoProps(n *selNode) []string {
	if p, ok := elementProperties[n.value]; ok {
		return p
	}
	return []string{"terminal", "actionable"}
}

func hasProp(props []string, p string) bool {
	for _, x := range props {
		if x == p {
			return true
		}
	}
	return false
}

func isPseudoElement(n *selNode) bool {
	_, ok := elementProperties[n.value]
	return strings.HasPrefix(n.value, "::") || ok
}

type movable struct {
	sel    *selSel
	pseudo *selNode
}

func movablePseudos(sel *selSel) ([]movable, *selNode) {
	var buffer []movable
	jumpable := 0 // how many at the start of buffer are known to be
	var lastSeen *selNode
	for _, n := range sel.nodes {
		if n.kind == selCombinator {
			buffer = append(buffer[:jumpable], slices.DeleteFunc(buffer[jumpable:], func(m movable) bool {
				return !hasProp(pseudoProps(m.pseudo), "jumpable")
			})...)
			jumpable = len(buffer)
			lastSeen = nil
		} else if n.kind == selPseudo {
			if isPseudoElement(n) && hasProp(pseudoProps(n), "terminal") {
				lastSeen = n
				buffer = append(buffer, movable{sel, n})
			} else if lastSeen != nil && !isPseudoElement(n) && hasProp(pseudoProps(lastSeen), "actionable") {
				buffer = append(buffer, movable{sel, n})
			} else {
				lastSeen = nil
			}
			for _, sub := range n.args {
				mv, ls := movablePseudos(sub)
				if ls != nil {
					lastSeen = ls
				}
				buffer = append(buffer, mv...)
			}
		}
	}
	return buffer, lastSeen
}

func movePseudos(sel *selSel) {
	pseudos, _ := movablePseudos(sel)
	left := map[movable]int{}
	for _, p := range pseudos {
		left[p]++
	}
	for _, p := range pseudos {
		if left[p] == 0 {
			continue // removed with an earlier one of its selector
		}
		// A node can be in several places, since formatVariantSelector doesn't
		// copy it. Each removal takes the first of them.
		p.sel.nodes = slices.DeleteFunc(p.sel.nodes, func(n *selNode) bool {
			if left[movable{p.sel, n}] == 0 {
				return false
			}
			left[movable{p.sel, n}]--
			return true
		})
		if left[p] > 0 {
			panic(selectorError{})
		}
	}
	for _, p := range pseudos {
		sel.nodes = append(sel.nodes, p.pseudo)
	}
}
