package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Tailwind 3 had classes for linear gradients alone. For others people wrote
// `radial-gradient(at top, var(--tw-gradient-stops))`, with the colors of `from-red-500` and
// `to-blue-500`. In Tailwind 4 those colors begin with a variable for where the gradient is, so
// that such a gradient draws nothing when no one sets it. Tailwind's own tool leaves them.

// UpgradedGradient is a gradient in the `backgroundImage` of a config, which has the colors that
// classes such as `from-red-500` set.
type UpgradedGradient struct {
	Name     string // the name in the config, such as "gradient-radial"
	Position string // where it is, such as "at top"
	Image    string // the gradient without that
}

// CSS returns the `@utility` for the gradient.
func (g UpgradedGradient) CSS() string {
	return toCSS([]*node{atRule("@utility", "bg-"+g.Name, decl("--tw-gradient-position", g.Position), decl("background-image", g.Image))})
}

const gradientStops = "var(--tw-gradient-stops)"

var stopsInGradient = lazyregexp.New(`\b(linear|radial|conic)-gradient\(`)

// Gradient takes the position out of gradients with the colors of classes, in the value of a
// `background`. It returns what `--tw-gradient-position` has to be beside the new value, or ""
// when the value has no such gradient, or two in other places.
func (u *Upgrader) Gradient(value string) (position, image string) {
	if u.options.LikeTailwind || !strings.Contains(value, "--tw-gradient-stops") {
		return "", value
	}
	var b strings.Builder
	rest := value
	for {
		at := stopsInGradient.FindStringSubmatchIndex(rest)
		if at == nil {
			break
		}
		end := endOfCall(rest, at[1])
		if end < 0 {
			return "", value
		}
		parts := segment(rest[at[1]:end], ',')
		stops := slices.IndexFunc(parts, func(part string) bool { return strings.TrimSpace(part) == gradientStops })
		b.WriteString(rest[:at[1]])
		if stops < 0 {
			rest = rest[at[1]:]
			continue
		}
		place := strings.TrimSpace(strings.Join(parts[:stops], ","))
		if place == "" {
			// Tailwind 4 puts a comma behind the position, so it can't be empty
			place = "at center"
			if rest[at[2]:at[3]] == "linear" {
				place = "to bottom"
			}
		}
		if position != "" && position != place {
			return "", value
		}
		position = place
		b.WriteString(gradientStops)
		if stops++; stops < len(parts) {
			b.WriteString("," + strings.Join(parts[stops:], ","))
		}
		rest = rest[end:]
	}
	return position, b.String() + rest
}

// endOfCall returns where the parenthesis closes that is open at a place, or -1.
func endOfCall(text string, at int) int {
	for depth := 1; at < len(text); at++ {
		switch text[at] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return at
			}
		}
	}
	return -1
}

// gradients takes the gradients with the colors of classes out of a theme.
func (u *Upgrader) gradients(theme *tailwind.Obj) (all []UpgradedGradient) {
	section, _ := theme.Get("backgroundImage")
	images, _ := section.(*tailwind.Obj)
	if images == nil {
		return nil
	}
	var gone []string
	for name, value := range entries(images) {
		text, _ := value.(string)
		position, image := u.Gradient(text)
		if position == "" || !IsUtilityName("bg-"+name) {
			continue
		}
		gone = append(gone, name)
		if !isGradientName(name) {
			all = append(all, UpgradedGradient{name, position, image})
		}
	}
	for _, name := range gone {
		images.Delete(name)
	}
	return all
}

// isGradientName reports whether Tailwind 4 has a class `bg-` with this name itself.
func isGradientName(name string) bool { return name == "radial" || name == "conic" }

var wholeGradient = lazyregexp.New(`^(linear|radial|conic)-gradient\(var\(--tw-gradient-stops\)\)$`)

// ownGradient returns the names for a class such as
// `bg-[radial-gradient(at_top,var(--tw-gradient-stops))]`, or a `bg-radial` of the project.
func (u *Upgrader) ownGradient(name string) string {
	if !strings.Contains(name, "--tw-gradient-stops") && !strings.Contains(name, "bg-radial") && !strings.Contains(name, "bg-conic") {
		return name
	}
	position := ""
	renamed := u.rename(name, func(base string) string {
		value, ok := strings.CutPrefix(base, "bg-[")
		if key := strings.TrimPrefix(base, "bg-"); isGradientName(key) {
			value, ok = u.ds.theme.resolveKeyValue("--background-image-" + key)
			value = strings.Join(strings.Fields(value), "_")
		}
		if !ok || strings.Contains(value, `\_`) {
			return ""
		}
		value = strings.TrimPrefix(strings.TrimSuffix(value, "]"), "image:")
		place, image := u.Gradient(strings.ReplaceAll(value, "_", " "))
		place, image = strings.ReplaceAll(place, " ", "_"), strings.ReplaceAll(image, " ", "_")
		if m := wholeGradient.FindStringSubmatch(image); m != nil && place != "" {
			return "bg-" + m[1] + "-[" + place + "]"
		}
		if position = place; position == "" && strings.HasPrefix(base, "bg-[") {
			return ""
		}
		return "bg-[" + image + "]"
	})
	if position != "" && renamed != name {
		return u.rename(name, func(string) string { return "[--tw-gradient-position:" + position + "]" }) + " " + renamed
	}
	return renamed
}
