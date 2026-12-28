package upgrade

import (
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of codemods/template/is-safe-migration.ts: whether a word that could be a class name
// is one, going by the text around it.

var operators = []string{"&&", "||", "?", "===", "==", "!=", "!==", ">", ">=", "<", "<="}

var (
	attributeBefore = lazyregexp.New(`(?i)(^|.)=['"]$`)
	classBefore     = lazyregexp.New(`(?i)(:?class|className)=['"]$`)
	otherBefore     = []*lazyregexp.Regexp{
		lazyregexp.New(`addEventListener\(['"` + "`" + `]$`),
		lazyregexp.New(`wire:[^\s]*?$`),
		lazyregexp.New(`variant\s*[:=]\s*\{?['"` + "`" + `]$`),
		lazyregexp.New(`placeholder=\{?['"` + "`" + `]$`),
		lazyregexp.New(`(^|\W|\b)\$?emit\(['"` + "`" + `]$`),
	}
	variantProp       = lazyregexp.New(`variant\s*(:|=)\s*`)
	variantComparison = lazyregexp.New(`\bvariant\s*[!=]==?\s*['"` + "`" + `]$`)
)

// page is the text of a file, with the places in it where a word is not a class name.
type page struct {
	text           string
	styles, inline [][2]int
}

func newPage(text string) *page { return &page{text, styleBlocks(text), inlineStyles(text)} }

func isIn(ranges [][2]int, start, end int) bool {
	for _, r := range ranges {
		if start >= r[0] && end <= r[1] {
			return true
		}
	}
	return false
}

// isStyle reports whether a word is a property in a `<style>` or in a `style` attribute.
func (p *page) isStyle(start, end int) bool {
	after := p.text[end:min(len(p.text), end+2)]
	if start > 0 && isSpace(p.text[start-1]) && len(after) == 2 && after[0] == ':' && isSpace(after[1]) && isIn(p.styles, start, end) {
		return true
	}
	return isIn(p.inline, start, end)
}

// isClass reports whether a word is probably a class name. clear says that no other word has
// this form.
func (p *page) isClass(start, end int, clear bool) bool {
	if p.isStyle(start, end) {
		return false
	}
	if clear {
		return true
	}
	before := p.text[strings.LastIndexByte(p.text[:start], '\n')+1 : start]
	after, _, _ := strings.Cut(p.text[end:], "\n")
	if !isInString(before) || !isInString(after) {
		return false
	}
	next, last := strings.TrimSpace(after), strings.TrimSpace(before)
	if strings.HasPrefix(after, ".") || strings.HasPrefix(next, "(") {
		return false
	}
	for _, operator := range operators {
		if strings.HasPrefix(next, operator) || strings.HasSuffix(last, operator) {
			return false
		}
	}
	if attributeBefore.MatchString(before) && !classBefore.MatchString(before) {
		return false
	}
	for _, re := range otherBefore {
		if re.MatchString(before) {
			return false
		}
	}
	return !isVariantValue(before)
}

// isVariantValue reports whether a word is in the value of `variant`, whose names look like
// class names: `<Button variant={active ? "outline" : "ghost"}>`.
func isVariantValue(line string) bool {
	if variantComparison.MatchString(line) {
		return true
	}
	for _, m := range variantProp.FindAllStringSubmatchIndex(line, -1) {
		start, sign := m[1], line[m[2]:m[3]]
		if m[0] > 0 && isWordByte(line[m[0]-1]) {
			continue // another name, such as invariant
		}
		if rest := line[m[3]:]; sign == "=" && (strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, ">")) {
			continue
		}
		if isInString(line[:m[0]]) {
			continue
		}
		next := byte(0)
		if start < len(line) {
			next = line[start]
		}
		switch {
		case sign == ":":
			// A map such as `variant: { … }` has class names
			if next == '{' && isOpen(line, start+1, false) {
				continue
			}
			if isOpen(line, start, true) {
				return true
			}
		case next == '{':
			if isOpen(line, start+1, false) {
				return true
			}
		case next == '"' || next == '\'' || next == '`':
			if !strings.Contains(line[start+1:], string(next)) {
				return true
			}
		default:
			if isOpen(line, start, true) {
				return true
			}
		}
	}
	return false
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// isOpen reports whether a value that starts at start goes on to the end of the line. Only a
// closing bracket ends it, and with separators a comma or the next assignment too.
func isOpen(line string, start int, separators bool) bool {
	depth := 0
	quote := byte(0)
	for i := start; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			if depth == 0 {
				return false
			}
			depth--
		case !separators || depth > 0:
		case c == ',' || c == ';':
			return false
		case c == '=':
			before, after := byte(0), byte(0)
			if i > 0 {
				before = line[i-1]
			}
			if i+1 < len(line) {
				after = line[i+1]
			}
			if after != '=' && after != '>' && !strings.ContainsRune("=!<>", rune(before)) {
				return false
			}
		}
	}
	return true
}

// isInString reports whether the end of a line is inside of a string.
func isInString(line string) bool {
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '\\':
			i++
		case '\'', '"', '`':
			if quote == c {
				quote = 0
			} else if quote == 0 {
				quote = c
			}
		}
	}
	return quote != 0
}

func styleBlocks(text string) (ranges [][2]int) {
	offset := 0
	for {
		start := strings.Index(text[offset:], "<style")
		if start < 0 {
			return ranges
		}
		start += offset
		offset = start + 1
		if next := start + len("<style"); next >= len(text) || text[next] != '>' && !isSpace(text[next]) {
			continue
		}
		end := strings.Index(text[offset:], "</style>")
		if end < 0 {
			return ranges
		}
		ranges = append(ranges, [2]int{start, offset + end})
		offset += end + 1
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// inlineStyles finds the values of the attributes `style` and `:style`.
func inlineStyles(text string) (ranges [][2]int) {
	offset := 0
	for {
		start := strings.IndexByte(text[offset:], '<')
		if start < 0 {
			return ranges
		}
		start += offset
		end := strings.IndexByte(text[start+1:], '>')
		if end < 0 {
			return ranges
		}
		end += start + 1
		offset = end + 1
		for i := start + 1; i < end; i++ {
			if isSpace(text[i]) {
				continue
			}
			from := i
			for i < end && !isSpace(text[i]) && text[i] != '=' && text[i] != '>' && text[i] != '/' {
				i++
			}
			if name := strings.ToLower(text[from:i]); name != "style" && name != ":style" {
				continue
			}
			for i < end && isSpace(text[i]) {
				i++
			}
			if text[i] != '=' {
				continue
			}
			for i++; i < end && isSpace(text[i]); i++ {
			}
			if quote := text[i]; quote == '"' || quote == '\'' {
				last := strings.IndexByte(text[i+1:], quote)
				if last < 0 || i+1+last > end {
					break
				}
				ranges = append(ranges, [2]int{i + 1, i + 1 + last})
				i += 1 + last
			}
		}
	}
}
