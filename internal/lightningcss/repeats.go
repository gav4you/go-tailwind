// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import "slices"

// Upstream minifies some things again each time that something is added at their
// end. For thousands of rules in a row that belong together, such as the classes
// for one screen size, it takes most of the time. What is here gives the same
// result with less work.

// minifiedRules is what a rule such as @media knows about its list. When another
// rule with the same query follows, upstream adds the rules of that one and
// minifies the whole list again. Most rules at the front have become what they
// stay by then.
type minifiedRules struct {
	size   int // of the list after it has been minified the last time
	stable int // how many rules at the front stay the same if it is minified again
	// earlier has the stable rules, and those of the last time after them.
	earlier earlierRules
	// categories has the last ones after each stable rule.
	categories []categories

	// While the list is being minified, old is how many of the rules that are
	// not stable have been in it before. rule is the current one if it can
	// become stable, and decls is what it had before.
	old   int
	rule  Rule
	decls DeclarationBlock
}

// minify minifies the list, which can have new rules at its end.
func (l *minifiedRules) minify(rules []Rule, ctx *minifyContext, parentIsUnused bool) []Rule {
	if l.size == 0 || ctx.noShortcuts {
		rules = minifyRules(rules, ctx, parentIsUnused)
		l.size = len(rules)
		return rules
	}
	if ctx.extra.len() > 0 {
		l.stable = 0 // the first style rule takes over what declarations before the list left
	}
	in := slices.Clone(rules[l.stable:])
	l.old = l.size - l.stable
	for _, r := range in[:l.old] {
		ctx.repeats += weight(r)
	}
	l.earlier.cut(l.stable)
	if l.categories = l.categories[:l.stable]; l.stable > 0 {
		ctx.setCategories(l.categories[l.stable-1])
	}
	rules = minifyMoreRules(l, rules[:l.stable], in, ctx, parentIsUnused)
	l.size = len(rules)
	return rules
}

// next is called before the rule at i is minified, when rules are done.
func (l *minifiedRules) next(i int, rule Rule, rules []Rule, ctx *minifyContext) {
	if l == nil {
		return
	}
	l.done(rules, ctx)
	if i >= l.old || len(rules) != l.stable || ctx.extra.len() > 0 {
		return
	}
	switch r := rule.(type) {
	case *StyleRule:
		if len(r.Rules) > 0 {
			return
		}
		l.decls = r.Decls.clone()
	case *NestedDeclarationsRule:
		l.decls = r.Decls.clone()
	case interface{ isStable() bool }: // with a list of its own
		if !r.isStable() {
			return
		}
	case *ignoredRule:
	default:
		return
	}
	l.rule = rule
	ctx.changedCategories()
}

// done is called after a rule has been minified. The rule is stable if those
// before it are, and it came out as it went in.
func (l *minifiedRules) done(rules []Rule, ctx *minifyContext) {
	if l == nil || l.rule == nil {
		return
	}
	rule := l.rule
	l.rule = nil
	if len(rules) != l.stable+1 || rules[l.stable] != rule || ctx.extra.len() > 0 {
		return
	}
	var decls *DeclarationBlock
	switch r := rule.(type) {
	case *StyleRule:
		decls = &r.Decls
	case *NestedDeclarationsRule:
		decls = &r.Decls
	}
	if decls != nil && (!declarationBlocksEqual(decls, &l.decls) || decls.dependsOnRuleBefore()) {
		return
	}
	c := ctx.changedCategories()
	if l.stable > 0 {
		c = l.categories[l.stable-1].then(c)
	}
	l.categories = append(l.categories[:l.stable], c)
	l.stable++
}

// changed is called when the rule at a place has taken in another one.
func (l *minifiedRules) changed(place int) {
	if l != nil {
		l.stable = min(l.stable, place)
	}
}

// dropped is called when the rule at a place is gone. It matters if the rules
// after it got their last category from it.
func (l *minifiedRules) dropped(place int) {
	if l == nil || place < 0 || place >= l.stable {
		return
	}
	var before categories
	if place > 0 {
		before = l.categories[place-1]
	}
	if l.categories[place] != before {
		l.stable = place
	}
}

func (r *MediaRule) isStable() bool     { return r.list.stable == len(r.Rules) }
func (r *SupportsRule) isStable() bool  { return r.list.stable == len(r.Rules) }
func (r *ContainerRule) isStable() bool { return r.list.stable == len(r.Rules) }

func (d *DeclarationBlock) clone() DeclarationBlock {
	return DeclarationBlock{Important: slices.Clone(d.Important), Normal: slices.Clone(d.Normal), size: d.size}
}

// dependsOnRuleBefore reports whether what becomes of the declarations can depend
// on the rule before. The handlers for sides remember if the last one was
// physical (margin-left) or logical (margin-inline-start), also from one rule to
// the next, but a shorthand such as margin doesn't change it.
func (d *DeclarationBlock) dependsOnRuleBefore() bool {
	for _, list := range [...][]Property{d.Normal, d.Important} {
		for i := 0; i < len(list)-1; i++ {
			switch list[i].propName() {
			case "margin", "padding", "scroll-margin", "scroll-padding", "inset", "border":
				return true
			}
		}
	}
	return false
}

// categories are the last categories of some rules, with four bits for each
// handler: none if no rule has a property for it.
type categories uint64

// then returns the last categories if other rules follow.
func (c categories) then(next categories) categories {
	for bits := categories(0xf); bits != 0; bits <<= 4 {
		if next&bits != 0 {
			c = c&^bits | next&bits
		}
	}
	return c
}

func (ctx *minifyContext) lastCategories() []*lastCategory {
	if ctx.normal == nil {
		return nil
	}
	normal, important := ctx.normal.categories(), ctx.important.categories()
	return append(normal[:], important[:]...)
}

// changedCategories returns the last categories of the rules since the last call.
func (ctx *minifyContext) changedCategories() (c categories) {
	for i, last := range ctx.lastCategories() {
		if last.changed {
			c |= categories(last.category+1) << (4 * i)
			last.changed = false
		}
	}
	return c
}

// setCategories does what the rules with these last categories do.
func (ctx *minifyContext) setCategories(c categories) {
	for i, last := range ctx.lastCategories() {
		if n := c >> (4 * i) & 0xf; n != 0 {
			last.change(category(n - 1))
		}
	}
}

// maxRepeats is how many rules, selectors and declarations are minified again
// because others have been added, for a style sheet of this size. Long ones count
// for several. After that, rules that could be put together stay as they are. The
// most that a real one took was 30,162.
func maxRepeats(size int) int { return room * (200_000 + size/10) }

func (ctx *minifyContext) mayRepeat() bool { return ctx.repeats < ctx.mostRepeats }

// weight is what a rule counts as, with all that is in it, when it is minified
// again: about the time that it takes.
func weight(r Rule) int {
	n := 1
	switch r := r.(type) {
	case *StyleRule:
		n += len(r.Selectors) + countParts(r.Selectors)/5 + r.Decls.weight() + weights(r.Rules)
	case *NestedDeclarationsRule:
		n += r.Decls.weight()
	case *KeyframesRule:
		for i := range r.Keyframes {
			n += 1 + r.Keyframes[i].Decls.weight()
		}
	case *NestRule:
		n += weight(r.Style)
	case *MediaRule:
		n += weights(r.Rules)
	case *SupportsRule:
		n += weights(r.Rules)
	case *ContainerRule:
		n += weights(r.Rules)
	case *LayerBlockRule:
		n += weights(r.Rules)
	case *StartingStyleRule:
		n += weights(r.Rules)
	case *ScopeRule:
		n += weights(r.Rules)
	case *MozDocumentRule:
		n += weights(r.Rules)
	}
	return n
}

func weights(rules []Rule) (n int) {
	for _, r := range rules {
		n += weight(r)
	}
	return n
}

// weight is what declarations count as, and a long value for each 20 bytes.
func (d *DeclarationBlock) weight() int { return d.Len() + d.size/20 }

func (e *extraDecls) len() int { return len(e.dark) + len(e.supports) }

// compatibleRules remembers how many selectors at the front of a rule work in all
// targets, or -1 if one doesn't. It is for rules that take in many others.
type compatibleRules map[*StyleRule]int

func (m compatibleRules) has(r *StyleRule, t Targets) bool {
	if len(r.Selectors) < 10 {
		return selectorsCompatible(r.Selectors, t)
	}
	n := m[r]
	if n >= 0 {
		if n = min(n, len(r.Selectors)); selectorsCompatible(r.Selectors[n:], t) {
			n = len(r.Selectors)
		} else {
			n = -1
		}
		m[r] = n
	}
	return n >= 0
}

// earlierRules has the style rules of a list by their hashKey, to find the one
// that a later rule replaces.
type earlierRules struct {
	byKey map[string][]earlierRule
	added []addedRule // in the order in which they came
}

// earlierRule is what a rule was when it came to its place in the list. Since
// then it may have become part of the rule before it.
type earlierRule struct {
	place     int
	selectors SelectorList
}

type addedRule struct {
	place int
	key   string
}

// add adds the last rule of the list and drops the one that it replaces, which
// has the same selectors and properties. A rule that became part of the one
// before it leaves its place to the next. If the two are alike, the next one is
// taken for the one to drop: a mistake of upstream's. It returns the place of the
// one that it drops, or -1.
func (m *earlierRules) add(rules []Rule) (dropped int) {
	dropped = -1
	last := len(rules) - 1
	r := rules[last].(*StyleRule)
	key := r.hashKey()
	same := m.byKey[key]
	for i, e := range same {
		if e.place > last || !listEqual(e.selectors, r.Selectors) {
			continue
		}
		if other, ok := rules[e.place].(*StyleRule); ok && r.isDuplicate(other) {
			dropped = e.place
			rules[dropped] = &ignoredRule{}
			same = slices.Delete(same, i, i+1)
			break
		}
	}
	if len(same) == 100 {
		// Real stylesheets don't have that many, and all are looked at.
		same = same[1:]
	}
	if m.byKey == nil {
		m.byKey = map[string][]earlierRule{}
	}
	m.byKey[key] = append(same, earlierRule{last, r.Selectors})
	m.added = append(m.added, addedRule{last, key})
	return dropped
}

// cut forgets all rules from a place on.
func (m *earlierRules) cut(place int) {
	n := len(m.added)
	for ; n > 0 && m.added[n-1].place >= place; n-- {
		key := m.added[n-1].key
		m.byKey[key] = slices.DeleteFunc(m.byKey[key], func(e earlierRule) bool { return e.place >= place })
	}
	m.added = m.added[:n]
}
