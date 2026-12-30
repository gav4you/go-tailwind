package cli

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/setup"
	"github.com/gav4you/go4wind/tailwind"
)

const initUsage = `Usage: %s init [options]

Writes the files that a project needs for its first build, unless they are there:
an input CSS for Tailwind 4, or a tailwind.config.js for Tailwind 3. If pages load
Tailwind with its script for the browser, these files get the settings and styles
that the pages have for it. If a folder of the project has a tailwind.config.js, that
is taken, and nothing is written. If Vite, Next.js, webpack or a tool like them builds
the stylesheet, this says how that build gets it from %[1]s.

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
	isByNode := r.Node != nil && r.Node.Stylesheet == r.Input
	var needsEngine *tailwind.UnsupportedError
	if isByNode && !errors.As(err, &needsEngine) {
		res.Warnings, err = nil, nil // that build looks for files in ways of its own
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, warning(w))
	}
	status, next := 0, "This builds the stylesheet"
	if err != nil {
		fmt.Fprintln(stderr, message(err))
		status, next = 1, "When that is solved, this builds the stylesheet"
	}
	if isByNode {
		fmt.Fprint(stdout, inNodeBuild(r))
		return status
	}

	if r.Node == nil && isFromNPM() {
		if s := setup.FindStandIns(r.Dir, r.Version); len(s.Files[0].Changes) > 0 || len(s.Kept) > 0 {
			fmt.Fprint(stdout, inPlaceOfPackages(s, "", "", ""))
			return status
		}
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
	if r.Node != nil {
		fmt.Fprint(stdout, inNodeBuild(r))
	}
	return status
}

// inNodeBuild says how the build of a front end gets its stylesheet from this command.
func inNodeBuild(r *setup.Result) string {
	b, text := r.Node, new(strings.Builder)
	config, stylesheet, plugin := filepath.ToSlash(b.Config), cmp.Or(filepath.ToSlash(b.Stylesheet), "the stylesheet"), filepath.ToSlash(b.Plugin)
	if b.Package == "" {
		fmt.Fprintf(text, "\n%s builds %s with %s, so its CSS comes from %s already.\n", config, stylesheet, plugin, command)
	} else if isFromNPM() {
		text.WriteString(inPlaceOfPackages(setup.FindStandIns(b.Folder, r.Version), config, stylesheet, b.Package))
	} else {
		fmt.Fprintf(text, `
%s builds %s with %s. This writes a file that takes its place:

    %s %s -o %s
`, config, stylesheet, b.Package, howToRun(), b.Option, plugin)
		if len(b.Changes) > 0 {
			next := "Then change this"
			for _, b := range append([]*setup.NodeBuild{b}, b.Also...) {
				fmt.Fprintf(text, "\n%s in %s:\n\n", next, filepath.ToSlash(b.Config))
				for _, c := range b.Changes {
					fmt.Fprintf(text, "    - %s\n    + %s\n", c.Old, c.New)
				}
				next = "And this"
			}
		} else {
			fmt.Fprintf(text, `
This is what to change in %s:

    https://github.com/gav4you/go4wind/blob/main/docs/front-ends.md#in-place-of-nuxts-module
`, config)
		}
	}
	if other := b.Idle; other != nil {
		fmt.Fprintf(text, "\n%s names %s too. Vite gives that the finished stylesheet, so it has nothing to do. Take it out there, unless another tool needs it.\n",
			filepath.ToSlash(other.Config), cmp.Or(other.Package, filepath.ToSlash(other.Plugin)))
	}
	if len(r.More) > 0 {
		fmt.Fprintf(text, "\nThe same goes for %s. With -cwd and the folder, this command says what to change there.\n", filepath.ToSlash(setup.InWords(r.More)))
	}
	if n := len(r.Dockerfiles); n > 0 && !isFromNPM() { // npm installs it there too
		has := "has a stage"
		if n > 1 {
			has = "have stages"
		}
		fmt.Fprintf(text, `
%s %s for Node, without %s. This is how to add it:

    https://github.com/gav4you/go4wind/blob/main/docs/front-ends.md#in-a-dockerfile
`, filepath.ToSlash(setup.InWords(r.Dockerfiles)), has, command)
	}
	if r.Template != "" {
		fmt.Fprintf(text, `
For templates outside %s, such as %s, this makes a stylesheet in the same design:

    %[3]s -frontend %[1]s -i %[4]s -o %[5]s
`, filepath.ToSlash(b.Folder), filepath.ToSlash(r.Template), howToRun(), stylesheet, filepath.ToSlash(r.Output))
	}
	return text.String()
}

// inPlaceOfPackages says how a front end gets the packages of this command from npm. The
// config is "" if none names Tailwind, as when a script runs its command.
func inPlaceOfPackages(s setup.StandIns, config, stylesheet, name string) string {
	const docs = "    https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages\n"
	text, first := new(strings.Builder), s.Files[0]
	file, in := filepath.ToSlash(first.Name), ""
	if s.Folder != "." {
		in = ", in the folder " + filepath.ToSlash(s.Folder)
	}
	commands := "    " + strings.Join(s.Commands, "\n    ") + "\n"
	switch {
	case len(first.Changes) > 0:
		if config == "" {
			fmt.Fprintf(text, "\nTo let %s do what Tailwind does here, change only this in %s:\n", command, file)
		} else {
			fmt.Fprintf(text, "\n%s builds %s with %s. To let %s do it, change only this in %s:\n", config, stylesheet, name, command, file)
		}
		for i, f := range s.Files {
			if i > 0 {
				fmt.Fprintf(text, "\nAnd this in %s:\n", filepath.ToSlash(f.Name))
			}
			for i, c := range f.Changes {
				fmt.Fprintf(text, "%s    - %s\n    + %s\n", strings.Repeat("\n", 1-min(i, 1)), c.Old, c.New)
			}
		}
		if s.ByNPM {
			fmt.Fprintf(text, "\nThese commands do it%s. After a change by hand, npm would keep Tailwind's packages:\n\n%s\n", in, commands)
		} else {
			fmt.Fprintf(text, "\nThen run %s. ", s.Commands[0])
		}
		fmt.Fprintf(text, "If other packages bring Tailwind along too, this is how to tell them:\n\n%s", docs)
	case len(s.Kept) > 0:
		fmt.Fprintf(text, "\n%s names %s, but npm has kept Tailwind's own %s, because the version is right. These commands change that%s:\n\n%s", file, command, setup.InWords(s.Kept), in, commands)
	case s.Has:
		fmt.Fprintf(text, "\n%s builds %s with %s. By %s, that is %s already.\n", config, stylesheet, name, file, command)
	default:
		fmt.Fprintf(text, "\n%s builds %s with %s, and another package than yours brings Tailwind along. This is what to write into %s, so that %s takes its place:\n\n%s", config, stylesheet, name, file, command, docs)
	}
	return text.String()
}

// inFolder returns a path as it is in the folder dir, with slashes.
func inFolder(dir, path string) string {
	if rel, err := filepath.Rel(dir, path); err == nil {
		path = rel
	}
	return filepath.ToSlash(path)
}
