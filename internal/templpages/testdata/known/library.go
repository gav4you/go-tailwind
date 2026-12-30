package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"slices"
	"strings"
)

// known: ax
func written(u *User, n int) string {
	var b strings.Builder
	b.WriteString("a")
	b.WriteString("x")
	return b.String()
}

// known: ..., because it is written to under two names
func writtenThroughAPointer(u *User, n int) string {
	b := &strings.Builder{}
	b.WriteString("a")
	fmt.Fprint(b, "x")
	return b.String()
}

func addTo(b *strings.Builder) { b.WriteString("x") }

// known: ...
func writtenByAFunction(u *User, n int) string {
	var b strings.Builder
	b.WriteString("a")
	addTo(&b)
	return b.String()
}

// known: a, because printing changes nothing
func printed(u *User, n int) string {
	one := &User{Name: "a"}
	fmt.Fprintf(io.Discard, "%v", one)
	return one.Name
}

// known: ...
func scanned(u *User, n int) string {
	one := &User{Name: "a"}
	fmt.Sscan("x", &one.Name)
	return one.Name
}

// known: ...
func givenEachOfAList(u *User, n int) string {
	all := []*User{{Name: "a"}}
	slices.ContainsFunc(all, func(one *User) bool { one.Name = "x"; return false })
	return all[0].Name
}

func hasName(u *User) bool { return u.Name != "" }

func loseName(u *User) bool { u.Name = "x"; return false }

// known: a, because the function only reads
func readForAList(u *User, n int) string {
	all := []*User{{Name: "a"}}
	slices.ContainsFunc(all, hasName)
	return all[0].Name
}

// known: ...
func changedForAList(u *User, n int) string {
	all := []*User{{Name: "a"}}
	slices.IndexFunc(all, loseName)
	return all[0].Name
}

// known: ...
func overTheValuesOfAList(u *User, n int) string {
	all := []*User{{Name: "a"}}
	for one := range slices.Values(all) {
		one.Name = "x"
	}
	return all[0].Name
}

// known: ...
func overTheValuesOfAMap(u *User, n int) string {
	all := map[string]*User{"k": {Name: "a"}}
	for one := range maps.Values(all) {
		one.Name = "x"
	}
	return all["k"].Name
}

// known: ...
func overPartsOfAList(u *User, n int) string {
	all := []*User{{Name: "a"}}
	for part := range slices.Chunk(all, 1) {
		part[0].Name = "x"
	}
	return all[0].Name
}

// known: ...
func clonedList(u *User, n int) string {
	all := []User{{Name: "a"}}
	others := slices.Clone(all)
	others[0].Name = "x"
	return all[0].Name
}

// known: ...
func clonedListOfPointers(u *User, n int) string {
	all := []*User{{Name: "a"}}
	slices.Clone(all)[0].Name = "x"
	return all[0].Name
}

// known: ...
func textOfAnError(u *User, n int) string { return errors.New("a").Error() }

// known: a-b-0-...
func printedWithWhatIsEmpty(u *User, n int) string {
	var none User
	var place Place
	return fmt.Sprintf("a%s-b-%d-%t", none.Name, place.No, none.IsIn)
}

// known: ...
func printedInAWayThatIsNotKnown(u *User, n int) string {
	return fmt.Sprintf(u.Name+"%s", "a")
}

// known: 100% a
func printedWithASign(u *User, n int) string { return fmt.Sprintf("%d%% %s", 100, "a") }

// known: (...|b)
func firstThatIsThere(u *User, n int) string { return cmp.Or("", u.Name, "b") }

// known: b
func firstThatIsThereForSure(u *User, n int) string { return cmp.Or("", "b", u.Name) }

// known: (x|...)
func bossThatIsThere(u *User, n int) string {
	one := &User{Name: "a"}
	cmp.Or(u.Boss, one).Name = "x"
	if u.Boss != nil {
		return "x"
	}
	return one.Name
}

// known: a b
func trimmed(u *User, n int) string { return strings.TrimSpace("  a b\n ") }

// known: ...
func logged(u *User, n int) string {
	var out strings.Builder
	to := log.New(&out, "", 0)
	to.Print("a")
	return strings.TrimSpace(out.String())
}

// known: a ...
func printedWithoutAnArgument(u *User, n int) string { return fmt.Sprintf("%s %s", "a") }

// known: a...
func printedWithTooMany(u *User, n int) string { return fmt.Sprintf("a", 1) }

// known: ..., a
func joinedWithASign(u *User, n int) string { return strings.Join([]string{u.Name, "a"}, ", ") }

// known: a ...
func trimmedAtTheEnd(u *User, n int) string { return strings.TrimSpace(" a " + u.Name) }

// known: ...
func writtenAnew(u *User, n int) string {
	var out strings.Builder
	out.WriteString("a")
	out.Reset()
	out.WriteString("b")
	return out.String()
}

// known: , because none of them is there
func noneIsThere(u *User, n int) string { return cmp.Or("", "") }
