package tailwind4

import (
	"slices"
	"strings"
)

// Port of candidate.ts: what a class name says.

type candidateKind uint8

const (
	arbitraryCandidate  candidateKind = iota // `[color:red]`
	staticCandidate                          // `underline`
	functionalCandidate                      // `bg-red-500`, `bg-[#0088cc]`, `w-1/2`
)

// candidate is one way to read a class name.
type candidate struct {
	kind      candidateKind
	property  string          // arbitrary
	arbitrary string          // arbitrary: the value of the property
	root      string          // static and functional: `bg` in `bg-red-500`
	value     *candidateValue // functional, nil without a value
	modifier  *modifier       // `50` in `bg-red-500/50`, nil without one
	variants  []*variant      // the innermost first
	important bool
	raw       string // the class name
}

// candidateValue is `red-500` in `bg-red-500` or `#0088cc` in `bg-[#0088cc]`.
type candidateValue struct {
	arbitrary bool
	value     string
	dataType  string // arbitrary: `color` in `bg-[color:var(--x)]`
	fraction  string // named: `1/2` in `w-1/2`, when there is a modifier
}

type modifier struct {
	arbitrary bool
	value     string
}

type variantKind uint8

const (
	arbitraryVariant  variantKind = iota // `[&_p]`
	staticVariant                        // `hover`
	functionalVariant                    // `aria-disabled`, `aria-[disabled]`
	compoundVariant                      // `has-[&_p]`, `group-hover`
)

type variant struct {
	kind     variantKind
	root     string        // all but arbitrary
	selector string        // arbitrary
	relative bool          // arbitrary: whether it starts with a combinator, as `[>img]` does
	value    *variantValue // functional, nil without a value
	modifier *modifier     // functional and compound
	variant  *variant      // compound: the variant it is applied to
}

type variantValue struct {
	arbitrary bool
	value     string
}

// isNamedValue matches `^[a-zA-Z0-9_.%-]+$`.
func isNamedValue(value string) bool {
	for i := 0; i < len(value); i++ {
		if c := value[i]; !isDigit(c) && !isLower(c) && !isUpper(c) && c != '_' && c != '.' && c != '%' && c != '-' {
			return false
		}
	}
	return value != ""
}

// parseCandidate lists the ways a class name can be read. There are none when
// it is not a class name Tailwind can know.
func (ds *designSystem) parseCandidate(input string) []*candidate {
	variants, base, ok := ds.readVariants(input)
	if !ok {
		return nil
	}
	f := ds.fixes

	// `mx-4!`, or `!mx-4` as it was written before Tailwind 4
	important := false
	if strings.HasSuffix(base, "!") {
		important = true
		base = base[:len(base)-1]
	} else if strings.HasPrefix(base, "!") {
		important = true
		base = base[1:]
	}

	var found []*candidate

	if ds.utilities.has(base, staticUtility) && !strings.Contains(base, "[") {
		found = append(found, &candidate{
			kind:      staticCandidate,
			root:      base,
			variants:  variants,
			important: important,
			raw:       input,
		})
	}

	// bg-red-500/50
	// ^^^^^^^^^^    -> Base without modifier
	//            ^^ -> Modifier
	parts := segment(base, '/')
	if len(parts) > 2 {
		return found
	}
	base = parts[0]
	hasModifier := len(parts) == 2
	var mod *modifier
	if hasModifier {
		if mod = f.parseModifier(parts[1]); mod == nil {
			return found
		}
	}

	// Arbitrary properties
	if strings.HasPrefix(base, "[") {
		// The property starts with a-z, or with `-` for `-webkit-` and `--x`
		if len(base) < 3 || base[len(base)-1] != ']' || base[1] != '-' && !isLower(base[1]) {
			return found
		}
		// And what is behind the `-` has to be the start of a name: `[-:T]` comes
		// from code such as `new RegExp('[-:T]')`
		if c := base[2]; base[1] == '-' && c != '\\' && (!isIdentByte(c) || isDigit(c)) {
			return found
		}
		property, value, ok := strings.Cut(base[1:len(base)-1], ":")
		if !ok || property == "" || value == "" {
			return found
		}
		// The property is written as it is, so what is true of the value is of it too
		if !f.isValidArbitrary(property, false) {
			return found
		}
		value, ok = f.decodeValidArbitraryValue(value, true)
		if !ok {
			return found
		}
		if !strings.HasPrefix(property, "--") { // those keep their value as written
			value = f.units(value)
		}
		value = f.wideKeyword(value)
		return append(found, &candidate{
			kind:      arbitraryCandidate,
			property:  property,
			arbitrary: value,
			modifier:  mod,
			variants:  variants,
			important: important,
			raw:       input,
		})
	}

	// The different ways to split the base: `bg` and `red-500`, or `bg-red`
	// and `500`
	var roots []root
	switch {
	// bg-[#0088cc]
	// ^^           -> Root
	//    ^^^^^^^^^ -> Arbitrary value
	case strings.HasSuffix(base, "]"):
		name, _, ok := strings.Cut(base, "-[")
		if !ok || !ds.utilities.has(name, functionalUtility) {
			return found
		}
		roots = []root{{name, base[len(name)+1:], true}}

	// bg-(--my-var)
	// ^^            -> Root
	//    ^^^^^^^^^^ -> Variable
	case strings.HasSuffix(base, ")"):
		name, value, ok := strings.Cut(base, "-(")
		if !ok || !ds.utilities.has(name, functionalUtility) {
			return found
		}
		value = value[:len(value)-1]
		dataType := ""
		if parts := segment(value, ':'); len(parts) == 2 {
			dataType, value = parts[0]+":", parts[1]
		}
		if value = f.functionNames(value); !strings.HasPrefix(value, "--") || !f.isValidArbitrary(value, false) {
			return found
		}
		roots = []root{{name, "[" + dataType + "var(" + value + ")]", true}}

	default:
		roots = findRoots(base, func(name string) bool {
			return ds.utilities.has(name, functionalUtility)
		}, ds.utilities.longest)
	}

	for _, root := range roots {
		c := &candidate{
			kind:      functionalCandidate,
			root:      root.name,
			modifier:  mod,
			variants:  variants,
			important: important,
			raw:       input,
		}
		if !root.hasValue {
			found = append(found, c)
			continue
		}

		value := root.value
		if start := strings.IndexByte(value, '['); start >= 0 {
			if value[len(value)-1] != ']' {
				return found
			}
			arbitrary, ok := f.decodeValidArbitraryValue(slice(value, start+1, len(value)-1), true)
			if !ok {
				continue
			}

			// `color` in `bg-[color:var(--my-color)]`
			hint, hasHint := "", false
			for i := 0; i < len(arbitrary); i++ {
				if arbitrary[i] == ':' {
					hint, arbitrary, hasHint = arbitrary[:i], arbitrary[i+1:], true
					break
				}
				if arbitrary[i] != '-' && !isLower(arbitrary[i]) {
					break
				}
			}
			arbitrary = f.wideKeyword(f.units(arbitrary))
			if trim(arbitrary) == "" || hasHint && hint == "" {
				continue
			}
			c.value = &candidateValue{arbitrary: true, value: arbitrary, dataType: hint}
		} else {
			if !isNamedValue(value) {
				continue
			}
			c.value = &candidateValue{value: value}
			// The slash in `w-1/2` may be a modifier or a fraction. Which one
			// is for the utility to say.
			if hasModifier && !mod.arbitrary {
				c.value.fraction = value + "/" + parts[1]
			}
		}
		found = append(found, c)
	}
	return found
}

// decodeValidArbitraryValue decodes a value, unless it has a `;` or `}` that
// would end the declaration. That is checked before decoding, because decoding
// can hide unbalanced parentheses.
func (f fixes) decodeValidArbitraryValue(raw string, isDeclarationValue bool) (string, bool) {
	raw = f.functionNames(raw)
	if !f.isValidArbitrary(raw, isDeclarationValue) || isTooDeep(raw, maxClassNesting) {
		return "", false
	}
	return f.decodeArbitraryValue(raw), true
}

func (f fixes) parseModifier(value string) *modifier {
	if len(value) > 1 && value[0] == '[' && value[len(value)-1] == ']' {
		arbitrary, ok := f.decodeValidArbitraryValue(value[1:len(value)-1], false)
		if !ok || trim(arbitrary) == "" {
			return nil
		}
		return &modifier{arbitrary: true, value: arbitrary}
	}
	if len(value) > 1 && value[0] == '(' && value[len(value)-1] == ')' {
		value = f.functionNames(value[1 : len(value)-1])
		if !strings.HasPrefix(value, "--") || !f.isValidArbitrary(value, false) || isTooDeep(value, maxClassNesting) {
			return nil
		}
		return &modifier{arbitrary: true, value: f.decodeArbitraryValue("var(" + value + ")")}
	}
	if !isNamedValue(value) {
		return nil
	}
	return &modifier{value: value}
}

// readVariants reads the variants of a class name, and returns what comes after them. ok
// is false when it is not a class name because of them.
func (ds *designSystem) readVariants(class string) (variants []*variant, base string, ok bool) {
	// hover:focus:underline
	// ^^^^^ ^^^^^^           -> Variants
	//             ^^^^^^^^^  -> Base
	rawVariants := segment(class, ':')

	// With a prefix every class name starts with it, written as a variant
	if prefix := ds.theme.prefix; prefix != "" {
		if len(rawVariants) == 1 || rawVariants[0] != prefix {
			return nil, "", false
		}
		rawVariants = rawVariants[1:]
	}

	base = rawVariants[len(rawVariants)-1]
	rawVariants = rawVariants[:len(rawVariants)-1]
	if len(rawVariants) > maxStackedVariants {
		return nil, "", false
	}

	for _, raw := range slices.Backward(rawVariants) {
		v := ds.parseVariant(raw)
		if v == nil {
			return nil, "", false
		}
		variants = append(variants, v)
	}
	return variants, base, true
}

// parseVariant reads one variant. It returns nil when Tailwind does not know
// it. The same text always gives the same variant.
func (ds *designSystem) parseVariant(raw string) *variant {
	v, ok := ds.parsedVariants.get(raw)
	if ok {
		return v.variant
	}
	if v, ok = ds.oldVariants[raw]; !ok {
		ds.inner = ""
		v.variant = ds.readVariant(raw)
		if ds.tooDeep && ds.compounds > 0 {
			return nil // it can still be valid outside the one that is read
		}
		if v.inner = ds.inner; ds.tooDeep {
			v.inner = "" // that one was not remembered
		}
		ds.tooDeep = false
	} else if v.inner != "" {
		ds.parseVariant(v.inner)
	}
	ds.parsedVariants.set(raw, v)
	if v.variant != nil {
		ds.order = nil
	}
	return v.variant
}

func (ds *designSystem) readVariant(raw string) *variant {
	f := ds.fixes
	if len(raw) > 1 && raw[0] == '[' && raw[len(raw)-1] == ']' {
		// An at-rule with a selector in it has to be two variants
		if raw[1] == '@' && strings.Contains(raw, "&") {
			return nil
		}
		selector, ok := f.decodeValidArbitraryValue(raw[1:len(raw)-1], false)
		if !ok || trim(selector) == "" {
			return nil
		}
		selector = f.atRuleName(selector)
		relative := selector[0] == '>' || selector[0] == '+' || selector[0] == '~'
		if !relative && selector[0] != '@' && !strings.Contains(selector, "&") {
			selector = "&:is(" + selector + ")"
		}
		return &variant{kind: arbitraryVariant, selector: selector, relative: relative}
	}

	// group-hover/group-name
	// ^^^^^^^^^^^            -> Variant without modifier
	//             ^^^^^^^^^^ -> Modifier
	parts := segment(raw, '/')
	if len(parts) > 2 {
		return nil
	}
	rawModifier, hasModifier := "", len(parts) == 2
	if hasModifier {
		rawModifier = parts[1]
	}

	for _, root := range findRoots(parts[0], ds.variants.has, ds.variants.longest) {
		value := root.value
		switch kind := ds.variants.get(root.name).kind; kind {
		case staticVariant:
			if root.hasValue || hasModifier {
				return nil
			}
			return &variant{kind: kind, root: root.name}

		case functionalVariant:
			v := &variant{kind: kind, root: root.name}
			if hasModifier {
				if v.modifier = f.parseModifier(rawModifier); v.modifier == nil {
					return nil
				}
			}
			if !root.hasValue {
				return v
			}

			isVariable := strings.HasSuffix(value, ")")
			if !isVariable && !strings.HasSuffix(value, "]") {
				if !isNamedValue(value) {
					continue
				}
				v.value = &variantValue{value: value}
				return v
			}

			// Not `foo[bar]` or `foo(--bar)`
			if isVariable && value[0] != '(' || !isVariable && value[0] != '[' {
				continue
			}
			arbitrary, ok := f.decodeValidArbitraryValue(slice(value, 1, len(value)-1), false)
			if !ok || trim(arbitrary) == "" {
				return nil
			}
			if isVariable {
				if !strings.HasPrefix(arbitrary, "--") {
					return nil
				}
				arbitrary = "var(" + arbitrary + ")"
			}
			v.value = &variantValue{arbitrary: true, value: arbitrary}
			return v

		case compoundVariant:
			if !root.hasValue {
				return nil
			}
			// The modifier of these goes to the variant inside, so that
			// `not-group-hover/name` works
			if rawModifier != "" && (root.name == "not" || root.name == "has" || root.name == "in") {
				value += "/" + rawModifier
				hasModifier = false
			}
			if ds.compounds == maxCompoundDepth {
				ds.tooDeep = true
				return nil
			}
			ds.compounds++
			inner := ds.parseVariant(value)
			ds.compounds--
			ds.inner = value
			if inner == nil || inner.depth() == maxCompoundDepth || !ds.variants.compoundsWith(root.name, inner) {
				return nil
			}
			v := &variant{kind: kind, root: root.name, variant: inner}
			if hasModifier {
				if v.modifier = f.parseModifier(rawModifier); v.modifier == nil {
					return nil
				}
			}
			return v
		}
	}
	return nil
}

// root is one way to split a utility or variant: `bg` and `red-500`.
type root struct {
	name     string
	value    string
	hasValue bool
}

// findRoots lists the ways to split a name into one that exists and a value.
// longest is the length of the longest that exists.
func findRoots(input string, exists func(string) bool, longest int) []root {
	var roots []root
	if exists(input) {
		roots = append(roots, root{name: input})
	}

	// `bg-red-500` -> No match
	// `bg-red`     -> No match
	// `bg`         -> Match
	for i := strings.LastIndexByte(slice(input, 0, longest+1), '-'); i > 0; i = strings.LastIndexByte(input[:i], '-') {
		name, value := input[:i], input[i+1:]
		if !exists(name) {
			continue
		}
		// `bg-` is not valid, and neither is `@-2xl`: that is not `@2xl`
		if value == "" || name == "@" {
			break
		}
		roots = append(roots, root{name, value, true})
	}

	// `@max-foo` is first tried as `@max`, only then as `@`
	if strings.HasPrefix(input, "@") && exists("@") {
		roots = append(roots, root{"@", input[1:], true})
	}
	return roots
}
