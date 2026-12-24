// Package goenv says how the go command is set, without running it, which takes
// longer than the rest of a small build.
package goenv

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// Settings returns the settings of the go command: environment variables, or
// what "go env -w" wrote.
func Settings() func(name string) string {
	file := os.Getenv("GOENV")
	if file == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			file = filepath.Join(dir, "go", "env")
		}
	}
	written := map[string]string{}
	if file != "" && file != "off" {
		text, _ := jsmodule.FromDisk(file)
		for line := range strings.Lines(string(text)) {
			if name, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok {
				written[name] = value
			}
		}
	}
	return func(name string) string {
		if value := os.Getenv(name); value != "" {
			return value
		}
		return written[name]
	}
}

// ModuleCache returns the folder for the modules that the go command downloads.
func ModuleCache(setting func(name string) string) string {
	if cache := setting("GOMODCACHE"); cache != "" {
		return cache
	}
	path, _, _ := strings.Cut(setting("GOPATH"), string(filepath.ListSeparator))
	if path == "" {
		path, _ = os.UserHomeDir()
		path = filepath.Join(path, "go")
	}
	return filepath.Join(path, "pkg", "mod")
}

// BuildCache returns the folder for the packages that the go command compiles, or
// "" if there is none.
func BuildCache(setting func(name string) string) string {
	if cache := setting("GOCACHE"); cache != "" {
		return cache
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "go-build")
}
