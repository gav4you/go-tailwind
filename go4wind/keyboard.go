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
	all   []*tabbed
	names map[string]bool // the classes on them
}

type tabbed struct {
	*box
	file, src string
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

// look notes the elements in a file.
func (t *tabs) look(c *checker, file, src string) {
	if filepath.Ext(file) == ".go" || !strings.Contains(src, "outline-") || c.missing.isApart(file) {
		return
	}
	plain, all := c.boxes(file, src)
	for _, b := range all {
		if b.isBound || !b.isInTabs() || !slices.ContainsFunc(b.classes, func(w classfind.Word) bool {
			return noOutlineRe.MatchString(w.Text) && c.Has(w.Text) && !c.isIgnored(w.Text)
		}) || b.isShown(c, plain) {
			continue
		}
		t.all = append(t.all, &tabbed{b, file, src})
		for _, w := range b.classes {
			if c.Has(w.Text) && c.Exists(w.Text) {
				t.names[w.Text] = true
			}
		}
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
	isGroup := strings.Contains(src, "group-focus-within")
	for up := b.around; up != nil; up = up.around {
		if withinRe.MatchString(up.text) || isGroup && strings.Contains(up.text, "group") {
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

// noOutline returns the class that takes the outline away, and the one that should draw
// another, or nil. There is no first one if a browser draws an outline.
func (e *tabbed) noOutline(l *layout, lead string) (off, tried *classfind.Word) {
	look, rank := map[string]string{}, map[string]int{}
	for i, w := range e.classes {
		variants := splitOutside(strings.TrimPrefix(w.Text, lead), ":")
		isFocus := len(variants) > 1
		if slices.ContainsFunc(variants[:len(variants)-1], func(v string) bool { return v != "focus" && v != "focus-visible" }) {
			if strings.Contains(w.Text, "focus") {
				return nil, nil
			}
			continue // such as hover:outline-2
		}
		for _, s := range l.own[w.Text] {
			props := []string{s.prop}
			switch {
			case s.isUnsure && !isFocus:
				if s.needsFocus {
					return nil, nil // of a @utility or a plugin
				}
				continue
			case s.prop == "outline":
				props = []string{"outline-style", "outline-width", "outline-color"}
			case s.prop != "outline-width" || hasWord(s.value, "0 0px"):
			case isFocus:
				tried = &e.classes[i]
			default:
				return nil, nil // it goes away then, which somebody sees
			}
			for _, prop := range props {
				if _, ok := look[prop]; !ok || s.rank > rank[prop] {
					look[prop], rank[prop] = s.value, s.rank
				}
			}
		}
		if noOutlineRe.MatchString(w.Text) && l.names[w.Text] && (off == nil || isFocus) {
			off = &e.classes[i]
		}
	}
	is := func(prop, words string) bool { return hasWord(resolve(look[prop], look), words) }
	if is("outline-style", "none hidden") || is("outline-width", "0 0px") || is("outline-color", "transparent #0000") {
		if !(setting{prop: "opacity", value: look["opacity"]}).hides() {
			return off, tried
		}
	}
	return nil, nil
}

// problems returns the problems in each file.
func (t *tabs) problems(c *checker) (map[string][]Problem, error) {
	if len(t.all) == 0 {
		return nil, nil
	}
	l, err := c.layout(t.names, atFocus)
	if err != nil {
		return nil, err
	}
	lead := c.lead()
	isFine := func(e *tabbed) bool {
		if off, _ := e.noOutline(l, lead); off == nil {
			return true
		}
		for b := e.box; b != nil; b = b.around {
			if l.canSet(b, setting.isSeen) {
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
	problems := map[string][]Problem{}
	for _, e := range t.all {
		if isFine(e) {
			continue
		}
		off, tried := e.noOutline(l, lead)
		p := Problem{File: display(e.file), Class: off.Text}
		p.Line, p.Column = position(e.src, off.Pos)
		p.Message = strconv.Quote(p.Class) + " hides the keyboard focus on this <" + e.tag + ">; leave it out"
		if e.tag != "select" { // browsers draw one for that after a click too
			p.Message += ", since a click shows no outline anyway"
		}
		if tried != nil {
			p.Class = tried.Text
			p.Line, p.Column = position(e.src, tried.Pos)
			p.Message = strconv.Quote(p.Class) + " draws nothing next to " + strconv.Quote(off.Text) + ", so nobody sees the keyboard focus on this <" + e.tag + ">; leave " + strconv.Quote(off.Text) + " out"
		}
		problems[e.file] = append(problems[e.file], p)
	}
	return problems, nil
}
