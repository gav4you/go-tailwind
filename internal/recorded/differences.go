package recorded

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
)

// OwnTests is the name of the suites with the stylesheets of Tailwind's tests.
const OwnTests = "Stylesheets in Tailwind's own tests"

// A Difference is one thing in a build that is not as in Tailwind's.
type Difference struct {
	// Rule is the selector with the at-rules around it. It is empty when the
	// difference is not in a rule: one of the two has an error, or only the
	// space between rules is not the same.
	Rule string `json:",omitempty"`
	// Class is the class name that the rule is for, in a list of class names.
	Class string `json:",omitempty"`
	// Want and Got are what is in the rule, without what both have. They are
	// "" when there is no such rule, and the same when it is in another place.
	Want, Got string
}

// Moved reports whether the rule is the same, but in another place.
func (d Difference) Moved() bool { return d.Rule != "" && d.Want == d.Got }

// Short returns Want and Got on one line each. Of long ones it is the part
// around the first thing that differs.
func (d Difference) Short() (want, got string) {
	const before, most = 60, 300
	w, g := []rune(strings.Join(strings.Fields(d.Want), " ")), []rune(strings.Join(strings.Fields(d.Got), " "))
	at := 0
	for at < min(len(w), len(g)) && w[at] == g[at] {
		at++
	}
	show := func(s []rune) string {
		if len(s) == 0 {
			return "no such rule"
		}
		from := 0
		if len(s) > most && !d.Moved() {
			from = min(max(at-before, 0), len(s)-1)
		}
		text := string(s[from:min(from+most, len(s))])
		if from > 0 {
			text = "…" + text
		}
		if from+most < len(s) {
			text += "…"
		}
		return text
	}
	return show(w), show(g)
}

// String shows the difference in a few lines.
func (d Difference) String() string {
	where := ""
	if d.Rule != "" {
		where = d.Rule + "\n"
	}
	if d.Moved() {
		return where + "  the same, but in another place"
	}
	want, got := d.Short()
	return fmt.Sprintf("%s  Tailwind: %s\n  engine:   %s", where, want, got)
}

// compare lists the differences between two stylesheets, which are not the same.
func compare(want, got string, classes []string) (out []Difference) {
	known := make(map[string]bool, len(classes))
	for _, c := range classes {
		known[c] = true
	}
	add := func(key, want, got string) {
		out = append(out, Difference{Rule: key, Class: classOf(key, known), Want: want, Got: got})
	}
	body := func(b cssdiff.Block) string {
		if b.Body == "" {
			return "nothing in it"
		}
		return b.Body
	}

	r := cssdiff.Compare(want, got)
	for _, b := range r.Missing {
		add(b.Key, body(b), "")
	}
	for _, b := range r.Extra {
		add(b.Key, "", body(b))
	}
	for _, b := range r.Changed {
		w, g := onlyChanged(b[0].Body, b[1].Body)
		add(b[0].Key, w, g)
	}
	for _, b := range r.Misordered {
		add(b.Key, body(b), body(b))
	}
	if len(out) == 0 {
		w, g := firstLine(want, got)
		out = []Difference{{Want: strconv.Quote(w), Got: strconv.Quote(g)}}
	}
	return out
}

// onlyChanged returns the declarations that are not in both rules. When the
// rules have the same ones in another order, it returns all.
func onlyChanged(want, got string) (w, g string) {
	const end = ";\n" // as package cssdiff writes them
	a, b := strings.Split(want, end), strings.Split(got, end)
	without := func(list, other []string) (out []string) {
		n := map[string]int{}
		for _, d := range other {
			n[d]++
		}
		for _, d := range list {
			if n[d]--; n[d] < 0 {
				out = append(out, d)
			}
		}
		return out
	}
	x, y := without(a, b), without(b, a)
	if len(x)+len(y) == 0 {
		x, y = a, b
	}
	show := func(list []string) string {
		if len(list) == 0 {
			return "nothing more"
		}
		return strings.Join(list, "; ")
	}
	return show(x), show(y)
}

// firstLine returns the first lines that are not the same.
func firstLine(want, got string) (w, g string) {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; ; i++ {
		if i >= len(a) || i >= len(b) || a[i] != b[i] {
			line := func(lines []string) string {
				if i < len(lines) {
					return lines[i]
				}
				return ""
			}
			return line(a), line(b)
		}
	}
}

// classOf returns the longest of the classes that a selector has, or "".
func classOf(selector string, classes map[string]bool) (class string) {
	if len(classes) == 0 {
		return ""
	}
	for i := 0; i < len(selector); i++ {
		switch selector[i] {
		case '\\':
			i++
		case '.':
			name := unescape(selector[i+1:])
			if classes[name] && len(name) > len(class) {
				class = name
			}
		}
	}
	return class
}

// unescape returns the CSS identifier at the start of s, without its escapes.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			i++
			n := i
			for n < len(s) && n < i+6 && isHex(s[n]) {
				n++
			}
			if n == i {
				b.WriteByte(s[i])
				continue
			}
			code, _ := strconv.ParseUint(s[i:n], 16, 32)
			b.WriteRune(rune(code))
			i = n - 1
			if n < len(s) && s[n] == ' ' {
				i = n
			}
		case c == '-' || c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z':
			b.WriteByte(c)
		default:
			return b.String()
		}
	}
	return b.String()
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// quote writes a JavaScript string.
func quote(s string) string {
	b, _ := json.Marshal(s) // a string can always be written
	return string(b)
}
