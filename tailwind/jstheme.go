package tailwind

import (
	"slices"
	"strings"
	"sync/atomic"

	"github.com/gav4you/go4wind/internal/jsread"
)

// Plugins that change the theme.
//
// With Tailwind 3 a plugin gets the objects and lists of the theme themselves from theme() and
// config(), not copies. What it changes in one of them is changed for all that have it: the
// plugins that run after it, the utilities whose values it has, the variants for screens and
// theme() in CSS. With Tailwind 4 theme() gives a new object, but what is in that is the theme's
// own. The same goes for an object of the config file that is in the theme or in one of the
// settings that Tailwind reads after the plugins ran, such as the safelist, and for the values
// that a plugin gave to matchUtilities().
//
// The engine and a config file can't have the same object here. The one of the config can hold
// functions and null, which the engine has in another form, and Tailwind's own objects are
// there once, for all configs. So each has its own, and the two are twins. sync brings what the
// config changed into the engine's, before the engine looks at it again.
//
//	The config's twin   an object or a list that the config file made, or one that part made for it
//	The engine's twin   part of the config that ResolveConfig gets, of the resolved theme, or the
//	                    values of a utility

// ownTheme is a theme that only one Context has, or one stylesheet for Tailwind 4, because a
// plugin changed something in it.
type ownTheme struct {
	cfg   *Config           // the config that the Context had before
	renew func()            // puts copies in the place of what the utilities so far have as values
	of    map[*Obj]*Obj     // the copy of each object in its theme
	from  map[*Obj]*Obj     // the reverse
	lists map[listKey][]any // the same for the lists that had to be copied
	made  map[*Obj][]*Obj   // the copies by the config's twin
	seen  map[*Obj]bool     // what else is only for this Context, such as the values of a utility
}

// listKey tells a list from all others.
type listKey struct {
	first *any
	n     int
}

func listKeyOf(l []any) listKey {
	if cap(l) == 0 {
		return listKey{}
	}
	return listKey{&l[:1][0], len(l)}
}

func newOwnTheme() *ownTheme {
	return &ownTheme{of: map[*Obj]*Obj{}, from: map[*Obj]*Obj{}, lists: map[listKey][]any{}, made: map[*Obj][]*Obj{}, seen: map[*Obj]bool{}}
}

// ownTheme gives the Context a theme of its own, if it has none, for a change that a plugin made.
func (c *Context) ownTheme() *ownTheme {
	if c.changed != nil {
		return c.changed
	}
	t := newOwnTheme()
	t.cfg, t.renew = c.cfg, c.renew
	cfg := *c.cfg
	for _, o := range []**Obj{&cfg.Theme, &cfg.resolved, &cfg.js} {
		*o, _ = t.copy(*o).(*Obj)
	}
	c.cfg, c.changed = &cfg, t
	c.renew()
	return t
}

// renew puts the copies of the objects that the utilities so far have as values in their place.
func (c *Context) renew() {
	t := c.changed
	clear(t.seen)
	for _, e := range c.classList {
		if e.opts != nil {
			e.opts.given = t.used(e.opts.given)
			if m, ok := e.opts.modifiers.(*Obj); ok {
				e.opts.modifiers = t.used(m)
			}
		}
	}
}

// Places are the objects in which package tailwind4 has parts of a config, for what plugins in
// JavaScript change in them.
type Places struct {
	theme   *Obj          // see NewPlaces
	find    func() []*Obj // the same
	roots   []*Obj        // what it returned
	options []*Obj        // of utilities and variants
	changed *ownTheme
}

// NewPlaces makes them for one stylesheet. find returns the objects, which only that has: the
// resolved theme and others. It is called once, before the first change. What comes from the
// config as it was has to be worked out then. Until then, sections of the theme can still be
// functions.
func NewPlaces(theme *Obj, find func() []*Obj) *Places { return &Places{theme: theme, find: find} }

// all returns the objects, that of the theme first.
func (p *Places) all() []*Obj {
	if p.roots == nil {
		p.roots = p.find()
		for _, o := range p.roots {
			o.own = true
		}
	}
	return slices.Concat(p.roots, p.options)
}

func (p *Places) ownTheme() *ownTheme {
	if p.changed == nil {
		p.changed = newOwnTheme()
		p.changed.renew = p.renew
		p.renew()
	}
	return p.changed
}

func (p *Places) renew() {
	clear(p.changed.seen)
	for _, o := range p.all() {
		p.changed.copy(o)
	}
}

// readSafelist reads the safelist again, which a plugin can have changed.
func (t *ownTheme) readSafelist(cfg *Config) {
	list, _ := cfg.resolved.lookup("safelist").([]any)
	cfg.Safelist, cfg.SafelistPatterns = nil, nil
	new(configResolver).addSafelist(cfg, list)
}

// used returns what takes the place of the values o of a utility.
func (t *ownTheme) used(o *Obj) *Obj {
	if o != nil && o.own {
		t.copy(o)
	} else if own := t.of[o]; own != nil {
		return own
	}
	return o
}

// copy returns the copy of a part of the theme. What is a copy already, and what else only
// this Context has, stays as it is, but not the parts of the theme in it.
func (t *ownTheme) copy(v any) any {
	switch x := v.(type) {
	case *Obj:
		if x == nil || t.from[x] != nil || t.seen[x] {
			return x
		}
		inside := func(o *Obj) *Obj {
			for i, e := range o.few {
				o.few[i] = t.copy(e)
			}
			for k, e := range o.many {
				o.many[k] = t.copy(e)
			}
			return o
		}
		if x.own {
			t.seen[x] = true
			return inside(x)
		}
		o := t.of[x]
		if o == nil {
			o = x.Clone()
			o.own, o.twin, o.run = true, x.twin, x.run
			t.of[x], t.from[o] = o, x
			if o.twin != nil {
				t.made[o.twin] = append(t.made[o.twin], o)
			}
			inside(o)
		}
		return o
	case []any:
		list, isCopy := x, t.lists[listKeyOf(x)] != nil
		for i, e := range x {
			switch e.(type) {
			case *Obj, []any:
				if !isCopy && &list[0] == &x[0] {
					list = append(makeList(0), x...)
					t.lists[listKeyOf(list)] = x
				}
				list[i] = t.copy(e)
			}
		}
		return list
	}
	return v
}

// config is the config as it was before a plugin changed something.
func (c *Context) config() *Config {
	if c.changed != nil {
		return c.changed.cfg
	}
	return c.cfg
}

// runs counts the jsRuns that have a twin of something.
var runs atomic.Uint32

// jsTwins is what a jsRun knows about them.
type jsTwins struct {
	run    uint32              // tells its twins from those of other files
	parts  map[*Obj]*Obj       // the config's twins that part made, by the engine's
	lists  map[listKey]*jsList // all those of lists
	values []jsValues          // of utilities, for Tailwind 3 or if they are a list
	stale  []jsChange
	moved  map[listKey][]any // while sync runs: the new twins of lists, by the old ones
	// before is what the config had in what a plugin changed, for the next Context.
	before    map[any]any
	ctx       *Context // for which a plugin for Tailwind 3 runs, or nil
	last      *Context // for which the last one ran
	places    *Places  // the same for Tailwind 4
	resolving int      // how many functions of a theme run
	running   bool     // a plugin runs
	// loose are the config's twins that got one since a plugin ran, and made the new twins of the
	// lists that it changed. The next Context gets others.
	loose []any
	made  []listKey
}

// jsValues are the values or modifiers of a utility.
type jsValues struct {
	of *Obj    // nil for the selectors of a variant with Tailwind 4
	by *jsList // if they are the items of this list
}

// jsChange says where a config changes one of its twins.
type jsChange struct {
	of any // *Obj or *jsList
	m  *jsModule
	at jsread.Stmt
}

// ---- making twins ----

// twin makes the engine's twin of a value in the theme, or if own is true, of the values of a
// utility. For one that has a twin it is that.
func (r *jsRun) twin(v any, own bool) any {
	as := jsForm{api: r.is4(), twins: true, own: own}
	if r.outside != nil {
		return r.outside.convert(v, as)
	}
	return r.convert(v, as, 0)
}

// is4 reports whether the config is one for Tailwind 4.
func (r *jsRun) is4() bool { return r.reader != nil || r.outside != nil && r.outside.v4 }

// pair makes twins of o, which the engine has, and x, which the config has.
func (r *jsRun) pair(o, x *Obj, own bool) {
	if !x.own && x.js == nil {
		return // one of Tailwind's own, which all configs have
	}
	if r.twins.run == 0 {
		r.twins.run = runs.Add(1)
	}
	o.twin, o.run, o.own, x.twin = x, r.twins.run, own, o
	if r.twins.running {
		r.twins.loose = append(r.twins.loose, x)
	}
}

// pairLists does it for lists. It returns the list that x had already, if nothing has changed.
func (r *jsRun) pairLists(list []any, x *jsList) []any {
	t := &r.twins
	x.stale = false
	if x.twin != nil && t.moved != nil {
		if sameItems(*x.twin, list) {
			return *x.twin
		}
		t.moved[listKeyOf(*x.twin)] = list
	}
	if t.lists == nil {
		t.lists = map[listKey]*jsList{}
	}
	switch {
	case !t.running:
	case x.twin != nil:
		t.made = append(t.made, listKeyOf(list))
	case !x.part:
		t.loose = append(t.loose, x)
	}
	x.twin, t.lists[listKeyOf(list)] = &list, x
	return list
}

func sameItems(a, b []any) bool {
	return slices.EqualFunc(a, b, func(a, b any) bool {
		switch x := a.(type) {
		case nil, string, float64, bool, *Obj:
			return a == b
		case []any:
			y, ok := b.([]any)
			return ok && listKeyOf(x) == listKeyOf(y)
		}
		return false
	})
}

// twinOf returns the config's twin of o, or nil.
func (r *jsRun) twinOf(o *Obj) *Obj {
	if o.run != 0 && o.run == r.twins.run {
		return o.twin
	}
	if theme := r.changed(); theme != nil && theme.from[o] != nil {
		o = theme.from[o]
	}
	return r.twins.parts[o]
}

func (r *jsRun) twinOfList(l []any) *jsList {
	if len(r.twins.lists) == 0 {
		return nil
	}
	return r.twins.lists[listKeyOf(r.original(l))]
}

// original returns the list that l is a copy of, or l.
func (r *jsRun) original(l []any) []any {
	if theme := r.changed(); theme != nil && theme.lists[listKeyOf(l)] != nil {
		return theme.lists[listKeyOf(l)]
	}
	return l
}

// changed is the theme that plugins changed, if that for which one runs, or ran last, has one.
func (r *jsRun) changed() *ownTheme {
	switch t := &r.twins; {
	case t.places != nil:
		return t.places.changed
	case t.ctx != nil:
		return t.ctx.changed
	case t.last != nil:
		return t.last.changed
	}
	return nil
}

// inTheme is value for the theme in a config, for what functions in it return, and for other
// settings that Tailwind reads after the plugins ran.
func (r *jsRun) inTheme(v any) any {
	if r.owners != nil {
		return r.value(v) // for resolveConfig()
	}
	return r.twin(v, r.is4()) // other Contexts can have the theme that ResolveConfig makes
}

// fromTheme is what theme(path), or config(path) if that is the name, gives a plugin for v.
func (r *jsRun) fromTheme(name string, path, v any) any {
	if name == "config" && !inThemePath(path) && (path != "safelist" || r.is4()) {
		if r.outside != nil {
			return r.outside.fromConfig(path, v)
		}
		return r.fromConfig("function", v)
	}
	if x, ok := v.(*Obj); ok && name == "theme" && r.is4() {
		o := sizedObj(x.Len())
		for k, e := range x.All() {
			o.set(k, r.part(k, e))
		}
		o.own = true
		if r.outside != nil {
			return r.outside.values.New(contentsOf(o))
		}
		return o
	}
	return r.part("function", v)
}

// inThemePath reports whether config(path) is a part of the theme.
func inThemePath(path any) bool {
	if list, ok := listOf(path); ok && len(list) > 0 {
		path = list[0]
	}
	s, _ := path.(string)
	return s == "theme" || strings.HasPrefix(s, "theme.") || strings.HasPrefix(s, "theme[")
}

// isTheme reports whether o is the resolved theme while a plugin runs.
func (r *jsRun) isTheme(o *Obj) bool {
	switch t := &r.twins; {
	case t.places != nil:
		return o == t.places.theme
	case t.ctx != nil:
		return o == t.ctx.cfg.Theme
	}
	return false
}

// argument converts argument number i of a function of the plugin API, if Tailwind has the object
// itself and looks at it again later. Else ok is false.
func (r *jsRun) argument(name string, i int, v any) (out any, ok bool) {
	switch {
	case i == 1 && (name == "matchUtilities" || name == "matchComponents"), i == 2 && name == "matchVariant" && r.is4():
		return r.matchOptions(v), true
	case i == 1 && name == "addVariant" && r.is4():
		return r.selectorsOf(v), true
	}
	return nil, false
}

// matchOptions makes the options of matchUtilities(), and with Tailwind 4 of matchVariant().
func (r *jsRun) matchOptions(v any) any {
	other := r.toGo
	from := v
	if r.outside != nil {
		other = func(v any) any { return r.outside.values.ToGo(v, true) }
		r.outside.refresh(v)
		from = r.outside.copyOf(v)
	}
	o, ok := from.(*Obj)
	if !ok {
		return other(v)
	}
	if r.is4() { // Tailwind 4 has the object itself, and looks at it for each class
		out := r.twin(o, true).(*Obj)
		if theme := r.changed(); theme != nil {
			theme.copy(out)
		}
		r.twins.places.options = append(r.twins.places.options, out)
		return out
	}
	out := sizedObj(o.Len())
	for k, e := range r.all(o) {
		if k == "values" || k == "modifiers" {
			e = jsLinked{r.valuesOf(e)}
		} else {
			e = other(e)
		}
		out.set(k, e)
	}
	return out
}

// jsLinked is a value that fromJS leaves as it is.
type jsLinked struct{ v any }

// part is what a plugin gets for v, a part of the theme that has this name where it is.
func (r *jsRun) part(name string, v any) any {
	t := &r.twins
	switch x := v.(type) {
	case *Obj:
		if own := r.twinOf(x); own != nil {
			return r.behind(own)
		}
		of := x
		if theme := r.changed(); theme != nil && theme.from[x] != nil {
			of = theme.from[x]
		}
		o := sizedObj(x.Len())
		o.own, o.twin = true, of
		if t.parts == nil {
			t.parts = map[*Obj]*Obj{}
		}
		t.parts[of] = o
		r.steps += x.Len()
		for k, e := range x.All() {
			o.set(k, r.part(k, e))
		}
		return r.behind(o)
	case []any:
		if own := r.twinOfList(x); own != nil {
			return r.behind(own)
		}
		l := &jsList{items: make([]any, len(x)), part: true}
		if cap(x) > 0 {
			r.pairLists(r.original(x), l)
		}
		r.steps += len(x)
		for i, e := range x {
			l.items[i] = r.part("function", e)
		}
		return r.behind(l)
	}
	if r.outside != nil {
		return r.outside.values.FromGo(name, v)
	}
	return r.fromConfig(name, v)
}

// behind returns the object or the list that own is for a config in another engine, else own.
func (r *jsRun) behind(own any) any {
	if r.outside != nil {
		return r.outside.behind(own)
	}
	return own
}

// valuesOf makes the values or the modifiers of a utility.
func (r *jsRun) valuesOf(v any) any {
	out := r.twin(v, true)
	if theme := r.changed(); theme != nil {
		out = theme.copy(out)
	}
	list, ok := out.([]any)
	if !ok {
		return out
	}
	o := objOf(list)
	r.twins.values = append(r.twins.values, jsValues{of: o, by: r.listBehind(v)})
	return o
}

// selectorsOf makes those of a variant for Tailwind 4, which has a list of them itself.
func (r *jsRun) selectorsOf(v any) any {
	if r.outside != nil {
		r.outside.refresh(v)
	}
	if own := r.listBehind(v); own != nil {
		r.twins.values = append(r.twins.values, jsValues{by: own})
		return r.twin(v, true)
	} else if r.outside != nil {
		return r.outside.values.ToGo(v, true)
	}
	return r.toGo(v)
}

// listBehind returns the list v of a config, or nil if it is none.
func (r *jsRun) listBehind(v any) *jsList {
	if r.outside != nil {
		v = r.outside.copyOf(v)
	}
	list, _ := v.(*jsList)
	return list
}

// ---- changes ----

// handle calls a plugin for Tailwind.
func (r *jsRun) handle(api *PluginAPI, call func()) {
	t := &r.twins
	if api.ctx != t.last || api.places != t.places {
		r.restore()
		t.last, t.places = api.ctx, api.places
	}
	was, running := t.ctx, t.running
	t.ctx, t.running = api.ctx, true
	defer func() { t.ctx, t.running = was, running }()
	call()
	r.sync()
}

// restore puts everything back that plugins changed for another Context or stylesheet. This one
// starts with the theme as the config has it, as the next run of Tailwind does. With Tailwind 4
// the objects that the config itself made stay as they are, as in Node, where several stylesheets
// can have the same config too.
func (r *jsRun) restore() {
	t := &r.twins
	for v, was := range t.before {
		switch x := v.(type) {
		case *Obj:
			was := was.(*Obj)
			x.names, x.few, x.many, x.js, x.stale = was.names, was.few, was.many, was.js, false
		case *jsList:
			*x = *was.(*jsList)
		}
	}
	for _, v := range t.loose {
		switch x := v.(type) {
		case *Obj:
			x.twin = nil
		case *jsList:
			t.made = append(t.made, listKeyOf(*x.twin))
			x.twin = nil
		}
	}
	for _, k := range t.made {
		delete(t.lists, k)
	}
	if r.outside != nil {
		r.outside.restore()
	}
	t.before, t.stale, t.values, t.loose, t.made = nil, nil, nil, nil, nil
}

// changing notes that the config changes v, one of its twins.
func (r *jsRun) changing(m *jsModule, at jsread.Stmt, v any) {
	t := &r.twins
	_, noted := t.before[v]
	if noted = noted || t.last == nil && t.places == nil; !noted && t.before == nil { // if no plugin has run, the change stays
		t.before = map[any]any{}
	}
	switch x := v.(type) {
	case *Obj:
		if !noted && (!r.is4() || x.twin.run == 0) {
			was := x.Clone()
			if x.js != nil {
				js := *x.js
				was.js = &js
			}
			t.before[x] = was
		}
		x.stale = true
	case *jsList:
		if !noted && (!r.is4() || x.part) {
			was := *x
			was.items = append([]any(nil), x.items...)
			t.before[x] = &was
		}
		x.stale = true
	}
	t.stale = append(t.stale, jsChange{v, m, at})
}

// sync brings what the config changed in its twins into those of the engine.
func (r *jsRun) sync() {
	t := &r.twins
	if len(t.stale) == 0 {
		return
	}
	if t.places != nil {
		t.places.all()
	} else if r.is4() {
		r.refuse(t.stale[0], "changing the theme while Tailwind reads it")
	}
	stale := t.stale
	t.stale, t.moved = nil, map[listKey][]any{}
	defer func() { t.moved = nil }()
	for _, c := range stale {
		if x, ok := c.of.(*jsList); ok && x.stale {
			r.twin(x, true)
		}
	}
	for _, c := range stale {
		x, ok := c.of.(*Obj)
		if !ok {
			continue
		}
		x.stale = false
		for _, o := range r.twinsOf(c, x) {
			now := sizedObj(x.Len())
			for k, e := range r.all(x) {
				v := r.twin(e, o.own)
				if theme := r.changed(); theme != nil {
					v = theme.copy(v)
				}
				now.set(k, v)
			}
			o.names, o.few, o.many = now.names, now.few, now.many
		}
	}
	if len(t.moved) > 0 {
		r.moveLists(stale)
	}
}

// themeFor returns the theme that a change at c has to reach. It is nil as long as the theme is
// not resolved.
func (r *jsRun) themeFor(c jsChange) *ownTheme {
	switch t := &r.twins; {
	case t.places != nil:
		return t.places.ownTheme()
	case t.ctx != nil:
		return t.ctx.ownTheme()
	case t.last != nil && t.resolving == 0:
		if t.last.changed == nil {
			r.refuse(c, changedLate)
		}
		return t.last.changed
	}
	return nil
}

const (
	changedLate    = "changing the config when all plugins have run"
	changedContent = "changing the content of the config while the plugins run"
)

// refuse stops the config, because it can't be done what it does at c.
func (r *jsRun) refuse(c jsChange, what string) {
	if r.outside != nil {
		r.outside.refuse(what)
	}
	c.m.unsupported(c.at, what)
}

// twinsOf finds the engine's twins of x that the change c has to reach.
func (r *jsRun) twinsOf(c jsChange, x *Obj) []*Obj {
	if x.twin.own {
		return []*Obj{x.twin}
	}
	theme := r.themeFor(c)
	if theme == nil {
		return []*Obj{x.twin}
	}
	if theme.of[x.twin] == nil {
		if made := theme.made[x]; made != nil {
			return made
		}
		theme.copy(x.twin) // it is not in the theme any more, but a utility can have it as its values
		theme.renew()
	} else if files, _ := r.contentSetting().lookup("files").([]any); slices.Contains(files, any(theme.of[x.twin])) {
		r.refuse(c, changedContent)
	}
	return []*Obj{theme.of[x.twin]}
}

// contentSetting is the setting content of a config for Tailwind 3 while a plugin runs, or nil.
func (r *jsRun) contentSetting() *Obj {
	if r.twins.ctx == nil {
		return nil
	}
	o, _ := r.twins.ctx.cfg.resolved.lookup("content").(*Obj)
	return o
}

// moveLists puts the new twins of lists where the old ones are.
func (r *jsRun) moveLists(stale []jsChange) {
	t := &r.twins
	c := stale[slices.IndexFunc(stale, func(c jsChange) bool { _, isList := c.of.(*jsList); return isList })]
	moved := map[listKey]bool{}
	for _, list := range t.moved {
		moved[listKeyOf(list)] = true
	}
	var places []*Obj
	for _, v := range t.values {
		if v.of != nil {
			now := objOf(*v.by.twin)
			v.of.names, v.of.few, v.of.many = now.names, now.few, now.many
			places = append(places, v.of)
		} else if moved[listKeyOf(*v.by.twin)] {
			r.refuse(c, "changing the list of selectors that a variant has")
		}
	}
	ctx := t.ctx
	if ctx == nil && t.resolving == 0 {
		ctx = t.last
	}
	if t.places != nil {
		places = append(places, t.places.all()...)
	} else if ctx != nil {
		places = append(places, ctx.cfg.resolved)
	}
	mine := true
	r.oldLists(c, places, func(o *Obj, _ string, _ []any) {
		mine = mine && o.own
		if o == r.contentSetting() {
			r.refuse(c, changedContent)
		}
	})
	theme := r.changed()
	if !mine {
		if theme = r.themeFor(c); theme != nil {
			for i, o := range places {
				places[i] = theme.copy(o).(*Obj)
			}
			theme.renew()
		}
	}
	r.oldLists(c, places, func(o *Obj, k string, list []any) {
		if theme != nil {
			list = theme.copy(list).([]any)
		}
		o.set(k, list)
	})
	if ctx != nil && theme != nil {
		if mode := ctx.cfg.resolved.lookup("darkMode"); mode != nil {
			ctx.cfg.DarkMode = mode
		}
	}
}

// oldLists goes through the objects in places, and calls found for each list in them that sync
// made a new twin of.
func (r *jsRun) oldLists(c jsChange, places []*Obj, found func(o *Obj, k string, list []any)) {
	newOf := func(v any) (list []any, ok bool) {
		if l, isList := v.([]any); isList {
			list, ok = r.twins.moved[listKeyOf(r.original(l))]
		}
		return list, ok
	}
	seen := map[*Obj]bool{}
	var look func(v any)
	look = func(v any) {
		switch x := v.(type) {
		case *Obj:
			if x == nil || seen[x] {
				return
			}
			seen[x] = true
			for _, k := range x.names {
				if list, ok := newOf(x.lookup(k)); ok {
					found(x, k, list)
				} else {
					look(x.lookup(k))
				}
			}
		case []any:
			for _, e := range x {
				if _, ok := newOf(e); ok {
					r.refuse(c, "changing a list that is in another one")
				}
				look(e)
			}
		}
	}
	for _, v := range places {
		look(v)
	}
}
