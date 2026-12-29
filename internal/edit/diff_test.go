package edit

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	old := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15"
	new := "1\n2\n3\nfour\n5\n6\n7\n8\n9\n10\n11\n12\nnew\n13\n14\n15\n"
	want := `--- a/x/y.css
+++ b/x/y.css
@@ -1,7 +1,7 @@
 1
 2
 3
-4
+four
 5
 6
 7
@@ -10,6 +10,7 @@
 10
 11
 12
+new
 13
 14
-15
\ No newline at end of file
+15
`
	if got := Diff("x/y.css", old, new, false); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got, want := Diff("a", "1\n", "", true), "--- a/a\n+++ /dev/null\n@@ -1 +0,0 @@\n-1\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := compare(nil, nil); got != nil {
		t.Error(got)
	}
	// Texts with nothing in common are one change
	a, b := make([]string, maxSteps), make([]string, maxSteps)
	for i := range a {
		a[i], b[i] = fmt.Sprint("a", i), fmt.Sprint("b", i)
	}
	if got := compare(a, b); len(got) != 1 || got[0] != (change{0, 0, maxSteps, maxSteps}) {
		t.Error(len(got))
	}
}

// Git makes the new text out of the old one and the diff.
func TestDiffWithGit(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	r := rand.New(rand.NewPCG(1, 2))
	text := func() string {
		var b strings.Builder
		for range r.IntN(40) {
			fmt.Fprintln(&b, r.IntN(12))
		}
		if r.IntN(3) == 0 {
			b.WriteString("end")
		}
		return b.String()
	}
	for i := range 60 {
		old, new := text(), text()
		if old == new || new == "" || old == "" {
			continue
		}
		file := filepath.Join(dir, "a.txt")
		if err := os.WriteFile(file, []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("git", "apply", "-")
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(Diff("a.txt", old, new, false))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%d: %v\n%s\n%s", i, err, out, Diff("a.txt", old, new, false))
		}
		if got := read(t, file); got != new {
			t.Fatalf("%d:\n%s", i, Diff("a.txt", old, new, false))
		}
	}
}
