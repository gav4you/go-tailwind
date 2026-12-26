package go4wind

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds classes that have no effect because of others in the same list. Of two
// classes for the same, the one that comes later in the stylesheet wins, wherever they
// are in the list:
//
//	<h1 class="text-white bg-clip-text text-transparent">It is white</h1>
//
// With "text-transparent text-white" the page looks as its author wrote it. So a class is
// only reported when it loses against one before it.

// contrary has the classes that are always on an element together, in groups.
type contrary struct {
	files map[string][]string // that have a group, by its words
	names map[string]bool     // all of the classes
}

// lost is a class that has no effect.
type lost struct {
	place int      // in its group
	by    []string // the classes that win
}

func (l lost) reason() string {
	var by []string
	for _, class := range l.by {
		by = append(by, strconv.Quote(class))
	}
	come := "comes"
	if len(by) > 1 {
		come = "come"
	}
	return fmt.Sprintf("next to %s, which %s later in Tailwind's CSS", strings.Join(by, " and "), come)
}

// look notes the groups in a file.
func (t *contrary) look(c *checker, file, src string, lists []list) {
	for _, l := range lists {
		for _, words := range c.together(src, l) {
			group := texts(words)
			files, ok := t.files[group]
			if !ok {
				for _, w := range words {
					t.names[w.Text] = true
				}
			}
			if len(files) == 0 || files[len(files)-1] != file {
				t.files[group] = append(files, file)
			}
		}
	}
}

// together returns the classes of Tailwind in a list that are always on an element
// together, in groups of two or more.
func (c *checker) together(src string, l list) (groups [][]classfind.Word) {
	if l.Kind == classfind.Loose || l.Kind == classfind.Text && l.exist < len(l.Words) {
		return nil // it can be anything, such as the path of an SVG: "h12 v-50 h-10"
	}
	for _, words := range runs(src, l.Words) {
		if len(words) > 1 {
			words = slices.DeleteFunc(slices.Clone(words), func(w classfind.Word) bool {
				return !c.Has(w.Text) || !c.Exists(w.Text) || c.isIgnored(w.Text)
			})
		}
		if len(words) > 1 {
			groups = append(groups, words)
		}
	}
	return groups
}

func texts(words []classfind.Word) string {
	var all strings.Builder
	for _, w := range words {
		all.WriteString(w.Text + " ")
	}
	return all.String()
}

// mergeRe matches what comes before the argument of a function that merges classes, as
// tailwind-merge does. There the order in the list decides.
var mergeRe = lazyregexp.New(`(?i)(?:merge\w*|\b(?:cn|cx|tw))\((?:[^()]|\([^()]*\))*$`)

// problems returns the problems in each file.
func (t *contrary) problems(c *checker) (map[string][]Problem, error) {
	groups, err := t.losses(c)
	if len(groups) == 0 || err != nil {
		return nil, err
	}
	all := map[string][]Problem{}
	for group := range groups {
		for _, file := range t.files[group] {
			all[file] = nil
		}
	}
	for file := range all {
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return nil, err
		}
		src := string(text)
		for _, l := range c.lists(file, src) {
			for _, words := range c.together(src, l) {
				found := groups[texts(words)]
				if start := words[0].Pos; found == nil || mergeRe.MatchString(src[max(0, start-200):start]) {
					continue
				}
				for _, lost := range found {
					w := words[lost.place]
					before := src[:w.Pos]
					line := before[strings.LastIndexByte(before, '\n')+1:]
					all[file] = append(all[file], Problem{
						File: display(file), Line: strings.Count(before, "\n") + 1, Column: utf8.RuneCountInString(line) + 1,
						Class: w.Text, Message: strconv.Quote(w.Text) + " has no effect " + lost.reason(),
					})
				}
			}
		}
	}
	return all, nil
}

// losses returns the groups with classes that have no effect.
func (t *contrary) losses(c *checker) (map[string][]lost, error) {
	if len(t.names) == 0 {
		return nil, nil
	}
	var names []string
	for name := range t.names {
		names = append(names, name)
	}
	slices.Sort(names)
	css, err := c.build(names)
	if err != nil {
		return nil, err
	}
	order := map[string]int{} // in the stylesheet
	for i, class := range classfind.Styled("", css).Classes {
		if order[class] == 0 {
			order[class] = i + 1
		}
	}
	merger := go4windmerge.New(css)
	var v *values
	all := map[string][]lost{}
	for group := range t.files {
		words := strings.Fields(group)
		place := map[string]int{} // the last one, for a class that is there twice
		for i, word := range words {
			place[word] = i
		}
		slices.SortFunc(words, func(a, b string) int { return order[a] - order[b] })
		var found []lost
		for _, r := range merger.Explain(slices.Compact(words)...) {
			if v == nil {
				if v, err = c.values(css, names); err != nil {
					return nil, err
				}
			}
			isLater := !slices.ContainsFunc(r.By, func(class string) bool { return place[class] > place[r.Class] })
			// In [&.hidden]:hidden the class has a use of its own
			isNamed := slices.ContainsFunc(words, func(class string) bool { return strings.Contains(class, "."+r.Class+"]") })
			if (isLater || v.sets(r.Class, "display", "none")) && !isNamed && v.isLoss(r.Class, r.By) {
				slices.SortFunc(r.By, func(a, b string) int { return place[a] - place[b] })
				found = append(found, lost{place[r.Class], r.By})
			}
		}
		if len(found) == 1 || len(found) == 2 { // more are what a script can choose from
			all[group] = found
		}
	}
	return all, nil
}

// values returns what the classes set.
func (c *checker) values(css string, names []string) (*values, error) {
	v := &values{page: map[string]string{}, classes: map[string]*classRule{}}
	for _, name := range names {
		v.classes[name] = &classRule{isPlain: true}
	}
	sheet, err := tailwind4.Compile("@theme{}"+css, tailwind4.Options{}) // without a theme it has no tree
	if err != nil {
		return nil, err
	}
	if _, err := sheet.Build(nil); err != nil {
		return nil, err
	}
	depth := 0
	if c.missing.version == 3 {
		depth = 1 // it has no layers
	}
	v.read(sheet.Tree().Nodes, depth, true)
	for _, class := range v.classes {
		class.findVariables()
	}
	return v, nil
}

func (v *values) sets(class, property, value string) bool {
	return slices.ContainsFunc(v.classes[class].sets, func(d *tailwind4.TreeNode) bool { return d.Prop == property && d.Value == value })
}

// isLoss reports whether nothing is left of what a class sets when others win against it,
// and whether that makes a difference.
func (v *values) isLoss(class string, by []string) bool {
	c := v.classes[class]
	differs, isKnown := false, false
	for _, a := range c.sets {
		if strings.HasPrefix(a.Prop, "--") {
			continue
		}
		isKnown = true
		isSet := false
		for _, name := range by {
			if slices.ContainsFunc(v.classes[name].sets, hides) {
				return false // until a script shows the element
			}
			for _, b := range v.classes[name].sets {
				if a.Prop != b.Prop && !strings.HasPrefix(a.Prop, b.Prop+"-") && !strings.HasPrefix(b.Prop, a.Prop+"-") {
					continue
				}
				if isLike(a.Value, b.Value) {
					return false
				}
				isSet = true
				differs = differs || !v.isSame(&classRule{sets: []*tailwind4.TreeNode{a}, variables: c.variables}, b)
			}
		}
		if !isSet {
			return false // such as the line height of text-sm next to text-[13px]
		}
	}
	return differs || !isKnown // as with space-x-4, which is for the elements in it
}

// isLike reports whether an element with the second value of position or display is all
// that the first one makes of it. One that is sticky is a frame for others too, and one
// with flex takes the whole width too.
func isLike(a, b string) bool {
	switch a {
	case "relative":
		return b == "absolute" || b == "fixed" || b == "sticky"
	case "block":
		return b == "flex" || b == "grid" || b == "table" || b == "flow-root"
	}
	return false
}
