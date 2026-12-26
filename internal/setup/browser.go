package setup

import (
	"cmp"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file reads what a project has for Tailwind's script for the browser, which
// makes the styles while a page loads:
//
//	<script src="https://cdn.tailwindcss.com?plugins=forms"></script>
//	<script>tailwind.config = { darkMode: 'class' }</script>
//	<style type="text/tailwindcss">@layer utilities { … }</style>
//
// It can be in a page, in a template or in Go code, and in several files.

// page is a file that has something for the script.
type page struct {
	file    string
	line    int      // the first that has something
	version int      // of Tailwind that it loads, or 0
	plugins []string // that the address asks for
	config  *object  // what it assigns to tailwind.config
	styles  []string // of <style type="text/tailwindcss">
	unclear string   // what could not be read, or ""
}

func (p *page) String() string { return fmt.Sprintf("%s:%d", p.file, p.line) }

// object is a JavaScript object in a page.
type object struct {
	text   string
	script string // all of the <script> that it is in, or ""
}

var (
	loadsRe   = lazyregexp.New("(?i)\\bsrc\\\\?[\"']?\\s*[=(:,]\\s*[{(]?\\s*\\\\?[\"'`]?[^\\s\"'`<>\\\\]*(cdn\\.tailwindcss\\.com|@tailwindcss/browser)([^\\s\"'`<>\\\\)]*)")
	pluginsRe = lazyregexp.New(`[?&]plugins=([^&#]+)`)
	configRe  = lazyregexp.New(`\btailwind\.config((?:\.\w+|\[[^\]\n]*\])*)\s*(?:\|\|)?=\s*`)
	scriptRe  = lazyregexp.New(`(?i)<(/?)script\b[^>]*>`)
	styleRe   = lazyregexp.New(`(?is)<style\b[^>]*\btype\s*=\s*["']?text/tailwindcss\b[^>]*>(.*?)</style\b`)
	filledRe  = lazyregexp.New("\\{\\{|\\{%|<%|`\\s*\\+|\\+\\s*`")
)

// readPage reads a file. It returns nil if there is nothing for the script in it.
func readPage(file, text string) *page {
	if !strings.Contains(strings.ToLower(text), "tailwind") {
		return nil // as in most files, and what follows is slow
	}
	code := classfind.WithoutComments(text) // everything stays in its place
	p, first := page{file: file}, len(text)
	if m := loadsRe.FindStringSubmatchIndex(code); m != nil {
		first, p.version = m[0], 3
		if code[m[2]] == '@' {
			p.version = 4
		}
		if q := pluginsRe.FindStringSubmatch(html.UnescapeString(code[m[4]:m[5]])); q != nil {
			for name := range strings.SplitSeq(q[1], ",") {
				name, _, _ = strings.Cut(name, "@") // the version
				p.plugins = append(p.plugins, name)
			}
		}
	}
	for _, m := range configRe.FindAllStringSubmatchIndex(code, -1) {
		first = min(first, m[0])
		isAll := m[2] == m[3] // not tailwind.config.theme = …
		if end := closing(code, m[1]); isAll && end > 0 && !filledRe.MatchString(text[m[1]:end]) {
			p.config = &object{text[m[1]:end], scriptAround(text, m[0])}
		} else {
			p.unclear = "settings"
		}
	}
	for _, m := range styleRe.FindAllStringSubmatchIndex(code, -1) {
		first = min(first, m[0])
		switch style := text[m[2]:m[3]]; {
		case filledRe.MatchString(style):
			p.unclear = "styles"
		case strings.TrimSpace(style) != "":
			p.styles = append(p.styles, style)
		}
	}
	if first == len(text) {
		return nil
	}
	p.line = strings.Count(text[:first], "\n") + 1
	return &p
}

// closing returns the offset after the bracket that closes the { at i, or 0. The
// text is JavaScript without comments.
func closing(text string, i int) int {
	if i == len(text) || text[i] != '{' {
		return 0
	}
	for depth := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if depth--; depth == 0 {
				return i + 1
			}
		case '"', '\'', '`':
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		}
	}
	return 0
}

// scriptAround returns the text of the <script> that has offset i in it, or "".
func scriptAround(text string, i int) string {
	tags := scriptRe.FindAllStringSubmatchIndex(text, -1)
	n := slices.IndexFunc(tags, func(tag []int) bool { return tag[0] > i })
	if n < 1 || tags[n-1][2] < tags[n-1][3] || tags[n][2] == tags[n][3] {
		return ""
	}
	return text[tags[n-1][1]:tags[n][0]]
}

// settings are what the pages of a project have for one version of the script,
// all together.
type settings struct {
	pages    []*page
	config   *page // the one with the config, or nil
	plugins  []string
	set      []*page // those that these two are from
	styles   []string
	styled   []*page // those that these are from
	warnings []string
}

// together puts together what pages have for the script of a version. config is
// the name of the file that gets the settings.
func together(pages []*page, version int, config string) *settings {
	s := &settings{}
	in := map[string][]*page{} // the pages with a config
	for _, p := range pages {
		if p.version != 0 && p.version != version {
			s.warnings = append(s.warnings, fmt.Sprintf("%v loads Tailwind %d in the browser, so the stylesheet is not for that page", p, p.version))
			continue
		}
		s.pages = append(s.pages, p)
		if p.unclear != "" {
			s.warnings = append(s.warnings, fmt.Sprintf("%v has %s for the script that are put together at run time, so they are not in these files", p, p.unclear))
		}
		for _, style := range p.styles {
			if !slices.Contains(s.styles, style) {
				s.styles, s.styled = append(s.styles, style), with(s.styled, p)
			}
		}
		if version == 4 {
			continue // its script has no other settings
		}
		for _, name := range p.plugins {
			if !slices.Contains(s.plugins, name) {
				s.plugins, s.set = append(s.plugins, name), with(s.set, p)
			}
		}
		if p.config != nil {
			text := squeezed(p.config.text)
			in[text] = append(in[text], p)
		}
	}
	if len(in) == 0 {
		return s
	}
	// One config has to do for all pages: the one that most of them have, or the
	// longest of these
	texts := slices.SortedFunc(maps.Keys(in), func(a, b string) int {
		return cmp.Or(len(in[b])-len(in[a]), len(b)-len(a), strings.Compare(a, b))
	})
	s.config = in[texts[0]][0]
	s.set = with(s.set, s.config)
	for _, text := range texts[1:] {
		for _, p := range in[text] {
			s.warnings = append(s.warnings, fmt.Sprintf("%v has other settings than %v, and they are not in %s", p, s.config, config))
		}
	}
	return s
}

// with adds a page to a list that may have it.
func with(pages []*page, p *page) []*page {
	if slices.Contains(pages, p) {
		return pages
	}
	return append(pages, p)
}

// squeezed returns a text without white space.
func squeezed(text string) string { return strings.Join(strings.Fields(text), "") }
