package tailwind4

import "strings"

// Port of utils/replace-shadow-colors.ts.

func isShadowKeyword(value string) bool {
	switch asciiLower(value) {
	case "inset", "inherit", "initial", "revert", "unset":
		return true
	}
	return false
}

// isShadowLength matches `^-?(\d+|\.\d+)(.*?)$`.
func isShadowLength(value string) bool {
	value = strings.TrimPrefix(value, "-")
	value = strings.TrimPrefix(value, ".")
	return value != "" && isDigit(value[0])
}

func (f fixes) isColorFunction(name string) bool {
	switch f.asWritten(name) {
	case "color", "color-mix", "contrast-color", "device-cmyk", "hsl", "hsla", "hwb", "lab",
		"lch", "light-dark", "oklab", "oklch", "rgb", "rgba", "--alpha":
		return true
	}
	return false
}

func (f fixes) isLengthFunction(name string) bool {
	switch f.asWritten(name) {
	case "calc", "clamp", "max", "min", "--spacing":
		return true
	case "abs", "hypot", "mod", "rem", "round":
		return f.corrected // #20875
	}
	return false
}

// replaceShadowColors gives every shadow in a `box-shadow` value another
// color: replacement gets the color that is there, `currentcolor` when there
// is none.
func (f fixes) replaceShadowColors(input string, replacement func(color string) string) string {
	shadows := segment(input, ',')
	for i, shadow := range shadows {
		shadows[i] = f.replaceShadowColor(trim(shadow), replacement)
	}
	return strings.Join(shadows, ", ")
}

func (f fixes) replaceShadowColor(shadow string, replacement func(color string) string) string {
	ast := f.parseValue(shadow)

	var unknown *valueNode // what may be a color
	unknowns, lengths := 0, 0
	replaced := false

	replace := func(n *valueNode) valueAction {
		replaced = true
		color := valueToCSS([]*valueNode{n})
		return valueAction{kind: walkReplaceStop, nodes: f.parseValue(replacement(color))}
	}

	walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
		switch n.kind {
		case wordValue:
			switch {
			case isShadowKeyword(n.value):
				return valueAction{}
			case isShadowLength(n.value):
				lengths++
				return valueAction{}
			case strings.HasPrefix(n.value, "#") || isNamedColor(n.value):
				return replace(n)
			}
			unknown = n
			unknowns++
		case functionValue:
			switch {
			case f.isColorFunction(n.value):
				return replace(n)
			case f.isLengthFunction(n.value):
				lengths++
			default:
				unknown = n
				unknowns++
			}
			return valueAction{kind: walkSkip}
		}
		return valueAction{}
	}, nil)

	switch {
	case replaced:
		return valueToCSS(ast)

	// Without both offsets the shadow is not valid, or a variable stands for
	// more than one of its parts. Either way the color is not known.
	case lengths < 2:
		return shadow

	// No color: it is the browser's default one
	case unknowns == 0:
		return shadow + " " + replacement("currentcolor")

	// The one part left over has to be the color
	case unknowns == 1:
		walk(&ast, func(n *valueNode, _ *visit[*valueNode]) valueAction {
			if n == unknown {
				return replace(n)
			}
			return valueAction{kind: walkSkip}
		}, nil)
		if replaced {
			return valueToCSS(ast)
		}
	}
	return shadow
}
