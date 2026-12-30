package go4wind

import (
	"bytes"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/workers"
)

// usage knows in how many files of a project each class is. A color can have several names, and the
// one that the pages have most is the one that a new page should have.
type usage struct {
	system *intellisense.System // whose names it has counted
	state  uint64               // of the files, see askedProject
	files  map[string]usedNames
	counts map[string]int
}

// usedNames are the classes in a file as it was once.
type usedNames struct {
	of        entry
	isSettled bool // it can't change without another time or size
	names     []string
}

// update reads the files that have changed.
func (u *usage) update(system *intellisense.System, files []string) {
	known, now := u.files, clock()
	if u.system != system {
		u.system, known = system, nil
	}
	found := make([]usedNames, len(files))
	system.HasName("") // which gets the names ready for several goroutines
	workers.Each(len(files), func(i int) {
		of := stat(files[i])
		if old, ok := known[files[i]]; ok && old.of == of && old.isSettled {
			found[i] = old
			return
		}
		found[i].of, found[i].isSettled = of, settled(of.mod, now)
		if of.size > maxSource {
			return
		}
		if text, err := jsmodule.FromDisk(files[i]); err == nil && !filekind.Skip(files[i], text) {
			found[i].names = namesUsed(text, system)
		}
	})
	u.files, u.counts = make(map[string]usedNames, len(files)), map[string]int{}
	for i, file := range files {
		u.files[file] = found[i]
		for _, name := range found[i].names {
			u.counts[name]++
		}
	}
}

// namesUsed returns the names of classes in a text, each once and without variants. They need not
// be in a class attribute, because a project can have them anywhere.
func namesUsed(text []byte, system *intellisense.System) (names []string) {
	seen := map[string]bool{}
	for len(text) > 0 {
		end := bytes.IndexAny(text, " \t\r\n\"'`<>={}();,")
		if end < 0 {
			end = len(text)
		}
		word := text[:end]
		text = text[min(end+1, len(text)):]
		if len(word) == 0 || len(word) > 200 {
			continue
		}
		if i := bytes.LastIndex(word, []byte(system.Separator)); i >= 0 && system.Separator != "" {
			word = word[i+len(system.Separator):]
		}
		word = bytes.Trim(word, "!")
		if seen[string(word)] {
			continue
		}
		name := string(word)
		seen[name] = true
		if !system.HasName(name) {
			name, _, _ = strings.Cut(name, "/") // bg-brand/50
			if seen[name] || !system.HasName(name) {
				continue
			}
			seen[name] = true
		}
		names = append(names, name)
	}
	return names
}
