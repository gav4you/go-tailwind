package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Each of these variables is changed in one way, before the function runs that reads it.

var inAVar = &User{Name: "a"}

func init() {
	var one, name = inAVar, "x"
	one.Name = name
}

// known: ...
func changedInAVar(u *User, n int) string { return inAVar.Name }

var amongResults = &User{Name: "a"}

func init() {
	var _, one = parts(amongResults)
	one.Name = "x"
}

// known: ...
func changedAmongResults(u *User, n int) string { return amongResults.Name }

var onItsWay = &User{Name: "a"}

func init() {
	sent := make(chan *User, 1)
	sent <- onItsWay
	(<-sent).Name = "x"
}

// known: ...
func changedOnItsWay(u *User, n int) string { return onItsWay.Name }

var asAnything any = &User{Name: "a"}

func init() { asAnything.(*User).Name = "x" }

// known: ...
func changedAsAnything(u *User, n int) string { return asAnything.(*User).Name }

var inBrackets = &User{Name: "a"}

func init() { (*(inBrackets)).Name = "x" }

// known: ...
func changedInBrackets(u *User, n int) string { return inBrackets.Name }

var converted = []string{"a", "b"}

func init() { names(converted).cut() }

// known: ...
func changedAsAnotherType(u *User, n int) string { return converted[0] }

var printedTo strings.Builder

func init() { fmt.Fprint(&printedTo, "x") }

// known: ...
func changedByPrinting(u *User, n int) string { return printedTo.String() }

var asSecond = &User{Name: "a"}

func twoOf(one *User) (*User, *User) { return &User{}, one }

func renameSecond(one, two *User) { two.Name = "x" }

func init() { renameSecond(twoOf(asSecond)) }

// known: ...
func changedAsSecondArgument(u *User, n int) string { return asSecond.Name }

var inACircle = &User{Name: "a"}

func init() { isOdd(inACircle, 3) }

// known: ...
func changedByAFunctionInACircle(u *User, n int) string { return inACircle.Name }

var onlyCounted = &User{Name: "a"}

func init() {
	depth(onlyCounted)
	os.Args = append(os.Args, onlyCounted.Name)
}

// known: a
func readByAFunctionInACircle(u *User, n int) string { return onlyCounted.Name }

var givenBack = &User{Name: "a"}

func itself(u *User) (out *User) {
	out = u
	return
}

func init() { itself(givenBack).Name = "x" }

// known: ...
func changedAsAResult(u *User, n int) string { return givenBack.Name }

var embedded = &User{Name: "a", Place: Place{City: "b"}}

func init() {
	at := &embedded.Place
	at.City = "x"
}

// known: ...
func changedInAPart(u *User, n int) string { return embedded.City }

var farDown = &User{Name: "a", Boss: &User{Name: "b"}}

func init() {
	for one := farDown.Boss; one != nil; one = one.Boss {
		one.Name = "x"
	}
}

// known: ...
func changedFarDown(u *User, n int) string { return farDown.Boss.Name }

var clonedBefore = []item{{Name: "b"}, {Name: "a"}}

func init() {
	all := slices.Clone(clonedBefore)
	slices.SortFunc(all, func(one, two item) int { return cmp.Compare(one.Name, two.Name) })
	all[0].Name = "x"
}

// known: b
func sortedInACopy(u *User, n int) string { return clonedBefore[0].Name }

var sortedBefore = []item{{Name: "b"}, {Name: "a"}}

func init() {
	slices.SortFunc(sortedBefore, func(one, two item) int { return cmp.Compare(one.Name, two.Name) })
}

// known: ...
func sorted(u *User, n int) string { return sortedBefore[0].Name }

// The loops here run an unknown number of times.

// known: ...
func inALoopByAVar(u *User, n int) string {
	one, was := &User{Name: "a"}, ""
	for range n {
		was = one.Name
		var two = one
		two.Name = "x"
	}
	return was
}

// known: a...(|x)
func inALoopByABuilder(u *User, n int) string {
	var out strings.Builder
	out.WriteString("a")
	for range n {
		out.WriteString("x")
	}
	return out.String()
}

// known: ...
func inALoopByAPart(u *User, n int) string {
	all, was := []string{"a", "b"}, ""
	for range n {
		was = all[1]
		all[1:][0] = "x"
	}
	return was
}

// known: ...
func inALoopByOneOfThem(u *User, n int) string {
	one, was := &User{Name: "a"}, ""
	for range n {
		was = one.Name
		cmp.Or(nil, one).Name = "x"
	}
	return was
}

// known: ...
func inALoopInBrackets(u *User, n int) string {
	one, was := &User{Name: "a"}, ""
	for range n {
		was = one.Name
		(*(one)).Name = "x"
	}
	return was
}

// known: ...
func inALoopByAMethod(u *User, n int) string {
	one, was := User{Name: "a"}, ""
	for range n {
		was = one.Name
		one.rename("x")
	}
	return was
}

// known: (...|b)
func inALoopInAnArray(u *User, n int) string {
	all, was := [2]User{{Name: "a"}, {Name: "b"}}, ""
	for i := range n {
		was = all[1].Name
		one := &all[i%2]
		one.Name = "x"
	}
	return was
}

// known: a, because each round changes a copy
func inALoopInACopyOfAnArray(u *User, n int) string {
	all := [2]User{{Name: "a"}, {Name: "b"}}
	for i := range n {
		some := all
		some[i%2].Name = "x"
	}
	return all[0].Name
}

// known: ...
func inALoopAsAKey(u *User, n int) string {
	last := "a"
	for last = range u.Data {
	}
	return last
}
