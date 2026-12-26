package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windjs"
	"github.com/gav4you/go4wind/internal/cli"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/tailwind"
)

const usage = `Usage: go4windjs migrate [options]

Runs a Tailwind config and writes one that go4wind can read: what needed a
JavaScript engine, or a package from npm, is replaced by what it gave. A plugin
that can't be written down in full stays if go4wind can read its code, and a
note says so. Then it builds the project with both and compares the CSS.

`

// migrate is the command "go4windjs migrate". It returns the exit status.
func migrate(args []string, stdout, stderr io.Writer) int {
	f := cli.NewFlags()
	config := f.String("c, config", "", "config `file` (default: the one in -cwd)")
	input := f.String("i, input", "", "input CSS `file` of the project, to compare the CSS that it gives")
	content := f.String("content", "", "comma-separated `globs` of the files to scan, in place of the config's")
	output := f.String("o, output", "", "`file` for the new config, next to the old one or in its place (default: standard output)")
	dir := f.String("cwd", ".", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	words, err := f.Parse(args)
	if len(words) > 0 && err == nil {
		err = fmt.Errorf("a config needs -c before it: %s", words[0])
	}
	if err == flag.ErrHelp {
		fmt.Fprint(stdout, usage)
		f.List(stdout)
		return 0
	}
	if err != nil {
		return cli.Misused(stderr, "go4windjs migrate", err)
	}
	say := func(format string, a ...any) { fmt.Fprintf(stderr, "go4windjs: "+format+"\n", a...) }
	fail := func(format string, a ...any) int {
		say(format, a...)
		return 1
	}
	*config, *input, *output = cli.PathIn(*dir, *config), cli.PathIn(*dir, *input), cli.PathIn(*dir, *output)
	o := go4wind.Options{ConfigPath: *config, Dir: *dir, Input: *input, ReadConfig: go4windjs.ReadConfig}
	if *content != "" {
		o.Content = cli.SplitGlobs(*content)
	}
	for _, name := range tailwind.ConfigFiles {
		if p := filepath.Join(*dir, name); o.ConfigPath == "" && exists(p) {
			o.ConfigPath = p
		}
	}
	if o.ConfigPath == "" {
		return fail("%s has no Tailwind config (%s)", *dir, strings.Join(tailwind.ConfigFiles, ", "))
	}
	if *output != "" {
		if err := checkOutput(o.ConfigPath, *output); err != nil {
			return fail("%v", err)
		}
	}

	before, err := go4wind.Build(o)
	if err != nil {
		return fail("%v", err)
	}
	m, err := go4windjs.Migrate(o.ConfigPath)
	if err != nil {
		return fail("%v", err)
	}
	for _, note := range m.Notes {
		say("%s", note)
	}
	if *output == "" {
		io.WriteString(stdout, m.Config)
	} else if err := os.WriteFile(*output, []byte(m.Config), 0o644); err != nil {
		return fail("%v", err)
	}
	reader := "the new config"
	if !m.Changed {
		say("go4wind can read %s as it is", o.ConfigPath)
		reader = "go4wind"
	}

	old := o
	o.ReadConfig = m.ReadConfig
	after, err := go4wind.Build(o)
	if err != nil {
		return fail("%s fails: %v", reader, err)
	}
	others := differences(before.CSS, after.CSS)
	switch {
	case others != "":
		also := ""
		if again, err := go4wind.Build(old); err == nil && again.CSS != before.CSS { // it has random names, for example
			also = ", and so does the old one each time that it runs"
		}
		return fail("%s gives other CSS for this project%s:\n%s", reader, also, others)
	case after.CSS != before.CSS:
		say("%s gives the same rules for this project, with other comments or spaces (%d files, %d candidates)", reader, len(after.Files), after.Candidates)
	case len(after.Files) == 0:
		say("%s gives the same base styles, but no content files were found to compare the classes of (see -cwd)", reader)
	default:
		say("%s gives the same CSS for this project (%d files, %d candidates)", reader, len(after.Files), after.Candidates)
	}
	return 0
}

// differences lists the rules that are not the same in two stylesheets. It is "" when there are none.
func differences(before, after string) string {
	const most = 10
	r := cssdiff.Compare(before, after)
	var lines []string
	add := func(what string, blocks []cssdiff.Block) {
		for _, b := range blocks {
			lines = append(lines, "  "+what+": "+b.Key)
		}
	}
	var changed []cssdiff.Block
	for _, c := range r.Changed {
		changed = append(changed, c[0])
	}
	add("missing", r.Missing)
	add("changed", changed)
	add("new", r.Extra)
	add("moved", r.Misordered)
	if n := len(lines) - most; n > 0 {
		lines = append(lines[:most], fmt.Sprintf("  and %d more", n))
	}
	return strings.Join(lines, "\n")
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

// checkOutput reports a name that the new config can't have.
func checkOutput(config, output string) error {
	from, err := filepath.Abs(config)
	if err != nil {
		return err
	}
	to, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	if filepath.Dir(from) != filepath.Dir(to) {
		return fmt.Errorf("-o %s: the new config has to be next to the old one, because its paths are relative to that", output)
	}
	typed := func(name string) bool { return strings.HasSuffix(filepath.Ext(name), "ts") }
	if typed(from) && !typed(to) {
		return fmt.Errorf("-o %s: the new config is TypeScript, like the old one", output)
	}
	if ext := filepath.Ext(to); ext != filepath.Ext(from) && !slices.Contains([]string{".js", ".cjs", ".mjs", ".ts", ".cts", ".mts"}, ext) {
		return fmt.Errorf("-o %s: the new config is JavaScript", output)
	}
	return nil
}
