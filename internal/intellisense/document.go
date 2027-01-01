package intellisense

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
)

// Settings are those of an editor that the answers go by. They have the names and the
// defaults of the ones for Tailwind's own extension.
type Settings struct {
	ClassAttributes []*regexp.Regexp // the names of more attributes that hold classes
	ClassFunctions  []*regexp.Regexp // and of more functions that take them
	ClassRegex      []Pattern
}

// Pattern finds class names in a text: the group in Class, inside the group in Container if
// there are both.
type Pattern struct{ Container, Class *regexp.Regexp }

// Document is a text in an editor.
type Document struct {
	Name     string // of the file, whose extension says how to read it
	Text     string
	Settings *Settings

	lists  []List // see Lists
	listed bool
	sheets []Sheet
}

// NewDocument returns a [Document]. language is the one that the editor says it is in. It
// matters for a file whose name does not tell.
func NewDocument(name, language, text string, settings *Settings) *Document {
	if ext := extensions[strings.ToLower(language)]; ext != "" && !isKnown(name) {
		name += ext
	}
	return &Document{Name: name, Text: text, Settings: settings}
}

func isKnown(name string) bool {
	return filekind.IsStylesheet(name) || filekind.IsCode(name) || slices.Contains([]string{".php", ".erb", ".heex", ".eex", ".razor", ".cshtml"}, path.Ext(name))
}

// extensions has one for each language, by the names that editors have for them.
var extensions = map[string]string{
	"css": ".css", "tailwindcss": ".css", "postcss": ".css", "scss": ".scss", "less": ".less", "sass": ".sass", "stylus": ".styl", "sugarss": ".sass",
	"html": ".html", "templ": ".templ", "go": ".go", "gotmpl": ".tmpl", "gohtml": ".gohtml", "gohtmltmpl": ".gohtml", "go.html": ".gohtml",
	"javascript": ".js", "javascriptreact": ".jsx", "typescript": ".ts", "typescriptreact": ".tsx",
	"vue": ".vue", "svelte": ".svelte", "astro": ".astro", "mdx": ".mdx", "markdown": ".mdx",
	"htmldjango": ".html", "django-html": ".html", "handlebars": ".hbs", "hbs": ".hbs", "mustache": ".mustache", "twig": ".twig", "liquid": ".liquid",
	"njk": ".njk", "nunjucks": ".njk", "jade": ".pug", "pug": ".pug", "haml": ".haml", "slim": ".slim", "php": ".php", "blade": ".php",
}

// IsStylesheet reports whether all of the document is a stylesheet.
func (d *Document) IsStylesheet() bool { return filekind.IsStylesheet(d.Name) }

// Sheet is a stylesheet in a document: all of it, or a <style> element.
type Sheet struct {
	Start, End int
	Indented   bool
	// Text is that of the document, with spaces for what is outside of the stylesheet and
	// for comments.
	Text string
}

// Sheets returns the stylesheets in the document.
func (d *Document) Sheets() []Sheet {
	if d.sheets != nil {
		return d.sheets
	}
	d.sheets = []Sheet{}
	add := func(start, end int, indented bool) {
		d.sheets = append(d.sheets, Sheet{start, end, indented, blanked(d.Text, start, end, !strings.HasSuffix(d.Name, ".css"))})
	}
	if d.IsStylesheet() {
		ext := path.Ext(d.Name)
		add(0, len(d.Text), ext == ".sass" || ext == ".styl")
	} else if strings.Contains(d.Text, "</style") || strings.Contains(d.Text, "</STYLE") {
		for _, s := range classfind.StyleElements(d.Text) {
			add(s.Start, s.End, s.Indented)
		}
	}
	return d.sheets
}

// SheetAt returns the stylesheet that a place is in.
func (d *Document) SheetAt(offset int) (s Sheet, ok bool) {
	for _, s := range d.Sheets() {
		if s.Start <= offset && offset <= s.End {
			return s, true
		}
	}
	return s, false
}

// blanked returns a text with spaces for all but a stylesheet in it, and for the comments
// there. In Sass and Less, comments can start with // too.
func blanked(text string, start, end int, slashes bool) string {
	b := []byte(text)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if b[i] != '\n' && b[i] != '\r' {
				b[i] = ' '
			}
		}
	}
	blank(0, start)
	blank(end, len(b))
	for i := start; i < end; i++ {
		switch c := text[i]; {
		case c == '\\':
			i++
		case c == '"' || c == '\'':
			i = min(skipLineString(text, i), end) - 1
		case strings.HasPrefix(text[i:end], "/*"):
			to := end
			if n := strings.Index(text[i+2:end], "*/"); n >= 0 {
				to = i + 2 + n + 2
			}
			blank(i, to)
			i = to - 1
		case slashes && strings.HasPrefix(text[i:end], "//") && (i == start || isSpace(text[i-1])):
			to := end
			if n := strings.IndexByte(text[i:end], '\n'); n >= 0 {
				to = i + n
			}
			blank(i, to)
			i = to - 1
		}
	}
	return string(b)
}

// skipLineString is skipString for a text with mistakes: a string without its end ends with
// the line.
func skipLineString(s string, start int) int {
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case s[start]:
			return i + 1
		case '\n':
			return i
		}
	}
	return len(s)
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// List is a list of class names in a document.
type List struct {
	Words []Word
	// Applied says that it is in an @apply rule.
	Applied bool
	// InCode says that it is a string in code that has to do with classes by a name around it,
	// as in Class: "p-4". It can be a text about them.
	InCode bool
	// Unsure says that it is only a text that can be a list of class names. It is one when
	// Tailwind has some of them.
	Unsure bool
}

// Word is a class name in a document.
type Word struct {
	Text       string
	Start, End int
}

// Lists returns the lists of class names in the document.
func (d *Document) Lists() []List {
	if !d.listed {
		d.lists, d.listed = findLists(d.Name, d.Text, d.Settings), true
	}
	return d.lists
}

func findLists(name, text string, settings *Settings) (lists []List) {
	add := func(words []classfind.Word, l List) {
		for _, w := range words {
			l.Words = append(l.Words, Word{w.Text, w.Pos, w.Pos + len(w.Text)})
		}
		if len(l.Words) > 0 {
			lists = append(lists, l)
		}
	}
	for _, words := range classfind.Applied(name, text) {
		add(words, List{Applied: true})
	}
	for _, found := range settings.Find(name, text) {
		add(found.Words, List{InCode: found.Kind == classfind.Code, Unsure: found.Kind == classfind.Text || found.Kind == classfind.Loose})
	}
	slices.SortStableFunc(lists, func(a, b List) int { return a.Words[0].Start - b.Words[0].Start })
	return lists
}

// Find is [classfind.Find] with what the settings add. s can be nil. In a stylesheet it only
// goes by the patterns.
func (s *Settings) Find(name, text string) []classfind.List { return s.FindValues(name, text, nil) }

// FindValues is Find that also gives the values, as Also.Values in classfind does.
func (s *Settings) FindValues(name, text string, values *[]classfind.Value) (lists []classfind.List) {
	if !filekind.IsStylesheet(name) {
		var also classfind.Also
		if s != nil {
			also = s.also()
		}
		also.Values = values
		lists = classfind.FindAlso(name, text, also)
	}
	if s == nil || len(s.ClassRegex) == 0 {
		return lists
	}
	lists = slices.DeleteFunc(lists, func(l classfind.List) bool { return len(l.Words)+len(l.Built) == 0 })
	for _, at := range s.matches(text) {
		start := at[0]
		found := classfind.List{Kind: classfind.Code, Value: at[0]}
		for _, word := range strings.FieldsFunc(text[at[0]:at[1]], func(r rune) bool { return r < utf8.RuneSelf && isSpace(byte(r)) }) {
			start += strings.Index(text[start:], word)
			found.Words = append(found.Words, classfind.Word{Text: word, Pos: start})
			start += len(word)
		}
		// It can be one that is found without the pattern
		if len(found.Words) > 0 && !slices.ContainsFunc(lists, func(l classfind.List) bool { return len(l.Words) > 0 && l.Words[0].Pos == found.Words[0].Pos }) {
			lists = append(lists, found)
		}
	}
	first := func(l classfind.List) int {
		if len(l.Words) == 0 {
			return l.Built[0].Pos
		}
		return l.Words[0].Pos
	}
	slices.SortStableFunc(lists, func(a, b classfind.List) int { return first(a) - first(b) })
	return lists
}

// also returns the names in the settings for the search.
func (s *Settings) also() classfind.Also {
	oneOf := func(names []*regexp.Regexp) func(string) bool {
		if len(names) == 0 {
			return nil
		}
		return func(name string) bool {
			return slices.ContainsFunc(names, func(re *regexp.Regexp) bool { return re.MatchString(name) })
		}
	}
	return classfind.Also{Attributes: oneOf(s.ClassAttributes), Functions: oneOf(s.ClassFunctions)}
}

// matches returns where the patterns of the settings find class names.
func (s *Settings) matches(text string) (found [][2]int) {
	for _, p := range s.ClassRegex {
		for _, m := range p.Container.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 || m[2] < 0 {
				continue
			}
			if p.Class == nil {
				found = append(found, [2]int{m[2], m[3]})
				continue
			}
			for _, inner := range p.Class.FindAllStringSubmatchIndex(text[m[2]:m[3]], -1) {
				if len(inner) >= 4 && inner[2] >= 0 {
					found = append(found, [2]int{m[2] + inner[2], m[2] + inner[3]})
				}
			}
		}
	}
	return found
}

// WordAt returns the class name at a place, and the list that it is in.
func (d *Document) WordAt(offset int) (word Word, list List, ok bool) {
	for _, l := range d.Lists() {
		for _, w := range l.Words {
			if w.Start <= offset && offset <= w.End {
				return w, l, true
			}
		}
	}
	return word, list, false
}

// Typed is a class name that is being written.
type Typed struct {
	Word       // the part of it before the cursor
	After int  // where the rest ends, after the cursor
	List  List // the others in its list
}

// cursor stands for the place of the cursor while the class names are looked for. A word
// has to be there for a list to be found.
const cursor = "go4windcursor"

// TypedAt returns the class name that is being written at a place. ok is false when no class
// name can be there.
func (d *Document) TypedAt(offset int) (t Typed, ok bool) {
	// The text around is enough, and quicker for a long document. A list that starts
	// before it is not found, though.
	before, after := d.Text[:offset], d.Text[offset:]
	for _, close := range []string{"", `"`, "'", "`", ";"} {
		if close == ";" && !strings.Contains(before[strings.LastIndexByte(before, '\n')+1:], "@apply") {
			break
		}
		for _, l := range findLists(d.Name, before+cursor+close+after, d.Settings) {
			for i, w := range l.Words {
				at := strings.Index(w.Text, cursor)
				if at < 0 || w.Start+at != offset {
					continue
				}
				t = Typed{Word: Word{w.Text[:at], w.Start, offset}, After: offset, List: l}
				if close == "" {
					t.After = w.End - len(cursor)
				}
				t.List.Words = slices.Delete(slices.Clone(l.Words), i, i+1)
				for n, other := range t.List.Words {
					if other.Start >= offset {
						t.List.Words[n].Start -= len(cursor + close)
						t.List.Words[n].End -= len(cursor + close)
					}
				}
				return t, true
			}
		}
	}
	return t, false
}
