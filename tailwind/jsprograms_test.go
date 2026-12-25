package tailwind

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"testing"
)

// TestConfigPrograms runs random programs in a config, and expects what Node
// makes of them. They are recorded in a file by reference/fuzz/programs.mjs, or
// in another one that CONFIG_PROGRAMS names. The reader may refuse a program,
// but not many.
func TestConfigPrograms(t *testing.T) {
	path := "../testdata/random/programs.json.gz"
	if other := os.Getenv("CONFIG_PROGRAMS"); other != "" {
		path = other
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Start string
		Files map[string]string // others that the programs can read
		Cases []struct{ Name, Src, Want, Error string }
	}
	if err := json.NewDecoder(z).Decode(&data); err != nil {
		t.Fatal(err)
	}
	refused := map[string]int{}
	n := 0
	for _, c := range data.Cases {
		files := map[string]string{"/p/tailwind.config.js": data.Start + "module.exports = { x: " + c.Src + " }"}
		maps.Copy(files, data.Files)
		read := readFiles(files)
		config, err := ReadConfigFile("/p/tailwind.config.js", read)
		var unsupported *UnsupportedError
		if errors.As(err, &unsupported) {
			refused[unsupported.What]++
			n++
			continue
		}
		var got string
		if err == nil {
			got, _ = config.values["x"].(string)
		}
		if (err != nil) == (c.Error != "") && got == c.Want {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			t.Errorf("%s\ngot  %s %v\nwant %s %s", c.Src, got, err, c.Want, c.Error)
		})
	}
	t.Logf("%d of %d programs refused: %v", n, len(data.Cases), refused)
	if n > len(data.Cases)/20 {
		t.Error("the reader refuses too many of these programs")
	}
}
