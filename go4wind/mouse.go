package go4wind

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds buttons, links and fields that only a mouse brings out, so that nobody
// sees them on a phone:
//
//	<li class="group">
//	  { name }
//	  <button class="opacity-0 group-hover:opacity-100">Delete</button>
//
// Until version 4 of Tailwind a tap on the list item did the same. Now its hover: and
// group-hover: are only for devices with a mouse or the like.

// phone is the width of a phone's screen in pixels.
const phone = 390

// hovers has the elements of the project that a class with hover can bring out.
type hovers struct {
	all      []*hovered
	names    map[string]bool // the classes on them and around them
	isTapped bool            // a tap does the same, as with Tailwind 3
	isTried  bool
	seen     map[placed]bool
	inFiles
}

type hovered struct {
	*box
	what     string // what somebody would press: "this <button>" or "the links in this <div>"
	isInTabs bool   // the keyboard can get to it
}

var (
	// showsRe matches the classes that can bring something out under a mouse, and hidesRe
	// those that can hide it, among others.
	showsRe = lazyregexp.New(`hover(?:/[\w-]+)?:(?:[^\s"':]+:)*!?(?:[a-z]+-)?(?:opacity-|visible|block|flex|grid|table|contents|inline)`)
	hidesRe = lazyregexp.New(`opacity-(?:0|\[)|hidden|invisible|collapse`)
)

// look notes the elements in a file or a page.
func (t *hovers) look(c *checker, d *doc) {
	src := d.src
	if filepath.Ext(d.file) == ".go" || !slices.ContainsFunc(showsRe.FindAllStringIndex(src, -1), func(m []int) bool {
		const quotes = "\"'`"
		start, end := strings.LastIndexAny(src[:m[0]], quotes)+1, strings.IndexAny(src[m[1]:], quotes)
		return end >= 0 && hidesRe.MatchString(src[start:m[1]+end])
	}) || d.isApart {
		return
	}
	if !t.isTried && c.missing.version == 3 { // its config can ask for what version 4 does
		css, err := c.build([]string{"hover:" + c.Full("flex")})
		t.isTapped = err == nil && !mouseRe.MatchString(css)
	}
	if t.isTried = true; t.isTapped {
		return
	}
	plain, all := c.boxes(d)
	for i, b := range all {
		if t.has(b) && !b.isBound {
			t.drop(b)
		}
		if b.isBound || !slices.ContainsFunc(b.classes, func(w classfind.Word) bool {
			return showsRe.MatchString(w.Text) && c.Has(w.Text) && !c.isIgnored(w.Text)
		}) {
			continue
		}
		what, isInTabs := pressed(plain, all[i:])
		if what == "" || t.seen[b.placed()] {
			continue
		}
		t.seen[b.placed()] = true
		t.all = append(t.all, &hovered{b, what, isInTabs})
		t.add(b)
		for ; b != nil; b = b.around {
			c.addNames(t.names, b)
		}
	}
}

// ---- what somebody would press ----

var (
	// clickRe matches the attributes that let an element do something when it is pressed,
	// and stopRe those that only keep others from it.
	clickRe  = lazyregexp.New(`(?i)[\s"'}](?:on:?click|(?:@|x-on:|v-on:|data-on[-:])click|hx-(?:get|post|put|patch|delete))[\w.:-]*\s*=|\srole="button"`)
	stopRe   = lazyregexp.New(`(?i)[\s"'}]\S*click[\w.:-]*\s*=\s*["'{]\s*(?:\(?\w*\)?\s*=>\s*)?\{?\s*(?:\$?\w+\.stopPropagation\(\);?)?\s*\}?\s*["'}]`)
	tabRe    = lazyregexp.New(`(?i)[\s"'}]tabindex\s*=\s*["'{]*(-?)\d`)
	submitRe = lazyregexp.New(`\stype=["'](?:submit|button|reset|image)`)
	callRe   = lazyregexp.New(`@(?:\w+\.)*(\w+)\(`)          // a component of templ
	otherRe  = lazyregexp.New(`\{\{template "(\w+)" \.\}\}`) // the same in a page
	coversRe = lazyregexp.New(`(?:^|:)(?:inset-0|size-full)$`)
)

// kind says what an element is for somebody who presses it, or "". isInTabs reports whether
// the keyboard can get to it.
func (b *box) kind() (kind string, isInTabs bool) {
	tag := strings.ToLower(b.tag) // of a component too, such as IconButton
	ends := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return strings.HasSuffix(tag, name) })
	}
	switch {
	case ends("button", "btn", "trigger") || tag == "summary" || tag == "input" && submitRe.MatchString(b.text):
		kind = "button"
	case tag == "a" || tag != "link" && ends("link"):
		kind = "link"
	case ends("input", "select", "textarea", "checkbox") && !strings.Contains(b.text, `type="hidden"`):
		kind = "field"
	}
	if m := tabRe.FindStringSubmatch(b.text); m != nil {
		return kind, m[1] == ""
	}
	return kind, kind != ""
}

// isClickable reports whether a script does something when an element is pressed.
func (b *box) isClickable() bool { return clickRe.MatchString(stopRe.ReplaceAllString(b.text, " ")) }

// pressed says what can be pressed in the first of these elements, which has the next ones
// in it, or "" if nothing can.
func pressed(src string, all []*box) (what string, isInTabs bool) {
	b := all[0]
	kind, isInTabs := b.kind()
	count := map[string]int{}
	if kind == "" && !b.isOpen {
		add := func(in *box) {
			kind, is := in.kind()
			if kind == "" && in.isClickable() {
				kind = "button"
			}
			count[kind]++
			isInTabs = isInTabs || is
		}
		for _, in := range all[1:] {
			if in.start >= b.inside {
				break
			}
			add(in)
		}
		calls := otherRe
		if filepath.Ext(b.file) == ".templ" {
			calls = callRe
		}
		for _, m := range calls.FindAllStringSubmatch(src[b.end:max(b.end, b.inside)], -1) {
			add(&box{tag: m[1]})
		}
	}
	var kinds []string
	for _, kind := range []string{"button", "link", "field"} {
		if count[kind] > 1 {
			kinds = append(kinds, kind+"s")
		} else if count[kind] == 1 {
			kinds = append(kinds, kind)
		}
	}
	switch {
	case len(kinds) > 0:
		return "the " + join(kinds, len(kinds)) + " in this <" + b.tag + ">", isInTabs
	case kind == "" && !b.isClickable():
		return "", false
	case slices.ContainsFunc(b.classes, func(w classfind.Word) bool { return coversRe.MatchString(w.Text) }):
		return "", false // it is where one would press anyway, such as on a picture
	}
	return "this <" + b.tag + ">", isInTabs
}

// ---- what brings it out ----

// sight is about whether somebody can see an element, and press it.
var sight = topic{
	props: setOf("display visibility opacity pointer-events animation animation-name"),
	matters: func(s setting, of compound) bool {
		return s.prop != "pointer-events" && !slices.ContainsFunc(slices.Concat(of.states, of.attrs), isUseless)
	},
	applied: func(text string) (all []setting) {
		for _, name := range strings.Fields(text) {
			parts := splitOutside(strings.Trim(name, "!"), ":")
			prop := "display"
			switch name = parts[len(parts)-1]; {
			case name == "hidden":
				name = "none"
			case name == "invisible" || name == "collapse":
				prop, name = "visibility", "hidden"
			case name == "visible":
				prop = "visibility"
			case strings.HasPrefix(name, "opacity-"):
				prop, name = "opacity", name[len("opacity-"):]
			case strings.HasPrefix(name, "animate-"):
				prop = "animation"
			case !displayRe.MatchString(name):
				continue
			}
			all = append(all, setting{prop: prop, value: name})
		}
		return all
	},
}

var displayRe = lazyregexp.New(`^(?:block|flex|grid|table|contents|flow-root|list-item|inline(?:-\w+)?)$`)

// hides reports whether nobody can see an element with this, or press it.
func (s setting) hides() bool {
	switch s.prop {
	case "display", "pointer-events":
		return s.value == "none"
	case "visibility":
		return s.value == "hidden" || s.value == "collapse"
	case "opacity":
		n, err := strconv.ParseFloat(strings.TrimSuffix(s.value, "%"), 64)
		return err == nil && n == 0
	}
	return false
}

// isOnPhone reports whether a setting is for the screens of phones.
func (s setting) isOnPhone() bool { return s.from <= phone && phone < s.to }

// atRest returns what the classes of an element set on a phone that nobody touches.
func (l *layout) atRest(b *box) map[string]setting {
	rest := map[string]setting{}
	for _, w := range b.classes {
		for _, s := range l.own[w.Text] {
			if was, ok := rest[s.prop]; !s.isUnsure && s.isOnPhone() && (!ok || s.rank > was.rank) {
				rest[s.prop] = s
			}
		}
	}
	return rest
}

// isUseless reports whether a variant is for an element that nobody can press, or that
// somebody is pressing already.
func isUseless(variant string) bool {
	return variant == "active" || strings.Contains(variant, "disabled") && !strings.HasPrefix(variant, "not-")
}

// isKeyboards reports whether a variant is for what the keyboard is at, or for what is
// around that. A tap does the same only after somebody has pressed what cannot be seen,
// except with group-focus and peer-focus, which are for something else.
func isKeyboards(variant string) bool {
	name, _, _ := strings.Cut(variant, "/")
	return strings.Contains(variant, "focus") && name != "group-focus" && name != "peer-focus"
}

// shows returns the classes that bring an element out under a mouse, one for each property
// that hides it. byKeyboard is true if it also shows when the keyboard gets to it. There are
// no classes if something else can bring it out.
func (e *hovered) shows(l *layout) (classes []classfind.Word, byKeyboard bool) {
	rest := l.atRest(e.box)
	if rest["animation"].prop != "" || rest["animation-name"].prop != "" || l.mayChange(e.box) {
		return nil, false
	}
	_, isInTabs := e.kind()
	for _, prop := range []string{"display", "visibility", "opacity", "pointer-events"} {
		if !rest[prop].hides() || prop == "pointer-events" && len(classes) == 0 { // then it can be seen
			continue
		}
		byMouse := -1
		for i, w := range e.classes {
			variants := splitOutside(w.Text, ":")
			variants = variants[:len(variants)-1]
			for _, s := range l.own[w.Text] {
				switch {
				case s.prop != prop || !s.isUnsure || s.hides() || slices.ContainsFunc(variants, isUseless):
				case s.needsMouse:
					if byMouse < 0 {
						byMouse = i
					}
				case !slices.ContainsFunc(variants, isKeyboards):
					return nil, false
				case prop != "pointer-events" && (isInTabs || !slices.Contains(variants, "focus") && !slices.Contains(variants, "focus-visible")):
					byKeyboard = true // else it is for something around what the keyboard gets to
				}
			}
		}
		if byMouse < 0 {
			return nil, false // nor does a mouse
		}
		if !slices.Contains(classes, e.classes[byMouse]) {
			classes = append(classes, e.classes[byMouse])
		}
	}
	return classes, byKeyboard
}

var (
	// hookRe matches the attributes that a script finds an element by.
	hookRe   = lazyregexp.New(`[\s"'}]:?(?:(?:id|ref|bind:this)\s*=|(?:data|x|v|js)-)`)
	toggleRe = lazyregexp.New(`(?:classList\.\w+|(?:toggle|remove|add)Class)\(([^()]*)\)`)
	// largerRe matches the classes of an element that only larger screens have, among others
	// that a page puts together.
	largerRe = lazyregexp.New(`[\s"'` + "`" + `](?:max-[\w-]+:hidden|hidden\s(?:[^"'` + "`" + `<>]*\s)?(?:xs|sm|md|lg|xl|[2-9]xl|min-\[[^\]]*\]):(?:block|flex|grid|table|contents|inline))`)
)

// isOpened reports whether a script can open an element: it finds it by an attribute or by a
// class of the project's own, or it takes the class away that hides something.
func (e *hovered) isOpened(c *checker, l *layout) bool {
	return hookRe.MatchString(e.text) || slices.ContainsFunc(e.classes, func(w classfind.Word) bool {
		if name, _, _ := strings.Cut(w.Text, "/"); !c.Has(w.Text) {
			return name != "group" && name != "peer"
		}
		return slices.ContainsFunc(l.own[w.Text], setting.hides) &&
			slices.ContainsFunc(e.toggles(), func(classes string) bool { return strings.Contains(classes, w.Text) })
	})
}

// toggles returns the classes that scripts in a text add to elements and take away. It is
// asked for the same text once for each element.
func (d *doc) toggles() []string {
	if d.toggled == nil {
		d.toggled = []string{}
		for _, m := range toggleRe.FindAllStringSubmatch(d.src, -1) {
			d.toggled = append(d.toggled, m[1])
		}
	}
	return d.toggled
}

// isForLarger reports whether an element is only there on screens larger than a phone's.
func (l *layout) isForLarger(b *box) bool {
	if b.isBound && largerRe.MatchString(b.text) {
		return true
	}
	rest := l.atRest(b)
	for _, prop := range []string{"display", "visibility", "opacity"} {
		hides := func(s setting) bool { return s.prop == prop && s.hides() && s.isOnPhone() }
		isLarger := func(s setting) bool { return s.prop == prop && !s.hides() && s.from > phone && !s.needsMouse }
		switch {
		case hides(rest[prop]) && !math.IsInf(rest[prop].to, 1), l.canSet(b, func(s setting) bool { return hides(s) && !math.IsInf(s.to, 1) }):
			return true
		case !hides(rest[prop]) && !l.canSet(b, hides):
		case l.canSet(b, isLarger), slices.ContainsFunc(b.classes, func(w classfind.Word) bool { return slices.ContainsFunc(l.own[w.Text], isLarger) }):
			return true
		}
	}
	return false
}

// isMeant reports whether a script or a rule of the project's own can bring an element out,
// or whether it isn't for phones at all.
func (e *hovered) isMeant(c *checker, l *layout) bool {
	rest := l.atRest(e.box)
	if (rest["display"].hides() || rest["visibility"].hides()) && e.isOpened(c, l) || l.canSet(e.box, func(s setting) bool {
		return strings.HasPrefix(s.prop, "animation") || rest[s.prop].hides() && !s.hides() && !s.needsMouse && !s.isWeak
	}) {
		return true
	}
	for b := e.box; b != nil; b = b.around {
		if l.isForLarger(b) {
			return true
		}
	}
	return false
}

// ---- what to change ----

// problems returns the problems in each file.
func (t *hovers) problems(c *checker) (findings, error) {
	if t.all = slices.DeleteFunc(t.all, func(e *hovered) bool { return t.isOut(e.box) }); len(t.all) == 0 {
		return nil, nil
	}
	l, err := c.layout(t.names, sight)
	if err != nil {
		return nil, err
	}
	isFine := func(e *hovered) bool {
		classes, _ := e.shows(l)
		return len(classes) == 0 || e.isMeant(c, l)
	}
	if t.all = slices.DeleteFunc(t.all, isFine); len(t.all) == 0 {
		return nil, nil
	}
	if err := l.addAll(c); err != nil { // this takes longer
		return nil, err
	}
	problems, isFound := findings{}, map[*box]bool{}
	for _, e := range t.all {
		isInOne := false
		for b := e.around; b != nil; b = b.around {
			isInOne = isInOne || isFound[b]
		}
		if !isInOne && !isFine(e) {
			isFound[e.box] = true
			p, pos := e.problem(c, l)
			problems.add(c, e.doc, pos, p)
		}
	}
	return problems, nil
}

// problem says what nobody sees, and where the class for it is.
func (e *hovered) problem(c *checker, l *layout) (p Problem, pos int) {
	classes, byKeyboard := e.shows(l)
	rest := l.atRest(e.box)
	isClosed := rest["display"].hides() || rest["visibility"].hides()
	isOne := strings.HasPrefix(e.what, "this ")
	coarse, focus := "pointer-coarse", "focus-within"
	if !c.IsVariant(coarse) {
		coarse = "[@media(pointer:coarse)]"
	}
	if isOne {
		focus = "focus-visible"
	}
	lead := c.lead()
	var add, addFocus []string
	for _, w := range classes {
		parts := splitOutside(w.Text, ":")
		name := parts[len(parts)-1]
		add = append(add, lead+coarse+":"+name)
		if strings.Contains(name, "opacity") {
			addFocus = append(addFocus, lead+focus+":"+name)
		}
	}
	p.Class = classes[0].Text
	p.Message = strconv.Quote(p.Class) + " needs a mouse, so nobody sees " + e.what + " on a phone"
	if e.isInTabs && !byKeyboard && !isClosed {
		p.Message += " or with the keyboard"
		add = append(add, addFocus...)
	}
	p.Message += "; add " + strconv.Quote(strings.Join(add, " "))
	if isClosed && !isOne {
		p.Message += ", or open it with a click as well"
	}
	return p, classes[0].Pos
}

// lead returns the variant that is before all others in Tailwind 4 with a prefix: "tw:". In
// version 3 the names have the prefix.
func (c *checker) lead() string {
	if lead := c.Full(""); strings.HasSuffix(lead, ":") {
		return lead
	}
	return ""
}
