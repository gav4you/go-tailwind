package setup

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// This file writes the text of the files that a project needs.

// loads is how an input CSS loads each version of Tailwind CSS.
var loads = map[int]string{
	3: "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n",
	4: "@import \"tailwindcss\";\n",
}

// inputText returns an input CSS with these styles.
func inputText(version int, styles []string) string {
	var own strings.Builder
	for i, style := range styles {
		if i > 0 {
			own.WriteString("\n")
		}
		own.WriteString(indented(style, "") + "\n")
	}
	if own.Len() == 0 {
		return loads[version]
	}
	if sign, _ := filekind.FindSign(own.String()); sign.Kind.Version() == version && sign.Kind >= filekind.Loads3 {
		return own.String() // they load it
	}
	return loads[version] + "\n" + own.String()
}

// configText returns a config for Tailwind 3 with these settings and content
// patterns. file is where it goes, and esm says that it is an ES module.
func (s *settings) configText(file string, content []string, esm bool) string {
	head := "/** @type {import('tailwindcss').Config} */\nmodule.exports = {\n"
	if esm {
		head = "/** @type {import('tailwindcss').Config} */\nexport default {\n"
	}
	patterns := listOf(content)
	var names []string
	for _, name := range s.plugins {
		if name != "line-clamp" { // Tailwind has these classes, and a warning for who uses the plugin
			names = append(names, "require('@tailwindcss/"+name+"')")
		}
	}
	plugins := strings.Join(names, ", ")
	if s.config == nil {
		return head + "  content: " + patterns + ",\n  theme: {\n    extend: {},\n  },\n  plugins: [" + plugins + "],\n}\n"
	}

	// What the script calls tailwind.colors is a file of Tailwind's package. It
	// takes the classes of the page, whatever the content is, and the plugins of
	// its address before the others.
	object := partsRe.ReplaceAllString(s.config.config.text, "require('tailwindcss/$1')")
	indent := indentIn(object)
	text := head
	object, ok := withValue(object, "content", func(string) string { return patterns })
	if !ok {
		text += indent + "content: " + patterns + ",\n"
	}
	object, ok = withValue(object, "plugins", func(own string) string { return joined(plugins, own) })
	if !ok && plugins != "" {
		text += indent + "plugins: [" + plugins + "],\n"
	}
	if own := object[1 : len(object)-1]; strings.TrimSpace(own) != "" {
		text += indented(own, indent) + "\n"
	}
	text += "}\n"
	script := s.config.config.script
	if canRead(file, text) || script == "" {
		return text
	}

	// The settings need what comes before them in the script. That can be too much
	// for a config, such as code for the page.
	script = indented(partsRe.ReplaceAllString(script, "require('tailwindcss/$1')"), "")
	whole := "const tailwind = {};\n\n" + script + "\n\n" + head + "  ...tailwind.config,\n  content: " + patterns + ",\n"
	if plugins != "" {
		whole += "  plugins: " + joined(plugins, "tailwind.config.plugins || []") + ",\n"
	}
	if whole += "}\n"; canRead(file, whole) {
		return whole
	}
	return text
}

// listOf returns a JavaScript list of these texts.
func listOf(texts []string) string { return "['" + strings.Join(texts, "', '") + "']" }

// joined returns a JavaScript list of these plugins and those in own, which is
// an expression.
func joined(plugins, own string) string {
	list, isList := strings.CutPrefix(own, "[")
	switch {
	case plugins == "":
		return own
	case !isList:
		return "[" + plugins + ", ...(" + own + ")]"
	case strings.HasPrefix(strings.TrimSpace(list), "]"):
		return "[" + plugins + list
	case strings.TrimSpace(list[:1]) == "":
		return "[" + plugins + "," + list
	}
	return "[" + plugins + ", " + list
}

var partsRe = lazyregexp.New(`\btailwind\.(colors|defaultTheme|defaultConfig|plugin|resolveConfig)\b`)

// canRead reports whether a build can read a text as the config file.
func canRead(file, text string) bool {
	_, err := tailwind.ReadConfigFile(file, func(string) ([]byte, error) { return []byte(text), nil })
	return err == nil
}

// withValue returns a JavaScript object with another value for one of its
// properties, and whether it has that property.
func withValue(object, name string, change func(value string) string) (string, bool) {
	const before = "("
	f, layout, err := jsread.ParseLayout("", before+object+")")
	if err != nil {
		return object, false
	}
	statement, _ := f.Body[0].(*jsread.ExprStmt)
	if statement == nil {
		return object, false
	}
	parsed, _ := statement.X.(*jsread.Object)
	if parsed == nil {
		return object, false
	}
	for _, p := range slices.Backward(parsed.Props) { // the last one counts
		at, ok := layout.Exprs[p.Value]
		if !ok || p.Spread || p.Name != name {
			continue
		}
		start, end := at.Start-len(before), at.End-len(before)
		value := change(object[start:end])
		if at.Key != "" {
			value = at.Key + ": " + value
		}
		return object[:start] + value + object[end:], true
	}
	return object, false
}

// indentIn returns how much further in the properties of an object are than the
// object.
func indentIn(object string) string {
	lines := strings.Split(object, "\n")
	first, last := "", lines[len(lines)-1]
	if len(lines) > 1 {
		first = lines[1]
	}
	if indent, ok := strings.CutPrefix(spaceOf(first), spaceOf(last)); ok && indent != "" {
		return indent
	}
	return "  "
}

// spaceOf returns the white space at the beginning of a line.
func spaceOf(line string) string { return line[:len(line)-len(strings.TrimLeft(line, " \t"))] }

// indented returns the lines of a text without empty ones around them, and with
// indent in place of the white space that all of them begin with. The first line
// does not count for that when something else is before the text.
func indented(text, indent string) string {
	if strings.Contains(text, "`") {
		return indent + strings.TrimSpace(text) // white space counts in a template string
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	before := text[:strings.Index(text, lines[0])]
	common, any := "", false
	if i := strings.LastIndexByte(before, '\n'); i >= 0 {
		common, any = before[i+1:], true
	}
	for _, line := range lines[1:] {
		space := spaceOf(line)
		if len(space) == len(line) {
			continue
		}
		if !any {
			common, any = space, true
		}
		for !strings.HasPrefix(space, common) {
			common = common[:len(common)-1]
		}
	}
	for i, line := range lines {
		if i > 0 {
			line = strings.TrimRight(strings.TrimPrefix(line, common), " \t")
		}
		if line != "" {
			line = indent + line
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}
