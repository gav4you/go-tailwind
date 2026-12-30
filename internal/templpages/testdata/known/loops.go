package main

import (
	"fmt"
	"strings"
)

// known: axbx, because each round is gone through
func overAList(u *User, n int) string {
	out := ""
	for _, one := range []User{{Name: "a"}, {Name: "b"}} {
		one.Name += "x"
		out += one.Name
	}
	return out
}

// known: ab, because each round has a copy
func copiesInALoop(u *User, n int) string {
	all := []User{{Name: "a"}, {Name: "b"}}
	for _, one := range all {
		one.Name = "x"
	}
	return all[0].Name + all[1].Name
}

// known: xx
func itemsInALoop(u *User, n int) string {
	all := []User{{Name: "a"}, {Name: "b"}}
	for i := range all {
		one := &all[i]
		one.Name = "x"
	}
	return all[0].Name + all[1].Name
}

// known: ..., because the round before it has changed it
func readBeforeItChanges(u *User, n int) string {
	one, was := &User{Name: "a"}, ""
	for i := 0; i < n; i++ {
		was = one.Name
		one.Name = "x"
	}
	return was
}

// known: ..., because the round before it has changed it under another name
func changedUnderAnotherName(u *User, n int) string {
	one, was := &User{Name: "a"}, ""
	for i := 0; i < n; i++ {
		was = one.Name
		two := one
		three := two
		three.Name = "x"
	}
	return was
}

// known: ...
func changedByAppend(u *User, n int) string {
	all, was := []string{"1", "2"}, ""
	for i := 0; i < n; i++ {
		was = all[1]
		_ = append(all[:1], "x")
	}
	return was
}

// known: ...(|...)
func pointersInALoop(u *User, n int) string {
	var all []*User
	for i := 0; i < n; i++ {
		for _, one := range all {
			one.Name = "x"
		}
		all = append(all, &User{Name: "a"})
	}
	out := ""
	for _, one := range all {
		out += one.Name
	}
	return out
}

// known: 1...(|x)
func longerInALoop(u *User, n int) string {
	out := "1"
	for i := 0; i < n; i++ {
		out += "x"
	}
	return out
}

// known: x
func givenToAnOuterVariable(u *User, n int) string {
	all := []*User{{Name: "a"}}
	one := u
	for _, one = range all {
	}
	one.Name = "x"
	return all[0].Name
}

// known: ...
func upToTheBoss(u *User, n int) string {
	one := &User{Name: "a"}
	first := &User{Boss: one}
	for at := first; at != nil; at = at.Boss {
		at.Name = "x"
	}
	return one.Name
}

// known: 13
func leftOut(u *User, n int) string {
	var all []string
	for _, one := range []string{"1", "2", "3"} {
		if one == "2" {
			continue
		}
		all = append(all, one)
	}
	return strings.Join(all, "")
}

// known: ...
func outOfTwoLoops(u *User, n int) string {
	out := "a"
outer:
	for range 2 {
		for range 2 {
			if n > 1 {
				break outer
			}
			out = "b"
		}
	}
	return out
}

// known: ..., because Go goes through a map in any order
func lastOfAMap(u *User, n int) string {
	last := ""
	for name := range map[string]bool{"a": true, "b": true} {
		last = name
	}
	return last
}

// known: (...|)
func firstOfAMap(u *User, n int) string {
	for name := range map[string]bool{"a": true, "b": true} {
		return name
	}
	return ""
}

// known: xk2, because that is the same in each order
func allOfAMap(u *User, n int) string {
	var names []string
	one := &User{Name: "a"}
	for name, at := range map[string]Place{"a": {City: "k"}, "b": {City: "k"}} {
		one.Name, one.Place = "x", at
		names = append(names, name)
	}
	return one.Name + one.City + fmt.Sprintf("%d", len(names))
}

// known: a
func breakOutOfASwitch(u *User, n int) string {
	out := "a"
	for _, kind := range []string{"k", "l"} {
		switch kind {
		case "k":
			if kind != "l" {
				break
			}
			out = "x"
		}
	}
	return out
}

// known: ...
func breakOutOfASwitchAtTimes(u *User, n int) string {
	out := "a"
	switch kind := "k"; kind {
	case "k":
		if n > 1 {
			break
		}
		out = "b"
	}
	return out
}

// known: ...
func breakOutOfSomeSwitch(u *User, n int) string {
	out := "a"
	switch n {
	case 1:
		if u.Name == "k" {
			break
		}
		out = "b"
	case 2:
		out = "c"
		break
	}
	return out
}

// known: ...
func namesFromAList(u *User, n int) string {
	one := &User{Name: "a"}
	for _, one.Name = range []string{"b", "c"} {
	}
	return one.Name
}
