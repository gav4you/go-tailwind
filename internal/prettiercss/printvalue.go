package prettiercss

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Port of src/language-css/print/comma-separated-value-group.js and
// parenthesized-value-group.js, and of the parts for values of printer-postcss.js and
// utilities/index.js.

// valuePrinter prints the value of a declaration, or the parameters of an at-rule.
type valuePrinter struct {
	in     *printer
	at     place  // what the value is in
	offset int    // where it starts in the stylesheet
	shift  int    // how many characters before that Prettier takes for the start
	css    string // the value
	isDecl bool   // it is the value of a declaration
}

func (v *value) is(kind valueKind, text string) bool {
	return v != nil && v.kind == kind && v.text == text
}

func (v *value) isWord() bool { return v.kind == wordValue || v.kind == atWordValue }

func (v *value) isAddition() bool    { return v.is(operatorValue, "+") }
func (v *value) isSubtraction() bool { return v.is(operatorValue, "-") }
func (v *value) isDivision() bool    { return v.is(operatorValue, "/") }
func (v *value) isMath() bool {
	return v.kind == operatorValue && (v.text == "*" || v.text == "/" || v.text == "+" || v.text == "-" || v.text == "%")
}

// isBehindNothing is hasEmptyRawBefore: nothing is between it and what is before it.
func (v *value) isBehindNothing() bool { return v.hasBefore && v.before == "" }

func (v *value) isParentheses() bool {
	return v.kind == parenGroup && v.open != nil && v.open.text == "(" && v.close != nil && v.close.text == ")"
}

func (v *value) isKeyValuePair() bool {
	return v.kind == commaGroup && len(v.groups) > 1 && v.groups[1].kind == colonValue
}

func (v *value) isFunction(name string) bool {
	return v.kind == functionValue && strings.ToLower(v.text) == name
}

// inFunction says whether the nearest function that v is in has the name.
func (v *value) inFunction(name string) bool {
	for v = v.parent; v != nil; v = v.parent {
		if v.kind == functionValue {
			return strings.ToLower(v.text) == name
		}
	}
	return false
}

// span is where v starts and ends in the value, and the line where it starts.
func (v *value) span() (start, end, line int) {
	if v.kind != commaGroup && v.kind != parenGroup {
		return v.index, v.end, v.line
	}
	first := true
	for _, c := range append([]*value{v.open, v.close}, v.groups...) {
		if c == nil {
			continue
		}
		s, e, l := c.span()
		if first || s < start {
			start, line = s, l
		}
		if first || e > end {
			end = e
		}
		first = false
	}
	return start, end, line
}

// place makes an offset in the value one in the stylesheet.
func (p *valuePrinter) place(i int) int {
	at := p.offset + min(i, len(p.css))
	if p.in.exact {
		for n := p.shift; n > 0 && at > 0; n-- {
			r, size := utf8.DecodeLastRuneInString(p.in.css[:at])
			at -= size
			if r > 0xffff {
				n--
			}
		}
	}
	return at
}

func (p *valuePrinter) print(v, previous *value) doc {
	switch v.kind {
	case valueRoot:
		return p.print(v.group, nil)
	case commentValue:
		text := v.source
		if p.in.exact {
			start, end := p.place(v.index), p.place(v.end)
			text = p.in.css[start:max(start, end)]
		}
		if v.inline {
			return lineSuffix(trimRight(text))
		}
		return text
	case commaGroup:
		return p.printCommaGroup(v)
	case parenGroup:
		return p.printParenGroup(v)
	case functionValue:
		space := ""
		if name := strings.ToLower(v.text); p.at.inAtRule("supports") && (name == "not" || name == "and" || name == "or") {
			space = " "
		}
		return list{v.text, space, p.print(v.group, nil)}
	case numberValue:
		return printNumber(v.text) + printUnit(v.unit)
	case wordValue:
		if hexColorRe.MatchString(v.text) {
			return strings.ToLower(v.text)
		}
		switch low := strings.ToLower(v.text); low {
		case "initial", "inherit", "unset", "revert":
			return low
		}
	case colonValue:
		if previous != nil && strings.HasSuffix(previous.text, `\`) || v.inFunction("url") {
			return group(v.text)
		}
		return group(list{v.text, line})
	case stringValue:
		return printString(v.quote + v.text + v.quote)
	case atWordValue:
		return "@" + v.text
	case selectorValue:
		if v.selector.kind == unknownSelector {
			text := trim(p.in.css[p.place(v.index):p.place(v.end)])
			if lastLineHasInlineComment(text) {
				return list{breakParent, text}
			}
			return text
		}
		return p.in.printSelector(v.selector, p.at)
	}
	return v.text
}

func (p *valuePrinter) printAll(groups []*value) list {
	docs := make(list, len(groups))
	for i, v := range groups {
		var previous *value
		if i > 0 {
			previous = groups[i-1]
		}
		docs[i] = p.print(v, previous)
	}
	return docs
}

var colorAdjusters = []string{
	"red", "green", "blue", "alpha", "a", "rgb", "hue", "h", "saturation", "s", "lightness", "l", "whiteness", "w",
	"blackness", "b", "tint", "shade", "blend", "blenda", "contrast", "hsl", "hsla", "hwb", "hwba",
}

func isInlineComment(v *value) bool { return v.kind == commentValue && v.inline }

// printCommaGroup prints what is between two commas.
func (p *valuePrinter) printCommaGroup(v *value) doc {
	prop := strings.ToLower(p.at.prop)
	isGrid := v.parent.kind == valueRoot && (prop == "grid" || strings.HasPrefix(prop, "grid-template"))
	inURL, inCalc := v.inFunction("url"), v.inFunction("calc")
	printed := p.printAll(v.groups)

	// Contents and what separates them take turns
	parts := list{""}
	add := func(d doc) { parts[len(parts)-1] = list{parts[len(parts)-1], d} }
	separate := func(d doc) { parts = append(parts, d, "") }

	inInterpolation, didBreak := false, false
	for i, node := range v.groups {
		var before, next, afterNext *value
		if i > 0 {
			before = v.groups[i-1]
		}
		if i+1 < len(v.groups) {
			next = v.groups[i+1]
		}
		if i+2 < len(v.groups) {
			afterNext = v.groups[i+2]
		}
		if isInlineComment(node) && next == nil {
			add(lineSuffix(list{" ", printed[i]}))
			continue
		}
		add(printed[i])
		if inURL {
			if next != nil && next.isAddition() || node.isAddition() {
				add(" ")
			}
			continue
		}
		// @forward "x" as y-*
		if p.at.inAtRule("forward") && node.kind == wordValue && node.text != "" && before.is(wordValue, "as") && next.is(operatorValue, "*") {
			continue
		}
		// @utility x-*
		if p.at.inAtRule("utility") && node.kind == wordValue && next.is(operatorValue, "*") {
			continue
		}
		if next == nil {
			continue
		}
		// "#{…}" of Sass, also when it goes over several strings
		if node.kind == stringValue {
			opened, closed := strings.LastIndex(node.text, "#{"), strings.LastIndex(node.text, "}")
			if opened >= 0 || closed >= 0 {
				inInterpolation = opened > closed
			}
		}
		if inInterpolation || node.kind == colonValue || next.kind == colonValue {
			continue
		}
		if node.kind == atWordValue && (node.text == "" || strings.HasSuffix(node.text, "[")) {
			continue
		}
		if next.kind == wordValue && strings.HasPrefix(next.text, "]") || node.hasBefore && node.text == "~" {
			continue
		}
		if node.kind != stringValue && strings.Contains(node.text, `\`) && next.kind != commentValue {
			continue
		}
		if before != nil && before.text != "" && strings.Index(before.text, `\`) == len(before.text)-1 && node.isDivision() {
			continue
		}
		if node.hasBefore && node.text == `\` {
			continue
		}
		// $$(style)Color
		if node.is(functionValue, "$$") && next.kind == wordValue && next.before == "" {
			continue
		}
		if node.is(wordValue, "#") || node.is(wordValue, "{") || next.is(wordValue, "}") ||
			next.is(wordValue, "{") && next.isBehindNothing() || node.is(wordValue, "}") && next.isBehindNothing() {
			continue
		}
		if node.hasBefore && node.text == "--" && next.is(wordValue, "#") {
			continue
		}
		isMath, isNextMath := node.isMath(), next.isMath()
		if (isMath && next.is(wordValue, "#") || isNextMath && node.is(wordValue, "}")) && next.isBehindNothing() {
			continue
		}
		// type(<number> +)
		if next.isAddition() && v.inFunction("type") && next.isBehindNothing() {
			continue
		}
		if before == nil && node.isDivision() {
			continue
		}
		if inCalc && (node.isAddition() || next.isAddition() || node.isSubtraction() || next.isSubtraction()) && next.isBehindNothing() {
			continue
		}

		isColorAdjuster := (node.isAddition() || node.isSubtraction()) && i == 0 &&
			(next.kind == numberValue || next.kind == wordValue && len(next.text) > 1 && next.text[0] == '#') &&
			v.parent.parent != nil && v.parent.parent.kind == functionValue &&
			slices.Contains(colorAdjusters, strings.ToLower(v.parent.parent.text)) && !next.isBehindNothing()
		isWordOrFunction := func(v *value) bool { return v != nil && (v.kind == functionValue || v.isWord()) }
		spaceBefore := isWordOrFunction(afterNext) || isWordOrFunction(node)
		spaceAfter := isWordOrFunction(next) || isWordOrFunction(before)
		if !next.is(operatorValue, "*") && !node.is(operatorValue, "*") && !inCalc && !isColorAdjuster &&
			(next.isDivision() && !spaceBefore || node.isDivision() && !spaceAfter ||
				next.isAddition() && !spaceBefore || node.isAddition() && !spaceAfter ||
				next.isSubtraction() || node.isSubtraction()) &&
			(next.isBehindNothing() || isMath && (before == nil || before.isMath())) {
			continue
		}

		if isInlineComment(node) {
			if v.parent.kind == parenGroup {
				separate(dedent(hardline))
			} else {
				separate(hardline)
			}
			continue
		}
		if p.at.atRule != nil && strings.ToLower(p.at.atRule.Name) == "namespace" {
			add(" ")
			continue
		}
		if isGrid {
			_, _, nodeLine := node.span()
			if _, _, nextLine := next.span(); nodeLine != nextLine {
				separate(hardline)
				didBreak = true
			} else {
				add(" ")
			}
			continue
		}
		if prop == "font" || strings.HasPrefix(prop, "--") {
			if next.isDivision() && next.isBehindNothing() && isPossibleFontSize(node) ||
				node.isDivision() && node.isBehindNothing() && isPossibleFontSize(before) {
				continue
			}
		}
		if isNextMath {
			add(" ")
			continue
		}
		if next.hasBefore && next.text == "..." {
			continue
		}
		if node.hasBefore && node.text == "with" && next.isParentheses() {
			parts = list{list{fill(parts), " "}}
			continue
		}
		// The comment goes to the end of the line
		if isInlineComment(next) && afterNext == nil {
			continue
		}
		if p.at.atRule == nil && node.kind == commentValue && !node.inline &&
			!slices.ContainsFunc(v.groups[:i], func(v *value) bool { return v.kind != commentValue }) {
			separate(dedent(line))
			continue
		}
		separate(line)
	}

	if slices.ContainsFunc(v.groups, isInlineComment) {
		add(breakParent)
	}
	if didBreak {
		parts = append(list{"", hardline}, parts...)
	}
	// @import url("…") projection, tv
	if len(v.groups) == 2 && v.groups[0].hasBefore && v.groups[0].text == "url" && p.at.atRule != nil && p.at.atRule.Name == "import" {
		return group(fill(parts))
	}
	return group(indent(fill(parts)))
}

func isPossibleFontSize(v *value) bool {
	if v == nil || v.kind != functionValue {
		return v != nil && v.kind == numberValue
	}
	switch name := strings.ToLower(v.text); name {
	case "var", "calc", "min", "max", "clamp":
		return true
	default:
		return strings.HasPrefix(name, "--")
	}
}

// breaksList says whether each part of a list gets a line of its own: in a declaration, if
// one of them has more than one word.
func (p *valuePrinter) breaksList(v *value) bool {
	return p.isDecl && !strings.HasPrefix(p.at.prop, "--") && v.kind == parenGroup && v.open == nil && v.parent.kind == valueRoot &&
		slices.ContainsFunc(v.groups, func(v *value) bool { return v.kind == commaGroup })
}

// printParenGroup prints a list with commas, or what is in parentheses.
func (p *valuePrinter) printParenGroup(v *value) doc {
	docs := p.printAll(v.groups)
	if v.parent.isFunction("url") && (len(v.groups) == 1 ||
		len(v.groups) > 0 && v.groups[0].kind == commaGroup && len(v.groups[0].groups) > 0 &&
			v.groups[0].groups[0].kind == wordValue && strings.HasPrefix(v.groups[0].groups[0].text, "data:")) {
		parts := list{join(",", docs)}
		if v.open != nil {
			parts = append(list{v.open.text}, parts...)
		}
		if v.close != nil {
			parts = append(parts, v.close.text)
		}
		return parts
	}

	if v.open == nil {
		for i := range docs[:max(len(docs)-1, 0)] {
			docs[i] = list{docs[i], ","}
		}
		if p.breaksList(v) {
			return indent(list{hardline, join(hardline, docs)})
		}
		first := doc("")
		if p.isDecl && v.parent.kind == valueRoot {
			first = softline
		}
		return indent(group(list{first, fill(join(line, docs))}))
	}

	parts := make(list, len(docs))
	for i, child := range v.groups {
		d := docs[i]
		if child.isKeyValuePair() && child.groups[0].kind != parenGroup && len(child.groups) > 2 && child.groups[2].kind == parenGroup {
			if c, ok := d.(*command); ok && c.contents.(*command).kind == indentDoc {
				d = group(dedent(d))
			}
		}
		if i == len(docs)-1 {
			comma := ""
			if start, _, _ := child.span(); v.parent.isFunction("var") {
				start, end := p.place(start), p.place(v.close.index)
				if start < end && strings.HasSuffix(trimRight(p.in.css[start:end]), ",") {
					comma = ","
				}
			}
			parts[i] = list{d, comma}
			continue
		}
		part := list{d, ","}
		if child.kind == commaGroup && len(child.groups) > 0 {
			if _, end, _ := child.groups[len(child.groups)-1].span(); isNextLineEmpty(p.in.css, p.place(end)) {
				part = append(part, hardline)
			}
		}
		parts[i] = part
	}

	isKey := false
	if v.parent.isKeyValuePair() {
		i := slices.Index(v.parent.groups, v)
		isKey = i+1 < len(v.parent.groups) && v.parent.groups[i+1].kind == colonValue
	}
	// @use "x" with (…)
	isConfiguration := v.isParentheses() && v.parent.kind == commaGroup &&
		!slices.ContainsFunc(v.groups, func(v *value) bool { return v.kind != commaGroup })
	if isConfiguration {
		i := slices.Index(v.parent.groups, v)
		isConfiguration = i > 0 && v.parent.groups[i-1].is(wordValue, "with")
	}

	closing := ""
	if v.close != nil {
		closing = v.close.text
	}
	d := group(list{v.open.text, indent(list{softline, join(line, parts)}), softline, lineSuffixBoundary, closing})
	d.breaks = isConfiguration
	if isConfiguration || isKey {
		return dedent(d)
	}
	return d
}
