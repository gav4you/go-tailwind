//go:build !windows

package jslang

import "os"

func setting() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value, ok := os.LookupEnv(name); ok {
			return value
		}
	}
	return "C"
}
