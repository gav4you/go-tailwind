package main

import (
	"slices"
	"testing"
)

func TestMissing(t *testing.T) {
	n := names{"card": true, "open": true, "alert-": true, "-button": true, "w-1": true, "2": true}
	for _, c := range []struct {
		selector string
		missing  []string
	}{
		{".card", nil},
		{".card.old", []string{"old"}},
		{".old, .card", nil},
		{".old, .older:hover", []string{"old", "older"}},
		{".alert-error", nil}, // "alert-" + kind
		{".big-button", nil},  // size + "-button"
		{`.w-1\/2`, nil},      // the words around the slash
		{".card:not(.old) > a", nil},
		{".card:is(.old, .open)", nil},
		{".card:is(.old, .older)", []string{"old", "older"}},
		{"li:nth-child(2n+1) .old", []string{"old"}},
		{`a[href=".old"]::after`, nil},
		{"#old h1", nil},
	} {
		if got := missing(c.selector, n.has); !slices.Equal(got, c.missing) {
			t.Errorf("%s: %q, want %q", c.selector, got, c.missing)
		}
	}
}
