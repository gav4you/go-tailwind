package main

type item struct {
	Name string
	In   *User
	Sub  []item
}

type page struct {
	Title string
	Menu  []item
}

// Each of these is for one function, since what one function changes is changed for all.
var (
	onlyRead   = []item{{Name: "a"}, {Name: "b"}}
	copied     = []item{{Name: "a"}, {Name: "b"}}
	changed    = []item{{Name: "a"}, {Name: "b"}}
	pointed    = []item{{In: &User{Name: "a"}}}
	found      = []item{{Name: "a"}, {Name: "b"}}
	inAPage    = []item{{Sub: []item{{Name: "a"}}}}
	alsoInOne  = []item{{Sub: []item{{Name: "a"}}}}
	inAnother  = []item{{Name: "a"}}
	other      = page{Menu: inAnother}
	texts      = map[string][]string{"k": {"a", "b"}}
	given      = &User{Name: "a"}
	kept       *User
	withMethod = User{Name: "a"}
	withCopy   = User{Name: "a"}
	replaced   = User{Name: "a"}
	counted    = map[string]int{}
	pure       = map[string]string{"k": "a"}
	longer     = []string{"a", "b"}
	array      = [...]string{"a", "b"}
	sliced     = [...]string{"a", "b"}
	asAKey     = &User{Name: "a"}
	handedOut  = []item{{Name: "a"}}
	asAnOption = []item{{Name: "a"}}
	ofAStore   = []item{{Name: "a"}}
	ofAReader  = []item{{Name: "a"}}
	handedOn   = []item{{Name: "a"}}
	ofAMenu    = []item{{Name: "a"}}
	inALoop    = []item{{Name: "a"}}
	inBoth     = []item{{Name: "a"}}
	beside     = []item{{Name: "a"}}
)

// known: ab
func onlyReadOne(u *User, n int) string { return onlyRead[0].Name + onlyRead[1].Name }

// known: a, because each round has a copy
func copiedOne(u *User, n int) string {
	for _, one := range copied {
		one.Name = "x"
	}
	return copied[0].Name
}

// known: ...
func changedOne(u *User, n int) string {
	for i := range changed {
		changed[i].Name = "x"
	}
	return changed[0].Name
}

// known: ..., because the copy has the same pointer
func pointedOne(u *User, n int) string {
	for _, one := range pointed {
		one.In.Name = "x"
	}
	return pointed[0].In.Name
}

func find(name string) *item {
	for i := range found {
		if found[i].Name == name {
			return &found[i]
		}
	}
	return nil
}

// known: ...
func foundOne(u *User, n int) string {
	if one := find("a"); one != nil {
		one.Name = "x"
	}
	return found[0].Name
}

// known: a, because only the page is another one
func inAPageOne(u *User, n int) string {
	one := page{Title: u.Name, Menu: inAPage}
	one.Title = "x"
	one.Menu = nil
	return inAPage[0].Sub[0].Name
}

func open(p *page) {
	for _, one := range p.Menu {
		one.Sub[0].Name = "x"
	}
}

// known: ...
func alsoInAPage(u *User, n int) string {
	open(&page{Title: u.Name, Menu: alsoInOne})
	return alsoInOne[0].Sub[0].Name
}

// known: ...
func inAnotherVariable(u *User, n int) string {
	other.Menu[0].Name = "x"
	return inAnother[0].Name
}

// known: ...
func listInAMap(u *User, n int) string {
	all := texts["k"]
	all[0] = "x"
	return texts["k"][0]
}

// known: ...
func givenToUnknownCode(u *User, n int) string {
	load(given)
	return given.Name
}

func keep(u *User) { kept = u }

// known: ..., because the variable of the package has it too
func keptInAVariable(u *User, n int) string {
	one := &User{Name: "a"}
	keep(one)
	kept.Name = "x"
	return one.Name
}

// known: ...
func changedByAMethod(u *User, n int) string {
	withMethod.rename("x")
	return withMethod.Name
}

// known: a
func copiedByAMethod(u *User, n int) string {
	one := withCopy.renamed("x")
	one.rename("y")
	return withCopy.Name
}

// known: ...
func replacedByAnother(u *User, n int) string {
	at := &replaced
	*at = User{Name: "x"}
	return replaced.Name
}

// known: (yes|no)
func countedInAMap(u *User, n int) string {
	counted["a"]++
	if counted["a"] > 0 {
		return "yes"
	}
	return "no"
}

// known: a
func givenToAMapOfItsOwn(u *User, n int) string {
	all := map[string]string{}
	for name, one := range pure {
		all[name] = one + "x"
	}
	return pure["k"]
}

// known: ..., because append can write into the list if it is only a part
func appendedToAPartOfIt(u *User, n int) string {
	_ = append(longer[:1], "x")
	return longer[1]
}

// known: a, because an array is copied
func copyOfAnArray(u *User, n int) string {
	all := array
	all[0] = "x"
	return array[0]
}

// known: ...
func partOfAnArrayOfThePackage(u *User, n int) string {
	all := sliced[:]
	all[0] = "x"
	return sliced[0]
}

// known: ...
func asAKeyOfAMap(u *User, n int) string {
	for key := range map[*User]bool{asAKey: true} {
		key.Name = "x"
	}
	return asAKey.Name
}

func firstOf(all []item) *item { return &all[0] }

// known: ...
func handedOnByWhatGetsIt(u *User, n int) string {
	firstOf(handedOn).Name = "x"
	return handedOn[0].Name
}

func menu() []item { return ofAMenu }

func changeMenu() { menu()[0].Name = "x" }

// known: ..., because a function hands it on, and another one changes it
func handedOnToAnother(u *User, n int) string {
	changeMenu()
	return ofAMenu[0].Name
}

func renameAll(all []item) {
	for i := range all {
		all[i].Name = "x"
	}
}

// known: ..., because the next round has it
func changedInTheNextRound(u *User, n int) string {
	var all []item
	for range 2 {
		renameAll(all)
		all = inALoop
	}
	return inALoop[0].Name
}

func samePage(p *page) *page { return p }

// known: ..., because both are the same page
func inTheSamePage(u *User, n int) string {
	one := &page{}
	two := samePage(one)
	two.Menu = inBoth
	one.Menu[0].Name = "x"
	return inBoth[0].Name
}

// known: a
func besideAnotherOne(u *User, n int) string {
	renameAll([]item{{Name: "b"}})
	return beside[0].Name
}

type handler struct{ get func() []item }

func (h handler) serve() { h.get()[0].Name = "x" }

func handOut() []item { return handedOut }

// known: ..., because a function gives it to anything that calls it
func handedOutByAFunction(u *User, n int) string {
	handler{get: handOut}.serve()
	return handedOut[0].Name
}

type option func(*page)

func withMenu(all []item) option { return func(p *page) { p.Menu = all } }

func newPage(all ...option) *page {
	p := &page{}
	for _, set := range all {
		set(p)
	}
	return p
}

// known: ...
func putIntoWhatAFunctionGets(u *User, n int) string {
	newPage(withMenu(asAnOption)).Menu[0].Name = "x"
	return asAnOption[0].Name
}

type store struct{ all []item }

func newStore() *store { return &store{all: ofAStore} }

func (s *store) change() { s.all[0].Name = "x" }

// known: ...
func changedByAStore(u *User, n int) string {
	newStore().change()
	return ofAStore[0].Name
}

type reader struct{ all []item }

func newReader() *reader { return &reader{all: ofAReader} }

func (r *reader) first() string { return r.all[0].Name }

// known: aa
func onlyReadByAMethod(u *User, n int) string { return newReader().first() + ofAReader[0].Name }
