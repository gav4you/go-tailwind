package tailwind

// Port of tailwindcss src/lib/generateRules.js.

import (
	"regexp"
	"slices"
	"strings"
)

type permutation struct{ prefix, modifier string }

func candidatePermutations(candidate string) []permutation {
	var out []permutation
	lastIndex := len(candidate) + 1 // Infinity
	first := true
	for lastIndex >= 0 {
		dashIdx := -1
		wasSlash := false
		if first && strings.HasSuffix(candidate, "]") {
			b := strings.Index(candidate, "[")
			if b > 0 && candidate[b-1] == '-' {
				dashIdx = b - 1
			} else if b > 0 && candidate[b-1] == '/' {
				dashIdx = b - 1
				wasSlash = true
			} else if b == 0 {
				// candidate[-1] is undefined in JS
				dashIdx = -1
			}
		} else if first && strings.Contains(candidate, "/") {
			dashIdx = strings.LastIndex(candidate, "/")
			wasSlash = true
		} else {
			from := lastIndex
			if from >= len(candidate) {
				from = len(candidate) - 1
			}
			if from < 0 {
				dashIdx = -1
			} else {
				dashIdx = strings.LastIndex(candidate[:from+1], "-")
			}
		}
		first = false
		if dashIdx < 0 {
			break
		}
		prefix := candidate[:dashIdx]
		var modifier string
		if wasSlash {
			modifier = candidate[dashIdx:]
		} else {
			modifier = candidate[dashIdx+1:]
		}
		lastIndex = dashIdx - 1
		if prefix == "" || modifier == "/" {
			continue
		}
		out = append(out, permutation{prefix, modifier})
	}
	return out
}

var arbitraryPropRe = regexp.MustCompile(`^\[([a-zA-Z0-9-_]+):(\S+)\]$`)
var validPropNameRe = regexp.MustCompile(`^[a-z_-]`)

func looksLikeURI(decl string) bool {
	if !strings.Contains(decl, "://") {
		return false
	}
	i := strings.Index(decl, ":")
	scheme := decl[:i]
	if scheme == "" {
		return false
	}
	for k, c := range scheme {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || (k > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'))) {
			return false
		}
	}
	rest := decl[i+1:]
	if !strings.HasPrefix(rest, "//") {
		return false
	}
	host := rest[2:]
	if j := strings.IndexAny(host, "/?#"); j >= 0 {
		host = host[:j]
	}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	if strings.ContainsAny(host, " <>^|%\\[]\"") && !strings.HasPrefix(host, "[") {
		return false
	}
	return host != ""
}

// isParsableCssValue approximates postcss.parse(`a{prop:value}`) not throwing.
func isParsableCssValue(prop, value string) bool {
	if looksLikeURI(prop + ":" + value) {
		return false
	}
	depth := 0
	var quote byte
	for i := 0; i < len(value); i++ {
		c := value[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			} else if c == '\n' {
				return false
			}
			continue
		}
		switch c {
		case '\\':
			i++
		case '"', '\'':
			quote = c
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ';', '{', '}':
			if depth <= 0 {
				return false
			}
		case '/':
			if i+1 < len(value) && value[i+1] == '*' && !strings.Contains(value[i+2:], "*/") {
				return false
			}
		}
	}
	return quote == 0 && depth <= 0
}

func isParsableNode(n *Node) bool {
	ok := true
	n.Walk(func(x *Node) bool {
		if x.Type == DeclNode && !isParsableCssValue(x.Prop, x.Value) {
			ok = false
			return false
		}
		return true
	})
	if n.Type == DeclNode {
		return isParsableCssValue(n.Prop, n.Value)
	}
	return ok
}

func (c *Context) extractArbitraryProperty(classCandidate string) []*pluginEntry {
	m := arbitraryPropRe.FindStringSubmatch(classCandidate)
	if m == nil {
		return nil
	}
	property, value := m[1], m[2]
	if !validPropNameRe.MatchString(property) {
		return nil
	}
	if !isSyntacticallyValidPropertyValue(value) {
		return nil
	}
	normalized := normalize(value, property)
	if !isParsableCssValue(property, normalized) {
		return nil
	}
	sortOff := c.offs.arbitraryProperty(classCandidate)
	return []*pluginEntry{{
		sort:    sortOff,
		layer:   "utilities",
		options: &UtilOptions{RespectImportant: true},
		fn: func(string, bool) []*Obj {
			return []*Obj{NewObj(asClass(classCandidate), NewObj(property, normalized))}
		},
	}}
}

type matchedPlugins struct {
	plugins  []*pluginEntry
	modifier string
}

func (c *Context) resolveMatchedPlugins(classCandidate string) []matchedPlugins {
	var out []matchedPlugins
	if p, ok := c.candidateRuleMap[classCandidate]; ok {
		out = append(out, matchedPlugins{p, "DEFAULT"})
	}
	if ap := c.extractArbitraryProperty(classCandidate); ap != nil {
		out = append(out, matchedPlugins{ap, "DEFAULT"})
	}
	candidatePrefix := classCandidate
	negative := false
	pfx := c.cfg.Prefix
	hasMatching := strings.HasPrefix(candidatePrefix, pfx) || strings.HasPrefix(candidatePrefix, "-"+pfx)
	if len(candidatePrefix) > len(pfx) && candidatePrefix[len(pfx)] == '-' && hasMatching {
		negative = true
		candidatePrefix = pfx + candidatePrefix[len(pfx)+1:]
	}
	if negative {
		if p, ok := c.candidateRuleMap[candidatePrefix]; ok {
			out = append(out, matchedPlugins{p, "-DEFAULT"})
		}
	}
	for _, perm := range candidatePermutations(candidatePrefix) {
		if p, ok := c.candidateRuleMap[perm.prefix]; ok {
			mod := perm.modifier
			if negative {
				mod = "-" + mod
			}
			out = append(out, matchedPlugins{p, mod})
		}
	}
	return out
}

func (c *Context) splitWithSeparator(input string) []string {
	if input == notOnDemand {
		return []string{notOnDemand}
	}
	return splitAtTopLevelOnly(input, c.cfg.Separator)
}

func (c *Context) resolveMatches(candidate string) []*match {
	parts := c.splitWithSeparator(candidate)
	// reverse: [classCandidate, ...variants]
	classCandidate := parts[len(parts)-1]
	var variants []string
	for i := len(parts) - 2; i >= 0; i-- {
		variants = append(variants, parts[i])
	}
	important := false
	if strings.HasPrefix(classCandidate, "!") {
		important = true
		classCandidate = classCandidate[1:]
	}
	var results []*match
	for _, mp := range c.resolveMatchedPlugins(classCandidate) {
		var groups [][]*match
		typesByMatches := map[int][]string{}
		isOnlyPlugin := len(mp.plugins) == 1
		for _, pe := range mp.plugins {
			var perPlugin []*match
			if pe.fn != nil {
				for _, rs := range pe.fn(mp.modifier, isOnlyPlugin) {
					for _, rule := range parseObjectStyles(rs) {
						perPlugin = append(perPlugin, &match{sort: pe.sort, layer: pe.layer, options: pe.options, node: rule})
					}
				}
			} else if mp.modifier == "DEFAULT" || mp.modifier == "-DEFAULT" {
				perPlugin = append(perPlugin, &match{sort: pe.sort, layer: pe.layer, options: pe.options, node: pe.static})
			}
			if len(perPlugin) > 0 {
				var mt []string
				for _, tm := range getMatchingTypes(pe.options.Types, mp.modifier, pe.options, c.cfg) {
					mt = append(mt, tm.typ)
				}
				if len(mt) > 0 {
					typesByMatches[len(groups)] = mt
				}
				groups = append(groups, perPlugin)
			}
		}
		if isArbitraryValue(mp.modifier) {
			if len(groups) > 1 {
				var withAny, withoutAny []int
				for gi, g := range groups {
					hasAny := false
					for _, m := range g {
						for _, t := range m.options.Types {
							if t.Type == "any" {
								hasAny = true
							}
						}
					}
					if hasAny {
						withAny = append(withAny, gi)
					} else {
						withoutAny = append(withoutAny, gi)
					}
				}
				findFallback := func(idxs []int) int {
					if len(idxs) == 1 {
						return idxs[0]
					}
					for _, gi := range idxs {
						mt := typesByMatches[gi]
						for _, m := range groups[gi] {
							if !isParsableNode(m.node) {
								continue
							}
							for _, t := range m.options.Types {
								if t.PreferOnConflict && containsStr(mt, t.Type) {
									return gi
								}
							}
						}
					}
					return -1
				}
				fb := findFallback(withoutAny)
				if fb < 0 {
					fb = findFallback(withAny)
				}
				if fb < 0 {
					continue // ambiguous: Tailwind warns and generates nothing
				}
				groups = [][]*match{groups[fb]}
			}
			for gi, g := range groups {
				var kept []*match
				for _, m := range g {
					if isParsableNode(m.node) {
						kept = append(kept, m)
					}
				}
				groups[gi] = kept
			}
		}
		var matches []*match
		for _, g := range groups {
			matches = append(matches, g...)
		}
		for _, m := range matches {
			if m.node.TW == nil {
				m.node.TW = &nodeMeta{}
			}
			m.node.TW.ClassCandidate = classCandidate
			m.node.TW.PreserveSource = m.options.PreserveSource
		}
		c.applyPrefix(matches)
		if important {
			matches = applyImportant(matches, classCandidate)
		}
		for _, v := range variants {
			matches = c.applyVariant(v, matches)
		}
		for _, m := range matches {
			if m.node.TW == nil {
				m.node.TW = &nodeMeta{}
			}
			m.node.TW.Candidate = candidate
			fm := c.applyFinalFormat(m, candidate)
			if fm == nil {
				continue
			}
			results = append(results, fm)
		}
	}
	return results
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func inKeyframes(r *Node) bool {
	return r.Parent != nil && r.Parent.Type == AtRuleNode && r.Parent.Name == "keyframes"
}

// applyPrefix puts the config's prefix on the classes of the rules: plugins
// write them without it. The minus of "-tw-mt-1" stays in front, like in the
// candidate ("tw--mt-1" is the same utility with the minus after the prefix).
func (c *Context) applyPrefix(matches []*match) {
	if c.cfg.Prefix == "" {
		return
	}
	for _, m := range matches {
		if !m.options.RespectPrefix {
			continue
		}
		negative := strings.HasPrefix(m.node.TW.ClassCandidate, "-")
		container := &Node{Type: RootNode}
		container.Append(m.node.Clone())
		container.WalkRules(func(r *Node) {
			r.Selector = prefixSelector(c.cfg.Prefix, r.Selector, negative)
		})
		m.node = container.Nodes[0]
		m.node.Parent = nil
	}
}

func applyImportant(matches []*match, classCandidate string) []*match {
	var out []*match
	for _, m := range matches {
		container := &Node{Type: RootNode}
		container.Append(m.node.Clone())
		container.WalkRules(func(r *Node) {
			if inKeyframes(r) {
				return
			}
			ast := parseSelector(r.Selector)
			var kept []*selSel
			for _, s := range ast.sels {
				if selHasClass(s, classCandidate) {
					kept = append(kept, s)
				}
			}
			ast.sels = kept
			ast.walk(func(n *selNode) bool {
				if n.kind == selClass {
					name := n.value
					if name == classCandidate {
						name = "!" + name
					}
					n.setClassValue(name) // writes the escapes of every class anew
					n.raw = escapeCommas(n.raw)
				}
				return true
			})
			selector := ast.String()
			if jsTrim(selector) == "" {
				r.Remove()
				return
			}
			r.Selector = selector
			r.WalkDecls(func(d *Node) { d.Important = true })
		})
		if len(container.Nodes) == 0 {
			// Only !-x, for a class .x: Tailwind finds the rule and then crashes
			continue
		}
		nm := *m
		nm.important = true
		nm.node = container.Nodes[0]
		nm.node.Parent = nil
		out = append(out, &nm)
	}
	return out
}

func (c *Context) applyFinalFormat(m *match, candidate string) *match {
	if !m.varied {
		return m
	}
	container := &Node{Type: RootNode}
	container.Append(m.node.Clone())
	threw := throwsSelectorError(func() {
		for _, f := range m.formats {
			if !validSelector(f.format) {
				panic(selectorError{})
			}
		}
		formatAst := formatVariantSelector(m.formats, candidate, c.cfg.Prefix)
		container.WalkRules(func(r *Node) {
			if inKeyframes(r) {
				return
			}
			sel, ok := finalizeSelector(r.Selector, formatAst, candidate, c.cfg.Separator)
			if !ok {
				r.Remove()
				return
			}
			r.Selector = sel
		})
	})
	if threw || len(container.Nodes) == 0 {
		return nil
	}
	nm := *m
	nm.node = container.Nodes[0]
	nm.node.Parent = nil
	return &nm
}

// generateRules generates the rules of the candidates (in the given order).
func (c *Context) generateRules(candidates []string) {
	if c.builder != nil {
		c.builder.ctx = c
	}
	for _, cand := range candidates {
		if c.notClassCache[cand] {
			continue
		}
		if _, ok := c.candidateRuleCache[cand]; ok {
			continue
		}
		matches := c.matchesOf(cand)
		if len(matches) == 0 {
			c.notClassCache[cand] = true
			continue
		}
		c.classCache[cand] = true
		c.classMatches[cand] = matches
		var rules []*sortedRule
		for _, m := range matches {
			rule := m.node
			if m.options.RespectImportant {
				if imp, ok := c.cfg.Important.(bool); ok && imp {
					container := &Node{Type: RootNode}
					container.Append(rule.Clone())
					container.WalkRules(func(r *Node) {
						if inKeyframes(r) {
							return
						}
						r.WalkDecls(func(d *Node) {
							if d.Parent.Type == RuleNode && !inKeyframes(d.Parent) {
								d.Important = true
							}
						})
					})
					rule = container.Nodes[0]
					rule.Parent = nil
				} else if s, ok := c.cfg.Important.(string); ok {
					container := &Node{Type: RootNode}
					container.Append(rule.Clone())
					container.WalkRules(func(r *Node) {
						if inKeyframes(r) {
							return
						}
						var sels []string
						for _, x := range r.Selectors() {
							sels = append(sels, applyImportantSelector(x, s))
						}
						r.Selector = joinSelectors(r.Selector, sels)
					})
					rule = container.Nodes[0]
					rule.Parent = nil
				}
			}
			sr := &sortedRule{sort: m.sort, node: rule}
			rules = append(rules, sr)
			c.ruleCache = append(c.ruleCache, sr)
		}
		c.candidateRuleCache[cand] = rules
	}
}

// sortCandidates sorts like JS string comparison (UTF-16 code units).
func sortCandidates(cands []string) []string {
	out := append([]string{}, cands...)
	key := func(s string) string {
		if s == notOnDemand {
			return "*"
		}
		return s
	}
	slices.SortFunc(out, func(a, b string) int {
		ka, kb := key(a), key(b)
		switch {
		case ka == kb:
			return strings.Compare(a, b) // notOnDemand comes before a "*" in content
		case utf16Less(ka, kb):
			return -1
		}
		return 1
	})
	return out
}
