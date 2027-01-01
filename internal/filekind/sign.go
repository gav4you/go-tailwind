package filekind

import "strings"

// This file finds out which version of Tailwind CSS a stylesheet is written for.

// Sign is what tells the version of Tailwind CSS that a stylesheet is written
// for.
type Sign struct {
	Kind Kind
	Text string // as in signs, or with an option
	At   int    // where in the stylesheet it is
	File string // the stylesheet
}

func (s Sign) String() string {
	text := s.Text
	if strings.HasSuffix(text, "(") {
		text += ")"
	}
	return s.File + " has " + text
}

// Kind says how much a sign counts: in a stylesheet the highest one does.
type Kind int

const (
	NoSign Kind = iota
	// What both versions have to use the utilities and the theme in other rules.
	Uses
	// A layer that Tailwind 3 takes for its own, and stops at because there is no
	// @tailwind rule for it. To Tailwind 4 it is like any other layer.
	Stops3
	// The utilities, which both versions load, or a file in url(…). With the
	// utilities, such a layer is more likely a mistake in a stylesheet for
	// Tailwind 3. The file can have the rule, and only Tailwind 3 reads it.
	Either
	// What only Tailwind 4 has. Tailwind 3 leaves it as it is, and there are
	// stylesheets for Tailwind 3 with one.
	Uses4
	// The base styles and the theme of Tailwind 3. Tailwind 4 knows neither by
	// these names, so it would make a stylesheet without them.
	Loads3
	// The base styles and the theme of Tailwind 4. Tailwind 3 cannot find them.
	Loads4
)

var signs = map[string]Kind{
	"--alpha(":        Uses4,
	"--spacing(":      Uses4,
	"--theme(":        Uses4,
	"@custom-variant": Uses4,
	"@plugin":         Uses4,
	"@reference":      Uses4,
	"@source":         Uses4,
	"@theme":          Uses4,
	"@utility":        Uses4,
	"@variant":        Uses4,

	"@apply":      Uses,
	"@config":     Uses,
	"@responsive": Uses,
	"@screen":     Uses,
	"@variants":   Uses,
	"screen(":     Uses,
	"theme(":      Uses,

	"@tailwind utilities":             Either,
	`@import "tailwindcss/utilities"`: Either,

	"@tailwind base":                   Loads3,
	"@tailwind components":             Loads3,
	"@tailwind preflight":              Loads3,
	"@tailwind screens":                Loads3,
	"@tailwind variants":               Loads3,
	`@import "tailwindcss/base"`:       Loads3,
	`@import "tailwindcss/components"`: Loads3,
	`@import "tailwindcss/screens"`:    Loads3,
	`@import "tailwindcss/tailwind"`:   Loads3,
	`@import "tailwindcss/variants"`:   Loads3,

	`@import "tailwindcss"`:           Loads4,
	`@import "tailwindcss/index"`:     Loads4,
	`@import "tailwindcss/preflight"`: Loads4,
	`@import "tailwindcss/theme"`:     Loads4,
}

// Version returns the version that a sign stands for, or 0 if other things in the
// project can tell more.
func (k Kind) Version() int {
	switch k {
	case Loads3:
		return 3
	case Uses4, Loads4:
		return 4
	}
	return 0
}

// FindSign returns the sign that counts in a stylesheet, and the names of the
// stylesheets that it imports. The stylesheet can have mistakes, as while one
// is being edited.
func FindSign(css string) (best Sign, imports []string) {
	var inside Sign // the @import or @tailwind that a token is in
	for at, end := 0, 0; at < len(css); at = end {
		end = tokenEnd(css, at)
		s := Sign{Text: css[at:end], At: at}
		switch s.Text {
		case "@import", "@tailwind":
			name, after := nextToken(css, end)
			if id := strings.Trim(name, `"'`); id != name {
				imports = append(imports, id)
				name = `"` + strings.TrimSuffix(id, ".css") + `"`
			}
			s.Text += " " + name
			s.Kind = signs[s.Text]
			if strings.HasPrefix(name, `"go4wind/`) { // all that it has itself is for Tailwind 4
				s.Kind = Uses4
			}
			if address, ok := strings.CutPrefix(name, "url("); ok {
				if address == "" { // it is in quotes
					address, _ = nextToken(css, after)
				}
				if !IsOnWeb(strings.TrimLeft(address, "\"' \t\r\n\f")) {
					s.Kind = Either
				}
			}
			inside = s
		case "source(", "prefix(":
			if inside.Text != "" {
				s = Sign{Kind: Uses4, Text: inside.Text + " " + s.Text, At: inside.At}
			}
		case "@layer":
			if name := layerOf3(css, end, "{;}"); name != "" {
				s = Sign{Kind: Stops3, Text: "@layer " + name + " without @tailwind " + name, At: at}
			}
		case "layer(", "layer", "important":
			if inside.Text == `@import "tailwindcss/utilities"` {
				// Both versions have this stylesheet, but Tailwind 3 leaves such an import
				// as it is. Tailwind's upgrade tool writes one with layer(…).
				s = Sign{Kind: Uses4, Text: inside.Text + " " + s.Text, At: inside.At}
			} else if file, ok := strings.CutPrefix(inside.Text, `@import "`); ok && !IsOnWeb(file) && s.Text == "layer(" {
				if name := layerOf3(css, end, ")"); name != "" {
					s = Sign{Kind: Stops3, Text: "layer(" + name + ") without @tailwind " + name, At: at}
				}
			}
		case ";", "{", "}":
			inside = Sign{}
		default:
			s.Kind = signs[s.Text]
		}
		if s.Kind > best.Kind {
			best = s
		}
	}
	return best, imports
}

// HasRules3 reports whether a stylesheet has a rule `@tailwind …`, or an `@import` that
// Tailwind 3 turns into one. A comment or a string that names such a rule is none. PostCSS
// has read the stylesheet, so a string ends at its quote, also in another line.
func HasRules3(css string) bool {
	if !strings.Contains(css, "@tailwind") && !strings.Contains(css, "tailwindcss/") {
		return false
	}
	for at, end := 0, 0; at < len(css); at = end {
		if css[at] == '"' || css[at] == '\'' {
			end = quoteEnd(css, at)
			continue
		}
		end = tokenEnd(css, at)
		switch css[at:end] {
		case "@tailwind":
			return true
		case "@import":
			name, _ := nextToken(css, end)
			if kind := signs[`@import "`+strings.Trim(name, `"'`)+`"`]; kind == Loads3 || kind == Either {
				return true
			}
		}
	}
	return false
}

// layerOf3 returns the name of the layer at css[i:] if Tailwind 3 takes it for its
// own. One of the characters in next has to follow: Tailwind 3 leaves lists of
// layers alone, and layers in a layer.
func layerOf3(css string, i int, next string) string {
	name, end := nextToken(css, i)
	if token, _ := nextToken(css, end); strings.Contains(next, token) {
		switch name {
		case "base", "components", "utilities":
			return name
		}
	}
	return ""
}

// IsOnWeb reports whether an import has an address, not the name of a file. Both
// versions leave it as it is.
func IsOnWeb(name string) bool {
	return strings.Contains(name, ":") || strings.HasPrefix(name, "//")
}

// nextToken returns the first token in css[i:] that is not white space or a
// comment, or "", and where it ends.
func nextToken(css string, i int) (token string, end int) {
	for i < len(css) {
		end := tokenEnd(css, i)
		if token := css[i:end]; strings.TrimSpace(token) != "" && !strings.HasPrefix(token, "/*") {
			return token, end
		}
		i = end
	}
	return "", i
}

// tokenEnd returns where the token at css[i:] ends. That is a comment, a string,
// an escaped character, an address in url(…), a name with the "@" before it and
// the "(" after it, or any other character.
func tokenEnd(css string, i int) int {
	rest := css[i:]
	first := rest[0]
	switch {
	case strings.HasPrefix(rest, "/*"):
		if n := strings.Index(rest[2:], "*/"); n >= 0 {
			return i + n + 4
		}
		return len(css)
	case first == '"' || first == '\'':
		for n := 1; n < len(rest); n++ {
			switch rest[n] {
			case first:
				return i + n + 1
			case '\n': // the string has no end
				return i + n
			case '\\':
				n++
			}
		}
		return len(css)
	case first == '\\':
		return min(i+2, len(css))
	}
	n := 1
	for n < len(rest) && (first == '@' || isNameByte(first)) && isNameByte(rest[n]) {
		n++
	}
	if n < len(rest) && rest[n] == '(' && isNameByte(first) {
		n++
	}
	if rest[:n] == "url(" {
		address := strings.TrimLeft(rest[n:], " \t\r\n\f")
		if address != "" && address[0] != '"' && address[0] != '\'' {
			if end := strings.IndexByte(address, ')'); end >= 0 {
				return len(css) - len(address) + end + 1
			}
		}
	}
	return i + n
}

// quoteEnd returns the end of the string at css[i:], which can have line breaks.
func quoteEnd(css string, i int) int {
	for n := i + 1; n < len(css); n++ {
		switch css[n] {
		case css[i]:
			return n + 1
		case '\\':
			n++
		}
	}
	return len(css)
}

func isNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
