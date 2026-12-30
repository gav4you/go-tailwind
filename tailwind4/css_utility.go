package tailwind4

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of createCssUtility in utilities.ts: the utilities that a stylesheet
// defines with `@utility`.

// addCSSUtility registers the utility of a `@utility` rule. Its name must be
// one that cssUtilityKind accepts.
//
// In a utility with a value, `--value(…)` lists what the value in the class
// name can be, and `--modifier(…)` does so for the modifier:
//
//	--value('literal')         one name
//	--value(number)            a bare value: number, integer, ratio, percentage
//	--value([number])          an arbitrary value of a type, or [*]
//	--value(--color-*)         a name in the theme
//	--value(--default(4))      what to use when the class name has no value
//	--value(number, [number])  the first of these that fits
func (ds *designSystem) addCSSUtility(n *node) {
	defer locate(n.src)
	name := unescape(n.params)
	ds.own[strings.TrimSuffix(name, "-*")] = true
	if kind, _ := cssUtilityKind(name); kind == staticUtility {
		ds.utilities.static(name, func() []*node { return ds.budget.clone(n.nodes) })
		return
	}
	ds.normalizeValueFunctions(n)
	name = strings.TrimSuffix(name, "-*")
	ds.utilities.add(name, functionalUtility, utility{isOwn: true, compile: func(c *candidate) []*node { return ds.compileCSSUtility(n, c) }})
	ds.utilities.suggestValues(name, n)
}

// compileCSSUtility makes the contents of a rule from a `@utility` with a
// value. It returns nil when the class name does not fit.
func (ds *designSystem) compileCSSUtility(utility *node, c *candidate) []*node {
	modifier := c.modifier.asValue()

	// Whether the functions are used, and whether any of them has a value
	var usesValue, hasValue, usesModifier, hasModifier, hasRatio bool

	// The declarations that use a value other than a ratio, by their parents
	resolved := map[*node]map[*node]bool{}

	root := ds.budget.clone([]*node{utility})
	walk(&root, func(n *node, at *visit[*node]) nodeAction {
		parent := at.parent
		if n.kind != declarationNode || n.value == "" || parent.kind != ruleNode && parent.kind != atRuleNode {
			return nodeAction{}
		}
		remove := false
		ast := ds.parseValue(n.value)
		walk(&ast, func(fn *valueNode, _ *visit[*valueNode]) valueAction {
			var value []*valueNode
			var ratio, ok bool
			switch {
			case fn.isFunction("--value"):
				usesValue = true
				value, ratio, ok = ds.resolveValueFunction(c.value, fn)
				hasValue = hasValue || ok
				hasRatio = hasRatio || ratio
				if ok && !ratio {
					if resolved[parent] == nil {
						resolved[parent] = map[*node]bool{}
					}
					resolved[parent][n] = true
				}
			case fn.isFunction("--modifier"):
				usesModifier = true
				value, _, ok = ds.resolveValueFunction(modifier, fn)
				hasModifier = hasModifier || ok
			default:
				return valueAction{}
			}
			if !ok {
				remove = true
				return valueAction{kind: walkStop}
			}
			return valueAction{kind: walkReplaceSkip, nodes: value}
		}, nil)
		if remove {
			return nodeAction{kind: walkReplaceSkip}
		}
		n.value = valueToCSS(ast)
		return nodeAction{}
	}, nil)

	switch {
	// There must be a value, and one that fits
	case !usesValue || !hasValue:
		return nil
	// The same for the modifier, when the class name has one
	case usesModifier && !hasModifier && c.modifier != nil:
		return nil
	// The `2` in `foo-1/2` is part of a ratio or a modifier, not both
	case hasRatio && hasModifier:
		return nil
	case c.modifier != nil && !hasRatio && !hasModifier:
		return nil
	}

	// `foo-1/2` is a ratio, so the declarations that took `1` do not count
	if hasRatio {
		for parent, declarations := range resolved {
			parent.nodes = slices.DeleteFunc(parent.nodes, func(n *node) bool { return declarations[n] })
		}
	}
	return orEmpty(root[0].nodes)
}

// asValue makes a modifier look like the value of a class name.
func (m *modifier) asValue() *candidateValue {
	if m == nil {
		return nil
	}
	return &candidateValue{arbitrary: m.arbitrary, value: m.value}
}

func isBareType(name string) bool {
	switch name {
	case "number", "integer", "ratio", "percentage":
		return true
	}
	return false
}

// resolveValueFunction finds the value of a `--value(…)` or `--modifier(…)`
// function for the value in a class name, and whether that is a ratio.
func (ds *designSystem) resolveValueFunction(value *candidateValue, fn *valueNode) (resolved []*valueNode, ratio, ok bool) {
	f := ds.fixes
	if value == nil {
		for _, arg := range fn.nodes {
			if arg.isFunction("--default") {
				return arg.nodes, false, true
			}
		}
		return nil, false, false
	}

	for _, arg := range fn.nodes {
		if arg.kind != wordValue || arg.value == "" {
			continue
		}
		option := arg.value
		first, last := option[0], option[len(option)-1]

		if value.arbitrary {
			if first != '[' || last != ']' || len(option) < 2 {
				continue
			}
			if dataType := option[1 : len(option)-1]; dataType == "*" || dataType != "" && value.typeOf(f, dataType) == dataType {
				return ds.budget.parseValue(f, value.value), false, true
			}
			continue
		}

		switch {
		case (first == '\'' || first == '"') && first == last && slice(option, 1, len(option)-1) == value.value:
			return ds.budget.parseValue(f, value.value), false, true

		case strings.HasPrefix(option, "--"):
			found := ""
			if namespace, ok := strings.CutSuffix(option, "-*"); ok {
				found, _ = ds.theme.resolve(value.value, namespace)
			} else if parts := strings.Split(option, "-*"); len(parts) > 1 {
				// `--text-*--line-height`
				_, extra, _ := ds.theme.resolveWith(value.value, parts[:1], parts[1:]...)
				found = extra[parts[len(parts)-1]]
			}
			if found != "" {
				return ds.budget.parseValue(f, found), false, true
			}

		case option == "ratio":
			if f.inferDataType(value.fraction, option) == "" {
				continue
			}
			parts := segment(value.fraction, '/')
			if isWholeNumber(parts[0]) && isWholeNumber(parts[1]) {
				return ds.budget.parseValue(f, trim(parts[0])+" / "+trim(parts[1])), true, true
			}

		case isBareType(option):
			if f.inferDataType(value.value, option) == "" ||
				option == "number" && !isValidSpacingMultiplier(value.value) ||
				option == "percentage" && !isPositiveInteger(value.value[:len(value.value)-1]) {
				continue
			}
			return ds.budget.parseValue(f, value.value), false, true
		}
	}
	return nil, false, false
}

// isWholeNumber is isPositiveInteger for a value that JavaScript has converted
// to a number already, so it can be written as `01`.
func isWholeNumber(value string) bool {
	n := toNumber(value)
	return n >= 0 && n == math.Trunc(n) && !math.IsInf(n, 0)
}

var (
	nestedThemeKey    = lazyregexp.New(`--(.*?)\s--`)
	repeatedThemeStar = lazyregexp.New(`(-\*){2,}`)
)

// normalizeValueFunctions writes the arguments of `--value(…)` and
// `--modifier(…)` in one way. Formatters can change them, and so do people:
//
//	--value(--spacing)                 --value(--spacing-*)
//	--value(--spacing- *)              --value(--spacing-*)
//	--value(--text --line-height)      --value(--text-*--line-height)
//	--value(--text-\* --line-height)   --value(--text-*--line-height)
//	--value([ *])                      --value([*])
func (f fixes) normalizeValueFunctions(utility *node) {
	walk(&utility.nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != declarationNode || !strings.Contains(n.value, "--value(") && !strings.Contains(n.value, "--modifier(") {
			return nodeAction{}
		}
		ast := f.parseValue(n.value)
		walk(&ast, func(fn *valueNode, _ *visit[*valueNode]) valueAction {
			if !fn.isFunction("--value") && !fn.isFunction("--modifier") {
				return valueAction{}
			}
			args := segment(valueToCSS(fn.nodes), ',')
			for i, arg := range args {
				arg = trim(arg)
				if !strings.HasPrefix(arg, "--default(") {
					arg = normalizeArgument(arg)
				}
				args[i] = arg
			}
			fn.nodes = f.parseValue(strings.Join(args, ","))
			return valueAction{}
		}, nil)
		n.value = valueToCSS(ast)
		return nodeAction{}
	}, nil)
}

func normalizeArgument(arg string) string {
	arg = strings.ReplaceAll(arg, `\*`, "*")
	arg = nestedThemeKey.ReplaceAllString(arg, "--${1}-*--")
	arg = strings.Map(func(r rune) rune {
		if isJSSpace(r) {
			return -1
		}
		return r
	}, arg)
	arg = repeatedThemeStar.ReplaceAllString(arg, "-*")
	if strings.HasPrefix(arg, "--") && !strings.Contains(arg, "(") && !strings.Contains(arg, "-*") {
		arg += "-*"
	}
	return arg
}

// cssUtilityKind says what kind of utility a name defines. It returns false
// when the name is not valid.
func cssUtilityKind(name string) (utilityKind, bool) {
	if root, ok := strings.CutSuffix(name, "-*"); ok && utilityRootEnd(root) == len(root) && root != "" {
		return functionalUtility, true
	}

	end := utilityRootEnd(name)
	if end == 0 || end == len(name) && name[end-1] == '-' {
		return staticUtility, false
	}

	// The rest can have what bare values and modifiers have: `p-1.5`, `w-50%`
	// and `text-xs/8`
	slashes := 0
	for i := end; i < len(name); i++ {
		last := i == len(name)-1
		switch c := name[i]; {
		case c == '%':
			if !last || !isDigit(name[i-1]) {
				return staticUtility, false
			}
		case c == '/':
			if slashes++; last || slashes > 1 {
				return staticUtility, false
			}
		case c == '.':
			if !isDigit(name[i-1]) || !last && !isDigit(name[i+1]) {
				return staticUtility, false
			}
		case c >= 0x80 || !isIdentByte(c):
			return staticUtility, false
		}
	}
	return staticUtility, true
}

// utilityRootEnd returns the length of what matches `^-?[a-z][a-zA-Z0-9_-]*`.
func utilityRootEnd(name string) int {
	i := 0
	if strings.HasPrefix(name, "-") {
		i++
	}
	if i == len(name) || !isLower(name[i]) {
		return 0
	}
	for i < len(name) && name[i] < 0x80 && isIdentByte(name[i]) {
		i++
	}
	return i
}
