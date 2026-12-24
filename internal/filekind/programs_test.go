package filekind

import (
	"strings"
	"testing"
)

func TestIsProgram(t *testing.T) {
	for start, want := range map[string]bool{
		"\x7fELF\x02\x01\x01":                     true,
		"\xcf\xfa\xed\xfe\x07":                    true,
		"\xca\xfe\xba\xbe\x00":                    true,
		"MZ\x90\x00…PE\x00\x00d":                  true,
		"MZ is short for Mozambique, PE for Peru": false,
		"#!/bin/sh":                               false,
		"ELF":                                     false,
		"":                                        false,
	} {
		content := start + strings.Repeat("\x00", 2000)
		if start == "" {
			content = ""
		}
		if got := IsProgram(content); got != want {
			t.Errorf("IsProgram(%q…) = %v", start, got)
		}
		if got := IsProgram([]byte(start)); got != want {
			t.Errorf("IsProgram(%q) = %v", start, got)
		}
	}
}
