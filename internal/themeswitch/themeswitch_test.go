package themeswitch

import (
	"os/exec"
	"strings"
	"testing"
)

// TestScript presses buttons in a small model of a browser. go4windhttp has a test in a real one.
func TestScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("this test needs Node")
	}
	for name, script := range map[string]string{"as a file": Script, "in a page": Short()} {
		cmd := exec.Command(node, "testdata/switch.mjs")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}

func TestShort(t *testing.T) {
	short := Short()
	if strings.Contains(short, "\n ") || strings.Contains(short, "// ") || len(short) > len(Script)*4/5 {
		t.Errorf("%d of %d bytes are left:\n%s", len(short), len(Script), short)
	}
}
