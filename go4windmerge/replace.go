package go4windmerge

import "slices"

// replaced reports whether a class goes because of the later ones: because one of
// them replaces it, or because those that are left do so together. The one can have
// gone itself. In "skew-x-3 transform-none skew-y-3" transform-none replaced skew-x-3
// before skew-y-3 replaced that.
func (c *class) replaced(later, left []*class) bool {
	if c.covered(left) {
		return true
	}
	for i := range later {
		if c.covered(later[i : i+1]) {
			return true
		}
	}
	return false
}

// replacedBy returns the classes that replace this one, as few as it takes.
func (c *class) replacedBy(later, left []*class) []*class {
	if !c.covered(left) {
		left = nil
		for i := range later {
			if left == nil && c.covered(later[i:i+1]) {
				left = later[i : i+1]
			}
		}
	}
	for i := 0; i < len(left); {
		if fewer := slices.Delete(slices.Clone(left), i, i+1); c.covered(fewer) {
			left = fewer
		} else {
			i++
		}
	}
	return left
}

// covered reports whether other classes set all that this one sets.
func (c *class) covered(others []*class) bool {
	if c.like != 0 && slices.ContainsFunc(others, func(o *class) bool { return o.like == c.like }) {
		return true
	}
	if c.stays {
		return false
	}
	left, off := false, false
	for i := range c.sets {
		p := &c.sets[i]
		var by sides
		for _, o := range others {
			gives, none := o.replaces(p, c)
			by, off = by|gives, off || none
		}
		if p.needs&^by.with() != 0 {
			if !p.beside {
				return false
			}
			left = true
		}
	}
	// Without the property that it is for, the time of a transition does nothing.
	if left && !off {
		return false
	}
	for i := range c.vars {
		if !c.free(&c.vars[i], others) {
			return false
		}
	}
	return true
}

// replaces returns which sides of a part of another class this one replaces, and
// whether it does so with "none".
func (c *class) replaces(p *setting, other *class) (by sides, off bool) {
	if p.what == 0 {
		return 0, false
	}
	for _, sets := range [...]settings{c.sets, c.vars} {
		for i := range sets {
			q := &sets[i]
			if q.what != p.what || q.depth > p.depth {
				continue
			}
			if p.beside {
				by |= q.fills
			}
			if q.gives != 0 && !(p.open && q.value != p.value && c.feeds(other)) {
				by |= q.gives
				off = off || q.value == none
			}
		}
	}
	return by, off
}

// feeds reports whether a class sets a variable that another one reads and doesn't
// set. Then the two can work together although both set the same, to different
// values, as "scale-3d scale-50" do.
func (c *class) feeds(other *class) bool {
	for _, sets := range [...]settings{c.vars, c.sets} {
		for i := range sets {
			if sets[i].name != 0 && slices.Contains(other.takes, sets[i].name) {
				return true
			}
		}
	}
	return false
}

// free reports whether no other class needs a variable that this one sets. In
// Tailwind 4, "ring-2 shadow-lg" both set the shadow, to one value with the
// variables of both in it, so shadow-lg doesn't replace the ring.
func (c *class) free(v *setting, others []*class) bool {
	needed := false
	for _, o := range others {
		if v.what != 0 && (o.sets.has(v.what) || o.vars.has(v.what)) {
			return true // that one sets it, too
		}
		needed = needed || slices.Contains(o.reads, v.name) && slices.ContainsFunc(o.sets, func(q setting) bool {
			return q.what != 0 && q.gives != 0 && (c.sets.has(q.what) || c.vars.has(q.what))
		})
	}
	return !needed
}
