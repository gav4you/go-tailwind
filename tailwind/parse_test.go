package tailwind

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestParserFixtures reads the CSS in testdata/parser, some written for it and
// some random, and expects postcss's nodes, raws, positions and errors
// (reference/make-parser-fixtures.cjs). Each text must print as it was.
func TestParserFixtures(t *testing.T) {
	var cases []string
	var expected []any
	readJSON(t, "../testdata/parser/cases.json", &cases)
	readJSON(t, "../testdata/parser/expected.json", &expected)
	if len(cases) != len(expected) {
		t.Fatalf("%d cases, %d results", len(cases), len(expected))
	}
	for i, css := range cases {
		printed := css
		want := expected[i]
		if root, ok := want.(map[string]any); ok {
			if p, ok := root["printed"].(string); ok {
				printed = p
				delete(root, "printed")
			}
		}
		root, err := tryParse(css)
		if err != nil {
			if err.Error() != want {
				t.Errorf("%q\nwant %v\ngot error %v", css, want, err)
			}
			continue
		}
		var got any
		b, err := json.Marshal(dumpNode(root))
		if err == nil {
			err = json.Unmarshal(b, &got)
		}
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			w, _ := json.Marshal(want)
			t.Errorf("%q\nwant %s\ngot  %s", css, w, b)
		}
		if out := Format(root); out != printed {
			t.Errorf("%q prints as %q", css, out)
		}
	}
}

// TestSelectorFixtures reads the selectors in testdata/parser/selectors.json, and
// expects the classes, text and errors of postcss-selector-parser.
func TestSelectorFixtures(t *testing.T) {
	var cases map[string]struct {
		Classes        []string
		Printed, Error string
	}
	readJSON(t, "../testdata/parser/selectors.json", &cases)
	read := func(selector string) (classes []string, printed string, err error) {
		defer catchBuildError(&err)
		r := parseSelector(selector)
		r.walk(func(n *selNode) bool {
			if n.kind == selClass {
				classes = append(classes, n.value)
			}
			return true
		})
		return classes, r.String(), nil
	}
	for selector, want := range cases {
		classes, printed, err := read(selector)
		if err != nil || want.Error != "" {
			if err == nil || err.Error() != want.Error {
				t.Errorf("%q\nwant error %q\ngot %v", selector, want.Error, err)
			}
			continue
		}
		if !slices.Equal(classes, want.Classes) {
			t.Errorf("%q has the classes %q, want %q", selector, classes, want.Classes)
		}
		if printed != cmp.Or(want.Printed, selector) {
			t.Errorf("%q prints as %q", selector, printed)
		}
	}
}

// readJSON reads a file of testdata, which is compressed if its name ends in .gz.
func readJSON(t testing.TB, path string, v any) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		if r, err = gzip.NewReader(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := json.NewDecoder(r).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func tryParse(css string) (root *Node, err error) {
	defer func() {
		if r := recover(); r != nil {
			root, err = nil, r.(*BuildError)
		}
	}()
	return ParseCSS(css), nil
}

// dumpNode is dump of reference/make-parser-fixtures.cjs.
func dumpNode(n *Node) map[string]any {
	m := map[string]any{}
	set := func(key string, value any, ok bool) {
		if ok {
			m[key] = value
		}
	}
	if n.Type != RootNode {
		m["at"] = strings.TrimPrefix(n.where(), "<css input>:")
		_, _, end := n.Source()
		set("end", end, end != 0)
		set("before", n.Before, n.BeforeSet)
	}
	set("raw", n.RawText, n.RawText != "")
	switch n.Type {
	case CommentNode:
		m["comment"] = n.Text
	case DeclNode:
		m["prop"], m["value"], m["important"] = n.Prop, n.Value, " !important"
		set("between", n.Between, n.BetweenSet)
		set("important", n.ImportantRaw, n.ImportantRawSet)
		if !n.Important {
			delete(m, "important")
		}
	case RuleNode:
		m["selector"] = n.Selector
		set("between", n.Open, n.OpenSet)
		set("ownSemicolon", n.OwnSemicolon, n.OwnSemicolon != "")
	case AtRuleNode:
		m["name"], m["params"] = n.Name, n.Params
		set("afterName", n.AfterName, n.AfterNameSet)
		set("between", n.Open, n.OpenSet)
	}
	if n.Type == RootNode || n.Type == RuleNode || n.HasBody {
		nodes := []any{}
		for _, c := range n.Nodes {
			nodes = append(nodes, dumpNode(c))
		}
		m["nodes"] = nodes
		set("semicolon", n.Semi, n.SemiSet)
		set("after", n.After, n.AfterSet)
	}
	return m
}
