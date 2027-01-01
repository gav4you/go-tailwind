package tailwind4

import (
	"slices"
	"strings"
)

// newUtilities registers the utilities that come with Tailwind, in the order of
// createUtilities in utilities.ts. Those without a value are for the most part
// in fixed_utilities.css.
func newUtilities(t *theme) *utilities {
	u := &utilities{fixes: t.fixes, theme: t}
	u.layout()
	u.sizing()
	u.transforms()
	u.interactivity()
	u.gridAndSpacing()
	u.borders()
	u.backgrounds()
	u.masks()
	u.svgAndText()
	u.filters()
	u.transitions()
	u.typography()
	u.shadows()
	u.rings()
	u.container()
	u.legacy()
	return u
}

func (u *utilities) layout() {
	for _, side := range [][2]string{
		{"inset", "inset"},
		{"inset-x", "inset-inline"},
		{"inset-y", "inset-block"},
		{"inset-s", "inset-inline-start"},
		{"inset-e", "inset-inline-end"},
		{"inset-bs", "inset-block-start"},
		{"inset-be", "inset-block-end"},
		{"top", "top"},
		{"right", "right"},
		{"bottom", "bottom"},
		{"left", "left"},
	} {
		u.spacing(side[0], description{
			keys: keys{"--inset", "--spacing"}, negative: true, fractions: true,
			handle: set(side[1]),
		})
	}

	u.functional("z", description{
		keys: keys{"--z-index"}, negative: true, bare: integer(""),
		named:  named{"auto": {decl("z-index", "auto")}},
		handle: set("z-index"),
	})
	u.functional("order", description{
		keys: keys{"--order"}, negative: true, bare: integer(""),
		named:  named{"first": {decl("order", "-9999")}, "last": {decl("order", "9999")}},
		handle: set("order"),
	})

	for _, line := range [][2]string{{"col", "grid-column"}, {"row", "grid-row"}} {
		name, property := line[0], line[1]
		u.functional(name, description{
			keys: keys{"--" + property}, negative: true, bare: integer(""),
			named:  named{"auto": {decl(property, "auto")}},
			handle: set(property),
		})
		u.functional(name+"-span", description{
			bare:  integer(""),
			named: named{"full": {decl(property, "1 / -1")}},
			handle: func(value string) []*node {
				return []*node{decl(property, "span "+value+" / span "+value)}
			},
		})
		for _, end := range []string{"-start", "-end"} {
			u.functional(name+end, description{
				keys: keys{"--" + property + end}, negative: true, bare: integer(""),
				named:  named{"auto": {decl(property+end, "auto")}},
				handle: set(property + end),
			})
		}
	}

	for _, side := range [][2]string{
		{"m", "margin"},
		{"mx", "margin-inline"},
		{"my", "margin-block"},
		{"ms", "margin-inline-start"},
		{"me", "margin-inline-end"},
		{"mbs", "margin-block-start"},
		{"mbe", "margin-block-end"},
		{"mt", "margin-top"},
		{"mr", "margin-right"},
		{"mb", "margin-bottom"},
		{"ml", "margin-left"},
	} {
		u.spacing(side[0], description{
			keys: keys{"--margin", "--spacing"}, negative: true,
			handle: set(side[1]),
		})
	}

	u.functional("line-clamp", description{
		keys: keys{"--line-clamp"}, bare: integer(""),
		named: named{"none": {
			decl("overflow", "visible"),
			decl("display", "block"),
			decl("-webkit-box-orient", "horizontal"),
			decl("-webkit-line-clamp", "unset"),
		}},
		handle: func(value string) []*node {
			return []*node{
				decl("overflow", "hidden"),
				decl("display", "-webkit-box"),
				decl("-webkit-box-orient", "vertical"),
				decl("-webkit-line-clamp", value),
			}
		},
	})

	u.functional("aspect", description{
		keys: keys{"--aspect"},
		bare: func(v *candidateValue) (string, bool) {
			if v.fraction == "" {
				return "", false
			}
			parts := segment(v.fraction, '/')
			if !isValidSpacingMultiplier(parts[0]) || !isValidSpacingMultiplier(parts[1]) {
				return "", false
			}
			return v.fraction, true
		},
		named:  named{"auto": {decl("aspect-ratio", "auto")}, "square": {decl("aspect-ratio", "1 / 1")}},
		handle: set("aspect-ratio"),
	})
}

func (u *utilities) sizing() {
	u.spacing("size", description{
		keys: keys{"--size", "--spacing"}, fractions: true,
		handle: func(value string) []*node {
			return []*node{decl("--tw-sort", "size"), decl("width", value), decl("height", value)}
		},
	})
	for _, size := range []struct {
		name, property string
		keys           keys
	}{
		{"w", "width", keys{"--width", "--spacing", "--container"}},
		{"min-w", "min-width", keys{"--min-width", "--spacing", "--container"}},
		{"max-w", "max-width", keys{"--max-width", "--spacing", "--container"}},
		{"h", "height", keys{"--height", "--spacing"}},
		{"min-h", "min-height", keys{"--min-height", "--height", "--spacing"}},
		{"max-h", "max-height", keys{"--max-height", "--height", "--spacing"}},
		{"inline", "inline-size", keys{"--spacing", "--container"}},
		{"min-inline", "min-inline-size", keys{"--spacing", "--container"}},
		{"max-inline", "max-inline-size", keys{"--spacing", "--container"}},
		{"block", "block-size", keys{"--spacing"}},
		{"min-block", "min-block-size", keys{"--spacing"}},
		{"max-block", "max-block-size", keys{"--spacing"}},
	} {
		if u.corrected && strings.HasPrefix(size.name, "max-") {
			// `max-w-md` was a width of its own before version 4. A `--spacing-md` is for
			// `p-md`, and shouldn't change that: #20394 goes on with this.
			slices.SortStableFunc(size.keys, func(a, z string) int {
				switch {
				case a == "--container" && z == "--spacing":
					return -1
				case a == "--spacing" && z == "--container":
					return 1
				}
				return 0
			})
		}
		u.spacing(size.name, description{keys: size.keys, fractions: true, handle: set(size.property)})
	}

	u.static("container", func() []*node {
		var breakpoints []string
		for _, value := range u.theme.namespace("--breakpoint") {
			breakpoints = append(breakpoints, value)
		}
		slices.SortStableFunc(breakpoints, func(a, z string) int { return compareBreakpoints(a, z, true) })
		nodes := []*node{decl("--tw-sort", "--tw-container-component"), decl("width", "100%")}
		for _, value := range breakpoints {
			nodes = append(nodes, atRule("@media", "(width >= "+value+")", decl("max-width", value)))
		}
		return nodes
	})

	// `flex` is `display: flex`, but `flex-1` is `flex: 1`
	u.typed("flex", func(c *candidate) []*node {
		switch v := c.value; {
		case v == nil:
			return nil
		case v.arbitrary:
			if c.modifier != nil {
				return nil
			}
			return []*node{decl("flex", v.value)}
		case v.fraction != "":
			parts := segment(v.fraction, '/')
			if !isPositiveInteger(parts[0]) || !isPositiveInteger(parts[1]) {
				return nil
			}
			return []*node{decl("flex", "calc("+v.fraction+" * 100%)")}
		case isPositiveInteger(v.value) && c.modifier == nil:
			return []*node{decl("flex", v.value)}
		}
		return nil
	})
	u.functional("shrink", description{unnamed: "1", bare: integer(""), handle: set("flex-shrink")})
	u.functional("grow", description{unnamed: "1", bare: integer(""), handle: set("flex-grow")})
	u.spacing("basis", description{
		keys: keys{"--flex-basis", "--spacing", "--container"}, fractions: true,
		handle: set("flex-basis"),
	})

	for _, axis := range []string{"", "x", "y"} {
		name := "border-spacing"
		if axis != "" {
			name += "-" + axis
		}
		u.spacing(name, description{
			keys: keys{"--border-spacing", "--spacing"},
			handle: func(value string) []*node {
				nodes := []*node{atRoot(
					property("--tw-border-spacing-x", "0", "<length>"),
					property("--tw-border-spacing-y", "0", "<length>"),
				)}
				if axis != "y" {
					nodes = append(nodes, decl("--tw-border-spacing-x", value))
				}
				if axis != "x" {
					nodes = append(nodes, decl("--tw-border-spacing-y", value))
				}
				return append(nodes,
					decl("border-spacing", "var(--tw-border-spacing-x) var(--tw-border-spacing-y)"))
			},
		})
	}
}

func (u *utilities) transforms() {
	for name, property := range map[string]string{
		"origin":             "transform-origin",
		"perspective-origin": "perspective-origin",
	} {
		u.functional(name, description{
			keys: keys{"--" + property},
			named: named{
				"center":       {decl(property, "center")},
				"top":          {decl(property, "top")},
				"top-right":    {decl(property, "100% 0")},
				"right":        {decl(property, "100%")},
				"bottom-right": {decl(property, "100% 100%")},
				"bottom":       {decl(property, "bottom")},
				"bottom-left":  {decl(property, "0 100%")},
				"left":         {decl(property, "0")},
				"top-left":     {decl(property, "0 0")},
			},
			handle: set(property),
		})
	}
	u.functional("perspective", description{
		keys:   keys{"--perspective"},
		named:  named{"none": {decl("perspective", "none")}},
		handle: set("perspective"),
	})

	const translateXY = "var(--tw-translate-x) var(--tw-translate-y)"
	const translateXYZ = translateXY + " var(--tw-translate-z)"
	translate := func(value string, axes ...string) []*node {
		nodes := []*node{atRoot(
			property("--tw-translate-x", "0"),
			property("--tw-translate-y", "0"),
			property("--tw-translate-z", "0"),
		)}
		for _, axis := range axes {
			nodes = append(nodes, decl("--tw-translate-"+axis, value))
		}
		if len(axes) == 0 || axes[0] == "z" {
			return append(nodes, decl("translate", translateXYZ))
		}
		return append(nodes, decl("translate", translateXY))
	}
	for name, axes := range map[string][]string{
		"translate":   {"x", "y"},
		"translate-x": {"x"},
		"translate-y": {"y"},
	} {
		u.static("-"+name+"-full", func() []*node { return translate("-100%", axes...) })
		u.static(name+"-full", func() []*node { return translate("100%", axes...) })
		u.spacing(name, description{
			keys: keys{"--translate", "--spacing"}, negative: true, fractions: true,
			handle: func(value string) []*node { return translate(value, axes...) },
		})
	}
	u.spacing("translate-z", description{
		keys: keys{"--translate", "--spacing"}, negative: true,
		handle: func(value string) []*node { return translate(value, "z") },
	})
	u.static("translate-3d", func() []*node { return translate("") })

	const scaleXY = "var(--tw-scale-x) var(--tw-scale-y)"
	const scaleXYZ = scaleXY + " var(--tw-scale-z)"
	scaleProperties := func() *node {
		return atRoot(
			property("--tw-scale-x", "1"),
			property("--tw-scale-y", "1"),
			property("--tw-scale-z", "1"),
		)
	}
	scale := func(negative bool) compileFunc {
		return func(c *candidate) []*node {
			if c.value == nil || c.modifier != nil {
				return nil
			}
			if c.value.arbitrary {
				return []*node{decl("scale", negate(c.value.value, negative))}
			}
			value, _ := u.theme.resolve(c.value.value, "--scale")
			if value == "" {
				if !isPositiveInteger(c.value.value) {
					return nil
				}
				value = c.value.value + "%"
			}
			value = negate(value, negative)
			return []*node{
				scaleProperties(),
				decl("--tw-scale-x", value),
				decl("--tw-scale-y", value),
				decl("--tw-scale-z", value),
				decl("scale", scaleXY),
			}
		}
	}
	u.typed("-scale", scale(true))
	u.typed("scale", scale(false))
	for _, axis := range []string{"x", "y", "z"} {
		scale := scaleXY
		if axis == "z" {
			scale = scaleXYZ
		}
		u.functional("scale-"+axis, description{
			keys: keys{"--scale"}, negative: true, bare: integer("%"),
			handle: func(value string) []*node {
				return []*node{scaleProperties(), decl("--tw-scale-"+axis, value), decl("scale", scale)}
			},
		})
	}
	u.static("scale-3d", func() []*node { return []*node{scaleProperties(), decl("scale", scaleXYZ)} })

	// `rotate-45` is `rotate: 45deg`, `rotate-[x_45deg]` is `rotate: x 45deg`
	rotate := func(negative bool) compileFunc {
		return func(c *candidate) []*node {
			if c.value == nil || c.modifier != nil {
				return nil
			}
			value := c.value.value
			if c.value.arbitrary {
				if c.value.typeOf(u.fixes, "angle", "vector") == "vector" {
					return []*node{decl("rotate", value+" var(--tw-rotate)")}
				}
				return []*node{decl("rotate", negate(value, negative))}
			}
			value, _ = u.theme.resolve(value, "--rotate")
			if value == "" {
				if !isPositiveInteger(c.value.value) {
					return nil
				}
				value = c.value.value + "deg"
			}
			return []*node{decl("rotate", negate(value, negative))}
		}
	}
	u.typed("-rotate", rotate(true))
	u.typed("rotate", rotate(false))

	const transform = "var(--tw-rotate-x, ) var(--tw-rotate-y, ) var(--tw-rotate-z, ) var(--tw-skew-x, ) var(--tw-skew-y, )"
	transformProperties := func() *node {
		return atRoot(
			property("--tw-rotate-x"),
			property("--tw-rotate-y"),
			property("--tw-rotate-z"),
			property("--tw-skew-x"),
			property("--tw-skew-y"),
		)
	}
	for _, axis := range []string{"x", "y", "z"} {
		u.functional("rotate-"+axis, description{
			keys: keys{"--rotate"}, negative: true, bare: integer("deg"),
			handle: func(value string) []*node {
				return []*node{
					transformProperties(),
					decl("--tw-rotate-"+axis, "rotate"+strings.ToUpper(axis)+"("+value+")"),
					decl("transform", transform),
				}
			},
		})
	}
	for name, axes := range map[string][]string{"skew": {"x", "y"}, "skew-x": {"x"}, "skew-y": {"y"}} {
		u.functional(name, description{
			keys: keys{"--skew"}, negative: true, bare: integer("deg"),
			handle: func(value string) []*node {
				nodes := []*node{transformProperties()}
				for _, axis := range axes {
					nodes = append(nodes, decl("--tw-skew-"+axis, "skew"+strings.ToUpper(axis)+"("+value+")"))
				}
				return append(nodes, decl("transform", transform))
			},
		})
	}
	u.typed("transform", func(c *candidate) []*node {
		value := transform
		switch {
		case c.modifier != nil || c.value != nil && !c.value.arbitrary:
			return nil
		case c.value != nil:
			value = c.value.value
		}
		return []*node{transformProperties(), decl("transform", value)}
	})

	u.functional("zoom", description{bare: integer("%"), handle: set("zoom")})
}

func negate(value string, negative bool) string {
	if negative {
		return "calc(" + value + " * -1)"
	}
	return value
}

func (u *utilities) interactivity() {
	u.functional("cursor", description{keys: keys{"--cursor"}, handle: set("cursor")})

	for name, declaration := range map[string][2]string{
		"touch-pan-x":      {"--tw-pan-x", "pan-x"},
		"touch-pan-left":   {"--tw-pan-x", "pan-left"},
		"touch-pan-right":  {"--tw-pan-x", "pan-right"},
		"touch-pan-y":      {"--tw-pan-y", "pan-y"},
		"touch-pan-up":     {"--tw-pan-y", "pan-up"},
		"touch-pan-down":   {"--tw-pan-y", "pan-down"},
		"touch-pinch-zoom": {"--tw-pinch-zoom", "pinch-zoom"},
	} {
		u.static(name, func() []*node {
			return []*node{
				atRoot(property("--tw-pan-x"), property("--tw-pan-y"), property("--tw-pinch-zoom")),
				decl(declaration[0], declaration[1]),
				decl("touch-action", "var(--tw-pan-x, ) var(--tw-pan-y, ) var(--tw-pinch-zoom, )"),
			}
		})
	}

	for name, declaration := range map[string][2]string{
		"snap-x":         {"scroll-snap-type", "x var(--tw-scroll-snap-strictness)"},
		"snap-y":         {"scroll-snap-type", "y var(--tw-scroll-snap-strictness)"},
		"snap-both":      {"scroll-snap-type", "both var(--tw-scroll-snap-strictness)"},
		"snap-mandatory": {"--tw-scroll-snap-strictness", "mandatory"},
		"snap-proximity": {"--tw-scroll-snap-strictness", "proximity"},
	} {
		u.static(name, func() []*node {
			return []*node{
				atRoot(property("--tw-scroll-snap-strictness", "proximity", "*")),
				decl(declaration[0], declaration[1]),
			}
		})
	}

	for _, side := range [][2]string{
		{"", ""},
		{"x", "-inline"},
		{"y", "-block"},
		{"s", "-inline-start"},
		{"e", "-inline-end"},
		{"bs", "-block-start"},
		{"be", "-block-end"},
		{"t", "-top"},
		{"r", "-right"},
		{"b", "-bottom"},
		{"l", "-left"},
	} {
		u.spacing("scroll-m"+side[0], description{
			keys: keys{"--scroll-margin", "--spacing"}, negative: true,
			handle: set("scroll-margin" + side[1]),
		})
		u.spacing("scroll-p"+side[0], description{
			keys:   keys{"--scroll-padding", "--spacing"},
			handle: set("scroll-padding" + side[1]),
		})
		u.spacing("p"+side[0], description{
			keys:   keys{"--padding", "--spacing"},
			handle: set("padding" + side[1]),
		})
	}

	u.functional("list", description{
		keys: keys{"--list-style-type"},
		named: named{
			"none":    {decl("list-style-type", "none")},
			"disc":    {decl("list-style-type", "disc")},
			"decimal": {decl("list-style-type", "decimal")},
		},
		handle: set("list-style-type"),
	})
	u.functional("list-image", description{
		keys:   keys{"--list-style-image"},
		named:  named{"none": {decl("list-style-image", "none")}},
		handle: set("list-style-image"),
	})
	u.functional("columns", description{
		keys: keys{"--columns", "--container"}, bare: integer(""),
		named:  named{"auto": {decl("columns", "auto")}},
		handle: set("columns"),
	})
}

func (u *utilities) gridAndSpacing() {
	for name, property := range map[string]string{
		"auto-cols": "grid-auto-columns",
		"auto-rows": "grid-auto-rows",
	} {
		u.functional(name, description{
			keys: keys{"--" + property}, bare: u.multipleOfSpacing,
			named: named{
				"auto": {decl(property, "auto")},
				"min":  {decl(property, "min-content")},
				"max":  {decl(property, "max-content")},
				"fr":   {decl(property, "minmax(0, 1fr)")},
			},
			handle: set(property),
		})
	}
	for name, property := range map[string]string{
		"grid-cols": "grid-template-columns",
		"grid-rows": "grid-template-rows",
	} {
		u.functional(name, description{
			keys: keys{"--" + property},
			bare: func(v *candidateValue) (string, bool) {
				return "repeat(" + v.value + ", minmax(0, 1fr))", isStrictPositiveInteger(v.value)
			},
			named: named{
				"none":    {decl(property, "none")},
				"subgrid": {decl(property, "subgrid")},
			},
			handle: set(property),
		})
	}

	u.spacing("gap", description{keys: keys{"--gap", "--spacing"}, handle: set("gap")})
	u.spacing("gap-x", description{keys: keys{"--gap", "--spacing"}, handle: set("column-gap")})
	u.spacing("gap-y", description{keys: keys{"--gap", "--spacing"}, handle: set("row-gap")})

	for _, axis := range []struct{ name, property, sort string }{
		{"x", "margin-inline", "row-gap"},
		{"y", "margin-block", "column-gap"},
	} {
		reverse := "--tw-space-" + axis.name + "-reverse"
		u.spacing("space-"+axis.name, description{
			keys: keys{"--space", "--spacing"}, negative: true,
			handle: func(value string) []*node {
				start, end := "calc("+value+" * var("+reverse+"))", "calc("+value+" * calc(1 - var("+reverse+")))"
				if u.isZeroLength(value) {
					start, end = "0", "0"
				}
				return []*node{
					atRoot(property(reverse, "0")),
					between(
						decl("--tw-sort", axis.sort),
						decl(reverse, "0"),
						decl(axis.property+"-start", start),
						decl(axis.property+"-end", end),
					),
				}
			},
		})
		u.static("space-"+axis.name+"-reverse", func() []*node {
			return []*node{
				atRoot(property(reverse, "0")),
				between(decl("--tw-sort", axis.sort), decl(reverse, "1")),
			}
		})
	}

	u.color("accent", keys{"--accent-color", "--color"}, set("accent-color"))
	u.color("caret", keys{"--caret-color", "--color"}, set("caret-color"))
	u.color("divide", keys{"--divide-color", "--border-color", "--color"}, func(value string) []*node {
		return []*node{between(decl("--tw-sort", "divide-color"), decl("border-color", value))}
	})

	for _, part := range []string{"thumb", "track"} {
		u.color("scrollbar-"+part, keys{"--color"}, func(value string) []*node {
			return []*node{
				atRoot(
					property("--tw-scrollbar-thumb", "#0000", "<color>"),
					property("--tw-scrollbar-track", "#0000", "<color>"),
				),
				decl("--tw-scrollbar-"+part, value),
				decl("scrollbar-color", "var(--tw-scrollbar-thumb) var(--tw-scrollbar-track)"),
			}
		})
	}
}

// between makes a rule for the children of an element, except the last one.
func between(nodes ...*node) *node {
	return styleRule(":where(& > :not(:last-child))", nodes...)
}

// isZeroLength reports whether a length is 0, with or without a unit.
func (f fixes) isZeroLength(value string) bool {
	if value == "--spacing(0)" || value == "--spacing(-0)" {
		return true
	}
	n, unit, ok := parseDimension(value)
	return ok && n == 0 && (unit == "" || f.isLength(value))
}

func (u *utilities) borders() {
	const all = "border-radius"
	for name, corners := range map[string][]string{
		"rounded":    {all},
		"rounded-s":  {"border-start-start-radius", "border-end-start-radius"},
		"rounded-e":  {"border-start-end-radius", "border-end-end-radius"},
		"rounded-t":  {"border-top-left-radius", "border-top-right-radius"},
		"rounded-r":  {"border-top-right-radius", "border-bottom-right-radius"},
		"rounded-b":  {"border-bottom-right-radius", "border-bottom-left-radius"},
		"rounded-l":  {"border-top-left-radius", "border-bottom-left-radius"},
		"rounded-ss": {"border-start-start-radius"},
		"rounded-se": {"border-start-end-radius"},
		"rounded-ee": {"border-end-end-radius"},
		"rounded-es": {"border-end-start-radius"},
		"rounded-tl": {"border-top-left-radius"},
		"rounded-tr": {"border-top-right-radius"},
		"rounded-br": {"border-bottom-right-radius"},
		"rounded-bl": {"border-bottom-left-radius"},
	} {
		u.functional(name, description{
			keys:   keys{"--radius"},
			named:  named{"none": set(corners...)("0"), "full": set(corners...)("calc(infinity * 1px)")},
			handle: set(corners...),
		})
	}

	borderProperties := func() *node { return atRoot(property("--tw-border-style", "solid")) }

	for name, side := range map[string]string{
		"border":    "border",
		"border-x":  "border-inline",
		"border-y":  "border-block",
		"border-s":  "border-inline-start",
		"border-e":  "border-inline-end",
		"border-bs": "border-block-start",
		"border-be": "border-block-end",
		"border-t":  "border-top",
		"border-r":  "border-right",
		"border-b":  "border-bottom",
		"border-l":  "border-left",
	} {
		width := func(c *candidate, value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{
				borderProperties(),
				decl(side+"-style", "var(--tw-border-style)"),
				decl(side+"-width", value),
			}
		}
		u.typed(name, func(c *candidate) []*node {
			if c.value == nil {
				return width(c, u.themeOr("--default-border-width", "1px"))
			}
			value := c.value.value
			if c.value.arbitrary {
				switch c.value.typeOf(u.fixes, "color", "line-width", "length") {
				case "line-width", "length":
					return width(c, value)
				}
				if value, ok := u.theme.asColor(value, c.modifier); ok {
					return []*node{decl(side+"-color", value)}
				}
				return nil
			}
			if value, ok := u.themeColor(c, "--border-color", "--color"); ok {
				return []*node{decl(side+"-color", value)}
			}
			if value, _ := u.theme.resolve(value, "--border-width"); value != "" {
				return width(c, value)
			}
			if isPositiveInteger(value) {
				return width(c, value+"px")
			}
			return nil
		})
	}

	u.functionalLater("divide-x", func() description {
		return description{
			keys: keys{"--divide-width", "--border-width"}, bare: integer("px"),
			unnamed: u.themeOr("--default-border-width", "1px"),
			handle: func(value string) []*node {
				return []*node{
					atRoot(property("--tw-divide-x-reverse", "0")),
					between(
						decl("--tw-sort", "divide-x-width"),
						borderProperties(),
						decl("--tw-divide-x-reverse", "0"),
						decl("border-inline-style", "var(--tw-border-style)"),
						decl("border-inline-start-width", "calc("+value+" * var(--tw-divide-x-reverse))"),
						decl("border-inline-end-width", "calc("+value+" * calc(1 - var(--tw-divide-x-reverse)))"),
					),
				}
			},
		}
	})
	u.functionalLater("divide-y", func() description {
		return description{
			keys: keys{"--divide-width", "--border-width"}, bare: integer("px"),
			unnamed: u.themeOr("--default-border-width", "1px"),
			handle: func(value string) []*node {
				return []*node{
					atRoot(property("--tw-divide-y-reverse", "0")),
					between(
						decl("--tw-sort", "divide-y-width"),
						borderProperties(),
						decl("--tw-divide-y-reverse", "0"),
						decl("border-bottom-style", "var(--tw-border-style)"),
						decl("border-top-style", "var(--tw-border-style)"),
						decl("border-top-width", "calc("+value+" * var(--tw-divide-y-reverse))"),
						decl("border-bottom-width", "calc("+value+" * calc(1 - var(--tw-divide-y-reverse)))"),
					),
				}
			},
		}
	})
	for _, axis := range []string{"x", "y"} {
		reverse := "--tw-divide-" + axis + "-reverse"
		u.static("divide-"+axis+"-reverse", func() []*node {
			return []*node{atRoot(property(reverse, "0")), between(decl(reverse, "1"))}
		})
	}
	for _, style := range []string{"solid", "dashed", "dotted", "double", "none"} {
		u.static("divide-"+style, func() []*node {
			return []*node{between(
				decl("--tw-sort", "divide-style"),
				decl("--tw-border-style", style),
				decl("border-style", style),
			)}
		})
	}
}

func (u *utilities) backgrounds() {
	u.functional("bg-size", description{handle: set("background-size")})
	u.functional("bg-position", description{handle: set("background-position")})

	directions := map[string]string{
		"to-t":  "to top",
		"to-tr": "to top right",
		"to-r":  "to right",
		"to-br": "to bottom right",
		"to-b":  "to bottom",
		"to-bl": "to bottom left",
		"to-l":  "to left",
		"to-tl": "to top left",
	}
	gradient := func(position, image string) []*node {
		return []*node{decl("--tw-gradient-position", position), decl("background-image", image)}
	}
	linear := func(negative bool) compileFunc {
		return func(c *candidate) []*node {
			if c.value == nil {
				return nil
			}
			value := c.value.value
			if c.value.arbitrary {
				if c.modifier != nil {
					return nil
				}
				if negative {
					if c.value.typeOf(u.fixes, "angle") != "angle" {
						return nil
					}
					value = "calc(" + value + " * -1)"
				}
				return gradient(value, "linear-gradient(var(--tw-gradient-stops, "+value+"))")
			}

			direction, ok := directions[value]
			switch {
			case ok && !negative:
				value = direction
			case !isPositiveInteger(value):
				return nil
			case negative:
				value = "calc(" + value + "deg * -1)"
			default:
				value += "deg"
			}
			return []*node{
				decl("--tw-gradient-position", value),
				atRule("@supports", "(background-image: linear-gradient(in lab, red, red))",
					decl("--tw-gradient-position", value+" "+interpolationMethod(c.modifier))),
				decl("background-image", "linear-gradient(var(--tw-gradient-stops))"),
			}
		}
	}
	u.typed("-bg-linear", linear(true))
	u.typed("bg-linear", linear(false))

	conic := func(negative bool) compileFunc {
		return func(c *candidate) []*node {
			const image = "conic-gradient(var(--tw-gradient-stops))"
			switch v := c.value; {
			case v == nil:
				return gradient(interpolationMethod(c.modifier), image)
			case v.arbitrary:
				if c.modifier != nil {
					return nil
				}
				return gradient(v.value, "conic-gradient(var(--tw-gradient-stops, "+v.value+"))")
			case !isPositiveInteger(v.value):
				return nil
			case negative:
				return gradient("from calc("+v.value+"deg * -1) "+interpolationMethod(c.modifier), image)
			default:
				return gradient("from "+v.value+"deg "+interpolationMethod(c.modifier), image)
			}
		}
	}
	u.typed("-bg-conic", conic(true))
	u.typed("bg-conic", conic(false))

	u.typed("bg-radial", func(c *candidate) []*node {
		if c.value == nil {
			return gradient(interpolationMethod(c.modifier), "radial-gradient(var(--tw-gradient-stops))")
		}
		if !c.value.arbitrary || c.modifier != nil {
			return nil
		}
		return gradient(c.value.value, "radial-gradient(var(--tw-gradient-stops, "+c.value.value+"))")
	})

	u.typed("bg", func(c *candidate) []*node {
		if c.value == nil {
			return nil
		}
		value := c.value.value
		if c.value.arbitrary {
			property := ""
			switch c.value.typeOf(u.fixes, "image", "color", "percentage", "position", "bg-size", "length", "url") {
			case "percentage", "position":
				property = "background-position"
			case "bg-size", "length", "size":
				property = "background-size"
			case "image", "url":
				property = "background-image"
			default:
				if value, ok := u.theme.asColor(value, c.modifier); ok {
					return []*node{decl("background-color", value)}
				}
				return nil
			}
			if c.modifier != nil {
				return nil
			}
			return []*node{decl(property, value)}
		}
		if value, ok := u.themeColor(c, "--background-color", "--color"); ok {
			return []*node{decl("background-color", value)}
		}
		if value, _ := u.theme.resolve(value, "--background-image"); value != "" && c.modifier == nil {
			return []*node{decl("background-image", value)}
		}
		return nil
	})

	const (
		from = "var(--tw-gradient-from) var(--tw-gradient-from-position)"
		via  = "var(--tw-gradient-via) var(--tw-gradient-via-position)"
		to   = "var(--tw-gradient-to) var(--tw-gradient-to-position)"
	)
	for _, stop := range []string{"from", "via", "to"} {
		name := "--tw-gradient-" + stop
		position := func(c *candidate, value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{u.gradientProperties(), decl(name+"-position", value)}
		}
		color := func(value string) []*node {
			nodes := []*node{u.gradientProperties(), decl("--tw-sort", name), decl(name, value)}
			if stop == "via" {
				return append(nodes,
					decl("--tw-gradient-via-stops", "var(--tw-gradient-position), "+from+", "+via+", "+to),
					decl("--tw-gradient-stops", "var(--tw-gradient-via-stops)"))
			}
			return append(nodes, decl("--tw-gradient-stops",
				"var(--tw-gradient-via-stops, var(--tw-gradient-position), "+from+", "+to+")"))
		}
		u.typed(stop, func(c *candidate) []*node {
			if c.value == nil {
				return nil
			}
			value := c.value.value
			if c.value.arbitrary {
				types := []string{"color", "length", "percentage"}
				if u.corrected {
					types = append(types, "angle") // in a conic gradient: #20861
				}
				switch t := c.value.typeOf(u.fixes, types...); {
				case t == "length", t == "percentage", t == "angle" && u.corrected:
					return position(c, value)
				}
				if value, ok := u.theme.asColor(value, c.modifier); ok {
					return color(value)
				}
				return nil
			}
			if value, ok := u.themeColor(c, "--background-color", "--color"); ok {
				return color(value)
			}
			if value, _ := u.theme.resolve(value, "--gradient-color-stop-positions"); value != "" {
				return position(c, value)
			}
			if number, ok := strings.CutSuffix(value, "%"); ok && isPositiveInteger(number) {
				return position(c, value)
			}
			return nil
		})
	}
}

// interpolationMethod is how the colors of a gradient mix: `oklab`, or what the
// modifier says.
func interpolationMethod(m *modifier) string {
	switch {
	case m == nil:
		return "in oklab"
	case m.arbitrary:
		return m.value
	}
	switch m.value {
	case "longer", "shorter", "increasing", "decreasing":
		return "in oklch " + m.value + " hue"
	}
	return "in " + m.value
}

func (f fixes) gradientProperties() *node {
	position := "<length-percentage>"
	if f.corrected {
		position += " | <angle>"
	}
	return atRoot(
		property("--tw-gradient-position"),
		property("--tw-gradient-from", "#0000", "<color>"),
		property("--tw-gradient-via", "#0000", "<color>"),
		property("--tw-gradient-to", "#0000", "<color>"),
		property("--tw-gradient-stops"),
		property("--tw-gradient-via-stops"),
		property("--tw-gradient-from-position", "0%", position),
		property("--tw-gradient-via-position", "50%", position),
		property("--tw-gradient-to-position", "100%", position),
	)
}

func (u *utilities) masks() {
	u.typed("mask", func(c *candidate) []*node {
		if c.value == nil || !c.value.arbitrary || c.modifier != nil {
			return nil
		}
		property := "mask-image"
		switch c.value.typeOf(u.fixes, "image", "percentage", "position", "bg-size", "length", "url") {
		case "percentage", "position":
			property = "mask-position"
		case "bg-size", "length", "size":
			property = "mask-size"
		}
		return []*node{decl(property, c.value.value)}
	})
	u.functional("mask-size", description{handle: set("mask-size")})
	u.functional("mask-position", description{handle: set("mask-position")})

	const white = "linear-gradient(#fff, #fff)"
	// mask starts every utility that makes a gradient mask. The three gradients
	// are combined.
	mask := func(properties *node, nodes ...*node) []*node {
		return append([]*node{
			atRoot(
				property("--tw-mask-linear", white),
				property("--tw-mask-radial", white),
				property("--tw-mask-conic", white),
			),
			properties,
			decl("mask-image", "var(--tw-mask-linear), var(--tw-mask-radial), var(--tw-mask-conic)"),
			decl("mask-composite", "intersect"),
		}, nodes...)
	}

	// stop registers a utility for the color or the position of a stop
	stop := func(name string, handle func(part, value string) []*node) {
		u.typed(name, func(c *candidate) []*node {
			if c.value == nil {
				return nil
			}
			value := c.value.value
			if c.value.arbitrary {
				switch c.value.typeOf(u.fixes, "length", "percentage", "color") {
				case "color":
					if value, ok := u.theme.asColor(value, c.modifier); ok {
						return handle("color", value)
					}
					return nil
				case "percentage":
					if !isPositiveInteger(slice(value, 0, len(value)-1)) {
						return nil
					}
				}
				if c.modifier != nil {
					return nil
				}
				return handle("position", value)
			}
			if value, ok := u.themeColor(c, "--background-color", "--color"); ok {
				return handle("color", value)
			}
			if c.modifier != nil {
				return nil
			}
			switch u.inferDataType(value, "number", "percentage") {
			case "number":
				if u.corrected && strings.HasPrefix(name, "mask-conic-") {
					return nil // a circle has no lengths: #20859
				}
				if value, ok := u.multipleOfSpacing(c.value); ok {
					return handle("position", value)
				}
			case "percentage":
				if isPositiveInteger(value[:len(value)-1]) {
					return handle("position", value)
				}
			}
			return nil
		})
	}

	for name, edges := range map[string][]string{
		"x": {"right", "left"},
		"y": {"top", "bottom"},
		"t": {"top"},
		"r": {"right"},
		"b": {"bottom"},
		"l": {"left"},
	} {
		for _, end := range []string{"from", "to"} {
			stop("mask-"+name+"-"+end, func(part, value string) []*node {
				nodes := mask(
					atRoot(
						property("--tw-mask-left", white),
						property("--tw-mask-right", white),
						property("--tw-mask-bottom", white),
						property("--tw-mask-top", white),
					),
					decl("--tw-mask-linear",
						"var(--tw-mask-left), var(--tw-mask-right), var(--tw-mask-bottom), var(--tw-mask-top)"),
				)
				for _, edge := range edges {
					name := "--tw-mask-" + edge
					nodes = append(nodes,
						decl(name, "linear-gradient(to "+edge+", "+maskStops(name)+")"),
						atRoot(
							property(name+"-from-position", "0%"),
							property(name+"-to-position", "100%"),
							property(name+"-from-color", "black"),
							property(name+"-to-color", "transparent"),
						),
						decl(name+"-"+end+"-"+part, value),
					)
				}
				return nodes
			})
		}
	}

	degrees := func(sign string) func(v *candidateValue) (string, bool) {
		return func(v *candidateValue) (string, bool) {
			switch {
			case !isPositiveInteger(v.value):
				return "", false
			case v.value == "0":
				return "0deg", true
			case v.value == "1":
				return sign + "1deg", true
			}
			return "calc(1deg * " + sign + v.value + ")", true
		}
	}
	for _, kind := range []struct {
		name       string
		start      string // what comes before the stops
		size       string // the part of start that the utility itself sets
		properties [][2]string
	}{
		{
			"linear", "var(--tw-mask-linear-position)", "position",
			[][2]string{{"position", "0deg"}},
		},
		{
			"radial", "var(--tw-mask-radial-shape) var(--tw-mask-radial-size) at var(--tw-mask-radial-position)", "size",
			[][2]string{{"shape", "ellipse"}, {"size", "farthest-corner"}, {"position", "center"}},
		},
		{
			"conic", "from var(--tw-mask-conic-position)", "position",
			[][2]string{{"position", "0deg"}},
		},
	} {
		name := "--tw-mask-" + kind.name
		properties := func() *node {
			stops := []*node{
				property(name+"-from-position", "0%"),
				property(name+"-to-position", "100%"),
				property(name+"-from-color", "black"),
				property(name+"-to-color", "transparent"),
			}
			var others []*node
			for _, p := range kind.properties {
				others = append(others, property(name+"-"+p[0], p[1]))
			}
			if kind.name == "radial" {
				return atRoot(slices.Concat(stops, others)...)
			}
			return atRoot(slices.Concat(others, stops)...)
		}

		d := description{
			required: true,
			handle: func(value string) []*node {
				return mask(properties(),
					decl(name, kind.name+"-gradient(var("+name+"-stops, var("+name+"-"+kind.size+")))"),
					decl(name+"-"+kind.size, value),
				)
			},
		}
		if kind.name != "radial" {
			d.negative, d.bare, d.negativeBare = true, degrees(""), degrees("-")
		}
		u.functional("mask-"+kind.name, d)

		for _, end := range []string{"from", "to"} {
			stop("mask-"+kind.name+"-"+end, func(part, value string) []*node {
				return mask(properties(),
					decl(name+"-stops", kind.start+", "+maskStops(name)),
					decl(name, kind.name+"-gradient(var("+name+"-stops))"),
					decl(name+"-"+end+"-"+part, value),
				)
			})
		}
	}
	u.functional("mask-radial-at", description{required: true, handle: set("--tw-mask-radial-position")})
}

// maskStops are the two color stops of a gradient mask.
func maskStops(name string) string {
	return "var(" + name + "-from-color) var(" + name + "-from-position), " +
		"var(" + name + "-to-color) var(" + name + "-to-position)"
}

func (u *utilities) svgAndText() {
	u.color("fill", keys{"--fill", "--color"}, set("fill"))

	u.typed("stroke", func(c *candidate) []*node {
		if c.value == nil {
			return nil
		}
		width := func(value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{decl("stroke-width", value)}
		}
		value := c.value.value
		if c.value.arbitrary {
			switch c.value.typeOf(u.fixes, "color", "number", "length", "percentage") {
			case "number", "length", "percentage":
				return width(value)
			}
			if value, ok := u.theme.asColor(value, c.modifier); ok {
				return []*node{decl("stroke", value)}
			}
			return nil
		}
		if value, ok := u.themeColor(c, "--stroke", "--color"); ok {
			return []*node{decl("stroke", value)}
		}
		if value, _ := u.theme.resolve(value, "--stroke-width"); value != "" {
			return width(value)
		}
		if isPositiveInteger(value) {
			return width(value)
		}
		return nil
	})

	u.functional("object", description{
		keys: keys{"--object-position"},
		named: named{
			"top":          {decl("object-position", "top")},
			"top-left":     {decl("object-position", "left top")},
			"top-right":    {decl("object-position", "right top")},
			"bottom":       {decl("object-position", "bottom")},
			"bottom-left":  {decl("object-position", "left bottom")},
			"bottom-right": {decl("object-position", "right bottom")},
			"left":         {decl("object-position", "left")},
			"right":        {decl("object-position", "right")},
			"center":       {decl("object-position", "center")},
		},
		handle: set("object-position"),
	})

	u.functional("tab", description{bare: integer(""), handle: set("tab-size")})
	u.spacing("indent", description{
		keys: keys{"--text-indent", "--spacing"}, negative: true,
		handle: set("text-indent"),
	})
	u.functional("align", description{handle: set("vertical-align")})

	u.typed("font", func(c *candidate) []*node {
		if c.value == nil || c.modifier != nil {
			return nil
		}
		weight := func(value string) []*node {
			return []*node{
				atRoot(property("--tw-font-weight")),
				decl("--tw-font-weight", value),
				decl("font-weight", value),
			}
		}
		if c.value.arbitrary {
			switch c.value.typeOf(u.fixes, "number", "generic-name", "family-name") {
			case "generic-name", "family-name":
				return []*node{decl("font-family", c.value.value)}
			}
			return weight(c.value.value)
		}
		family, settings, ok := u.theme.resolveWith(c.value.value, []string{"--font"},
			"--font-feature-settings", "--font-variation-settings")
		if ok {
			nodes := []*node{decl("font-family", family)}
			for _, property := range []string{"font-feature-settings", "font-variation-settings"} {
				if value, ok := settings["--"+property]; ok {
					nodes = append(nodes, decl(property, value))
				}
			}
			return nodes
		}
		if value, _ := u.theme.resolve(c.value.value, "--font-weight"); value != "" {
			return weight(value)
		}
		return nil
	})
	u.functional("font-features", description{handle: set("font-feature-settings")})
	u.functional("font-stretch", description{
		bare: func(v *candidateValue) (string, bool) {
			number, ok := strings.CutSuffix(v.value, "%")
			n := toNumber(number)
			// `050%` is fine here: the number is what is checked, not its text
			return v.value, ok && isPositiveInteger(numberString(n)) && n >= 50 && n <= 200
		},
		handle: set("font-stretch"),
	})

	u.color("placeholder", keys{"--placeholder-color", "--color"}, func(value string) []*node {
		return []*node{styleRule("&::placeholder", decl("--tw-sort", "placeholder-color"), decl("color", value))}
	})

	u.typed("decoration", func(c *candidate) []*node {
		if c.value == nil {
			return nil
		}
		thickness := func(value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{decl("text-decoration-thickness", value)}
		}
		value := c.value.value
		if c.value.arbitrary {
			switch c.value.typeOf(u.fixes, "color", "length", "percentage") {
			case "length", "percentage":
				return thickness(value)
			}
			if value, ok := u.theme.asColor(value, c.modifier); ok {
				return []*node{decl("text-decoration-color", value)}
			}
			return nil
		}
		if value, _ := u.theme.resolve(value, "--text-decoration-thickness"); value != "" {
			return thickness(value)
		}
		if isPositiveInteger(value) {
			return thickness(value + "px")
		}
		if value, ok := u.themeColor(c, "--text-decoration-color", "--color"); ok {
			return []*node{decl("text-decoration-color", value)}
		}
		return nil
	})
}

func (u *utilities) filters() {
	const filter = "var(--tw-blur, ) var(--tw-brightness, ) var(--tw-contrast, ) var(--tw-grayscale, ) " +
		"var(--tw-hue-rotate, ) var(--tw-invert, ) var(--tw-saturate, ) var(--tw-sepia, ) var(--tw-drop-shadow, )"
	const backdropFilter = "var(--tw-backdrop-blur, ) var(--tw-backdrop-brightness, ) var(--tw-backdrop-contrast, ) " +
		"var(--tw-backdrop-grayscale, ) var(--tw-backdrop-hue-rotate, ) var(--tw-backdrop-invert, ) " +
		"var(--tw-backdrop-opacity, ) var(--tw-backdrop-saturate, ) var(--tw-backdrop-sepia, )"

	filterProperties := func() *node {
		return atRoot(
			property("--tw-blur"),
			property("--tw-brightness"),
			property("--tw-contrast"),
			property("--tw-grayscale"),
			property("--tw-hue-rotate"),
			property("--tw-invert"),
			property("--tw-opacity"),
			property("--tw-saturate"),
			property("--tw-sepia"),
			property("--tw-drop-shadow"),
			property("--tw-drop-shadow-color"),
			property("--tw-drop-shadow-alpha", "100%", "<percentage>"),
			property("--tw-drop-shadow-size"),
		)
	}
	backdropFilterProperties := func() *node {
		return atRoot(
			property("--tw-backdrop-blur"),
			property("--tw-backdrop-brightness"),
			property("--tw-backdrop-contrast"),
			property("--tw-backdrop-grayscale"),
			property("--tw-backdrop-hue-rotate"),
			property("--tw-backdrop-invert"),
			property("--tw-backdrop-opacity"),
			property("--tw-backdrop-saturate"),
			property("--tw-backdrop-sepia"),
		)
	}
	setFilter := set("filter")
	setBackdropFilter := set("-webkit-backdrop-filter", "backdrop-filter")

	u.typed("filter", func(c *candidate) []*node {
		switch v := c.value; {
		case c.modifier != nil:
			return nil
		case v == nil:
			return append([]*node{filterProperties()}, setFilter(filter)...)
		case v.arbitrary || v.value == "none":
			return setFilter(v.value)
		}
		return nil
	})
	u.typed("backdrop-filter", func(c *candidate) []*node {
		switch v := c.value; {
		case c.modifier != nil:
			return nil
		case v == nil:
			return append([]*node{backdropFilterProperties()}, setBackdropFilter(backdropFilter)...)
		case v.arbitrary || v.value == "none":
			return setBackdropFilter(v.value)
		}
		return nil
	})

	for _, f := range []struct {
		name string
		description
	}{
		{"blur", description{}},
		{"brightness", description{bare: integer("%")}},
		{"contrast", description{bare: integer("%")}},
		{"grayscale", description{bare: integer("%"), unnamed: "100%"}},
		{"hue-rotate", description{bare: integer("deg"), negative: true}},
		{"invert", description{bare: integer("%"), unnamed: "100%"}},
		{"saturate", description{bare: integer("%")}},
		{"sepia", description{bare: integer("%"), unnamed: "100%"}},
		{"opacity", description{bare: opacity}}, // for the backdrop only
	} {
		d := f.description
		one := func(value string) []*node {
			return append([]*node{filterProperties(), decl("--tw-"+f.name, value)}, setFilter(filter)...)
		}
		backdrop := func(value string) []*node {
			return append([]*node{backdropFilterProperties(), decl("--tw-backdrop-"+f.name, value)},
				setBackdropFilter(backdropFilter)...)
		}

		if f.name != "opacity" {
			d.keys = keys{"--" + f.name}
			d.handle = func(value string) []*node { return one(f.name + "(" + value + ")") }
			if f.name == "blur" {
				d.named = named{"none": one(" ")}
			}
			u.functional(f.name, d)
		}

		d.keys = keys{"--backdrop-" + f.name, "--" + f.name}
		d.handle = func(value string) []*node { return backdrop(f.name + "(" + value + ")") }
		if f.name == "blur" {
			d.named = named{"none": backdrop(" ")}
		}
		u.functional("backdrop-"+f.name, d)
	}

	u.static("drop-shadow-none", func() []*node {
		return []*node{filterProperties(), decl("--tw-drop-shadow", " "), decl("filter", filter)}
	})
	u.typed("drop-shadow", func(c *candidate) []*node {
		alpha, ok := u.shadowAlpha(c)
		size := func(value string) []*node {
			nodes := []*node{filterProperties()}
			if alpha != "" {
				nodes = append(nodes, decl("--tw-drop-shadow-alpha", alpha))
			}
			return append(nodes, u.dropShadowSize(value, alpha)...)
		}
		// filters gives each shadow of a theme value a filter of its own
		filters := func(value string) string {
			shadows := segment(value, ',')
			for i, shadow := range shadows {
				shadows[i] = "drop-shadow(" + shadow + ")"
			}
			return strings.Join(shadows, " ")
		}
		color := func(value string) []*node {
			return []*node{
				filterProperties(),
				decl("--tw-drop-shadow-color", value),
				decl("--tw-drop-shadow", "var(--tw-drop-shadow-size)"),
			}
		}

		if c.value == nil {
			value, has := u.theme.get("--drop-shadow")
			resolved, _ := u.theme.resolveKey(0, "--drop-shadow")
			if !has || !ok {
				return nil
			}
			shadow := filters(resolved)
			if u.corrected && alpha != "" { // it isn't in the shadow of the theme: #20445
				shadow = "var(--tw-drop-shadow-size)"
			}
			return append(size(value), decl("--tw-drop-shadow", shadow), decl("filter", filter))
		}

		value := c.value.value
		if c.value.arbitrary {
			if u.shadowType(c.value) == "color" {
				if value, ok := u.theme.asColor(value, c.modifier); ok {
					return color(u.withAlpha(value, "var(--tw-drop-shadow-alpha)"))
				}
				return nil
			}
			if !ok {
				return nil
			}
			return append(size(value),
				decl("--tw-drop-shadow", "var(--tw-drop-shadow-size)"), decl("filter", filter))
		}

		shadow, _ := u.theme.get("--drop-shadow-" + value)
		if resolved, _ := u.theme.resolve(value, "--drop-shadow"); shadow != "" && resolved != "" {
			switch {
			case !ok:
				return nil
			case alpha != "":
				return append(size(shadow),
					decl("--tw-drop-shadow", "var(--tw-drop-shadow-size)"), decl("filter", filter))
			}
			return append(size(shadow), decl("--tw-drop-shadow", filters(resolved)), decl("filter", filter))
		}

		value, ok = u.themeColor(c, "--drop-shadow-color", "--color")
		switch {
		case !ok:
			return nil
		case value == "inherit":
			return color(value)
		}
		return color(u.withAlpha(value, "var(--tw-drop-shadow-alpha)"))
	})
}

func (u *utilities) transitions() {
	const colors = "color, background-color, border-color, outline-color, text-decoration-color, fill, stroke, " +
		"--tw-gradient-from, --tw-gradient-via, --tw-gradient-to"
	u.functionalLater("transition", func() description {
		ease, ok := u.theme.resolveKey(0, "--default-transition-timing-function")
		if !ok {
			ease = "ease"
		}
		duration, ok := u.theme.resolveKey(0, "--default-transition-duration")
		if !ok {
			duration = "0s"
		}
		transition := func(property string) []*node {
			return []*node{
				decl("transition-property", property),
				decl("transition-timing-function", "var(--tw-ease, "+ease+")"),
				decl("transition-duration", "var(--tw-duration, "+duration+")"),
			}
		}
		return description{
			keys: keys{"--transition-property"},
			unnamed: colors + ", opacity, box-shadow, transform, translate, scale, rotate, filter, " +
				"-webkit-backdrop-filter, backdrop-filter, display, content-visibility, overlay, pointer-events",
			named: named{
				"none":      {decl("transition-property", "none")},
				"all":       transition("all"),
				"colors":    transition(colors),
				"opacity":   transition("opacity"),
				"shadow":    transition("box-shadow"),
				"transform": transition("transform, translate, scale, rotate"),
			},
			handle: transition,
		}
	})
	u.functional("delay", description{
		keys: keys{"--transition-delay"}, bare: integer("ms"), handle: set("transition-delay"),
	})

	durationProperty := func() *node { return atRoot(property("--tw-duration")) }
	u.static("duration-initial", func() []*node {
		return []*node{durationProperty(), decl("--tw-duration", "initial")}
	})
	u.typed("duration", func(c *candidate) []*node {
		if c.value == nil || c.modifier != nil {
			return nil
		}
		value := c.value.value
		if !c.value.arbitrary {
			resolved, ok := u.theme.resolve(value, "--transition-duration")
			switch {
			case ok:
				value = resolved
			case isPositiveInteger(value):
				value += "ms"
			default:
				return nil
			}
		}
		return []*node{durationProperty(), decl("--tw-duration", value), decl("transition-duration", value)}
	})

	easeProperty := func() *node { return atRoot(property("--tw-ease")) }
	timing := func(value string) []*node {
		return []*node{easeProperty(), decl("--tw-ease", value), decl("transition-timing-function", value)}
	}
	u.functional("ease", description{
		keys: keys{"--ease"},
		named: named{
			"initial": {easeProperty(), decl("--tw-ease", "initial")},
			"linear":  timing("linear"),
		},
		handle: timing,
	})
	u.functional("animate", description{
		keys:   keys{"--animate"},
		named:  named{"none": {decl("animation", "none")}},
		handle: set("animation"),
	})
	u.functional("will-change", description{handle: set("will-change")})
}

func (u *utilities) typography() {
	u.functional("content", description{
		keys: keys{"--content"},
		handle: func(value string) []*node {
			return []*node{contentProperty(), decl("--tw-content", value), decl("content", "var(--tw-content)")}
		},
	})

	const contain = "var(--tw-contain-size, ) var(--tw-contain-layout, ) var(--tw-contain-paint, ) var(--tw-contain-style, )"
	for name, declaration := range map[string][2]string{
		"contain-size":        {"--tw-contain-size", "size"},
		"contain-inline-size": {"--tw-contain-size", "inline-size"},
		"contain-layout":      {"--tw-contain-layout", "layout"},
		"contain-paint":       {"--tw-contain-paint", "paint"},
		"contain-style":       {"--tw-contain-style", "style"},
	} {
		u.static(name, func() []*node {
			return []*node{
				atRoot(
					property("--tw-contain-size"),
					property("--tw-contain-layout"),
					property("--tw-contain-paint"),
					property("--tw-contain-style"),
				),
				decl(declaration[0], declaration[1]),
				decl("contain", contain),
			}
		})
	}
	u.functional("contain", description{handle: set("contain")})

	leading := func(value string) []*node {
		return []*node{
			atRoot(property("--tw-leading")), decl("--tw-leading", value), decl("line-height", value),
		}
	}
	u.spacing("leading", description{
		keys: keys{"--leading", "--spacing"}, named: named{"none": leading("1")}, handle: leading,
	})
	u.functional("tracking", description{
		keys: keys{"--tracking"}, negative: true,
		handle: func(value string) []*node {
			return []*node{
				atRoot(property("--tw-tracking")), decl("--tw-tracking", value), decl("letter-spacing", value),
			}
		},
	})

	for name, property := range map[string]string{
		"ordinal":            "--tw-ordinal",
		"slashed-zero":       "--tw-slashed-zero",
		"lining-nums":        "--tw-numeric-figure",
		"oldstyle-nums":      "--tw-numeric-figure",
		"proportional-nums":  "--tw-numeric-spacing",
		"tabular-nums":       "--tw-numeric-spacing",
		"diagonal-fractions": "--tw-numeric-fraction",
		"stacked-fractions":  "--tw-numeric-fraction",
	} {
		u.static(name, func() []*node { return numericVariant(property, name) })
	}

	u.static("outline-hidden", func() []*node {
		return []*node{
			decl("--tw-outline-style", "none"),
			decl("outline-style", "none"),
			atRule("@media", "(forced-colors: active)",
				decl("outline", "2px solid transparent"), decl("outline-offset", "2px")),
		}
	})
	u.typed("outline", func(c *candidate) []*node {
		width := func(value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{
				atRoot(property("--tw-outline-style", "solid")),
				decl("outline-style", "var(--tw-outline-style)"),
				decl("outline-width", value),
			}
		}
		if c.value == nil {
			return width(u.themeOr("--default-outline-width", "1px"))
		}
		value := c.value.value
		if c.value.arbitrary {
			switch c.value.typeOf(u.fixes, "color", "length", "number", "percentage") {
			case "length", "number", "percentage":
				return width(value)
			}
			if value, ok := u.theme.asColor(value, c.modifier); ok {
				return []*node{decl("outline-color", value)}
			}
			return nil
		}
		if value, ok := u.themeColor(c, "--outline-color", "--color"); ok {
			return []*node{decl("outline-color", value)}
		}
		if value, _ := u.theme.resolve(value, "--outline-width"); value != "" {
			return width(value)
		}
		if isPositiveInteger(value) {
			return width(value + "px")
		}
		return nil
	})
	u.functional("outline-offset", description{
		keys: keys{"--outline-offset"}, negative: true, bare: integer("px"),
		handle: set("outline-offset"),
	})

	u.functional("opacity", description{keys: keys{"--opacity"}, bare: opacity, handle: set("opacity")})
	u.functional("underline-offset", description{
		keys: keys{"--text-underline-offset"}, negative: true, bare: integer("px"),
		named:  named{"auto": {decl("text-underline-offset", "auto")}},
		handle: set("text-underline-offset"),
	})

	// lineHeight is the modifier of `text-sm/6`
	lineHeight := func(m *modifier) string {
		value := m.value
		if !m.arbitrary {
			value, _ = u.theme.resolve(m.value, "--leading")
		}
		if value == "" && isValidSpacingMultiplier(m.value) && u.hasSpacing() {
			value = "--spacing(" + m.value + ")"
		}
		if value == "" && m.value == "none" {
			value = "1"
		}
		return value
	}
	u.typed("text", func(c *candidate) []*node {
		if c.value == nil {
			return nil
		}
		size := func(value string) []*node {
			height := lineHeight(c.modifier)
			if height == "" {
				return nil
			}
			return []*node{decl("font-size", value), decl("line-height", height)}
		}
		value := c.value.value
		if c.value.arbitrary {
			switch c.value.typeOf(u.fixes, "color", "length", "percentage", "absolute-size", "relative-size") {
			case "size", "length", "percentage", "absolute-size", "relative-size":
				if c.modifier != nil {
					return size(value)
				}
				return []*node{decl("font-size", value)}
			}
			if value, ok := u.theme.asColor(value, c.modifier); ok {
				return []*node{decl("color", value)}
			}
			return nil
		}
		if value, ok := u.themeColor(c, "--text-color", "--color"); ok {
			return []*node{decl("color", value)}
		}
		value, extra, ok := u.theme.resolveWith(value, []string{"--text"},
			"--line-height", "--letter-spacing", "--font-weight")
		if !ok {
			return nil
		}
		if c.modifier != nil {
			return size(value)
		}
		nodes := []*node{decl("font-size", value)}
		for _, property := range [][2]string{
			{"line-height", "--tw-leading"},
			{"letter-spacing", "--tw-tracking"},
			{"font-weight", "--tw-font-weight"},
		} {
			if value := extra["--"+property[0]]; value != "" {
				nodes = append(nodes, decl(property[0], "var("+property[1]+", "+value+")"))
			}
		}
		return nodes
	})
}

func contentProperty() *node { return atRoot(property("--tw-content", `""`)) }

func numericVariant(name, value string) []*node {
	return []*node{
		atRoot(
			property("--tw-ordinal"),
			property("--tw-slashed-zero"),
			property("--tw-numeric-figure"),
			property("--tw-numeric-spacing"),
			property("--tw-numeric-fraction"),
		),
		decl(name, value),
		decl("font-variant-numeric", "var(--tw-ordinal, ) var(--tw-slashed-zero, ) "+
			"var(--tw-numeric-figure, ) var(--tw-numeric-spacing, ) var(--tw-numeric-fraction, )"),
	}
}

const (
	boxShadow  = "var(--tw-inset-shadow), var(--tw-inset-ring-shadow), var(--tw-ring-offset-shadow), var(--tw-ring-shadow), var(--tw-shadow)"
	nullShadow = "0 0 #0000"
)

func boxShadowProperties() *node {
	return atRoot(
		property("--tw-shadow", nullShadow),
		property("--tw-shadow-color"),
		property("--tw-shadow-alpha", "100%", "<percentage>"),
		property("--tw-inset-shadow", nullShadow),
		property("--tw-inset-shadow-color"),
		property("--tw-inset-shadow-alpha", "100%", "<percentage>"),
		property("--tw-ring-color"),
		property("--tw-ring-shadow", nullShadow),
		property("--tw-inset-ring-color"),
		property("--tw-inset-ring-shadow", nullShadow),

		// Legacy
		property("--tw-ring-inset"),
		property("--tw-ring-offset-width", "0px", "<length>"),
		property("--tw-ring-offset-color", "#fff"),
		property("--tw-ring-offset-shadow", nullShadow),
	)
}

func (u *utilities) shadows() {
	u.shadow("text-shadow", "text-shadow", "--text-shadow-color", func() *node {
		return atRoot(
			property("--tw-text-shadow-color"),
			property("--tw-text-shadow-alpha", "100%", "<percentage>"),
		)
	})
	u.shadow("shadow", "--tw-shadow", "--box-shadow-color", boxShadowProperties)
	u.shadow("inset-shadow", "--tw-inset-shadow", "--box-shadow-color", boxShadowProperties)
}

// shadow registers the utilities for one kind of shadow. target is the property
// that gets the shadow itself, colors where the theme has colors for it.
func (u *utilities) shadow(name, target, colors string, properties func() *node) {
	colorName, alphaName := "--tw-"+name+"-color", "--tw-"+name+"-alpha"
	none := nullShadow
	switch name {
	case "text-shadow":
		none = "none"
	case "inset-shadow":
		none = "inset " + nullShadow
	}

	color := func(value string) []*node { return []*node{properties(), decl(colorName, value)} }
	// finish applies a shadow: text shadows are set themselves, box shadows
	// through a variable
	finish := func(nodes []*node) []*node {
		if name == "text-shadow" {
			return nodes
		}
		return append(nodes, decl("box-shadow", boxShadow))
	}

	u.static(name+"-initial", func() []*node { return color("initial") })
	u.typed(name, func(c *candidate) []*node {
		alpha, ok := u.shadowAlpha(c)
		shadow := func(value, prefix string) []*node {
			if !ok {
				return nil
			}
			nodes := []*node{properties()}
			if alpha != "" {
				nodes = append(nodes, decl(alphaName, alpha))
			}
			return finish(append(nodes, u.shadowDeclarations(target, value, alpha, colorName, prefix)...))
		}

		if c.value == nil {
			if value, ok := u.theme.get("--" + name); ok {
				return shadow(value, "")
			}
			return nil
		}

		value := c.value.value
		if c.value.arbitrary {
			if u.shadowType(c.value) == "color" {
				if value, ok := u.theme.asColor(value, c.modifier); ok {
					return color(u.withAlpha(value, "var("+alphaName+")"))
				}
				return nil
			}
			if name == "inset-shadow" {
				return shadow(value, "inset ")
			}
			return shadow(value, "")
		}

		switch value {
		case "none":
			if c.modifier != nil {
				return nil
			}
			return finish([]*node{properties(), decl(target, none)})
		case "inherit":
			if c.modifier != nil {
				return nil
			}
			return color("inherit")
		}
		if value, _ := u.theme.get("--" + name + "-" + value); value != "" {
			return shadow(value, "")
		}
		if value, ok := u.themeColor(c, colors, "--color"); ok {
			return color(u.withAlpha(value, "var("+alphaName+")"))
		}
		return nil
	})
}

// shadowType is "color" for a value between brackets that is the color of a shadow. Without
// the corrections a whole shadow is one too when it starts with its color: #20886.
func (f fixes) shadowType(v *candidateValue) string {
	if f.corrected && v.dataType == "" && len(segment(trim(v.value), ' ')) > 1 {
		return ""
	}
	return v.typeOf(f, "color")
}

// shadowAlpha is the opacity that the modifier gives a shadow, empty without a
// modifier. It returns false when the modifier is not a valid opacity.
func (f fixes) shadowAlpha(c *candidate) (string, bool) {
	switch m := c.modifier; {
	case m == nil:
		return "", true
	case m.arbitrary:
		return m.value, len(m.value) <= maxOpacityLength
	case f.isOpacity(m.value):
		return m.value + "%", true
	}
	return "", false
}

// shadowColor returns a function that gives a shadow color its opacity, and
// lets the variable override it. needsFallback is set when browsers may not
// support the result.
func (f fixes) shadowColor(alpha, variable string, needsFallback *bool) func(color string) string {
	return func(color string) string {
		switch {
		case alpha == "":
		case strings.HasPrefix(color, "current"):
			// `color-mix()` works in more browsers. Its own fallback is added
			// when the tree is optimized.
			color = f.withAlpha(color, alpha)
		default:
			// Lightning CSS cannot compute the color when it is not known yet
			if strings.HasPrefix(color, "var(") || strings.HasPrefix(alpha, "var(") {
				*needsFallback = true
			}
			color = f.replaceAlpha(color, alpha)
		}
		return "var(" + variable + ", " + color + ")"
	}
}

// supportsRelativeColors is for browsers that can change a color's opacity.
const supportsRelativeColors = "(color: lab(from red l a b))"

func (f fixes) shadowDeclarations(property, value, alpha, variable, prefix string) []*node {
	addPrefix := func(value string) string {
		if prefix == "" {
			return value
		}
		shadows := segment(value, ',')
		for i, shadow := range shadows {
			shadows[i] = prefix + trim(shadow)
		}
		return strings.Join(shadows, ", ")
	}

	needsFallback := false
	d := decl(property, addPrefix(f.replaceShadowColors(value, f.shadowColor(alpha, variable, &needsFallback))))
	if !needsFallback {
		return []*node{d}
	}
	return []*node{
		decl(property, addPrefix(f.replaceShadowColors(value, f.shadowColor("", variable, nil)))),
		atRule("@supports", supportsRelativeColors, d),
	}
}

func (f fixes) dropShadowSize(value, alpha string) []*node {
	filters := func(replacement func(string) string) string {
		shadows := segment(value, ',')
		for i, shadow := range shadows {
			shadows[i] = "drop-shadow(" + f.replaceShadowColors(shadow, replacement) + ")"
		}
		return strings.Join(shadows, " ")
	}

	const property, variable = "--tw-drop-shadow-size", "--tw-drop-shadow-color"
	needsFallback := false
	d := decl(property, filters(f.shadowColor(alpha, variable, &needsFallback)))
	if !needsFallback {
		return []*node{d}
	}
	return []*node{
		decl(property, filters(f.shadowColor("", variable, nil))),
		atRule("@supports", supportsRelativeColors, d),
	}
}

func (u *utilities) rings() {
	u.static("ring-inset", func() []*node {
		return []*node{boxShadowProperties(), decl("--tw-ring-inset", "inset")}
	})

	defaultColor := func() string { return u.themeOr("--default-ring-color", "currentcolor") }
	if !u.corrected { // then a config can't change it: #20825
		color := defaultColor()
		defaultColor = func() string { return color }
	}
	u.ring("ring", func(value string) string {
		return "var(--tw-ring-inset, ) 0 0 0 calc(" + value + " + var(--tw-ring-offset-width)) " +
			"var(--tw-ring-color, " + defaultColor() + ")"
	})
	u.ring("inset-ring", func(value string) string {
		return "inset 0 0 0 " + value + " var(--tw-inset-ring-color, currentcolor)"
	})

	u.typed("ring-offset", func(c *candidate) []*node {
		if c.value == nil {
			return nil
		}
		width := func(value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{
				decl("--tw-ring-offset-width", value),
				decl("--tw-ring-offset-shadow",
					"var(--tw-ring-inset, ) 0 0 0 var(--tw-ring-offset-width) var(--tw-ring-offset-color)"),
			}
		}
		value := c.value.value
		if c.value.arbitrary {
			if c.value.typeOf(u.fixes, "color", "length") == "length" {
				return width(value)
			}
			if value, ok := u.theme.asColor(value, c.modifier); ok {
				return []*node{decl("--tw-ring-offset-color", value)}
			}
			return nil
		}
		if value, _ := u.theme.resolve(value, "--ring-offset-width"); value != "" {
			return width(value)
		}
		if isPositiveInteger(value) {
			return width(value + "px")
		}
		if value, ok := u.themeColor(c, "--ring-offset-color", "--color"); ok {
			return []*node{decl("--tw-ring-offset-color", value)}
		}
		return nil
	})
}

// ring registers a ring utility. shadow makes a ring of a width.
func (u *utilities) ring(name string, shadow func(width string) string) {
	u.typed(name, func(c *candidate) []*node {
		width := func(value string) []*node {
			if c.modifier != nil {
				return nil
			}
			return []*node{
				boxShadowProperties(),
				decl("--tw-"+name+"-shadow", shadow(value)),
				decl("box-shadow", boxShadow),
			}
		}
		if c.value == nil {
			if name == "ring" {
				return width(u.themeOr("--default-ring-width", "1px"))
			}
			return width("1px")
		}
		value := c.value.value
		if c.value.arbitrary {
			if c.value.typeOf(u.fixes, "color", "length") == "length" {
				return width(value)
			}
			if value, ok := u.theme.asColor(value, c.modifier); ok {
				return []*node{decl("--tw-"+name+"-color", value)}
			}
			return nil
		}
		if value, ok := u.themeColor(c, "--ring-color", "--color"); ok {
			return []*node{decl("--tw-"+name+"-color", value)}
		}
		resolved, ok := u.theme.resolve(value, "--ring-width")
		if !ok && isPositiveInteger(value) {
			resolved = value + "px"
		}
		if resolved == "" {
			return nil
		}
		return width(resolved)
	})
}

// container registers `@container`, which marks a container for queries.
func (u *utilities) container() {
	u.typed("@container", func(c *candidate) []*node {
		value := "inline-size"
		if v := c.value; v != nil {
			if value = v.value; !v.arbitrary && value != "normal" && value != "size" {
				return nil
			}
		}
		nodes := []*node{decl("container-type", value)}
		if c.modifier != nil {
			nodes = append(nodes, decl("container-name", c.modifier.value))
		}
		return nodes
	})
}

// legacy registers utilities that newer ones replaced. Port of
// compat/legacy-utilities.ts.
func (u *utilities) legacy() {
	u.typed("max-w-screen", func(c *candidate) []*node {
		if c.value == nil || c.value.arbitrary {
			return nil
		}
		if value, _ := u.theme.resolve(c.value.value, "--breakpoint"); value != "" {
			return []*node{decl("max-width", value)}
		}
		return nil
	})
	u.functional("flex-shrink", description{unnamed: "1", bare: integer(""), handle: set("flex-shrink")})
	u.functional("flex-grow", description{unnamed: "1", bare: integer(""), handle: set("flex-grow")})

	// Like `inset-s-4` and `inset-e-4`, but the multiple is not `--spacing(4)`
	for name, property := range map[string]string{"start": "inset-inline-start", "end": "inset-inline-end"} {
		u.static(name+"-px", func() []*node { return []*node{decl(property, "1px")} })
		u.static("-"+name+"-px", func() []*node { return []*node{decl(property, "-1px")} })
		inset := func(negative bool) compileFunc {
			return func(c *candidate) []*node {
				v := c.value
				switch {
				case v == nil || v.arbitrary && c.modifier != nil:
					return nil
				case v.arbitrary:
					return []*node{decl(property, negate(v.value, negative))}
				case v.fraction != "":
					value, ok := u.theme.resolve(v.fraction, "--inset", "--spacing")
					if !ok {
						parts := segment(v.fraction, '/')
						if !isPositiveInteger(parts[0]) || !isPositiveInteger(parts[1]) {
							return nil
						}
						value = "calc(" + v.fraction + " * 100%)"
					}
					return []*node{decl(property, negate(value, negative))}
				}

				if value, ok := u.theme.resolve(v.value, "--inset", "--spacing"); ok {
					return []*node{decl(property, negate(value, negative))}
				}
				spacing, _ := u.theme.resolveKey(0, "--spacing")
				if spacing == "" || !isValidSpacingMultiplier(v.value) {
					return nil
				}
				sign := ""
				if negative {
					sign = "-"
				}
				return []*node{decl(property, "calc("+spacing+" * "+sign+v.value+")")}
			}
		}
		u.typed("-"+name, inset(true))
		u.typed(name, inset(false))
	}
}
