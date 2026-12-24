// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of lightningcss 1.0.0-alpha.72's targets.rs, vendor_prefix.rs and
// the lookups of compat.rs and prefixes.rs. The tables themselves are data
// (data/*.json), exported from the crate by
// reference/export-lightningcss-tables.cjs.

package lightningcss

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// VendorPrefix is lightningcss's VendorPrefix bitflags.
type VendorPrefix uint8

const (
	PrefixNone   VendorPrefix = 0b00000001
	PrefixWebKit VendorPrefix = 0b00000010
	PrefixMoz    VendorPrefix = 0b00000100
	PrefixMs     VendorPrefix = 0b00001000
	PrefixO      VendorPrefix = 0b00010000
	prefixAll                 = PrefixNone | PrefixWebKit | PrefixMoz | PrefixMs | PrefixO
)

func (p VendorPrefix) Contains(q VendorPrefix) bool { return p&q == q }

// OrNone returns p, or PrefixNone when p is empty.
func (p VendorPrefix) OrNone() VendorPrefix { return p.Or(PrefixNone) }

func (p VendorPrefix) Or(q VendorPrefix) VendorPrefix {
	if p == 0 {
		return q
	}
	return p
}

// String is the single prefix as written in CSS ("" for none or a set).
func (p VendorPrefix) String() string {
	switch p {
	case PrefixWebKit:
		return "-webkit-"
	case PrefixMoz:
		return "-moz-"
	case PrefixMs:
		return "-ms-"
	case PrefixO:
		return "-o-"
	}
	return ""
}

// Each prefix in p, in lightningcss's iteration order (bit order).
func (p VendorPrefix) each(f func(VendorPrefix)) {
	for _, q := range []VendorPrefix{PrefixWebKit, PrefixMoz, PrefixMs, PrefixO, PrefixNone} {
		if p&q != 0 {
			f(q)
		}
	}
}

func prefixFromName(s string) VendorPrefix {
	switch s {
	case "WebKit":
		return PrefixWebKit
	case "Moz":
		return PrefixMoz
	case "Ms":
		return PrefixMs
	case "O":
		return PrefixO
	}
	panic("lightningcss: unknown prefix " + s)
}

// Browsers holds target versions (major<<16 | minor<<8 | patch); 0 = not a target.
type Browsers struct {
	Android, Chrome, Edge, Firefox, IE, IOSSaf, Opera, Safari, Samsung uint32
}

func (b Browsers) get(name string) uint32 {
	switch name {
	case "android":
		return b.Android
	case "chrome":
		return b.Chrome
	case "edge":
		return b.Edge
	case "firefox":
		return b.Firefox
	case "ie":
		return b.IE
	case "ios_saf":
		return b.IOSSaf
	case "opera":
		return b.Opera
	case "safari":
		return b.Safari
	case "samsung":
		return b.Samsung
	}
	panic("lightningcss: unknown browser " + name)
}

// Features is lightningcss's targets::Features bitflags.
type Features uint32

const (
	FeatNesting Features = 1 << iota
	FeatNotSelectorList
	FeatDirSelector
	FeatLangSelectorList
	FeatIsSelector
	FeatTextDecorationThicknessPercent
	FeatMediaIntervalSyntax
	FeatMediaRangeSyntax
	FeatCustomMediaQueries
	FeatClampFunction
	FeatColorFunction
	FeatOklabColors
	FeatLabColors
	FeatP3Colors
	FeatHexAlphaColors
	FeatSpaceSeparatedColorNotation
	FeatFontFamilySystemUi
	FeatDoublePositionGradients
	FeatVendorPrefixes
	FeatLogicalProperties
	FeatLightDark

	FeatSelectors    = FeatNesting | FeatNotSelectorList | FeatDirSelector | FeatLangSelectorList | FeatIsSelector
	FeatMediaQueries = FeatMediaIntervalSyntax | FeatMediaRangeSyntax | FeatCustomMediaQueries
	FeatColors       = FeatColorFunction | FeatOklabColors | FeatLabColors | FeatP3Colors | FeatHexAlphaColors | FeatSpaceSeparatedColorNotation | FeatLightDark
)

// Targets is lightningcss's Targets. A nil Browsers means no browser targets.
type Targets struct {
	Browsers *Browsers
	Include  Features
	Exclude  Features
}

// NextTargets is the target set Next 16.4.6's Turbopack gives lightningcss
// for its default browserslist "chrome 111, edge 111, firefox 111, safari
// 16.4" (turbopack-css process.rs, get_lightningcss_browser_targets), with
// include = MediaRangeSyntax | Nesting.
var NextTargets = Targets{
	Browsers: &Browsers{Chrome: 111 << 16, Edge: 111 << 16, Firefox: 111 << 16, Safari: 16<<16 | 4<<8},
	Include:  FeatMediaRangeSyntax | FeatNesting,
}

//go:embed data/compat.json
var compatJSON []byte

//go:embed data/prefixes.json
var prefixesJSON []byte

type compatEntry struct {
	Min         map[string]uint32 `json:"min"`
	Unsupported []string          `json:"unsupported"`
	Never       bool              `json:"never"`
}

type prefixRule struct {
	Browser string  `json:"browser"`
	From    *uint32 `json:"from"`
	To      *uint32 `json:"to"`
	Prefix  string  `json:"prefix"`
}

var compatTable = sync.OnceValue(func() map[string]*compatEntry {
	var c struct {
		Features map[string]*compatEntry `json:"features"`
	}
	if err := json.Unmarshal(compatJSON, &c); err != nil {
		panic(err)
	}
	return c.Features
})

// prefixData is what is in data/prefixes.json.
type prefixData struct {
	Features   map[string][]prefixRule `json:"features"`
	Flex2009   []prefixRule            `json:"is_flex_2009"`
	WebkitGrad []prefixRule            `json:"is_webkit_gradient"`
}

var prefixTable = sync.OnceValue(func() *prefixData {
	p := &prefixData{}
	if err := json.Unmarshal(prefixesJSON, p); err != nil {
		panic(err)
	}
	return p
})

// compatible is compat::Feature::is_compatible.
func compatible(feature string, b Browsers) bool {
	e := compatTable()[feature]
	if e == nil {
		panic("lightningcss: unknown compat feature " + feature)
	}
	if e.Never {
		return false
	}
	for name, min := range e.Min {
		if v := b.get(name); v != 0 && v < min {
			return false
		}
	}
	for _, name := range e.Unsupported {
		if b.get(name) != 0 {
			return false
		}
	}
	return true
}

func (r prefixRule) matches(b Browsers) bool {
	v := b.get(r.Browser)
	if v == 0 {
		return false
	}
	if r.From != nil && v < *r.From {
		return false
	}
	if r.To != nil && v > *r.To {
		return false
	}
	return true
}

// prefixesFor is prefixes::Feature::prefixes_for.
func prefixesFor(feature string, b Browsers) VendorPrefix {
	rules, ok := prefixTable().Features[feature]
	if !ok {
		panic("lightningcss: unknown prefix feature " + feature)
	}
	p := PrefixNone
	for _, r := range rules {
		if r.matches(b) {
			p |= prefixFromName(r.Prefix)
		}
	}
	return p
}

func anyRule(rules []prefixRule, b Browsers) bool {
	for _, r := range rules {
		if r.matches(b) {
			return true
		}
	}
	return false
}

func isFlex2009(b Browsers) bool       { return anyRule(prefixTable().Flex2009, b) }
func isWebkitGradient(b Browsers) bool { return anyRule(prefixTable().WebkitGrad, b) }

// IsCompatible is Targets::is_compatible.
func (t Targets) IsCompatible(feature string) bool {
	return t.Browsers == nil || compatible(feature, *t.Browsers)
}

// isPartiallyCompatible reports whether at least one of the target browsers
// supports a feature. It is false without browser targets.
func (t Targets) isPartiallyCompatible(feature string) bool {
	if t.Browsers == nil {
		return false
	}
	b := *t.Browsers
	for _, one := range []Browsers{
		{Android: b.Android}, {Chrome: b.Chrome}, {Edge: b.Edge}, {Firefox: b.Firefox}, {IE: b.IE},
		{IOSSaf: b.IOSSaf}, {Opera: b.Opera}, {Safari: b.Safari}, {Samsung: b.Samsung},
	} {
		if one != (Browsers{}) && compatible(feature, one) {
			return true
		}
	}
	return false
}

// ShouldCompile is Targets::should_compile.
func (t Targets) ShouldCompile(feature string, flag Features) bool {
	return t.Include&flag == flag || (t.Exclude&flag != flag && !t.IsCompatible(feature))
}

func (t Targets) ShouldCompileLogical(feature string) bool {
	return t.ShouldCompile(feature, FeatLogicalProperties)
}

func (t Targets) ShouldCompileSelectors() bool {
	return t.Include&FeatSelectors != 0 || (t.Exclude&FeatSelectors == 0 && t.Browsers != nil)
}

// Prefixes is Targets::prefixes.
func (t Targets) Prefixes(prefix VendorPrefix, feature string) VendorPrefix {
	if prefix.Contains(PrefixNone) && t.Exclude&FeatVendorPrefixes == 0 {
		if t.Include&FeatVendorPrefixes != 0 {
			return prefixAll
		}
		if t.Browsers != nil {
			return prefixesFor(feature, *t.Browsers)
		}
	}
	return prefix
}
