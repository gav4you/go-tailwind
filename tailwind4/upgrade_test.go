package tailwind4

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// upgradeClasses are class names of Tailwind 3 with what Tailwind's upgrade tool makes of
// them, in a project with this stylesheet and prefix. It is nil where the tool stops.
type upgradeClasses struct {
	CSS, Prefix string
	Classes     map[string]*string
}

// With a prefix, Tailwind's tool looks for `shadow` in place of `tw-shadow`, and leaves these as
// they are although they look different in version 4.
var missedWithPrefix = regexp.MustCompile(`(^|[:!])tw-((inset-|drop-)?shadow|rounded|(backdrop-)?blur|ring|outline)(-xs|-sm)?!?$`)

// TestUpgradeClasses compares with Tailwind's upgrade tool, for the class names in its tests and
// for random ones. More random ones are made with reference/tailwind4/upgrade.mjs.
func TestUpgradeClasses(t *testing.T) {
	var data struct{ Classes, Random []upgradeClasses }
	file := "upgrade.json.gz"
	if other := os.Getenv("GO4WIND_UPGRADE"); other != "" {
		file = other
	}
	readRecorded(t, filepath.Join("../testdata/tailwind4", file), &data)
	for _, part := range slices.Concat(data.Classes, data.Random) {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			u, err := NewUpgrader(part.CSS, Options{}, UpgradeOptions{Prefix: part.Prefix, Respell: true, NewLook: true, LikeTailwind: true})
			if err != nil {
				t.Fatal(err)
			}
			differ := 0
			for _, name := range slices.Sorted(maps.Keys(part.Classes)) {
				want := part.Classes[name]
				if got := u.Class(name); want != nil && got != *want && !missedWithPrefix.MatchString(name) {
					if differ++; differ <= 20 {
						t.Errorf("%s: got %s, Tailwind %s", name, got, *want)
					}
				}
			}
			if differ > 20 {
				t.Errorf("%d differ", differ)
			}
		})
	}
}
