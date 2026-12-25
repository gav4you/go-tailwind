package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/setup"
)

const initUsage = `Usage: %s init [options]

Writes the files that a project needs for its first build, unless they are there:
an input CSS for Tailwind 4, or a tailwind.config.js for Tailwind 3. If pages load
Tailwind with its script for the browser, these files get the settings and styles
that the pages have for it. If a folder of the project has a tailwind.config.js, that
is taken, and nothing is written.

`

// runInit runs the command's init and returns its exit status. o has what no
// argument sets.
func runInit(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	f := NewFlags()
	version := f.Int("tailwind", "`version` of Tailwind CSS, 3 or 4 (default: the one that the project is made for or loads in the browser, and otherwise 4)")
	input := f.String("i, input", "", "input CSS `file` to write (default: input.css, for Tailwind 3 only if there are styles for it)")
	config := f.String("c, config", "", "config `file` to write for Tailwind 3 (default: tailwind.config.js)")
	cwd := f.String("cwd", ".", "`folder` of the project: the paths in the other options start there (default: the current folder)")
	postcss := f.Bool("p, postcss", "")
	var notes []string
	f.Unknown = func(option string) { notes = append(notes, "ignoring "+option+", because there is no such option") }
	words, err := f.Parse(args)
	switch {
	case err == flag.ErrHelp:
		fmt.Fprintf(stdout, initUsage, command)
		f.List(stdout)
		return 0
	case err == nil && *version != 0 && *version != 3 && *version != 4:
		err = fmt.Errorf("there is no Tailwind %d here, only 3 and 4", *version)
	}
	if err != nil {
		return Misused(stderr, command+" init", err)
	}
	if *postcss {
		notes = append(notes, "ignoring -postcss, because "+command+" needs no PostCSS config")
	}
	if len(words) > 0 && *config == "" { // as Tailwind takes it
		*config, words = words[0], words[1:]
	}
	for _, note := range notes {
		fmt.Fprintln(stderr, warning(note))
	}

	r, err := setup.Init(setup.Options{Dir: *cwd, Version: *version, Config: PathIn(*cwd, *config), Input: PathIn(*cwd, *input)})
	if err != nil {
		fmt.Fprintln(stderr, message(err))
		return 1
	}
	fmt.Fprintln(stdout, chosen(go4wind.Result{Version: r.Version, VersionReason: r.Reason}))
	for _, done := range r.Done {
		fmt.Fprintf(stdout, "%s: %s\n", command, done)
	}
	for _, w := range r.Warnings {
		fmt.Fprintln(stderr, warning(w))
	}
	// A build shows what is wrong with the files, above all with those that were
	// there. It looks at the project itself, because it can take long to find the
	// libraries that it imports.
	o.Dir, o.Version, o.Input, o.ConfigPath, o.NoLibraries = r.Dir, r.Version, r.Input, r.Config, true
	if !r.Classes {
		o.Candidates = []string{} // or it warns that there are none
	}
	res, err := go4wind.Build(o)
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, warning(w))
	}
	status, next := 0, "This builds the stylesheet"
	if err != nil {
		fmt.Fprintln(stderr, message(err))
		status, next = 1, "When that is solved, this builds the stylesheet"
	}

	build := howToRun()
	if r.Dir != "." {
		build += " -cwd " + filepath.ToSlash(r.Dir)
	}
	if r.Version == 3 && (*config != "" || filepath.Dir(r.Config) != filepath.Clean(r.Dir)) {
		build += " -c " + inFolder(r.Dir, r.Config)
	}
	if r.Input != "" {
		build += " -i " + inFolder(r.Dir, r.Input)
	}
	folder, _, _ := strings.Cut(r.Address, "/")
	fmt.Fprintf(stdout, `
%s:

    %s -o %s

This loads it in a page, if the app serves the folder %s:

    <link rel="stylesheet" href="/%s">
`, next, build, inFolder(r.Dir, r.Output), folder, r.Address)
	if len(r.Pages) > 0 {
		fmt.Fprintf(stdout, "\nPut that in place of the script and its settings in\n\n    %s\n", strings.Join(r.Pages, "\n    "))
	}
	return status
}

// howToRun returns what to type for this command: its name, or that after "go tool"
// in a project that has it as a tool in go.mod, as it need not be installed there.
func howToRun() string {
	tool := regexp.MustCompile(`(?m)^\s*(?:tool\s+)?github\.com/gav4you/go4wind/(?:go4windjs/)?cmd/` + command + `\s*(?://.*)?$`)
	for dir, _ := filepath.Abs("."); ; dir = filepath.Dir(dir) {
		text, err := jsmodule.FromDisk(filepath.Join(dir, "go.mod"))
		if tool.Match(text) {
			return "go tool " + command
		}
		if err == nil || dir == filepath.Dir(dir) {
			return command
		}
	}
}

// inFolder returns a path as it is in the folder dir, with slashes.
func inFolder(dir, path string) string {
	if rel, err := filepath.Rel(dir, path); err == nil {
		path = rel
	}
	return filepath.ToSlash(path)
}
