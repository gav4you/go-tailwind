package designtokens

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/intellisense"
)

// This file puts the tokens of several files together, and looks up what they refer to.

// token is a value with a name.
type token struct {
	path  []string // the names of its groups and its own one
	place []string // the same without one for a theme, as in color/dark/brand
	mode  string   // which was light or dark, if both are there
	typ   string   // as the file has it, such as color
	value any
	in    *object
	from  string // the name of the file or the set that it is in
	layer int    // which of them it is
	group string // the type that its groups have in that file
}

func (t *token) id() string { return strings.Join(t.path, ".") }

func (t *token) placeID() string { return strings.Join(t.place, ".") }

// scopes says what a variable in Figma is for, such as CORNER_RADIUS.
func (t *token) scopes() (scopes []string) {
	if x := t.in.object("$extensions"); x != nil {
		list, _ := x.values["com.figma.scopes"].([]any)
		for _, s := range list {
			s, _ := s.(string)
			scopes = append(scopes, s)
		}
	}
	return scopes
}

// eachToken finds the tokens in a group, with the names on the way to each one.
func eachToken(o *object, path []string, found func(path []string, token *object)) {
	if o.has("$value") && len(path) > 0 {
		found(path, o)
	}
	for _, name := range o.names {
		if x := o.object(name); x != nil && (name == "$root" || !strings.HasPrefix(name, "$")) {
			eachToken(x, append(path[:len(path):len(path)], name), found)
		}
	}
}

// over puts the names of an object over those of another one. Groups are put together, and a token has
// the value and all else that the later file says about it.
func over(under, o *object) *object {
	both := newObject()
	for _, name := range under.names {
		both.set(name, under.values[name])
	}
	for _, name := range o.names {
		x, old := o.object(name), under.object(name)
		if x == nil || old == nil || strings.HasPrefix(name, "$") && name != "$root" {
			both.set(name, o.values[name])
			continue
		}
		both.set(name, over(old, x))
	}
	return both
}

// tokens are all tokens that count for a theme.
type tokens struct {
	root *object
	list []*token
	at   map[string]*token // the same by their places
	byID map[string]*token // also those in a group for another theme, which others can refer to
}

// hasDark says if there are tokens in a group for the dark, from a layer on.
func (ts *tokens) hasDark(from int) bool {
	for _, t := range ts.byID {
		if t.mode == "dark" && t.layer >= from {
			return true
		}
	}
	return false
}

func newTokens(layers []layer, isDark bool) (*tokens, error) {
	ts := &tokens{root: newObject(), at: map[string]*token{}, byID: map[string]*token{}}
	from := map[string]token{}
	for i, l := range layers {
		ts.root = over(ts.root, l.tokens)
		eachToken(l.tokens, nil, func(path []string, _ *object) {
			from[strings.Join(path, ".")] = token{from: l.name, layer: i, group: typeOfGroups(l.tokens, path)}
		})
	}
	root, err := ts.extended(ts.root, nil)
	if err != nil {
		return nil, err
	}
	ts.root = root
	var all []*token
	eachToken(ts.root, nil, func(path []string, o *object) {
		// A name can have groups in it too: "color/brand"
		t := from[strings.Join(path, ".")]
		t.path, t.place, t.in, t.value = path, strings.Split(strings.Join(path, "/"), "/"), o, o.values["$value"]
		all = append(all, &t)
		ts.byID[t.id()] = &t
	})
	findModes(all)
	// Of those in the same place the last one counts that isn't for another theme
	order := func(t *token) []int {
		order := []int{1, t.layer, 1}
		if t.mode != "" && (t.mode == "dark") != isDark {
			order[0] = 0
		}
		if t.mode == "" {
			order[2] = 0
		}
		return order
	}
	for _, t := range all {
		if other := ts.at[t.placeID()]; other == nil || slices.Compare(order(t), order(other)) >= 0 {
			ts.at[t.placeID()] = t
		}
	}
	for _, t := range all {
		ts.addReference(t)
	}
	for _, t := range all {
		t.typ = ts.typeOf(t, 0)
		if ts.at[t.placeID()] == t {
			ts.list = append(ts.list, t)
		}
	}
	return ts, nil
}

// addReference finds the token that a variable in Figma refers to. Figma saves the value of that one, and
// its name next to it, because it can be in another file.
func (ts *tokens) addReference(t *token) {
	extensions := t.in.object("$extensions")
	if extensions == nil || extensions.object("com.figma.aliasData") == nil {
		return
	}
	name := strings.ReplaceAll(extensions.object("com.figma.aliasData").text("targetVariableName"), "/", ".")
	other, part := ts.find(name)
	if other == nil || other == t || part != nil {
		return
	}
	value, _ := ts.plain(other.value, []string{t.id()}) // nil if it has none
	is, isColor := colorOf(value)
	if own, _ := colorOf(t.value); isColor && own == is || reflect.DeepEqual(value, t.value) {
		t.value = "{" + name + "}"
	}
}

// findModes looks for groups with the names light and dark that have the same tokens in them. A button
// can be light or dark as well, so what is around them has to be a group for all kinds of tokens, or for
// colors.
func findModes(all []*token) {
	shared := sharedBy(all)
	type group struct {
		tokens, light, dark map[string]*token // by the rest of their names
		places              []int
	}
	groups := map[string]*group{}
	for _, t := range all {
		for i, part := range t.place[:len(t.place)-1] {
			mode := kebab(withoutMode(part))
			if mode != "light" && mode != "dark" {
				if i < shared || isAround(part) {
					continue
				}
				break
			}
			front := strings.Join(t.place[:i], "/")
			if groups[front] == nil {
				groups[front] = &group{light: map[string]*token{}, dark: map[string]*token{}}
			}
			rest := strings.Join(t.place[i+1:], "/")
			if mode == "dark" {
				groups[front].dark[rest] = t
			} else {
				groups[front].light[rest] = t
			}
			break
		}
	}
	for front, g := range groups {
		both := 0
		for rest := range g.dark {
			if g.light[rest] != nil {
				both++
			}
		}
		isAll := (len(g.light) == 0 || len(g.dark) == 0) && len(g.light)+len(g.dark) == len(all)
		if !isAll && both*2 < max(len(g.light), len(g.dark)) {
			continue
		}
		n := 0
		if front != "" {
			n = strings.Count(front, "/") + 1
		}
		for mode, tokens := range map[string]map[string]*token{"light": g.light, "dark": g.dark} {
			for _, t := range tokens {
				t.place = slices.Delete(slices.Clone(t.place), n, n+1)
				if !isAll {
					t.mode = mode
				}
			}
		}
	}
}

// sharedBy counts the groups at the start that are the same for all tokens.
func sharedBy(all []*token) int {
	if len(all) == 0 {
		return 0
	}
	first := all[0].place
	n := len(first)
	for _, t := range all {
		n = min(n, len(t.place)-1)
		for i := range n {
			if t.place[i] != first[i] {
				n = i
				break
			}
		}
	}
	return n
}

// extended puts the tokens of other groups into those that name them with $extends.
func (ts *tokens) extended(o *object, inside []string) (*object, error) {
	if ref := o.text("$extends"); ref != "" {
		if slices.Contains(inside, ref) {
			return nil, fmt.Errorf("the group %s extends itself", ref)
		}
		group, _ := ts.group(ref).(*object)
		if group == nil {
			return nil, fmt.Errorf("a group extends %s, which isn't there", ref)
		}
		group, err := ts.extended(group, append(inside, ref))
		if err != nil {
			return nil, err
		}
		o = over(group, o)
	}
	all := newObject()
	for _, name := range o.names {
		x := o.values[name]
		if group, ok := x.(*object); ok && !strings.HasPrefix(name, "$") {
			group, err := ts.extended(group, inside)
			if err != nil {
				return nil, err
			}
			x = group
		}
		all.set(name, x)
	}
	return all, nil
}

// group returns what is in the files at a reference, which can be {color.brand} or #/color/brand.
func (ts *tokens) group(ref string) any {
	if strings.HasPrefix(ref, "#") {
		return at(ts.root, pathOf(ref))
	}
	return at(ts.root, strings.Split(strings.Trim(ref, "{} "), "."))
}

// typeOf returns the type of a token: its own, that of the token which it refers to, or that of the
// nearest group with one.
func (ts *tokens) typeOf(t *token, depth int) string {
	if t.in.has("$type") || depth > 50 {
		return t.in.text("$type")
	}
	if name := reference(t.value); name != "" {
		if other, part := ts.find(name); other != nil && part == nil {
			if typ := ts.typeOf(other, depth+1); typ != "" {
				return typ
			}
		}
	}
	if t.group != "" { // and not that of a group with the same name in another file
		return t.group
	}
	return typeOfGroups(ts.root, t.path)
}

// typeOfGroups returns the type of the nearest group with one on the way to a token.
func typeOfGroups(o *object, path []string) (typ string) {
	for _, name := range path {
		if own := o.text("$type"); own != "" {
			typ = own
		}
		o = o.object(name)
	}
	return typ
}

var aliasRe = regexp.MustCompile(`\{([^{}]+)\}`)

// reference returns the name in a value that is only a reference, such as {color.brand}, or "".
func reference(value any) string {
	switch x := value.(type) {
	case string:
		if m := aliasRe.FindStringSubmatch(x); m != nil && m[0] == strings.TrimSpace(x) {
			return strings.TrimSpace(m[1])
		}
	case *object:
		return x.text("$ref") // which begins with #/
	}
	return ""
}

// find returns the token that a reference is about, or a part of its value, as in {text.title.fontSize}
// or #/color/brand/$value/components/0.
func (ts *tokens) find(name string) (t *token, part any) { return ts.look(name, nil) }

// look does that. inside has the references that led to this one.
func (ts *tokens) look(name string, inside []string) (t *token, part any) {
	if slices.Contains(inside, name) {
		return nil, nil
	}
	path := strings.Split(name, ".")
	if strings.HasPrefix(name, "#") {
		path = pathOf(name)
	}
	for n := len(path); n > 0; n-- {
		id := strings.Join(path[:n], ".")
		t := ts.byID[id]
		if t == nil {
			t = ts.byID[id+".$root"]
		}
		if t == nil { // {color.brand} for color/dark/brand
			t = ts.at[id]
		}
		if t == nil {
			continue
		}
		rest := path[n:]
		if len(rest) > 0 && (rest[0] == "$value" || rest[0] == "value") {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			return t, nil
		}
		if part = at(ts.behind(t.value, append(inside[:len(inside):len(inside)], name)), rest); part != nil {
			return t, part
		}
		return nil, nil
	}
	return nil, nil
}

// behind returns the value that a reference leads to, in which there can be more references.
func (ts *tokens) behind(value any, inside []string) any {
	for reference(value) != "" {
		name := reference(value)
		other, part := ts.look(name, inside)
		if other == nil {
			return nil
		}
		if value = other.value; part != nil {
			value = part
		}
		inside = append(inside[:len(inside):len(inside)], name)
	}
	return value
}

// problem is why a token has no value.
type problem struct {
	needs  string // the token that isn't there, or
	circle bool   // it needs itself
}

func (p *problem) Error() string {
	if p.circle {
		return "it needs itself"
	}
	return fmt.Sprintf("it needs %s, which isn't there", p.needs)
}

// plain returns a value without references. inside has the names of those that led to it.
func (ts *tokens) plain(value any, inside []string) (any, error) {
	if name := reference(value); name != "" {
		return ts.follow(name, inside)
	}
	switch x := value.(type) {
	case string:
		var problem error
		text := aliasRe.ReplaceAllStringFunc(x, func(alias string) string {
			value, err := ts.follow(strings.TrimSpace(strings.Trim(alias, "{}")), inside)
			if err != nil {
				problem = err
			}
			return textOf(value)
		})
		if problem != nil {
			return nil, problem
		}
		if strings.ContainsAny(text, "*/+-(") && !ratioRe.MatchString(x) { // as in {size.base} * 2, but not in 4/3
			if sum, ok := intellisense.Evaluate(text); ok {
				return sum, nil
			}
		}
		return text, nil
	case []any:
		list := make([]any, 0, len(x))
		for _, e := range x {
			v, err := ts.plain(e, inside)
			if err != nil {
				return nil, err
			}
			if more, ok := v.([]any); ok { // such as fonts, in a list with one more
				list = append(list, more...)
				continue
			}
			list = append(list, v)
		}
		return list, nil
	case *object:
		o := newObject()
		for _, name := range x.names {
			v, err := ts.plain(x.values[name], inside)
			if err != nil {
				return nil, err
			}
			o.set(name, v)
		}
		return o, nil
	}
	return value, nil
}

func (ts *tokens) follow(name string, inside []string) (any, error) {
	if slices.Contains(inside, name) {
		return nil, &problem{needs: name, circle: true}
	}
	t, part := ts.find(name)
	if t == nil {
		return nil, &problem{needs: name}
	}
	if part == nil {
		part = t.value
	}
	return ts.plain(part, append(inside[:len(inside):len(inside)], name))
}

// textOf writes a value as it is in the middle of a text.
func textOf(value any) string {
	switch x := value.(type) {
	case string:
		return x
	case float64:
		return number(x)
	case []any:
		all := make([]string, len(x))
		for i, e := range x {
			all[i] = textOf(e)
		}
		return strings.Join(all, ", ")
	case *object:
		if n, ok := x.values["value"].(float64); ok {
			return number(n) + x.text("unit")
		}
		c, _ := colorOf(x)
		return c
	}
	return ""
}
