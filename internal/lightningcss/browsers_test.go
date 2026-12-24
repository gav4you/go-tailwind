// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"slices"
	"strings"
	"testing"
)

func TestParseBrowsers(t *testing.T) {
	for _, c := range []struct {
		names string
		want  Browsers
	}{
		{"", Browsers{}},
		{"chrome 99, safari 15.4", Browsers{Chrome: 99 << 16, Safari: 15<<16 | 4<<8}},
		{" Chrome>=99,IOS_SAF  >= 15.4.1,ie11", Browsers{Chrome: 99 << 16, IOSSaf: 15<<16 | 4<<8 | 1, IE: 11 << 16}},
		{"firefox 100, firefox 97, firefox 98.0", Browsers{Firefox: 97 << 16}},
		{"android 4.4, edge 15, opera 12.1, samsung 5", Browsers{Android: 4<<16 | 4<<8, Edge: 15 << 16, Opera: 12<<16 | 1<<8, Samsung: 5 << 16}},
	} {
		var names []string
		if c.names != "" {
			names = strings.Split(c.names, ",")
		}
		if got, err := ParseBrowsers(names); err != nil || got != c.want {
			t.Errorf("%q: got %+v and the error %v, want %+v", c.names, got, err, c.want)
		}
	}
	for name, want := range map[string]string{
		"netscape 4":      `"netscape" is not one of the browsers android, chrome, edge, firefox, ie, ios_saf, opera, safari, samsung`,
		"":                `"" is not a browser with its oldest version, such as chrome 99`,
		"chrome":          `"chrome" is not a browser`,
		"chrome 0":        `"chrome 0" is not a browser`,
		"chrome 99.1.2.3": `"chrome 99.1.2.3" is not a browser`,
		"chrome 9999":     `"chrome 9999" is not a browser`,
		"chrome < 99":     `"chrome < 99" is not a browser`,
		"last 2 versions": `"last 2 versions" is not a browser`,
	} {
		if got, err := ParseBrowsers([]string{"ie 11", name}); err == nil || !strings.HasPrefix(err.Error(), want) || got != (Browsers{}) {
			t.Errorf("%q: got %+v and the error %v, want %s", name, got, err, want)
		}
	}
}

func TestBrowsersBefore(t *testing.T) {
	b := Browsers{Android: 100 << 16, Chrome: 98 << 16, IE: 11 << 16, IOSSaf: 15<<16 | 3<<8 | 1, Safari: 15<<16 | 4<<8}
	if got, want := b.Before(CascadeLayers), []string{"chrome 98", "ie 11", "ios_saf 15.3.1"}; !slices.Equal(got, want) {
		t.Errorf("without cascade layers: got %q, want %q", got, want)
	}
	if got, want := b.Before(Browsers{}), []string{"android 100", "chrome 98", "ie 11", "ios_saf 15.3.1", "safari 15.4"}; !slices.Equal(got, want) {
		t.Errorf("all: got %q, want %q", got, want)
	}
}

// TestOlderBrowsers: an older browser never takes a prefix away from those that
// Tailwind is made for, as long as it has cascade layers.
func TestOlderBrowsers(t *testing.T) {
	own := *Tailwind4Targets.Browsers
	for feature := range prefixTable().Features {
		if had, has := prefixesFor(feature, own), prefixesFor(feature, own.With(CascadeLayers)); had&^has != 0 {
			t.Errorf("%s: %s is lost", feature, had&^has)
		}
	}
}
