package intellisense

import (
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
)

// Reference is where a stylesheet uses a value of the theme: theme(colors.red.500),
// --theme(--color-red-500) or var(--color-red-500).
type Reference struct {
	Function string // theme, --theme or var
	Path     string
	// Start and End are the place of the path, and Open and Close that of the brackets
	Start, End  int
	Open, Close int
	Fallback    bool // there is a second argument
}

// References returns those in the stylesheets of the document.
func (d *Document) References() (all []Reference) {
	for _, sheet := range d.Sheets() {
		for i := sheet.Start; i < sheet.End; i++ {
			if sheet.Text[i] != '(' {
				continue
			}
			if name := referring(sheet.Text[:i]); name != "" && !isThemeOption(sheet.Text[:i]) {
				if r, ok := referenceAt(sheet.Text[:sheet.End], name, i); ok {
					all = append(all, r)
				}
			}
		}
	}
	return all
}

// referring returns the function that a text ends with if it is one for the theme.
func referring(text string) string {
	for _, name := range []string{"--theme", "theme", "var"} {
		if rest, ok := strings.CutSuffix(text, name); ok {
			if rest == "" {
				return name
			}
			switch c := rest[len(rest)-1]; {
			case strings.IndexByte("-$%#.@_", c) >= 0, name[0] != '-' && isLetterOrDigit(c), c >= 0x80:
				return ""
			}
			return name
		}
	}
	return ""
}

func isLetterOrDigit(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// isThemeOption reports whether a text that ends with theme is in an import, as in
// @import "tailwindcss" theme(static).
func isThemeOption(text string) bool {
	i := strings.LastIndexAny(text, "\n;()")
	return strings.Contains(text[i+1:], "@import")
}

// referenceAt reads the arguments of a function whose bracket is at open.
func referenceAt(text, name string, open int) (r Reference, ok bool) {
	r = Reference{Function: name, Open: open, Start: open + 1}
	slash := -1
	depth := 0
	for i := open; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\\':
			i++
		case (c == '"' || c == '\'') && r.End == 0:
			i = skipLineString(text, i) - 1
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth--; depth == 0 {
				r.Close, ok = i, true
				if r.End == 0 {
					r.End = i
				}
				if slash > 0 {
					r.End = slash
				}
				r.trim(text)
				return r, r.Start < r.End
			}
		case c == ',' && depth == 1 && r.End == 0:
			r.End, r.Fallback = i, true
		case c == '/' && depth == 1 && r.End == 0 && slash < 0:
			slash = i
		case c == '{' || c == '}' || c == ';':
			return r, false
		}
	}
	return r, false
}

// trim leaves the spaces and quotes out, and what follows the path in them: "colors.red.500 / 50%".
func (r *Reference) trim(text string) {
	path := strings.Trim(text[r.Start:r.End], " \t\r\n\f\"'")
	r.Start += strings.Index(text[r.Start:r.End], path)
	if i := slashIn(path); i >= 0 {
		path = path[:i]
	}
	if r.Function == "--theme" {
		path = strings.TrimSuffix(strings.TrimRight(path, " "), " inline")
	}
	r.Path = strings.TrimRight(path, " \t\r\n\f\"'")
	r.End = r.Start + len(r.Path)
}

// slashIn returns the place of a slash outside of brackets, or -1.
func slashIn(path string) int {
	depth := 0
	for i := range len(path) {
		switch path[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '/':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// ThemeValue returns the value that a reference stands for, without an opacity after it. ok
// is false when the theme has none.
func (s *System) ThemeValue(r Reference) (value string, ok bool) {
	if s.three != nil {
		if r.Function != "theme" {
			return "", false
		}
		value, err := s.three.ThemeValue(r.Path)
		return value, err == nil
	}
	return s.four.ThemeValue(r.Path)
}

// themeColor is the color that a value of the theme is, if it is one.
func (s *System) themeColor(r Reference) (c culori.Color, ok bool) {
	if value, ok := s.ThemeValue(r); ok {
		return ReadColor(value)
	}
	return c, false
}
