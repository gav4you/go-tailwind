package tailwind

// Variant application: ports of applyVariant (generateRules.js), parseVariant
// (setupContextUtils.js) and util/formatVariantSelector.js + pseudoElements.js.

import (
	"regexp"
	"strings"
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
	ctx          *Context
	clone        *Node
	neededBackup bool
	original     map[*Node]string
	formats      *[]fmtEntry
	respectPref  bool
	args         *variantArgs
}

func (a *variantAPI) prepareBackup() {
	if a.neededBackup {
		return
	}
	a.neededBackup = true
	a.original = map[*Node]string{}
	a.clone.WalkRules(func(r *Node) { a.original[r] = r.Selector })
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

var atRuleVariantRe = regexp.MustCompile(`@(\S*)( .+|[({].*)?`)
var newlinesRe = regexp.MustCompile(`\n+`)
var spacesRe = regexp.MustCompile(`\s+`)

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
	node      *Node
}

var arbVariantValueRe = regexp.MustCompile(`(.)(-?)\[(.*)\]`)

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
	if isArb || (opts != nil && opts.RespectPrefix != nil && !*opts.RespectPrefix) {
		respectPrefix = false
	}
	var result []*match
	// A variant function that returns a list adds to tuples. What it adds for
	// one rule stays for the next ones, so max-md:animate-spin repeats the
	// keyframes in Tailwind, and here.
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
			if api.neededBackup {
				clone.WalkRules(func(r *Node) {
					before, ok := api.original[r]
					if !ok || before == r.Selector {
						return
					}
					modified := r.Selector
					rb := parseSelector(before)
					rb.walk(func(n *selNode, _ *selSel) bool {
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
			if first.TW == nil {
				first.TW = &nodeMeta{}
			}
			first.TW.ParentLayer = m.layer
			vo := &variantOption{value: nil, modifier: args.modifier}
			if args.hasValue {
				vo.value = args.value
			}
			if opts != nil {
				vo.id = opts.ID
				vo.sort = opts.Sort
				if opts.Value != nil {
					vo.value = opts.Value
				}
			}
			nm := *m
			nm.sort = c.offs.applyVariantOffset(m.sort, t.sort, vo)
			nm.formats = append(append([]fmtEntry{}, m.formats...), collected...)
			nm.varied = true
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
	formatAst := &selRoot{sels: []*selSel{{nodes: []*selNode{{kind: selClass, value: escapeClassName(candidate)}}}}}
	for _, f := range formats {
		ast := parseSelector(f.format)
		if f.respectPrefix && prefix != "" {
			ast = parseSelector(prefixSelector(prefix, f.format, false))
		}
		handleMergePseudo(formatAst, ast)
		for _, s := range ast.sels {
			replaceNesting(s, formatAst.sels[0].nodes)
		}
		formatAst = ast
	}
	return formatAst
}

func replaceNesting(s *selSel, with []*selNode) {
	for _, n := range append([]*selNode{}, s.nodes...) {
		if n.kind == selNesting {
			s.replace(n, with)
			continue
		}
		for _, a := range n.args {
			replaceNesting(a, with)
		}
	}
}

func handleMergePseudo(selector, format *selRoot) {
	type mergeRef struct {
		pseudo *selNode
		parent *selSel
		value  string
	}
	var merges []mergeRef
	selector.walk(func(n *selNode, parent *selSel) bool {
		if n.kind == selPseudo && n.value == ":merge" && len(n.args) > 0 {
			merges = append(merges, mergeRef{n, parent, n.args[0].String()})
		}
		return true
	})
	format.walk(func(n *selNode, parent *selSel) bool {
		if n.kind != selPseudo || n.value != ":merge" || len(n.args) == 0 {
			return true
		}
		value := n.args[0].String()
		var existing *mergeRef
		for i := range merges {
			if merges[i].value == value {
				existing = &merges[i]
				break
			}
		}
		if existing == nil {
			return true
		}
		idx := parent.index(n)
		var attachments []*selNode
		j := idx + 1
		for j < len(parent.nodes) && parent.nodes[j].kind != selCombinator {
			attachments = append(attachments, parent.nodes[j])
			j++
		}
		var comb *selNode
		if j < len(parent.nodes) {
			comb = parent.nodes[j]
		}
		ei := existing.parent.index(existing.pseudo)
		var clones []*selNode
		for _, a := range attachments {
			clones = append(clones, a.clone())
		}
		existing.parent.insertAt(ei+1, clones...)
		parent.remove(n)
		for _, a := range attachments {
			parent.remove(a)
		}
		if comb != nil {
			parent.remove(comb)
		}
		return true
	})
}

// finalizeSelector applies the variant selector to a rule selector. keep is
// false when nothing of the rule belongs to the candidate, valid is false where
// Tailwind gives the candidate up.
func finalizeSelector(current string, formatAst *selRoot, candidate, separator string) (sel string, keep, valid bool) {
	parts := splitAtTopLevelOnly(candidate, separator)
	base := parts[len(parts)-1]
	if !validSelector(current) {
		return "", false, false
	}
	selector := parseSelector(current)
	selector.walk(func(n *selNode, _ *selSel) bool {
		if n.kind == selClass && n.raw != "" && strings.Contains(n.value, base) {
			n.raw = escapeClassName(unesc(n.raw))
		}
		return true
	})
	var kept []*selSel
	for _, s := range selector.sels {
		if selHasClass(s, base) {
			kept = append(kept, s)
		}
	}
	selector.sels = kept
	if len(selector.sels) == 0 {
		return "", false, true
	}
	if formatAst == nil {
		return selector.String(), true, true
	}
	formatNodes := formatAst.sels[0].nodes
	places := 0 // where formatNodes themselves were put, and not copies
	var visit func(s *selSel)
	visit = func(s *selSel) {
		for _, n := range append([]*selNode{}, s.nodes...) {
			for _, a := range n.args {
				visit(a)
			}
			if n.kind != selClass || n.value != base {
				continue
			}
			if len(s.nodes) == 1 {
				s.replace(n, formatNodes)
				places++
				continue
			}
			i := s.index(n)
			start := i
			for start > 0 && s.nodes[start-1].kind != selCombinator {
				start--
			}
			end := i
			for end+1 < len(s.nodes) && s.nodes[end+1].kind != selCombinator {
				end++
			}
			var clones []*selNode
			for _, f := range formatNodes {
				clones = append(clones, f.clone())
			}
			// simple selector = clones + compound without n; sort stops at the
			// first combinator inside the clones
			compound := append([]*selNode{}, s.nodes[start:end+1]...)
			var rest []*selNode
			for _, x := range compound {
				if x != n {
					rest = append(rest, x)
				}
			}
			seq := append(append([]*selNode{}, clones...), rest...)
			cut := len(seq)
			for k, x := range seq {
				if x.kind == selCombinator {
					cut = k
					break
				}
			}
			sorted := append(resortSelector(seq[:cut]), seq[cut:]...)
			newNodes := append(append(append([]*selNode{}, s.nodes[:start]...), sorted...), s.nodes[end+1:]...)
			s.nodes = newNodes
		}
	}
	for _, s := range selector.sels {
		visit(s)
	}
	if places > 1 && hasMerge(formatNodes) {
		// In Tailwind the places share one :merge(), and taking it out of the
		// last one breaks the walk through the others. So there is no
		// peer-checked:x for a rule like ".a > :where(.x), .b > :where(.x)".
		return "", false, false
	}
	// unwrap :merge, but once: [&+&] has the same one twice, and in Tailwind the
	// second then stays
	unwrapped := map[*selNode]bool{}
	var unwrap func(s *selSel)
	unwrap = func(s *selSel) {
		for _, n := range append([]*selNode{}, s.nodes...) {
			for _, a := range n.args {
				unwrap(a)
			}
			if n.kind == selPseudo && n.value == ":merge" && !unwrapped[n] {
				unwrapped[n] = true
				var inner []*selNode
				for _, a := range n.args {
					inner = append(inner, a.nodes...)
				}
				s.replace(n, inner)
			}
		}
	}
	for _, s := range selector.sels {
		unwrap(s)
		movePseudos(s)
	}
	return selector.String(), true, true
}

func hasMerge(nodes []*selNode) bool {
	found := false
	walkSel(&selSel{nodes: nodes}, func(n *selNode, _ *selSel) bool {
		found = found || n.kind == selPseudo && n.value == ":merge"
		return !found
	})
	return found
}

func selHasClass(s *selSel, base string) bool {
	found := false
	walkSel(s, func(n *selNode, _ *selSel) bool {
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
	var lastSeen *selNode
	for _, n := range sel.nodes {
		if n.kind == selCombinator {
			var kept []movable
			for _, b := range buffer {
				if hasProp(pseudoProps(b.pseudo), "jumpable") {
					kept = append(kept, b)
				}
			}
			buffer = kept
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
	ps, _ := movablePseudos(sel)
	for _, p := range ps {
		p.sel.remove(p.pseudo)
	}
	for _, p := range ps {
		sel.nodes = append(sel.nodes, p.pseudo)
	}
}
