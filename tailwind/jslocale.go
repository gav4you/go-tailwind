package tailwind

// What JavaScript does with texts and numbers by the rules of a language, see internal/jslang.

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jslang"
	"github.com/gav4you/go4wind/internal/jsread"
)

// newIntl makes what is here of Intl.
func newIntl() *jsHost {
	return &jsHost{name: "Intl", props: NewObj(
		"Collator", &jsNative{name: "Collator", partly: true, call: newCollator, make: newCollator},
		"NumberFormat", &jsNative{name: "NumberFormat", partly: true, call: newNumberFormat, make: newNumberFormat},
	)}
}

// newNumberFormat is new Intl.NumberFormat(languages, options).
func newNumberFormat(c *jsCall) any {
	format := c.numberFormat("Intl.NumberFormat")
	return &jsHost{name: "a NumberFormat of Intl", props: NewObj("format", &jsNative{name: "format", partly: true, call: func(c *jsCall) any {
		x := c.arg(0)
		if s, ok := x.(string); ok && !jslang.FitsNumber(s) || jsTypeof(x) == "bigint" {
			c.m.unsupported(c.at, "Intl.NumberFormat.format() of a number with so many digits")
		}
		return format(c.m.num(c.at, x))
	}})}
}

// numberFormat reads the languages and the options for a number.
func (c *jsCall) numberFormat(name string) func(x float64) string {
	if tag := c.language(name, 0); !jslang.PlainNumbers(tag) {
		c.m.unsupported(c.at, name+"() for the language "+strconv.Quote(tag))
	}
	if c.arg(1) == nil {
		return jslang.Number
	} else if c.arg(1) == (jsread.Null{}) {
		c.m.fail(c.at, "%s() can't take null as the options", name)
	}
	f, err := jslang.NewNumberFormat(func(name string) any {
		v := c.m.property(c.arg(1), name, c.at)
		if v != nil && strings.HasSuffix(name, "Digits") {
			return c.m.num(c.at, v)
		}
		return v
	})
	if no := jslang.Unsupported(""); errors.As(err, &no) {
		c.m.unsupported(c.at, name+"() with this "+string(no))
	} else if err != nil {
		c.m.fail(c.at, "%v", err)
	}
	return f.Format
}

// ofIntl reports whether v is an object of a class of Intl.
func ofIntl(v any, class string) bool {
	h, ok := v.(*jsHost)
	return ok && h.name == "a "+class+" of Intl"
}

// newCollator is new Intl.Collator(languages, options).
func newCollator(c *jsCall) any {
	languages, options := c.arg(0), c.arg(1)
	c.collation("Intl.Collator", 0)
	return &jsHost{name: "a Collator of Intl", props: NewObj("compare", &jsNative{name: "compare", partly: true, call: func(c *jsCall) any {
		order := &jsCall{name: "compare", m: c.m, at: c.at, args: []any{languages, options}}
		return c.inOrder("Intl.Collator.compare", c.str(0), c.str(1), order.collation("Intl.Collator", 0))
	}})}
}

// language is the one that a function gets as its argument i, as in 'de' or ['de', 'en'], or
// else the system's.
func (c *jsCall) language(name string, i int) string {
	v := c.arg(i)
	if l, ok := listOf(v); ok {
		v = nil
		if len(l) > 0 {
			v = l[0]
		}
	}
	if v == nil {
		return jslang.Default()
	}
	tag, ok := v.(string)
	if !ok || tag == "" {
		c.m.unsupported(c.at, name+"() for this language")
	}
	return tag
}

func (c *jsCall) plainLanguage(name string, i int) {
	if tag := c.language(name, i); !jslang.Plain(tag) {
		c.m.unsupported(c.at, name+"() for the language "+strconv.Quote(tag))
	}
}

// localeCompare is a.localeCompare(b, languages, options).
func (c *jsCall) localeCompare() any {
	return c.inOrder(".localeCompare", c.this.(string), c.str(0), c.collation(".localeCompare", 1))
}

// collation reads the languages, which are argument i, and the options for the order of texts.
func (c *jsCall) collation(name string, i int) jslang.Options {
	c.plainLanguage(name, i)
	option := func(key string, known ...string) string {
		if c.arg(i+1) == nil {
			return ""
		}
		v := c.m.property(c.arg(i+1), key, c.at)
		switch {
		case v == nil:
			return ""
		case known == nil:
			return strconv.FormatBool(truthy(v))
		}
		s := c.m.str(c.at, v)
		if !slices.Contains(known, s) {
			c.m.unsupported(c.at, name+"() with this "+key)
		}
		return s
	}
	option("usage", "sort")
	return jslang.Options{
		Numeric:           option("numeric") == "true",
		CaseFirst:         option("caseFirst", "false", "lower", "upper"),
		Sensitivity:       option("sensitivity", "base", "accent", "case", "variant"),
		IgnorePunctuation: option("ignorePunctuation") == "true",
	}
}

// inOrder says which of two texts comes first.
func (c *jsCall) inOrder(name, a, b string, o jslang.Options) any {
	c.m.run.steps += len(a) + len(b)
	c.m.grow(c.at, len(a)+len(b), 0)
	order, ok := jslang.Compare(a, b, o)
	if !ok {
		c.m.unsupported(c.at, name+"() of a text with other letters than a to z")
	}
	return float64(order)
}

// inLanguage is s.toLocaleLowerCase(languages) or s.toLocaleUpperCase(languages).
func (c *jsCall) inLanguage(name string) any {
	s := c.this.(string)
	c.plainLanguage("."+name, 0)
	if strings.ContainsFunc(s, func(r rune) bool { return r >= 0x80 }) {
		c.m.unsupported(c.at, "."+name+"() of a text with other letters than a to z")
	}
	c.m.grow(c.at, len(s), len(s))
	if name == "toLocaleLowerCase" {
		return strings.ToLower(s)
	}
	return strings.ToUpper(s)
}

// localeNumber is x.toLocaleString(languages, options).
func (c *jsCall) localeNumber() any {
	return c.numberFormat(".toLocaleString")(c.this.(float64))
}
