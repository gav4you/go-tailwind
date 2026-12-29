package tailwind

import (
	"slices"
	"strconv"
	"strings"
)

// TwinValues are the values of another JavaScript engine that runs configs, as [Twins] needs to
// know them. Data is an object that a config can write as { … }, or a list. It has to be
// comparable with ==, which tells one object from another.
type TwinValues interface {
	IsData(v any) bool
	// Contents returns the properties of an object, or the items of a list and nil for names.
	Contents(v any) (names []string, values []any)
	// Same reports whether these n are what Contents would return, and Has whether it has this
	// property or item, where value is nil for none.
	Same(v any, names []string, n int, value func(i int) any) bool
	Has(v any, name string, value any) bool
	// Put replaces what is in an object or a list, and New makes one, a list if names is nil.
	Put(v any, names []string, values []any)
	New(names []string, values []any) any
	// ToGo makes a value of this package of any other: for the plugin API, or for a config for
	// Tailwind 3.
	ToGo(v any, api bool) any
	// FromGo does the reverse. The config has the value under this name.
	FromGo(name string, v any) any
	// Fail stops the config with an error.
	Fail(message string)
}

// Twins does for package go4windjs what jstheme.go does for the configs that this package reads:
// while plugins change the theme, it keeps the one that they have and the one that Tailwind has
// the same. The reader of this package notes each change when it happens. Another engine
// doesn't, so Twins has a copy of each object and each list that Tailwind has too, and compares
// them: all of them after a plugin has run, and before theme("a.b") those on the way there.
//
// The copies are what jstheme.go calls the config's twins. They hold the values of JavaScript.
type Twins struct {
	run    jsRun
	values TwinValues
	v4     bool
	copies map[any]any // *Obj or *jsList, by the object or the list
	of     map[any]any // the reverse
	all    []any       // the copies in their order
	inside int         // in how many objects convert is
	open   map[any]bool
	// setting is what config() gave, by the name of the setting that it is in.
	setting map[any]string
	// loose are the copies of what plugins made themselves. The next Context gets others.
	loose   map[any]bool
	loading bool // not a plugin made what is converted now, but the config
	running bool // a plugin runs
	changes int
}

// NewTwins makes them for one engine, which runs configs for Tailwind 3 or 4.
func NewTwins(values TwinValues, v4 bool) *Twins {
	t := &Twins{
		values: values, v4: v4, copies: map[any]any{}, of: map[any]any{}, open: map[any]bool{},
		setting: map[any]string{}, loose: map[any]bool{},
	}
	t.run.outside = t
	return t
}

// ---- from the config ----

// Convert makes a value of this package of a setting that Tailwind reads after the plugins
// ran: theme, safelist, blocklist, or a part of content. ok is false if it contains itself.
func (t *Twins) Convert(v any) (out any, ok bool) { return t.load(v, t.v4) }

// ConvertAPI is Convert for the setting darkMode, whose functions are those of the plugin API.
func (t *Twins) ConvertAPI(v any) (out any, ok bool) { return t.load(v, true) }

// Section is Convert for what a function in the theme returns, which it calls.
func (t *Twins) Section(call func() any) (out any, ok bool) {
	t.run.twins.resolving++
	defer func() { t.run.twins.resolving-- }()
	return t.Convert(call())
}

// containsItself is a panic for a value that does.
type containsItself struct{}

func (t *Twins) load(v any, api bool) (out any, ok bool) {
	was, inside := t.loading, t.inside
	t.loading = true
	defer func() {
		t.loading = was
		if r := recover(); r != nil {
			if _, isIt := r.(containsItself); !isIt {
				panic(r)
			}
			t.inside = inside
			clear(t.open)
			out, ok = nil, false
		}
	}()
	t.refresh(v)
	return t.convert(v, jsForm{api: api, twins: true, own: t.v4}), true
}

// maxInside is how many objects and lists can be in each other in a value.
const maxInside = 1000

// convert makes the engine's twin of a value of JavaScript, or of a copy.
func (t *Twins) convert(v any, as jsForm) any {
	c := v
	switch v.(type) {
	case *Obj, *jsList:
	default:
		if c = t.copyOf(v); c == nil {
			return t.values.ToGo(v, as.api)
		}
	}
	if list, ok := c.(*jsList); ok && list.twin != nil && !list.stale {
		return *list.twin
	} else if o, ok := c.(*Obj); ok && o.twin != nil {
		return o.twin
	}
	if t.open[c] {
		panic(containsItself{})
	}
	t.open[c] = true
	defer delete(t.open, c)
	if x, ok := c.(*jsList); ok {
		list := makeList(len(x.items))
		for i, e := range x.items {
			list[i] = t.convert(e, as)
		}
		return t.run.pairLists(list, x)
	}
	x := c.(*Obj)
	o := sizedObj(x.Len())
	for k, e := range x.All() {
		o.set(k, t.convert(e, as))
	}
	t.run.pair(o, x, as.own)
	return o
}

// ---- the copies ----

// copyOf returns the copy of an object or a list, which it makes if there is none, and nil for
// any other value.
func (t *Twins) copyOf(v any) any {
	if v == nil || !t.values.IsData(v) {
		return nil
	} else if c := t.copies[v]; c != nil {
		return c
	}
	names, values := t.values.Contents(v)
	var c any = &jsList{items: values}
	if names != nil {
		c = &Obj{own: true, outside: true}
		fill(c, names, values)
	}
	t.keep(v, c)
	if !t.loading {
		t.loose[c] = true
	}
	return c
}

func (t *Twins) keep(v, c any) {
	t.copies[v], t.of[c] = c, v
	t.all = append(t.all, c)
}

// behind returns the object or the list that c is a copy of. It makes one for c from part.
func (t *Twins) behind(c any) any {
	v := t.of[c]
	if v == nil {
		v = t.values.New(contentsOf(c))
		t.keep(v, c)
		if !t.same(c) { // JavaScript has numbers as keys in another order
			names, values := t.values.Contents(v)
			fill(c, names, values)
		}
	}
	return v
}

// fill replaces what is in a copy.
func fill(c any, names []string, values []any) {
	switch x := c.(type) {
	case *jsList:
		x.items = values
	case *Obj:
		now := sizedObj(len(names))
		for i, k := range names {
			now.set(k, values[i])
		}
		x.names, x.few, x.many = now.names, now.few, now.many
	}
}

func contentsOf(c any) (names []string, values []any) {
	if x, ok := c.(*jsList); ok {
		return nil, x.items
	}
	x := c.(*Obj)
	values = make([]any, 0, x.Len())
	for _, e := range x.All() {
		values = append(values, e)
	}
	return append([]string{}, x.names...), values
}

// same reports whether the config left what c is a copy of as it was.
func (t *Twins) same(c any) bool {
	if x, ok := c.(*jsList); ok {
		return t.values.Same(t.of[c], nil, len(x.items), func(i int) any { return x.items[i] })
	}
	x := c.(*Obj)
	return t.values.Same(t.of[c], x.names, len(x.names), func(i int) any { return x.lookup(x.names[i]) })
}

// hasTwin reports whether Tailwind has what c is a copy of.
func hasTwin(c any) bool {
	if x, ok := c.(*jsList); ok {
		return x.twin != nil
	}
	return c.(*Obj).twin != nil
}

// check looks if c is still a copy. If not, it makes it one again, and notes the change.
func (t *Twins) check(c any) (changed bool) {
	if t.same(c) {
		return false
	}
	names, values := t.values.Contents(t.of[c])
	if hasTwin(c) {
		if in, ok := t.setting[c]; ok {
			switch name := t.changedSetting(in, c, names, values); name {
			case "":
			case "content":
				t.refuse(changedContent)
			default:
				t.refuse("changing the setting " + name + " of the config while the plugins run")
			}
		}
		if t.running && t.inConfig(c) {
			t.changes++
		}
		t.run.changing(nil, nil, c)
	}
	fill(c, names, values)
	return true
}

// inConfig reports whether c is in the config. What a plugin made can be there too, if one put it
// into the theme, for example.
func (t *Twins) inConfig(c any) bool {
	if !t.loose[c] {
		return true
	}
	seen := map[any]bool{}
	var has func(in any) bool
	has = func(in any) bool {
		_, values := contentsOf(in)
		return slices.ContainsFunc(values, func(v any) bool {
			if v == nil || !t.values.IsData(v) {
				return false
			}
			part := t.copies[v]
			if part == nil || !t.loose[part] || seen[part] {
				return false
			}
			seen[part] = true
			return part == c || has(part)
		})
	}
	return slices.ContainsFunc(t.all, func(in any) bool { return !t.loose[in] && has(in) })
}

// Changes returns how often plugins have changed the config so far, or its theme.
func (t *Twins) Changes() int { return t.changes }

// Restore gives the config what it had before plugins changed it. The next build does that too.
func (t *Twins) Restore() { t.run.restore() }

// refuse stops the config, which does something that can't be done here.
func (t *Twins) refuse(what string) { t.values.Fail(what + " can't be done in go4windjs") }

// Look compares everything. What a plugin changed is in what Tailwind has then.
func (t *Twins) Look() {
	for i := 0; i < len(t.all); i++ {
		if c := t.all[i]; hasTwin(c) {
			t.check(c)
		}
	}
	t.run.sync()
}

// refresh compares everything in v of which there is a copy.
func (t *Twins) refresh(v any) {
	seen := map[any]bool{}
	var walk func(v any)
	walk = func(v any) {
		before := len(t.all)
		c := t.copyOf(v)
		if c == nil || seen[c] {
			return
		}
		seen[c] = true
		if len(t.all) == before {
			t.check(c)
		}
		if t.inside == maxInside {
			t.values.Fail("a value has more than " + strconv.Itoa(maxInside) + " objects and lists in each other")
		}
		t.inside++
		defer func() { t.inside-- }()
		switch x := c.(type) {
		case *jsList:
			for _, e := range x.items {
				walk(e)
			}
		case *Obj:
			for _, e := range x.All() {
				walk(e)
			}
		}
	}
	walk(v)
	t.run.sync()
}

// ---- plugins ----

// Handle runs a plugin for Tailwind, which call does.
func (t *Twins) Handle(api *PluginAPI, call func()) {
	if t.run.twins.last == nil && t.run.twins.places == nil {
		t.Look() // functions in the theme can have changed something too
	}
	was := t.running
	t.running = true
	defer func() { t.running = was }()
	t.run.handle(api, func() {
		t.follow()
		call()
		t.Look()
	})
}

// follow changes the screens in the config that Simplify changed in Tailwind's.
func (t *Twins) follow() {
	for _, c := range t.all {
		x, ok := c.(*Obj)
		if !ok || !x.stale {
			continue
		}
		x.stale = false
		for k, e := range x.All() {
			if s, ok := x.twin.lookup(k).(string); ok && t.values.IsData(e) {
				x.set(k, t.values.FromGo(k, s))
			}
		}
		names, values := contentsOf(x)
		t.values.Put(t.of[x], names, values)
	}
}

// settings are what Tailwind reads of a config itself, some of it after the plugins ran.
var settings = []string{
	"blocklist", "content", "corePlugins", "darkMode", "experimental", "future", "important", "plugins", "prefix",
	"presets", "purge", "safelist", "separator", "theme",
}

// fromConfig is what config(path) gives a plugin for v, which is not in the theme.
func (t *Twins) fromConfig(path, v any) any {
	parts := partsOf(path)
	if x, ok := v.(*Obj); ok && len(parts) == 0 {
		for k, e := range x.All() {
			if k == "theme" {
				t.run.part(k, e)
			} else {
				t.settingOf(k, e)
			}
		}
	}
	return t.settingOf(strings.Join(parts[:min(1, len(parts))], ""), v)
}

func (t *Twins) settingOf(name string, v any) any {
	before := len(t.all)
	out := t.run.part("function", v)
	for _, c := range t.all[before:] {
		t.setting[c] = name
	}
	return out
}

// changedSetting returns the setting that Tailwind reads and that a plugin changed in c, which is
// in the setting in, or if in is "", the config itself. It returns "" if there is none.
func (t *Twins) changedSetting(in string, c any, names []string, values []any) string {
	if in != "" {
		if slices.Contains(settings, in) {
			return in
		}
		return ""
	}
	now := &Obj{}
	fill(now, names, values)
	for _, name := range settings {
		was, had := c.(*Obj).Get(name)
		if _, has := now.Get(name); had != has || has && !t.values.Has(t.of[c], name, was) {
			return name
		}
	}
	return ""
}

// restore does its part of jsRun.restore.
func (t *Twins) restore() {
	for c := range t.run.twins.before {
		names, values := contentsOf(c)
		t.values.Put(t.of[c], names, values)
	}
	left := t.all[:0]
	for _, c := range t.all {
		if !t.loose[c] {
			left = append(left, c)
			continue
		}
		delete(t.copies, t.of[c])
		delete(t.of, c)
	}
	clear(t.all[len(left):])
	t.all = left
	clear(t.loose)
}

// Given returns what theme(path) gives a plugin, or if that is the name, config(path). get
// returns what Tailwind has there.
func (t *Twins) Given(api *PluginAPI, name string, path any, get func() any) any {
	if t.running {
		t.lookAt(api, name, path, map[any]bool{})
	}
	return t.run.fromTheme(name, path, get())
}

// lookAt compares what is on the way to path.
func (t *Twins) lookAt(api *PluginAPI, name string, path any, seen map[any]bool) {
	parts := partsOf(path)
	var v any
	switch {
	case api.places == nil && name == "config":
		v = api.ctx.cfg.JS()
	case api.places == nil:
		v = api.ctx.cfg.Theme
	case name == "theme":
		v = api.places.theme
	case len(parts) == 0:
		return
	case parts[0] == "theme":
		v, parts = api.places.theme, parts[1:]
	case parts[0] == "blocklist" || parts[0] == "darkMode":
		v = api.places.all()[2]
	default:
		return // it has the config's own
	}
	for i := 0; ; i++ {
		var c any
		switch x := v.(type) {
		case *Obj:
			if own := t.run.twinOf(x); own != nil {
				c = own
			}
		case []any:
			if own := t.run.twinOfList(x); own != nil {
				c = own
			}
		default:
			return
		}
		same := c == nil || seen[c]
		if x, ok := c.(*Obj); ok && !same {
			if i < len(parts) {
				same = t.values.Has(t.of[c], parts[i], x.lookup(parts[i]))
			} else {
				same = !t.v4 || name == "config" // the plugin gets the object itself
			}
		}
		if !same && t.check(c) {
			t.run.sync()
			seen[c] = true
			t.lookAt(api, name, path, seen) // there can be others on the way now
			return
		}
		if i == len(parts) {
			return
		}
		next, ok := lookupPath(v, parts[i:i+1])
		if !ok && t.v4 && i+1 < len(parts) { // Tailwind 4 looks for a.b-c too
			parts[i+1] = parts[i] + "-" + parts[i+1]
			continue
		}
		v = next
	}
}

// partsOf returns the names in the path that a plugin calls theme() or config() with.
func partsOf(path any) []string {
	switch x := path.(type) {
	case string:
		return toPath(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = jsString(e)
		}
		return parts
	}
	return nil
}

// Argument converts argument number i of a function of the plugin API, if Tailwind has the
// object itself then and looks at it again later. Else ok is false.
func (t *Twins) Argument(name string, i int, v any) (out any, ok bool) {
	return t.run.argument(name, i, v)
}
