package go4wind

import (
	"maps"
	"slices"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/workers"
)

// This file finds wrong classes that are in no class attribute themselves, because a name stands
// for them there:
//
//	func sizeOf(big bool) string {
//		if big {
//			return "text-lgg"
//		}
//		return "text-sm"
//	}
//
//	<p class={ "font-bold", sizeOf(true) }>
//
// By itself, a single word in a string can be anything. So the check follows the names in all
// class attributes to the strings that they stand for, once it has seen all files.

// followed is what the check needs for that of each file that it has looked at.
type followed struct {
	project classfind.Project
	docs    map[string]*doc
	values  map[string][]classfind.Value
	places  map[string][]int // where a file has problems already
}

func (t *followed) look(d *doc, values []classfind.Value, problems []atPlace) {
	t.project.Add(d.file, d.src)
	t.docs[d.file], t.values[d.file] = d, values
	for _, p := range problems {
		t.places[d.file] = append(t.places[d.file], p.pos)
	}
}

// lookAround adds the rest of the project when only some files are checked, because a name in
// another file can lead to them.
func (t *followed) lookAround(files []string) {
	checked := slices.Sorted(maps.Keys(t.docs))
	type other struct {
		name, src string
		values    []classfind.Value
	}
	others := make([]other, len(files))
	workers.Each(len(files), func(i int) {
		if !slices.ContainsFunc(checked, func(to string) bool { return classfind.CanLead(files[i], to) }) {
			return
		}
		name := realSlashPath(files[i])
		if _, isChecked := t.docs[name]; isChecked {
			return
		}
		if text, err := jsmodule.FromDisk(files[i]); err == nil && !filekind.Skip(files[i], text) {
			others[i] = other{name: name, src: string(text)}
		}
	})
	byName := map[string]*other{}
	for i := range others {
		if o := &others[i]; o.name != "" {
			t.project.Add(o.name, o.src)
			byName[o.name] = o
		}
	}
	near := slices.DeleteFunc(t.project.LeadingTo(checked), func(name string) bool { return byName[name] == nil })
	workers.Each(len(near), func(i int) {
		o := byName[near[i]]
		classfind.FindAlso(o.name, o.src, classfind.Also{Values: &o.values})
	})
	for _, name := range near {
		t.values[name] = byName[name].values
	}
}

// problems returns those that aren't known yet, by file, and how many classes there are more.
func (t *followed) problems(c *checker) (all map[string][]atPlace, classes int) {
	all = map[string][]atPlace{}
	for name, found := range t.project.Follow(t.values) {
		d := t.docs[name]
		if d == nil {
			continue // it isn't one of those to check
		}
		lists := c.lists(name, d.src, nil)
		sure := map[int]bool{} // where the words in them start, and whether they are classes for certain
		for _, l := range lists {
			for _, w := range l.Words {
				sure[w.Pos] = sure[w.Pos] || l.Kind == classfind.Attr || l.Kind == classfind.Code
			}
		}
		var fresh []list
		for _, l := range c.classesIn(found) {
			if !slices.ContainsFunc(l.Words, func(w classfind.Word) bool { _, isKnown := sure[w.Pos]; return isKnown }) {
				lists = append(lists, l)
				classes += len(l.Words)
			}
			if !slices.ContainsFunc(l.Words, func(w classfind.Word) bool { return sure[w.Pos] }) {
				fresh = append(fresh, l)
			}
		}
		mostExist, _ := mostExist(lists)
		var more []atPlace
		for _, l := range fresh {
			more = append(more, c.judge(d, l, mostExist)...)
		}
		more = slices.DeleteFunc(byPos(more), func(p atPlace) bool { return slices.Contains(t.places[name], p.pos) })
		if len(more) > 0 {
			all[name] = more
		}
	}
	return all, classes
}
