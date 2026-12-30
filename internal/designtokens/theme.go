// Package designtokens reads the colors, sizes and fonts of a design program as a theme. The files are
// those of the standard for design tokens, https://www.designtokens.org/tr/2025.10/format/, which Figma
// saves too, and those of Tokens Studio and Style Dictionary.
package designtokens

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/tailwind4"
)

// Source is a file with design tokens, or a folder or a .zip file with such files.
type Source struct {
	Path string
	// Theme is the theme that it is for, such as dark. If it is empty, the name of the file can say so,
	// or what is in it. If neither does, the tokens are for all themes.
	Theme string
}

// Theme is what design tokens make of Tailwind's theme.
type Theme struct {
	Themes []string // those besides the usual one that have values of their own, such as dark
	Values []*Value

	Inline [][2]string // more names for a variable, such as --text-color-muted for --color-text-muted

	Left     []Count  // the tokens that a theme has no place for, by what they are
	Problems []string // why some tokens have no value
	Others   []Others // the themes that are in the files too
	Replaced []Count  // the files with other values for tokens of an earlier one, and for how many
	Numbers  []Number // which numbers in the names of classes mean something else now
}

// Number is what a number says in classes such as p-4.
type Number struct {
	Name    string // 4
	Was, Is string // 1rem, 0.25rem
}

// Count says how many there are of something.
type Count struct {
	What string // for one of them, such as border
	N    int
}

// Others are themes in a file that nobody asked for.
type Others struct {
	Path   string
	Themes []string
}

// Value is one of the theme.
type Value struct {
	Group string // color, for --color-brand
	Name  string // brand
	Token string // color/brand, as the design program shows it
	In    map[string]*Text
}

// Variable returns the name of its variable.
func (v *Value) Variable() string {
	switch {
	case v.Name != "":
		return "--" + v.Group + "-" + v.Name
	case v.Group == string(borderWidth):
		return "--default-border-width" // of the class border
	}
	return "--" + v.Group
}

// Text is a value as CSS.
type Text struct {
	CSS   string // which can have var(--color-gray-500) in it
	Plain string // which has none
	Note  string // such as 16px for 1rem
	With  []Part // of a text style: its line-height, letter-spacing and font-weight
}

// Part is a value that belongs to another one. Those of a text style have the names that Tailwind has
// for them in --text-title--line-height.
type Part struct{ Name, CSS, Plain, Note string }

func (t *Text) isLike(other *Text) bool {
	return t.Plain == other.Plain && slices.EqualFunc(t.With, other.With, func(a, b Part) bool { return a.Name == b.Name && a.Plain == b.Plain })
}

// entry is a token on its way into the theme.
type entry struct {
	*token
	kind  kind
	names []string // which it can have, the best one first
	part  string   // of a text style: line-height, letter-spacing or font-weight
	style *entry   // which it is a part of
	as    *Value
	plain map[string]*Text
}

// parts are those of a text style, with the values that they have if the design program has none.
var parts = []Part{{Name: "line-height", Plain: "normal"}, {Name: "letter-spacing", Plain: "normal"}, {Name: "font-weight", Plain: "400"}}

// complete gives a text style the parts that it has only in another theme. Without that, those of the other
// one would count in both.
func (e *entry) complete(style *Text) {
	var all []Part
	for _, p := range parts {
		is := func(own Part) bool { return own.Name == p.Name }
		if i := slices.IndexFunc(style.With, is); i >= 0 {
			all = append(all, style.With[i])
			continue
		}
		for _, other := range e.plain {
			if slices.ContainsFunc(other.With, is) {
				all = append(all, Part{Name: p.Name, CSS: p.Plain, Plain: p.Plain})
				break
			}
		}
	}
	style.With = all
}

// reader has all that is known while the files are read.
type reader struct {
	usual   []source            // the files for the usual theme, and all others that they have
	own     map[string][]source // those that are only for another theme
	themes  []string            // "" is the usual one, and the first
	tokens  map[string]*tokens
	entries []*entry
	at      map[string]*entry       // by the places of the tokens
	prefix  int                     // how many groups at the start are the same for all tokens
	has     func(class string) bool // in Tailwind without any project
}

// Read reads the files.
func Read(files []Source) (*Theme, error) {
	r, err := newReader()
	if err != nil {
		return nil, err
	}
	return r.read(files)
}

func newReader() (*reader, error) {
	c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
	if err != nil {
		return nil, err
	}
	return &reader{own: map[string][]source{}, themes: []string{""}, tokens: map[string]*tokens{}, at: map[string]*entry{}, has: c.HasClass}, nil
}

func (r *reader) read(files []Source) (*Theme, error) {
	if err := r.open(files); err != nil {
		return nil, err
	}
	theme := &Theme{Others: r.others()}
	for i := 0; i < len(r.themes); i++ {
		t := r.themes[i]
		usual, own := r.layers(t)
		isForDark := slices.ContainsFunc(strings.Split(t, ":"), isDark)
		ts, err := newTokens(append(usual, own...), isForDark)
		if err != nil {
			return nil, err
		}
		r.tokens[t] = ts
		switch { // There can be groups for the dark in the files, also in those for ocean
		case t == "" && ts.hasDark(0):
			r.add("dark")
		case !isForDark && ts.hasDark(len(usual)):
			r.add(t + ":dark")
		}
	}
	// ocean:dark has to come behind ocean and dark
	slices.SortStableFunc(r.themes, func(a, b string) int { return strings.Count(a, ":") - strings.Count(b, ":") })
	r.prefix = r.common()
	if err := r.find(theme); err != nil {
		return nil, err
	}
	r.styles()
	r.name(theme)
	r.write(theme)
	theme.replaced(r.usual)
	theme.numbers()
	return theme, nil
}

func (r *reader) add(theme string) {
	if !slices.Contains(r.themes, theme) {
		r.themes = append(r.themes, theme)
	}
}

// open opens the files, and finds out which theme each one is for.
func (r *reader) open(files []Source) error {
	for _, f := range files {
		s, err := open(f.Path)
		if err != nil {
			return err
		}
		theme := f.Theme
		switch {
		case theme == "light":
			theme = ""
		case theme == "" && isDark(s.mode):
			theme = "dark"
		}
		if theme != "" {
			r.add(theme)
			if len(s.themes) == 0 {
				r.own[theme] = append(r.own[theme], s)
				continue
			}
			for _, name := range strings.Split(theme, ":") {
				if name != "dark" && !s.hasTheme(name) {
					return fmt.Errorf("%s has no theme %s. It has %s", f.Path, name, strings.Join(s.themes, ", "))
				}
			}
		}
		if !slices.ContainsFunc(r.usual, func(o source) bool { return o.path == s.path }) {
			r.usual = append(r.usual, s)
		}
	}
	return nil
}

// others returns the themes in the files that nobody asked for. The dark one counts without that.
func (r *reader) others() (all []Others) {
	asked := map[string]bool{}
	for _, t := range r.themes {
		for _, name := range strings.Split(t, ":") {
			asked[nameOfTheme(name)] = true
		}
	}
	for _, s := range r.usual {
		var names []string
		for _, t := range s.themes {
			switch {
			case t == s.dark():
				if !asked["dark"] {
					r.add("dark")
				}
			case !asked[nameOfTheme(t)]:
				names = append(names, kebab(t))
			}
		}
		if names != nil {
			all = append(all, Others{s.path, names})
		}
	}
	return all
}

// layers returns the tokens for a theme: those of the usual files, and those of the files that are only
// for it. For ocean:dark they are also those for ocean and for dark.
func (r *reader) layers(theme string) (usual, own []layer) {
	names := strings.Split(theme, ":")
	for _, s := range r.usual {
		var asked []string
		for _, name := range names {
			if name == "dark" {
				name = s.dark()
			}
			if name != "" {
				asked = append(asked, name)
			}
		}
		usual = append(usual, s.layers(asked)...)
	}
	parts := slices.DeleteFunc(slices.Clone(r.themes), func(t string) bool { return t == theme || !slices.Contains(names, t) })
	for _, t := range append(parts, theme) {
		for _, s := range r.own[t] {
			own = append(own, s.layers(nil)...)
		}
	}
	return usual, own
}

// replaced counts what is in more than one file, with different values. The last one counts then.
func (t *Theme) replaced(files []source) {
	before := map[string]any{}
	for _, f := range files {
		own := map[string]any{}
		for _, l := range f.layers(nil) {
			eachToken(l.tokens, nil, func(path []string, token *object) { own[strings.Join(path, ".")] = token.values["$value"] })
		}
		n := 0
		for path, value := range own {
			if other, ok := before[path]; ok && !reflect.DeepEqual(other, value) {
				n++
			}
		}
		if n > 0 {
			t.Replaced = append(t.Replaced, Count{f.path, n})
		}
		maps.Copy(before, own)
	}
}

// steps are the numbers that people use for sizes, which Tailwind 3 had in its theme.
var steps = strings.Fields("0 0.5 1 1.5 2 2.5 3 3.5 4 5 6 7 8 9 10 11 12 14 16 20 24 28 32 36 40 44 48 52 56 60 64 72 80 96")

// numbers finds sizes such as --spacing-4 with another value than Tailwind has for that number.
func (t *Theme) numbers() {
	for _, v := range t.Values {
		if v.Group != string(spacing) {
			continue
		}
		name := strings.ReplaceAll(v.Name, "_", ".")
		size, _ := quantityOf(v.In[""].Plain)
		if size.unit != "rem" || !slices.Contains(steps, name) {
			continue
		}
		n, _ := strconv.ParseFloat(name, 64)
		if was := n / 4; math.Abs(was-size.n) > 1e-4 {
			t.Numbers = append(t.Numbers, Number{Name: name, Was: number(was*16) + "px", Is: number(size.n*16) + "px"})
		}
	}
}

// common counts the groups in which all tokens are, such as acme in acme/color/red and acme/space/4.
// If all of them are for the same, as in brand/light and brand/dark, the name stays. So does one that says
// what they are for, as in text/size/large and text/weight/bold.
func (r *reader) common() int {
	var all []*token
	types := map[string]bool{}
	for _, t := range r.themes {
		for _, token := range r.tokens[t].list {
			value, _ := r.tokens[t].plain(token.value, nil)
			types[r.typeOf(token, value)] = true
		}
		all = append(all, r.tokens[t].list...)
	}
	if len(types) < 2 {
		return 0
	}
	n := sharedBy(all)
	if i := slices.IndexFunc(all[0].place[:n], saysSomething); i >= 0 {
		return i
	}
	return n
}

// find finds all tokens that have a place in a theme.
func (r *reader) find(theme *Theme) error {
	left := map[string]int{}
	problem := func(t *token, text string) {
		theme.Problems = append(theme.Problems, strings.Join(t.place, "/")+": "+text)
	}
	for _, t := range r.themes {
		for _, token := range r.tokens[t].list {
			if r.at[token.placeID()] != nil {
				continue
			}
			e := &entry{token: token, plain: map[string]*Text{}}
			r.at[token.placeID()] = e
			value, err := r.tokens[t].plain(token.value, nil)
			if err != nil {
				problem(token, err.Error())
				continue
			}
			typ := r.typeOf(token, value)
			k, names := placeOf(token.place[r.prefix:], typ, r.hints(t, token, typ))
			switch {
			case k == nothing:
				left[nameOf(typ)]++
				continue
			case !isForClass(strings.Join(token.place, "")):
				problem(token, "the name has letters that no class can have")
				continue
			}
			e.kind, e.names = k, names
			for _, in := range r.themes {
				other := r.tokens[in].at[token.placeID()]
				if other == nil {
					continue
				}
				text, err := r.text(in, e, other.value, nil)
				switch {
				case err == nil:
					e.plain[in] = text
				case in != t:
					problem(token, "in "+in+" "+err.Error())
				default:
					problem(token, err.Error())
				}
				if e.plain[t] == nil { // the first one
					break
				}
			}
			if e.plain[t] == nil {
				continue
			}
			for _, text := range e.plain {
				e.complete(text)
			}
			if e.kind == shadow && isInset(e.plain[t].Plain) {
				e.kind = insetShadow
			}
			r.entries = append(r.entries, e)
		}
	}
	for what, n := range left {
		theme.Left = append(theme.Left, Count{what, n})
	}
	slices.SortFunc(theme.Left, func(a, b Count) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(a.What, b.What)
	})
	if len(r.entries) == 0 {
		if len(theme.Problems) > 0 {
			return errors.New(theme.Problems[0])
		}
		return errors.New("there are no design tokens for a theme in it")
	}
	return nil
}

// typeOf returns the type of a token, or what its value looks like if it has none, or if it is only a text.
func (r *reader) typeOf(t *token, value any) string {
	if typ := strings.ToLower(t.typ); typ == "string" || ofType[typ] == nil && !slices.Contains(without, t.typ) {
		return guess(value, t.typ)
	}
	return t.typ
}

// hints returns what a token can be for if its name doesn't say it: what Figma says, what the token is
// for that it refers to, and what the name of its file says.
func (r *reader) hints(theme string, t *token, typ string) (hints []kind) {
	for _, scope := range t.scopes() {
		hints = append(hints, ofScope[scope])
	}
	ts := r.tokens[theme]
	for depth := 0; t != nil && depth < 50; depth++ {
		k, _ := saidBy(withoutOuter(wordsOf(t.place)), ofType[strings.ToLower(typ)])
		hints = append(hints, k, ofFile(t.from, typ))
		t, _ = ts.find(reference(t.value))
	}
	return hints
}

// short cuts a text that is too long for a message.
func short(s string) string {
	if strings.Trim(s, ", ") == "" { // of a list, or an object
		return "its value"
	}
	if r := []rune(s); len(r) > 60 {
		s = string(r[:57]) + "..."
	}
	return strconv.Quote(s)
}

var kindNames = map[kind]string{
	color: "a color", font: "a font", text: "a text size", weight: "a font weight", leading: "a line height", tracking: "a letter spacing", spacing: "a size",
	radius: "a radius", borderWidth: "a border", shadow: "a shadow", blur: "a blur", opacity: "an opacity", breakpoint: "a breakpoint", container: "a width",
	aspect: "an aspect ratio", zIndex: "a z-index", duration: "a duration", delay: "a delay", ease: "an easing",
}

// without are the types that a theme has no place for.
var without = []string{"border", "transition", "gradient", "strokeStyle", "boolean", "asset", "composition", "textCase", "textDecoration", "paragraphSpacing", "paragraphIndent", "fontStyle"}

func nameOf(typ string) string {
	switch typ {
	case "":
		return "value without a type"
	case "number":
		return "number that doesn't say what it is for"
	case "string":
		return "text"
	}
	return strings.ReplaceAll(kebab(typ), "-", " ")
}

func (c Count) String() string {
	what := c.What
	if first, rest, isLong := strings.Cut(what, " "); c.N != 1 && isLong && strings.Contains("value number", first) {
		what = first + "s " + strings.NewReplacer("doesn't say what it is", "don't say what they are").Replace(rest)
	} else if c.N != 1 {
		what += "s"
	}
	return fmt.Sprint(c.N, " ", what)
}

// guess says what a value without a type is.
func guess(value any, typ string) string {
	if _, ok := colorOf(value); ok {
		return "color"
	}
	if q, ok := quantityOf(value); ok {
		switch q.unit {
		case "":
			return "number"
		case "ms", "s":
			return "duration"
		}
		return "dimension"
	}
	switch x := value.(type) {
	case string:
		if isLength(x) {
			return "dimension"
		}
		return "string"
	case *object:
		switch {
		case x.has("blur") || x.has("offsetX"):
			return "shadow"
		case x.has("fontSize") || x.has("fontSizes"):
			return "typography"
		}
	case []any:
		if len(x) > 0 {
			switch first := x[0].(type) {
			case *object:
				return guess(first, typ)
			case string:
				return "string"
			case float64:
				if len(x) == 4 {
					return "cubicBezier"
				}
			}
		}
	}
	return typ
}

// text writes a value as CSS. of returns the variable for a reference, or is nil if there should be none.
func (r *reader) text(theme string, e *entry, value any, of func(t *token) *entry) (*Text, error) {
	ts := r.tokens[theme]
	plain, err := ts.plain(value, nil)
	if err != nil {
		return nil, err
	}
	wrong := fmt.Errorf("%s is no value for %s", short(textOf(plain)), kindNames[e.kind])
	part := func(value any, k kind) (p Part, ok bool) {
		plain, _ := ts.plain(value, nil) // nil if it has none
		if p.Plain, p.Note, ok = css(plain, k); !ok {
			return p, false
		}
		p.CSS = p.Plain
		// Browsers read no variables in @media
		for of != nil && k != breakpoint && k != container {
			other, inner := ts.find(reference(value))
			if other == nil || inner != nil {
				break
			}
			if target := of(other); target != nil && target.plain[theme] != nil && target.plain[theme].Plain == p.Plain {
				p.CSS, p.Note = "var("+target.as.Variable()+")", ""
				break
			}
			value = other.value
		}
		return p, true
	}

	whole := ts.behind(value, nil) // in whose parts there can be references too
	switch e.kind {
	case shadow, insetShadow:
		// The class shadow-red-500 changes the color in it, which it can't do in a variable
		if t := shadowOf(ts, whole, part); t != nil {
			return t, nil
		}
		return nil, wrong
	case text:
		if style, ok := whole.(*object); ok && !style.has("value") {
			size, ok := part(style.first("fontSize", "fontSizes"), text) // Penpot has them with an s
			if !ok {
				return nil, wrong
			}
			t := &Text{CSS: size.CSS, Plain: size.Plain, Note: size.Note}
			family, _ := part(style.first("fontFamily", "fontFamilies"), font)
			if class := r.fontClass(theme, family); class != "" {
				t.Note = strings.TrimPrefix(t.Note+", with "+class, ", ")
			}
			for _, p := range []struct {
				name, in string
				kind     kind
			}{{"line-height", "lineHeight", leading}, {"letter-spacing", "letterSpacing", tracking}, {"font-weight", "fontWeight", weight}} {
				if v, ok := part(style.first(p.in, p.in+"s"), p.kind); ok {
					v.Name = p.name
					t.With = append(t.With, v)
				}
			}
			return t, nil
		}
	}
	p, ok := part(value, e.kind)
	if !ok {
		return nil, wrong
	}
	return &Text{CSS: p.CSS, Plain: p.Plain, Note: p.Note}, nil
}

// fontClass returns the class for a font, such as font-heading, or "" if there is none.
func (r *reader) fontClass(theme string, family Part) string {
	if name, ok := strings.CutPrefix(family.CSS, "var(--"); ok {
		return strings.TrimSuffix(name, ")")
	}
	for _, e := range r.entries {
		if e.kind == font && e.as != nil && e.plain[theme] != nil && e.plain[theme].Plain == family.Plain {
			return strings.TrimPrefix(e.as.Variable(), "--")
		}
	}
	return ""
}

// css writes a value without references.
func css(value any, k kind) (css, note string, ok bool) {
	if q, isNumber := quantityOf(value); isNumber && q.n < 0 && !slices.Contains([]kind{spacing, tracking, delay, zIndex, offset}, k) {
		return "", "", false
	}
	switch k {
	case color:
		css, ok = colorOf(value)
	case font:
		css, ok = fontOf(value)
	case weight:
		css, ok = weightOf(value)
	case leading:
		return leadingOf(value)
	case tracking:
		css, ok = trackingOf(value)
	case text, spacing, breakpoint, container:
		return lengthOf(value, true)
	case radius:
		if q, ok := quantityOf(value); ok && q.n >= 100 { // for round ends, such as 9999px
			return lengthOf(value, false)
		}
		return lengthOf(value, true)
	case borderWidth, blur, offset:
		return lengthOf(value, false)
	case opacity:
		css, ok = opacityOf(value)
	case zIndex:
		q, isNumber := quantityOf(value)
		css, ok = q.String(), isNumber && q.unit == "" && q.n == float64(int(q.n))
	case aspect:
		css, ok = aspectOf(value)
	case duration, delay:
		css, ok = timeOf(value)
	case ease:
		css, ok = easeOf(value)
	case shadow, insetShadow:
		css, _ = value.(string)
		ok = isSafe(css) && (css == "none" || len(strings.Fields(css)) > 2)
	}
	return css, "", ok
}

func isInset(shadow string) bool {
	for _, one := range splitOutside(shadow) {
		if !slices.Contains(strings.Fields(one), "inset") {
			return false
		}
	}
	return true
}

// splitOutside cuts a text at the commas that are in no brackets.
func splitOutside(s string) (all []string) {
	depth, from := 0, 0
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			all = append(all, strings.TrimSpace(s[from:i]))
			from = i + 1
		}
	}
	return append(all, strings.TrimSpace(s[from:]))
}

// shadowOf writes one or more shadows.
func shadowOf(ts *tokens, value any, part func(any, kind) (Part, bool)) *Text {
	list, ok := value.([]any)
	if !ok {
		list = []any{value}
	}
	var all, plain []string
	for _, x := range list {
		if reference(x) != "" { // to another shadow, or several
			other := shadowOf(ts, ts.behind(x, nil), part)
			if other == nil {
				return nil
			}
			all, plain = append(all, other.CSS), append(plain, other.Plain)
			continue
		}
		one, ok := x.(*object)
		if !ok {
			p, ok := part(x, shadow)
			if !ok {
				return nil
			}
			all, plain = append(all, p.CSS), append(plain, p.Plain)
			continue
		}
		var words []string
		if one.values["inset"] == true || one.text("inset") == "true" || one.text("type") == "innerShadow" {
			words = append(words, "inset")
		}
		for _, size := range []struct {
			name, other string
			kind        kind
		}{{"offsetX", "x", offset}, {"offsetY", "y", offset}, {"blur", "", blur}, {"spread", "", offset}} {
			v := one.first(size.name, size.other)
			if v == nil {
				v = 0.0
			}
			p, ok := part(v, size.kind)
			if !ok {
				return nil
			}
			if p.Plain == "0px" {
				p.Plain = "0"
			}
			words = append(words, p.Plain)
		}
		c, ok := part(one.values["color"], color)
		if !ok {
			return nil
		}
		all = append(all, strings.Join(append(words, c.CSS), " "))
		plain = append(plain, strings.Join(append(words, c.Plain), " "))
	}
	if len(all) == 0 {
		return &Text{CSS: "none", Plain: "none"}
	}
	return &Text{CSS: strings.Join(all, ", "), Plain: strings.Join(plain, ", ")}
}

// styles puts a size, a line height and so on that are in one group together to a style of a text. So
// text/title/size and text/title/line-height are both in the class text-title.
func (r *reader) styles() {
	type group struct{ path, name string }
	groupOf := func(e *entry) group { return group{strings.Join(e.place[:len(e.place)-1], "."), e.names[0]} }
	sizes := map[group]*entry{}
	for _, e := range r.entries {
		if e.kind == text && strings.ToLower(e.typ) != "typography" {
			sizes[groupOf(e)] = e
		}
	}
	for _, e := range r.entries {
		part := map[kind]string{leading: "line-height", tracking: "letter-spacing", weight: "font-weight"}[e.kind]
		if size := sizes[groupOf(e)]; part != "" && size != nil {
			e.part, e.style = part, size
		}
	}
}

// name gives each token its name in the theme.
func (r *reader) name(theme *Theme) {
	taken := map[string]*entry{} // by the variable
	// take gives a token its variable, if no other has it, or if the other one is the same
	take := func(e *entry, group kind, name string) {
		v := &Value{Group: string(group), Name: name, Token: strings.Join(e.place, "/")}
		switch other := taken[v.Variable()]; {
		case other == nil:
			e.as, taken[v.Variable()] = v, e
			theme.Values = append(theme.Values, v)
		case isSame(e, other):
			e.as = other.as
		}
	}
	// Others give way to the names of colors, fonts and sizes: text-lead is a color if there is one
	entries, first := slices.Clone(r.entries), []kind{spacing, font, color}
	slices.SortStableFunc(entries, func(a, b *entry) int { return slices.Index(first, b.kind) - slices.Index(first, a.kind) })
	for _, e := range entries {
		if e.style != nil {
			continue
		}
		for i, name := range e.names {
			if e.as == nil && (i == len(e.names)-1 || !r.clashes(e, name, taken)) {
				take(e, e.kind, name)
			}
		}
	}
	for _, e := range entries {
		if e.style != nil && e.style.as != nil {
			take(e, text, e.style.as.Name+"--"+e.part)
		}
		if e.as == nil {
			theme.Problems = append(theme.Problems, strings.Join(e.place, "/")+": another token has the same name for a class")
		}
	}
}

// first returns the first theme in which a token has a value.
func (r *reader) first(e *entry) string {
	return r.themes[slices.IndexFunc(r.themes, func(t string) bool { return e.plain[t] != nil })]
}

// isSame says if two tokens have the same value in all themes.
func isSame(a, b *entry) bool { return maps.EqualFunc(a.plain, b.plain, (*Text).isLike) }

// isIn says if a name is one of some groups, or in one.
func isIn(name string, groups ...string) bool {
	return slices.ContainsFunc(groups, func(group string) bool { return strings.HasPrefix(name+"-", group+"-") })
}

// clashes says if a class with a name does something else already.
func (r *reader) clashes(e *entry, name string, taken map[string]*entry) bool {
	isColor := func(name string) bool {
		return taken["--color-"+name] != nil || name != "auto" && r.has("accent-"+name)
	}
	switch k := e.kind; k {
	case color:
		switch is := e.plain[r.first(e)].Plain; name { // of these Tailwind has no variable
		case "current":
			return !strings.EqualFold(is, "currentcolor")
		case "transparent":
			c, ok := intellisense.ReadColor(is)
			return !ok || !c.HasAlpha || c.Alpha > 0
		case "inherit":
			return true
		}
		if r.has("accent-"+name) && name != "auto" {
			return false // a color of Tailwind's, which this one replaces
		}
		for _, utility := range []string{"text-", "bg-", "border-", "ring-", "outline-", "stroke-", "decoration-", "divide-", "from-"} {
			if r.has(utility + name) {
				return true // such as text-base
			}
		}
	case font: // --font-size-title would be something else
		return isIn(name, "size", "weight")
	case text:
		return isColor(name) || r.has("text-"+name) && !r.has("text-"+name+"/7") || // text-center
			isIn(name, "color", "decoration-color", "decoration-thickness", "indent", "shadow", "underline-offset")
	case weight:
		return taken["--font-"+name] != nil || slices.Contains([]string{"sans", "serif", "mono"}, name)
	case radius, borderWidth:
		return slices.Contains([]string{"s", "e", "t", "r", "b", "l", "x", "y"}, name) || k == borderWidth && isColor(name) // rounded-s is for a side
	case spacing: // h-full
		return r.has("h-"+name) && !strings.ContainsAny(name, "0123456789")
	case breakpoint: // dark:flex
		return r.has(name+":flex") && !r.has("max-"+name+":flex")
	case container: // max-w-max, and max-w-gutter if there is such a size. But max-w-md is one of the theme
		return (taken["--spacing-"+name] != nil || r.has("max-w-"+name)) && !r.has("@"+name+":flex")
	}
	return false
}

// write writes the values as CSS, with references to other variables.
func (r *reader) write(theme *Theme) {
	first := map[*Value]*entry{}
	byName := map[string]*entry{}
	for _, e := range r.entries {
		if e.as != nil && first[e.as] == nil {
			first[e.as], byName[e.as.Variable()] = e, e
			e.as.In = map[string]*Text{}
		}
	}
	// What a text is in another theme, where the variables in it have other values
	in := func(t string, text *Text) *Text {
		is := func(css, plain string) string {
			return varRe.ReplaceAllStringFunc(css, func(v string) string {
				if e := byName[v[len("var("):len(v)-1]]; e != nil && e.plain[t] != nil {
					return e.plain[t].Plain
				}
				return v
			})
		}
		now := &Text{Plain: is(text.CSS, text.Plain)}
		for _, p := range text.With {
			now.With = append(now.With, Part{Name: p.Name, Plain: is(p.CSS, p.Plain)})
		}
		return now
	}
	for _, v := range theme.Values {
		e := first[v]
		of := func(t *token) *entry {
			if other := r.at[t.placeID()]; other.as != nil && other.as != v { // no reference to itself
				return other
			}
			return nil
		}
		for _, t := range r.themes {
			if e.plain[t] == nil {
				continue
			}
			text, _ := r.text(t, e, r.tokens[t].at[e.placeID()].value, of)
			e.complete(text)
			if v.In[""] == nil { // which is also where a value is that only another theme has
				v.In[""] = text
				continue
			}
			var without []*Text // what counts if it isn't written: ocean:dark counts together with ocean and dark
			for _, other := range strings.Split(t, ":") {
				if x := v.In[other]; x != nil {
					without = append(without, x)
				}
			}
			if without == nil {
				without = append(without, v.In[""])
			}
			if slices.ContainsFunc(without, func(x *Text) bool { return !text.isLike(in(t, x)) }) {
				v.In[t] = text
			}
		}
	}
	for _, t := range r.themes[1:] {
		if slices.ContainsFunc(theme.Values, func(v *Value) bool { return v.In[t] != nil }) {
			theme.Themes = append(theme.Themes, t)
		}
	}
	r.inline(theme)
}

var varRe = regexp.MustCompile(`var\(--[\w-]+\)`)

// inline finds more names for some variables.
func (r *reader) inline(theme *Theme) {
	is := map[string]bool{}
	for _, v := range theme.Values {
		is[v.Variable()] = true
	}
	for _, v := range theme.Values {
		if v.Group == string(color) {
			// text/muted is text-muted, and not only text-text-muted
			first, name, _ := strings.Cut(v.Name, "-")
			group := map[string]string{"text": "text", "bg": "background", "background": "background", "border": "border", "fill": "fill", "stroke": "stroke", "ring": "ring", "outline": "outline"}[first]
			utility := first
			if utility == "background" {
				utility = "bg"
			}
			if group == "" || name == "" || r.has(utility+"-"+name) || is["--color-"+name] || is["--text-"+name] && group == "text" || is["--border-width-"+name] && group == "border" {
				continue
			}
			if group != "fill" && group != "stroke" {
				group += "-color"
			}
			theme.Inline = append(theme.Inline, [2]string{"--" + group + "-" + name, "var(" + v.Variable() + ")"})
		}
		if v.Group == string(spacing) && r.has("max-w-"+v.Name) {
			// max-w-md is a width in Tailwind, and would be the small size of p-md
			switch {
			case v.Name == "none":
				theme.Inline = append(theme.Inline, [2]string{"--max-width-none", "none"}, [2]string{"--max-height-none", "none"})
			case !r.has("h-" + v.Name):
				theme.Inline = append(theme.Inline, [2]string{"--max-width-" + v.Name, "var(--container-" + v.Name + ")"})
			}
		}
	}
}
