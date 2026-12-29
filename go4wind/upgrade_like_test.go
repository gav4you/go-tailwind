package go4wind

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// These tests compare with Tailwind's own upgrade tool, for all that is in its tests. The
// recordings are made with reference/tailwind4/upgrade.mjs and upgrade-projects.mjs.

func readUpgradeRecorded(t *testing.T, name string, into any) {
	t.Helper()
	f, err := os.Open(filepath.Join("../testdata/tailwind4", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(into); err != nil {
		t.Fatal(err)
	}
}

var likeTailwind = UpgradeOptions{Respell: true, likeTailwind: true}

// upgradeLines writes a stylesheet in one way: without comments, with the rules of a layer
// where the layer is, and each rule on lines of its own.
func upgradeLines(css string) []string {
	root := tailwind.ParseCSS(css)
	for _, n := range slices.Clone(root.Nodes) {
		if n.Type == tailwind.AtRuleNode && n.Name == "layer" && n.HasBody {
			for _, child := range slices.Clone(n.Nodes) {
				child.Remove()
				root.InsertBefore(n, child)
			}
			n.Remove()
		}
	}
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(root.String(), "")
	css = regexp.MustCompile(`\s*([{};,()/>])\s*|\s+`).ReplaceAllStringFunc(strings.ReplaceAll(css, `"`, `'`), func(gap string) string {
		if gap = strings.TrimSpace(gap); gap == "" {
			return " "
		}
		return gap
	})
	css = strings.NewReplacer(";", ";\n", "{", "{\n", "}", "\n}\n").Replace(css)
	var lines []string
	for line := range strings.Lines(css) {
		if line = strings.TrimSuffix(strings.TrimSpace(line), ";"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// firstOtherLine returns the first line that is another one.
func firstOtherLine(got, want []string) string {
	for i := range max(len(got), len(want)) {
		a, b := "nothing", "nothing"
		if i < len(got) {
			a = got[i]
		}
		if i < len(want) {
			b = want[i]
		}
		if a != b {
			return fmt.Sprintf("line %d is %s, and from Tailwind %s", i+1, a, b)
		}
	}
	return ""
}

// withoutOrder leaves out the rule for the order of the layers, which Tailwind's tool forgets when
// a stylesheet has only some of them.
func withoutOrder(lines []string) []string {
	return slices.DeleteFunc(lines, func(line string) bool { return line == "@layer theme,base,components,utilities" })
}

func TestUpgradeSheetsUpstream(t *testing.T) {
	var data struct {
		Sheets []struct{ CSS, Result string }
	}
	readUpgradeRecorded(t, "upgrade.json.gz", &data)
	names, err := tailwind4.NewUpgrader(`@import "tailwindcss";`, tailwind4.Options{}, tailwind4.UpgradeOptions{Respell: true, LikeTailwind: true})
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range data.Sheets {
		dir := t.TempDir()
		file := filepath.Join(dir, "input.css")
		sheet := upgrade.Parse(file, c.CSS)
		got := ""
		if sheet.LoadsTailwind() {
			for name, text := range map[string]string{"input.css": c.CSS, "tailwind.config.js": "module.exports = { content: ['./none.html'] }"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			res, err := Upgrade(Options{Dir: dir, Input: file}, likeTailwind)
			if err != nil {
				t.Errorf("%s\n%v", c.CSS, err)
				continue
			}
			got = c.CSS
			for _, f := range res.Files {
				if filepath.Base(f.File) == "input.css" {
					got = f.New
				}
			}
		} else {
			got = sheet.Upgrade(names, upgrade.Rules{Config: &tailwind4.UpgradedConfig{}, Quote: "'"}, false)
		}
		switch {
		case strings.HasPrefix(c.Result, "@import 'tailwindcss/utilities'"), strings.HasPrefix(c.Result, "@import 'tailwindcss/components'"):
			continue // Tailwind's tool forgets the theme then, so that no color has a value
		case strings.Contains(c.CSS, "tailwindcss/preflight"):
			continue // it is for version 4 already
		}
		if message := firstOtherLine(withoutOrder(upgradeLines(got)), upgradeLines(c.Result)); message != "" {
			t.Errorf("%d: %s\n---- in\n%s\n---- got\n%s\n---- Tailwind\n%s\n", i, message, c.CSS, got, c.Result)
		}
	}
}

func TestUpgradeFilesUpstream(t *testing.T) {
	var data struct {
		Files []struct{ CSS, Text, Result string }
	}
	readUpgradeRecorded(t, "upgrade.json.gz", &data)
	all := map[string]*upgrade.Templates{}
	for _, c := range data.Files {
		if all[c.CSS] == nil {
			names, err := tailwind4.NewUpgrader(c.CSS, tailwind4.Options{}, tailwind4.UpgradeOptions{Respell: true, LikeTailwind: true})
			if err != nil {
				t.Fatal(err)
			}
			all[c.CSS] = &upgrade.Templates{Names: names, Loose: true}
		}
		if got := all[c.CSS].Upgrade("page.html", c.Text).Text; got != c.Result {
			t.Errorf("%s\ngot  %s\nwant %s", c.Text, got, c.Result)
		}
	}
}

// upgradeProjectsDiffer are the test projects of Tailwind that come out in another way, and why.
var upgradeProjectsDiffer = map[string]string{
	"index > error when no CSS file with @tailwind is used":                                    "stops with an error too",
	"index > migrating the prettier-plugin-tailwindcss version":                                "has no stylesheet, and package.json is in TestPackage",
	"index > migrate utility files imported by multiple roots":                                 "a class in a file for several stylesheets is a utility in all of them",
	"js-config > upgrade JS config files with flat theme values, darkMode, and content fields": "without a gray in the theme, Tailwind 3 gave borders the color of the text, as Tailwind 4 does",
	"js-config > future and experimental keys are supported":                                   "the same",
	"js-config > upgrades JS config files with functions in the theme config":                  "keeps the colors of version 3 that the config takes from Tailwind",
	"js-config > migrate border compatibility if a custom border color is used":                "the same",
	"js-config > does not upgrade JS config files with non-simple screens object":              "a screen with several widths is a `@custom-variant`",
	"js-config > unknown future keys dont migrate the config":                                  "a setting that nothing reads is no reason to keep the config",
	"js-config > unknown experimental keys dont migrate the config":                            "the same",
}

func TestUpgradeProjectsUpstream(t *testing.T) {
	var data struct {
		Projects []struct {
			Name, Folder  string
			Major         int
			Args          []string
			Failed        bool
			Before, After map[string]string
		}
	}
	readUpgradeRecorded(t, "upgrade-projects.json.gz", &data)
	for _, p := range data.Projects {
		if p.Major != 3 {
			continue // go4wind upgrade is only for projects with version 3
		}
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, text := range p.Before {
				name = filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
				t.Fatal(err)
			}
			o := Options{Dir: filepath.Join(dir, p.Folder)}
			for i, arg := range p.Args {
				if strings.HasSuffix(arg, ".css") && (i == 0 || p.Args[i-1] != "--config") {
					o.Input = filepath.Join(o.Dir, arg)
				}
			}
			why := upgradeProjectsDiffer[p.Name]
			res, err := Upgrade(o, likeTailwind)
			if err != nil {
				if !p.Failed && why == "" {
					t.Error(err)
				}
				return
			}
			if p.Failed {
				return // where Tailwind's tool asks for help
			}
			after := maps.Clone(p.Before)
			for _, f := range res.Files {
				name, err := filepath.Rel(dir, f.File)
				if err != nil {
					t.Fatal(err)
				}
				if after[filepath.ToSlash(name)] = f.New; f.Removed {
					delete(after, filepath.ToSlash(name))
				}
			}
			var differ []string
			names := maps.Clone(after)
			maps.Copy(names, p.After)
			for _, name := range slices.Sorted(maps.Keys(names)) {
				if base := filepath.Base(name); strings.HasPrefix(name, "node_modules/") || strings.HasPrefix(base, "postcss") || base == "package.json" || base == ".postcssrc.json" {
					continue // see TestPostCSSConfig and TestPackage
				}
				got, here := after[name]
				want, there := p.After[name]
				switch {
				case here != there:
					differ = append(differ, fmt.Sprintf("%s: here %v, with Tailwind %v", name, here, there))
				case strings.HasSuffix(name, ".css"):
					if message := firstOtherLine(withoutOrder(upgradeLines(got)), upgradeLines(want)); message != "" {
						differ = append(differ, name+": "+message)
					}
				case got != want:
					differ = append(differ, name+": "+firstOtherLine(strings.Split(got, "\n"), strings.Split(want, "\n")))
				}
			}
			if len(differ) > 0 {
				// It can be the same all the same, for example with a layer in the file in place of
				// one at its import
				got, want := builtAfter(t, dir, after), builtAfter(t, dir, p.After)
				var built []string
				for _, name := range slices.Sorted(maps.Keys(want)) {
					if message := firstOtherLine(got[name], want[name]); message != "" {
						built = append(built, "built "+name+": "+message)
					}
				}
				if differ = append(differ, built...); len(want) > 0 && len(built) == 0 {
					differ = nil
				}
			}
			if len(differ) > 0 && why == "" {
				t.Error(strings.Join(differ, "\n"))
			} else if len(differ) == 0 && why != "" {
				t.Error("this comes out the same now, so it needs no reason")
			}
		})
	}
}

// builtAfter builds the stylesheets of an upgraded project with all words that are in its files,
// and returns the declarations that come out by their names, each with where it is.
func builtAfter(t *testing.T, dir string, files map[string]string) map[string][]string {
	var words []string
	for name, text := range files {
		if !strings.HasSuffix(name, ".css") && !strings.HasPrefix(name, "node_modules/") && !strings.HasPrefix(name, "tailwind.config") {
			words = append(words, strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" \n\t\"'`<>={}", r) })...)
		}
	}
	built := map[string][]string{}
	for name, text := range files {
		if !strings.HasSuffix(name, ".css") || !strings.Contains(text, "tailwindcss") {
			continue
		}
		file := filepath.Join(dir, name)
		options := tailwind4.Options{Base: filepath.Dir(file), From: file}
		options.LoadStylesheet = func(id, base string) (tailwind4.Stylesheet, error) {
			sheet := tailwind4.Stylesheet{Path: filepath.Join(base, id)}
			sheet.Base = filepath.Dir(sheet.Path)
			if name, err := filepath.Rel(dir, sheet.Path); err == nil && files[filepath.ToSlash(name)] != "" {
				sheet.Content = files[filepath.ToSlash(name)]
				return sheet, nil
			}
			return tailwind4.LoadFile(id, base)
		}
		c, err := tailwind4.Compile(text, options)
		if err != nil {
			t.Log(name, err)
			continue
		}
		css, err := c.Build(slices.Sorted(slices.Values(words)))
		if err != nil {
			t.Fatal(name, err)
		}
		built[name] = []string{}
		tailwind.ParseCSS(css).WalkDecls(func(d *tailwind.Node) {
			line := d.Prop + ": " + d.Value
			for n := d.Parent; n != nil && n.Type != tailwind.RootNode; n = n.Parent {
				line = strings.Join(strings.Fields(n.Name+" "+n.Params+n.Selector), " ") + " { " + line
			}
			for _, layer := range []string{"base", "components", "utilities"} { // one in itself is as good
				line = strings.ReplaceAll(line, "layer "+layer+" { layer "+layer+" { ", "layer "+layer+" { ")
			}
			built[name] = append(built[name], line)
		})
		slices.Sort(built[name])
	}
	return built
}
