package go4windhttp_test

import (
	"html/template"
	"os"

	"github.com/gav4you/go4wind/go4windhttp"
)

// In an app, this is its whole stylesheet.
var styles = go4windhttp.New("/styles/", `
	.px-4 { padding-inline: 1rem }
	.px-6 { padding-inline: 1.5rem }
	.px-8 { padding-inline: 2rem }
`)

type Size int

const (
	Medium Size = iota // the first one is for a button that doesn't say
	Small
	Large
)

var sizes = map[Size]string{
	Small:  "px-3 py-1 text-sm",
	Medium: "px-4 py-2 text-base",
	Large:  "px-6 py-3 text-lg",
}

type Color int

const (
	Blue Color = iota
	Red
)

var colors = map[Color]string{
	Blue: "bg-blue-600 text-white hover:bg-blue-700",
	Red:  "bg-red-600 text-white hover:bg-red-700",
}

type Look struct {
	Size  Size
	Color Color
	Class string // more classes, for this button only
}

func (look Look) Classes() string {
	return styles.Merge("rounded-md font-medium", sizes[look.Size], colors[look.Color], look.Class)
}

// A button in three sizes and two colors. A page says only what it needs, and
// the classes that it adds itself count.
func ExampleStyles_Merge_sizes() {
	button := template.Must(template.New("button").Parse(`<button class="{{.Classes}}">Send</button>` + "\n"))
	button.Execute(os.Stdout, Look{})
	button.Execute(os.Stdout, Look{Size: Large, Color: Red, Class: "px-8"})
	// Output:
	// <button class="rounded-md font-medium px-4 py-2 text-base bg-blue-600 text-white hover:bg-blue-700">Send</button>
	// <button class="rounded-md font-medium py-3 text-lg bg-red-600 text-white hover:bg-red-700 px-8">Send</button>
}
