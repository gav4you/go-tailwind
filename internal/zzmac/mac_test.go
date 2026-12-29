//go:build darwin || windows

// Package zzmac tries the plugin for Bun and esbuild on a Mac and on Windows. It is not for main.
package zzmac

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNodeBuilds(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := os.MkdirTemp(os.Getenv("RUNNER_TEMP"), "node-builds")
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(folder, "repo") // the other tests read the repository meanwhile
	run := func(dir, name string, args ...string) string {
		start := time.Now()
		cmd := exec.Command(name, args...)
		cmd.Dir = filepath.Join(copied, dir)
		if dir == "" {
			cmd.Dir = folder
		}
		out, err := cmd.CombinedOutput()
		if len(out) > 12000 {
			out = append(append(out[:6000:6000], "\n...\n"...), out[len(out)-6000:]...)
		}
		t.Logf("%s %v in %q: %v after %v\n%s", name, args, dir, err, time.Since(start).Round(time.Second), out)
		if err != nil {
			t.Fail()
			return ""
		}
		return string(out) + "ok"
	}
	if run("", "git", "clone", "--quiet", root, copied) == "" {
		return
	}
	run("", "node", "--version")
	run("reference/bun", "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	if run("reference/tailwind4", "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund") == "" {
		return
	}
	programs := []string{"node"}
	names, _ := filepath.Glob(filepath.Join(copied, "reference/bun/node_modules/@oven/bun-*/bin/bun*"))
	for _, name := range names {
		if run("", name, "--version") != "" {
			programs = append(programs, name)
			break
		}
	}
	if len(programs) < 2 {
		t.Errorf("no Bun among %q", names)
	}
	for _, program := range programs {
		out := run("reference/tailwind4", program, "make-bun-fixtures.mjs")
		if n := strings.Count(out, " stylesheets, 0 not the same"); n < 3 { // one for each processor, and one for the rest
			t.Errorf("%s: only %d parts", program, n)
		}
	}
}
