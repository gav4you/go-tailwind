package cascade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file reads stylesheets.

// Source is a stylesheet.
type Source struct {
	Nodes []*tailwind4.TreeNode
	// IsMaybe is set for one that a page need not load.
	IsMaybe bool
}

// Sheet has what stylesheets say about some properties, and about the variables in their values.
type Sheet struct {
	props map[string]bool
	rules map[string][]*rule // by what an element needs for them, see part.keys
	ids   []string           // those of these keys that are for an id
	// registered has the variables with a rule of @property.
	registered map[string]registered
	// needs has the classes and the attributes that the rules for a property go by.
	needs map[string]map[string]bool
	all   layer
	order int
	read  []*rule // until all are there
}

// rule is one with a single selector.
type rule struct {
	selector *selector
	when     []condition
	sets     []*Declaration
}

// Declaration is what a rule says about a property.
type Declaration struct {
	Prop, Value string
	IsImportant bool
	IsBrowsers  bool   // no stylesheet says it, but the browser
	IsOnElement bool   // it is in the style attribute
	of          string // the property that it is written for, such as background
	layer       *layer
	order       int
}

type registered struct {
	inherits  bool
	initial   string
	hasOne    bool
	hasSyntax bool // it can't have any value
}

// layer is one of @layer. What is in no layer of its own comes last in the one around it.
type layer struct {
	name  string
	in    []*layer
	place int
}

// find returns the layer with a name such as "utilities.daisyui".
func (l *layer) find(name string) *layer {
	first, rest, hasMore := strings.Cut(strings.TrimSpace(name), ".")
	i := slices.IndexFunc(l.in, func(o *layer) bool { return o.name == first && first != "" })
	if i < 0 {
		i = len(l.in)
		l.in = append(l.in, &layer{name: first})
	}
	if hasMore {
		return l.in[i].find(rest)
	}
	return l.in[i]
}

func (l *layer) number(from int) int {
	for _, o := range l.in {
		from = o.number(from)
	}
	l.place = from
	return from + 1
}

// Read reads stylesheets for these properties. Of two that say the same the later one wins.
func Read(props []string, from ...Source) *Sheet {
	s := &Sheet{props: map[string]bool{}, rules: map[string][]*rule{}, registered: map[string]registered{}, needs: map[string]map[string]bool{}}
	for _, prop := range props {
		s.props[prop] = true
	}
	browsers, err := tailwind4.ParseNodes(ofBrowsers)
	if err != nil {
		panic(err)
	}
	s.nodes(browsers, place{layer: &s.all, isBrowsers: true})
	for _, one := range from {
		in := place{layer: &s.all}
		if one.IsMaybe {
			in.when = []condition{{is: always(Maybe)}}
		}
		s.nodes(one.Nodes, in)
	}
	s.all.number(0)
	s.index()
	return s
}

// place is where a rule is.
type place struct {
	outer      []*selector // of the rule around it, or nil
	when       []condition
	layer      *layer
	isBrowsers bool
}

func (in place) with(c condition) place {
	in.when = append(slices.Clip(in.when), c)
	return in
}

func (s *Sheet) nodes(all []*tailwind4.TreeNode, in place) {
	var sets []*Declaration
	flush := func() {
		if len(sets) > 0 && in.outer != nil {
			for _, one := range in.outer {
				s.read = append(s.read, &rule{one, in.when, sets})
			}
		}
		sets = nil
	}
	for _, n := range all {
		switch n.Type {
		case "decl":
			if in.outer != nil {
				sets = append(sets, s.declarations(n.Prop, n.Value, n.Important, in)...)
			}
			continue
		case "rule":
			flush()
			if selectors, ok := parseSelectors(n.Selector, in.outer); ok {
				now := in
				now.outer = selectors
				if selectors == nil {
					now.outer = []*selector{} // they are all for parts of an element
				}
				s.nodes(n.Nodes, now)
			}
			continue
		case "atrule":
		default:
			continue
		}
		flush()
		switch n.Name {
		case "media":
			if c := media(n.Params); c.is(Screen{}) != No || c.is(Screen{IsDark: true}) != No || len(c.widths) > 0 {
				s.nodes(n.Nodes, in.with(c))
			}
		case "supports":
			if c := supports(n.Params); c.is(Screen{}) != No {
				s.nodes(n.Nodes, in.with(c))
			}
		case "container", "scope":
			s.nodes(n.Nodes, in.with(condition{is: always(Maybe)}))
		case "layer":
			names := strings.Split(n.Params, ",")
			if n.Nodes == nil && len(names) > 0 && strings.TrimSpace(n.Params) != "" {
				for _, name := range names {
					in.layer.find(name)
				}
				continue
			}
			now := in
			now.layer = in.layer.find(n.Params)
			s.nodes(n.Nodes, now)
		case "property":
			r := registered{}
			for _, d := range n.Nodes {
				switch d.Prop {
				case "syntax":
					r.hasSyntax = strings.Trim(strings.TrimSpace(d.Value), `"'`) != "*"
				case "inherits":
					r.inherits = d.Value == "true"
				case "initial-value":
					r.initial, r.hasOne = strings.TrimSpace(d.Value), true
				}
			}
			s.registered[strings.TrimSpace(n.Params)] = r
		}
	}
	flush()
}

// declarations returns what one in a stylesheet says about the properties that this is about.
func (s *Sheet) declarations(prop, value string, isImportant bool, in place) (all []*Declaration) {
	add := func(name string) {
		s.order++
		all = append(all, &Declaration{Prop: name, Value: strings.TrimSpace(value), IsImportant: isImportant, IsBrowsers: in.isBrowsers, of: prop, layer: in.layer, order: s.order})
	}
	if strings.HasPrefix(prop, "--") {
		add(prop)
		return all
	}
	switch prop = strings.ToLower(prop); prop {
	case "all":
		for _, name := range s.names() {
			if !strings.HasPrefix(name, "--") {
				add(name)
			}
		}
	case "background":
		if isWrong(prop, value) {
			return nil
		}
		for _, name := range []string{"background-color", "background-image"} {
			if s.props[name] {
				add(name)
			}
		}
	case "-webkit-background-clip", "-webkit-filter", "-webkit-mask-image":
		if name := strings.TrimPrefix(prop, "-webkit-"); s.props[name] {
			add(name)
		}
	default:
		if s.props[prop] && !isWrong(prop, value) {
			add(prop)
		}
	}
	return all
}

// names returns the properties that this is about, in the same order each time.
func (s *Sheet) names() (all []string) {
	for name := range s.props {
		all = append(all, name)
	}
	slices.Sort(all)
	return all
}

var variableRe = lazyregexp.New(`(?i)\bvar\(\s*(--[^\s,()]+)`)

// index puts the rules in order that say something about the properties, or about a variable that
// one of their values needs.
func (s *Sheet) index() {
	uses := map[string][]string{} // the variables in the values, by what the values are for
	for _, r := range s.read {
		for _, d := range r.sets {
			for _, m := range variableRe.FindAllStringSubmatch(d.Value, -1) {
				if !slices.Contains(uses[d.Prop], m[1]) {
					uses[d.Prop] = append(uses[d.Prop], m[1])
				}
			}
		}
	}
	for left := s.names(); len(left) > 0; {
		name := left[0]
		left = left[1:]
		for _, next := range append(uses[name], variablesIn(s.registered[name].initial)...) {
			if !s.props[next] {
				s.props[next] = true
				left = append(left, next)
			}
		}
	}
	for _, r := range s.read {
		r.sets = slices.DeleteFunc(slices.Clone(r.sets), func(d *Declaration) bool { return !s.props[d.Prop] })
		if len(r.sets) == 0 {
			continue
		}
		for _, key := range r.selector.parts[len(r.selector.parts)-1].keys() {
			s.rules[key] = append(s.rules[key], r)
			if name := strings.TrimLeft(key, ".[#"); name != key {
				for _, d := range r.sets {
					if s.needs[d.Prop] == nil {
						s.needs[d.Prop] = map[string]bool{}
					}
					s.needs[d.Prop][name] = true
				}
			}
		}
	}
	for key := range s.rules {
		if key[0] == '#' {
			s.ids = append(s.ids, key)
		}
	}
	s.read = nil
}

func variablesIn(value string) (names []string) {
	for _, m := range variableRe.FindAllStringSubmatch(value, -1) {
		names = append(names, m[1])
	}
	return names
}

// ofBrowsers is what a browser says about colors before any stylesheet does.
const ofBrowsers = `
a:any-link { color: linktext }
mark { color: marktext; background-color: mark }
input, textarea, select { color: fieldtext; background-color: field }
input:is([type=checkbox], [type=radio], [type=range], [type=color], [type=file], [type=image], [type=hidden]) { background-color: transparent }
button, input:is([type=button], [type=submit], [type=reset]) { color: buttontext; background-color: buttonface }
dialog, [popover] { color: canvastext; background-color: canvas }
dialog:not([open]), [popover]:not(:popover-open), [hidden], head, script, style, template, title { display: none }
`
