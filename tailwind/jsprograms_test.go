package tailwind

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
)

// TestConfigPrograms runs random programs in a config, and expects what Node
// makes of them. They are recorded in a file by reference/fuzz/programs.mjs, or
// in another one that CONFIG_PROGRAMS names. The reader may refuse a program,
// but not many, and none of the examples in reference/fuzz/programs.txt.
func TestConfigPrograms(t *testing.T) {
	var data struct {
		Start string
		Files map[string]string // others that the programs can read
		Cases []struct{ Name, Src, Want, Error string }
	}
	readJSON(t, cmp.Or(os.Getenv("CONFIG_PROGRAMS"), "../testdata/random/programs.json.gz"), &data)
	refused := map[string]int{}
	n := 0
	for _, c := range data.Cases {
		files := map[string]string{"/p/tailwind.config.js": data.Start + "module.exports = { x: " + c.Src + " }"}
		maps.Copy(files, data.Files)
		read := readFiles(files)
		config, err := ReadConfigFile("/p/tailwind.config.js", read)
		var unsupported *UnsupportedError
		if errors.As(err, &unsupported) {
			if strings.HasPrefix(c.Name, "example-") {
				t.Errorf("%s\nis refused: %v", c.Src, err)
			}
			refused[unsupported.What]++
			n++
			continue
		}
		var got string
		if err == nil {
			got, _ = config.lookup("x").(string)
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
