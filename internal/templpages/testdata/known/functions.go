package main

import (
	"slices"
	"strconv"
)

// known: ..., because it isn't known whether the function has run
func inAFunction(u *User, n int) string {
	one := &User{Name: "a"}
	do := func() { one.Name = "x" }
	if n > 0 {
		do()
	}
	return one.Name
}

// known: ...
func inAFunctionUnderAnotherName(u *User, n int) string {
	one := &User{Name: "a"}
	do := func() {
		two := one
		two.Name = "x"
	}
	do()
	return one.Name
}

// known: ..., because the function changes the one that is there when it runs
func changedBeforeItRuns(u *User, n int) string {
	one := &User{Name: "a"}
	do := func() { one.Name = "x" }
	one = &User{Name: "b"}
	do()
	return one.Name
}

// known: ...
func givenOutByAFunction(u *User, n int) string {
	one := &User{Name: "a"}
	get := func() *User { return one }
	get().Name = "x"
	return one.Name
}

// known: ...
func givenToAFunctionWithoutAName(u *User, n int) string {
	one := &User{Name: "a"}
	func(it *User) { it.Name = "x" }(one)
	return one.Name
}

// known: ...
func keptByAFunction(u *User, n int) string {
	one := &User{Name: "a"}
	all := []*User{u}
	func() { all[0] = one }()
	load(all[0])
	return one.Name
}

// known: ...
func forEachOfThem(u *User, n int) string {
	all := []*User{{Name: "a"}}
	each(all, func(one *User) { one.Name = "x" })
	return all[0].Name
}

// known: ..., because the function changes it at the end
func atTheEnd(u *User, n int) (out string) {
	defer func() { out += "x" }()
	return "a"
}

// known: ...
func atTheSameTime(u *User, n int) string {
	one := &User{Name: "a"}
	done := make(chan bool)
	go func() {
		one.Name = "x"
		close(done)
	}()
	<-done
	return one.Name
}

// known: (a|b)
func namedResult(u *User, n int) (out string) {
	out = "a"
	if n > 0 {
		out = "b"
	}
	return
}

// These call each other in a circle.
func isEven(u *User, n int) bool {
	if n == 0 {
		u.Name = "x"
		return true
	}
	return isOdd(u, n-1)
}

func isOdd(u *User, n int) bool {
	if n == 0 {
		return false
	}
	return isEven(u, n-1)
}

func depth(u *User) int {
	if u == nil {
		return 0
	}
	return 1 + height(u.Boss)
}

func height(u *User) int {
	if u == nil {
		return 0
	}
	return 1 + depth(u.Boss)
}

// known: ...
func changedInACircle(u *User, n int) string {
	one := &User{Name: "a"}
	isOdd(one, n)
	return one.Name
}

// known: a...
func readInACircle(u *User, n int) string {
	one := &User{Name: "a", Boss: u}
	n += depth(one)
	return one.Name + strconv.Itoa(n)
}

func firstOf2[T any](a, b T) T { return a }

func valueOf[K comparable, V any](k K, v V) V { return v }

// known: ab
func ofAnyType(u *User, n int) string {
	return firstOf2[string]("a", "x") + valueOf[int, string](1, "b")
}

// known: y
func ofAnyTypeByPointer(u *User, n int) string {
	one := &User{Name: "a"}
	firstOf2[*User](one, u).Name = "x"
	valueOf[int, *User](1, one).Name = "y"
	return one.Name
}

func mark(one, two *User) int {
	one.Name, two.Name = "x", "x"
	return 0
}

func markAll(all []*User) { slices.SortFunc(all, mark) }

func hasNamed(all []*User, name string) bool {
	return slices.ContainsFunc(all, func(one *User) bool { return one.Name == name })
}

func cutNames(all []*User) {
	slices.ContainsFunc(all, func(one *User) bool {
		one.Name = one.Name[:0]
		return false
	})
}

// known: ...
func sortedByWhatChangesThem(u *User, n int) string {
	one := &User{Name: "a"}
	markAll([]*User{one, {Name: "b"}})
	return one.Name
}

// known: (b|a)
func askedAboutEach(u *User, n int) string {
	one := &User{Name: "a"}
	if hasNamed([]*User{one, u}, "b") {
		return "b"
	}
	return one.Name
}

// known: ...
func changedWhenAsked(u *User, n int) string {
	one := &User{Name: "a"}
	cutNames([]*User{one, u})
	return one.Name
}

func send(to chan *User, one *User) { to <- one }

// known: ...
func sentToAnother(u *User, n int) string {
	one, sent := &User{Name: "a"}, make(chan *User, 1)
	send(sent, one)
	(<-sent).Name = "x"
	return one.Name
}

func bossesOf(u *User) (first, second *User) {
	first = u.Boss
	if first != nil {
		second = first.Boss
	}
	return
}

// known: a..., because only the first one of several results is known
func severalResults(u *User, n int) string {
	var name, one = parts(&User{Name: "a", Boss: &User{Name: "b"}})
	return name + one.Boss.Name
}

// known: ...
func severalResultsThatAreIn(u *User, n int) string {
	low := &User{Name: "a"}
	_, second := bossesOf(&User{Boss: &User{Boss: low}})
	second.Name = "x"
	return low.Name
}

// known: (a|b|c)
func inEachCase(u *User, n int) string {
	switch n {
	case 0:
		return "a"
	case 1:
		{
			out := "b"
			return out
		}
	default:
		return "c"
	}
}

// known: (a|b|c)
func inEachBranch(u *User, n int) string {
	if n == 0 {
		return "a"
	} else if n == 1 {
		return "b"
	} else {
		return "c"
	}
}

// known: (|a)
func withATypeOfItsOwn(u *User, n int) string {
	type name struct{ first, last string }
	one := name{first: "a"}
	if n > 1 {
		return one.last
	}
	return one.first
}

func must(is bool) string {
	if is {
		return "a"
	} else {
		panic("no")
	}
}

// known: a
func orItEnds(u *User, n int) string { return must(true || n > 0) }
