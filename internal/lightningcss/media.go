// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's media queries
// (src/media_query.rs). Their conditions are in query.go.

package lightningcss

import "slices"

// MediaList is a comma-separated media query list.
type MediaList []MediaQuery

// MediaQuery is one media query.
type MediaQuery struct {
	Qualifier string // "", "only", "not"
	MediaType string // "all" when absent
	Condition *QueryCondition
}

func parseMediaList(p *Parser) (MediaList, error) {
	var list MediaList
	if p.IsExhausted() {
		return list, nil
	}
	for {
		q, err := ParseUntilBefore(p, DelimComma, parseMediaQuery)
		if err != nil && !isEOFErr(err) {
			return nil, err
		}
		if err != nil {
			return list, nil
		}
		list = append(list, q)
		if _, err := p.Next(); err != nil { // a comma otherwise
			return list, nil
		}
	}
}

func parseMediaQuery(p *Parser) (MediaQuery, error) {
	q, err := TryParse(p, func(p *Parser) (MediaQuery, error) {
		var q MediaQuery
		_ = p.Try(func(p *Parser) (err error) { q.Qualifier, err = expectOneOf(p, "only", "not"); return err })
		id, err := p.ExpectIdent()
		switch l := toLower(id); l {
		case "all", "print", "screen":
			id = l
		}
		q.MediaType = id
		return q, err
	})
	if err != nil {
		q = MediaQuery{MediaType: "all"}
		q.Condition, err = parseConditionRecover(p, mediaQuery, true)
		return q, err
	}
	if p.Try(func(p *Parser) error { return p.ExpectIdentMatching("and") }) == nil {
		q.Condition, err = parseConditionRecover(p, mediaQuery, false)
	}
	return q, err
}

func (q MediaQuery) alwaysMatches() bool { return q == MediaQuery{MediaType: "all"} }

func (q MediaQuery) neverMatches() bool { return q == MediaQuery{Qualifier: "not", MediaType: "all"} }

func (l MediaList) alwaysMatches() bool {
	return !slices.ContainsFunc(l, func(q MediaQuery) bool { return !q.alwaysMatches() })
}

func (l MediaList) neverMatches() bool {
	return len(l) > 0 && !slices.ContainsFunc(l, func(q MediaQuery) bool { return !q.neverMatches() })
}

func (q MediaQuery) equal(o MediaQuery) bool {
	return q.Qualifier == o.Qualifier && q.MediaType == o.MediaType && q.Condition.equal(o.Condition)
}

func (l MediaList) equal(o MediaList) bool { return slices.EqualFunc(l, o, MediaQuery.equal) }

// prefixResolution is MediaList::transform_resolution: a query for a resolution
// comes a second time, before it, for the browsers that only know a prefixed one.
func (l MediaList) prefixResolution(t Targets) MediaList {
	prefixes := t.Prefixes(PrefixNone, "AtResolution") &^ PrefixNone
	if prefixes == 0 {
		return l
	}
	for i := 0; i < len(l); i++ {
		q := l[i]
		if q.Condition == nil || !q.Condition.hasResolution() {
			continue
		}
		prefixes.each(func(vp VendorPrefix) {
			prefixed := q
			prefixed.Condition = q.Condition.clone()
			prefixed.Condition.prefixResolution(vp)
			if !slices.ContainsFunc(l, prefixed.equal) {
				l = slices.Insert(l, i, prefixed)
			}
			i++ // upstream skips a query if it has the prefixed one already
		})
	}
	return l
}

func (p *Printer) writeMediaList(l MediaList) {
	if len(l) == 0 {
		p.WriteString("not all")
		return
	}
	for i, q := range l {
		if i > 0 {
			p.Delim(',', false)
		}
		p.writeMediaQuery(q)
	}
}

func (p *Printer) writeMediaQuery(q MediaQuery) {
	if q.Qualifier != "" {
		p.WriteString(q.Qualifier)
		p.WriteByte(' ')
	}
	typed := q.Qualifier != "" || q.MediaType != "all"
	if typed || q.Condition == nil {
		p.WriteString(q.MediaType)
	}
	if q.Condition == nil {
		return
	}
	if typed {
		p.WriteString(" and ")
	}
	p.parens(typed && q.Condition.Kind == condOr, func() { p.writeCondition(q.Condition, mediaQuery) })
}
