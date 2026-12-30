package go4windmerge

import "strings"

// property is what one CSS property sets: some or all sides of a group, such as
// two sides of the padding for padding-inline.
type property struct {
	group string
	sides sides
}

// sides are the parts of a group. A side can have two names, by its place and by
// the direction of the text, and which of these belong together depends on the
// page.
type sides uint8

const (
	top sides = 1 << iota
	right
	bottom
	left
	blockStart
	inlineEnd
	blockEnd
	inlineStart

	physical = top | right | bottom | left
)

// with returns the sides that a class replaces that sets these. Both inline
// sides are the left and the right one, whatever the direction of the text.
func (s sides) with() sides {
	for _, p := range [...][2]sides{{left | right, inlineStart | inlineEnd}, {top | bottom, blockStart | blockEnd}} {
		if s&p[0] == p[0] {
			s |= p[1]
		} else if s&p[1] == p[1] {
			s |= p[0]
		}
	}
	return s
}

// properties has those that set only a part of something, or several things.
// Each of the others is a group of its own.
var properties = func() map[string][]property {
	all := map[string][]property{}
	one := func(name, group string, s sides) { all[name] = []property{{group, s}} }

	for _, box := range []struct{ group, before, after string }{
		{"padding", "padding-", ""}, {"margin", "margin-", ""}, {"inset", "inset-", ""},
		{"scroll-padding", "scroll-padding-", ""}, {"scroll-margin", "scroll-margin-", ""},
		{"border-width", "border-", "-width"}, {"border-style", "border-", "-style"}, {"border-color", "border-", "-color"},
	} {
		one(box.group, box.group, physical)
		for name, s := range map[string]sides{
			"top": top, "right": right, "bottom": bottom, "left": left,
			"block": blockStart | blockEnd, "block-start": blockStart, "block-end": blockEnd,
			"inline": inlineStart | inlineEnd, "inline-start": inlineStart, "inline-end": inlineEnd,
		} {
			one(box.before+name+box.after, box.group, s)
			if box.after != "" { // such as border-top, which sets all three
				all["border-"+name] = append(all["border-"+name], property{box.group, s})
			}
		}
	}
	for name, s := range map[string]sides{"top": top, "right": right, "bottom": bottom, "left": left} {
		one(name, "inset", s)
	}

	// The corners, so that both upper ones go together as left and right do.
	for _, corners := range []struct{ group, before, after string }{{"border-radius", "border-", "-radius"}, {"corner-shape", "corner-", "-shape"}} {
		one(corners.group, corners.group, physical)
		for name, s := range map[string]sides{
			"top-left": left, "top-right": right, "bottom-left": top, "bottom-right": bottom,
			"start-start": inlineStart, "start-end": inlineEnd, "end-start": blockStart, "end-end": blockEnd,
		} {
			one(corners.before+name+corners.after, corners.group, s)
		}
	}

	for group, names := range map[string][]string{
		"size":                {"width", "height"},
		"overflow":            {"overflow-x", "overflow-y"},
		"overscroll-behavior": {"overscroll-behavior-x", "overscroll-behavior-y"},
		"gap":                 {"row-gap", "column-gap"},
		"flex":                {"flex-grow", "flex-shrink", "flex-basis"},
		"place-content":       {"align-content", "justify-content"},
		"place-items":         {"align-items", "justify-items"},
		"place-self":          {"align-self", "justify-self"},
		"container":           {"container-type", "container-name"},
	} {
		var s sides
		for i, name := range names {
			one(name, group, 1<<i)
			s |= 1 << i
		}
		one(group, group, s)
	}

	for name, parts := range map[string][]string{
		"border":          {"border-width", "border-style", "border-color"},
		"outline":         {"outline-width", "outline-style", "outline-color"},
		"text-decoration": {"text-decoration-line", "text-decoration-style", "text-decoration-color", "text-decoration-thickness"},
		"list-style":      {"list-style-type", "list-style-position", "list-style-image"},
		"font":            {"font-style", "font-variant", "font-weight", "font-stretch", "font-size", "line-height", "font-family"},
		"flex-flow":       {"flex-direction", "flex-wrap"},
		"grid-area":       {"grid-row", "grid-row-start", "grid-row-end", "grid-column", "grid-column-start", "grid-column-end"},
		"transition":      {"transition-property", "transition-duration", "transition-timing-function", "transition-delay"},
		"background": {"background-color", "background-image", "background-position", "background-size",
			"background-repeat", "background-attachment", "background-origin", "background-clip"},
	} {
		for _, part := range parts {
			all[name] = append(all[name], lookup(all, part)...)
		}
	}
	return all
}()

func lookup(all map[string][]property, name string) []property {
	if p, ok := all[name]; ok {
		return p
	}
	return []property{{name, physical}}
}

// longhands returns what a property sets.
func longhands(name string) []property {
	if strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "--") {
		_, plain, _ := strings.Cut(name[1:], "-")
		if name = plain; legacy(plain) {
			return nil
		}
	}
	return lookup(properties, name)
}

// legacy reports whether a property with a prefix is one that browsers of long
// ago had under another name than today's. Those say nothing new: they are next
// to the usual ones, for some classes only.
func legacy(plain string) bool {
	for _, start := range []string{
		"box-align", "box-direction", "box-flex", "box-lines", "box-ordinal-group", "box-orient", "box-pack",
		"flex-align", "flex-item-align", "flex-line-pack", "flex-negative", "flex-order", "flex-pack", "flex-positive", "flex-preferred-size",
		"grid-", "column-break-", "margin-start", "margin-end", "padding-start", "padding-end",
		"overflow-style", "scroll-chaining", "interpolation-mode", "osx-font-smoothing",
	} {
		if strings.HasPrefix(plain, start) {
			return true
		}
	}
	return false
}
