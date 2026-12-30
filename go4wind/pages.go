package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"hash/maphash"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/templpages"
	"github.com/gav4you/go4wind/internal/workers"
)

// This file lets the rules see whole pages. A component alone doesn't say what is around
// it, nor which classes it gets:
//
//	templ Button(class string) {
//		<button class={ "px-3", class }>{ children... }</button>
//	}
//
//	templ Page(name string) {
//		<main class="flex">
//			@Button("px-2") {
//				<span class="truncate">{ name }</span>
//			}
//		</main>
//	}

// doc is a text that a rule looks at: a file of the project, or a page that is put
// together from several.
type doc struct {
	file    string // as realSlashPath has it; the name of a page is one that no file has
	src     string
	page    *templpages.Page
	isApart bool     // it is a test, or in a folder such as docs
	toggled []string // see toggles
}

// spot is a place in a file of the project.
type spot struct {
	file string
	pos  int
}

// spot returns where the text at a place is written.
func (d *doc) spot(pos int) spot {
	if d.page == nil {
		return spot{d.file, pos}
	}
	file, at := d.page.Source(pos)
	return spot{filepath.ToSlash(file), at}
}

// placed is an element in its place: where it is written, and what is around it.
type placed struct {
	spot
	sum      uint64
	isInPage bool
}

func (b *box) placed() placed { return placed{b.spot(b.start), b.sum(), b.page != nil} }

// sum returns a number that only elements have in common that are the same, with the same
// around them.
func (b *box) sum() uint64 {
	if b.hash == 0 {
		var around uint64
		if b.around != nil {
			around = b.around.sum()
		}
		b.hash = maphash.Comparable(seed, struct {
			around           uint64
			text             string
			classes, perhaps int // others can have been taken away
			isUnsure         bool
		}{around, b.text, len(b.classes), len(b.perhaps), b.isUnsure})
	}
	return b.hash
}

// isPlaceOf reports whether another element is written in the same place.
func (b *box) isPlaceOf(o *box) bool { return b.spot(b.start) == o.spot(o.start) }

// inFiles has the places of elements that a rule asks about because of what a file says. One
// that is in a page too goes out again. The page knows more: what is around it, and which
// classes it gets.
type inFiles map[spot]bool

func (t inFiles) add(b *box) {
	if b.page == nil {
		t[b.spot(b.start)] = true
	}
}

// has reports whether an element of a page is one of them.
func (t inFiles) has(b *box) bool { return len(t) > 0 && b.page != nil && t[b.spot(b.start)] }

func (t inFiles) drop(b *box) { delete(t, b.spot(b.start)) }

// isOut reports whether an element of a file is in a page too.
func (t inFiles) isOut(b *box) bool { return b.page == nil && !t[b.spot(b.start)] }

// isFrom reports whether something in the text is from a file.
func (d *doc) isFrom(file string) bool {
	return d.file == file || d.page != nil && slices.ContainsFunc(d.page.Files(), func(name string) bool { return filepath.ToSlash(name) == file })
}

// position returns the line and the column of a spot, which the text has something from.
func (c *checker) position(d *doc, at spot) (line, column int) {
	src := d.src
	if d.page != nil {
		var ok bool
		if src, ok = c.sources[at.file]; !ok {
			text, _ := jsmodule.FromDisk(at.file)
			src = string(text)
			c.sources[at.file] = src
		}
	}
	return position(src, min(at.pos, len(src)))
}

// lines says where these spots are for a message in a file: "lines 12 and 15" or
// "card.templ:3".
func (c *checker) lines(d *doc, file string, spots []spot) string {
	type place struct {
		file string // "" for the same one
		line int
	}
	var places []place
	for _, at := range spots {
		line, _ := c.position(d, at)
		if at.file == file {
			at.file = ""
		}
		places = append(places, place{at.file, line})
	}
	slices.SortFunc(places, func(a, b place) int { return cmp.Or(cmp.Compare(a.file, b.file), a.line-b.line) })
	own := 0
	var names []string
	for _, at := range slices.Compact(places) {
		name := strconv.Itoa(at.line)
		if at.file != "" {
			name = display(at.file) + ":" + name
		} else {
			own++
		}
		names = append(names, name)
	}
	all := join(names, 3)
	switch own {
	case 0:
		return all
	case 1:
		return "line " + all
	}
	return "lines " + all
}

// findings are the problems that a rule finds, by their files.
type findings map[string][]Problem

// add notes a problem at a place in a text. The same can be in several pages.
func (all findings) add(c *checker, d *doc, pos int, p Problem) {
	at := d.spot(pos)
	p.Line, p.Column = c.position(d, at)
	if !slices.ContainsFunc(all[at.file], func(o Problem) bool { return byPlace(o, p) == 0 && o.Message == p.Message }) {
		all[at.file] = append(all[at.file], p)
	}
}

// isBound reports whether something in the start tag of an element in a page can change its
// classes, such as :class.
func (d *doc) isBound(t templpages.Tag) bool {
	if t.Class == [2]int{} {
		return boundRe.MatchString(d.src[t.Start:t.End])
	}
	return boundRe.MatchString(d.src[t.Start:t.Class[0]]) || boundRe.MatchString(d.src[t.Class[1]:t.End]) // the classes themselves are often long
}

// elements returns the elements of a page.
func (c *checker) elements(d *doc) []*box {
	all := make([]*box, len(d.page.Tags))
	for i, t := range d.page.Tags {
		b := &box{doc: d, tag: t.Name, text: d.src[t.Start:t.End], start: t.Start, end: t.End, inside: t.Inside}
		if all[i] = b; t.Around >= 0 {
			b.around = all[t.Around]
		}
		_, isKnown := displayOf[b.tag]
		b.isBound = t.IsOther || d.isBound(t)
		if t.Class != [2]int{} && !b.isBound {
			words, isWhole := wordsIn(d.src, t.Class)
			for _, w := range words {
				if w.When == classfind.Sometimes {
					b.perhaps = append(b.perhaps, w)
				} else {
					b.classes = append(b.classes, w)
				}
			}
			if !isWhole || !c.merge(b) {
				b.isBound, b.classes, b.perhaps = true, nil, nil
			}
		}
		b.isUnsure = !isKnown || b.isBound || t.IsOpen || strings.HasPrefix(b.tag, "t") && widthIs.MatchString(b.text) || hasWideStyle(b.text)
	}
	return all
}

// valuePart is a part of the value of an attribute in a page: a text, {{.}} for what isn't
// known, or {{if .}}px-2{{else}}px-4{{end}} for what depends on a condition.
type valuePart struct {
	start, end int
	isMore     bool
	oneOf      [][]valuePart
}

// valueParts reads parts up to the end of the text or of the branch that they are in.
func valueParts(src string, pos, end int) (all []valuePart, next int) {
	for pos < end {
		n := strings.Index(src[pos:end], "{{")
		if n < 0 {
			n = end - pos
		}
		if n > 0 {
			all = append(all, valuePart{start: pos, end: pos + n})
			pos += n
			continue
		}
		n = strings.Index(src[pos:end], "}}")
		if n < 0 {
			return append(all, valuePart{isMore: true}), end
		}
		what := src[pos+2 : pos+n]
		if what == "end" || strings.HasPrefix(what, "else") {
			return all, pos
		}
		if pos += n + 2; what != "if ." {
			all = append(all, valuePart{isMore: true})
			continue
		}
		one := valuePart{oneOf: [][]valuePart{}}
		for isAll := false; ; {
			var branch []valuePart
			branch, pos = valueParts(src, pos, end)
			one.oneOf = append(one.oneOf, branch)
			switch rest := src[pos:end]; {
			case strings.HasPrefix(rest, "{{else}}"):
				isAll = true
				pos += len("{{else}}")
				continue
			case strings.HasPrefix(rest, "{{else if .}}"):
				pos += len("{{else if .}}")
				continue
			case strings.HasPrefix(rest, "{{end}}"):
				pos += len("{{end}}")
			}
			if !isAll {
				one.oneOf = append(one.oneOf, nil)
			}
			break
		}
		all = append(all, one)
	}
	return all, pos
}

// wordsIn returns the classes in the value of an attribute in a page. isWhole is false if
// there can be others.
func wordsIn(src string, at [2]int) (all []classfind.Word, isWhole bool) {
	r := &wordReader{src: src, isWhole: true}
	parts, _ := valueParts(src, at[0], at[1])
	atEdge := func() bool { return true }
	return r.words(parts, atEdge, atEdge), r.isWhole
}

type wordReader struct {
	src     string
	isWhole bool
}

func isSpace(c byte) bool { return strings.IndexByte(" \t\r\n", c) >= 0 }

// words returns the words in these parts. startsAnew and endsThere report whether a word
// can start at the first one and end at the last one, whatever is around them.
func (r *wordReader) words(parts []valuePart, startsAnew, endsThere func() bool) (all []classfind.Word) {
	for i, p := range parts {
		start := sync.OnceValue(func() bool { return r.isApart(parts[:i], true, startsAnew) })
		end := sync.OnceValue(func() bool { return r.isApart(parts[i+1:], false, endsThere) })
		switch {
		case p.isMore:
			r.isWhole = false
		case p.oneOf != nil:
			branches := make([][]classfind.Word, len(p.oneOf))
			for n, one := range p.oneOf {
				branches[n] = r.words(one, start, end)
			}
			all = append(all, joinBranches(branches)...)
		default:
			for pos := p.start; pos < p.end; {
				if isSpace(r.src[pos]) {
					pos++
					continue
				}
				to := pos
				for to < p.end && !isSpace(r.src[to]) {
					to++
				}
				if pos == p.start && !start() || to == p.end && !end() {
					r.isWhole = false // it is a part of a longer word
				} else {
					all = append(all, classfind.Word{Text: r.src[pos:to], Pos: pos, When: classfind.Always})
				}
				pos = to
			}
		}
	}
	return all
}

// isApart reports whether there is a space at the end or at the start of these parts,
// whichever branches are the ones. beyond is for what is behind them.
func (r *wordReader) isApart(parts []valuePart, atEnd bool, beyond func() bool) bool {
	for len(parts) > 0 {
		p, rest := parts[0], parts[1:]
		if atEnd {
			p, rest = parts[len(parts)-1], parts[:len(parts)-1]
		}
		switch {
		case p.isMore:
			return false
		case p.oneOf != nil:
			next := sync.OnceValue(func() bool { return r.isApart(rest, atEnd, beyond) })
			return !slices.ContainsFunc(p.oneOf, func(one []valuePart) bool { return !r.isApart(one, atEnd, next) })
		case atEnd:
			return isSpace(r.src[p.end-1])
		default:
			return isSpace(r.src[p.start])
		}
	}
	return beyond()
}

// joinBranches returns the words of several branches. Those in all of them are always there.
func joinBranches(branches [][]classfind.Word) (all []classfind.Word) {
	isInAll := func(w classfind.Word) bool {
		return !slices.ContainsFunc(branches, func(b []classfind.Word) bool {
			return !slices.ContainsFunc(b, func(o classfind.Word) bool { return o.Text == w.Text && o.When == classfind.Always })
		})
	}
	for i, b := range branches {
		for _, w := range b {
			switch {
			case !isInAll(w):
				w.When = classfind.Sometimes
			case i > 0:
				continue
			}
			all = append(all, w)
		}
	}
	return all
}

// merge takes away the classes of an element that a function like tailwind-merge does. It
// returns false if that can't be known.
func (c *checker) merge(b *box) bool {
	isMerged := func(w classfind.Word) bool { return b.page.IsMerged(w.Pos) }
	if !slices.ContainsFunc(b.classes, isMerged) && !slices.ContainsFunc(b.perhaps, isMerged) {
		return true
	}
	merger := c.merger()
	if merger == nil {
		return false
	}
	// replacedBy returns which classes take the place of which other one among these.
	replacedBy := func(words []classfind.Word) map[string][]string {
		words = slices.Clone(words)
		slices.SortStableFunc(words, func(a, b classfind.Word) int { return a.Pos - b.Pos })
		last := map[string]int{} // of the same class only the last one stays
		for i, w := range words {
			last[w.Text] = i
		}
		var names []string
		for i, w := range words {
			if last[w.Text] == i {
				names = append(names, w.Text)
			}
		}
		by := map[string][]string{}
		for _, r := range merger.Explain(names...) {
			by[r.Class] = r.By
		}
		return by
	}
	surely := replacedBy(b.classes)
	perhaps := replacedBy(slices.Concat(b.classes, b.perhaps))
	isAlways := map[string]bool{}
	for _, w := range b.classes {
		isAlways[w.Text] = true
	}
	all := b.classes
	b.perhaps = slices.DeleteFunc(b.perhaps, func(w classfind.Word) bool {
		by := perhaps[w.Text]
		return by != nil && !slices.ContainsFunc(by, func(name string) bool { return !isAlways[name] })
	})
	b.classes = nil
	for i, w := range all {
		switch {
		case surely[w.Text] != nil || slices.ContainsFunc(all[i+1:], func(o classfind.Word) bool { return o.Text == w.Text }):
		case perhaps[w.Text] != nil:
			b.perhaps = append(b.perhaps, w)
		default:
			b.classes = append(b.classes, w)
		}
	}
	return true
}

// addOne is add for a class that has one problem, however many pages it is in.
func (all findings) addOne(c *checker, d *doc, pos int, p Problem) {
	at := d.spot(pos)
	line, column := c.position(d, at)
	if !slices.ContainsFunc(all[at.file], func(o Problem) bool { return o.Line == line && o.Column == column && o.Class == p.Class }) {
		all.add(c, d, pos, p)
	}
}

// pagesOf puts the pages together that the components in these files make, while the rules
// look at the files themselves. If there are named ones, only the pages with something from
// them matter. wait returns the pages when they are done.
func (c *checker) pagesOf(files, named []string) (wait func() ([]*doc, error)) {
	var only, names []string
	for _, file := range named {
		only = append(only, realSlashPath(file))
	}
	for _, file := range slices.Concat(named, files) {
		if filepath.Ext(file) != ".templ" {
			continue
		}
		if name := realSlashPath(file); !c.missing.isApart(name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return func() ([]*doc, error) { return nil, nil }
	}
	slices.Sort(names)
	names = slices.Compact(names)
	var all []*doc
	var err error
	var running sync.WaitGroup
	start := func(work func()) {
		running.Add(1)
		go func() {
			defer running.Done()
			work()
		}()
	}
	start(func() {
		err = guard(func() error {
			isMerging := false
			templpages.New(names, jsmodule.FromDisk).Pages(func(p *templpages.Page) {
				d := &doc{file: fmt.Sprintf("page %d.html", len(all)+1), src: p.Text, page: p}
				if len(only) > 0 && !slices.ContainsFunc(only, d.isFrom) {
					return
				}
				if all = append(all, d); p.HasMerged() && !isMerging {
					isMerging = true
					start(func() { guard(func() error { c.merger(); return nil }) }) // takes a while too
				}
			})
			return nil
		})
	})
	return func() ([]*doc, error) { running.Wait(); return all, err }
}

// lookAtPages has the rules look at whole pages.
func (c *checker) lookAtPages(all []*doc) error {
	const some = 32 // the elements of all of them take a lot of memory
	for start := 0; start < len(all); start += some {
		pages := all[start:min(start+some, len(all))]
		elements, errs := make([][]*box, len(pages)), make([]error, len(pages))
		workers.Each(len(pages), func(i int) {
			errs[i] = guard(func() error { elements[i] = c.elements(pages[i]); return nil })
		})
		if err := errors.Join(errs...); err != nil {
			return err
		}
		for i, d := range pages {
			c.boxed.doc, c.boxed.plain, c.boxed.all = d, d.src, elements[i]
			for _, tag := range d.page.Tags {
				if tag.IsMixed && !tag.IsOther {
					c.contrary.lookAt(c, d, tag)
				}
			}
			c.fields.look(c, d, nil)
			c.cuts.look(c, d)
			c.hovers.look(c, d)
			c.tabs.look(c, d)
			c.sticks.look(c, d)
			c.smalls.look(c, d)
			c.drawn.look(c, d)
		}
	}
	return nil
}

// newMerger returns a merger for the classes of the whole project, or nil if it doesn't build.
func (m *missing) newMerger() *go4windmerge.Merger {
	if !m.build() {
		return nil
	}
	return go4windmerge.New(m.sheet)
}
