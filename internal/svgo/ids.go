package svgo

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsuri"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

const lineRE = `[^\n\r\x{2028}\x{2029}]+?`

var (
	urlReference   = lazyregexp.New(`\burl\((?:"#(` + lineRE + `)"|'#(` + lineRE + `)'|#(` + lineRE + `))\)`)
	hrefReference  = lazyregexp.New(`^#(` + lineRE + `)$`)
	beginReference = lazyregexp.New(`([0-9A-Za-z_]+)\.[a-zA-Z]`)
)

// references gives the ids that an attribute refers to.
func (m *image) references(a attr) []string {
	var ids []string
	if data().ReferencesProps[a.name] && strings.Contains(a.value, "url(") {
		for _, match := range urlReference.FindAllStringSubmatch(a.value, -1) {
			ids = append(ids, match[1]+match[2]+match[3])
		}
	}
	var match []string
	switch {
	case isHref(a.name):
		match = hrefReference.FindStringSubmatch(a.value)
	case a.name == "begin":
		match = beginReference.FindStringSubmatch(a.value)
	}
	if match != nil {
		ids = append(ids, match[1])
	}
	for i, id := range ids {
		decoded, ok := jsuri.Decode(id)
		if !ok {
			m.err = fmt.Errorf("invalid reference to %q", id)
		}
		ids[i] = decoded
	}
	return ids
}

func isHref(name string) bool { return name == "href" || strings.HasSuffix(name, ":href") }

// hasScripts says whether n runs scripts, which could do anything with the ids.
// It protects nobody from a script. A data: link doesn't count, as in SVGO,
// because it opens another document, whose scripts don't reach the ids.
func (n *node) hasScripts() bool {
	if n.name == "script" && len(n.children) > 0 {
		return true
	}
	return slices.ContainsFunc(n.attrs, func(a attr) bool {
		if n.name == "a" && isHref(a.name) {
			if scheme, _, ok := strings.Cut(trim(a.value), ":"); ok && scheme == "javascript" {
				return true
			}
		}
		for _, group := range []string{"animationEvent", "documentEvent", "documentElementEvent", "globalEvent", "graphicalEvent"} {
			if data().AttrsGroups[group][a.name] {
				return true
			}
		}
		return false
	})
}

// cleanupIDs removes the ids that nothing refers to, and gives the others short
// names.
func (m *image) cleanupIDs() {
	type reference struct {
		from *node
		attr string
	}
	withID := map[string]*node{}
	references := map[string][]reference{}
	var ids []string // of the references
	deoptimized := false
	m.walk(func(n *node) bool {
		if n.name == "style" && len(n.children) > 0 || n.hasScripts() {
			deoptimized = true
			return true
		}
		if n.name == "svg" && !slices.ContainsFunc(n.children, func(c *node) bool { return c.kind != element || c.name != "defs" }) {
			return false // with <defs> only, it is there for other images
		}
		for _, a := range slices.Clone(n.attrs) {
			if a.name == "id" {
				if withID[a.value] == nil {
					withID[a.value] = n
				} else {
					n.del("id")
				}
				continue
			}
			for _, id := range m.references(a) {
				if references[id] == nil {
					ids = append(ids, id)
				}
				references[id] = append(references[id], reference{n, a.name})
			}
		}
		return true
	})
	if deoptimized {
		return
	}
	count := 0
	for _, id := range ids {
		n := withID[id]
		if n == nil {
			continue
		}
		var short string
		for {
			short = shortID(count)
			count++
			if references[short] == nil || withID[short] != nil {
				break
			}
		}
		n.set("id", short)
		for _, r := range references[id] {
			value := r.from.attr(r.attr)
			if strings.Contains(value, "#") {
				value = strings.Replace(value, "#"+jsuri.Encode(id), "#"+short, 1)
			} else {
				value = strings.Replace(value, id+".", short+".", 1)
			}
			r.from.set(r.attr, value)
		}
		delete(withID, id)
	}
	for _, n := range withID {
		n.del("id")
	}
}

// shortID gives a, b, … Z, aa, ab and so on.
func shortID(i int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	s := chars[i%len(chars)]
	if i < len(chars) {
		return string(s)
	}
	return shortID(i/len(chars)-1) + string(s)
}
