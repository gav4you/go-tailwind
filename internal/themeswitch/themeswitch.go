// Package themeswitch has the script with which people choose the theme of a page.
package themeswitch

import (
	_ "embed"
	"strings"
	"sync"
)

// Script is for the <head> of a page. This is how somebody gets it who wants it as a file.
//
//go:embed switch.js
var Script string

// Short returns it without its comments and indentation, for a page.
var Short = sync.OnceValue(func() string {
	var b strings.Builder
	for line := range strings.Lines(Script) {
		line, _, _ = strings.Cut(" "+strings.TrimSpace(line), " // ")
		if line = strings.TrimSpace(line); line != "" {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
})
