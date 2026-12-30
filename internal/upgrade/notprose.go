package upgrade

// NotProse takes the prefix from `tw-not-prose`, which the plugin for typography looks for
// without one in Tailwind 4.
type NotProse struct {
	Prefix string
	Has    func(class string) bool // whether Tailwind 3 has rules for a class
}

// Upgrade changes the classes of an element.
func (n *NotProse) Upgrade(classes []*Class, _ func(c *Class, message string)) {
	for _, c := range classes {
		if c.Name == n.Prefix+"not-prose" && n.Has(n.Prefix+"prose") {
			c.Replace("not-prose")
		}
	}
}
