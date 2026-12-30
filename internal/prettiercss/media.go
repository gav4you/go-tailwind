package prettiercss

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of postcss-media-query-parser 0.2.3 (dist/parsers.js), and of the parts for media
// queries of printer-postcss.js.

// media is a node of a media query.
type media struct {
	kind  mediaKind
	text  string // node.value
	nodes []*media
}

type mediaKind uint8

const (
	unknownMedia mediaKind = iota
	typeMedia
	featureExpressionMedia
	keywordMedia
	urlMedia
	queryMedia
)

var (
	errMedia   = errors.New("the media query has a syntax error")
	mediaURLRe = lazyregexp.New(`^[\s\v\x{feff}\pZ]*url[\s\v\x{feff}\pZ]*\(`)
	spacesRe   = lazyregexp.New(` +`)
	urlStartRe = lazyregexp.New(`^url\([\s\v\x{feff}\pZ]+`)
	urlEndRe   = lazyregexp.New(`[\s\v\x{feff}\pZ]+\)$`)
)

// parseMedia is parseMediaList.
func parseMedia(s string) ([]*media, error) {
	var list []*media
	if m := mediaURLRe.FindStringIndex(s); m != nil {
		i := m[1]
		for level := 1; level > 0; i++ {
			if i >= len(s) {
				return nil, errMedia // postcss-media-query-parser would look for the end for ever
			}
			switch s[i] {
			case '(':
				level++
			case ')':
				level--
			}
		}
		list = append(list, &media{kind: urlMedia, text: trim(s[:i])})
		s = s[i:]
	}
	level, start := 0, 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) {
			switch s[i] {
			case '(':
				level++
			case ')':
				level--
			}
			if level != 0 || s[i] != ',' {
				continue
			}
		}
		nodes, err := parseMediaQuery(s[start:i])
		if err != nil {
			return nil, err
		}
		list = append(list, &media{kind: queryMedia, text: trim(s[start:i]), nodes: nodes})
		start = i + 1
	}
	return list, nil
}

func parseMediaQuery(s string) ([]*media, error) {
	var list []*media
	level, start := 0, -1 // start is where a node begins
	known := map[*media]bool{}
	for i, r := range s {
		end := i + utf8.RuneLen(r)
		if start < 0 {
			if jsmath.IsSpace(r) {
				continue
			}
			start = i
			if r == '(' {
				level++
			}
		} else {
			switch r {
			case '{', '(':
				level++
			case ')', '}':
				level--
			}
		}
		if next, _ := utf8.DecodeRuneInString(s[end:]); level != 0 || r != ')' && end < len(s) && !jsmath.IsSpace(next) {
			continue
		}
		n := &media{text: s[start:end]}
		switch {
		case s[start] == '(':
			n.kind = featureExpressionMedia
			var err error
			if n.nodes, err = parseMediaFeature(n.text); err != nil {
				return nil, err
			}
			known[n] = true
		case n.text == "not" || n.text == "only" || n.text == "and":
			n.kind = keywordMedia
			known[n] = true
		}
		list = append(list, n)
		start = -1
	}

	// What the others are depends on what is around them
	set := func(n *media, kind mediaKind) { n.kind, known[n] = kind, true }
	at := func(i int) *media {
		if i < len(list) {
			return list[i]
		}
		return nil
	}
	is := func(n *media, kind mediaKind) bool { return n != nil && known[n] && n.kind == kind }
	for i, n := range list {
		if known[n] {
			continue
		}
		if i > 0 {
			before, after := list[i-1], at(i+1)
			switch {
			case is(before, featureExpressionMedia):
				set(n, keywordMedia)
			case before.text == "not" || before.text == "only":
				set(n, typeMedia)
			case before.text == "and":
				set(n, featureExpressionMedia)
			case is(before, typeMedia):
				if is(after, featureExpressionMedia) {
					set(n, keywordMedia)
				} else {
					set(n, featureExpressionMedia)
				}
			}
			continue
		}
		switch one, two, three := at(1), at(2), at(3); {
		case one == nil, is(one, featureExpressionMedia), is(one, keywordMedia):
			set(n, typeMedia)
		case is(two, featureExpressionMedia):
			set(n, typeMedia)
			set(one, keywordMedia)
		case is(two, keywordMedia):
			set(n, keywordMedia)
			set(one, typeMedia)
		case is(three, featureExpressionMedia):
			set(n, keywordMedia)
			set(one, typeMedia)
			set(two, keywordMedia)
		}
	}
	return list, nil
}

// parseMediaFeature reads what is in parentheses: the name, and behind a colon the value.
func parseMediaFeature(s string) ([]*media, error) {
	if len(s) > 1 && s[len(s)-1] == ')' {
		s = s[1 : len(s)-1]
	}
	// The modes that the parser is in. A string counts only within braces
	type mode struct {
		quote  byte // of a string
		braces bool
	}
	modes := []mode{{}}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' || c == '"' {
			if top := modes[len(modes)-1]; top.braces {
				modes = append(modes, mode{quote: c})
			} else if top.quote == c && (i == 0 || s[i-1] != '\\') {
				modes = modes[:len(modes)-1]
			}
		}
		if c == '{' {
			modes = append(modes, mode{braces: true})
		} else if c == '}' {
			if modes = modes[:len(modes)-1]; len(modes) == 0 {
				return nil, errMedia
			}
		}
		if c == ':' && modes[len(modes)-1] == (mode{}) {
			return []*media{{text: trim(s[:i])}, {text: ":"}, {text: trim(s[i+1:])}}, nil
		}
	}
	return []*media{{text: trim(s)}}, nil
}

func printMedia(queries []*media) doc {
	var parts list
	for i, q := range queries {
		if q.kind == urlMedia {
			parts = append(parts, adjustStrings(urlEndRe.ReplaceAllString(urlStartRe.ReplaceAllString(q.text, "url("), ")")))
			continue
		}
		if q.text == "" {
			continue
		}
		var words []string
		for _, n := range q.nodes {
			text := n.text
			switch {
			case n.kind == typeMedia:
				text = adjustNumbers(adjustStrings(text))
			case n.kind == keywordMedia:
				text = adjustStrings(text)
			case n.nodes != nil:
				text = "(" + lower(adjustStrings(spacesRe.ReplaceAllString(n.nodes[0].text, " ")))
				if len(n.nodes) > 1 {
					text += ": " + adjustNumbers(adjustStrings(n.nodes[2].text))
				}
				text += ")"
			}
			words = append(words, text)
		}
		query := strings.Join(words, " ")
		if i < len(queries)-1 {
			query += ","
		}
		parts = append(parts, query)
	}
	return group(indent(join(line, parts)))
}
