package intellisense

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds the mistakes in a stylesheet that one can see without a build of it. A
// build stops at the first one.

// Problem is a mistake in a document, or something to write in a better way.
type Problem struct {
	Start, End int
	// Code is the name of the rule, by which the settings can turn it off. Where Tailwind's own
	// server has the same rule, it has its name.
	Code    string
	Message string
	// HasNoEffect says that the text could as well not be there. An editor shows it faded.
	HasNoEffect bool
	// IsOld says that there is a newer way to write it. An editor strikes it through.
	IsOld   bool
	Related []Note
	Repairs []Repair // the likeliest first
}

// Note is something elsewhere in the document that a problem has to do with.
type Note struct {
	Start, End int
	Message    string
}

// Repair is what helps against a problem.
type Repair struct {
	Title string
	Edits []Edit
	// IsSafe says that it changes nothing about what the page looks like, or that it can't be
	// meant in another way. So it can be made with all others at once.
	IsSafe bool
}

// Edit is a change to a document: Text comes in the place of what is there.
type Edit struct {
	Start, End int
	Text       string
}

// ReplaceWith is the repair that writes something else for a part of the document.
func ReplaceWith(start, end int, text string) Repair {
	return Repair{Title: "Replace with '" + text + "'", Edits: []Edit{{start, end, text}}}
}

var (
	screenRuleRe  = lazyregexp.New(`(?:^|[\s;{}])(@screen)\s+([^\s{};]+)`)
	oldVariantRe  = lazyregexp.New(`(?:^|[\s;{}])(@variant)\s+[\w-]+\s+\([^;{}]+\)\s*;`)
	useVariantRe  = lazyregexp.New(`(?:^|[\s;{}])@variant\s+([^;{}]*[^;{}\s])\s*\{`)
	ownVariantRe  = lazyregexp.New(`@custom-variant\s+([\w-]+)`)
	tailwindAtRe  = lazyregexp.New(`(?:^|[\s;{}])(@tailwind)\s+([^;{}\r\n]*[^;{}\s])`)
	sourceRuleRe  = lazyregexp.New(`(?:^|[\s;{}])@source(\s+not)?\s*("[^"\n]*"|'[^'\n]*'|[^\s;{}()"']*)\s*([;(]?)`)
	sourceValueRe = lazyregexp.New(`(?:^|[\s;{}])@(?:import|reference|tailwind)\s[^;{}]*?\bsource\(\s*("[^"\n]*"|'[^'\n]*'|[^\s;{}()"']*)\s*\)`)
	driveRe       = lazyregexp.New(`^[A-Za-z]:`)
)

// Problems returns the mistakes in the stylesheets of a document, which is in a folder, and
// the class names in it that the project excludes. folder is "" for a document without a
// file.
func (s *System) Problems(d *Document, folder string) (all []Problem) {
	add := func(p Problem) { all = append(all, p) }
	for _, sheet := range d.Sheets() {
		if s.Version == 4 {
			s.sheetProblems4(sheet, folder, add)
		} else {
			s.sheetProblems3(sheet, add)
		}
	}
	for _, r := range d.References() {
		if r.Function != "var" {
			if p, ok := s.pathProblem(r); ok {
				add(p)
			}
		}
	}
	if s.excludes != nil {
		for _, l := range d.Lists() {
			for _, w := range l.Words {
				if s.excludes(w.Text) {
					by := "stylesheet"
					if s.Version == 3 {
						by = "config"
					}
					add(Problem{Start: w.Start, End: w.End, Code: "usedBlocklistedClass", Message: "the " + by + " excludes " + strconv.Quote(w.Text) + ", so it has no CSS"})
				}
			}
		}
	}
	return all
}

func (s *System) sheetProblems3(sheet Sheet, add func(Problem)) {
	for _, m := range screenRuleRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		var screens []string
		for _, screen := range s.three.Screens() {
			screens = append(screens, screen.Name)
		}
		if name := sheet.Text[m[4]:m[5]]; !slices.Contains(screens, name) {
			p := Problem{Start: m[4], End: m[5], Code: "invalidScreen", Message: "the theme has no screen " + strconv.Quote(name)}
			p.suggest(cmp.Or(nearest(name, screens), shortFor(name, screens)))
			add(p)
		}
	}
	for _, m := range tailwindAtRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		switch name := sheet.Text[m[4]:m[5]]; name {
		case "base", "components", "utilities", "variants", "screens":
		default:
			p := Problem{Start: m[4], End: m[5], Code: "invalidTailwindDirective", Message: "@tailwind has no " + strconv.Quote(name)}
			best := nearest(name, []string{"base", "components", "utilities", "variants"})
			if name == "preflight" { // its name before version 1
				best = "base"
			}
			p.suggest(best)
			add(p)
		}
	}
}

func (s *System) sheetProblems4(sheet Sheet, folder string, add func(Problem)) {
	for _, m := range screenRuleRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		name := sheet.Text[m[4]:m[5]]
		p := Problem{Start: m[2], End: m[5], Code: "invalidScreen", Message: "Tailwind 4 has no @screen, so browsers pass over this rule"}
		if !s.isVariant(name) {
			var breakpoints []string
			for _, v := range s.four.Variables() {
				if breakpoint, ok := strings.CutPrefix(v.Name, "--breakpoint-"); ok {
					breakpoints = append(breakpoints, breakpoint)
				}
			}
			name = cmp.Or(nearest(name, breakpoints), shortFor(name, breakpoints))
		}
		if name != "" {
			p.Message += "; write " + strconv.Quote("@variant "+name)
			p.Repairs = []Repair{ReplaceWith(m[2], m[5], "@variant "+name)}
		}
		add(p)
	}
	for _, m := range oldVariantRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		const now = "@custom-variant"
		r := ReplaceWith(m[2], m[3], now)
		r.IsSafe = true
		add(Problem{Start: m[2], End: m[3], Code: "deprecatedAtRule", Message: "@variant is the older name of " + now + " for a variant of your own", IsOld: true, Repairs: []Repair{r}})
	}
	own := map[string]bool{}
	for _, m := range ownVariantRe.FindAllStringSubmatch(sheet.Text, -1) {
		own[m[1]] = true
	}
	for _, m := range useVariantRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		start := m[2]
		for _, name := range splitVariants(sheet.Text[m[2]:m[3]]) {
			at := start + strings.Index(sheet.Text[start:m[3]], name)
			start = at + len(name)
			if name == "" || own[name] || s.isVariant(name) {
				continue
			}
			p := Problem{Start: at, End: at + len(name), Code: "invalidVariant", Message: "unknown variant " + strconv.Quote(name)}
			var names []string
			for _, v := range s.Variants() {
				names = append(names, v.Name)
			}
			p.suggest(nearest(name, names))
			add(p)
		}
	}
	for _, m := range tailwindAtRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		name := sheet.Text[m[4]:m[5]]
		first, rest, _ := strings.Cut(name, " ")
		p := Problem{Start: m[4], End: m[5], Code: "invalidTailwindDirective"}
		switch first {
		case "utilities":
			if rest = strings.TrimSpace(rest); rest == "" || strings.HasPrefix(rest, "source(") {
				continue
			}
			p.Start, p.Message = m[5]-len(rest), "after @tailwind utilities there can only be source(…)"
		case "base", "preflight":
			p.Message = `Tailwind 4 has no "@tailwind ` + first + `"; write @import "tailwindcss/preflight" at the top of the stylesheet, or @import "tailwindcss" for all of Tailwind`
		case "components", "screens", "variants":
			p.Message = `Tailwind 4 has no "@tailwind ` + first + `"; leave it out`
			end := m[5]
			if end < len(sheet.Text) && sheet.Text[end] == ';' {
				end++
			}
			p.HasNoEffect, p.Repairs = true, []Repair{{Title: "Delete '@tailwind " + first + "'", Edits: []Edit{{m[2], end, ""}}, IsSafe: true}}
		default:
			p.Message = "@tailwind has no " + strconv.Quote(name)
			p.suggest(nearest(name, []string{"utilities"}))
		}
		add(p)
	}
	for _, m := range sourceRuleRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		if sheet.Text[m[6]:m[7]] == "(" { // inline(…)
			continue
		}
		s.sourceProblem(sheet, m[4], m[5], "@source", folder, m[2] >= 0, add)
	}
	for _, m := range sourceValueRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
		if sheet.Text[m[2]:m[3]] != "none" {
			s.sourceProblem(sheet, m[2], m[3], "source(…)", folder, false, add)
		}
	}
}

// sourceProblem looks at the path of an @source or a source(…).
func (s *System) sourceProblem(sheet Sheet, start, end int, rule, folder string, isNot bool, add func(Problem)) {
	written := sheet.Text[start:end]
	p := Problem{Start: start, End: end, Code: "invalidSourceDirective"}
	path := strings.Trim(written, `"'`)
	switch {
	case strings.TrimSpace(path) == "":
		if p.Message = rule + " needs the path of a folder or of files"; start == end { // it has no place of its own
			p.Start = strings.LastIndexByte(sheet.Text[:start], '@')
			if i := strings.LastIndex(sheet.Text[:start], "source("); i > p.Start {
				p.Start, p.End = i, end+1
			}
		}
	case path == written:
		p.Message = "the path after " + rule + " needs quotes"
		if rule != "@source" {
			if nearest(written, []string{"none"}) != "" {
				p.Repairs = []Repair{ReplaceWith(start, end, "none")}
			}
		} else if written == "none" {
			p.Message = `"@source none" is no rule; for no files at all, write source(none) after the @import of Tailwind`
			break
		}
		p.Repairs = append(p.Repairs, ReplaceWith(start, end, strconv.Quote(written)))
	case strings.Contains(path, `\`) || driveRe.MatchString(path):
		p.Message = "Tailwind only knows paths with /, also on Windows"
		if slashed := strings.ReplaceAll(strings.ReplaceAll(path, `\\`, `\`), `\`, "/"); !driveRe.MatchString(slashed) {
			p.Repairs = []Repair{ReplaceWith(start, end, written[:1]+slashed+written[:1])}
		}
	default:
		// The part before the first sign of a pattern has to be there
		if folder == "" || isNot {
			return
		}
		fixed := path
		if i := strings.IndexAny(path, "*{[!?"); i >= 0 {
			fixed = path[:strings.LastIndexByte(path[:i], '/')+1]
		}
		file := filepath.FromSlash(fixed)
		if !filepath.IsAbs(file) {
			file = filepath.Join(folder, file)
		}
		if _, err := os.Stat(file); err == nil || !os.IsNotExist(err) {
			return
		}
		p.Code = "missingSource" // it can come later
		p.Message = "there is no " + strconv.Quote(strings.TrimSuffix(fixed, "/")) + ", so Tailwind finds no classes there"
	}
	add(p)
}

// splitVariants splits what follows @variant: hover:focus, sm.
func splitVariants(text string) (names []string) {
	depth, start := 0, 0
	for i := range len(text) {
		switch c := text[i]; {
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case (c == ',' || c == ':') && depth == 0:
			names = append(names, strings.TrimSpace(text[start:i]))
			start = i + 1
		}
	}
	return append(names, strings.TrimSpace(text[start:]))
}

// suggest adds a name to the message, and the repair that writes it.
func (p *Problem) suggest(names ...string) {
	names = slices.DeleteFunc(names, func(name string) bool { return name == "" })
	if len(names) == 0 {
		return
	}
	p.Message += "; did you mean " + strconv.Quote(names[0]) + "?"
	for _, name := range names {
		p.Repairs = append(p.Repairs, ReplaceWith(p.Start, p.End, name))
	}
}

// pathProblem returns the problem with a path that the theme does not have.
func (s *System) pathProblem(r Reference) (p Problem, ok bool) {
	if _, ok := s.ThemeValue(r); ok || r.Fallback || strings.Contains(r.Path, "#{") {
		return p, false
	}
	p = Problem{Start: r.Start, End: r.End, Code: "invalidConfigPath", Message: "the theme has no " + strconv.Quote(r.Path)}
	if s.Version == 4 {
		p.suggest(s.nearestVariable(r.Path))
		return p, true
	}
	object := strings.TrimSuffix(r.Path, ".")
	if keys, ok := s.three.ThemeKeys(object); ok {
		var names []string
		best := ""
		for _, key := range keys {
			if key.Keys < 0 {
				name := joinPath(object, key.Name)
				if names = append(names, name); best == "" || key.Name == "DEFAULT" || key.Name == "500" && !strings.HasSuffix(best, "DEFAULT") {
					best = name
				}
			}
		}
		such := ", but it has " // for a path that ends with a dot
		if object == r.Path {
			p.Message, such = strconv.Quote(r.Path)+" has several values", ", such as "
		}
		if len(keys) == 0 {
			p.Message = strconv.Quote(r.Path) + " has no values"
		}
		if best != "" {
			p.Message += such + strconv.Quote(best)
			p.Repairs = []Repair{ReplaceWith(p.Start, p.End, best)}
		}
		const most = 5
		for _, name := range names {
			if name != best && len(names) <= most {
				p.Repairs = append(p.Repairs, ReplaceWith(p.Start, p.End, name))
			}
		}
		return p, true
	}
	parent, key := cutPath(r.Path)
	if keys, ok := s.three.ThemeKeys(parent); ok {
		var names []string
		for _, key := range keys {
			names = append(names, key.Name)
		}
		if name := nearest(key, names); name != "" {
			p.suggest(joinPath(parent, name))
		}
		return p, true
	}
	// spacing.1.5 has to be spacing[1.5]
	if above, last := cutPath(parent); above != "" {
		if path := joinPath(above, last+"."+key); s.has3(path) {
			p.suggest(path)
		}
	}
	return p, true
}

func (s *System) has3(path string) bool {
	_, err := s.three.ThemeValue(path)
	return err == nil
}

// joinPath returns the path of a key in an object of the theme.
func joinPath(path, key string) string {
	switch {
	case path == "":
		return key
	case strings.ContainsAny(key, "./[]"):
		return path + "[" + key + "]"
	}
	return path + "." + key
}

// shortFor returns the name of a screen that is short for a word, as md is for medium, or "".
func shortFor(word string, names []string) string {
	for _, name := range names {
		rest, ok := word, name != "" && word != "" && name[0] == word[0]
		for i := 0; ok && i < len(name); i++ {
			at := strings.IndexByte(rest, name[i])
			if ok = at >= 0; ok {
				rest = rest[at+1:]
			}
		}
		if ok {
			return name
		}
	}
	return ""
}

// cutPath cuts the last key off a path.
func cutPath(path string) (parent, key string) {
	if inside, ok := strings.CutSuffix(path, "]"); ok {
		if i := strings.LastIndexByte(inside, '['); i >= 0 {
			return path[:i], strings.Trim(inside[i+1:], `"'`)
		}
	}
	i := strings.LastIndexByte(path, '.')
	return path[:max(i, 0)], path[i+1:]
}

// nearestVariable returns the variable of the theme that a path was meant as, or "".
func (s *System) nearestVariable(path string) string {
	if !strings.HasPrefix(path, "--") {
		if path = s.four.VariableName(path); path == "" {
			return ""
		}
	}
	var names []string
	for _, v := range s.four.Variables() {
		if v.Name == path {
			return path
		}
		names = append(names, v.Name)
	}
	return nearest(path, names)
}

// nearest returns the name that another one was meant as, going by the letters, or "". Of two
// that only differ in a number, the nearest is the one whose number is.
func nearest(written string, names []string) string {
	start, number, isNumber := cutNumber(written)
	best, least := "", 0.0
	for _, name := range names {
		if s, n, ok := cutNumber(name); ok && isNumber && s == start {
			if far := max(n-number, number-n); best == "" || far < least {
				best, least = name, far
			}
		}
	}
	if best != "" {
		return best
	}
	limit := min(2, float64(len(written))/3)
	for _, name := range names {
		far := classcheck.Distance(written, name, limit)
		if far <= limit && (best == "" || far < least) {
			best, least = name, far
		}
	}
	return best
}

// cutNumber cuts the number off that a name ends with.
func cutNumber(name string) (start string, n float64, ok bool) {
	i := len(name)
	for i > 0 && (name[i-1] >= '0' && name[i-1] <= '9' || name[i-1] == '.' && i < len(name) && i > 1 && name[i-2] >= '0' && name[i-2] <= '9') {
		i--
	}
	n, err := strconv.ParseFloat(name[i:], 64)
	return name[:i], n, err == nil
}
