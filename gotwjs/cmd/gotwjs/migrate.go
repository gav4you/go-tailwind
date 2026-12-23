package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/gotwjs"
	"github.com/gav4you/go-tailwind/internal/cli"
	"github.com/gav4you/go-tailwind/internal/cssdiff"
	"github.com/gav4you/go-tailwind/tailwind"
)

// migrate is the command "gotwjs migrate". It returns the exit status.
func migrate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gotwjs migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: gotwjs migrate [flags]\n\nRuns a Tailwind config and writes one that gotw can read: what needed a\nJavaScript engine, or a package from npm, is replaced by what it gave. Then it\nbuilds the project with both and compares the CSS.\n\n")
		flags.PrintDefaults()
	}
	config := flags.String("c", "", "the `config` (default: the one in -cwd)")
	dir := flags.String("cwd", ".", "`directory` that content globs are relative to")
	input := flags.String("i", "", "input `CSS` of the project, to compare the CSS that it gives")
	content := flags.String("content", "", "comma-separated content `globs` replacing the config's")
	output := flags.String("o", "", "`file` for the new config, next to the old one or in its place (default stdout)")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	say := func(format string, a ...any) { fmt.Fprintf(stderr, "gotwjs: "+format+"\n", a...) }
	fail := func(format string, a ...any) int {
		say(format, a...)
		return 1
	}
	if flags.NArg() > 0 {
		return fail("migrate has no argument %q", flags.Arg(0))
	}
	o := gotw.Options{ConfigPath: *config, Dir: *dir, Input: *input, ReadConfig: gotwjs.ReadConfig}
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

	before, err := gotw.Build(o)
	if err != nil {
		return fail("%v", err)
	}
	m, err := gotwjs.Migrate(o.ConfigPath)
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
		say("gotw can read %s as it is", o.ConfigPath)
		reader = "gotw"
	}

	o.ReadConfig = m.ReadConfig
	after, err := gotw.Build(o)
	switch {
	case err != nil:
		return fail("%s fails: %v", reader, err)
	case after.CSS != before.CSS:
		return fail("%s gives other CSS for this project:\n%s", reader, differences(before.CSS, after.CSS))
	case len(after.Files) == 0:
		say("%s gives the same base styles, but no content files were found to compare the classes of (see -cwd)", reader)
	default:
		say("%s gives the same CSS for this project (%d files, %d candidates)", reader, len(after.Files), after.Candidates)
	}
	return 0
}

// differences lists the rules that are not the same in two stylesheets.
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
