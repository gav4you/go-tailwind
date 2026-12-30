// Package cascade works out what a stylesheet says about an element of a page, as a browser
// does it: which rules are for the element, which of them wins, what it inherits, and what the
// variables stand for.
//
// A page can be known only in part. A template chooses a class, or a component adds one. So
// each answer can also be that it isn't known.
package cascade

// Is says whether something is so.
type Is int8

const (
	No Is = iota
	Maybe
	Yes
)

func isIf(is bool) Is {
	if is {
		return Yes
	}
	return No
}

func (a Is) not() Is { return Yes - a }

// Element is an element of a page.
type Element struct {
	Tag     string   // in small letters, or "" if it isn't known
	Around  *Element // the one that it is in, or nil
	Before  *Element // the last one before it in the same one, or nil
	Classes []string // those that it has
	Perhaps []string // those that it has under a condition
	IsOpen  bool     // it can have other classes and attributes than these
	// Without has classes and names of attributes that no element with IsOpen has.
	Without map[string]bool
	Attrs   map[string]Attr
}

// Attr is an attribute of an element.
type Attr struct {
	Value  string
	Is     Is   // whether it is there
	IsOpen bool // the value isn't known
}

func (e *Element) class(name string) Is {
	for _, own := range e.Classes {
		if own == name {
			return Yes
		}
	}
	for _, own := range e.Perhaps {
		if own == name {
			return Maybe
		}
	}
	if e.IsOpen && !e.Without[name] {
		return Maybe
	}
	return No
}

func (e *Element) attr(name string) Attr {
	a, ok := e.Attrs[name]
	if !ok && e.IsOpen && !e.Without[name] {
		return Attr{Is: Maybe, IsOpen: true}
	}
	return a
}

// has reports whether an attribute is there.
func (e *Element) has(name string) Is { return e.attr(name).Is }

// isTag reports whether it is one of these.
func (e *Element) isTag(names ...string) Is {
	if e.Tag == "" {
		return Maybe
	}
	for _, name := range names {
		if e.Tag == name {
			return Yes
		}
	}
	return No
}

// Screen is what the rules in @media go by.
type Screen struct {
	Width  float64 // in pixels
	IsDark bool    // the system has the dark theme
}
