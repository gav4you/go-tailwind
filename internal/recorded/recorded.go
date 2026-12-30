// Package recorded compares the Go engines with npm tailwindcss, stylesheet by
// stylesheet and class by class. What the npm package makes is recorded in
// testdata/tailwind3 and testdata/tailwind4 by the scripts in reference, so
// nothing here needs Node.
//
// The tests of package tailwind use it, and tools/releases, which records a new
// version of Tailwind and reports what the engine makes of it.
package recorded

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// A Suite is a set of builds of one kind.
type Suite struct {
	Name  string
	Cases []Case
}

// A Case is one build: a stylesheet, or a list of class names.
type Case struct {
	Name    string
	Classes []string          // when it is a list of class names
	Files   map[string]string // when it is a project
	Want    string            // the CSS that Tailwind makes
	Error   string            // or the message that it stops with
	// Gap is set for a build that the engine is known to get wrong, and says why.
	Gap string
	// Build makes the same with the Go engine.
	Build func() (string, error)
}

// Key is short for the files of a project. It stays when others are recorded before it, which
// changes its name.
func (c Case) Key() string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(c.Files)) {
		fmt.Fprint(h, name, "\x00", c.Files[name], "\x00")
	}
	return hex.EncodeToString(h.Sum(nil)[:4])
}

// Size is how many stylesheets or class names the suite has.
func (s Suite) Size() int {
	n := 0
	for _, c := range s.Cases {
		n += max(len(c.Classes), 1)
	}
	return n
}

// A Result says how a build compares with Tailwind's.
type Result struct {
	// Differences is empty when the two are the same, byte for byte.
	Differences []Difference `json:",omitempty"`
	// Unread is set when the config of the case has something that only a
	// JavaScript engine can run, and says what.
	Unread string `json:",omitempty"`
}

// Check builds the case and compares. A panic is a difference too.
func (c Case) Check() (r Result) {
	defer func() {
		if p := recover(); p != nil {
			r.Differences = []Difference{{Want: outcome(c.Want, c.Error), Got: fmt.Sprintf("panic: %v", p)}}
		}
	}()
	css, err := c.Build()
	var unread *tailwind.UnsupportedError
	switch {
	case errors.As(err, &unread):
		r.Unread = unread.What
	case err != nil || c.Error != "":
		if err == nil || !sameError(err.Error(), c.Error) {
			message := ""
			if err != nil {
				message = err.Error()
			}
			r.Differences = []Difference{{Want: outcome(c.Want, c.Error), Got: outcome(css, message)}}
		}
	case css != c.Want:
		r.Differences = compare(c.Want, css, c.Classes)
	}
	return r
}

// Test fails t when the build is not the same as Tailwind's, unless that is a
// known gap. All configs and plugins in testdata can be read. New random ones,
// which TAILWIND4_CONFIGS names, can have something that go4wind refuses.
func (c Case) Test(t testing.TB) {
	t.Helper()
	r := c.Check()
	switch {
	case r.Unread != "" && os.Getenv("TAILWIND4_CONFIGS") != "":
		t.Skipf("%s needs a JavaScript engine", r.Unread)
	case r.Unread != "":
		t.Errorf("%s needs a JavaScript engine", r.Unread)
	case c.Gap != "" && len(r.Differences) > 0:
		t.Skipf("known: %s", c.Gap)
	case c.Gap != "":
		t.Errorf("this is the same as Tailwind now, but it is still in the list of known gaps: %s", c.Gap)
	}
	const most = 5
	for i, d := range r.Differences {
		if i == most {
			t.Errorf("and %d more", len(r.Differences)-most)
			break
		}
		t.Errorf("%v", d)
	}
}

// sameError reports whether two messages are the same. For a mistake in the
// config, the engine says where in the file it is, and Tailwind does not.
func sameError(got, want string) bool {
	return got == want || want != "" && strings.HasPrefix(got, configFile) && strings.HasSuffix(got, ": "+want)
}

func outcome(css, message string) string {
	switch {
	case message != "":
		return "error: " + message
	case strings.TrimSpace(css) == "":
		return "no CSS"
	}
	return "CSS, without an error"
}

// read reads a recording. Every one names the version of Tailwind that made it.
func read(path, version string, data any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var raw json.RawMessage
	if err := json.NewDecoder(z).Decode(&raw); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var made struct{ Version string }
	if err := json.Unmarshal(raw, &made); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if made.Version != version {
		return fmt.Errorf("%s is of Tailwind %s, not %s", path, made.Version, version)
	}
	if err := json.Unmarshal(raw, data); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// classLists is the recording of the CSS for lists of class names.
type classLists struct {
	Lists []struct {
		Name    string
		Classes []string
		CSS     string
	}
}
