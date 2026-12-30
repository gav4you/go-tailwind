package designtokens

import (
	"archive/zip"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// This file reads the files, and finds out which of them count for which theme.

// object is a { … } in a file, with its names in the order that they have there. A value is a
// string, float64, bool, nil, []any or *object.
type object struct {
	names  []string
	values map[string]any
}

func newObject() *object { return &object{values: map[string]any{}} }

func (o *object) set(name string, value any) {
	if _, ok := o.values[name]; !ok {
		o.names = append(o.names, name)
	}
	o.values[name] = value
}

func (o *object) has(name string) bool { _, ok := o.values[name]; return ok }

func (o *object) object(name string) *object { x, _ := o.values[name].(*object); return x }

func (o *object) text(name string) string { s, _ := o.values[name].(string); return s }

// first returns the value of the first name that there is.
func (o *object) first(names ...string) any {
	for _, name := range names {
		if o.values[name] != nil {
			return o.values[name]
		}
	}
	return nil
}

// parse reads JSON, also with comments and commas at the end, as in .json5 and .jsonc.
func parse(name string, b []byte) (value any, err error) {
	text := strings.TrimPrefix(string(b), "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("%s is empty", name)
	}
	f, err := jsread.Parse(name, "("+text+"\n)")
	if err == nil {
		var x jsread.Node = f.Body[len(f.Body)-1] // if the file has more of them, none is JSON
		if s, ok := x.(*jsread.ExprStmt); ok && len(f.Body) == 1 {
			x = s.X
		}
		value, err = data(f, x)
	}
	// The brackets aren't in the file
	var wrong *jsread.Error
	if errors.As(err, &wrong) {
		if wrong.Line > strings.Count(text, "\n")+1 {
			return nil, fmt.Errorf("%s ends too early", name)
		}
		if wrong.Line == 1 {
			wrong.Col--
		}
		if strings.HasPrefix(wrong.Msg, `expected ")"`) {
			wrong.Msg = notJSON
		}
	}
	return value, err
}

func data(f *jsread.File, x jsread.Node) (any, error) {
	switch x := x.(type) {
	case *jsread.Literal:
		switch v := x.Value.(type) {
		case string, float64, bool:
			return v, nil
		case jsread.Null:
			return nil, nil
		}
	case *jsread.Unary:
		if l, ok := x.X.(*jsread.Literal); ok && x.Op == "-" {
			if n, ok := l.Value.(float64); ok {
				return -n, nil
			}
		}
	case *jsread.Array:
		list := make([]any, len(x.Elems))
		for i, e := range x.Elems {
			if e == nil { // [1, , 2]
				return nil, notData(f, x)
			}
			v, err := data(f, e)
			if err != nil {
				return nil, err
			}
			list[i] = v
		}
		return list, nil
	case *jsread.Object:
		o := newObject()
		for _, p := range x.Props {
			if p.Computed != nil || p.Spread || p.Value == nil {
				return nil, notData(f, x)
			}
			v, err := data(f, p.Value)
			if err != nil {
				return nil, err
			}
			o.set(p.Name, v)
		}
		return o, nil
	}
	return nil, notData(f, x)
}

const notJSON = "this is not JSON"

func notData(f *jsread.File, x jsread.Node) error {
	line, col := f.Position(x.Offset())
	return &jsread.Error{File: f.Name, Line: line, Col: col, Msg: notJSON}
}

// folder is a folder or a .zip file, or the one that a file is in.
type folder struct {
	fs.FS
	name string // as in messages
}

// folderOfFile returns the folder that a file is in, and its name there.
func folderOfFile(name string) (folder, string) {
	dir := filepath.Dir(name)
	return folder{os.DirFS(dir), dir}, filepath.Base(name)
}

func (f folder) path(file string) string { return filepath.Join(f.name, filepath.FromSlash(file)) }

var errNoGroups = errors.New("no groups with design tokens")

func noFile(name string) error { return fmt.Errorf("there is no file %s", name) }

// read reads a file as an object.
func (f folder) read(file string) (*object, error) {
	b, err := fs.ReadFile(f, file)
	var where *fs.PathError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, noFile(f.path(file))
	case errors.As(err, &where):
		where.Path = f.path(file)
	}
	if err != nil {
		return nil, err
	}
	value, err := parse(f.path(file), b)
	if err != nil {
		return nil, err
	}
	o, ok := value.(*object)
	if !ok {
		if list, ok := value.([]any); ok && path.Base(file) == "$themes.json" {
			o = newObject()
			o.set("$themes", list)
			return o, nil
		}
		return nil, fmt.Errorf("%s has %w", f.path(file), errNoGroups)
	}
	return o, nil
}

// layer is a file with tokens, or a part of one.
type layer struct {
	name   string // of the file or the part, which can say what the tokens are for
	tokens *object
}

// source is a file or a folder that somebody named.
type source struct {
	path   string
	mode   string   // of a file: its name, or what Figma says that it is for
	themes []string // that it has besides the usual one, as in the file
	// layers returns what counts for some of its themes, or for the usual one if there are none.
	// Names in later layers replace the same ones in earlier ones.
	layers func(themes []string) []layer
}

func (s source) hasTheme(theme string) bool { return isOneOf(theme, s.themes) }

// dark returns the name that the dark theme has in the file, or "" if there is none.
func (s source) dark() string {
	for _, t := range s.themes {
		if nameOfTheme(t) == "dark" {
			return t
		}
	}
	if i := slices.IndexFunc(s.themes, isDark); i >= 0 {
		return s.themes[i]
	}
	return ""
}

// open reads a source.
func open(name string) (source, error) {
	info, err := os.Stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return source{}, noFile(name)
	case err != nil:
		return source{}, err
	case info.IsDir():
		return readFolder(folder{os.DirFS(name), name})
	}
	if strings.EqualFold(filepath.Ext(name), ".zip") {
		z, err := zip.OpenReader(name)
		if err != nil {
			return source{}, fmt.Errorf("%s: %w", name, err)
		}
		defer z.Close()
		return readFolder(folder{z, name})
	}
	in, file := folderOfFile(name)
	o, err := in.read(file)
	switch {
	case err != nil:
		return source{}, err
	case o.has("resolutionOrder"):
		return readResolver(in, file, o)
	case (o.has("$themes") || o.object("$metadata") != nil && o.object("$metadata").has("tokenSetOrder")) && !refersToSets(o, o):
		return setsOf(name, o), nil
	}
	if sets := setsOfLists(o); sets != nil {
		return setsOf(name, sets), nil
	}
	s := source{path: name, mode: withoutEnd(filepath.Base(name)), layers: func([]string) []layer { return []layer{{name, normal(o)}} }}
	if x := o.object("$extensions"); x != nil && x.text("com.figma.modeName") != "" {
		s.mode = x.text("com.figma.modeName")
	}
	return s, nil
}

// isTokens says by its name if a file can have tokens.
func isTokens(name string) bool {
	return slices.Contains([]string{".json", ".json5", ".jsonc", ".tokens"}, strings.ToLower(path.Ext(name)))
}

// readFolder reads all files in a folder.
func readFolder(in folder) (source, error) {
	sets, others := newObject(), newObject()
	err := fs.WalkDir(in, ".", func(file string, d fs.DirEntry, err error) error {
		switch name := path.Base(file); {
		case err != nil:
			return err
		case d.IsDir() && file != "." && (name == "node_modules" || name[0] == '.'):
			return fs.SkipDir
		case d.IsDir() || !isTokens(name) || name == "package.json" || name[0] == '.':
			return nil
		}
		o, err := in.read(file)
		switch name, lists := path.Base(file), setsOfLists(o); {
		case errors.Is(err, errNoGroups):
			return nil
		case err != nil:
			return err
		case lists != nil:
			for _, theme := range lists.names {
				sets.set(strings.TrimSuffix(file, path.Ext(file))+"/"+theme, lists.values[theme])
			}
		case name == "$themes.json":
			sets.set("$themes", o.values["$themes"])
		case name == "$metadata.json":
			sets.set("$metadata", o)
		case o.has("resolutionOrder"), strings.Contains(o.text("$schema"), "json-schema.org"):
		case formOf(o) == plain: // which could be anything
			others.set(strings.TrimSuffix(file, path.Ext(file)), o)
		default:
			sets.set(strings.TrimSuffix(file, path.Ext(file)), o)
		}
		return nil
	})
	if err != nil {
		return source{}, err
	}
	if len(sets.names) == 0 {
		sets = others
	}
	s := setsOf(in.name, sets)
	if len(s.layers(nil)) == 0 && len(s.themes) == 0 {
		return source{}, fmt.Errorf("%s has no files with design tokens", in.name)
	}
	// Spacing.zip has only Mode 1.tokens.json in it, which doesn't say what the numbers are for
	of, base := s.layers, withoutEnd(filepath.Base(in.name))
	s.layers = func(themes []string) []layer {
		layers := slices.Clone(of(themes))
		for i := range layers {
			layers[i].name = base + "/" + layers[i].name
		}
		return layers
	}
	return s, nil
}

// setsOf reads what Tokens Studio writes: sets of tokens, and themes that say which sets count. A
// folder with files is the same.
func setsOf(name string, o *object) source {
	var order []string
	if meta := o.object("$metadata"); meta != nil {
		list, _ := meta.values["tokenSetOrder"].([]any)
		for _, set := range list {
			if set, ok := set.(string); ok && o.object(set) != nil && !slices.Contains(order, set) {
				order = append(order, set)
			}
		}
	}
	for _, set := range o.names {
		if !strings.HasPrefix(set, "$") && o.object(set) != nil && !slices.Contains(order, set) {
			order = append(order, set)
		}
	}
	sets := make([]layer, len(order))
	for i, set := range order {
		sets[i] = layer{set, normal(o.object(set))}
	}

	// A theme can be in a group, such as Mode or Brand. One of each group counts at a time.
	type theme struct {
		name, group string
		sets        *object
	}
	var themes []theme
	var groups []string
	list, _ := o.values["$themes"].([]any)
	for _, x := range list {
		if x, ok := x.(*object); ok && x.object("selectedTokenSets") != nil {
			themes = append(themes, theme{x.text("name"), x.text("group"), x.object("selectedTokenSets")})
			if !slices.Contains(groups, x.text("group")) {
				groups = append(groups, x.text("group"))
			}
		}
	}
	if !slices.ContainsFunc(themes, func(t theme) bool { return len(t.sets.names) > 0 }) {
		return alternatives(name, sets)
	}
	s := source{path: name}
	usual := map[string]string{}
	for _, group := range groups {
		var names []string
		for _, t := range themes {
			if t.group == group {
				names = append(names, t.name)
			}
		}
		usual[group] = names[usualOf(names, "")]
		for _, name := range names {
			if name != usual[group] && name != "" {
				s.themes = append(s.themes, name)
			}
		}
	}
	s.layers = func(names []string) (layers []layer) {
		count := map[string]bool{}
		for _, group := range groups {
			i := slices.IndexFunc(themes, func(t theme) bool { return t.group == group && isOneOf(t.name, names) })
			if i < 0 {
				i = slices.IndexFunc(themes, func(t theme) bool { return t.group == group && t.name == usual[group] })
			}
			for _, set := range themes[i].sets.names {
				if themes[i].sets.text(set) != "disabled" {
					count[set] = true
				}
			}
		}
		for _, set := range sets {
			if count[set.name] {
				layers = append(layers, set)
			}
		}
		return layers
	}
	return s
}

// refersToSets says if a reference in x begins with the name of a set. Then the sets are groups, because
// with Tokens Studio a reference has no such name.
func refersToSets(o *object, x any) bool {
	switch x := x.(type) {
	case string:
		for _, m := range aliasRe.FindAllStringSubmatch(x, -1) {
			if token, _ := at(o, strings.Split(strings.TrimSpace(m[1]), ".")).(*object); token != nil {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, func(e any) bool { return refersToSets(o, e) })
	case *object:
		return slices.ContainsFunc(x.names, func(name string) bool { return refersToSets(o, x.values[name]) })
	}
	return false
}

// alternatives finds out which of some sets are for which theme, if nothing says so. Those with dark
// in their name are for the dark. If two of the others have the same token with different values, they
// are themes of which one counts at a time, such as light and sepia.
func alternatives(name string, sets []layer) source {
	names, own := make([]string, len(sets)), make([]map[string]any, len(sets))
	for i, set := range sets {
		names[i], own[i] = set.name, map[string]any{}
		eachToken(set.tokens, nil, func(path []string, token *object) {
			own[i][strings.Join(path, ".")] = token.values["$value"]
		})
	}
	dark, rank := darkOnes(names), ranks(names)
	// The usual sets are those that have the most tokens together. So a set that is there once counts,
	// and not one of the five palettes that replace a part of it
	size := make([]int, len(sets))         // of a set and all those that go with it
	clashes := make([][]string, len(sets)) // the names of the others
	for i := range sets {
		size[i] += len(own[i])
		for j := range i {
			switch {
			case differ(own[i], own[j]):
				clashes[i], clashes[j] = append(clashes[i], names[j]), append(clashes[j], names[i])
			case dark[i] == dark[j]:
				size[i] += len(own[j])
				size[j] += len(own[i])
			}
		}
	}
	order := make([]int, len(sets)) // the one that is most likely a usual one comes first
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(rank[a]-rank[b], size[b]-size[a])
	})

	themes := make([]string, len(sets)) // of each set, or "" for the usual one
	values := map[string]map[string]any{}
	for _, i := range order {
		theme := ""
		if dark[i] {
			theme = "dark"
		}
		if differ(own[i], values[theme]) {
			theme = themeName(names[i], clashes[i])
		}
		if themes[i] = theme; values[theme] == nil {
			values[theme] = map[string]any{}
		}
		maps.Copy(values[theme], own[i])
	}
	s := source{path: name}
	for _, theme := range themes {
		if theme != "" && !slices.Contains(s.themes, theme) {
			s.themes = append(s.themes, theme)
		}
	}
	s.layers = func(names []string) (layers []layer) {
		for i, set := range sets {
			if themes[i] == "" {
				layers = append(layers, set)
			}
		}
		for i, set := range sets {
			if isOneOf(themes[i], names) {
				layers = append(layers, set)
			}
		}
		return layers
	}
	return s
}

// differ says if a token has one value here and another one there.
func differ(a, b map[string]any) bool {
	for path, value := range a {
		if other, ok := b[path]; ok && !reflect.DeepEqual(other, value) {
			return true
		}
	}
	return false
}

// themeName returns the name of a theme for a set, such as ocean for ocean/colors: what those that it
// clashes with don't have in theirs.
func themeName(set string, others []string) string {
	for _, part := range slices.Backward(strings.Split(set, "/")) {
		if !slices.ContainsFunc(others, func(other string) bool { return slices.Contains(strings.Split(other, "/"), part) }) {
			return kebab(withoutEnd(part))
		}
	}
	return kebab(set)
}

func isOneOf(theme string, names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return nameOfTheme(name) == nameOfTheme(theme) })
}

// nameOfTheme returns dark for "Dark mode" too.
func nameOfTheme(name string) string { return kebab(withoutMode(name)) }

// withoutEnd returns the name of a file without .json and .tokens, also for brand.tokens.dark.json.
func withoutEnd(name string) string {
	for isTokens(name) {
		name = strings.TrimSuffix(name, path.Ext(name))
	}
	return strings.ReplaceAll(name, ".tokens.", ".")
}

// saysTheme says if the name of a file, a set or a theme ends with a word, as Dark.tokens.json,
// color.dark.json, dark/colors.json, "Brand Dark" and "Dark mode" all do with dark.
func saysTheme(name string, words ...string) bool {
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		all := strings.Split(nameOfTheme(withoutEnd(part)), "-")
		if slices.Contains(words, all[len(all)-1]) {
			return true
		}
	}
	return false
}

func isDark(name string) bool { return saysTheme(name, "dark") }

// darkOnes says which of some sets are for the dark: also those that have dark where another one has light,
// or nothing, as dark-colors.json has with light-colors.json and colors.json.
func darkOnes(names []string) []bool {
	without := func(name, word string) string {
		return strings.Join(slices.DeleteFunc(strings.Split(kebab(name), "-"), func(w string) bool { return w == word }), "-")
	}
	others := map[string]bool{}
	for _, name := range names {
		others[without(name, "light")] = true
	}
	all := make([]bool, len(names))
	for i, name := range names {
		other := without(name, "dark")
		all[i] = isDark(name) || other != kebab(name) && others[other]
	}
	return all
}

var modeRe = regexp.MustCompile(`(?i)(\w)[\s_-]*(?:mode|theme|scheme)$`)

// withoutMode returns Dark for "Dark mode" and "dark-theme".
func withoutMode(name string) string { return modeRe.ReplaceAllString(name, "$1") }

// ranks says how likely it is for each of some themes that it is the usual one. The lowest number is the
// likeliest.
func ranks(names []string) []int {
	starts := make([]string, len(names))
	for i, name := range names {
		starts[i] = kebab(withoutEnd(name)) + "-"
	}
	all := make([]int, len(names))
	for i, name := range names {
		switch {
		case saysTheme(name, "light"):
		case saysTheme(name, "default", "base", "standard", "normal"):
			all[i] = 1
		case isDark(name):
			all[i] = 4
		case slices.ContainsFunc(starts, func(other string) bool { return other != starts[i] && strings.HasPrefix(starts[i], other) }): // brand-ocean next to brand
			all[i] = 3
		default:
			all[i] = 2
		}
	}
	return all
}

// usualOf says which one of some themes counts if nobody chooses another one. If the file says that it is
// the dark one, a light one still comes first: a page is light for Tailwind, and dark where dark: counts.
func usualOf(names []string, usual string) int {
	best, rank := 0, ranks(names)
	for i := range names {
		if rank[i] < rank[best] {
			best = i
		}
	}
	if i := slices.Index(names, usual); i >= 0 && usual != "" && (!isDark(usual) || rank[best] > 0) {
		return i
	}
	return best
}

// readResolver reads a file that says which others count for which theme:
// https://www.designtokens.org/tr/2025.10/resolver/
func readResolver(in folder, file string, o *object) (source, error) {
	// step is a set of tokens, or some of which one counts.
	type step struct {
		layers   []layer
		names    []string // of the contexts
		contexts map[string][]layer
		usual    string
	}
	var steps []step
	s := source{path: in.path(file)}

	var layersOf func(list any, depth int) ([]layer, error)
	layersOf = func(list any, depth int) (layers []layer, err error) {
		if depth > 20 {
			return nil, fmt.Errorf("%s: a set in it needs itself", s.path)
		}
		all, _ := list.([]any)
		for _, x := range all {
			x, ok := x.(*object)
			if !ok {
				continue
			}
			ref := x.text("$ref")
			switch other, inside, _ := strings.Cut(ref, "#"); {
			case ref == "":
				layers = append(layers, layer{s.path, normal(x)})
			case other == "":
				set, _ := at(o, pathOf(inside)).(*object)
				if set == nil {
					return nil, fmt.Errorf("%s has no %s", s.path, ref)
				}
				more, err := layersOf(set.values["sources"], depth+1)
				if err != nil {
					return nil, err
				}
				layers = append(layers, more...)
			case strings.Contains(other, "://"):
				return nil, fmt.Errorf("%s needs %s. go4wind loads nothing from the web, so save it as a file", s.path, other)
			default:
				where, file := folderOfFile(filepath.Join(in.name, filepath.FromSlash(other)))
				tokens, err := where.read(file)
				if err != nil {
					return nil, err
				}
				if tokens, _ = at(tokens, pathOf(inside)).(*object); tokens == nil {
					return nil, fmt.Errorf("%s has no #%s, which %s needs", where.path(file), inside, s.path)
				}
				layers = append(layers, layer{other, normal(tokens)})
			}
		}
		return layers, nil
	}

	order, _ := o.values["resolutionOrder"].([]any)
	for _, x := range order {
		x, ok := x.(*object)
		if !ok {
			continue
		}
		if ref := x.text("$ref"); ref != "" {
			if x, _ = at(o, pathOf(ref)).(*object); x == nil {
				return s, fmt.Errorf("%s has no %s", s.path, ref)
			}
		}
		var st step
		var err error
		if contexts := x.object("contexts"); contexts != nil && len(contexts.names) > 0 {
			st.names, st.contexts = contexts.names, map[string][]layer{}
			st.usual = contexts.names[usualOf(contexts.names, x.text("default"))]
			for _, name := range contexts.names {
				if st.contexts[name], err = layersOf(contexts.values[name], 0); err != nil {
					return s, err
				}
				if name != st.usual && !slices.Contains(s.themes, name) {
					s.themes = append(s.themes, name)
				}
			}
		} else if st.layers, err = layersOf(x.values["sources"], 0); err != nil {
			return s, err
		}
		steps = append(steps, st)
	}
	s.layers = func(names []string) (layers []layer) {
		for _, st := range steps {
			layers = append(layers, st.layers...)
			chosen := st.usual
			for _, name := range st.names {
				if isOneOf(name, names) {
					chosen = name
				}
			}
			layers = append(layers, st.contexts[chosen]...)
		}
		return layers
	}
	return s, nil
}

// at returns what is behind some names in an object, or nil.
func at(x any, path []string) any {
	for _, name := range path {
		switch in := x.(type) {
		case *object:
			x = in.values[name]
		case []any:
			i, err := strconv.Atoi(name)
			if err != nil || i < 0 || i >= len(in) {
				return nil
			}
			x = in[i]
		default:
			return nil
		}
	}
	return x
}

// pathOf returns the names in a reference such as #/color/a~1b: https://www.rfc-editor.org/rfc/rfc6901
func pathOf(ref string) []string {
	ref = strings.TrimPrefix(strings.TrimPrefix(ref, "#"), "/")
	if ref == "" {
		return nil
	}
	path := strings.Split(ref, "/")
	for i, name := range path {
		if plain, err := url.PathUnescape(name); err == nil {
			name = plain
		}
		path[i] = strings.ReplaceAll(strings.ReplaceAll(name, "~1", "/"), "~0", "~")
	}
	return path
}

// hasName says if a name is anywhere in an object.
func hasName(o *object, name string) bool {
	for own, x := range o.values {
		if own == name {
			return true
		}
		if x, ok := x.(*object); ok && hasName(x, name) {
			return true
		}
	}
	return false
}

// normal writes the tokens of a file as the standard has them, with $value and $type. Files for Style
// Dictionary and Tokens Studio can have value and type, and others only names and values.
func normal(o *object) *object {
	switch formOf(o) {
	case old:
		return renamed(o)
	case plain:
		return wrapped(o)
	}
	return pointed(o)
}

// form says how a file has its tokens.
type form int

const (
	standard form = iota // {"$value": "#0a7", "$type": "color"}
	old                  // {"value": "#0a7", "type": "color"}
	plain                // "#0a7"
)

func formOf(o *object) form {
	if hasName(o, "$value") || hasName(o, "$ref") {
		return standard
	}
	// A plain file can have a name such as "value" too, but then there are others next to it
	tokens, others := 0, 0
	var count func(o *object)
	count = func(o *object) {
		if o.has("value") {
			tokens++
			return
		}
		for _, name := range o.names {
			if strings.HasPrefix(name, "$") { // such as $metadata
				continue
			}
			switch x := o.values[name].(type) {
			case *object:
				count(x)
			case string, float64:
				if name != "type" && name != "description" && name != "comment" {
					others++
				}
			}
		}
	}
	if count(o); tokens > others {
		return old
	}
	return plain
}

// pointed gives a value to each token that has a $ref in its place: {"$ref": "#/color/brand"}.
func pointed(o *object) *object {
	n := newObject()
	for _, name := range o.names {
		x := o.values[name]
		if group := o.object(name); group != nil && (name == "$root" || !strings.HasPrefix(name, "$")) {
			x = pointed(group)
		}
		n.set(name, x)
	}
	if ref := o.text("$ref"); ref != "" {
		value := newObject()
		value.set("$ref", ref)
		n.set("$value", value)
	}
	return n
}

func renamed(o *object) *object {
	n := newObject()
	if o.has("value") {
		n.set("$value", o.values["value"])
		for _, name := range []string{"type", "extensions", "$extensions"} {
			if o.has(name) {
				n.set("$"+strings.TrimPrefix(name, "$"), o.values[name])
			}
		}
		return n
	}
	for _, name := range o.names {
		switch x := o.values[name].(type) {
		case *object:
			n.set(name, renamed(x))
		case string:
			if name == "$type" || name == "type" {
				n.set("$type", x)
			}
		}
	}
	return n
}

func wrapped(o *object) *object {
	n := newObject()
	for _, name := range o.names {
		switch x := o.values[name].(type) {
		case *object:
			n.set(name, wrapped(x))
		case string, float64:
			token := newObject()
			token.set("$value", x)
			n.set(name, token)
		}
	}
	return n
}
