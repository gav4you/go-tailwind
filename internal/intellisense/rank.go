package intellisense

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Block is a row of class names that belong together, such as p-0 to p-96. In a list of
// suggestions they follow one another.
type Block struct {
	Root string // p for p-4, max-w for max-w-xl, bg for bg-red-500, and flex for flex
	// Kind is '#' for numbers, '@' for sizes with a name, '~' for the colors of Tailwind's
	// palette, ':' for a variant, and 0 for a name on its own.
	Kind byte
}

func (b Block) String() string {
	switch b.Kind {
	case 0:
		return b.Root
	case ':':
		return b.Root + ":"
	}
	return b.Root + "-" + string(b.Kind)
}

// BlockOf returns the block that a class name without variants is in, and its color in the
// palette.
func BlockOf(name string) (b Block, color string) {
	i := strings.LastIndexByte(name, '-')
	if i <= 0 {
		return Block{name, 0}, ""
	}
	root, last := name[:i], name[i+1:]
	switch _, size := splitSize(name); {
	case size > 0:
		return Block{root, '@'}, ""
	case !isAmount(last):
		return Block{name, 0}, ""
	}
	if i := strings.LastIndexByte(root, '-'); i > 0 && palette[root[i+1:]] {
		return Block{root[:i], '~'}, root[i+1:]
	}
	return Block{root, '#'}, ""
}

// palette are the colors that Tailwind has in shades, such as red-500.
var palette = map[string]bool{
	"slate": true, "gray": true, "zinc": true, "neutral": true, "stone": true, "mauve": true, "olive": true, "mist": true, "taupe": true,
	"red": true, "orange": true, "amber": true, "yellow": true, "lime": true, "green": true, "emerald": true, "teal": true, "cyan": true,
	"sky": true, "blue": true, "indigo": true, "violet": true, "purple": true, "fuchsia": true, "pink": true, "rose": true,
}

// isAmount reports whether a part of a name is a number, such as 4, 0.5, 1/2 or px.
func isAmount(part string) bool {
	return part == "px" || part != "" && '0' <= part[0] && part[0] <= '9' && strings.Trim(part, "0123456789./") == ""
}

// After is what the variants before a class name are about. Others follow hover: than md:.
type After int

const (
	AfterNothing After = iota
	AfterSize          // of the page or a container
	AfterDark
	AfterHover // and active
	AfterFocus
	AfterOthers
)

// scores says how often names are used in public Go projects.
type scores struct {
	blocks map[Block]float64  // for each name in the block
	colors map[string]float64 // 1 for a color of the palette that is used as often as the others
}

// LeastAlone is how often a name is used at least that has an entry of its own in
// popularNames, and not only one for its block.
const LeastAlone = 20

// popular reads the lists in popularNames, such as "flex=4473 p-#=57 p-4=900 ~gray=5.1".
var popular = sync.OnceValue(func() (all [len(popularNames)]scores) {
	for i, list := range popularNames {
		s := scores{map[Block]float64{}, map[string]float64{}}
		for _, entry := range strings.Fields(list) {
			name, number, _ := strings.Cut(entry, "=")
			score, err := strconv.ParseFloat(number, 64)
			if err != nil {
				panic(err)
			}
			last := len(name) - 1
			switch {
			case name[0] == '~':
				s.colors[name[1:]] = score
			case name[last] == ':':
				s.blocks[Block{name[:last], ':'}] = score
			case last > 0 && name[last-1] == '-' && strings.IndexByte("#@~", name[last]) >= 0:
				s.blocks[Block{name[:last-1], name[last]}] = score
			default:
				s.blocks[Block{name, 0}] = score
			}
		}
		all[i] = s
	}
	return all
})

// usual are the names that every project has with a version of Tailwind.
type usual struct {
	names    map[string]bool // of classes, and of variants with a colon
	roots    map[string]bool // what comes before a value: bg for bg-red-500 and max-w for max-w-xl
	takers   map[string]bool // the utilities of Tailwind 4 that take a value
	variants map[string]bool // those that do

	theme  []themeValue
	values map[valueKey]string
	from   map[string][]string // see derived
}

var usual3 = sync.OnceValue(func() usual {
	cfg, err := tailwind.ResolveConfig(nil)
	if err != nil {
		panic(err)
	}
	e, err := tailwind.NewEditor(cfg, "", tailwind.Options{})
	if err != nil {
		panic(err)
	}
	return usualIn(For3(cfg, e))
})

var usual4 = sync.OnceValue(func() usual {
	c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
	if err != nil {
		panic(err)
	}
	return usualIn(For4(c))
})

func usualIn(s *System) usual {
	u := usual{names: map[string]bool{}, roots: map[string]bool{}, takers: map[string]bool{}, variants: map[string]bool{}, theme: s.readTheme(), values: map[valueKey]string{}}
	for _, c := range s.Classes() {
		u.names[c.Name] = true
		if root := rootOf(c.Name); root != "" {
			u.roots[root] = true
		}
	}
	for _, v := range s.Variants() {
		u.names[v.Written+":"] = true
		if v.Arbitrary || v.Value != "" {
			u.variants[v.Name] = true
		}
	}
	for _, v := range u.theme {
		u.values[valueKey{v.space, v.name}] = v.text
	}
	if s.Version == 3 {
		u.from = derived(u.theme)
	} else {
		for _, root := range s.four.Roots() {
			u.takers[root] = true
		}
	}
	return u
}

// rootOf returns what comes before the value in one of Tailwind's names, or "".
func rootOf(class string) string {
	class = strings.TrimPrefix(class, "-")
	if block, _ := BlockOf(class); block.Kind != 0 {
		return block.Root
	}
	return class[:max(strings.LastIndexByte(class, '-'), 0)]
}

// scorer gives each name of a project a score: the higher, the sooner it is suggested.
type scorer struct {
	popular scores
	usual   usual
	prefix  string // of Tailwind 3
	// of are the scores of Tailwind's names by their roots, and own is how many others there
	// are with that root, such as bg-brand. more counts those of plugins and of the project's
	// stylesheets, by their first part, such as badge for badge-soft.
	of        map[string]float64
	own, more map[string]int
}

func (s *System) scorer(after After) *scorer {
	r := &scorer{popular: popular()[after], usual: s.usual(), of: map[string]float64{}, own: map[string]int{}, more: map[string]int{}}
	if s.Version == 3 {
		r.prefix = s.Prefix
	}
	names := s.names()
	for i := range names {
		if names[i].kind == AVariant {
			continue
		}
		if name := r.bare(names[i].Name); strings.HasPrefix(name, "-") {
			continue
		} else if r.usual.names[name] {
			score, _ := r.ofClass(name)
			r.of[rootOf(name)] += score
		} else if root := r.ownRoot(name); root != "" {
			r.own[root]++
		} else {
			first, _, _ := strings.Cut(name, "-")
			r.more[first]++
		}
	}
	return r
}

// bare takes the prefix of Tailwind 3 off a name: -tw-mt-4 and tw-mt-4.
func (r *scorer) bare(name string) string {
	if r.prefix == "" {
		return name
	}
	if rest, ok := strings.CutPrefix(name, "-"); ok {
		return "-" + strings.TrimPrefix(rest, r.prefix)
	}
	return strings.TrimPrefix(name, r.prefix)
}

// ownRoot returns bg for bg-brand-500, or "" if Tailwind has no names like it.
func (r *scorer) ownRoot(name string) string {
	for {
		i := strings.LastIndexByte(name, '-')
		if i < 0 {
			return ""
		}
		if name = name[:i]; r.usual.roots[name] {
			return name
		}
	}
}

// ofClass returns the score of a class, as one of its block and on its own: in p-0 to p-96,
// all are worth the same, but alone p-4 is worth more than the others. What a project adds
// itself to one of Tailwind's roots gets a quarter of what all the others there have, and what
// plugins and stylesheets have for a thing gets as much as a common class.
func (r *scorer) ofClass(name string) (inBlock, alone float64) {
	name = r.bare(name)
	block, color := BlockOf(name)
	alone, isAlone := r.popular.blocks[Block{name, 0}]
	inBlock, ok := r.popular.blocks[block]
	switch {
	case color != "":
		inBlock *= r.popular.colors[color]
	case ok || r.usual.names[name]:
	case name[0] == '-':
		inBlock, _ = r.ofClass(name[1:])
		inBlock /= 100
	default:
		if root := r.ownRoot(name); root != "" {
			inBlock = min(max(r.of[root]/4/float64(max(r.own[root], 1)), 1), 500)
		} else {
			first, _, _ := strings.Cut(name, "-")
			inBlock = min(600/float64(max(r.more[first], 1)), 100)
		}
	}
	if !isAlone {
		if alone = inBlock; r.usual.names[name] {
			alone = min(alone, LeastAlone)
		}
	}
	return inBlock, alone
}

func (r *scorer) ofVariant(written string) float64 {
	score, ok := r.popular.blocks[Block{written, ':'}]
	switch {
	case ok:
		return score
	case r.usual.names[written+":"]:
		return 1
	}
	return 100
}

// name is what a class name can go on with: another variant, or the name of a class.
type name struct {
	Class
	kind    Kind // AVariant, AClass or OwnClass
	variant *Variant
	lower   string
	root    uint8 // how long what comes before the value is, or 0 if there is none
}

// begun is what comes before the name in a class that somebody is writing.
type begun struct {
	variants    []string
	start       string // they as they are written, or the prefix of Tailwind 4
	isImportant bool
	isApplied   bool // it is in @apply
}

// allows reports whether a name can follow.
func (s *System) allows(b *begun, n *name) bool {
	switch n.kind {
	case AVariant: // not a second time, or after the exclamation mark of an important class
		return !b.isImportant && !slices.Contains(b.variants, n.variant.Written)
	case OwnClass:
		return b.allowsOwn()
	}
	return !s.isExcluded(b.start + n.Name)
}

// allowsOwn reports whether a class can follow that Tailwind knows nothing of. It makes none
// with variants from it.
func (b *begun) allowsOwn() bool { return len(b.variants) == 0 && !b.isImportant && !b.isApplied }

// SetOwn says which classes the project has without Tailwind, and the file with the rules for
// each. Nothing may change the map afterwards.
func (s *System) SetOwn(files map[string]string) {
	if !maps.Equal(files, s.own) {
		s.own, s.all, s.entries, s.settings = files, nil, nil, nil
		clear(s.rankings[:])
	}
}

// Own returns the file with the rules for a class that the project has without Tailwind, or ""
// if it isn't one.
func (s *System) Own(class string) (file string) {
	if s.isApart() || !s.isClass(class) {
		return s.own[class]
	}
	return ""
}

// isApart reports whether Tailwind's names start with the prefix of version 4, which is not in
// the names that [System.Classes] returns. Then flex can be a class of the project.
func (s *System) isApart() bool { return s.Version == 4 && s.Prefix != "" }

// names returns the names of the variants and classes, in the order that the project has them
// in, but with its sizes in theirs.
func (s *System) names() []name {
	if s.all != nil {
		return s.all
	}
	classes, variants := s.Classes(), s.Variants()
	all := make([]name, 0, len(variants)+len(classes)+len(s.own))
	s.listed = make(map[string]bool, len(classes))
	for i, v := range variants {
		all = append(all, name{Class{Name: v.Written}, AVariant, &variants[i], strings.ToLower(v.Written), 0})
	}
	for _, c := range bySize(classes) {
		s.listed[c.Name] = true
		block, color := BlockOf(c.Name)
		root := 0
		if block.Kind != 0 && len(block.Root) < 100 {
			if root = len(block.Root); color != "" {
				root += len("-") + len(color)
			}
		}
		all = append(all, name{c, AClass, nil, strings.ToLower(c.Name), uint8(root)})
	}
	for _, own := range slices.Sorted(maps.Keys(s.own)) {
		if s.isApart() || !s.listed[own] {
			all = append(all, name{Class{Name: own}, OwnClass, nil, strings.ToLower(own), 0})
		}
	}
	s.all = all
	return all
}

// bySize returns classes with the sizes in their order: Tailwind has text-2xl before text-xs.
func bySize(classes []Class) []Class {
	places := map[string][]int{}
	for i, c := range classes {
		if root, size := splitSize(c.Name); size > 0 {
			places[root] = append(places[root], i)
		}
	}
	sorted := slices.Clone(classes)
	for _, at := range places {
		sizes := make([]Class, len(at))
		for i, place := range at {
			sizes[i] = classes[place]
		}
		slices.SortStableFunc(sizes, func(a, b Class) int {
			_, x := splitSize(a.Name)
			_, y := splitSize(b.Name)
			return x - y
		})
		for i, place := range at {
			sorted[place] = sizes[i]
		}
	}
	return sorted
}

// namedSizes are in their order.
var namedSizes = []string{"4xs", "3xs", "2xs", "xs", "sm", "base", "md", "lg", "xl", "2xl", "3xl", "4xl", "5xl", "6xl", "7xl", "8xl", "9xl"}

// splitSize splits a name such as max-w-2xl, and says which size it is, from 1. It is 0 for
// other names.
func splitSize(class string) (root string, size int) {
	i := strings.LastIndexByte(class, '-')
	if i < 0 {
		return class, 0
	}
	return class[:i], slices.Index(namedSizes, class[i+1:]) + 1
}

// ranking says how likely the names are after variants.
type ranking struct {
	scores []score // of each name
	order  []int32 // the places of the names, the most likely first
}

type score struct{ inBlock, alone float32 }

func (s *System) ranking(after After) *ranking {
	if s.rankings[after] != nil {
		return s.rankings[after]
	}
	names, scores := s.names(), s.scorer(after)
	r := &ranking{make([]score, len(names)), make([]int32, len(names))}
	for i := range names {
		r.order[i] = int32(i)
		switch n := &names[i]; n.kind {
		case AVariant:
			x := float32(scores.ofVariant(n.Name))
			r.scores[i] = score{x, x}
		default:
			inBlock, alone := scores.ofClass(n.Name)
			r.scores[i] = score{float32(inBlock), float32(alone)}
		}
	}
	slices.SortStableFunc(r.order, func(a, b int32) int { return cmp.Compare(r.scores[b].alone, r.scores[a].alone) })
	s.rankings[after] = r
	return r
}

// after says what variants are about, by the last one.
func (s *System) after(variants []string) After {
	if len(variants) == 0 || s.Version == 4 && len(variants) == 1 && variants[0]+":" == s.Prefix {
		return AfterNothing
	}
	last := variants[len(variants)-1]
	after := AfterOne(last)
	if after != AfterOthers {
		return after
	}
	for _, v := range s.Variants() { // a size of the project
		if v.Written == last && strings.Contains(strings.Join(s.Selectors(v), " "), "width") {
			return AfterSize
		}
	}
	return after
}

// AfterOne says what one of Tailwind's variants is about.
func AfterOne(name string) After {
	_, size := splitSize("-" + name)
	switch {
	case name == "dark":
		return AfterDark
	case strings.Contains(name, "hover"), strings.HasSuffix(name, "active"):
		return AfterHover
	case strings.Contains(name, "focus"):
		return AfterFocus
	case size > 0, strings.HasPrefix(name, "max-"), strings.HasPrefix(name, "min-"), strings.HasPrefix(name, "@"):
		return AfterSize
	}
	return AfterOthers
}

// match returns the names that fit what is written, the best first, and whether there are
// more than most.
func (s *System) match(d *Document, written string, b *begun, most int) (best []*name, isPart bool) {
	type match struct {
		*name
		fit, used int
		score     float32
	}
	query := strings.ToLower(written)
	used := map[usedName]int{}
	for i, name := range s.usedIn(d) {
		used[name] = 100 - i
	}
	names, ranking := s.names(), s.ranking(s.after(b.variants))
	var matches []match
	least := noFit
	for i := range names {
		n := &names[i]
		fit := fitOf(n.lower, query)
		if fit == noFit || !s.allows(b, n) {
			continue
		}
		m := match{n, fit, used[usedName{n.Name, n.kind == OwnClass}], ranking.scores[i].alone}
		// Once somebody writes p- or max-w, all of them follow in their order
		if root := int(n.root); root > 0 && len(query) >= max(root, 2) {
			m.score = ranking.scores[i].inBlock
		}
		m.score = max(m.score, 1)
		switch {
		case fit == hasInside:
			m.score /= 10
		case fit == hasInOrder:
			m.score /= 100
		}
		if n.Name[0] == '-' && query[0] != '-' {
			m.score /= 2
		}
		least = min(least, fit)
		matches = append(matches, m)
	}
	if least <= hasPart {
		matches = slices.DeleteFunc(matches, func(m match) bool { return m.fit == hasInOrder })
	}
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(min(a.fit, hasPart)-min(b.fit, hasPart), b.used-a.used, cmp.Compare(b.score, a.score))
	})
	for _, m := range matches[:min(len(matches), most)] {
		best = append(best, m.name)
	}
	return best, len(matches) > most
}

// fitting returns the names that fit what is written in small letters, the best first.
func fitting(names []string, written string) (best []string) {
	if written == "" {
		return names
	}
	for _, name := range names {
		if fitOf(strings.ToLower(name), written) < hasInOrder {
			best = append(best, name)
		}
	}
	slices.SortStableFunc(best, func(a, b string) int {
		return fitOf(strings.ToLower(a), written) - fitOf(strings.ToLower(b), written)
	})
	return best
}

// How well a name fits what is written
const (
	isSame     = iota
	startsWith // flex-row for fl
	isWithout  // flex-row for flexr
	hasPart    // a later part starts with it: bg-red-500 for red
	hasStarts  // each part starts with a piece of it: items-center for ic
	hasInside  // it is somewhere else in the name
	hasInOrder // the name has its letters, and others in between: text-sm for tx
	noFit
)

func fitOf(name, query string) int {
	i := strings.Index(name, query)
	switch {
	case i == 0 && len(name) == len(query):
		return isSame
	case i == 0:
		return startsWith
	case i < 0 && len(query) == 1:
		return noFit
	case startsWithout(name, query):
		return isWithout
	}
	for at := i; at > 0; {
		if !isLetterOrDigit(name[at-1]) {
			return hasPart
		}
		next := strings.Index(name[at+1:], query)
		if next < 0 {
			break
		}
		at += next + 1
	}
	switch {
	case partsStartWith(name, query):
		return hasStarts
	case i > 0:
		return hasInside
	case hasLetters(name, query):
		return hasInOrder
	}
	return noFit
}

// startsWithout reports whether a name starts with query if its hyphens are left out.
func startsWithout(name, query string) bool {
	if name[0] != query[0] {
		return false
	}
	at := 0
	for i := 0; i < len(name) && at < len(query); i++ {
		if name[i] == query[at] {
			at++
		} else if isLetterOrDigit(name[i]) {
			return false
		}
	}
	return at == len(query)
}

// partsStartWith reports whether query is made of what the parts of a name start with.
func partsStartWith(name, query string) bool {
	n := 0
	for n < min(len(name), len(query)) && name[n] == query[n] {
		n++
	}
	for ; n > 0; n-- {
		if n == len(query) {
			return true
		}
		next := strings.IndexFunc(name[n:], func(c rune) bool { return c < 0x80 && !isLetterOrDigit(byte(c)) })
		if next >= 0 && partsStartWith(name[n+next+1:], query[n:]) {
			return true
		}
	}
	return false
}

// hasLetters reports whether a name has the letters of query in their order, the first of
// them at the start of a part.
func hasLetters(name, query string) bool {
	for i := range len(name) {
		if name[i] != query[0] || i > 0 && isLetterOrDigit(name[i-1]) {
			continue
		}
		at := 1
		for j := i + 1; j < len(name) && at < len(query); j++ {
			if name[j] == query[at] {
				at++
			}
		}
		if at == len(query) {
			return true
		}
	}
	return false
}
