package upgrade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file reads what a page says about the elements in another one, as far as the text of a
// template tells it.

// spacing finds the classes that are about the space or the lines between the children.
var spacing = lazyregexp.New(`(?:^|[:!_-])(?:space|divide)-[xy](?:$|-)`)

var (
	typeAttribute  = lazyregexp.New(`(?i)\stype=\\?["']?([\w-]+)`)
	classAttribute = lazyregexp.New(`(?i)\sclass(?:Name)?=(?:"([^"]*)"|'([^']*)')`)
	hiddenNow      = lazyregexp.New(`(?i)\shidden(?:[\s=/>]|$)`)
	tagName        = lazyregexp.New(`^</?([a-zA-Z][\w.:-]*)`)
)

// emptyTags are elements that have no end tag.
var emptyTags = strings.Fields("area base br col embed hr img input link meta source track wbr")

// unseenTags are elements that nobody sees.
var unseenTags = strings.Fields("script style template link meta")

// endOfTag returns where a tag ends, by a place in it that is outside of strings when inString is
// false.
func endOfTag(text string, i int) int {
	for i < len(text) {
		switch c := text[i]; c {
		case '"', '\'', '`':
			i = endOfString(text, i)
		case '{':
			i = endOfBraces(text, i)
		case '>':
			return i + 1
		case '<':
			return -1
		default:
			i++
		}
	}
	return -1
}

func endOfBraces(text string, i int) int {
	depth := 0
	for i < len(text) {
		switch text[i] {
		case '"', '`':
			i = endOfString(text, i)
			continue
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(text)
}

// tagAround returns the tag that a place in an attribute is in.
func tagAround(text string, pos int) (start, end int) {
	start = strings.LastIndexByte(text[:pos], '<')
	if start < 0 {
		return 0, -1
	}
	return start, endOfTag(text, start+1)
}

// typeOf returns the type of the field whose class stands at a place.
func typeOf(text string, pos int) string {
	start, end := tagAround(text, pos)
	if end < 0 {
		return ""
	}
	if m := typeAttribute.FindStringSubmatch(text[start:end]); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// children returns the elements that are in the one with a class at pos. It stops where the text
// is no page any more.
func children(text string, pos int, tag string) (all []Child) {
	_, at := tagAround(text, pos)
	if at < 0 || strings.HasSuffix(text[:at], "/>") || slices.Contains(emptyTags, tag) {
		return nil
	}
	open := []string{tag}
	for {
		i := strings.IndexByte(text[at:], '<')
		if i < 0 {
			return nil
		}
		at += i
		if strings.HasPrefix(text[at:], "<!--") {
			end := strings.Index(text[at:], "-->")
			if end < 0 {
				return nil
			}
			at += end + 3
			continue
		}
		m := tagName.FindStringSubmatch(text[at:])
		if m == nil {
			at++
			continue
		}
		name := m[1]
		end := endOfTag(text, at+1)
		if end < 0 {
			return nil
		}
		if text[at+1] == '/' {
			i := len(open) - 1
			for i >= 0 && open[i] != name {
				i-- // <p> and <li> need no end
			}
			if i <= 0 {
				return all
			}
			open = open[:i]
			at = end
			continue
		}
		if (name == "li" || name == "p" || name == "option" || name == "tr" || name == "td") && len(open) > 1 && open[len(open)-1] == name {
			open = open[:len(open)-1]
		}
		inner := text[at:end]
		if len(open) == 1 {
			var c Child
			if m := classAttribute.FindStringSubmatch(inner); m != nil {
				c.Classes = strings.Fields(m[1] + m[2])
			}
			rest := classAttribute.ReplaceAllString(inner, "")
			c.Pos = at
			c.IsHidden = slices.Contains(unseenTags, name) || hiddenNow.MatchString(rest) && !strings.Contains(rest, "hidden={") || name == "input" && typeOf(text, at+1) == "hidden"
			all = append(all, c)
		}
		at = end
		switch {
		case strings.HasSuffix(inner, "/>") || slices.Contains(emptyTags, name):
		case name == "script" || name == "style":
			i := strings.Index(text[at:], "</"+name)
			if i < 0 {
				return nil
			}
			at += i
			open = append(open, name)
		default:
			open = append(open, name)
		}
	}
}
