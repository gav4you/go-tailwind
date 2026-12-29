package go4windjs

// Plugins from npm that stay. The calls of some can't be written down in full, or fill thousands
// of lines. If go4wind can read the code of such a plugin, the config keeps it, and a note says
// which packages the new config needs in node_modules.

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
)

const (
	// mostLines is how long what a plugin adds can be in the config.
	mostLines = 5000
	// A plugin with more classes than quickNames, or a table for more values than quickValues, is
	// only written when it can't stay, because that takes long.
	quickNames  = 100_000
	quickValues = 1000
)

// folders are packages in node_modules, by their path.
type folders map[string]bool

// has reports whether a file is in one of them, also through a link.
func (f folders) has(file string) (dir string, ok bool) {
	dir = packageDir(file)
	return dir, f[dir] || len(f) > 0 && f[jsmodule.RealPath(dir)]
}

// inFull reports whether x, which was written for a site, is all that the site is. If it isn't, why
// says what is lacking.
func (g *migration) inFull(x any, written bool) (why string, ok bool) {
	if !written {
		if g.tooMuch != "" {
			return g.failure.Error(), false
		}
		return "what this does can't be written out", false
	}
	each(x, func(x any) {
		if n, ok := x.(noted); ok && !n.minor && why == "" {
			why = n.note
		}
	})
	if lines := 1 + strings.Count(g.style.text(x, "", 0), "\n"); why == "" && lines > mostLines {
		why = fmt.Sprintf("what this adds has %d lines", lines)
	}
	return why, why == ""
}

// usedBy returns the packages from npm that a file uses, with those that they use themselves. Of
// the file's own, it only takes those with a name in the text only, unless that is "".
func (g *migration) usedBy(file, only string) folders {
	packages, seen := folders{}, map[string]bool{}
	var add func(m *module, only string)
	add = func(m *module, only string) {
		for name, file := range m.uses {
			if only != "" && !strings.Contains(only, name) || seen[file] {
				continue
			}
			seen[file] = true
			if dir := packageDir(file); dir != "" {
				packages[dir] = true
			}
			for _, modules := range []map[string]*module{g.e.modules, g.e.natives} {
				if m := modules[file]; m != nil {
					add(m, "")
				}
			}
		}
	}
	for _, m := range g.e.files {
		if m.file == file { // more than one, if Node could not load it and jiti did
			add(m, only)
		}
	}
	return packages
}

// ownPackages are packages that go4wind has itself, for projects without them. Of the first one it
// has only a part. lodash* is lodash and its packages with one function.
var ownPackages = []string{"css-selector-tokenizer", "lodash*", "postcss", "postcss-js", "postcss-selector-parser"}

// tryWith returns what f does when the new config can use these packages too. If that is true, it
// can use those of them from now on that were read for it, which are needed.
func (g *migration) tryWith(packages folders, f func() bool) (needed folders, ok bool) {
	before, tried := g.packages, -1
	for _, own := range [][]string{ownPackages, ownPackages[1:], nil} {
		few := maps.Clone(packages)
		maps.DeleteFunc(few, func(dir string, _ bool) bool {
			name := folderName(dir)
			if name == "lodash" || strings.HasPrefix(name, "lodash.") {
				name = "lodash*"
			}
			return slices.Contains(own, name)
		})
		if len(few) == tried {
			continue
		}
		tried = len(few)
		maps.Copy(few, before)
		g.packages, g.needed = few, folders{}
		ok = f()
		needed, g.packages, g.needed = g.needed, before, nil
		maps.DeleteFunc(needed, func(dir string, _ bool) bool { return !packages[dir] }) // what the statements before use
		if ok {
			g.packages = maps.Clone(needed)
			maps.Copy(g.packages, before)
			return needed, true
		}
	}
	return nil, false
}

// otherVersion says that v is a plugin which go4wind has itself, but in another version than the
// project. It is not for a plugin that is the same in both.
func (g *migration) otherVersion(v goja.Value, p place) string {
	o, ok := v.(*goja.Object)
	if !ok || p != inPlugin {
		return ""
	}
	if f, ok := g.e.made[o]; ok {
		o = f
	}
	name, about, _ := g.packageOf(o)
	port := tailwind.FindPort(name)
	if port == nil || about == "" {
		return ""
	}
	version, _, _ := strings.Cut(about, " (")
	return fmt.Sprintf("%s gives other CSS than version %s, which go4wind has itself", version, port.Version)
}

// stays tries a site with the packages from npm that it uses, and with these edits of its parts.
// If go4wind can read that, and it is the same as in the engine, the site stays as it is, and so
// do the statements that it needs. why says what would be lacking.
func (g *migration) stays(s *site, p place, parts []edit, why string) bool {
	text := "(" + s.alone(g.src[s.Start:s.End]) + ")"
	names := g.namesIn(text)
	var needs []*statement
	for again := true; again; {
		again = false
		for i, st := range g.stmts {
			used := slices.ContainsFunc(st.names, func(name string) bool { return names[name] > 0 })
			if !used || i >= g.at && st.kind != hoisted || slices.Contains(needs, st) {
				continue
			}
			own := g.src[st.Start:st.End]
			for name, n := range g.namesIn(own) {
				names[name] += n
			}
			text += "\n" + own
			needs, again = append(needs, st), true
		}
	}
	packages := g.usedBy(g.file, text)
	if len(packages) == 0 {
		return false
	}

	edits, removed := g.edits, []*statement{}
	g.edits = append(slices.Clone(edits), parts...)
	for _, st := range needs {
		if st.removed {
			removed = append(removed, st)
			st.removed = false
		}
		for i, e := range g.edits { // others keep their places in the list, see fix
			if start, end := e.start, e.end; (e.text == code("") || e.text == code("undefined")) && start < st.End && end > st.Start {
				g.edits[i] = edit{st.Start, st.Start, code("")}
			}
		}
	}
	needed, same := g.tryWith(packages, func() bool { return g.reads(s.alone(g.text(s.Start, s.End)), s.value, p) })
	if !same {
		for _, st := range removed {
			st.removed = true
		}
		g.edits = edits
		return false
	}
	g.edits = append(g.edits, edit{s.Start, s.Start, noted{
		note: fmt.Sprintf("%s, so it stays, and needs %s in node_modules", why, needed), of: code(""),
	}})
	return true
}

// String is a list of the packages by their names.
func (f folders) String() string {
	var names []string
	for dir := range f {
		names = append(names, folderName(dir))
	}
	slices.Sort(names)
	names = slices.Compact(names)
	if n := len(names); n > 1 {
		return "the packages " + strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return "the package " + strings.Join(names, "")
}

// folderName is the name of the package in a folder of node_modules.
func folderName(dir string) string {
	name := filepath.Base(dir)
	if scope := filepath.Base(filepath.Dir(dir)); strings.HasPrefix(scope, "@") {
		name = scope + "/" + name
	}
	return name
}
