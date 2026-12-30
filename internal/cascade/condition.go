package cascade

import (
	"slices"
	"strconv"
	"strings"
)

// This file reads what the rules in @media and @supports go by.

// condition is what has to be so for the rules in it.
type condition struct {
	is func(Screen) Is
	// widths has those of the screens where it changes.
	widths []float64
}

func always(is Is) func(Screen) Is { return func(Screen) Is { return is } }

// conditionReader reads one such as "not ((a) and (b))".
type conditionReader struct {
	text    string
	pos     int
	feature func(string) func(Screen) Is // what (…) stands for
	word    func(string) func(Screen) Is // what a word stands for, or a function as selector(…)
	widths  []float64
}

// media reads a list of media queries.
func media(text string) condition {
	var all []func(Screen) Is
	r := &conditionReader{word: func(name string) func(Screen) Is {
		switch strings.ToLower(name) {
		case "all", "screen":
			return always(Yes)
		}
		return always(No) // print and speech
	}}
	r.feature = r.mediaFeature
	for _, one := range split(text, ",") {
		r.text, r.pos = strings.TrimSpace(one), 0
		if rest, ok := cutWord(r.text, "only"); ok {
			r.text = rest
		}
		// With a type, as in "not all and (width >= 40rem)", the word is about all of it
		rest, isNot := cutWord(r.text, "not")
		if isNot = isNot && rest[0] != '('; isNot {
			r.text = rest
		}
		one := r.read()
		if isNot {
			is := one
			one = func(on Screen) Is { return is(on).not() }
		}
		all = append(all, one)
	}
	return condition{is: func(on Screen) Is {
		best := No
		for _, one := range all {
			best = max(best, one(on))
		}
		return best
	}, widths: r.widths}
}

// supports reads what @supports asks for. The answer is that of a browser from this year.
func supports(text string) condition {
	r := &conditionReader{text: strings.TrimSpace(text), word: func(string) func(Screen) Is { return always(Maybe) }}
	r.feature = func(text string) func(Screen) Is {
		prop, _, ok := strings.Cut(text, ":")
		prop = strings.ToLower(strings.TrimSpace(prop))
		switch {
		case !ok:
			return always(Maybe)
		case strings.HasPrefix(prop, "-moz-") || strings.HasPrefix(prop, "-ms-") || slices.Contains([]string{"-webkit-hyphens", "-webkit-touch-callout", "margin-trim"}, prop):
			return always(No)
		case strings.HasPrefix(prop, "-webkit-"):
			return always(Maybe)
		}
		return always(Yes)
	}
	return condition{is: r.read()}
}

// cutWord takes a word away that a text begins with.
func cutWord(text, word string) (rest string, ok bool) {
	if len(text) <= len(word) || !strings.EqualFold(text[:len(word)], word) || strings.IndexByte(" \t\r\n(", text[len(word)]) < 0 {
		return text, false
	}
	return strings.TrimSpace(text[len(word):]), true
}

func (r *conditionReader) cut(word string) bool {
	for r.pos < len(r.text) && isSpace(r.text[r.pos]) {
		r.pos++
	}
	rest, ok := cutWord(r.text[r.pos:], word)
	if ok {
		r.pos = len(r.text) - len(rest)
	}
	return ok
}

// read reads a whole one: parts with "and" or with "or" between them.
func (r *conditionReader) read() func(Screen) Is {
	left := r.one()
	for {
		switch {
		case r.cut("and"):
			a, b := left, r.one()
			left = func(on Screen) Is { return min(a(on), b(on)) }
		case r.cut("or"):
			a, b := left, r.one()
			left = func(on Screen) Is { return max(a(on), b(on)) }
		case r.pos < len(r.text):
			return always(Maybe) // there is something else
		default:
			return left
		}
	}
}

func (r *conditionReader) one() func(Screen) Is {
	if r.cut("not") {
		is := r.one()
		return func(on Screen) Is { return is(on).not() }
	}
	if r.pos == len(r.text) {
		return always(Maybe)
	}
	start := r.pos
	if r.text[r.pos] == '(' {
		end := closing(r.text, r.pos)
		inside := strings.TrimSpace(r.text[r.pos+1 : min(end, len(r.text))])
		r.pos = min(end+1, len(r.text))
		if _, isNot := cutWord(inside, "not"); isNot || strings.HasPrefix(inside, "(") {
			in := *r
			in.text, in.pos = inside, 0
			is := in.read()
			r.widths = in.widths
			return is
		}
		return r.feature(inside)
	}
	for r.pos < len(r.text) && !isSpace(r.text[r.pos]) && r.text[r.pos] != '(' {
		r.pos++
	}
	name := r.text[start:r.pos]
	if r.pos < len(r.text) && r.text[r.pos] == '(' {
		r.pos = min(closing(r.text, r.pos)+1, len(r.text))
		return always(Maybe)
	}
	return r.word(name)
}

// mediaFeature reads one such as "min-width: 640px" or "width >= 40rem".
func (r *conditionReader) mediaFeature(text string) func(Screen) Is {
	name, value, hasValue := strings.Cut(strings.ToLower(text), ":")
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	if !hasValue {
		if strings.ContainsAny(name, "<>=") {
			return r.widthRange(name)
		}
		value = "*" // it is true for anything but "none"
	}
	isOne := func(is Is, values ...string) func(Screen) Is {
		if value == "*" || slices.Contains(values, value) {
			return always(is)
		}
		return always(is.not())
	}
	switch name {
	case "min-width", "max-width", "width":
		width, ok := pixels(value)
		if !ok {
			return always(Maybe)
		}
		switch name {
		case "min-width":
			return r.atWidth(width, func(w float64) bool { return w >= width })
		case "max-width":
			return r.atWidth(width, func(w float64) bool { return w <= width })
		}
		return r.atWidth(width, func(w float64) bool { return w == width })
	case "prefers-color-scheme":
		return func(on Screen) Is {
			return isIf(value == "*" || value == "dark" && on.IsDark || value == "light" && !on.IsDark)
		}
	case "prefers-reduced-motion", "prefers-reduced-transparency", "prefers-reduced-data", "prefers-contrast":
		if value == "*" {
			return always(No)
		}
		return isOne(Yes, "no-preference")
	case "forced-colors", "inverted-colors":
		if value == "*" {
			return always(No)
		}
		return isOne(Yes, "none")
	case "hover", "any-hover":
		return isOne(Yes, "hover")
	case "pointer", "any-pointer":
		return isOne(Yes, "fine")
	case "scripting":
		return isOne(Yes, "enabled")
	case "display-mode":
		return isOne(Yes, "browser")
	}
	return always(Maybe)
}

func (r *conditionReader) atWidth(width float64, is func(float64) bool) func(Screen) Is {
	r.widths = append(r.widths, width)
	return func(on Screen) Is { return isIf(is(on.Width)) }
}

// widthRange reads "width >= 640px", "640px <= width" or "640px <= width < 1024px".
func (r *conditionReader) widthRange(text string) func(Screen) Is {
	var words []string
	for start, i := 0, 0; i <= len(text); i++ {
		if i < len(text) && strings.IndexByte("<>=", text[i]) < 0 {
			continue
		}
		if word := strings.TrimSpace(text[start:i]); word != "" {
			words = append(words, word)
		}
		if start = i + 1; i < len(text) {
			sign := text[i : i+1]
			if i+1 < len(text) && text[i+1] == '=' {
				sign, i, start = text[i:i+2], i+1, i+2
			}
			words = append(words, sign)
		}
	}
	at := slices.Index(words, "width")
	if at < 0 || len(words) != 3 && len(words) != 5 || len(words) == 5 && at != 2 {
		return always(Maybe)
	}
	compare := func(sign string, a, b float64) bool {
		switch sign {
		case "<":
			return a < b
		case "<=":
			return a <= b
		case ">":
			return a > b
		case ">=":
			return a >= b
		}
		return a == b
	}
	is := always(Yes)
	add := func(sign, value string, isFirst bool) bool {
		width, ok := pixels(value)
		if !ok {
			return false
		}
		before, one := is, r.atWidth(width, func(w float64) bool {
			if isFirst {
				return compare(sign, width, w)
			}
			return compare(sign, w, width)
		})
		is = func(on Screen) Is { return min(before(on), one(on)) }
		return true
	}
	if at > 0 && !add(words[at-1], words[at-2], true) || at+1 < len(words) && !add(words[at+1], words[at+2], false) {
		return always(Maybe)
	}
	return is
}

// pixels returns a length in pixels. In a media query rem and em are those of the browser.
func pixels(text string) (float64, bool) {
	for _, unit := range []struct {
		name string
		is   float64
	}{{"px", 1}, {"rem", 16}, {"em", 16}} {
		if number, ok := strings.CutSuffix(text, unit.name); ok {
			n, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
			return n * unit.is, err == nil
		}
	}
	return 0, text == "0"
}

// split splits a text at one of these letters, but not in brackets or quotes.
func split(text, at string) (all []string) {
	start := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\\':
			i++
		case c == '(' || c == '[' || c == '{' || c == '"' || c == '\'':
			if c == '"' || c == '\'' {
				for i++; i < len(text) && text[i] != c; i++ {
					if text[i] == '\\' {
						i++
					}
				}
				continue
			}
			i = closing(text, i)
		case strings.IndexByte(at, c) >= 0:
			all = append(all, text[start:i])
			start = i + 1
		}
	}
	return append(all, text[min(start, len(text)):])
}
