package go4wind

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds buttons, links and fields that look the same when the keyboard gets to
// them, so that who uses it doesn't know where on the page they are:
//
//	<button class="rounded bg-blue-600 text-white focus:outline-none">Save</button>
//
// Browsers draw an outline for that, and only then: a click on the button shows none. This
// class takes it away. With Tailwind 4 it can take the one of another class away too:
//
//	<button class="outline-none focus-visible:outline-2">Save</button>
//
// There outline-none also sets a variable, and outline-2 has its style from that.

// tabs has the elements of the project that the keyboard gets to, and that have a class
// for no outline.
type tabs struct {
	all   []*box
	names map[string]bool // the classes on them
	seen  map[placed]bool
	inFiles
}

var (
	noOutlineRe = lazyregexp.New(`outline-(?:none|hidden|0)!?$`)
	hrefRe      = lazyregexp.New(`[\s"'}](?::|x-bind:|v-bind:)?href\s*=`)
	// disabledRe matches a disabled that is there in any case.
	disabledRe = lazyregexp.New(`\sdisabled(?:\s*/?>|\s+[\w@:.-]+\??[\s=/>]|\s*=\s*["'](?:|true|disabled)["'])`)
	// roleRe matches what is in menus and the like. A script says there which one is active.
	roleRe = lazyregexp.New(`\srole=["'](?:menuitem|option|tab|treeitem|gridcell)`)
	// withinRe matches what can show the focus of something in an element.
	withinRe = lazyregexp.New(`focus-within|(?:has-|\*:|\[&)\S*focus|focusin|(?:@|on:?)focus`)
)

// noCaret are the types of input without a caret, which would show where the keyboard is.
var noCaret = setOf("checkbox radio range file color submit button reset image")

// look notes the elements in a file or a page.
func (t *tabs) look(c *checker, d *doc) {
	if filepath.Ext(d.file) == ".go" || !strings.Contains(d.src, "outline-") || d.isApart {
		return
	}
	plain, all := c.boxes(d)
	for _, b := range all {
		if t.has(b) && !b.isBound {
			t.drop(b)
		}
		if b.isBound || !slices.ContainsFunc(b.classes, func(w classfind.Word) bool {
			return noOutlineRe.MatchString(w.Text) && c.Has(w.Text) && !c.isIgnored(w.Text)
		}) || !b.isInTabs() || b.isShown(c, plain) || t.seen[b.placed()] {
			continue
		}
		t.seen[b.placed()] = true
		t.all = append(t.all, b)
		t.add(b)
		c.addNames(t.names, b)
	}
}

// isInTabs reports whether the Tab key gets to an element that is there to be pressed.
func (b *box) isInTabs() bool {
	index := tabRe.FindStringSubmatch(b.text)
	if index != nil && index[1] != "" || roleRe.MatchString(b.text) || disabledRe.MatchString(b.text) {
		return false
	}
	switch b.tag {
	case "button", "select", "summary":
		return true
	case "a":
		return hrefRe.MatchString(b.text)
	case "input":
		is := fieldTypeRe.FindStringSubmatch(b.text)
		return is != nil && noCaret[is[1]]
	}
	_, isKnown := displayOf[b.tag]
	return isKnown && b.tag != "textarea" && index != nil && b.isClickable()
}

// isShown reports whether a script can show the focus of an element, or a class that isn't
// for its outline.
func (b *box) isShown(c *checker, src string) bool {
	attrs := b.text
	if slices.ContainsFunc(b.perhaps, func(w classfind.Word) bool { return strings.Contains(w.Text, "outline") }) {
		return true
	}
	for _, w := range b.classes {
		name, _, _ := strings.Cut(w.Text, "/")
		switch {
		case strings.Contains(name, "focus") && !(strings.Contains(name, "outline") && c.Has(w.Text)),
			strings.HasSuffix(name, "peer") && strings.Contains(src, "peer-focus"),
			strings.HasSuffix(name, "sr-only"): // the outline isn't seen either
			return true
		}
		attrs = strings.Replace(attrs, w.Text, "", 1)
	}
	if strings.Contains(attrs, "focus") || strings.Contains(src[b.end:max(b.end, b.inside)], "focus") {
		return true
	}
	for up := b.around; up != nil; up = up.around {
		if strings.Contains(up.text, "focus") && withinRe.MatchString(up.text) || strings.Contains(up.text, "group") && strings.Contains(src, "group-focus-within") {
			return true
		}
	}
	return false
}

// atFocus is about what shows that the keyboard is at an element.
var atFocus = topic{
	matters: func(s setting, _ compound) bool { return s.needsFocus && !strings.HasPrefix(s.prop, "--") },
	applied: func(string) []setting { return []setting{{prop: "color"}} },
}

// isSeen reports whether a rule for :focus shows something with this.
func (s setting) isSeen() bool {
	switch {
	case s.prop == "outline-offset" || s.prop == "z-index" || strings.HasPrefix(s.prop, "transition"):
		return false
	case s.prop == "box-shadow":
		return s.value != "none"
	case strings.HasPrefix(s.prop, "outline"):
		return !s.isWeak && !hasWord(s.value, "none hidden 0 0px transparent #0000")
	}
	return true
}

// hasWord reports whether a value has one of these words in it.
func hasWord(value, words string) bool {
	return slices.ContainsFunc(strings.Fields(value), func(word string) bool { return slices.Contains(strings.Fields(words), word) })
}

// drawn is what says how the outline of an element looks: the values of properties and
// variables.
type drawn map[string]drawnBy

type drawnBy struct {
	value string
	rank  int
	class int // which of the element's classes says so, or -1 for the browser
}

// set notes what a class sets.
func (d drawn) set(s setting, class int) {
	props := []string{s.prop}
	if s.prop == "outline" {
		props = []string{"outline-style", "outline-width", "outline-color"}
	}
	for _, prop := range props {
		if was, ok := d[prop]; !ok || s.rank > was.rank {
			d[prop] = drawnBy{s.value, s.rank, class}
		}
	}
}

// hiddenBy returns the class because of which there is no outline. ok is false if there is
// one.
func (d drawn) hiddenBy() (class int, ok bool) {
	values := map[string]string{}
	for name, one := range d {
		values[name] = one.value
	}
	for _, prop := range []string{"outline-style", "outline-width", "outline-color"} {
		one := d[prop]
		if hasWord(resolve(one.value, values), map[string]string{"outline-style": "none hidden", "outline-width": "0 0px", "outline-color": "transparent #0000"}[prop]) {
			if name, isVar := strings.CutPrefix(one.value, "var("); isVar { // outline-2 has its style from outline-none
				if name, _, _ = strings.Cut(strings.TrimSuffix(name, ")"), ","); d[name].value != "" {
					one = d[name]
				}
			}
			return one.class, true
		}
	}
	return 0, false
}

// outlines returns how the outline looks without these classes, at rest and when the keyboard
// is at the element, and the class that should draw one for that. ok is false if it isn't
// known.
func (b *box) outlines(l *layout, lead string, without []int) (rest, focus drawn, tried int, ok bool) {
	rest, focus, tried = drawn{"outline-style": {"none", 0, -1}}, drawn{"outline-style": {"auto", 0, -1}}, -1
	for i, w := range b.classes {
		if slices.Contains(without, i) {
			continue
		}
		variants := splitOutside(strings.TrimPrefix(w.Text, lead), ":")
		isFocus := len(variants) > 1
		if slices.ContainsFunc(variants[:len(variants)-1], func(v string) bool { return v != "focus" && v != "focus-visible" }) {
			if strings.Contains(w.Text, "focus") {
				return nil, nil, 0, false
			}
			continue // such as hover:outline-2
		}
		for _, s := range l.own[w.Text] {
			if s.isUnsure && !isFocus {
				if s.needsFocus {
					return nil, nil, 0, false // of a @utility or a plugin
				}
				continue
			}
			if focus.set(s, i); !isFocus {
				rest.set(s, i)
			} else if s.prop == "outline-width" && !hasWord(s.value, "0 0px") {
				tried = i
			}
		}
	}
	return rest, focus, tried, true
}

// noOutline returns the classes that take the outline away, and the one that should draw
// another, or nil. There are none if a browser draws an outline.
func (b *box) noOutline(l *layout, lead string) (off []classfind.Word, tried *classfind.Word) {
	var all []int
	for {
		rest, focus, by, ok := b.outlines(l, lead, all)
		if !ok || (setting{prop: "opacity", value: focus["opacity"].value}).hides() {
			return nil, nil
		}
		if _, isHidden := rest.hiddenBy(); !isHidden {
			return nil, nil // it goes away then, which somebody sees, or it would always be there
		}
		class, isHidden := focus.hiddenBy()
		if !isHidden {
			break
		}
		if len(all) == 0 && by >= 0 {
			tried = &b.classes[by]
		}
		if class < 0 || !strings.Contains(b.classes[class].Text, "outline-") {
			return nil, nil // such as a class of a plugin, which does more than that
		}
		all = append(all, class)
	}
	slices.Sort(all)
	for _, i := range all {
		off = append(off, b.classes[i])
	}
	return off, tried
}

// problems returns the problems in each file.
func (t *tabs) problems(c *checker) (findings, error) {
	if t.all = slices.DeleteFunc(t.all, t.isOut); len(t.all) == 0 {
		return nil, nil
	}
	l, err := c.layout(t.names, atFocus)
	if err != nil {
		return nil, err
	}
	lead := c.lead()
	isFine := func(b *box) bool {
		if off, _ := b.noOutline(l, lead); len(off) == 0 {
			return true
		}
		if l.canSet(b, setting.isSeen) || l.showsElsewhere(b) {
			return true
		}
		for b = b.around; b != nil; b = b.around {
			if l.canSet(b, func(s setting) bool { return s.isAround && s.isSeen() }) {
				return true
			}
		}
		return false
	}
	if t.all = slices.DeleteFunc(t.all, isFine); len(t.all) == 0 {
		return nil, nil
	}
	if err := l.addAll(c); err != nil { // this takes longer
		return nil, err
	}
	problems := findings{}
	for _, b := range t.all {
		if isFine(b) {
			continue
		}
		off, tried := b.noOutline(l, lead)
		var names []string
		for _, w := range off {
			names = append(names, strconv.Quote(w.Text))
		}
		at, all := off[0], join(names, len(names))
		var p Problem
		p.Message = all + " hides the keyboard focus on this <" + b.tag + ">; leave it out"
		if len(off) > 1 {
			p.Message = all + " hide the keyboard focus on this <" + b.tag + ">; leave them out"
		}
		if b.tag != "select" { // browsers draw one for that after a click too
			p.Message += ", since a click shows no outline anyway"
		}
		if tried != nil {
			at = *tried
			p.Message = strconv.Quote(at.Text) + " draws nothing next to " + all + ", so nobody sees the keyboard focus on this <" + b.tag + ">; leave " + all + " out"
		}
		p.Class = at.Text
		problems.add(c, b.doc, at.Pos, p)
	}
	return problems, nil
}
