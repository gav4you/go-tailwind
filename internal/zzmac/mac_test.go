//go:build darwin

// Package zzmac tries the Node builds on a Mac. It is not for main.
package zzmac

import (
	"os"
	"os/exec"
	"path/filepath"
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
	run := func(dir, name string, args ...string) bool {
		start := time.Now()
		cmd := exec.Command(name, args...)
		cmd.Dir = filepath.Join(copied, dir)
		if dir == "" {
			cmd.Dir = folder
		}
		out, err := cmd.CombinedOutput()
		if len(out) > 8000 {
			out = append(append(out[:4000:4000], "\n...\n"...), out[len(out)-4000:]...)
		}
		t.Logf("%s %v in %q: %v after %v\n%s", name, args, dir, err, time.Since(start).Round(time.Second), out)
		if err != nil {
			t.Fail()
		}
		return err == nil
	}
	if !run("", "cp", "-R", root, copied) {
		return
	}
	run("", "node", "--version")
	if run("reference/tailwind4", "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund") {
		run("reference/tailwind4", "node", "make-vite-fixtures.mjs")
		run("reference/tailwind4", "node", "make-postcss-fixtures.mjs")
		run("reference/tailwind4", "node", "make-webpack-fixtures.mjs")
	}
	if run("reference", "npm", "ci", "--omit=dev", "--ignore-scripts", "--no-audit", "--no-fund") {
		run("reference", "node", "make-postcss-plugin-fixtures.cjs")
	}
	run(".", "git", "diff", "--stat", "--exit-code")
}
