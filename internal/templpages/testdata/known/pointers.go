package main

import (
	"cmp"
	"encoding/json"
)

// known: a, because a struct is copied
func copyOfAStruct(u *User, n int) string {
	one := User{Name: "a"}
	two := one
	two.Name = "x"
	return one.Name
}

// known: x
func twoPointers(u *User, n int) string {
	one := &User{Name: "a"}
	two := one
	two.Name = "x"
	return one.Name
}

// known: ab
func copyBehindAPointer(u *User, n int) string {
	one := &User{Name: "a"}
	two := *one
	two.Name = "b"
	return one.Name + two.Name
}

// known: x
func pointerToAVariable(u *User, n int) string {
	one := User{Name: "a"}
	at := &one
	at.Name = "x"
	return one.Name
}

// known: x
func pointerToAField(u *User, n int) string {
	one := User{Place: Place{City: "a"}}
	at := &one.Place
	at.City = "x"
	return one.City
}

// known: xa, because the copy was made before
func pointerToAFieldAndACopy(u *User, n int) string {
	one := User{Place: Place{City: "a"}}
	at := &one.Place
	two := one
	at.City = "x"
	return one.City + two.City
}

// known: ax, because the boss is another one now
func pointerToWhatWasThere(u *User, n int) string {
	one := &User{Boss: &User{Name: "b"}}
	was := one.Boss
	one.Boss = &User{Name: "a"}
	was.Name = "x"
	return one.Boss.Name + was.Name
}

// known: bx, because the field is still the same after all of the struct changes
func newStructInAVariable(u *User, n int) string {
	one := User{Place: Place{City: "a"}}
	at := &one.Place
	one = User{Place: Place{City: "b"}}
	at.City += "x"
	return one.City
}

// known: ...
func pointerToAText(u *User, n int) string {
	one := User{Name: "a"}
	at := &one.Name
	*at = "x"
	return one.Name
}

// known: ...
func pointerToAPointer(u *User, n int) string {
	one := &User{Name: "a"}
	at := &one
	*at = &User{Name: "x"}
	return one.Name
}

// known: xa
func twoSwapped(u *User, n int) string {
	one, two := &User{Name: "a"}, &User{Name: "b"}
	one, two = two, one
	one.Name = "x"
	return one.Name + two.Name
}

// known: a, because a method without a star gets a copy
func methodWithACopy(u *User, n int) string {
	one := &User{Name: "a"}
	_ = one.renamed("x")
	return one.Name
}

// known: x
func methodWithAPointer(u *User, n int) string {
	one := User{Name: "a"}
	one.rename("x")
	return one.Name
}

// known: x
func methodOfAStructInIt(u *User, n int) string {
	one := User{Place: Place{City: "a"}}
	one.move("x")
	return one.City
}

// known: ...
func methodInAVariable(u *User, n int) string {
	one := &User{Name: "a"}
	do := one.rename
	do("x")
	return one.Name
}

// known: x
func methodThatReturnsIt(u *User, n int) string {
	one := &User{Name: "a"}
	one.self().Name = "x"
	return one.Name
}

// known: x
func functionThatChangesIt(u *User, n int) string {
	one := &User{Name: "a"}
	rename(one)
	return one.Name
}

// known: x
func functionThatReturnsIt(u *User, n int) string {
	one := &User{Name: "a"}
	same(one).Name = "x"
	return one.Name
}

// known: ...
func functionThatReturnsOneOfTwo(u *User, n int) string {
	one := &User{Name: "a"}
	oneOf(n > 0, one, u).Name = "x"
	return one.Name
}

// known: ...
func functionWithTwoResults(u *User, n int) string {
	one := &User{Name: "a"}
	_, two := parts(one)
	two.Name = "x"
	return one.Name
}

// known: ...
func functionThatIsUnknown(u *User, n int) string {
	one := &User{Name: "a"}
	load(one)
	return one.Name
}

// known: ...
func unknownFunctionThatGetsAField(u *User, n int) string {
	one := &User{Name: "a"}
	json.Unmarshal([]byte(`"x"`), &one.Name)
	return one.Name
}

// known: a, because it gets the text and no pointer to it
func unknownFunctionThatGetsAText(u *User, n int) string {
	one := &User{Name: "a"}
	json.Marshal(one.Name)
	return one.Name
}

// known: x
func firstThatIsNotNil(u *User, n int) string {
	one := &User{Name: "a"}
	cmp.Or(one, u).Name = "x"
	return one.Name
}

// known: x
func throughAny(u *User, n int) string {
	one := &User{Name: "a"}
	any(one).(*User).Name = "x"
	return one.Name
}

// known: ...
func throughASwitchOverTypes(u *User, n int) string {
	one := &User{Name: "a"}
	switch it := any(one).(type) {
	case *User:
		it.Name = "x"
	}
	return one.Name
}

// known: ...
func throughAStructWithoutAName(u *User, n int) string {
	one := &User{Name: "a"}
	all := struct{ *User }{one}
	all.Name = "x"
	return one.Name
}

// known: ...
func throughAChannel(u *User, n int) string {
	one := &User{Name: "a"}
	c := make(chan *User, 1)
	c <- one
	(<-c).Name = "x"
	return one.Name
}

// known: ..., because both can be the same one
func fromElsewhereTwice(u *User, n int) string {
	one := boss()
	was := one.Boss
	one.Boss.Name = "x"
	return was.Name
}

// known: b, because it is a copy
func fromElsewhereAndACopy(u *User, n int) string {
	one := *u
	one.Name = "b"
	u.Name = "x"
	return one.Name
}

// known: ...
func givenToSomethingFromElsewhere(u *User, n int) string {
	one := &User{Name: "a"}
	u.Boss = one
	u.Boss.Name = "x"
	return one.Name
}

// known: ...
func pointerIntoWhatIsLost(u *User, n int) string {
	one := &User{Name: "a", Place: Place{City: "b"}}
	at := &one.Place
	load(one)
	return at.City
}

// known: ...
func pointerFromWhatIsLost(u *User, n int) string {
	one := &User{Name: "a", Boss: &User{Name: "b"}}
	boss := one.Boss
	load(one)
	return boss.Name
}

// reload is called while the rest of a statement is worked out.
var reload = func(u *User) *User {
	u.Name = "x"
	return u
}

// known: ...
func lostOnTheWay(u *User, n int) string {
	one := &User{Name: "a"}
	two, _ := one, reload(one)
	return two.Name
}

// known: ...
func lostInAList(u *User, n int) string {
	one := &User{Name: "a"}
	all := []*User{one, reload(one)}
	return all[0].Name
}

// known: ...
func lostInALiteral(u *User, n int) string {
	one := &User{Name: "a"}
	all := map[string]*User{"k": one, "l": reload(one)}
	return all["k"].Name
}

// known: ...
func someItemOfAList(u *User, n int) string {
	all := []User{{Name: "a"}, {Name: "b"}}
	at := &all[0]
	all[n%2] = User{Name: "c"}
	return at.Name + all[1].Name
}

// known: ...
func somePointerInAList(u *User, n int) string {
	one := &User{Name: "a"}
	all := []*User{u, u}
	all[n%2] = one
	all[0].Name = "x"
	return one.Name
}

// known: ...
func severalAtTheEndOfAList(u *User, n int) string {
	one, two := &User{Name: "a"}, &User{Name: "b"}
	all := append([]*User{u}[:n%2], one, two)
	all[0].Name = "x"
	return one.Name + two.Name
}

// known: ...
func itemFromALoop(u *User, n int) string {
	all := []string{"a", "b"}
	for _, all[n%2] = range []string{"x", "y"} {
	}
	return all[0]
}

// known: ...
func fieldOfAnItemFromALoop(u *User, n int) string {
	all := []*User{{Name: "a"}, {Name: "b"}}
	for _, all[0].Name = range []string{"x", "y"} {
	}
	return all[0].Name
}

// known: ...
func changedAtTheEnd(u *User, n int) string {
	one := &User{Name: "a"}
	defer rename(one)
	return one.Name
}

// known: ...
func changedAtTheEndByAMethod(u *User, n int) (out string) {
	one := &User{Name: "a"}
	func() {
		defer one.rename("x")
	}()
	return one.Name
}
