package svgo

import (
	_ "embed"
	"encoding/json"
	"slices"
	"sync"
)

//go:embed data.json
var dataJSON []byte

// data is what svgo knows about the elements and attributes of SVG
// (reference/export-cssnano.cjs).
var data = sync.OnceValue(func() *tables {
	t := new(tables)
	if err := json.Unmarshal(dataJSON, t); err != nil {
		panic("svgo: data.json: " + err.Error())
	}
	return t
})

type tables struct {
	Elems                                map[string]*elementRules
	ElemsGroups, AttrsGroups             map[string]names
	AttrsGroupsDefaults                  map[string]map[string]string
	ColorsNames, ColorsShortNames        map[string]string
	ColorsProps, EditorNamespaces        names
	InheritableAttrs                     names
	PresentationNonInheritableGroupAttrs names
	PathElems, ReferencesProps           names
	TextElems                            names
	Entities                             map[string]string

	// For the attribute style: the names of colours and what is shorter, hex
	// digits with a name that is, and the properties that take a colour or a
	// length.
	StyleNames, StyleHexNames map[string]string
	StyleColors, StyleLengths names
}

// names is a set.
type names map[string]bool

func (n *names) UnmarshalJSON(b []byte) error {
	var list []string
	err := json.Unmarshal(b, &list)
	*n = make(names, len(list))
	for _, name := range list {
		(*n)[name] = true
	}
	return err
}

// elementRules is what an element can have: attributes, and elements in it.
type elementRules struct {
	AttrsGroups, ContentGroups []string
	Attrs, Content             names
	Defaults                   map[string]string
}

func (r *elementRules) allowsAttr(name string) bool {
	return r.Attrs[name] || slices.ContainsFunc(r.AttrsGroups, func(g string) bool { return data().AttrsGroups[g][name] })
}

// hasContent says whether the elements that can be in this one are known.
func (r *elementRules) hasContent() bool {
	return len(r.Content) > 0 || slices.ContainsFunc(r.ContentGroups, func(g string) bool { return len(data().ElemsGroups[g]) > 0 })
}

func (r *elementRules) allowsElement(name string) bool {
	return r.Content[name] || slices.ContainsFunc(r.ContentGroups, func(g string) bool { return data().ElemsGroups[g][name] })
}

// defaultValue is the value that an attribute has when it isn't there.
func (r *elementRules) defaultValue(name string) (string, bool) {
	for _, g := range r.AttrsGroups {
		if v, ok := data().AttrsGroupsDefaults[g][name]; ok {
			return v, true
		}
	}
	v, ok := r.Defaults[name]
	return v, ok
}

// inherits says whether an element takes the value of a property from the one
// that it is in, when it has none itself.
func inherits(property string) bool {
	return data().InheritableAttrs[property] && !data().PresentationNonInheritableGroupAttrs[property]
}
