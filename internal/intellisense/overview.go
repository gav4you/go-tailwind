package intellisense

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file says in a few lines what is special about the Tailwind of a project, for a reader who
// knows Tailwind.

// Parts are what [System.About] can be asked for.
var Parts = []string{"colors", "fonts", "text", "spacing", "breakpoints", "containers", "radius", "shadows", "animations", "variants", "classes", "other"}

// space is a group of values in the theme: the variables of Tailwind 4 that start in the same way,
// and the section of Tailwind 3 that is the same.
type space struct {
	part, title string
	variable    string
	section     string
	as          []string // class names with such a value, which is the %
}

var spaces = []space{
	{"colors", "colors", "--color", "colors", []string{"bg-%", "text-%", "border-%"}},
	{"fonts", "fonts", "--font", "fontFamily", []string{"font-%"}},
	{"text", "text sizes", "--text", "fontSize", []string{"text-%"}},
	{"text", "font weights", "--font-weight", "fontWeight", []string{"font-%"}},
	{"text", "letter spacings", "--tracking", "letterSpacing", []string{"tracking-%"}},
	{"text", "line heights", "--leading", "lineHeight", []string{"leading-%"}},
	{"breakpoints", "breakpoints", "--breakpoint", "screens", []string{"%:flex", "max-%:flex"}},
	{"containers", containerSizes, "--container", "maxWidth", []string{"max-w-%"}},
	{"spacing", "spacing", "--spacing", "spacing", []string{"p-%", "gap-%", "w-%"}},
	{"radius", "rounded corners", "--radius", "borderRadius", []string{"rounded-%"}},
	{"shadows", "shadows", "--shadow", "boxShadow", []string{"shadow-%"}},
	{"shadows", "inner shadows", "--inset-shadow", "", []string{"inset-shadow-%"}},
	{"shadows", "drop shadows", "--drop-shadow", "dropShadow", []string{"drop-shadow-%"}},
	{"shadows", "text shadows", "--text-shadow", "", []string{"text-shadow-%"}},
	{"animations", "animations", "--animate", "animation", []string{"animate-%"}},
	{"animations", "timing functions", "--ease", "transitionTimingFunction", []string{"ease-%"}},
	{"other", "blurs", "--blur", "blur", []string{"blur-%"}},
	{"other", "perspectives", "--perspective", "", []string{"perspective-%"}},
	{"other", "aspect ratios", "--aspect", "aspectRatio", []string{"aspect-%"}},
}

// otherVariables are those of Tailwind 4 that are in none of the spaces.
const otherVariables = "other variables of the theme"

const containerSizes = "container sizes"

// themeValue is one value of the theme.
type themeValue struct {
	space string // the title of a space, or the name of another section
	name  string // brand for --color-brand, and gray-50 for colors.gray.50. "" is the usual one
	text  string
	isOwn bool // Tailwind's own theme does not have it, or has something else
}

type valueKey struct{ space, name string }

// themeValues returns all values of the theme. Those that a section of Tailwind 3 has from
// another one are only in that.
func (s *System) themeValues() []themeValue {
	if s.values != nil {
		return s.values
	}
	usual := s.usual()
	all := slices.DeleteFunc(s.readTheme(), isOfScreen)
	s.gone = map[string][]string{}
	own := map[valueKey]string{} // and those that are gone
	has := map[valueKey]bool{}
	isFrom := func(space, name, text string) bool {
		return slices.ContainsFunc(usual.from[space], func(other string) bool { was, ok := own[valueKey{other, name}]; return ok && was == text })
	}
	for i := range all {
		v := &all[i]
		key := valueKey{v.space, v.name}
		has[key] = true
		was, ok := usual.values[key]
		if v.isOwn = !ok || was != v.text; v.isOwn {
			own[key] = v.text
		}
	}
	all = slices.DeleteFunc(all, func(v themeValue) bool {
		return len(usual.from[v.space]) > 0 && (!v.isOwn || isFrom(v.space, v.name, v.text))
	})
	const none = "\x00"
	for _, v := range usual.theme {
		if key := (valueKey{v.space, v.name}); !has[key] {
			own[key] = none
		}
	}
	for _, v := range usual.theme {
		if own[valueKey{v.space, v.name}] == none && !isFrom(v.space, v.name, none) && !isOfScreen(v) {
			s.gone[v.space] = append(s.gone[v.space], v.name)
		}
	}
	s.values = all
	return all
}

// isOfScreen reports whether Tailwind 3 has a value for a breakpoint, as for max-w-screen-md.
func isOfScreen(v themeValue) bool {
	return v.space == containerSizes && strings.HasPrefix(v.name, "screen-")
}

// spaceOf returns the space that a variable of Tailwind 4 is in, and its name there: brand for
// --color-brand. The space is nil for one in none of them.
func spaceOf(variable string) (in *space, name string) {
	for i := range spaces {
		sp := &spaces[i]
		rest, ok := strings.CutPrefix(variable, sp.variable)
		if ok && (rest == "" || rest[0] == '-') && (in == nil || len(sp.variable) > len(in.variable)) {
			in, name = sp, strings.TrimPrefix(rest, "-")
		}
	}
	return in, name
}

// readTheme reads the values of the theme.
func (s *System) readTheme() (all []themeValue) {
	if s.four != nil {
		subs := map[string]int{} // the places of those that can have others below them
		for _, v := range s.four.Variables() {
			if strings.HasPrefix(v.Name, "--typography-") { // which only its plugin reads
				continue
			}
			space, name := otherVariables, v.Name
			if sp, rest := spaceOf(v.Name); sp != nil {
				space, name = sp.title, rest
			}
			text := oneSpaced(strings.TrimSpace(v.Value))
			if of, sub, ok := strings.Cut(name, "--"); ok && space != otherVariables { // --text-lg--line-height
				if at, ok := subs[space+" "+of]; ok {
					all[at].text += "; " + sub + " " + text
					continue
				}
			}
			subs[space+" "+name] = len(all)
			all = append(all, themeValue{space: space, name: name, text: text})
		}
		return all
	}
	var walk func(space, path, name string)
	walk = func(space, path, name string) {
		keys, _ := s.three.ThemeKeys(path)
		for _, k := range keys {
			full := k.Name
			switch {
			case k.Name == "DEFAULT":
				full = name
			case name != "":
				full = name + "-" + k.Name
			}
			if k.Keys >= 0 {
				walk(space, joinPath(path, k.Name), full)
				continue
			}
			all = append(all, themeValue{space: space, name: full, text: withoutQuotes(k.Value)})
		}
	}
	sections, _ := s.three.ThemeKeys("")
	for _, section := range sections {
		if section.Name == "keyframes" || section.Name == "typography" {
			continue
		}
		space := section.Name
		for _, sp := range spaces {
			if sp.section == section.Name {
				space = sp.title
			}
		}
		walk(space, joinPath("", section.Name), "")
	}
	return all
}

// withoutQuotes returns a list or an object as [tailwind.ThemeKey] has it in the way of CSS:
// 1rem, lineHeight: 1.5rem for ["1rem", {lineHeight: "1.5rem"}].
func withoutQuotes(value string) string {
	if value == "" || value[0] != '[' && value[0] != '{' {
		return oneSpaced(strings.TrimSpace(value))
	}
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		switch c := value[i]; c {
		case '"':
			end := skipString(value, i)
			if text, err := strconv.Unquote(value[i:end]); err == nil {
				b.WriteString(text)
			} else {
				b.WriteString(value[i:end])
			}
			i = end - 1
		case '[', ']', '{', '}':
		case ':': // after a key
		default:
			b.WriteByte(c)
		}
	}
	return strings.ReplaceAll(b.String(), "lineHeight", "line-height")
}

// derived says for each section of Tailwind 3's own theme which others it has all values of, as
// backgroundColor has the colors.
func derived(theme []themeValue) map[string][]string {
	values := map[string]map[string]string{}
	var names []string
	for _, v := range theme {
		if values[v.space] == nil {
			values[v.space] = map[string]string{}
			names = append(names, v.space)
		}
		values[v.space][v.name] = v.text
	}
	isBase := func(name string) bool {
		return name == "opacity" || name == "borderWidth" || name != containerSizes && slices.ContainsFunc(spaces, func(sp space) bool { return sp.title == name })
	}
	from := map[string][]string{}
	for _, name := range names {
		for _, of := range names {
			if of == name || isBase(name) || !isBase(of) || len(values[of]) < 3 {
				continue
			}
			hasAll := true
			for key, text := range values[of] {
				hasAll = hasAll && values[name][key] == text
			}
			if hasAll {
				from[name] = append(from[name], of)
			}
		}
	}
	return from
}

// usual returns what every project has with this version of Tailwind.
func (s *System) usual() usual {
	if s.Version == 3 {
		return usual3()
	}
	return usual4()
}

// About returns what is special about the project's Tailwind: what the project adds to it and what
// it takes away. With one of [Parts] it returns all that there is of that.
func (s *System) About(part string) string {
	w := &aboutWriter{System: s, part: part, values: map[string][]themeValue{}, names: map[string]bool{}}
	for _, v := range s.themeValues() {
		if _, ok := w.values[v.space]; !ok {
			w.order = append(w.order, v.space)
		}
		w.values[v.space] = append(w.values[v.space], v)
		if v.isOwn {
			w.names[v.name] = true
		}
	}
	for name := range s.gone {
		if _, ok := w.values[name]; !ok {
			w.values[name] = nil
			w.order = append(w.order, name)
		}
	}
	for _, sp := range spaces {
		w.space(sp)
	}
	slices.Sort(w.order)
	for _, name := range w.order {
		if !slices.ContainsFunc(spaces, func(sp space) bool { return sp.title == name }) {
			w.space(space{part: "other", title: name})
		}
	}
	w.variants()
	w.classes()
	if w.b.Len() == 0 && part == "" {
		return "The project adds nothing to Tailwind's own theme and classes, and takes nothing away.\n"
	}
	return w.b.String()
}

// Names returns the names in what About has of the project's own, in a line for each kind. It is
// short enough to be there from the start.
func (s *System) Names() string {
	var b strings.Builder
	line := func(title string, names []string) {
		const most = 30
		if n := len(names); n > most {
			names = append(slices.Clone(names[:most]), "and "+strconv.Itoa(n-most)+" more")
		}
		if len(names) > 0 {
			b.WriteString(title + ": " + strings.Join(names, " ") + "\n")
		}
	}
	own, values := map[string][]string{}, map[string]bool{}
	for _, v := range s.themeValues() {
		if v.isOwn && v.name != "" {
			own[v.space] = append(own[v.space], v.name)
			values[v.name] = true
		}
	}
	for _, sp := range spaces {
		line(sp.title, families(own[sp.title]))
	}
	var names []string
	for _, row := range (&aboutWriter{System: s}).groups(s.ownNames(values)) {
		names = append(names, strings.Fields(row)...)
	}
	line("classes from its stylesheets and plugins", names)
	return b.String()
}

type aboutWriter struct {
	*System
	part   string // "" for all, but only what is not Tailwind's
	b      strings.Builder
	values map[string][]themeValue // by their spaces
	order  []string                // of the spaces
	names  map[string]bool         // of the project's own values
}

// rowsOf is how many rows a part has at most: in the overview, and on its own.
func (w *aboutWriter) rowsOf(part string) int {
	switch {
	case w.part != "":
		return 400
	case part == "colors":
		return 40
	case part == "other":
		return 8
	}
	return 15
}

// wants reports whether a part was asked for.
func (w *aboutWriter) wants(part string) bool { return w.part == "" || w.part == part }

// list writes a title and what belongs to it, one in a line.
func (w *aboutWriter) list(part, title string, rows []string) {
	if len(rows) == 0 {
		return
	}
	if w.b.Len() > 0 {
		w.b.WriteByte('\n')
	}
	w.b.WriteString(title + "\n")
	most, longest := w.rowsOf(part), w.b.Len()+8_000 // a project can have all classes of another library
	for i, row := range rows {
		if i == most || w.b.Len() > longest {
			w.b.WriteString("  … and " + strconv.Itoa(len(rows)-i) + " more")
			if w.part == "" {
				w.b.WriteString(". Ask about " + part + " for all of them")
			}
			w.b.WriteByte('\n')
			break
		}
		w.b.WriteString("  " + row + "\n")
	}
}

// space writes the values of one.
func (w *aboutWriter) space(sp space) {
	if !w.wants(sp.part) {
		return
	}
	var own, others []themeValue
	for _, v := range w.values[sp.title] {
		if v.isOwn {
			own = append(own, v)
		} else {
			others = append(others, v)
		}
	}
	title := func(values []themeValue) string {
		if len(sp.as) == 0 {
			return sp.title
		}
		name := values[max(slices.IndexFunc(values, func(v themeValue) bool { return v.name != "" }), 0)].name
		if name == "" && sp.variable == "--spacing" {
			name = "1"
		}
		as := make([]string, len(sp.as))
		for k, pattern := range sp.as {
			as[k] = w.with(pattern, name)
		}
		return sp.title + ", as in " + andOf(as)
	}
	if len(own) > 0 {
		w.list(sp.part, title(own)+":", w.rows(sp, own, false))
	}
	w.missing(sp)
	switch {
	case w.part == "" || len(others) == 0 || sp.title == otherVariables:
	case len(sp.as) == 0: // of Tailwind 3's many sections, the names say enough
		names := make([]string, len(others))
		for i, v := range others {
			names[i] = cmp.Or(v.name, "DEFAULT")
		}
		w.note("Tailwind's own " + sp.title + ": " + strings.Join(names, " "))
	default:
		w.list(sp.part, "Tailwind's own "+title(others)+":", w.rows(sp, others, true))
	}
}

// missing says which of Tailwind's own values are not there.
func (w *aboutWriter) missing(sp space) {
	gone := w.gone[sp.title]
	if len(gone) == 0 || sp.title == otherVariables {
		return
	}
	var left []string
	for _, v := range w.usual().theme {
		if v.space == sp.title && !slices.Contains(gone, v.name) {
			left = append(left, v.name)
		}
	}
	gone, left = families(gone), families(left)
	switch {
	case len(left) == 0:
		w.note("Tailwind's own " + sp.title + " are not there.")
	case len(left) < len(gone):
		w.note("Of Tailwind's own " + sp.title + " only these are there: " + strings.Join(left, " "))
	default:
		w.note("Of Tailwind's own " + sp.title + " these are not there: " + strings.Join(gone, " "))
	}
}

// note writes a line of its own.
func (w *aboutWriter) note(text string) {
	if w.b.Len() > 0 {
		w.b.WriteByte('\n')
	}
	w.b.WriteString(text + "\n")
}

// with returns a class name for a value.
func (w *aboutWriter) with(pattern, name string) string {
	class := strings.ReplaceAll(pattern, "%", name)
	if name == "" {
		class = strings.ReplaceAll(strings.ReplaceAll(pattern, "-%", ""), "%", "")
	}
	if w.Version == 3 && w.Prefix != "" {
		if variant, name, ok := strings.Cut(class, ":"); ok {
			return variant + w.Separator + w.Prefix + name
		}
		return w.Prefix + class
	}
	if w.Separator != ":" {
		class = strings.ReplaceAll(class, ":", w.Separator)
	}
	return w.Prefix + class
}

// andOf writes a list as people do.
func andOf(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}

// rows returns the values as lines. The shades of a color are in one, and so are other values that
// only differ in a number. isShort is for Tailwind's own colors, which need not be exact.
func (w *aboutWriter) rows(sp space, values []themeValue, isShort bool) (rows []string) {
	text := func(v themeValue) string {
		if isShort && v.text[:min(1, len(v.text))] != "#" {
			if c, ok := ReadColor(v.text); ok {
				return c.Hex()
			}
		}
		parts := strings.Split(v.text, "; ") // a size of text with its height of a line
		for i, part := range parts {
			parts[i] = w.shown().plain(part)
		}
		return strings.Join(parts, ", ")
	}
	counts := map[string]int{}
	for _, v := range values {
		if family, _ := cutShade(v.name); family != "" {
			counts[family]++
		}
	}
	at := map[string]int{}
	for _, v := range values {
		family, shade := cutShade(v.name)
		switch {
		case family == "" || counts[family] < 2:
			name := v.name
			if name == "" {
				if name = sp.title; len(sp.as) > 0 {
					name = w.with(sp.as[0], "")
				}
				if sp.variable == "--spacing" {
					name = "one step, as in " + w.with(sp.as[0], "1")
				}
			}
			rows = append(rows, strings.TrimSpace(name+": "+text(v)))
		case at[family] == 0:
			rows = append(rows, family+"-*: "+shade+" "+text(v))
			at[family] = len(rows)
		default:
			rows[at[family]-1] += ", " + shade + " " + text(v)
		}
	}
	return rows
}

// cutShade splits red-500. The first part is "" for a name without a number.
func cutShade(name string) (family, shade string) {
	i := strings.LastIndexByte(name, '-')
	if i <= 0 || !isAmount(name[i+1:]) {
		return "", ""
	}
	return name[:i], name[i+1:]
}

// families returns red-* for red-50 to red-950.
func families(names []string) (short []string) {
	seen, counts := map[string]bool{}, map[string]int{}
	for _, name := range names {
		family, _ := cutShade(name)
		counts[family]++
	}
	for _, name := range names {
		if family, _ := cutShade(name); family != "" && counts[family] > 1 {
			name = family + "-*"
		}
		if !seen[name] {
			seen[name] = true
			short = append(short, cmp.Or(name, "the one without a name"))
		}
	}
	return short
}

// variants writes what the project adds to them, and how dark: works.
func (w *aboutWriter) variants() {
	if !w.wants("variants") {
		return
	}
	usual := w.usual()
	names := map[string]bool{} // of Tailwind's
	for name := range usual.names {
		if name, ok := strings.CutSuffix(name, ":"); ok {
			names[name] = true
		}
	}
	screens := map[string]bool{}
	for _, v := range w.values["breakpoints"] {
		screens[v.name] = true
	}
	var rows []string
	seen := map[string]bool{}
	families, counts := map[string]int{}, []int{} // the row of prose-headings, prose-h1 and so on
	for _, v := range w.Variants() {
		isStatic := !v.Arbitrary && v.Value == ""
		switch {
		case isStatic && names[v.Written], screens[v.Name], usual.variants[v.Name], seen[v.Written]:
			continue
		}
		seen[v.Written] = true
		family, last, _ := strings.Cut(v.Written, "-")
		if i, ok := families[family]; ok && last != "" && w.part == "" {
			if counts[i]++; counts[i] == 1 {
				rows[i] += ". Others of these are"
			}
			rows[i] += " " + v.Written + w.Separator
			continue
		}
		families[family], counts = len(rows), append(counts, 0)
		about := "takes a value"
		if selectors := w.Selectors(v); len(selectors) > 0 {
			if about = strings.Join(selectors, ", "); len(about) > 120 {
				about = about[:strings.LastIndexAny(about[:120], " ,:>")+1] + " …"
			}
		}
		rows = append(rows, v.Written+w.Separator+" "+about)
	}
	w.list("variants", "variants:", rows)
	if dark := w.Selectors(Variant{Name: "dark", Written: "dark"}); len(dark) > 0 {
		about := strings.Join(dark, ", ")
		if about == "@media (prefers-color-scheme: dark)" {
			if w.part == "" {
				return
			}
			about += ", the setting of the system"
		}
		w.note("dark" + w.Separator + " stands for " + about)
	}
}

// classes writes the names of the classes that Tailwind has none like.
func (w *aboutWriter) classes() {
	if !w.wants("classes") {
		return
	}
	names := w.ownNames(w.names)
	if w.four != nil {
		for _, root := range w.four.Roots() {
			if !w.usual().takers[root] && !strings.HasPrefix(root, "-") {
				names = append(names, w.Prefix+root+"-*")
			}
		}
	}
	if len(names) > 0 {
		rows := w.groups(names)
		w.list("classes", "classes from its stylesheets and plugins, which work with variants:", rows)
		if w.part == "" && strings.Contains(rows[0], "-* ") {
			w.b.WriteString("  Ask about classes for all of them\n")
		}
	}
	if len(w.own) > 0 {
		var others []string
		inVariants := w.inVariants()
		for i := range w.System.names() {
			if n := &w.all[i]; n.kind == OwnClass && !inVariants[n.Name] {
				others = append(others, n.Name)
			}
		}
		w.list("classes", "classes that Tailwind knows nothing of, for which there are no variants:", w.groups(others))
	}
}

// inVariants returns the classes that variants are for, such as .dark.
func (s *System) inVariants() map[string]bool {
	names := map[string]bool{}
	for _, v := range s.Variants() {
		if v.Arbitrary || v.Value != "" {
			continue
		}
		for _, selector := range s.Selectors(v) {
			for _, m := range classRe.FindAllStringSubmatch(selector, -1) {
				names[m[1]] = true
			}
		}
	}
	return names
}

var classRe = lazyregexp.New(`\.([a-zA-Z_][\w-]*)`)

// ownNames returns the classes that Tailwind has none like, such as btn. Those that only have
// one of the project's values, such as bg-brand, are not among them.
func (s *System) ownNames(values map[string]bool) (names []string) {
	r := s.scorer(AfterNothing)
	for _, n := range s.names() {
		bare := r.bare(n.Name)
		if n.kind != AClass || strings.HasPrefix(bare, "-") || r.usual.names[bare] {
			continue
		}
		if root := r.ownRoot(bare); root != "" && values[bare[len(root)+1:]] {
			continue
		}
		names = append(names, s.written(&n))
	}
	return names
}

// inBraces writes delay-0, delay-75 and delay-100 as delay-{0,75,100}, and all names that have a
// color as one.
func (w *aboutWriter) inBraces(names []string) (short []string) {
	isColor := map[string]bool{}
	for _, v := range w.values["colors"] {
		isColor[v.name] = v.name != ""
	}
	parts := func(name string) (family, last string) {
		for i := len(w.Prefix) + 1; i < len(name); i++ {
			if name[i] == '-' && isColor[name[i+1:]] {
				return name[:i], "<color>"
			}
		}
		return cutShade(name)
	}
	counts, at := map[string]int{}, map[string]int{}
	for _, name := range names {
		family, _ := parts(name)
		counts[family]++
	}
	for _, name := range names {
		family, last := parts(name)
		switch i, ok := at[family]; {
		case family == "" || counts[family] < 3:
			short = append(short, name)
		case !ok:
			at[family] = len(short)
			short = append(short, family+"-{"+last+"}")
		case last != "<color>":
			short[i] = strings.TrimSuffix(short[i], "}") + "," + last + "}"
		}
	}
	for i, name := range short {
		short[i] = strings.Replace(name, "{<color>}", "<color>", 1)
	}
	return short
}

// groups returns names in rows, those with the same first part in one.
func (w *aboutWriter) groups(names []string) (rows []string) {
	at := map[string]int{}
	counts := make([]int, 0, len(names))
	most := 60 // in a row
	if w.part == "" {
		most = 8
	} else {
		names = w.inBraces(names)
	}
	first := func(name string) string {
		name = strings.TrimPrefix(name, w.Prefix)
		if i := strings.IndexAny(name[min(1, len(name)):], "-_:"); i >= 0 {
			name = name[:i+1]
		}
		return name
	}
	for _, name := range names {
		group := first(name)
		i, ok := at[group]
		if !ok {
			at[group] = len(rows)
			rows, counts = append(rows, name), append(counts, 1)
			continue
		}
		if counts[i]++; counts[i] <= most {
			rows[i] += " " + name
		}
	}
	if most := w.rowsOf("classes"); w.part == "" && len(rows) > most { // then only what they start with
		all := make([]string, len(rows))
		for i, name := range rows {
			if all[i], _, _ = strings.Cut(name, " "); counts[i] > 1 {
				all[i] = w.Prefix + first(name) + "-*"
			}
		}
		return []string{strings.Join(all, " ")}
	}
	for i, n := range counts {
		if n > most {
			rows[i] += " and " + strconv.Itoa(n-most) + " more"
		}
	}
	return rows
}
