package go4wind

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// afterwards stands in a file of testdata/upgrade between the project and what comes out.
const afterwards = "\n======== afterwards\n"

// TestUpgrade upgrades the projects in testdata/upgrade. Each file there says first what it is
// for, and can have a line with options. The files of the project come next, and then those that
// are changed, with the notes and what looks different. `go test ./go4wind -run TestUpgrade
// -update` writes that part anew: look at `git diff` then.
func TestUpgrade(t *testing.T) {
	files, err := filepath.Glob("../testdata/upgrade/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatal("no projects", err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".txt"), func(t *testing.T) {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ReplaceAll(string(b), "\r\n", "\n")
			project, want, _ := strings.Cut(text, afterwards)
			dir, res := upgradeProject(t, project)
			got := newTexts(t, dir, res)
			if *updateEditors {
				if err := os.WriteFile(file, []byte(strings.TrimSuffix(project, "\n")+"\n"+afterwards+got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			if got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// upgradeProject writes a project into a folder and upgrades it.
func upgradeProject(t *testing.T, project string) (dir string, res UpgradeResult) {
	t.Helper()
	o := Options{Dir: writeProject(t, project).Dir}
	var uo UpgradeOptions
	about, _, _ := strings.Cut(project, "\n-- ")
	if _, line, ok := strings.Cut(about, "\noptions: "); ok {
		line, _, _ = strings.Cut(line, "\n")
		for _, option := range strings.Fields(line) {
			name, value, _ := strings.Cut(option, "=")
			switch name {
			case "respell":
				uo.Respell = true
			case "new-look":
				uo.NewLook = true
			case "input":
				o.Input = filepath.Join(o.Dir, value)
			case "config":
				o.ConfigPath = filepath.Join(o.Dir, value)
			case "content":
				o.Content = strings.Split(value, ",")
			default:
				t.Fatal("there is no option " + name)
			}
		}
	}
	res, err := Upgrade(o, uo)
	if err != nil {
		t.Fatal(err)
	}
	return o.Dir, res
}

// newTexts returns the changed files as writeProject takes them, what is left to do and what
// looks different.
func newTexts(t *testing.T, dir string, res UpgradeResult) string {
	t.Helper()
	var b strings.Builder
	for _, f := range res.Files {
		name, err := filepath.Rel(dir, f.File)
		if err != nil {
			t.Fatal(err)
		}
		if f.Removed {
			name += " is gone"
		}
		b.WriteString("-- " + filepath.ToSlash(name) + " --\n" + f.New)
	}
	relative := strings.NewReplacer(dir+string(filepath.Separator), "", `\`, "/")
	for _, n := range res.Notes {
		b.WriteString("note: " + relative.Replace(n.String()) + "\n")
	}
	for _, n := range res.Broken {
		b.WriteString("broken: " + strings.ReplaceAll(relative.Replace(n.String()), "/"+filepath.ToSlash(dir), "") + "\n")
	}
	for _, l := range res.Looks {
		b.WriteString("look: " + relative.Replace(l.String()) + "\n")
	}
	return b.String()
}

func TestUpgradeErrors(t *testing.T) {
	if _, err := Upgrade(Options{InputCSS: "a"}, UpgradeOptions{}); err == nil {
		t.Error("no error for a stylesheet that is no file")
	}
	o := writeProject(t, "\n-- a.css --\n.a { color: red }\n")
	if _, err := Upgrade(Options{Dir: o.Dir}, UpgradeOptions{}); err == nil || !strings.Contains(err.Error(), "@tailwind base") {
		t.Error(err)
	}
}

// Nothing is written when the new stylesheet does not build, unless somebody says that this is fine.
func TestUpgradeBroken(t *testing.T) {
	b, err := os.ReadFile("../testdata/upgrade/broken.txt")
	if err != nil {
		t.Fatal(err)
	}
	project, _, _ := strings.Cut(string(b), afterwards)
	dir, res := upgradeProject(t, project)
	if err := res.Write(false); err == nil || !strings.Contains(err.Error(), "nothing is changed") {
		t.Fatal(err)
	}
	css, _ := os.ReadFile(filepath.Join(dir, "input.css"))
	if !strings.Contains(string(css), "@tailwind base") {
		t.Error("the stylesheet was changed")
	}
	if err := res.Write(true); err != nil {
		t.Error(err)
	}
}

// Files that git can't bring back stay as they are, unless somebody says that this is fine.
func TestUpgradeWrite(t *testing.T) {
	dir, res := upgradeProject(t, "\n-- input.css --\n@tailwind utilities;\n-- a.html --\n<p class=\"shadow-sm\">\n")
	var unsafe *UnsafeError
	if err := res.Write(false); !errors.As(err, &unsafe) || len(unsafe.Files) != len(res.Files) {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("a.html"); !strings.Contains(got, "shadow-sm") {
		t.Error(got)
	}
	if err := res.Write(true); err != nil {
		t.Fatal(err)
	}
	if got := read("a.html"); !strings.Contains(got, "shadow-xs") {
		t.Error(got)
	}
	if !slices.ContainsFunc(res.Files, func(f UpgradedFile) bool { return strings.Contains(f.Diff(), "+@import ") }) {
		t.Error("no diff")
	}
}
