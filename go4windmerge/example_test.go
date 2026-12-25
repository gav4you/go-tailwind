package go4windmerge_test

import (
	"fmt"

	"github.com/gav4you/go4wind/go4windmerge"
)

// A button has classes of its own, and a page gives it more. Those of the page
// count.
func Example() {
	// In an app, this is the stylesheet that it serves.
	m := go4windmerge.New(`
		.bg-brand { background-color: #663399 }
		.p-3 { padding: 0.75rem }
		.px-4 { padding-left: 1rem; padding-right: 1rem }
		.py-2 { padding-top: 0.5rem; padding-bottom: 0.5rem }
		.hover\:underline:hover { text-decoration-line: underline }
	`)
	button := func(more string) string { return m.Merge("px-4 py-2 bg-brand", more) }

	fmt.Println(button("p-3"))
	fmt.Println(button("hover:underline js-send"))
	// Output:
	// bg-brand p-3
	// px-4 py-2 bg-brand hover:underline js-send
}

// Explain says why a class is not in a page.
func ExampleMerger_Explain() {
	m := go4windmerge.New(`
		.bg-brand { background-color: #663399 }
		.p-3 { padding: 0.75rem }
		.px-4 { padding-left: 1rem; padding-right: 1rem }
	`)
	for _, r := range m.Explain("px-4 bg-brand", "p-3") {
		fmt.Printf("%s: replaced by %v\n", r.Class, r.By)
	}
	// Output: px-4: replaced by [p-3]
}
