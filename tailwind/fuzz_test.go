package tailwind

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzBuild looks for input that makes a build crash or never end:
//
//	go test -run XXX -fuzz FuzzBuild ./tailwind
func FuzzBuild(f *testing.F) {
	for _, name := range []string{"apply", "layers"} {
		var cases []struct{ CSS, Content string }
		readJSON(f, "../testdata/"+name+"/cases.json", &cases)
		for _, c := range cases {
			f.Add(c.CSS, c.Content)
		}
	}
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, css, classes string) {
		_, _ = Build(cfg, css, strings.Fields(classes)) // an error is fine
	})
}

// FuzzReadConfig does the same for a tailwind.config.js.
func FuzzReadConfig(f *testing.F) {
	// An endless loop stops at the limit after 20 seconds, which looks like one that never does.
	defer func(max int) { maxSteps = max }(maxSteps)
	maxSteps = 1_000_000
	for _, folder := range []string{"config", "config-values"} {
		err := filepath.WalkDir("../testdata/"+folder, func(path string, _ fs.DirEntry, err error) error {
			if ext := filepath.Ext(path); err != nil || ext != ".js" && ext != ".ts" {
				return err
			}
			src, err := os.ReadFile(path)
			f.Add(string(src))
			return err
		})
		if err != nil {
			f.Fatal(err)
		}
	}
	// The full number takes half a minute for a loop that never ends. go test calls that a
	// crash if its own time is over before.
	defer func(most int) { maxSteps = most }(maxSteps)
	maxSteps = 1_000_000
	f.Fuzz(func(t *testing.T, src string) {
		_, _ = LoadConfigFile("tailwind.config.js", func(name string) ([]byte, error) {
			if filepath.Base(name) != "tailwind.config.js" {
				return nil, fs.ErrNotExist
			}
			return []byte(src), nil
		})
	})
}
