package go4wind

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds classes with a value that no browser takes. Tailwind puts what is in the
// brackets into the CSS as it is, and a browser passes over what it can't read:
//
//	<div class="w-[500]">It is as wide as without the class</div>
//
// Only mistakes that can be nothing else are problems. A value that just isn't known here may
// be new.

// badValue is what is wrong with the value of a class.
type badValue struct {
	why    string
	meant  []string // the classes that it can stand for
	isText bool     // it can be any text, for which Tailwind makes CSS as well: [a.(b:c]
}

func (m *badValue) finding() classcheck.Finding {
	return classcheck.Finding{Likely: true, Reason: "has a value that browsers ignore, because " + m.why, Suggestions: m.meant}
}

const hasNoUnit = " has no unit"

// isRight reports whether there is no mistake in a file with this text: in React Native,
// numbers need no unit.
func (m *badValue) isRight(src string) bool {
	return m.isText || strings.HasSuffix(m.why, hasNoUnit) && strings.Contains(src, "react-native")
}

// Exists reports whether a class does something in a browser.
func (c *checker) Exists(class string) bool {
	return c.Checker.Exists(class) && c.badValueOf(class) == nil
}

var (
	// wrongNameRe matches the classes without a value in brackets that can be wrong: bg-white/150,
	// col-span-0.
	wrongNameRe = lazyregexp.New(`/[1-9]\d\d+!?$|^!?(?:col|row)-(?:start-|end-|span-)?0!?$`)
	// lacksDashRe is for [webkit-mask-image:none]. Slips such as margin-botom aren't looked for:
	// there is none in the classes of 931 public projects.
	lacksDashRe = lazyregexp.New(`^(?:webkit|moz|ms|o)-`)
	// valueRe takes w-[500], text-[length:14px] and [width:500] apart.
	valueRe = lazyregexp.New(`^(?:([a-z@][a-z0-9-]*)-[\[(]([a-z-]+:)?(.*)[\])]|\[(-?[a-z][a-z-]*):(.*)\])(?:/[^\]]*)?$`)
)

// badValueOf returns what is wrong with the value of a class that Tailwind makes CSS for, or
// nil.
func (c *checker) badValueOf(class string) *badValue {
	// This is asked for each class of each file
	name := class[strings.LastIndexByte(class, ':')+1:]
	if c.badValues == nil || !strings.ContainsAny(class, ")]") && !(strings.ContainsAny(name, "0/") && wrongNameRe.MatchString(name)) {
		return nil
	}
	m, isKnown := c.badValues[class]
	if !isKnown {
		m = c.findBadValue(class)
		c.badValues[class] = m
	}
	return m
}

func (c *checker) findBadValue(class string) *badValue {
	if !c.Has(class) {
		return nil
	}
	if !c.isReadable(class) {
		return &badValue{why: "its CSS can't be read", isText: bracketRe.MatchString(class)}
	}
	why, meant := c.wrongIn(class)
	if why == "" {
		return nil
	}
	m := &badValue{why: why}
	for _, s := range meant {
		if s == class || !c.Checker.Exists(s) || !c.Has(s) || !c.isRead(s) || slices.Contains(m.meant, s) {
			continue
		}
		if again, _ := c.wrongIn(s); again == "" {
			m.meant = append(m.meant, s)
		}
	}
	return m
}

// isReadable reports whether the CSS of a class can be read again. With content-[don't] or
// [a;b:c] it can't, and the other rules have to leave these out.
func (c *checker) isReadable(class string) bool {
	if !strings.ContainsAny(class, `'"{};`) && !strings.Contains(class, "/*") && classcheck.Balanced(class) == class {
		return true
	}
	css, err := c.buildOnly([]string{class})
	if err == nil {
		var nodes []*tailwind4.TreeNode
		if nodes, err = tailwind4.ParseNodes(css + "\n.last{}/**/"); err == nil && nodes[len(nodes)-1].Selector == ".last" {
			return true
		}
	}
	_, _ = c.buildOnly(nil) // or the next build has it as well
	return false
}

// wrongIn says why no browser takes the value of a class, and which classes can be meant. These
// can have a second mistake.
func (c *checker) wrongIn(class string) (why string, meant []string) {
	_, names := c.Parts(class)
	v := &valued{checker: c, class: class, name: names[len(names)-1]}
	if m := valueRe.FindStringSubmatch(v.name); m != nil {
		v.root, v.kind, v.property, v.inBrackets = m[1], m[2], m[4], m[3]+m[5]
		v.value = strings.ReplaceAll(v.inBrackets, "_", " ")
	}
	return v.look()
}

// isRead reports whether a browser knows what to do with all that a class sets, as far as that
// is known here. There can be a second mistake in it.
func (c *checker) isRead(class string) bool {
	return !slices.ContainsFunc(c.setBy(class), func(d declaration) bool {
		parts := splitOutside(d.value, " ,")
		has := func(is func(string) bool) bool { return slices.ContainsFunc(parts, is) }
		isWrong := oneLengthRe.MatchString(d.property) && (len(parts) > 1 || sumStartRe.MatchString(d.value)) ||
			lengthRe.MatchString(d.property) && has(func(s string) bool { return isBare(s) && !isZeroNumber(s) }) ||
			lengthRe.MatchString(d.property) && !strings.HasPrefix(d.property, "grid-") && noLengthRe.MatchString(d.value) ||
			noPercentRe.MatchString(d.property) && strings.Contains(d.value, "%") ||
			lengthRe.MatchString(d.property) && has(sumPartRe.MatchString) ||
			positiveRe.MatchString(d.property) && has(isBelowZero) || strings.Contains(d.value, "blur(-") ||
			durationRe.MatchString(d.property) && belowZeroTimeRe.MatchString(d.value) ||
			d.property == "will-change" && slices.Contains(parts, "all") ||
			bareInSum(d.value) != ""
		if isWrong || strings.HasPrefix(d.property, "-") || strings.Contains(d.value, unknownVariable) {
			return isWrong // of some, nobody can say
		}
		return !lightningcss.Reads(d.property, d.value)
	})
}

// valued is a class with a value to look at.
type valued struct {
	*checker
	class          string
	name           string // without variants, ! and Tailwind's prefix
	root, property string // one of them: w of w-[500], width of [width:500]
	kind           string // length: of text-[length:14px], which is mostly not there
	inBrackets     string // the value as it is in the class
	value          string // with spaces for _
	sets           []declaration
	isBuilt        bool
}

// is reports whether the class sets one of these properties to something like that, and a
// browser has nothing else for it. It asks for the CSS, which takes a while, so this comes last,
// for a class that already looks wrong.
func (v *valued) is(property *lazyregexp.Regexp, value func(string) bool) bool {
	if !v.isBuilt {
		v.isBuilt = true
		if !v.isIgnored(v.class) {
			v.sets = v.setBy(v.class)
		}
	}
	isWrong := map[string]bool{} // by property
	for _, d := range v.sets {
		if !property.MatchString(d.property) {
			continue
		}
		_, hasOther := isWrong[d.property]
		if is := value(d.value); !is || !hasOther || d.hasVariables {
			isWrong[d.property] = is
		}
	}
	for _, is := range isWrong {
		if is {
			return true
		}
	}
	return false
}

// isAsWritten is for those that have the value of the class as it is.
func (v *valued) isAsWritten(value string) bool { return value == v.value }

// with returns the class with another name.
func (v *valued) with(name string) string {
	i := strings.LastIndex(v.class, v.name)
	return v.class[:i] + name + v.class[i+len(v.name):]
}

// withValue returns the class with another value in its brackets.
func (v *valued) withValue(value string) string {
	i := strings.LastIndex(v.name, v.inBrackets)
	return v.with(v.name[:i] + strings.ReplaceAll(value, " ", "_") + v.name[i+len(v.inBrackets):])
}

// look says why no browser takes the value, and which classes can be meant.
func (v *valued) look() (why string, meant []string) {
	if v.value == "" {
		return v.lookAtName()
	}
	if strings.HasPrefix(v.property, "--") {
		return "", nil // a script can read it
	}
	if lacksDashRe.MatchString(v.property) {
		return "there is no property " + quote(v.property), []string{v.with("[-" + v.name[1:])}
	}
	for _, find := range []func() (string, []string){
		v.tailwindsName, v.sumWithoutCalc, v.numberWithoutUnit, v.unknownUnit, v.wrongColor, v.wrongList, v.ofAnotherKind, v.belowZero, v.lookAtName,
	} {
		if why, meant = find(); why != "" {
			return why, meant
		}
	}
	return "", nil
}

// ---- what browsers take ----

const (
	amount = `(?:\d+\.?\d*|\.\d+)`
	unit   = `(?:%|(?:r?(?:em|ex|ch|cap|ic|lh)|[sld]?v(?:w|h|i|b|min|max)|cq(?:w|h|i|b|min|max)|px|cm|mm|q|in|pt|pc|fr|deg|g?rad|turn|m?s|k?hz|dpi|dpcm|dppx|x)\b)`
	color  = `(?:#[0-9a-f]{3,8}|(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix|light-dark)\(.*\)|transparent|currentcolor|white|black)`

	side        = `(?:top|right|bottom|left|(?:inline|block)-(?:start|end))`
	sideNames   = `(?:top|right|bottom|left|(?:inline|block)(?:-(?:start|end))?)`
	size        = `(?:(?:min|max)-)?(?:width|height|inline-size|block-size)`
	borderWidth = `border(?:-` + sideNames + `)?-width`
	track       = `grid-(?:template|auto)-(?:rows|columns)`
)

// Properties by what they take. TestValueKinds asks Chrome about them.
var (
	// a length and no number but 0
	lengthRe = lazyregexp.New(`^(?:` + size + `|(?:scroll-)?(?:margin|padding)(?:-` + sideNames + `)?|inset(?:-` + sideNames + `)?|top|right|bottom|left|(?:row-|column-)?gap|` + borderWidth +
		`|border(?:-[a-z]+-[a-z]+)?-radius|border-spacing|flex-basis|font-size|letter-spacing|word-spacing|text-indent|vertical-align|outline-(?:width|offset)|text-underline-offset` +
		`|text-decoration-thickness|translate|column-width|perspective|(?:background|mask)-(?:size|position)|object-position|(?:transform|perspective)-origin|(?:box|text)-shadow|` + track + `)$`)
	// only one length
	oneLengthRe = lazyregexp.New(`^(?:` + size + `|(?:scroll-)?(?:margin|padding)-` + side + `|inset-(?:inline|block)-(?:start|end)|top|right|bottom|left|(?:row|column)-gap|flex-basis|font-size` +
		`|line-height|letter-spacing|word-spacing|text-indent|vertical-align|outline-(?:width|offset)|text-underline-offset|text-decoration-thickness|column-width|perspective)$`)
	// nothing less than 0
	positiveRe = lazyregexp.New(`^(?:` + size + `|(?:scroll-)?padding(?:-` + sideNames + `)?|(?:row-|column-)?gap|` + borderWidth + `|border(?:-[a-z]+-[a-z]+)?-radius|border-spacing|flex-basis|font-size` +
		`|line-height|outline-width|column-width|perspective|(?:background|mask)-size|` + track + `)$`)
	// no percentages
	noPercentRe = lazyregexp.New(`^(?:` + borderWidth + `|border-spacing|outline-(?:width|offset)|column-width|perspective|scroll-margin(?:-` + sideNames + `)?|(?:box|text)-shadow)$`)

	timeRe       = lazyregexp.New(`^(?:transition|animation)-(?:duration|delay)$`)
	durationRe   = lazyregexp.New(`^(?:transition|animation)(?:-duration)?$`)
	angleRe      = lazyregexp.New(`^rotate$`)
	colorRe      = lazyregexp.New(`^(?:(?:background-|border-(?:` + sideNames + `-)?|outline-|text-decoration-|caret-|accent-)?color|fill|stroke)$`)
	hasColorsRe  = lazyregexp.New(`color$|^(?:background|(?:box|text)-shadow|border(?:-` + side + `)?|outline|fill|stroke|filter)$`)
	functionsRe  = lazyregexp.New(`^(?:transform|(?:backdrop-)?filter)$`) // that take lengths and angles
	namesRe      = lazyregexp.New(`^(?:transition-property|will-change)$`)
	imageRe      = lazyregexp.New(`^background-image$`)
	backgroundRe = lazyregexp.New(`^background-color$`)
	weightRe     = lazyregexp.New(`^font-weight$`)
	repeatRe     = lazyregexp.New(`^background-repeat$`)
	lineRe       = lazyregexp.New(`^grid-(?:column|row)(?:-start|-end)?$`)
	anyRe        = lazyregexp.New(`^[a-z]`) // but no variable
)

// ---- Tailwind's names ----

var (
	// tailwindsNames are no words of CSS.
	tailwindsNames = setOf("full screen fit min max px svw lvw dvw svh lvh dvh 3xs 2xs xs sm base md lg xl 2xl 3xl 4xl 5xl 6xl 7xl 8xl 9xl prose")
	fractionRe     = lazyregexp.New(`^\d+/\d+$`)
)

// tailwindsName finds the likes of w-[full].
func (v *valued) tailwindsName() (why string, meant []string) {
	named := v.with(v.root + "-" + v.value)
	isName := (tailwindsNames[v.value] || fractionRe.MatchString(v.value) && v.root != "aspect") && v.root != "" && v.Has(named) &&
		(v.is(lengthRe, v.isAsWritten) || v.is(colorRe, v.isAsWritten)) // text-[sm] is a color for Tailwind
	if isName || (v.value == "colors" || v.value == "shadow") && v.is(namesRe, v.isAsWritten) {
		return quote(v.value) + " is a name that only Tailwind has", []string{named}
	}
	return "", nil
}

var (
	opacityRe   = lazyregexp.New(`/(?:[1-9]\d\d+|\[(\d+\.?\d*)\])$`)
	tooOpaqueRe = lazyregexp.New(`^color-mix\(.* [1-9]\d\d+(?:\.\d+)?%, transparent\)$`)
)

// lookAtName finds bg-white/150, bg-white/[50], col-span-0 and row-start-0.
func (v *valued) lookAtName() (why string, meant []string) {
	isZero := func(value string) bool { return value == "0" || strings.HasPrefix(value, "span 0") }
	if m := opacityRe.FindStringSubmatch(v.name); m != nil && !strings.HasPrefix(m[1], "0") && v.is(colorRe, tooOpaqueRe.MatchString) {
		if m[1] == "" {
			return "an opacity can't be more than 100", nil
		}
		return "an opacity in brackets is a part of 1", []string{v.with(strings.TrimSuffix(v.name, "["+m[1]+"]") + m[1])}
	}
	switch isLine := wrongNameRe.MatchString(v.name) && v.is(lineRe, isZero); {
	case isLine && strings.Contains(v.name, "-span-"):
		return "a span can't be 0", nil
	case isLine:
		return "the lines of a grid are counted from 1", nil
	}
	return "", nil
}

// ---- numbers and their units ----

var (
	bareRe = lazyregexp.New(`^-?` + amount + `$`)
	// takesNumberRe matches the classes that are mostly for a number, to save the time.
	takesNumberRe = lazyregexp.New(`^(?:z|order|leading|scale(?:-[xyz])?|zoom-(?:in|out)|flex(?:-grow|-shrink)?|grow|shrink|stroke|font|aspect|line-clamp|columns|(?:col|row)(?:-start|-end|-span)?` +
		`|(?:[a-z]+-)?(?:opacity|brightness|contrast|saturate|grayscale|invert|sepia))$`)
	alwaysUnitRe = lazyregexp.New(`duration|delay|rotate`) // 0 too
	noLengthRe   = lazyregexp.New(`\d(?:fr|deg|g?rad|turn|m?s)\b`)
	hasUnitRe    = lazyregexp.New(`\d(?:%|[a-z])`)
	angleInRe    = lazyregexp.New(`(?:rotate|skew)[XYZ]?\(([^()]*)\)`)
	lengthInRe   = lazyregexp.New(`(?:translate[XYZ]?|translate3d|blur|drop-shadow|perspective)\(([^()]*)`)
	isZeroNumber = func(s string) bool { return strings.Trim(s, "-0.") == "" }
)

func hasBare(value string) bool {
	return slices.ContainsFunc(splitOutside(value, " ,"), bareRe.MatchString)
}

// isBare is hasBare for what a class sets. One of the project's own can add the unit.
func isBare(value string) bool {
	return hasBare(value) || strings.HasPrefix(value, "calc(") && !hasUnitRe.MatchString(value)
}

// isBareAngle is isBare for rotate. The first three of 0 0 1 45deg are a direction.
func isBareAngle(value string) bool {
	parts := splitOutside(value, " ")
	return len(parts) < 3 && isBare(parts[len(parts)-1]) && !hasUnitRe.MatchString(parts[0])
}

// hasBareIn returns whether one of these functions gets a number other than 0. The things that
// it gets have one of the characters in at between them.
func hasBareIn(functions *lazyregexp.Regexp, at string) func(value string) bool {
	return func(value string) bool {
		return slices.ContainsFunc(functions.FindAllStringSubmatch(value, -1), func(m []string) bool {
			return slices.ContainsFunc(splitOutside(m[1], at), func(s string) bool {
				s = strings.TrimSpace(s)
				return bareRe.MatchString(s) && !isZeroNumber(s)
			})
		})
	}
}

// numberWithoutUnit finds the likes of w-[500] and p-[10_20].
func (v *valued) numberWithoutUnit() (why string, meant []string) {
	if bareInSumRe.MatchString(v.value) && bareInSumRe.MatchString(otherSumRe.ReplaceAllString(v.value, "x")) {
		return v.bareInCalc()
	}
	if takesNumberRe.MatchString(v.root) || !hasBare(v.value) {
		return "", nil
	}
	first := "0" // or the first one that is something else
	for _, s := range splitOutside(v.value, " ,") {
		if bareRe.MatchString(s) && isZeroNumber(first) {
			first = s
		}
	}
	switch isZero := isZeroNumber(first); {
	case isZero && !alwaysUnitRe.MatchString(v.root+v.property):
		return "", nil
	case v.is(timeRe, isBare):
		meant = v.withUnit("ms", isZero)
	case v.is(angleRe, isBareAngle) || !isZero && v.is(functionsRe, hasBareIn(angleInRe, ",")):
		meant = v.withUnit("deg", isZero)
	case isZero:
		return "", nil
	case v.is(lengthRe, isBare) || v.is(functionsRe, hasBareIn(lengthInRe, " ,")):
		n, _ := strconv.ParseFloat(first, 64)
		switch about := v.root + v.property; {
		case strings.Contains(about, "grid") && n <= 12:
			meant = v.withUnit("fr", false)
		case (about == "tracking" || about == "letter-spacing") && n < 1:
			meant = v.withUnit("em", false)
		default:
			meant = v.withUnit("px", false)
			if number, isMinus := strings.CutPrefix(first, "-"); v.value == first && v.root != "" && n <= 96 {
				named := v.root + "-" + number // the 4 of mx-[-4] can be a step of Tailwind's scale
				if isMinus {
					named = "-" + named
				}
				meant = append(meant, v.with(named))
			}
		}
	case v.value == first && v.root != "" && v.is(colorRe, isBare): // as Tailwind has text-[14]
		meant = v.withUnit("px", false)
	default:
		return "", nil
	}
	return first + hasNoUnit, meant
}

var (
	groupRe    = lazyregexp.New(`([a-zA-Z0-9-]*)\(([^()]*)\)`)
	plusRe     = lazyregexp.New(` [-+] `)
	aNumberRe  = lazyregexp.New(`^\s*-?(` + amount + `)(?:\s*[*/]\s*-?` + amount + `)*\s*$`)
	withUnitRe = lazyregexp.New(`(?i)^\s*(?:-?` + amount + `\s*\*\s*)*-?` + amount + unit + `(?:\s*[*/]\s*-?` + amount + `)*\s*$`)
	// bareInSumRe matches a class to ask bareInSum about.
	bareInSumRe = lazyregexp.New(`\b(?:calc|min|max|clamp)\((?:.*?(?:[+(,\s]|[^*/\s]-))?` + amount + `[-+),\s]`)
	// otherSumRe matches numbers that are for something else: --spacing(4), and var(--x,0) when --x
	// can have a value from anywhere.
	otherSumRe = lazyregexp.New(`(?:--[a-z]+|var)\([^()]*\)`)
)

// bareInSum returns the number of calc(100% - 20) or max(0, 50% - 1rem) that has no unit. In
// these, 0 needs one too.
func bareInSum(value string) string {
	for {
		m := groupRe.FindStringSubmatchIndex(value)
		if m == nil {
			return ""
		}
		parts := []string{value[m[4]:m[5]]}
		switch strings.ToLower(value[m[2]:m[3]]) {
		case "min", "max", "clamp":
			parts = strings.Split(parts[0], ",")
		case "calc", "":
		default: // the numbers of rgb() are for themselves
			parts = nil
		}
		bare, length, other := "", "", ""
		for _, part := range parts {
			for _, term := range plusRe.Split(part, -1) {
				if number := aNumberRe.FindStringSubmatch(term); number != nil {
					bare = cmp.Or(bare, number[1])
				} else if withUnitRe.MatchString(term) {
					length = "1px"
				} else {
					other = "x"
				}
			}
		}
		if bare != "" && length != "" {
			return bare
		}
		value = value[:m[0]] + cmp.Or(length, other, bare, "x") + value[m[1]:]
	}
}

// withUnit returns the class with a unit behind its numbers, and behind 0 only when that needs
// one.
func (v *valued) withUnit(unit string, isForZero bool) []string {
	var out strings.Builder
	for rest := v.value; ; {
		s := splitOutside(rest, " ,")[0]
		out.WriteString(s)
		if bareRe.MatchString(s) && (isForZero || !isZeroNumber(s)) {
			out.WriteString(unit)
		}
		if s == rest {
			return []string{v.withValue(out.String())}
		}
		out.WriteByte(rest[len(s)])
		rest = rest[len(s)+1:]
	}
}

// bareInCalc finds the likes of w-[calc(100%-20)] and h-[max(0,50vh-1rem)].
func (v *valued) bareInCalc() (why string, meant []string) {
	bare := ""
	hasBare := func(value string) bool {
		found := bareInSum(value)
		bare = cmp.Or(found, bare)
		return found != ""
	}
	unit := "px"
	switch p := v.property; {
	case p != "" && !lengthRe.MatchString(p) && !functionsRe.MatchString(p) && !timeRe.MatchString(p) && !angleRe.MatchString(p):
		return "", nil
	case v.is(timeRe, hasBare):
		unit = "ms"
	case v.is(angleRe, hasBare):
		unit = "deg"
	case !v.is(lengthRe, hasBare) && !v.is(functionsRe, hasBare):
		return "", nil
	}
	re := regexp.MustCompile(`([-+(,\s])` + regexp.QuoteMeta(bare) + `([-+),\s])`)
	return bare + hasNoUnit, []string{v.withValue(re.ReplaceAllString(v.value, "${1}"+bare+unit+"${2}"))}
}

var (
	// wordBehindRe matches a number with something behind it. What is before it says that a new
	// word starts there.
	wordBehindRe = lazyregexp.New(`(?:^|[\s,(/*+]|[\s,(]-|^-)` + amount + `([a-zA-Z](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?)`)
	unitRe       = lazyregexp.New(`(?i)^` + unit + `$|^e\d`) // or 1e3
	anythingRe   = lazyregexp.New(`"[^"]*"|'[^']*'|url\([^)]*\)`)
)

// noUnitIn returns what is behind a number and is no unit, or "".
func noUnitIn(value string) string {
	for _, m := range wordBehindRe.FindAllStringSubmatch(anythingRe.ReplaceAllString(value, ""), -1) {
		if !unitRe.MatchString(m[1]) {
			return m[1]
		}
	}
	return ""
}

// unknownUnit finds the likes of h-[70xp].
func (v *valued) unknownUnit() (why string, meant []string) {
	typed := ""
	hasNoUnit := func(value string) bool {
		found := noUnitIn(value)
		typed = cmp.Or(found, typed)
		return found != ""
	}
	// In calc(100%-8xp), Tailwind puts spaces around the minus
	if !hasNoUnit(strings.ReplaceAll(v.value, "-", " ")) || strings.Contains(v.value, "theme(") || !v.is(anyRe, hasNoUnit) {
		return "", nil
	}
	units := ""
	switch isAny := func(string) bool { return true }; {
	case strings.Contains(v.root+v.property, "grid"):
		units = "fr px rem em"
	case v.is(timeRe, isAny):
		units = "ms s"
	case strings.Contains(v.root+v.property, "rotate") || strings.Contains(v.root, "skew"):
		units = "deg rad turn"
	case v.is(lengthRe, isAny) || v.is(functionsRe, isAny):
		units = "px rem em vh vw ch svh dvh lvh svw dvw lvw vmin vmax cqw cqi"
	}
	least, typedRe := 1.5, regexp.MustCompile(`(`+amount+`)`+regexp.QuoteMeta(typed)+`\b`)
	for _, unit := range strings.Fields(units) {
		if n := classcheck.Distance(strings.ToLower(typed), unit, 1); n < least {
			least, meant = n, []string{v.withValue(typedRe.ReplaceAllString(v.value, "${1}"+unit))}
		}
	}
	return "there is no unit " + quote(typed), meant
}

// ---- calculations ----

var (
	sumPartRe  = lazyregexp.New(`(?i)^(?:[-+*]$|-?` + amount + unit + `[-*])`) // of 100vh - 1px, 100vh-1px
	sumStartRe = lazyregexp.New(`(?i)^-?` + amount + unit + `?\s*[-+*/]`)
	sumRe      = lazyregexp.New(`(?i)^` + amount + unit + `(?:(?: [-+*/] |[-*])` + amount + unit + `?)+$`)
	calcRe     = lazyregexp.New(`^(?:calc[-_ ]?|cal\(|clac\(|cacl\()([\d.].*?)\)?$`)
)

// sumWithoutCalc finds the likes of h-[100vh-80px].
func (v *valued) sumWithoutCalc() (why string, meant []string) {
	isLeft := func(value string) bool { return !strings.Contains(value, "calc(") }
	if m := calcRe.FindStringSubmatch(v.value); m != nil && v.is(lengthRe, isLeft) {
		return quote(v.value) + " has to be a calc()", []string{v.withValue("calc(" + m[1] + ")")}
	}
	if sumRe.MatchString(v.value) && v.is(oneLengthRe, isLeft) {
		return "they only calculate in calc()", []string{v.withValue("calc(" + v.value + ")")}
	}
	return "", nil
}

// ---- colors, lists and what is less than 0 ----

var (
	hexColorRe      = lazyregexp.New(`^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	hashRe          = lazyregexp.New(`^#\w+$`)
	isColorRe       = lazyregexp.New(`(?i)^\s*` + color + `\s*$`)
	startsWithVarRe = lazyregexp.New(`^\s*var\(`)
	inQuotesRe      = lazyregexp.New(`(?i)^(?:"(` + color + `)"|'(` + color + `)')$`)
)

func (v *valued) wrongColor() (why string, meant []string) {
	m := inQuotesRe.FindStringSubmatch(v.value)
	switch {
	case strings.HasPrefix(v.value, "##") && v.is(hasColorsRe, func(value string) bool { return strings.Contains(value, "##") }):
		return `a color has only one "#"`, []string{v.withValue("#" + strings.TrimLeft(v.value, "#"))}
	case m != nil && v.is(colorRe, v.isAsWritten):
		return "a color has no quotes", []string{v.withValue(m[1] + m[2])}
	case hashRe.MatchString(v.value) && !hexColorRe.MatchString(v.value) && v.is(colorRe, v.isAsWritten):
		return "a color has 3, 4, 6 or 8 digits from 0 to f behind its #", nil
	case !strings.Contains(v.value, "gradient(") && !strings.Contains(v.value, "url("):
		return "", nil
	}
	has := func(re *lazyregexp.Regexp) func(value string) bool {
		return func(value string) bool {
			layers := splitOutside(value, ",")
			return len(layers) > 1 && slices.ContainsFunc(layers, re.MatchString)
		}
	}
	hasColor := has(isColorRe)
	if !hasColor(v.value) && !has(startsWithVarRe)(v.value) {
		return "", nil
	}
	meant = []string{v.with("[background:" + v.inBrackets + "]")}
	switch {
	case v.is(imageRe, hasColor):
		return "background-image takes no color", meant
	case v.is(backgroundRe, hasColor):
		return "background-color takes no image", meant
	}
	return "", nil
}

var (
	aNameRe = lazyregexp.New(`^[a-z][a-z-]*$`)
	timings = setOf("ease linear ease-in ease-out ease-in-out step-start step-end infinite none")
	repeats = setOf("repeat no-repeat repeat-x repeat-y space round inherit initial unset revert revert-layer")
)

// wrongList finds the likes of transition-[opacity_transform].
func (v *valued) wrongList() (why string, meant []string) {
	words := strings.FieldsFunc(v.value, func(r rune) bool { return r == ' ' || r == ',' })
	switch v.root + v.property {
	case "transition", "transition-property", "will-change":
		if v.property == "transition" {
			for _, one := range splitOutside(v.value, ",") {
				names := slices.DeleteFunc(strings.Fields(one), func(s string) bool { return !aNameRe.MatchString(s) || timings[s] && s != "infinite" })
				if len(names) > 1 && slices.Contains(names, "infinite") {
					return `"infinite" is only for animations`, []string{v.withValue(strings.Replace(v.value, " infinite", "", 1))}
				}
			}
			return "", nil
		}
		isTwo := func(s string) bool { return len(strings.Fields(s)) > 1 }
		if !slices.ContainsFunc(splitOutside(v.value, ","), isTwo) || !v.is(namesRe, func(string) bool { return true }) {
			return "", nil
		}
		switch areNames := !slices.ContainsFunc(words, func(s string) bool { return !aNameRe.MatchString(s) || timings[s] }); {
		case areNames:
			return "the names need a comma between them", []string{v.withValue(strings.Join(words, ","))}
		case v.root+v.property != "will-change":
			if !strings.HasPrefix(v.value, "--") || v.missing.version == 4 { // Tailwind 3 would put a var() around it
				meant = []string{v.with("[transition:" + v.inBrackets + "]")}
			}
			return "transition-property only takes the names of properties", meant
		}
	case "background-repeat":
		if i := slices.IndexFunc(words, func(s string) bool { return aNameRe.MatchString(s) && !repeats[s] }); i >= 0 {
			before, _, _ := strings.Cut(v.value, words[i])
			return "background-repeat has no " + quote(words[i]), []string{v.withValue(strings.TrimRight(before, ", "))}
		}
	}
	return "", nil
}

var (
	aVariableRe = lazyregexp.New(`^(?:var\((--[\w-]+)\)|(--[\w-]+))$`)
	sizeRe      = lazyregexp.New(`(?i)^` + amount + `(?:px|r?em)$`)
	sizeNameRe  = lazyregexp.New(`--(?:text|font)-|size|--fs`)
	someFontsRe = lazyregexp.New(`["']|(?:^|[\s,])(?:(?:sans-|ui-(?:sans-)?)?serif|(?:ui-)?monospace|system-ui)\b`)
	belowZeroRe = lazyregexp.New(`(?i)^-` + amount + unit + `$`)
	// belowZeroTimeRe is for a duration, the first time of each transition.
	belowZeroTimeRe = lazyregexp.New(`(?i)(?:^|,)(?:[^,\d]*\s)?-` + amount + `m?s\b`)
	notANumberRe    = lazyregexp.New(`[1-9]`)
	// positiveRootRe matches Tailwind's names for positiveRe.
	positiveRootRe = lazyregexp.New(`^(?:(?:min-|max-)?[wh]|size|(?:scroll-)?p[trblxyse]?|gap(?:-[xy])?|basis|(?:border|rounded|divide)(?:-[a-z-]+)?|text|leading|outline|columns|perspective|bg|(?:grid|auto)-(?:cols|rows))$`)
)

// ofAnotherKind looks at what Tailwind has to guess: whether text-[…] is a size or a color,
// and font-[…] a font or its weight.
func (v *valued) ofAnotherKind() (why string, meant []string) {
	kind := ""
	switch variable := aVariableRe.MatchString(v.value) || strings.HasPrefix(v.value, "var("); {
	case v.kind != "":
		return "", nil
	case v.root == "font" && sizeRe.MatchString(v.value) && v.is(weightRe, v.isAsWritten):
		return quote(v.value) + " is no weight", []string{v.with("text-[" + v.inBrackets + "]")}
	case v.root == "font" && variable && v.is(weightRe, someFontsRe.MatchString):
		kind, why = "family-name", "Tailwind takes it for a weight, and the variable holds the names of fonts"
	case v.root == "text" && variable && sizeNameRe.MatchString(v.value) && v.is(colorRe, sizeRe.MatchString):
		kind, why = "length", "Tailwind takes it for a color, and the variable holds a size"
	default:
		return "", nil
	}
	if m := aVariableRe.FindStringSubmatch(v.value); m != nil && v.missing.version == 4 {
		return why, []string{v.with(v.root + "-(" + kind + ":" + m[1] + m[2] + ")")}
	}
	return why, []string{v.with(v.root + "-[" + kind + ":" + v.inBrackets + "]")}
}

func isBelowZero(s string) bool { return belowZeroRe.MatchString(s) && notANumberRe.MatchString(s) }

// belowZero finds the likes of p-[-4px].
func (v *valued) belowZero() (why string, meant []string) {
	if slices.ContainsFunc(splitOutside(v.value, " "), isBelowZero) && (positiveRe.MatchString(v.property) || positiveRootRe.MatchString(v.root)) && v.is(positiveRe, v.isAsWritten) {
		for _, d := range v.sets {
			if positiveRe.MatchString(d.property) {
				return d.property + " can't be less than 0", nil
			}
		}
	}
	return "", nil
}

// ---- what a class sets ----

func quote(text string) string { return `"` + text + `"` }

// tailwindsRe matches the variables of filters and the like that other classes can set.
var tailwindsRe = lazyregexp.New(`var\((--tw-[\w-]+)(, ?)?\)`)

type declaration struct {
	property, value string // with the values of variables put in
	// A browser puts them in only when it has chosen this one. If it can't read it then, it
	// takes no other.
	hasVariables bool
}

// setBy returns what a class sets on its element.
func (c *checker) setBy(class string) (sets []declaration) {
	css, err := c.buildOnly([]string{class})
	if err != nil {
		return nil
	}
	nodes, err := nodesOf(css)
	if err != nil {
		return nil
	}
	v := newValues(nil)
	v.read(nodes, 0, true)
	own := map[string]string{}
	var add func(nodes []*tailwind4.TreeNode, isIn bool)
	add = func(nodes []*tailwind4.TreeNode, isIn bool) {
		for _, n := range nodes {
			switch {
			case n.Type == "decl" && isIn && strings.HasPrefix(n.Prop, "--"):
				own[n.Prop] = n.Value
			case n.Type == "decl" && isIn:
				sets = append(sets, declaration{n.Prop, n.Value, strings.Contains(n.Value, "var(")})
			case n.Type == "atrule" && n.Name != "property":
				add(n.Nodes, isIn)
			case n.Type == "rule":
				add(n.Nodes, isIn || slices.ContainsFunc(oneClassRe.FindAllStringSubmatch(n.Selector, -1), func(m []string) bool { return classfind.Unescape(m[1]) == class }))
			}
		}
	}
	add(nodes, false)
	for i, d := range sets {
		value := tailwindsRe.ReplaceAllStringFunc(d.value, func(s string) string {
			m := tailwindsRe.FindStringSubmatch(s)
			start, isKnown := c.known()[m[1]]
			if own[m[1]] == "" && (m[2] != "" || isKnown && strings.TrimSpace(start) == "") {
				return ""
			}
			return s
		})
		sets[i].value = strings.TrimSpace(resolve(value, own, v.page, c.known()))
	}
	return sets
}

// known returns the values of the variables in the project's stylesheet, and of those that
// Tailwind 3 starts with.
func (c *checker) known() map[string]string {
	if c.variables != nil {
		return c.variables
	}
	whole, err := c.tree(c.sheet)
	if err != nil {
		return nil
	}
	v := newValues(nil)
	v.read(whole, 0, true)
	for _, n := range whole {
		if n.Type == "rule" && strings.HasPrefix(n.Selector, "*") {
			for _, d := range n.Nodes {
				if strings.HasPrefix(d.Prop, "--tw-") {
					v.page[d.Prop] = d.Value
				}
			}
		}
	}
	c.variables = v.page
	return v.page
}
