package tailwind

import (
	"os"
	"path/filepath"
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

// TestNegativeTheme: theme(…) can be negative, like var(…).
// https://github.com/tailwindlabs/tailwindcss/pull/19928
func TestNegativeTheme(t *testing.T) {
	if got, ok := negateValue("theme(margin.1)"); got != "calc(theme(margin.1) * -1)" {
		t.Errorf("negateValue: %q, %v", got, ok)
	}
	file := filepath.Join(t.TempDir(), "tailwind.config.js")
	if err := os.WriteFile(file, []byte("module.exports = { theme: { spacing: { 1: '0.25rem' } } }"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigFile(file, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Build(cfg, "@tailwind utilities", []string{"-mt-[theme(spacing.1)]"})
	want := ".-mt-\\[theme\\(spacing\\.1\\)\\] {\n  margin-top: calc(0.25rem * -1)\n}"
	if err != nil || got != want {
		t.Errorf("%v\n%s\nwant\n%s", err, got, want)
	}
}
