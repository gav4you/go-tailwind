// Package around has what lets other programs change a stylesheet before and after Tailwind 3,
// as the plugins of a PostCSS config do.
package around

// Plugins are those of such a config. Their functions say which other files the stylesheet
// depends on.
type Plugins[Node comparable] struct {
	// All runs all plugins on the input CSS, and Tailwind where it stands between them. from is
	// the path of its file, or "" without one. The plugins also have to inline the @imports.
	All func(css, from string, uses func(file string), tailwind func(Sheet[Node]) (Sheet[Node], error)) (Sheet[Node], error)
	// After runs plugins that all come after Tailwind. It is for when there is no All.
	After func(sheet Sheet[Node], from string, uses func(file string)) (Sheet[Node], error)
	// Prefixes and Minifies say that the project's own autoprefixer and cssnano are among them.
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
