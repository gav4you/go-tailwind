package tailwind

// Config values that JSON has no form for: text given as content, safelist
// patterns (regular expressions) and colours written as functions.

// RawContent is a content entry given as text instead of a file:
// { raw: '<div class="p-4">', extension: 'html' }.
type RawContent struct {
	Raw       string
	Extension string // picks the transformer; "" is "html"
}

// SafelistPattern is a safelist entry with a regular expression:
// { pattern: /bg-(red|green)-\d+/, variants: ['hover'] }.
type SafelistPattern struct {
	Pattern  string // the JavaScript source between the slashes
	Flags    string // the letters after them
	Variants []string
}

// ColorFunc is a colour written as a function, a leaf of Config.Theme:
//
//	brand: ({ opacityValue }) => `rgb(var(--brand) / ${opacityValue})`
//
// It returns the colour, or nil for JavaScript's undefined. An error stops
// the build.
type ColorFunc func(ColorOptions) (any, error)

// ColorOptions is the object Tailwind calls a colour function with.
type ColorOptions struct {
	// OpacityValue is a string such as "0.5" or "var(--tw-bg-opacity, 1)",
	// a number (float64: Tailwind passes 0 for the end of a gradient) or
	// nil for undefined.
	OpacityValue any
	// OpacityVariable is the custom property an opacity utility sets, such
	// as "--tw-bg-opacity"; "" is undefined.
	OpacityVariable string
}

// call is the JavaScript call f(o).
func (f ColorFunc) call(o ColorOptions) any {
	v, err := f(o)
	if err != nil {
		fail("%s", err)
	}
	return v
}
