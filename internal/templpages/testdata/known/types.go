// The functions here are for TestKnown. Each says in front of it what is known of the text
// that it returns, whatever it gets, and Go itself runs it to see whether that is right.
//
// ... stands for anything, and (a|b) for one of the two.
package main

import (
	"encoding/json"
	"strings"
)

type Place struct {
	City string
	No   int
}

func (p *Place) move(city string) { p.City = city }

type User struct {
	Name string
	IsIn bool
	Place
	Tags []string
	Data map[string]string
	Boss *User
}

func (u User) first() string { return strings.ToUpper(u.Name[:1]) }

func (u User) renamed(name string) User {
	u.Name = name
	return u
}

func (u *User) rename(name string) { u.Name = name }

func (u *User) self() *User { return u }

func (u *User) named(name string) *User {
	u.Name = name
	return u
}

func rename(u *User) { u.Name = "x" }

func renamed(u *User) string {
	if u == nil {
		return "none"
	}
	u.Name = "x"
	return "done"
}

func same(u *User) *User { return u }

func oneOf(first bool, a, b *User) *User {
	if first {
		return a
	}
	return b
}

func parts(u *User) (string, *User) { return u.Name, u }

func each(all []*User, do func(*User)) {
	for _, one := range all {
		do(one)
	}
}

// The code of these isn't gone after, so all that they get can have changed.
var load = func(u *User) { json.Unmarshal([]byte(`{"Name": "x"}`), u) }

func boss() *User {
	b := &User{}
	json.Unmarshal([]byte(`{"Name": "b", "Boss": {"Name": "c"}}`), b)
	return b
}
