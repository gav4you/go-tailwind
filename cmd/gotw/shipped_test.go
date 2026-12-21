package main

import (
	"os"
	"strings"
	"testing"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
	"github.com/gav4you/go-tailwind/lightningcss"
	"github.com/gav4you/go-tailwind/tailwind"
)

func lines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// TestShippedSheet runs `gotw -pipeline next` end to end in Go: Postiz's
// global.scss compiled by sass "compressed" (testdata/ref/global.min.css,
// reference/make-shipped.cjs) -> Tailwind as a PostCSS plugin -> the
// lightningcss minify of Next 16's Turbopack build. The result must be the
// stylesheet the pinned Postiz image ships, byte for byte (PM decision 9a).
func TestShippedSheet(t *testing.T) {
	cfg, err := tailwind.LoadResolvedConfigFile("../../testdata/postiz-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"tailwind-scrollbar", "tailwindcss-rtl", "postiz-child"} {
		p, _ := tailwind.LookupPlugin(n)
		cfg.Plugins = append(cfg.Plugins, p)
	}
	src, err := os.ReadFile("../../testdata/ref/global.min.css")
	if err != nil {
		t.Fatal(err)
	}
	cands := append(lines(t, "../../testdata/candidates-hit.txt"), lines(t, "../../testdata/candidates-miss.txt")...)
	out, err := tailwind.BuildWith(cfg, strings.ReplaceAll(string(src), "\r\n", "\n"), cands, tailwind.Options{PostCSS: true})
	if err != nil {
		t.Fatal(err)
	}
	got := lightningcss.Run(out, lightningcss.NextTargets)
	want, err := os.ReadFile("../../testdata/ref/shipped/0hyfa9l_9i0cn.css")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		r := cssdiff.Compare(string(want), got)
		t.Fatalf("differs from the shipped sheet: %s\n%s", r.Summary(), r.Report(10))
	}
}
