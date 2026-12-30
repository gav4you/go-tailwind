package main

import (
	"cmp"
	"fmt"
)

// known: ..., because the name can change at any time
func pointerToTheName(u *User, n int) string {
	one := &User{Name: "a"}
	name := &one.Name
	one.Name = "b"
	*name = "x"
	return one.Name
}

// known: ...
func pointerToANameOfAnotherStruct(u *User, n int) string {
	one := User{Name: "a"}
	name := &one.Name
	one = User{Name: "b"}
	*name = "x"
	return one.Name
}

// known: ...
func pointerToANameInAStruct(u *User, n int) string {
	one := User{Place: Place{City: "a"}}
	city := &one.City
	one.Place = Place{City: "b"}
	*city = "x"
	return one.City
}

// known: ab, because a copy has a name of its own
func pointerToTheNameAndCopies(u *User, n int) string {
	one := User{Name: "a"}
	before := one
	name := &one.Name
	after := one
	after.Name = "b"
	*name = "x"
	return before.Name + after.Name
}

// known: a, because the other fields stay what they are
func pointerToTheNameButNotTheCity(u *User, n int) string {
	one := User{Name: "a", Place: Place{City: "a"}}
	name := &one.Name
	*name = "x"
	return one.City
}

// known: ...
func pointerToAListInAStruct(u *User, n int) string {
	one := User{Tags: []string{"a"}}
	tags := &one.Tags
	(*tags)[0] = "x"
	return one.Tags[0]
}

// known: ...
func pointerToATextInAList(u *User, n int) string {
	all := []string{"a"}
	one := &all[0]
	all[0] = "b"
	*one = "x"
	return all[0]
}

// known: ...
func structWithoutAName(u *User, n int) string {
	var one struct {
		Place
		Zip string
	}
	one.City = "a"
	return one.Place.City
}

// known: ...
func pointerAsAKey(u *User, n int) string {
	one := &User{Name: "a"}
	for key := range map[*User]bool{one: true} {
		key.Name = "x"
	}
	return one.Name
}

// known: ...
func pointerAsAKeyThatIsSetLater(u *User, n int) string {
	one := &User{Name: "a"}
	all := map[*User]bool{}
	all[one] = true
	for key := range all {
		key.Name = "x"
	}
	return one.Name
}

// known: ...-(none|done), because all fields are read after the calls, whatever is known of one
func readAfterTheCalls(u *User, n int) string {
	return fmt.Sprintf("%s-%s", u.named("a").Name, renamed(u))
}

// known: x-done
func readAfterTheCallsToo(u *User, n int) string {
	one := &User{}
	return fmt.Sprintf("%s-%s", one.named("a").Name, renamed(one))
}

type look struct{ Class string }

type tab struct {
	look
	Title, Link string
	Next        *tab
}

// known: a 1 2, because the fields come in order
func fieldsWithoutNames(u *User, n int) string {
	last := tab{Title: "2"}
	all := []tab{{look{"a"}, "1", u.Name, &last}}
	return all[0].Class + " " + all[0].Title + " " + all[0].Next.Title
}

// known: x
func fieldsWithoutNamesThatShare(u *User, n int) string {
	last := tab{Title: "2"}
	first := tab{look{}, "", "", &last}
	first.Next.Title = "x"
	return last.Title
}

type size string

type sizes map[string]size

func (s size) wide() size { return "w-" + s }

type count int

const (
	none count = iota
	one
	two
	many = one + two*iota
)

// known: w-4
func ofANamedType(u *User, n int) string { return string(size("4").wide()) }

// known: ..., because it is the letter with this number
func letterWithANumber(u *User, n int) string { return string(rune(97)) }

// known: 0 1 7
func countedConstants(u *User, n int) string { return fmt.Sprintf("%d %d %d", none, one, many) }

// known: 0 2 4
func constantsInside(u *User, n int) string {
	const (
		small = iota * 2
		medium
		large
	)
	return fmt.Sprintf("%d %d %d", small, medium, large)
}

// known: b
func comparedNumbers(u *User, n int) string {
	from, to := 2, 5
	if to-from < 3 || to-from <= 2 || from > to || from >= to {
		return "a"
	}
	return "b"
}

// known: b
func emptyThings(u *User, n int) string {
	var place Place
	var tags []string
	var all sizes
	if place.City != "" || len(tags) > 0 || len(all) > 0 || tags != nil {
		return "a"
	}
	return "b" + string(all["k"])
}

// known: ...
func bossOfABoss(u *User, n int) string {
	low := User{Name: "a", Place: Place{City: "b"}}
	at := &low.Place
	*at = Place{City: "c"}
	(*at).City = u.Name
	return low.City
}

// known: a
func anotherBoss(u *User, n int) string {
	low := User{Name: "a"}
	high := low
	(&high).Name = "x"
	(*(&high)).rename("y")
	return low.Name
}

// known: ab, because an array has all of its items from the beginning
func arrayOfStructs(u *User, n int) string {
	var all [3]User
	all[1].Name = "b"
	return "a" + all[0].Name + all[1].Name + all[2].City
}

// known: a
func numbersAtFirst(u *User, n int) string {
	var some count
	var place Place
	if some != none || place.No > 0 || !(n > 3 || true) {
		return "x"
	}
	return "a"
}

// known: 3-...
func firstOtherThanNothing(u *User, n int) string {
	return fmt.Sprintf("%d-%v", cmp.Or(0, 3, n), cmp.Or(false, true))
}
