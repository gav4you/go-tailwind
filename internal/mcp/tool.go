package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Tool is something that an assistant can ask a server for. It only reads, and only the files
// of the project.
type Tool struct {
	Name, Title, Description string
	Takes                    []Argument
	// Call returns the answer. An error goes to the assistant too.
	Call func(Arguments) (string, error)
}

// Argument is one that a tool takes.
type Argument struct {
	Name, Description string
	Kind              Kind
	IsNeeded          bool
	OneOf             []string // for a text that is one of these
}

// Kind is what an argument is.
type Kind int

const (
	Text   Kind = iota
	List        // of texts
	Number      // a whole one
	Switch      // true or false
)

// Arguments are those of a call by their names: a string for a Text, a []string for a List, an
// int for a Number and a bool for a Switch. One that is not given is missing.
type Arguments map[string]any

// Text returns the argument of that kind, or "".
func (a Arguments) Text(name string) string { s, _ := a[name].(string); return s }

// List returns the argument of that kind, or nil.
func (a Arguments) List(name string) []string { l, _ := a[name].([]string); return l }

// Number returns the argument of that kind, or 0.
func (a Arguments) Number(name string) int { n, _ := a[name].(int); return n }

// Switch returns the argument of that kind, or false.
func (a Arguments) Switch(name string) bool { on, _ := a[name].(bool); return on }

// MarshalJSON describes the tool for a client.
func (t Tool) MarshalJSON() ([]byte, error) {
	properties, needed := object{}, []string{}
	for _, a := range t.Takes {
		p := object{"description": a.Description}
		switch a.Kind {
		case Text:
			p["type"] = "string"
			if a.OneOf != nil {
				p["enum"] = a.OneOf
			}
		case List:
			p["type"], p["items"] = "array", object{"type": "string"}
		case Number:
			p["type"], p["minimum"] = "integer", 1
		case Switch:
			p["type"] = "boolean"
		}
		properties[a.Name] = p
		if a.IsNeeded {
			needed = append(needed, a.Name)
		}
	}
	input := object{"type": "object", "properties": properties, "additionalProperties": false}
	if len(needed) > 0 {
		input["required"] = needed
	}
	return json.Marshal(object{
		"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": input,
		"annotations": object{"title": t.Title, "readOnlyHint": true, "openWorldHint": false},
	})
}

// call reads the arguments and calls the tool. Not every client compares them with what the tool
// takes, and an assistant can only correct what it is told.
func (t *Tool) call(raw json.RawMessage) (string, error) {
	var given map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &given); err != nil {
			return "", fmt.Errorf("the arguments of %s are an object, such as %s", t.Name, t.example())
		}
	}
	arguments := Arguments{}
	for _, name := range slices.Sorted(maps.Keys(given)) {
		value := given[name]
		i := slices.IndexFunc(t.Takes, func(a Argument) bool { return a.Name == name })
		if i < 0 {
			return "", fmt.Errorf("%s takes no argument %s, only %s", t.Name, strconv.Quote(name), t.names())
		}
		if value == nil {
			continue
		}
		read, ok := t.Takes[i].read(value)
		if !ok {
			return "", fmt.Errorf("the argument %s of %s is %s", name, t.Name, t.Takes[i].kind())
		}
		arguments[name] = read
	}
	for _, a := range t.Takes {
		if text, isText := arguments[a.Name].(string); a.IsNeeded && (arguments[a.Name] == nil || isText && strings.TrimSpace(text) == "") {
			return "", fmt.Errorf("%s needs the argument %s: %s", t.Name, a.Name, a.Description)
		}
	}
	return t.Call(arguments)
}

// names lists the arguments.
func (t *Tool) names() string {
	names := make([]string, len(t.Takes))
	for i, a := range t.Takes {
		names[i] = a.Name
	}
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return strings.Join(names, "")
}

// example shows how the arguments look.
func (t *Tool) example() string {
	for _, a := range t.Takes {
		if a.Kind == List {
			return "{" + strconv.Quote(a.Name) + `: ["…"]}`
		}
		return "{" + strconv.Quote(a.Name) + `: "…"}`
	}
	return "{}"
}

func (a *Argument) kind() string {
	switch {
	case a.OneOf != nil:
		return "one of " + strings.Join(a.OneOf, ", ")
	case a.Kind == List:
		return "a list of texts"
	case a.Kind == Number:
		return "a whole number from 1"
	case a.Kind == Switch:
		return "true or false"
	}
	return "a text"
}

// read returns a value as an argument of this kind. Assistants write lists as a text now and
// then, or one of them around a text, and numbers, true and false in quotes.
func (a *Argument) read(value any) (any, bool) {
	switch a.Kind {
	case List:
		if list, ok := texts(value); ok {
			return list, true
		}
		text, ok := value.(string)
		if strings.HasPrefix(strings.TrimSpace(text), "[") {
			var list []string
			if json.Unmarshal([]byte(text), &list) == nil {
				return list, true
			}
		}
		return []string{text}, ok
	case Number:
		n, ok := value.(float64)
		if text, isText := value.(string); isText {
			i, err := strconv.Atoi(strings.TrimSpace(text))
			n, ok = float64(i), err == nil
		}
		return int(min(n, 1<<30)), ok && n >= 1 && n == math.Trunc(n)
	case Switch:
		if text, isText := value.(string); isText {
			on, err := strconv.ParseBool(strings.TrimSpace(text))
			return on, err == nil
		}
		on, ok := value.(bool)
		return on, ok
	}
	text, ok := value.(string)
	if list, isList := texts(value); isList {
		text, ok = strings.Join(list, " "), true
	}
	return text, ok && (a.OneOf == nil || slices.Contains(a.OneOf, text))
}

// texts returns a list in JSON that has only texts.
func texts(value any) ([]string, bool) {
	list, ok := value.([]any)
	all := make([]string, len(list))
	for i := range list {
		text, isText := list[i].(string)
		all[i], ok = text, ok && isText
	}
	return all, ok
}
