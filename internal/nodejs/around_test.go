package nodejs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestFindPostCSS looks for PostCSS configs where the package postcss-load-config does.
func TestFindPostCSS(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"package.json":          `{ "postcss": { "plugins": {} } }`,
		"a/package.json":        `{ "name": "a" }`,
		"a/postcss.config.js":   "",
		"a/postcss.config.cjs":  "",
		"b/.postcssrc":          "{}",
		"b/postcss.config.js":   "",
		"c/package.json":        `{ "postcss": `,
		"d/postcss.config.js/x": "",
		"e/other.js":            "",
	})
	for _, test := range []struct{ config, dir, want string }{
		{"", ".", "package.json"},
		{"", "a", "a/postcss.config.js"},
		{"", "a/b/c", "a/postcss.config.js"},
		{"", "b", "b/.postcssrc"},
		{"", "c", "package.json"},
		{"", "d", "package.json"},
		{filepath.Join(dir, "e/other.js"), "a", "e/other.js"},
	} {
		got, err := findPostCSS(test.config, filepath.Join(dir, test.dir))
		if err != nil || got != filepath.Join(dir, filepath.FromSlash(test.want)) {
			t.Errorf("%+v: %s, %v", test, got, err)
		}
	}
	if _, err := findPostCSS(filepath.Join(dir, "none.js"), dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a config that isn't there: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "package.json")); err != nil {
		t.Fatal(err)
	}
	if got, err := findPostCSS("", dir); err == nil || !strings.Contains(err.Error(), "there is no PostCSS config for -postcss") {
		t.Errorf("none: %s, %v", got, err) // unless the temporary folder is in a project
	}
}

// TestAround plays Node, in which a plugin makes everything red before Tailwind and blue after.
func TestAround(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"postcss.config.js": "", "own.js": ""})
	config, own := filepath.Join(dir, "postcss.config.js"), filepath.Join(dir, "own.js")
	fails := ""
	exchange := func(m Message) (Message, error) {
		answer := Message{Files: []string{own, filepath.Join(dir, "node_modules/a/index.js")}, Needs: []string{"more.css"}}
		if fails != "" {
			answer.Error = &problem{Reason: fails}
			return answer, nil
		}
		if m.PostCSS != nil {
			if m.PostCSS.Config != config || m.PostCSS.CSS != "@tailwind utilities" || m.PostCSS.From != "in.css" || !slices.Equal(m.PostCSS.Also, []string{"prefixer.js"}) {
				t.Errorf("asked for %+v", m.PostCSS)
			}
			params := "red"
			return Message{Tailwind: true, Inputs: []Input{{"in.css", "@tailwind red"}}, Tree: &cssNode{Type: "root", HasNodes: true, Nodes: []*cssNode{
				{Type: "atrule", Name: new(string), Params: &params, Source: &[2]int{0, 3}},
			}}}, nil
		}
		answer.Tree, answer.Inputs = m.Tree, m.Inputs
		if at := m.Tree.Nodes[0].Source; len(m.Inputs) != 1 || at == nil || *at != [2]int{0, 3} {
			t.Errorf("the place is lost: %v, %v", m.Inputs, at)
		}
		*answer.Tree.Nodes[0].Params += " blue"
		return answer, nil
	}

	p := &postCSS{config: "", dir: dir, also: []string{"prefixer.js"}, at: config}
	fresh := func() {
		p.link = NewLink(false, exchange)
		p.files = map[string]time.Time{config: savedAt(config)}
	}
	var used []string
	run := func(tailwind func(sheet) (sheet, error)) (sheet, error) {
		used = nil
		return p.run(Message{PostCSS: &Around{CSS: "@tailwind utilities", From: "in.css"}}, func(file string) { used = append(used, file) }, tailwind)
	}
	fresh()
	built, err := run(func(s sheet) (sheet, error) {
		n := s.Root.Nodes[0]
		if at := s.Sources[n]; n.Params != "red" || at.File != "in.css" || at.CSS != "@tailwind red" || at.Offset != 3 {
			t.Errorf("Tailwind got %q from %+v", n.Params, at)
		}
		n.Params += " tailwind"
		return s, nil
	})
	if err != nil || built.Root.Nodes[0].Params != "red tailwind blue" || built.Sources[built.Root.Nodes[0]].Offset != 3 {
		t.Fatalf("built %+v, %v", built, err)
	}
	slices.Sort(used)
	if want := []string{own, config, "more.css"}; !slices.Equal(used, want) && !slices.Equal(used, []string{"more.css", own, config}) {
		t.Errorf("depends on %q, want %q", used, want)
	}

	// After an error the next build starts a new Node
	mistake := &tailwind.BuildError{Msg: "in.css:1:4: no"}
	if _, err := run(func(sheet) (sheet, error) { return sheet{}, mistake }); !errors.Is(err, mistake) || p.link != nil {
		t.Errorf("a mistake for Tailwind: %v", err)
	}
	fresh()
	fails = "it is broken"
	if _, err := run(nil); err == nil || !strings.HasPrefix(err.Error(), "with the plugins of ") || !strings.HasSuffix(err.Error(), "postcss.config.js: it is broken") || p.link != nil {
		t.Errorf("a plugin that fails: %v", err)
	}

	// So it does when a file of the config was saved
	fresh()
	p.files[own] = time.Unix(1, 0)
	p.node = Node{filepath.Join(dir, "no-node")}
	if _, err := run(nil); err == nil || !strings.Contains(err.Error(), "could not start Node") {
		t.Errorf("the config is another one: %v", err)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	p.config = config
	if _, err := run(nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the config is gone: %v", err)
	}
}

// TestAfter plays Node with only plugins that come after Tailwind.
func TestAfter(t *testing.T) {
	p := &postCSS{isAlone: true, also: []string{"prefixer.js"}, files: map[string]time.Time{}}
	fails := false
	p.link = NewLink(false, func(m Message) (Message, error) {
		if m.PostCSS.Config != "" || m.PostCSS.CSS != "" || m.Tree == nil {
			t.Errorf("asked for %+v", m.PostCSS)
		}
		if fails {
			return Message{Error: &problem{Reason: "no"}}, nil
		}
		return Message{Tree: m.Tree}, nil
	})
	root := &tailwind.Node{Type: tailwind.RootNode}
	root.Append(tailwind.NewRule(".a"))
	m := sheetToJS(sheet{Root: root})
	m.PostCSS = &Around{}
	if built, err := p.run(m, nil, nil); err != nil || built.Root.Nodes[0].Selector != ".a" {
		t.Errorf("built %+v, %v", built, err)
	}
	fails = true
	if _, err := p.run(m, nil, nil); err == nil || err.Error() != "no" {
		t.Errorf("a plugin that fails: %v", err)
	}
}
