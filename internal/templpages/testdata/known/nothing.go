package main

// known: (none|done)
func thereOrNot(u *User, n int) string { return renamed(u) }

// known: (none|done), because it can still be nothing after code that may not run
func thereOrNotAfterOther(u *User, n int) string {
	if n > 9 {
		u.Name += "a"
	}
	renamed(u)
	return renamed(u)
}

// known: yes
func noPointer(u *User, n int) string {
	var one *User
	if one == nil {
		return "yes"
	}
	return "no"
}

// known: (yes|no), because an any that has a pointer to nothing isn't nil
func noPointerInAnAny(u *User, n int) string {
	var one any = (*User)(nil)
	if one == nil {
		return "yes"
	}
	return "no"
}

func isNil(v any) bool { return v == nil }

// known: (yes|no)
func noPointerForAFunction(u *User, n int) string {
	var one *User
	if isNil(one) {
		return "yes"
	}
	return "no"
}

// known: no
func textForAFunction(u *User, n int) string {
	if isNil("") {
		return "yes"
	}
	return "no"
}

// known: (yes|no)
func noPointerInAList(u *User, n int) string {
	var one *User
	if all := []any{one}; all[0] == nil {
		return "yes"
	}
	return "no"
}

// known: (yes|no)
func noPointerInAMap(u *User, n int) string {
	var one *User
	if all := map[string]any{"k": one}; all["k"] == nil {
		return "yes"
	}
	return "no"
}

// known: (yes|no)
func noPointerInAField(u *User, n int) string {
	var one *User
	if in := (struct{ V any }{V: one}); in.V == nil {
		return "yes"
	}
	return "no"
}

// known: ..., because the function gives back a pointer into the list
func pointerIntoAList(u *User, n int) string {
	all := []User{{Name: "a"}, {Name: "b"}}
	one := named(all, "a")
	all[0] = User{Name: "x"}
	return one.Name
}

func named(all []User, name string) *User {
	for i := range all {
		if all[i].Name == name {
			return &all[i]
		}
	}
	return nil
}

// known: ..., because it isn't known which of the two pointers it is
func pointerIntoAStruct(u *User, n int) string {
	one := &User{Place: Place{City: "a"}}
	at := placeOf(one, n > 1)
	one.Place.City = "x"
	return at.City
}

func placeOf(u *User, is bool) *Place {
	if is {
		return &u.Place
	}
	return &u.Place
}
