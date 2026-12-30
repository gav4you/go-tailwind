package go4wind

import (
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds pages that a phone shows very small, although they are made for small
// screens too:
//
//	<head>
//		<title>Shop</title>
//		<link rel="stylesheet" href="/app.css">
//	</head>
//	<body class="p-4 md:flex">
//
// A phone lays such a page out as if its screen were 980 pixels wide, and then makes it as
// much smaller as it takes to fit. Most pages needed that when phones began to show them. So
// md:flex is on, and nobody can read the text. With one line in its head a page says that it
// doesn't need that:
//
//	<meta name="viewport" content="width=device-width, initial-scale=1">

// smallPages has the pages of the project that lack the line.
type smallPages struct {
	all  []*smallPage
	seen map[spot]*smallPage // by where <head> is
	// names has hidden with the variants of each class, md:hidden for md:flex, for the files
	// with the same extension.
	names map[string]map[string]bool
}

// smallPage is a page, or all of those that have the same <head>.
type smallPage struct {
	*doc
	pos      int
	names    map[string]bool // as in smallPages, for its own classes
	isKnown  bool            // all that is in the <head> is known
	isFine   bool            // it has the line
	isStyled bool            // it loads a stylesheet, or a script that can make one
	hasSheet bool            // it does load a stylesheet
}

const (
	viewportTag = `<meta name="viewport" content="width=device-width, initial-scale=1">`
	viewport    = "viewport" // what it is called in problems and in CheckOptions.Ignore
)

var (
	viewportRe = lazyregexp.New(`(?i)<meta\b[^>]*\bviewport\b`)
	sheetRe    = lazyregexp.New(`(?i)<link\b[^>]*\bstylesheet\b`)
	stylerRe   = lazyregexp.New(`(?i)<(?:link|style|script)\b`)
	// headRe matches what can be in a <head> without adding a tag that isn't written there.
	// A comment of a template is an empty {{ }} by then.
	headRe = lazyregexp.New(`(?is)<(title|style|script)\b[^>]*/>|<title\b.*?</title\s*>|<style\b.*?</style\s*>|<script\b.*?</script\s*>|` +
		`</?(?:meta|link|base|noscript|template)\b(?:[^>"']|"[^"]*"|'[^']*')*>|` +
		`\{\{-?\s*(?:(?:if|else|end|with|range|break|continue|define)\b[^}]*|\$\w+\s*:?=[^}]*)?-?\}\}`)
	// byWidth is about nothing but the screens that a class is for.
	byWidth = topic{props: setOf("display"), matters: func(setting, compound) bool { return false }}
)

// kindOf returns the extension of the files that a text is from.
func (d *doc) kindOf() string {
	if d.page != nil {
		return ".templ"
	}
	return filepath.Ext(d.file)
}

// look notes the pages in a file, or the page, that lack the line.
func (t *smallPages) look(c *checker, d *doc) {
	if d.isApart || !isMarkup(d) {
		return
	}
	plain, all := c.boxes(d)
	kind := d.kindOf()
	if t.names[kind] == nil {
		t.names[kind] = map[string]bool{}
	}
	if d.page == nil { // most classes of the pages are in files too
		c.noteVariants(t.names[kind], all)
	}
	if !strings.Contains(plain, "<head") {
		return
	}
	isFine := viewportRe.MatchString(plain)
	for _, b := range all {
		if b.tag != "head" {
			continue
		}
		at := b.spot(b.start)
		if mailRe.MatchString(at.file) { // phones show mails in their own way
			continue
		}
		p := t.seen[at]
		if p == nil {
			p = &smallPage{}
			t.seen[at], t.all = p, append(t.all, p)
		}
		if p.doc == nil || p.page == nil && d.page != nil { // a page knows more than a file
			*p = smallPage{doc: d, pos: b.start, names: map[string]bool{}}
		}
		if p.isFine = p.isFine || isFine; p.isFine || b.isOpen || b.isPartOfPage() || !isWholeHead(plain[b.end:b.inside]) {
			continue
		}
		p.isKnown = true
		p.isStyled = p.isStyled || stylerRe.MatchString(plain)
		p.hasSheet = p.hasSheet || sheetRe.MatchString(plain)
		c.noteVariants(p.names, all)
	}
}

// isMarkup reports whether a text has HTML as a browser gets it, except for what a template
// writes there.
func isMarkup(d *doc) bool {
	switch ext := d.kindOf(); ext {
	case ".go", ".jsx", ".ts", ".mts", ".cts", ".tsx", ".mdx", ".vue", ".svelte", ".astro", ".gsx", ".vugu":
		return false
	default:
		return !filekind.IsScript(ext) && (d.page != nil || filekind.IsCode(d.file))
	}
}

// isPartOfPage reports whether a <head> isn't that of a whole page: it is inside of
// something else, or htmx takes it out of an answer.
func (b *box) isPartOfPage() bool {
	for up := b.around; up != nil; up = up.around {
		if up.tag != "html" {
			return true
		}
	}
	return strings.Contains(b.text, "hx-")
}

// isWholeHead reports whether all tags of a <head> are written there. A component can have
// more, and so can what else a template puts there.
func isWholeHead(inside string) bool {
	return strings.TrimSpace(headRe.ReplaceAllString(strings.TrimPrefix(inside, ">"), "")) == ""
}

// noteVariants notes hidden with the variants of each class.
func (c *checker) noteVariants(names map[string]bool, all []*box) {
	add := func(class string) {
		if !strings.Contains(class, c.separator) {
			return
		}
		parts := splitOutside(class, c.separator)
		parts[len(parts)-1] = strings.TrimPrefix(c.Full("hidden"), c.lead())
		if name := strings.Join(parts, c.separator); !names[name] && c.Has(class) {
			names[name] = true
		}
	}
	for _, b := range all {
		for _, w := range b.classes {
			add(w.Text)
		}
		for _, w := range b.perhaps {
			add(w.Text)
		}
	}
}

func (t *smallPages) problems(c *checker) (findings, error) {
	small := slices.DeleteFunc(t.all, func(p *smallPage) bool { return !p.isKnown || p.isFine || !p.isStyled })
	if len(small) == 0 || c.isIgnored(viewport) {
		return nil, nil
	}
	names := map[string]bool{}
	for _, p := range small {
		maps.Copy(t.names[p.kindOf()], p.names)
	}
	for _, p := range small {
		maps.Copy(names, t.names[p.kindOf()])
	}
	l, err := c.layout(names, byWidth)
	if err != nil {
		return nil, err
	}
	all := findings{}
	for _, p := range small {
		// Else nobody may have thought of a phone. A page for signing in often has no such
		// class, but the others that have the same stylesheet do.
		if l.isForScreens(p.names) || p.hasSheet && l.isForScreens(t.names[p.kindOf()]) {
			all.add(c, p.doc, p.pos, Problem{Class: viewport, Message: "a phone shows this page 980 pixels wide and very small, because its <head> lacks " + viewportTag})
		}
	}
	return all, nil
}

// addViewport is the repair that writes the line into the <head> at a place in a file.
func addViewport(d *doc, start int) intellisense.Repair {
	at := min(start+len(tagFrom(d.src, start))+1, len(d.src))
	blank := d.src[at : len(d.src)-len(strings.TrimLeft(d.src[at:], " \t\r\n"))]
	if i := strings.IndexByte(blank, '\n'); i >= 0 {
		blank = blank[:i+1] + blank[strings.LastIndexByte(blank, '\n')+1:]
	}
	tag := viewportTag
	if d.kindOf() == ".templ" {
		tag = strings.TrimSuffix(tag, ">") + "/>" // as templ fmt has it
	}
	return intellisense.Repair{Title: "Add " + viewportTag, Edits: []intellisense.Edit{{Start: at, End: at, Text: blank + tag}}}
}

// isForScreens reports whether one of these classes is only for screens of some widths.
func (l *layout) isForScreens(names map[string]bool) bool {
	for name := range names {
		if slices.ContainsFunc(l.own[name], func(s setting) bool { return s.from > 0 || s.to < math.Inf(1) }) {
			return true
		}
	}
	return false
}
