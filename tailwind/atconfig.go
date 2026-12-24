package tailwind

// Port of tailwindcss 3 (MIT) src/lib/findAtConfigPath.js.

import (
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var quotedRe = lazyregexp.New(`"(.*?)"|'(.*?)'`)

// AtConfig returns the path of the config that the @config rule of a stylesheet
// names, "" if it has no such rule. It is relative to the directory of from, the
// path of the stylesheet. readFile is asked if the config is there.
func AtConfig(css, from string, readFile func(string) ([]byte, error)) (path string, err error) {
	if !strings.Contains(css, "@config") {
		return "", nil
	}
	defer catchBuildError(&err)
	root := parseCSSFile(css, from)
	root.src.input = true
	root.WalkAtRules(func(n *Node) {
		if n.Name != "config" {
			return
		}
		m := quotedRe.FindStringSubmatch(n.Params)
		switch {
		case from == "":
			n.fail("The `@config` directive cannot be used without setting `from` in your PostCSS config.")
		case path != "":
			n.fail("Only one `@config` directive is allowed per file.")
		case m == nil:
			n.fail("A path is required when using the `@config` directive.")
		case filepath.IsAbs(m[1]+m[2]) || strings.HasPrefix(filepath.ToSlash(m[1]+m[2]), "/"):
			n.fail("The `@config` directive cannot be used with an absolute path.")
		}
		path = filepath.Join(filepath.Dir(from), m[1]+m[2])
		if _, err := readFile(path); err != nil {
			n.fail("The config file at \"%s\" does not exist. Make sure the path is correct and the file exists.", m[1]+m[2])
		}
	})
	return path, nil
}

// removeAtConfig takes the @config rule out of the input, as it is not CSS.
func removeAtConfig(root *Node) {
	root.WalkAtRules(func(n *Node) {
		if n.Name != "config" {
			return
		}
		if !n.src.input {
			n.fail("`@config` works only in the input file itself, not in a file that it imports.")
		}
		n.Remove()
	})
}
