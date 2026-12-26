package go4windjs_test

import (
	"testing"

	"github.com/gav4you/go4wind/go4windjs"
	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
)

// TestRecorded builds the stylesheets in Tailwind's own tests whose configs
// package tailwind cannot read by itself.
func TestRecorded(t *testing.T) {
	plain, err := recorded.Tailwind3("../testdata", tailwind.ReadConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	suites, err := recorded.Tailwind3("../testdata", go4windjs.ReadConfig)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range suites {
		for j, c := range s.Cases {
			if plain[i].Cases[j].Check().Unread == "" {
				continue
			}
			t.Run(c.Name, func(t *testing.T) {
				c.Test(t)
			})
		}
	}
}

// TestRecorded4 builds the stylesheets in the tests of Tailwind 4, those with
// plugins and configs among them.
func TestRecorded4(t *testing.T) {
	suites, err := recorded.Tailwind4("../testdata", go4windjs.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range suites[0].Cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			if r := c.Check(); r.Unread != "" {
				t.Errorf("%s", r.Unread)
			}
			c.Test(t)
		})
	}
}

// TestConfigs builds random projects for Tailwind 4 with a config or with
// plugins of their own.
func TestConfigs(t *testing.T) {
	cases, err := recorded.Configs("../testdata", go4windjs.LoadModule)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			if r := c.Check(); r.Unread != "" {
				t.Errorf("%s", r.Unread)
			}
			c.Test(t)
		})
	}
}

// TestLoadingRandom reads the configs of random projects that import files in every way.
func TestLoadingRandom(t *testing.T) {
	cases, err := recorded.Loading3("../testdata", go4windjs.ReadConfig)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			spacing, err := c.Build()
			if spacing != c.Want || (err != nil) != (c.Error != "") {
				t.Errorf("got %s %v\nwant %s %s", spacing, err, c.Want, c.Error)
			}
		})
	}
}
