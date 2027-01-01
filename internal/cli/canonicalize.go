package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind4"
)

const canonicalizeUsage = `Usage: %[1]s canonicalize [options] [class names]
       %[1]s canonicalize -files [options] [files]

Writes class names in their shortest form, as Tailwind 4 recommends it:

  mt-2 mb-2 flex-shrink-0   is   my-2 shrink-0

Each argument, or each line of standard input, is a list of class names. The
result has their recommended order. Without -files, this command does the same
as that of Tailwind.

With -files it looks at the class names in a project's files, and prints what can
be shorter, one a line. -write changes the files, if git can bring them back.

`

// runCanonicalize runs the command's canonicalize and returns its exit status. o has
// what no argument sets.
func runCanonicalize(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	return canonicalize(o, args, os.Stdin, isTerminal(os.Stdin), stdout, stderr)
}

func canonicalize(o go4wind.Options, args []string, stdin io.Reader, noStdin bool, stdout, stderr io.Writer) int {
	f := NewFlags()
	css := f.String("css, i, input", "", "`file` with the stylesheet that loads Tailwind (default: only Tailwind's own; with -files the one in the project that has @import \"tailwindcss\")")
	format := f.String("format", "text", "`format` of the output: text, json or jsonl")
	stream := f.Bool("stream", "read lists from standard input, and write the result of each line at once")
	inFiles := f.Bool("files", "look at the class names in files, by default those that a build scans")
	writes := f.Bool("write", "with -files: change the files")
	force := f.Bool("force", "with -write: change files too that git could not bring back")
	rem := f.String("rem", "", "`pixels` that a rem has on the pages, such as 16: then mt-[16px] is mt-4")
	cwd := f.String("cwd", ".", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	f.IsWord = func(word string) bool { return !*inFiles && isName(word) }
	words, err := f.Parse(args)
	help := func() {
		fmt.Fprintf(stdout, canonicalizeUsage, command)
		f.List(stdout)
	}
	if err == flag.ErrHelp || err == nil && len(args) == 0 && isTerminal(stdout) {
		help()
		return 0
	}
	name := command + " canonicalize"
	if err != nil {
		return Misused(stderr, name, err)
	}
	defer runtime.KeepAlive(headroom())
	o.Dir = *cwd
	o.Input = PathIn(*cwd, *css)
	options := tailwind4.CanonicalizeOptions{Collapse: true, LogicalToPhysical: true}
	if *rem != "" {
		if _, err := fmt.Sscanf(*rem+"\n", "%g\n", &options.Rem); err != nil || options.Rem <= 0 {
			return Misused(stderr, name, fmt.Errorf("the option -rem can't be %q", *rem))
		}
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, message(err))
		return 1
	}
	switch {
	case *format != "text" && *format != "json" && *format != "jsonl":
		return fail(fmt.Errorf("Invalid value for --format: %s", *format))
	case *inFiles && *stream:
		return Misused(stderr, name, errors.New("-files and -stream can't be together"))
	case !*inFiles && (*writes || *force), *force && !*writes:
		return Misused(stderr, name, errors.New("-write needs -files, and -force needs -write"))
	case *inFiles:
		return shortenFiles(o, go4wind.CanonicalizeOptions{Files: words, Rem: options.Rem}, *format, *writes, *force, stdout, stderr)
	}

	o.Version = 4
	if o.Input == "" {
		o.InputCSS = `@import "tailwindcss";`
	}
	if !*stream && len(words) == 0 {
		if !noStdin {
			if words, err = readLists(stdin); err != nil {
				return fail(err)
			}
		}
		if len(words) == 0 {
			help()
			return fail(errors.New("No candidate groups provided"))
		}
	}
	z, err := go4wind.NewCanonicalizer(o, options)
	if err != nil {
		return fail(err)
	}
	if *stream {
		return streamLists(stdin, stdout, *format, z.List)
	}
	printLists(stdout, words, *format, z.List)
	return 0
}

// readLists returns the lists of class names in standard input, one a line.
func readLists(stdin io.Reader) (lists []string, err error) {
	lines, err := io.ReadAll(stdin)
	for line := range strings.SplitSeq(string(lines), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lists = append(lists, line)
		}
	}
	return lists, err
}

// streamLists prints what change makes of each line of standard input, at once. It returns the
// exit status.
func streamLists(stdin io.Reader, stdout io.Writer, format string, change func(list string) string) int {
	out := bufio.NewWriter(stdout)
	defer out.Flush()
	lines := bufio.NewReader(stdin)
	first := true
	if format == "json" {
		out.WriteString("[")
	}
	for {
		line, err := lines.ReadString('\n')
		if line == "" && err != nil {
			break
		}
		r := changed(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), change)
		switch format {
		case "text":
			out.WriteString(r.Output + "\n")
		case "jsonl":
			out.WriteString(asJSON(r, "", "") + "\n")
		case "json":
			if !first {
				out.WriteString(",")
			}
			out.WriteString("\n  " + asJSON(r, "  ", "  "))
		}
		first = false
		if out.Flush() != nil {
			return 1 // nobody reads it any more
		}
	}
	if format == "json" {
		if !first {
			out.WriteString("\n")
		}
		out.WriteString("]")
	}
	return 0
}

// result is what the command prints for a list of class names.
type result struct {
	Input   string `json:"input"`
	Output  string `json:"output"`
	Changed bool   `json:"changed"`
}

func changed(list string, change func(list string) string) result {
	now := change(list)
	return result{list, now, now != list}
}

// printLists prints what change makes of lists.
func printLists(stdout io.Writer, lists []string, format string, change func(list string) string) {
	out := bufio.NewWriter(stdout)
	defer out.Flush()
	results := make([]result, len(lists))
	for i, list := range lists {
		results[i] = changed(list, change)
	}
	switch format {
	case "json":
		fmt.Fprintln(out, asJSON(results, "", "  "))
	case "jsonl":
		for _, r := range results {
			fmt.Fprintln(out, asJSON(r, "", ""))
		}
	default:
		for _, r := range results {
			fmt.Fprintln(out, r.Output)
		}
	}
}

// asJSON writes a value as JSON.stringify does. Each line but the first starts with prefix.
func asJSON(value any, prefix, indent string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent(prefix, indent)
	}
	enc.Encode(value)
	// These are the two that Go escapes and JavaScript doesn't
	return strings.NewReplacer(`\u2028`, "\u2028", `\u2029`, "\u2029").Replace(strings.TrimSuffix(b.String(), "\n"))
}

// shortenFiles is the command with -files.
func shortenFiles(o go4wind.Options, co go4wind.CanonicalizeOptions, format string, writes, force bool, stdout, stderr io.Writer) int {
	res, err := go4wind.Canonicalize(o, co)
	if err != nil {
		fmt.Fprintln(stderr, message(err))
		return 2
	}
	printChanges(stdout, res.Changes, format, go4wind.Change.String)
	found := count(len(res.Changes), "place") + " in " + count(len(res.Files), "file")
	if len(res.Changes) == 0 {
		fmt.Fprintf(stderr, "%s: no class names that can be shorter in %s\n", command, count(len(res.Files), "file"))
		return 0
	}
	if !writes {
		fmt.Fprintf(stderr, "%s: %s; -write changes them\n", command, found)
		return 1
	}
	if err := res.Write(force); err != nil {
		var unsafe *go4wind.UnsafeError
		text := message(err)
		if errors.As(err, &unsafe) {
			text += "\nCommit them first, or use -force."
		}
		fmt.Fprintln(stderr, text)
		return 2
	}
	fmt.Fprintf(stderr, "%s: changed %s\n", command, found)
	return 0
}

// printChanges prints what differs in files. text says how to write one.
func printChanges(stdout io.Writer, changes []go4wind.Change, format string, text func(go4wind.Change) string) {
	switch format {
	case "json":
		if changes == nil {
			changes = []go4wind.Change{}
		}
		fmt.Fprintln(stdout, asJSON(changes, "", "  "))
	case "jsonl":
		for _, c := range changes {
			fmt.Fprintln(stdout, asJSON(c, "", ""))
		}
	default:
		for _, c := range changes {
			fmt.Fprintln(stdout, text(c))
		}
	}
}
