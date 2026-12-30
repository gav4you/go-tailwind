package main

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// known: x2
func itemOfAList(u *User, n int) string {
	all := []string{"1", "2"}
	two := all
	two[0] = "x"
	return strings.Join(all, "")
}

// known: 12, because an array is copied
func itemOfAnArray(u *User, n int) string {
	all := [2]string{"1", "2"}
	two := all
	two[0] = "x"
	return all[0] + all[1]
}

// known: x2
func partOfAnArray(u *User, n int) string {
	all := [2]string{"1", "2"}
	two := all[:]
	two[0] = "x"
	return all[0] + "2"
}

// known: b1
func listWithPlaces(u *User, n int) string {
	all := []string{1: "1", 0: "b"}
	return strings.Join(all, "")
}

// known: 12x12y, because each append makes a list of its own if there is no room
func appendedTwice(u *User, n int) string {
	all := []string{"1", "2"}
	x, y := append(all, "x"), append(all, "y")
	return strings.Join(x, "") + strings.Join(y, "")
}

// known: ...y, because both can write to the same place if there is room
func appendedTwiceWithRoom(u *User, n int) string {
	all := make([]string, 0, 9)
	x, y := append(all, "x"), append(all, "y")
	return x[0] + y[0]
}

// known: 1......1z, because append writes over what is behind a part of a list
func appendedToAPart(u *User, n int) string {
	all := []string{"1", "2", "3"}
	part := append(all[:1], "z")
	return strings.Join(all, "") + strings.Join(part, "")
}

// known: x2
func pointerToAnItem(u *User, n int) string {
	all := []User{{Name: "1"}, {Name: "2"}}
	one := &all[0]
	one.Name = "x"
	return all[0].Name + all[1].Name
}

// known: 123, because the list has moved to another place
func pointerToAnItemOfALongerList(u *User, n int) string {
	all := []User{{Name: "1"}, {Name: "2"}}
	one := &all[0]
	all = append(all, User{Name: "3"})
	one.Name = "x"
	return all[0].Name + all[1].Name + all[2].Name
}

// known: ..., because it can be any of the items
func pointerToSomeItem(u *User, n int) string {
	all := []User{{Name: "1"}, {Name: "2"}}
	one := &all[n%2]
	one.Name = "x"
	return all[0].Name
}

// known: xb
func listOfPointers(u *User, n int) string {
	all := []*User{{Name: "a"}, {Name: "b"}}
	one := all[0]
	one.Name = "x"
	return all[0].Name + all[1].Name
}

// known: ...
func copyOfAListOfPointers(u *User, n int) string {
	all := []*User{{Name: "a"}}
	two := slices.Clone(all)
	two[0].Name = "x"
	return all[0].Name
}

// known: ...
func listCopiedByCopy(u *User, n int) string {
	all := []*User{{Name: "a"}}
	two := make([]*User, 1)
	copy(two, all)
	two[0].Name = "x"
	return all[0].Name
}

// known: x2
func listInACopy(u *User, n int) string {
	one := User{Tags: []string{"1", "2"}}
	two := one
	two.Tags[0] = "x"
	return strings.Join(one.Tags, "")
}

// known: ...
func sortedList(u *User, n int) string {
	all := []string{"b", "a"}
	sort.Strings(all)
	return all[0]
}

// known: x
func itemOfAMap(u *User, n int) string {
	all := map[string]string{"k": "a"}
	two := all
	two["k"] = "x"
	return all["k"]
}

// known: (a|x)
func itemOfAMapWithSomeName(u *User, n int) string {
	all := map[string]string{"k": "a"}
	all[u.Name] = "x"
	return all["k"]
}

// known: x
func mapOfPointers(u *User, n int) string {
	one := &User{Name: "a"}
	all := map[string]*User{"k": one}
	for _, it := range all {
		it.Name = "x"
	}
	return one.Name
}

// known: ...
func copyOfAMapOfPointers(u *User, n int) string {
	all := map[string]*User{"k": {Name: "a"}}
	maps.Clone(all)["k"].Name = "x"
	return all["k"].Name
}

// known: x
func listOfAnything(u *User, n int) string {
	one := &User{Name: "a"}
	all := []any{one, 1}
	all[0].(*User).Name = "x"
	return one.Name
}

// known: (none|...)
func listOfUnknownLength(u *User, n int) string {
	var all []string
	if n > 0 {
		all = append(all, "1")
	}
	if len(all) == 0 {
		return "none"
	}
	return all[0]
}

func filled(all ...string) (out []string) {
	for _, one := range all {
		if one = strings.TrimSpace(one); one != "" {
			out = append(out, one)
		}
	}
	return out
}

// known: a( ...|)( ...|) b, because there may be nothing between them
func joinedWithBlanks(u *User, n int) string {
	return strings.Join(filled("a", " ", u.Tags[n%len(u.Tags)], "b"), " ")
}

// known: ...(1 |)2 3
func joinedWhenThere(u *User, n int) string {
	var all []string
	if n > 2 {
		all = append(all, "1")
	}
	return u.Name + strings.Join(append(all, "2", "3"), " ")
}

// names has methods, as a list can.
type names []string

func (n names) first() string { return n[0] }

func (n names) cut() { n[0] = "x" }

// known: a
func firstOfItsNames(u *User, n int) string { return names{"a", "b"}.first() }

// known: ...
func changedByItsMethod(u *User, n int) string {
	all := names{"a", "b"}
	all.cut()
	return all[0]
}

// known: ab, because the loop goes on with the list that it had
func replacedInTheLoop(u *User, n int) string {
	out, all := "", []string{"a", "b"}
	for _, one := range all {
		out += one
		all = []string{"x", "y"}
	}
	return out
}

// known: ...(|...)
func emptiedInTheLoop(u *User, n int) string {
	out, all := "", map[string]string{"a": "k", "b": "k"}
	for _, one := range all {
		out += one
		delete(all, "a")
		delete(all, "b")
	}
	return out
}

// known: kk, because the loop goes on with the map that it had
func replacedMapInTheLoop(u *User, n int) string {
	out, all := "", map[string]string{"a": "k", "b": "k"}
	for _, one := range all {
		out += one
		all = nil
	}
	return out
}

// known: 3
func lengthOfAText(u *User, n int) string { return fmt.Sprintf("%d", len("abc")) }

// known: ...
func numberOfAMap(u *User, n int) string {
	return fmt.Sprintf("%d", map[string]int{"a": 1}[u.Name])
}

// known: b
func isThere(u *User, n int) string {
	all := map[string]string{"k": "a"}
	if _, is := all["l"]; is {
		return "x"
	}
	return "b"
}

// known: (x|b)
func isPerhapsThere(u *User, n int) string {
	all := map[string]string{"k": "a"}
	if _, is := all[u.Name]; is {
		return "x"
	}
	return "b"
}

// known: xb
func copiedIntoAMap(u *User, n int) string {
	all := map[string]string{"k": "a", "l": "b"}
	maps.Copy(all, map[string]string{"k": "x"})
	return all["k"] + all["l"]
}

// known: (a|...)
func someCopiedIntoAMap(u *User, n int) string {
	all := map[string]string{"k": "a", "l": "b"}
	maps.Copy(all, u.Data)
	return all["k"]
}
