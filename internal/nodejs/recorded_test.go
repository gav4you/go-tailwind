package nodejs

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// These tests run the configs and plugins of all recorded builds in Node, also those that
// go4wind reads without it. They need the packages for npm, installed:
//
//	node reference/npm/link.mjs PACKAGES FOLDER
//
// The variables name folders with a node_modules that has go4wind's own tailwindcss.
const (
	modules3 = "GO4WIND_TEST_MODULES3"
	modules4 = "GO4WIND_TEST_MODULES4"
)

func nodeWith(t *testing.T, variable string) Node {
	folder := os.Getenv(variable)
	if folder == "" {
		t.Skip("needs Node, and the packages for npm in the folder that " + variable + " names")
	}
	t.Setenv("NODE_PATH", filepath.Join(folder, "node_modules"))
	return Node{cmp.Or(os.Getenv(Variable), "node")}
}

// readAll reads configs for Tailwind 3 with Node only.
func (n Node) readAll(name string, readFile func(string) ([]byte, error)) (*tailwind.Obj, error) {
	if readFile == nil {
		return n.runConfig(name, nil)
	}
	source, err := readFile(name)
	if err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp("", "recorded")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	file := filepath.Join(folder, name)
	if err := os.WriteFile(file, source, 0o644); err != nil {
		return nil, err
	}
	return n.runConfig(file, nil)
}

func (n Node) loadAll(r tailwind4.ModuleRequest) (module tailwind4.Module, err error) {
	path, err := tailwind4.FindModule(r.ID, r.Base)
	if err != nil || !isScript(path) {
		return tailwind4.LoadModule(r)
	}
	return n.runModule(path, r)
}

// folders are the temporary ones in the messages of errors.
var folders = regexp.MustCompile(`\S*recorded\d+[/\\]`)

func run(t *testing.T, cases []recorded.Case) {
	tokens := make(chan struct{}, runtime.GOMAXPROCS(0))
	for _, c := range cases {
		build := c.Build
		c.Build = func() (string, error) {
			css, err := build()
			if err != nil {
				err = errors.New(folders.ReplaceAllString(err.Error(), ""))
			}
			return css, err
		}
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			tokens <- struct{}{}
			defer func() { <-tokens }()
			c.Test(t)
		})
	}
}

func TestRecorded3(t *testing.T) {
	suites, err := recorded.Tailwind3("../../testdata", nodeWith(t, modules3).readAll)
	if err != nil {
		t.Fatal(err)
	}
	run(t, suites[0].Cases)
}

// other3 are the projects, by their Key, for which the CSS is not that of Tailwind, and why.
func other3(key string) string {
	switch key {
	case "8aea15d3":
		return "a file that imports itself gets undefined for what it has not set yet, as from Tailwind for most of such files"
	case "c2413c98", "e9f0c5f5", "94a126cf", "a91734f7", "8b23aa5c", "aabab844", "70f06c37", "9df1d399", "ae1b1be3", "3a2a8838", "447293a5":
		return keepsValue
	case "00636070", "bda71dfa", "e83664fd":
		return runsMore
	}
	return ""
}

const (
	keepsValue = "a file changes a variable that it has exported already, and the others keep the value of before"
	runsMore   = "Node begins with a file before the loader of Tailwind does, so it runs more often there"
)

func TestLoading3(t *testing.T) {
	// The recordings are for the versions of Node that can't load an ES module with require()
	newer := nodeWith(t, modules3)
	node := append(newer[:1:1], "--no-experimental-require-module", "--no-experimental-strip-types")
	cases, err := recorded.Loading3("../../testdata", node.readAll)
	if err != nil {
		t.Fatal(err)
	}
	forNewer, _ := recorded.Loading3("../../testdata", newer.readAll)
	for i, c := range cases {
		if c.Want == "" && c.Error == "" {
			c = forNewer[i]
		}
		t.Run(c.Name, func(t *testing.T) {
			if why := other3(c.Key()); why != "" {
				t.Skip(why)
			}
			t.Parallel()
			spacing, err := c.Build()
			if strings.HasSuffix(c.Want, `"undefined-undefined--undefined-"}}`) {
				// The function flattenColorPalette has __esModule itself in the package for npm
				spacing = strings.Replace(spacing, `"boolean-undefined--undefined-"`, `"undefined-undefined--undefined-"`, 1)
			}
			if spacing != c.Want || (err != nil) != (c.Error != "") {
				t.Errorf("got %s %v\nwant %s %s", spacing, err, c.Want, c.Error)
			}
		})
	}
}

func TestRecorded4(t *testing.T) {
	suites, err := recorded.Tailwind4("../../testdata", nodeWith(t, modules4).loadAll)
	if err != nil {
		t.Fatal(err)
	}
	run(t, suites[0].Cases)
}

func TestConfigs4(t *testing.T) {
	cases, err := recorded.Configs("../../testdata", nodeWith(t, modules4).loadAll)
	if err != nil {
		t.Fatal(err)
	}
	run(t, slices.DeleteFunc(cases, func(c recorded.Case) bool { return changesTheme(c.Name) }))
}

// changesTheme is for the projects in which a plugin changes an object of the theme or the config
// after it got or gave it, or asks whether two of them are the same one. In Node it has a copy
// of what go4wind has, so go4wind doesn't see that. It does in the configs that it reads itself.
func changesTheme(name string) bool {
	name, _, _ = strings.Cut(name, " ") // "(build 2)"
	switch name {
	case "changed-theme", "defaults", "plugin-list",
		"1-14", "1-47", "1-50", "1-66", "1-68", "1-83", "1-120", "1-156", "1-185", "1-192", "1-199", "1-217", "1-241", "1-277", "1-297", "1-299",
		"2-12", "2-15", "2-71", "2-82", "2-87", "2-99":
		return true
	}
	return strings.HasPrefix(name, "7100-") // made for this
}

// other4 is other3 for Tailwind 4.
func other4(key string) string {
	switch key {
	case "cc0b8473":
		return "Tailwind has undefined for a name that comes from two modules"
	case "ff4c71e7":
		return "files that import each other, and Tailwind keeps the undefined of before"
	case "fb1c3ba3", "4c725c2c", "59ac7ce6", "7be9d01e", "493d753e", "5bccdbf0", "8b621934", "ca8c2437", "22e932d7",
		"9c852f74", "5a101a31", "8c43a283", "05912e3c", "5036285d", "4cdc2758", "20a4c7ca", "dd4a40ac":
		return "Tailwind's colors by name in an import statement, which only go4wind has"
	case "a5f8f6dd", "a3e7ff3e", "b5b512ba", "14cc5820", "1e7d629b", "32b437a1", "4682dae1", "77f465d5", "a6ba9b29",
		"7ea5c5d5", "feb275dd", "773f7fa4", "e8abc2e1", "78cefc75", "dc6fd159", "092c54da":
		return "a preset that is a function, but has the theme as a property"
	case "a91734f7":
		return keepsValue
	case "f6ab38fc", "d36be51e", "43a5f2c9", "ba363198", "2d43d265", "1bc9723a":
		return runsMore
	case "a549e126":
		return "Node loads it by itself where it finds tailwindcss/plugin, which it does not in the folders of this test"
	}
	return ""
}

func TestLoading4(t *testing.T) {
	cases, err := recorded.Loading("../../testdata", nodeWith(t, modules4).loadAll)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if why := other4(c.Key()); why != "" {
				t.Skip(why)
			}
			t.Parallel()
			css, err := c.Build()
			if css != c.Want || (err != nil) != (c.Error != "") {
				t.Errorf("error %v, want %q\n%s\nwant\n%s", err, c.Error, css, c.Want)
			}
		})
	}
}
