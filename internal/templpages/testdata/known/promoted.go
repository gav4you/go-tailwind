//go:build go1.27

package main

// Since Go 1.27, a literal can name a field of a struct in the struct.

// known: a3
func fieldOfAStructInIt(u *User, n int) string {
	one := User{City: "a", No: 3}
	if one.Place.No != 3 {
		return "wrong"
	}
	return one.Place.City + "3"
}

type office struct {
	User
	Floor int
}

// known: abb
func fieldOfAStructInAStructInIt(u *User, n int) string {
	one := &office{Name: "a", City: "b", Floor: 1}
	return one.User.Name + one.User.Place.City + one.City
}

// known: x
func pointerForAStructInIt(u *User, n int) string {
	boss := &User{Name: "a"}
	one := office{Boss: boss}
	one.User.Boss.Name = "x"
	return boss.Name
}

var inAnOffice = []item{{Name: "a"}}

type menuPage struct {
	page
	At int
}

// known: ...
func listForAStructInIt(u *User, n int) string {
	one := menuPage{Menu: inAnOffice, At: 1}
	one.page.Menu[0].Name = "x"
	return inAnOffice[0].Name
}
