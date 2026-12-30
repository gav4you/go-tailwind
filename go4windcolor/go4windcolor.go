// Package go4windcolor makes the shades of a color while an app runs, such as
// the color that a customer has chosen for their pages.
//
// The classes of Tailwind 4 take their colors from variables: bg-brand-600 has
// var(--color-brand-600). So one stylesheet is enough for all customers, and a
// page says which color it has. In html/template that is
//
//	<html style="{{.Shades}}">
//
// with
//
//	shades, err := go4windcolor.Shades("brand", customer.Color)
//
// The stylesheet has to know the names. This command writes them into a file
// for it, with a color for pages that have none of their own:
//
//	go4wind theme -shades brand=#3f3cbb -o brand.css
//
// A shade is as light in one color as in all others. So a text that can be read
// with one of them can be read with each that a customer chooses. For which ones
// go together, see
// https://github.com/gav4you/go4wind/blob/main/docs/themes.md#shades-of-a-color
package go4windcolor

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"

	"github.com/gav4you/go4wind/internal/shades"
)

// Shades returns a color with its shades, from 50 to 950, as variables for the
// style of an element.
//
// The name is the one that the color has in the classes, such as brand. The color
// is like #3f3cbb, which is what a field with type="color" sends. With anything
// else there is an error, so it can come from a form as it is.
func Shades(name, color string) (template.CSS, error) {
	if !nameRe.MatchString(name) {
		return "", fmt.Errorf("go4windcolor: %q can't be the name of a color", name)
	}
	all, err := shades.Of(color)
	if err != nil {
		return "", fmt.Errorf("go4windcolor: %w", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--color-%s:%s", name, strings.ToLower(color))
	for i, shade := range all {
		fmt.Fprintf(&b, ";--color-%s-%d:%s", name, shades.Steps[i], shade)
	}
	return template.CSS(b.String()), nil
}

var nameRe = regexp.MustCompile(shades.Name)
