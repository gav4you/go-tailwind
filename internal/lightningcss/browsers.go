// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Browsers holds the oldest version of each browser that a style sheet has to
// work in (major<<16 | minor<<8 | patch), or 0 for one that does not matter.
type Browsers struct {
	Android, Chrome, Edge, Firefox, IE, IOSSaf, Opera, Safari, Samsung uint32
}

// CascadeLayers are the first versions that know @layer (caniuse.com/css-cascade-layers).
// Internet Explorer never did.
var CascadeLayers = Browsers{
	Android: 99 << 16, Chrome: 99 << 16, Edge: 99 << 16, Firefox: 97 << 16, IOSSaf: 15<<16 | 4<<8,
	Opera: 86 << 16, Safari: 15<<16 | 4<<8, Samsung: 18 << 16,
}

// browserNames are browserslist's names for them.
var browserNames = []string{"android", "chrome", "edge", "firefox", "ie", "ios_saf", "opera", "safari", "samsung"}

var browserRe = lazyregexp.New(`^([a-z_]+)\s*(?:>=\s*)?([1-9]\d{0,2})(?:\.(\d{1,2}))?(?:\.(\d{1,2}))?$`)

// ParseBrowsers reads names of browsers with their oldest versions, such as
// "chrome 99" and "safari 15.4".
func ParseBrowsers(names []string) (b Browsers, err error) {
	for _, name := range names {
		name = strings.TrimSpace(name)
		m := browserRe.FindStringSubmatch(strings.ToLower(name))
		if m == nil {
			return Browsers{}, fmt.Errorf("%q is not a browser with its oldest version, such as chrome 99", name)
		}
		if !slices.Contains(browserNames, m[1]) {
			return Browsers{}, fmt.Errorf("%q is not one of the browsers %s", m[1], strings.Join(browserNames, ", "))
		}
		var version uint32
		for _, part := range m[2:] {
			n, _ := strconv.ParseUint(part, 10, 16) // 0 without one
			version = version<<8 | uint32(n)
		}
		var one Browsers
		*one.version(m[1]) = version
		b = b.With(one)
	}
	return b, nil
}

// With returns the browsers of both. Of one that is in both, the older version
// counts.
func (b Browsers) With(other Browsers) Browsers {
	for _, name := range browserNames {
		v := b.version(name)
		if o := other.get(name); *v == 0 || o != 0 && o < *v {
			*v = o
		}
	}
	return b
}

// Before returns those that are older than in first, such as "chrome 90". So are
// those that first does not have.
func (b Browsers) Before(first Browsers) (list []string) {
	for _, name := range browserNames {
		if v, min := b.get(name), first.get(name); v != 0 && (min == 0 || v < min) {
			list = append(list, name+" "+versionName(v))
		}
	}
	return list
}

// versionName writes a version without the zeros at its end.
func versionName(v uint32) string {
	name := fmt.Sprintf("%d.%d.%d", v>>16, v>>8&0xff, v&0xff)
	return strings.TrimSuffix(strings.TrimSuffix(name, ".0"), ".0")
}

func (b Browsers) get(name string) uint32 { return *b.version(name) }

func (b *Browsers) version(name string) *uint32 {
	switch name {
	case "android":
		return &b.Android
	case "chrome":
		return &b.Chrome
	case "edge":
		return &b.Edge
	case "firefox":
		return &b.Firefox
	case "ie":
		return &b.IE
	case "ios_saf":
		return &b.IOSSaf
	case "opera":
		return &b.Opera
	case "safari":
		return &b.Safari
	case "samsung":
		return &b.Samsung
	}
	panic("lightningcss: unknown browser " + name)
}
