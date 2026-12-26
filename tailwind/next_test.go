package tailwind

import (
	"slices"
	"testing"
)

// These tests are for changes on Tailwind's branch v3 that are in no release yet.

// TestQuotedVariants: a variant with quotes can come after another one, in an attribute
// with the other quotes.
// https://github.com/tailwindlabs/tailwindcss/pull/20374
func TestQuotedVariants(t *testing.T) {
	e := NewExtractor(&Config{Separator: ":"})
	for line, want := range map[string]string{
		`<div class="focus-visible:[&:not([aria-selected='true'])]:bg-red-500"></div>`: `focus-visible:[&:not([aria-selected='true'])]:bg-red-500`,
		`<div class='hover:[&:not([aria-selected="true"])]:bg-red-500'></div>`:         `hover:[&:not([aria-selected="true"])]:bg-red-500`,
		`<div class="md:hover:[&:not([data-a='b'])]:-mt-1 flex"></div>`:                `md:hover:[&:not([data-a='b'])]:-mt-1`,
	} {
		found, inBuild := slices.Contains(e.ExtractLine(line), want), slices.Contains(slices.Collect(e.candidates(line)), want)
		if !found || !inBuild {
			t.Errorf("%s: %s is found: %v, in a build: %v", line, want, found, inBuild)
		}
	}
}
