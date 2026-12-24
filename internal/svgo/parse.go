package svgo

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// parser reads XML as svgo's parser, sax, does: what is not well-formed is an
// error, but the source may end anywhere outside of the root element.
type parser struct {
	src             string // what is left of it
	open            *node  // the element that src is in, or the document
	depth, elements int
	text            strings.Builder // is not in the tree yet
	sawRoot         bool
	closedRoot      bool
	sawDoctype      bool
	entities        map[string]string // from the doctype
	inserted, size  int               // how many of them were put into src, and how long they all are
}

var errEnd = errors.New("unexpected end")

func parse(src string) (*node, error) {
	doc := &node{kind: document}
	p := parser{src: strings.TrimPrefix(src, "\ufeff"), open: doc, entities: map[string]string{}}
	if err := p.content(); err != nil && err != errEnd {
		return nil, err
	}
	if p.sawRoot && !p.closedRoot {
		return nil, errors.New("unclosed root element")
	}
	p.flush()
	return doc, nil
}

func (p *parser) content() error {
	for p.src != "" {
		i := strings.IndexAny(p.src, "<&")
		if i < 0 {
			i = len(p.src)
		}
		s := p.src[:i]
		p.src = p.src[i:]
		if (!p.sawRoot || p.closedRoot) && (strings.Trim(s, space) != "" || strings.HasPrefix(p.src, "&")) {
			return errors.New("text outside of the root element")
		}
		p.text.WriteString(s)
		var err error
		if p.take("<") {
			err = p.markup()
		} else if p.take("&") {
			err = p.textEntity()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// flush puts the text so far into the tree.
func (p *parser) flush() {
	s := p.text.String()
	p.text.Reset()
	if p.open.kind == document {
		return
	}
	if !p.open.keepsSpace() {
		s = trim(s)
	}
	if s != "" {
		p.open.add(&node{kind: text, value: s})
	}
}

const space = " \n\r\t"

func (p *parser) skipSpace() (skipped bool) {
	n := len(p.src)
	p.src = strings.TrimLeft(p.src, space)
	return len(p.src) < n
}

func (p *parser) take(s string) (ok bool) {
	p.src, ok = strings.CutPrefix(p.src, s)
	return ok
}

// expect takes s, which has to be there.
func (p *parser) expect(s string) error {
	if p.src == "" {
		return errEnd
	}
	if !p.take(s) {
		return fmt.Errorf("no %s where it has to be", s)
	}
	return nil
}

// until takes what is before end, and end.
func (p *parser) until(end string) (string, error) {
	s, rest, ok := strings.Cut(p.src, end)
	if !ok {
		return "", errEnd
	}
	p.src = rest
	return s, nil
}

// The characters at the start of a name and those that can follow. sax has none
// with more than 16 bits.
var (
	nameStart = &unicode.RangeTable{R16: []unicode.Range16{
		{':', ':', 1}, {'A', 'Z', 1}, {'_', '_', 1}, {'a', 'z', 1}, {0xc0, 0xd6, 1}, {0xd8, 0xf6, 1}, {0xf8, 0x2ff, 1}, {0x370, 0x37d, 1}, {0x37f, 0x1fff, 1},
		{0x200c, 0x200d, 1}, {0x2070, 0x218f, 1}, {0x2c00, 0x2fef, 1}, {0x3001, 0xd7ff, 1}, {0xf900, 0xfdcf, 1}, {0xfdf0, 0xfffd, 1},
	}}
	nameRest = &unicode.RangeTable{R16: []unicode.Range16{{'-', '.', 1}, {'0', '9', 1}, {0xb7, 0xb7, 1}, {0x300, 0x36f, 1}, {0x203f, 0x2040, 1}}}
)

// name takes a name, or "" if there is none.
func (p *parser) name() string {
	end := strings.IndexFunc(p.src, func(r rune) bool { return !unicode.In(r, nameStart, nameRest) })
	if end < 0 {
		end = len(p.src)
	}
	if r, _ := utf8.DecodeRuneInString(p.src); !unicode.Is(nameStart, r) {
		end = 0
	}
	s := p.src[:end]
	p.src = p.src[end:]
	return s
}

// markup reads what follows a "<".
func (p *parser) markup() error {
	p.skipSpace()
	switch {
	case p.src == "":
		return errEnd
	case p.take("!"):
		return p.declaration()
	case p.take("?"):
		return p.instruction()
	case !p.take("/"):
		return p.startTag()
	}
	p.skipSpace()
	name := p.name()
	p.skipSpace()
	if err := p.expect(">"); err != nil {
		return err
	}
	if p.open.name != name || name == "" {
		return fmt.Errorf("unexpected end of %q", name)
	}
	p.flush()
	p.close()
	return nil
}

func (p *parser) startTag() error {
	n := &node{kind: element, name: p.name(), parent: p.open}
	if n.name == "" {
		return errors.New("unencoded <")
	}
	for {
		spaced := p.skipSpace()
		if p.src == "" {
			return errEnd
		}
		if p.src[0] == '>' || p.src[0] == '/' {
			break
		}
		if !spaced {
			return errors.New("no white space before an attribute")
		}
		if err := p.attribute(n); err != nil {
			return err
		}
		if len(n.attrs) > maxAttrs {
			return errTooMuch
		}
	}
	empty := p.take("/")
	if err := p.expect(">"); err != nil {
		return err
	}
	if !n.bound(n.name) || slices.ContainsFunc(n.attrs, func(a attr) bool { return !n.bound(a.name) }) {
		return errors.New("unbound namespace prefix")
	}
	p.depth++
	p.elements++
	if p.depth > maxDepth || p.elements > maxElements {
		return errTooMuch
	}
	p.flush()
	p.open.add(n)
	p.open = n
	p.sawRoot = true
	if empty {
		p.close()
	}
	return nil
}

// close goes from the open element to the one around it.
func (p *parser) close() {
	p.depth--
	p.open = p.open.parent
	p.closedRoot = p.closedRoot || p.open.kind == document
}

// bound says whether the prefix of a name stands for a namespace.
func (n *node) bound(name string) bool {
	prefix, _, ok := strings.Cut(name, ":")
	if !ok || prefix == "" || prefix == "xml" || prefix == "xmlns" {
		return true
	}
	for ; n != nil; n = n.parent {
		if v, ok := n.lookup("xmlns:" + prefix); ok {
			return v != ""
		}
	}
	return false
}

func (p *parser) attribute(n *node) error {
	name := p.name()
	if name == "" && p.src != "" {
		return errors.New("invalid attribute name")
	}
	p.skipSpace()
	if err := p.expect("="); err != nil {
		return err
	}
	p.skipSpace()
	quote := `"`
	if p.take("'") {
		quote = "'"
	} else if err := p.expect(quote); err != nil {
		return err
	}
	var value strings.Builder
	for {
		i := strings.IndexAny(p.src, quote+"&")
		if i < 0 {
			return errEnd
		}
		value.WriteString(p.src[:i])
		p.src = p.src[i:]
		if p.take(quote) {
			break
		}
		p.src = p.src[1:]
		_, s, err := p.entity()
		if err != nil {
			return err
		}
		value.WriteString(s)
	}
	n.set(name, value.String())
	if name == "xmlns:xml" && value.String() != "http://www.w3.org/XML/1998/namespace" || name == "xmlns:xmlns" && value.String() != "http://www.w3.org/2000/xmlns/" {
		return fmt.Errorf("%s has a value of its own", name)
	}
	return nil
}

// entity takes the rest of an entity after the "&", and gives what it stands for.
func (p *parser) entity() (name, value string, err error) {
	for i, r := range p.src {
		if r == ';' {
			name = p.src[:i]
			p.src = p.src[i+1:]
			value, err = p.expand(name)
			if p.size += len(value); p.size > maxSize {
				err = errTooMuch
			}
			return name, value, err
		}
		if r != '#' && !unicode.Is(nameStart, r) && (i == 0 || !unicode.Is(nameRest, r)) {
			return "", "", errors.New("invalid character in the name of an entity")
		}
	}
	return "", "", errEnd
}

func (p *parser) expand(name string) (string, error) {
	lower := strings.ToLower(name)
	for _, name := range []string{name, lower} {
		for _, known := range []map[string]string{p.entities, data().Entities} {
			if s, ok := known[name]; ok {
				return s, nil
			}
		}
	}
	base := 10
	digits, ok := strings.CutPrefix(lower, "#")
	if ok && strings.HasPrefix(digits, "x") {
		digits, base = digits[1:], 16
	}
	n, err := strconv.ParseInt(strings.TrimLeft(digits, "0"), base, 32)
	if !ok || err != nil || !utf8.ValidRune(rune(n)) {
		return "", fmt.Errorf("invalid entity %q", name)
	}
	return string(rune(n)), nil
}

// textEntity reads an entity in text. The ones that sax doesn't know by this
// name become a part of the source: &#60; starts a tag.
func (p *parser) textEntity() error {
	name, value, err := p.entity()
	if err != nil {
		return err
	}
	if data().Entities[name] != "" || value == "&"+name+";" || !strings.ContainsAny(value, "<&") {
		p.text.WriteString(value)
		return nil
	}
	if p.inserted++; p.inserted > maxInserted {
		return errTooMuch
	}
	p.src = value + p.src
	return nil
}

// instruction reads what follows a "<?".
func (p *parser) instruction() error {
	i := strings.IndexAny(p.src, "?"+space)
	if i < 0 {
		return errEnd
	}
	n := &node{kind: instruction, name: p.src[:i]}
	p.src = p.src[i:]
	p.skipSpace()
	for i := 0; ; i += 2 {
		next := strings.IndexByte(p.src[min(i, len(p.src)):], '?')
		if next < 0 {
			return errEnd
		}
		i += next
		if strings.HasPrefix(p.src[i:], "?>") { // but not the second "?" of "??>"
			n.value = p.src[:i]
			p.src = p.src[i+2:]
			p.flush()
			p.open.add(n)
			return nil
		}
	}
}

// declaration reads what follows a "<!".
func (p *parser) declaration() error {
	const cdataStart, doctypeStart = "[CDATA[", "DOCTYPE"
	start := p.src[:min(len(p.src), len(cdataStart))]
	switch {
	case p.take("--"):
		s, err := p.until("--")
		if err != nil {
			return err
		}
		if s != "" {
			p.flush()
			p.open.add(&node{kind: comment, value: trim(s)})
		}
		return p.expect(">")
	case strings.EqualFold(start, cdataStart):
		p.src = p.src[len(cdataStart):]
		s, err := p.until("]]>")
		if err != nil {
			return err
		}
		p.flush()
		if s != "" {
			p.open.add(&node{kind: cdata, value: s})
		}
		return nil
	case strings.EqualFold(start, doctypeStart):
		p.src = p.src[len(doctypeStart):]
		return p.docType()
	}
	// Anything else is passed over, and after a quote there is no end.
	i := strings.IndexAny(p.src, `>"'`)
	if i < 0 || p.src[i] != '>' {
		return errEnd
	}
	p.src = p.src[i+1:]
	p.flush()
	return nil
}

var entityDeclaration = lazyregexp.New(`<!ENTITY` + spaceRE + `+(` + notSpaceRE + `+)` + spaceRE + `+(?:'([^']+)'|"([^"]+)")` + spaceRE + `*>`)

func (p *parser) docType() error {
	if p.sawDoctype || p.sawRoot {
		return errors.New("doctype in the wrong place")
	}
	p.sawDoctype = true
	src := p.src
	for inSubset := false; ; {
		i := strings.IndexAny(p.src, `>[]"'`)
		if i < 0 {
			return errEnd
		}
		c := p.src[i]
		p.src = p.src[i+1:]
		switch {
		case c == '[' || c == ']':
			inSubset = c == '['
		case c != '>':
			if _, err := p.until(string(c)); err != nil {
				return err
			}
		case !inSubset:
			s := src[:len(src)-len(p.src)-1]
			p.open.add(&node{kind: doctype, value: s})
			// svgo looks for them in the whole file.
			if i := strings.IndexByte(s, '['); i >= 0 {
				for _, m := range entityDeclaration.FindAllStringSubmatch(src[i:], -1) {
					p.entities[m[1]] = m[2] + m[3]
				}
			}
			return nil
		}
	}
}
