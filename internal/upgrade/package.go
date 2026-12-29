package upgrade

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Package says what changes in a package.json.
type Package struct {
	// Tailwind is the version of Tailwind 4 for it and its own packages.
	Tailwind string
	// Versions are those that other packages need at least.
	Versions map[string]string
	// Added and Removed are packages. A package is added where Tailwind is.
	Added, Removed []string
}

// tailwindPackages have the version of Tailwind.
var tailwindPackages = []string{tailwindPlugin, newPlugin, "@tailwindcss/cli", "@tailwindcss/vite", "@tailwindcss/node", "@tailwindcss/oxide"}

var versionRange = lazyregexp.New(`^([\^~]?|>=)\s*v?(\d+)(?:\.(\d+|x))?(?:\.(?:\d+|x))?(?:-[\w.]+)?$`)

// Upgrade changes the text of a package.json, and leaves the way that it is written. ok is false
// when Tailwind isn't in it, or it can't be read.
func (p Package) Upgrade(src string) (text string, ok bool) {
	const lead = "export default "
	f, layout, err := jsread.ParseLayout("package.js", lead+src)
	if err != nil || len(f.Body) != 1 {
		return src, false
	}
	export, _ := f.Body[0].(*jsread.ExportDefault)
	if export == nil {
		return src, false
	}
	root, _ := export.X.(*jsread.Object)
	if root == nil {
		return src, false
	}
	text = lead + src
	known := map[string]bool{}
	for _, section := range root.Props {
		if list, isObject := section.Value.(*jsread.Object); isObject && isDependencies(section.Name) {
			for _, d := range list.Props {
				known[d.Name] = true
			}
		}
	}
	var edits []textEdit
	for _, section := range root.Props {
		list, isObject := section.Value.(*jsread.Object)
		if !isObject || !isDependencies(section.Name) {
			continue
		}
		at := slices.IndexFunc(list.Props, func(d jsread.Prop) bool { return d.Name == tailwindPlugin })
		ok = ok || at >= 0
		for _, d := range list.Props {
			r := layout.Exprs[d.Value]
			if slices.Contains(p.Removed, d.Name) {
				edits = append(edits, textEdit{start: r.Prop, end: r.End, isCut: true})
				continue
			}
			target := p.Versions[d.Name]
			if slices.Contains(tailwindPackages, d.Name) {
				target = p.Tailwind
			}
			old, _ := literal(d.Value)
			if version, isText := old.(string); isText && target != "" {
				if now := newer(version, target); now != version {
					edits = append(edits, textEdit{start: r.Start + 1, end: r.End - 1, text: now})
				}
			}
		}
		if at < 0 {
			continue
		}
		old, _ := literal(list.Props[at].Value)
		version, _ := old.(string)
		var added []string
		for _, name := range p.Added {
			if !slices.Contains(added, name) && !known[name] {
				added = append(added, name)
			}
		}
		slices.Sort(added)
		texts := map[int]string{} // by where they go
		for _, name := range added {
			// By the alphabet, as npm has them
			next := slices.IndexFunc(list.Props, func(d jsread.Prop) bool { return d.Name > name })
			if next < 0 || !slices.IsSortedFunc(list.Props, func(a, b jsread.Prop) int { return strings.Compare(a.Name, b.Name) }) {
				next = at
			}
			start := layout.Exprs[list.Props[next].Value].Prop
			from := strings.LastIndexAny(text[:start], "{,") + 1
			space := cmp.Or(text[from:start], " ")
			texts[start] += strconv.Quote(name) + ": " + strconv.Quote(newer(version, p.Tailwind)) + "," + space
		}
		for start, added := range texts {
			edits = append(edits, textEdit{start: start, end: start, text: added})
		}
	}
	if !ok {
		return src, false
	}
	e := postCSSEditor{src: text, edits: edits}
	return strings.TrimPrefix(e.apply(), lead), true
}

func isDependencies(section string) bool {
	return strings.HasSuffix(strings.ToLower(section), "dependencies")
}

// newer returns a range of versions that begins with target, unless it does so already.
func newer(version, target string) string {
	m := versionRange.FindStringSubmatch(strings.TrimSpace(version))
	if m == nil {
		return version // latest, or a place
	}
	want := regexp.MustCompile(`^(\d+)\.(\d+)`).FindStringSubmatch(target)
	major, _ := strconv.Atoi(m[2])
	minor, err := strconv.Atoi(m[3])
	wantMajor, _ := strconv.Atoi(want[1])
	wantMinor, _ := strconv.Atoi(want[2])
	if major > wantMajor || major == wantMajor && (wantMajor > 0 || err != nil || minor >= wantMinor) {
		return version
	}
	return m[1] + target
}
