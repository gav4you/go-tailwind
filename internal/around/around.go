// Package around has what lets other programs change a stylesheet before and after Tailwind 3,
// as the plugins of a PostCSS config do.
package around

// Plugins are the two halves of such a config. Each says which other files its stylesheet
// depends on.
type Plugins[Node comparable] struct {
	// Before gets the input CSS with the path of its file, or "" without one. It also has to
	// inline the @imports. If it is nil, that is done as usual.
	Before func(css, from string, uses func(file string)) (Sheet[Node], error)
	After  func(sheet Sheet[Node], from string, uses func(file string)) (Sheet[Node], error)
	// Prefixes and Minifies say that After has the project's own autoprefixer and cssnano.
	Prefixes, Minifies bool
}

// Sheet is a stylesheet with the places that its nodes come from.
type Sheet[Node comparable] struct {
	Root    Node
	Sources map[Node]Source
}

// Source is a place in a file.
type Source struct {
	File, CSS string
	Offset    int
}
