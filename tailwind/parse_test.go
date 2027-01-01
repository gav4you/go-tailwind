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

// TestPostCSSRandom reads, prints and splits texts as each version of PostCSS from 8.5.26 on
// does it (reference/fuzz/postcss.mjs). POSTCSS_CASES names a recording of others.
func TestPostCSSRandom(t *testing.T) {
	var recorded struct {
		Version string
		Cases   []struct {
			CSS string
			By  map[string]json.RawMessage
		}
		Lists []struct {
			Text string
			By   map[string][2][]string // list.comma and list.space
		}
	}
	readJSON(t, cmp.Or(os.Getenv("POSTCSS_CASES"), "../testdata/random/postcss.json.gz"), &recorded)
	if len(recorded.Cases) == 0 || len(recorded.Lists) == 0 {
		t.Fatal("nothing is recorded")
	}
	read := func(css string, version postcssVersion) (got map[string]any) {
		var err error
		func() {
			defer catchBuildError(&err)
			root := version.parse(css, "")
			b, _ := json.Marshal(dumpNode(root))
			got = map[string]any{"root": json.RawMessage(b)}
			if printed := root.write(&stringifier{postcss: version}); printed != css {
				got["printed"] = printed
			}
			bare := root.Clone()
			bare.HasBOM = root.HasBOM
			bare.SemiSet = false
			bare.Walk(func(n *Node) bool { n.SemiSet = false; return true })
			got["bare"] = bare.write(&stringifier{postcss: version})
		}()
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return got
	}
	// The newest is also what counts when no version is known
	versions := []string{"8.5.26", "8.5.27", "8.5.28", "8.5.29", "8.5.32", "8.5.33", "8.5.34", "8.5.35", ""}
	if recorded.Version != versions[len(versions)-2] {
		t.Errorf("the recording is of PostCSS %s: are there changes since %s?", recorded.Version, versions[len(versions)-2])
	}
	for _, c := range recorded.Cases {
		var want any
		for _, version := range versions {
			if by, ok := c.By[version]; ok {
				want = nil
				if err := json.Unmarshal(by, &want); err != nil {
					t.Fatal(err)
				}
			}
			var got any
			b, err := json.Marshal(read(c.CSS, parsePostCSSVersion(version)))
			if err == nil {
				err = json.Unmarshal(b, &got)
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				w, _ := json.Marshal(want)
				t.Errorf("PostCSS %s: %q\nwant %s\ngot  %s", version, c.CSS, w, b)
			}
		}
	}
	for _, c := range recorded.Lists {
		var want [2][]string
		for _, version := range versions {
			if by, ok := c.By[version]; ok {
				want = by
			}
			v := parsePostCSSVersion(version)
			if got := [2][]string{v.comma(c.Text), v.space(c.Text)}; !slices.Equal(got[0], want[0]) || !slices.Equal(got[1], want[1]) {
				t.Errorf("PostCSS %s splits %q into %q, want %q", version, c.Text, got, want)
			}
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
