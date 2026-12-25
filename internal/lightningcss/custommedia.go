// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's @custom-media rule
// (src/rules/custom_media.rs) and of what puts it into the media queries that
// name it (process_condition in src/media_query.rs).

package lightningcss

import (
	"slices"
	"strings"
)

// CustomMediaRule is @custom-media.
type CustomMediaRule struct {
	loc
	Name  string // with its hyphens
	Query MediaList
}

func (*CustomMediaRule) isRule() {}

// customMediaRules returns the rules by name. Upstream takes only those that
// are not in another rule, wherever they stand, and the last one of a name.
func customMediaRules(rules []Rule) map[string]*CustomMediaRule {
	m := map[string]*CustomMediaRule{}
	for _, r := range rules {
		if r, ok := r.(*CustomMediaRule); ok {
			m[r.Name] = r
		}
	}
	return m
}

// applyCustomMedia is MediaList::transform_custom_media, for the rule at pos.
func (l MediaList) applyCustomMedia(ctx *minifyContext, pos int) *Error {
	for i := range l {
		q := &l[i]
		if q.Condition == nil {
			continue
		}
		c := customMedia{ctx: ctx, pos: pos, query: q}
		q.Condition = q.Condition.clone()
		used, err := c.apply(q.Condition)
		if err != nil {
			return err
		}
		if !used {
			q.Condition = nil
		}
	}
	return nil
}

// customMedia is what process_condition carries along.
type customMedia struct {
	ctx   *minifyContext
	pos   int         // of the rule with the query
	query *MediaQuery // whose condition it is
	seen  []string    // the names that are being replaced
}

// apply is process_condition. It reports whether anything of the condition is
// left: a custom query such as "screen" becomes the type of the media query.
func (m *customMedia) apply(c *QueryCondition) (used bool, err *Error) {
	switch c.Kind {
	case condNot:
		used, err := m.apply(c.Children[0])
		if err != nil {
			return false, err
		}
		if !used {
			// Only a media type is left, so the "not" moves there.
			if m.query.Qualifier == "not" {
				m.query.Qualifier = ""
			} else {
				m.query.Qualifier = "not"
			}
			return false, nil
		}
		if inner := c.Children[0]; inner.Kind == condNot {
			*c = *inner.Children[0]
		}
	case condAnd, condOr:
		c.Children = slices.DeleteFunc(c.Children, func(child *QueryCondition) bool {
			used, e := m.apply(child)
			if e != nil {
				err = e
			}
			return !used
		})
		// Upstream crashes if none is left.
		return len(c.Children) > 0, err
	case condFeature:
		if name := c.Feature.name.name; c.Feature.value == nil && strings.HasPrefix(name, "--") {
			return m.replace(c, name)
		}
	}
	return true, nil
}

// replace puts the custom query name in the place of c.
func (m *customMedia) replace(c *QueryCondition, name string) (used bool, err *Error) {
	if slices.Contains(m.seen, name) {
		return false, &Error{Message: "Circular custom media query " + name + " detected"}
	}
	rule := m.ctx.customMedia[name]
	if rule == nil {
		return false, &Error{Message: "Custom media query " + name + " is not defined"}
	}
	if m.seen = append(m.seen, name); len(m.seen) > maxDepth {
		panic(tooMuch{tooDeepMedia, m.pos})
	}
	var conditions []*QueryCondition
	for _, q := range rule.Query {
		if q.MediaType != "all" || q.Qualifier != "" {
			switch {
			case m.query.MediaType == "all" && m.query.Qualifier == "not":
				err = nil // "not all" never matches
				continue
			case m.query.MediaType == "all":
				m.query.MediaType, m.query.Qualifier = q.MediaType, q.Qualifier
			case m.query.MediaType != q.MediaType || m.query.Qualifier != q.Qualifier:
				err = &Error{Message: "Boolean logic with media types in @custom-media rules is not supported by Lightning CSS"}
				continue
			}
		}
		if q.Condition != nil {
			if m.ctx.conditions += q.Condition.size(); m.ctx.conditions > maxConditions {
				panic(tooMuch{tooMuchMedia, m.pos})
			}
			condition := q.Condition.clone()
			if _, e := m.apply(condition); e != nil {
				err = e
			}
			conditions = append(conditions, condition)
		}
	}
	m.seen = m.seen[:len(m.seen)-1]
	switch {
	case err != nil || len(conditions) == 0:
		return false, err
	case len(conditions) == 1:
		*c = *conditions[0]
	default:
		*c = QueryCondition{Kind: condOr, Children: conditions}
	}
	return true, nil
}
