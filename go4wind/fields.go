package go4wind

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds form fields that were written for the plugin @tailwindcss/forms, in a
// project that doesn't load it. The plugin gives a field a border and a ring, and it
// draws checkboxes in the color of their text. Without it these classes only set the
// color of what isn't there:
//
//	<input class="border-gray-300 focus:ring-blue-500">
//	<input type="checkbox" class="text-blue-600">
//
// Components on the web often need the plugin, and nothing says so.

// fields has the form fields of the project.
type fields struct {
	all   []*field
	names map[string]bool // their classes
	seen  map[string]bool // those of pages
}

// field is an element that the plugin is for. All of its classes are Tailwind's.
type field struct {
	*doc
	tag     string
	drawn   string // "checkboxes" or "radio buttons", which a browser draws itself
	classes []classfind.Word
	perhaps []classfind.Word // those that it has under a condition
}

var (
	fieldTagRe  = lazyregexp.New(`<(input|select|textarea)[\s/]`)
	fieldTypeRe = lazyregexp.New(`[\s"'}]type\s*=\s*(?:["']([\w-]*)["']|(.))`)
	classIsRe   = lazyregexp.New(`[\s"'}]class(?:Name)?\s*=\s*(?:"([^"{}$<]*)"|'([^'{}$<]*)')`)
	// boundRe matches what can change the classes or the type: :class="...", class:open={open}
	boundRe = lazyregexp.New(`[\s"'}](?::|x-bind:|v-bind:|\[|ng-|data-)(?:class|type|ngClass)\]?\s*=|[\s"'}]class:`)
	// attrsRe is for templ's { attrs... }. Of two attributes a browser takes the first.
	attrsRe = lazyregexp.New(`\.\.\.\s*\}`)
)

// lineTypes are the types of <input> that have a line of text.
var lineTypes = map[string]bool{
	"text": true, "email": true, "url": true, "password": true, "number": true, "search": true, "tel": true,
	"date": true, "datetime-local": true, "month": true, "time": true, "week": true,
}

// look notes the fields in a file or a page.
func (t *fields) look(c *checker, d *doc, lists []list) {
	src := d.src
	if d.page != nil {
		_, all := c.boxes(d)
		for _, b := range all {
			if drawn, ok := drawnAs(b.tag, b.text); ok && !b.isBound {
				f := &field{d, b.tag, drawn, b.classes, b.perhaps}
				if key := fmt.Sprint(b.spot(b.start), b.classes, b.perhaps); !t.seen[key] {
					t.seen[key] = true
					t.add(c, f)
				}
			}
		}
		return
	}
	for _, at := range fieldTagRe.FindAllStringSubmatchIndex(src, -1) {
		tag := tagFrom(src, at[0])
		attr := classIsRe.FindAllStringSubmatchIndex(tag, -1)
		if len(attr) != 1 || canChange(tag) || attrsRe.MatchString(tag[:attr[0][0]]) {
			continue
		}
		f := &field{doc: d, tag: src[at[2]:at[3]]}
		var ok bool
		if f.drawn, ok = drawnAs(f.tag, tag); !ok {
			continue
		}
		start, end := max(attr[0][2], attr[0][4]), max(attr[0][3], attr[0][5])
		if !slices.ContainsFunc(lists, func(l list) bool { return l.Value == at[0]+start-1 }) {
			continue // it is in a comment
		}
		for _, name := range strings.FieldsFunc(tag[start:end], isSpaceRune) {
			start += strings.Index(tag[start:end], name)
			f.classes = append(f.classes, classfind.Word{Text: name, Pos: at[0] + start})
			start += len(name)
		}
		t.add(c, f)
	}
}

func (t *fields) add(c *checker, f *field) {
	all := slices.Concat(f.classes, f.perhaps)
	if slices.ContainsFunc(all, func(w classfind.Word) bool { return !c.Has(w.Text) || !c.Exists(w.Text) }) || f.doc.isApart {
		return // one of the project's own can have a border
	}
	t.all = append(t.all, f)
	for _, w := range all {
		t.names[w.Text] = true
	}
}

// canChange reports whether something in a start tag can change the classes or the type of the
// element, such as :class="..." and {...props}.
func canChange(tag string) bool { return boundRe.MatchString(tag) || hasSpread(tag) }

// hasSpread reports whether an element gets the attributes that an object has: {...props}. A
// copy of an object looks the same, but it is part of a value, and no class comes with it:
//
//	onChange={(e) => setForm({ ...form, name: e.target.value })}
func hasSpread(tag string) bool {
	const spaces = " \t\r\n\f"
	for at := 0; ; at += len("...") {
		next := strings.Index(tag[at:], "...")
		if next < 0 {
			return false
		}
		at += next
		before, isFirst := strings.CutSuffix(strings.TrimRight(tag[:at], spaces), "{")
		before = strings.TrimRight(before, spaces)
		isValue := strings.HasSuffix(before, "return") || before != "" && strings.IndexByte("([{,:=?&|", before[len(before)-1]) >= 0
		if isFirst && !isValue {
			return true
		}
	}
}

// drawnAs says what a browser draws itself of an element: "checkboxes", "radio buttons"
// or nothing. ok is false if the plugin isn't for it.
func drawnAs(name, tag string) (drawn string, ok bool) {
	switch name {
	case "select", "textarea":
		return "", true
	case "input":
		is := fieldTypeRe.FindStringSubmatch(tag)
		switch {
		case is == nil || lineTypes[is[1]]:
			return "", true
		case is[1] == "checkbox":
			return "checkboxes", true
		case is[1] == "radio":
			return "radio buttons", true
		}
	}
	return "", false
}

// tagFrom returns the tag that starts at pos, without the > at its end.
func tagFrom(src string, pos int) string {
	src = src[pos:min(len(src), pos+maxTag)]
	depth := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '"', '\'', '`':
			if n := strings.IndexByte(src[i+1:], src[i]); n >= 0 && depth == 0 {
				i += n + 1
			}
		case '>':
			if depth <= 0 {
				return src[:i]
			}
		}
	}
	return src
}

// problems returns the problems in each file.
func (t *fields) problems(c *checker) (findings, error) {
	if len(t.all) == 0 {
		return nil, nil
	}
	var names []string
	for name := range t.names {
		names = append(names, name)
	}
	slices.Sort(names)
	css, err := c.build(names)
	if err != nil {
		return nil, err
	}
	v, err := c.values(css, names)
	if err != nil {
		return nil, err
	}
	all := findings{}
	var own *looks
	for _, f := range t.all {
		p, pos, ok := f.problem(c, v)
		if !ok || c.others.has(f.file, "form-input", classcheck.Finding{}) {
			continue
		}
		if own == nil {
			own = c.ownLooks()
		}
		if f.drawn == "" && own.line || f.drawn != "" && own.box {
			continue
		}
		all.add(c, f.doc, pos, p)
		if f.pluginClass(c) == "" {
			c.causes = append(c.causes, classcheck.Cause{Kind: classcheck.NotLoaded, Name: classcheck.Forms})
		}
	}
	return all, nil
}

// pluginClass returns the class that the plugin has for a field, or "" if it isn't
// loaded. With its option strategy: "class" the plugin gives a look to no other field.
func (f *field) pluginClass(c *checker) string {
	name := "form-" + f.tag
	switch f.drawn {
	case "checkboxes":
		name = "form-checkbox"
	case "radio buttons":
		name = "form-radio"
	}
	if name = c.Full(name); !c.Exists(name) {
		return ""
	}
	return name
}

// problem returns what is wrong with the classes of a field, if anything is.
func (f *field) problem(c *checker, v *values) (p Problem, pos int, ok bool) {
	var hasBorder, hasRing, hasLook, usesText bool
	colors := map[string]classfind.Word{} // the class with the color of the border, the ring and the text
	variants := func(w classfind.Word) []string { all := splitOutside(w.Text, ":"); return all[:len(all)-1] }
	type line struct{ of, on string }                  // the ring or the outline, with these variants
	lines, colored := map[line]bool{}, map[line]bool{} // true for those that are in the color of the text without another
	for i, w := range slices.Concat(f.classes, f.perhaps) {
		on, of := strings.Join(variants(w), ":"), v.classes[w.Text].colorOf()
		for _, d := range v.classes[w.Text].sets {
			switch {
			case strings.EqualFold(d.Value, "currentcolor") && !borderColorRe.MatchString(d.Prop) && d.Prop != "background-color":
				usesText = true // as ring-current does
			case borderWidthRe.MatchString(d.Prop):
				hasBorder = true
			case strings.Contains(d.Value, "var(--tw-ring-color"):
				hasRing, lines[line{"ring", on}] = true, strings.Contains(d.Value, "currentcolor") // in version 3 it is blue
			case d.Prop == "outline-width" || d.Prop == "outline-style" && d.Value != "none":
				lines[line{"outline", on}] = true
			case d.Prop == "outline-color" || of == "ring":
				colored[line{cmp.Or(of, "outline"), on}] = true
			case strings.HasSuffix(d.Prop, "appearance") || d.Prop == "accent-color":
				hasLook = true
			}
		}
		if of != "" && i < len(f.classes) && !c.isIgnored(w.Text) {
			if first, ok := colors[of]; !ok || len(variants(w)) < len(variants(first)) {
				colors[of] = w
			}
		}
	}
	for l, isInText := range lines {
		usesText = usesText || isInText && !colored[l] && !colored[line{l.of, ""}]
	}
	report := func(w classfind.Word, message string) (Problem, int, bool) {
		if class := f.pluginClass(c); class != "" {
			message += "give it the class " + strconv.Quote(class) + " of the plugin " + classcheck.Forms
		} else {
			message += "load the plugin " + classcheck.Forms
		}
		p.Class, p.Message = w.Text, message
		return p, w.Pos, true
	}

	if f.drawn != "" {
		w := colors["text"]
		if usesText {
			w = classfind.Word{}
		}
		if w = cmp.Or(w, colors["border"]); w.Text == "" || hasLook {
			return p, 0, false
		}
		message := strconv.Quote(w.Text) + " has no effect, because a browser draws " + f.drawn + " itself; "
		if accent := swap(w.Text, "text-", "accent-"); accent != w.Text && c.Has(accent) {
			p.Suggestions = []string{accent}
			message += "write " + strconv.Quote(accent) + ", or "
		}
		return report(w, message)
	}

	var first classfind.Word
	var names, lacks, adds []string
	for _, one := range [...]struct {
		of, add string
		has     bool
	}{{"border", "border", hasBorder}, {"ring", "ring-2", hasRing}} {
		w := colors[one.of]
		if w.Text == "" || one.has {
			continue
		}
		first = cmp.Or(first, w)
		names = append(names, strconv.Quote(w.Text))
		lacks = append(lacks, "a "+one.of)
		if add := swap(w.Text, one.of+"-", one.add); c.Has(add) {
			adds = append(adds, strconv.Quote(add))
		}
	}
	if len(names) == 0 {
		return p, 0, false
	}
	have := " has"
	if len(names) > 1 {
		have = " have"
	}
	message := strings.Join(names, " and ") + have + " no effect, because nothing gives this <" + f.tag + "> " + strings.Join(lacks, " or ") + "; "
	if len(adds) == len(names) {
		message += "add " + strings.Join(adds, " and ") + ", or "
	}
	return report(first, message)
}

var (
	borderColorRe = lazyregexp.New(`^border(?:-(?:top|right|bottom|left|inline|block)(?:-(?:start|end))?)?-color$`)
	borderWidthRe = lazyregexp.New(`^border(?:-(?:top|right|bottom|left|inline|block)(?:-(?:start|end))?)?(?:-width)?$`)
)

// colorOf returns what a class sets the color of, if it does nothing else: "border",
// "ring" or "text".
func (r *classRule) colorOf() (of string) {
	for _, d := range r.sets {
		this := ""
		switch {
		case d.Value == "transparent":
		case borderColorRe.MatchString(d.Prop):
			this = "border"
		case d.Prop == "color":
			this = "text"
		case d.Prop == "--tw-ring-color":
			this = "ring"
		case strings.HasPrefix(d.Prop, "--"):
			continue
		}
		if this == "" || of != "" && this != of {
			return ""
		}
		of = this
	}
	return of
}

// swap puts another utility into a class, with the same variants. The value stays for one
// that ends with a hyphen: text-blue-600 becomes accent-blue-600.
func swap(class, from, to string) string {
	parts := splitOutside(class, ":")
	last := &parts[len(parts)-1]
	before, value, ok := strings.Cut(*last, from)
	if !ok {
		return class
	}
	if !strings.HasSuffix(to, "-") {
		value = ""
	}
	*last = before + to + value
	return strings.Join(parts, ":")
}

// ---- fields with a look of their own ----

// looks says which fields have a look from CSS that is not for a class on them, but for
// all fields or those in one place: the plugin's, or rules of the project.
type looks struct {
	line bool // those with text have a border or a shadow
	box  bool // checkboxes and radio buttons have a color
}

func (l *looks) add(more looks) { l.line, l.box = l.line || more.line, l.box || more.box }

// ownLooks looks for such CSS in the whole project. It isn't known what of it a page
// loads.
func (c *checker) ownLooks() *looks {
	all := looksIn(c.sheet)
	c.missing.o.walk(func(file string, _ bool) {
		isSheet := filekind.IsStylesheet(file)
		if !isSheet && !filekind.IsCode(file) {
			return
		}
		text, err := os.ReadFile(file)
		switch {
		case err != nil:
		case isSheet:
			all.add(looksIn(string(text)))
		case bytes.Contains(text, []byte("/"+classcheck.Forms)): // as a stylesheet from a server
			all = looks{true, true}
		default:
			for _, m := range styleRe.FindAllStringSubmatch(string(text), -1) {
				all.add(looksIn(m[1]))
			}
		}
	})
	return &all
}

var (
	styleRe      = lazyregexp.New(`(?is)<style\b[^>]*>(.*?)</style>`)
	cssCommentRe = lazyregexp.New(`(?s)/\*.*?\*/`)
	parensRe     = lazyregexp.New(`\([^()]*\)`)
	// partRe matches the last part of a selector for fields that says nothing about
	// their classes, without what is in parentheses: input[type="text"]:focus
	partRe      = lazyregexp.New(`^(input|select|textarea)?((?:\[[^\]]*\])*)(?::[\w-]+)*$`)
	typeIsRe    = lazyregexp.New(`\[type\s*=\s*["']?([\w-]+)`)
	noneRe      = lazyregexp.New(`^(?:(?:0(?:px|r?em)?(?:\s+|$))+(?:[a-z#].*)?|(?:none|hidden|unset|initial|inherit|revert)\b.*)$`)
	applyLineRe = lazyregexp.New(`[\s:!](?:border(?:-[trblxyse])?(?:-\d+)?|ring(?:-\d+)?)(?:[\s!]|$)`)
	applyBoxRe  = lazyregexp.New(`[\s:!](?:appearance-none|accent-)`)
)

// looksIn returns the looks that the rules in a stylesheet give.
func looksIn(css string) (all looks) {
	css = cssCommentRe.ReplaceAllString(css, "")
	start := 0
	for i := 0; i < len(css); i++ {
		switch css[i] {
		case ';', '}':
			start = i + 1
		case '{':
			is := fieldsOf(css[start:i])
			start = i + 1
			if is == (looks{}) {
				continue
			}
			block := css[start:]
			if end := strings.IndexAny(block, "{}"); end >= 0 {
				block = block[:end]
			}
			for _, declaration := range strings.Split(block, ";") {
				gives := lookOf(declaration)
				all.add(looks{is.line && gives.line, is.box && gives.box})
			}
		}
	}
	return all
}

// fieldsOf returns which fields a rule is for, whatever their classes are.
func fieldsOf(selector string) (all looks) {
	for _, one := range splitOutside(selector, ",") {
		one = strings.TrimSpace(one)
		parts := splitOutside(one, " \n\t>+~")
		last := parts[len(parts)-1]
		for _, list := range []string{":is(", ":where("} {
			if inner, ok := strings.CutPrefix(last, list); ok {
				all.add(fieldsOf(strings.TrimSuffix(inner, ")")))
			}
		}
		for strings.Contains(last, "(") && parensRe.MatchString(last) {
			last = parensRe.ReplaceAllString(last, "")
		}
		part := partRe.FindStringSubmatch(last)
		switch {
		case one == "*":
			all = looks{true, true}
		case part == nil:
		case typeIsRe.MatchString(part[2]):
			is := typeIsRe.FindStringSubmatch(part[2])[1]
			all.add(looks{lineTypes[is], is == "checkbox" || is == "radio"})
		case part[1] == "input":
			all = looks{true, true}
		case part[1] != "" || strings.HasPrefix(part[2], "[multiple"):
			all.line = true
		}
	}
	return all
}

// lookOf returns which fields a declaration gives a look, when it is for them.
func lookOf(declaration string) looks {
	declaration = strings.TrimSpace(declaration)
	if apply, ok := strings.CutPrefix(declaration, "@apply"); ok {
		return looks{applyLineRe.MatchString(apply), applyBoxRe.MatchString(apply)}
	}
	prop, value, _ := strings.Cut(declaration, ":")
	prop, value = strings.ToLower(strings.TrimSpace(prop)), strings.ToLower(strings.TrimSpace(value))
	return looks{
		line: (borderWidthRe.MatchString(prop) || prop == "box-shadow") && !noneRe.MatchString(value),
		box:  strings.HasSuffix(prop, "appearance") && strings.HasPrefix(value, "none") || prop == "accent-color",
	}
}
