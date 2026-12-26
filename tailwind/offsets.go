package tailwind

// Port of tailwindcss src/lib/offsets.js: the sort key of every generated rule.

import (
	"math/big"
	"sort"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jssort"
)

var layerPositions = map[string]int{
	"defaults": 0, "base": 1, "components": 2, "utilities": 3, "user": 4, "variants": 5,
}

type ruleOffset struct {
	layer          string
	parentLayer    string
	arbitrary      int
	variants       *big.Int
	parallelIndex  int64
	index          int64
	propertyOffset int64
	property       string
	options        []*variantOption
}

type variantOption struct {
	id       any
	sort     func(a, b VariantValue) int
	value    any
	modifier any
	variant  *big.Int
}

type offsets struct {
	next                map[string]int64
	reservedVariantBits uint
	variantOffsets      map[string]*big.Int
	variantOrder        []string // insertion order of variantOffsets keys
}

func newOffsets() *offsets {
	return &offsets{next: map[string]int64{}, variantOffsets: map[string]*big.Int{}}
}

var bigZero = big.NewInt(0)

func (o *offsets) create(layer string) ruleOffset {
	idx := o.next[layer]
	o.next[layer]++
	return ruleOffset{layer: layer, parentLayer: layer, variants: bigZero, index: idx}
}

func (o *offsets) arbitraryProperty(name string) ruleOffset {
	r := o.create("utilities")
	r.arbitrary = 1
	r.property = name
	return r
}

func (o *offsets) forVariant(variant string, index int) ruleOffset {
	off, ok := o.variantOffsets[variant]
	if !ok {
		panic("Cannot find offset for unknown variant " + variant)
	}
	r := o.create("variants")
	r.variants = new(big.Int).Lsh(off, uint(index))
	return r
}

func maxBig(a, b *big.Int) *big.Int {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a.Cmp(b) > 0 {
		return a
	}
	return b
}

func (o *offsets) applyVariantOffset(rule, variant ruleOffset, opt *variantOption) ruleOffset {
	opt.variant = variant.variants
	r := rule
	r.layer = "variants"
	if rule.layer != "variants" {
		r.parentLayer = rule.layer
	}
	r.variants = new(big.Int).Or(rule.variants, variant.variants)
	if opt.sort != nil {
		r.options = append([]*variantOption{opt}, rule.options...)
	} else {
		r.options = rule.options
	}
	if variant.parallelIndex > rule.parallelIndex {
		r.parallelIndex = variant.parallelIndex
	}
	return r
}

func (o *offsets) applyParallelOffset(off ruleOffset, idx int) ruleOffset {
	off.parallelIndex = int64(idx)
	return off
}

func (o *offsets) recordVariants(variants []string, getLength func(string) int) {
	for _, v := range variants {
		o.recordVariant(v, getLength(v))
	}
}

func (o *offsets) recordVariant(variant string, fnCount int) ruleOffset {
	if _, ok := o.variantOffsets[variant]; !ok {
		o.variantOrder = append(o.variantOrder, variant)
	}
	o.variantOffsets[variant] = new(big.Int).Lsh(big.NewInt(1), o.reservedVariantBits)
	o.reservedVariantBits += uint(fnCount)
	r := o.create("variants")
	r.variants = o.variantOffsets[variant]
	return r
}

func (o *offsets) compare(a, b ruleOffset) int {
	if a.layer != b.layer {
		return layerPositions[a.layer] - layerPositions[b.layer]
	}
	if a.parentLayer != b.parentLayer {
		return layerPositions[a.parentLayer] - layerPositions[b.parentLayer]
	}
	for _, ao := range a.options {
		for _, bo := range b.options {
			if ao.id != bo.id || ao.sort == nil || bo.sort == nil {
				continue
			}
			m := maxBig(ao.variant, bo.variant)
			if m == nil {
				m = bigZero
			}
			// mask = ~(m | (m - 1))
			mm1 := new(big.Int).Sub(m, big.NewInt(1))
			mask := new(big.Int).Not(new(big.Int).Or(m, mm1))
			av := new(big.Int).And(a.variants, mask)
			bv := new(big.Int).And(b.variants, mask)
			if av.Cmp(bv) != 0 {
				continue
			}
			if r := ao.sort(VariantValue{ao.value, ao.modifier}, VariantValue{bo.value, bo.modifier}); r != 0 {
				if r == sortNaN {
					return 0
				}
				return r
			}
		}
	}
	if c := a.variants.Cmp(b.variants); c != 0 {
		return c
	}
	if a.parallelIndex != b.parallelIndex {
		return sign64(a.parallelIndex - b.parallelIndex)
	}
	if a.arbitrary != b.arbitrary {
		return a.arbitrary - b.arbitrary
	}
	if a.propertyOffset != b.propertyOffset {
		return sign64(a.propertyOffset - b.propertyOffset)
	}
	return sign64(a.index - b.index)
}

func sign64(x int64) int {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

type sortedRule struct {
	sort ruleOffset
	node *Node
}

// recalculateVariantOffsets remaps arbitrary variants into alphabetical order.
func (o *offsets) recalculateVariantOffsets() [][2]*big.Int {
	var names []string
	for _, v := range o.variantOrder {
		if len(v) > 0 && v[0] == '[' {
			names = append(names, v)
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return utf16Less(names[i], names[j]) })
	var offs []*big.Int
	for _, n := range names {
		offs = append(offs, o.variantOffsets[n])
	}
	sorted := append([]*big.Int{}, offs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Cmp(sorted[j]) < 0 })
	var mapping [][2]*big.Int
	for i, n := range names {
		old := o.variantOffsets[n]
		if old.Cmp(sorted[i]) != 0 {
			mapping = append(mapping, [2]*big.Int{old, sorted[i]})
		}
	}
	return mapping
}

// remapBitfield ports lib/remap-bitfield.js.
func remapBitfield(num *big.Int, mapping [][2]*big.Int) *big.Int {
	oldMask := new(big.Int)
	newMask := new(big.Int)
	for _, m := range mapping {
		if new(big.Int).And(num, m[0]).Sign() != 0 {
			oldMask.Or(oldMask, m[0])
			newMask.Or(newMask, m[1])
		}
	}
	return new(big.Int).Or(new(big.Int).AndNot(num, oldMask), newMask)
}

func (o *offsets) sortRules(list []*sortedRule) []*sortedRule {
	if mapping := o.recalculateVariantOffsets(); len(mapping) > 0 {
		for _, r := range list {
			r.sort.variants = remapBitfield(r.sort.variants, mapping)
		}
	}
	// arbitrary properties in alphabetical order
	known := map[string]bool{}
	for _, r := range list {
		if r.sort.arbitrary == 1 {
			known[r.sort.property] = true
		}
	}
	if len(known) > 0 {
		var props []string
		for p := range known {
			props = append(props, p)
		}
		sort.Slice(props, func(i, j int) bool { return utf16Less(props[i], props[j]) })
		pos := map[string]int64{}
		for i, p := range props {
			pos[p] = int64(i + 1)
		}
		for _, r := range list {
			r.sort.propertyOffset = pos[r.sort.property]
		}
	}
	return jssort.Sort(list, func(a, b *sortedRule) int { return o.compare(a.sort, b.sort) })
}

// utf16Less compares strings by UTF-16 code units like JS < on strings.
func utf16Less(a, b string) bool {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	if i == len(a) || i == len(b) {
		return len(a) < len(b)
	}
	if a[i] < utf8.RuneSelf && b[i] < utf8.RuneSelf {
		return a[i] < b[i]
	}
	for i > 0 && !(utf8.RuneStart(a[i]) && utf8.RuneStart(b[i])) {
		i--
	}
	for a, b = a[i:], b[i:]; a != "" && b != ""; {
		x, n := utf8.DecodeRuneInString(a)
		y, m := utf8.DecodeRuneInString(b)
		if x != y {
			if high, other := firstUnit(x), firstUnit(y); high != other {
				return high < other
			}
			return x < y
		}
		a, b = a[n:], b[m:]
	}
	return len(a) < len(b)
}

// firstUnit is the first UTF-16 unit of a character.
func firstUnit(r rune) rune {
	if high, _ := utf16.EncodeRune(r); high != unicode.ReplacementChar {
		return high
	}
	return r
}
