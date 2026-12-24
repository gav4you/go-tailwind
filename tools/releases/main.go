// Command releases follows the releases of Tailwind CSS. It finds the versions
// that are newer than the two engines in this repository, compares an engine with
// another version, and brings the data and the recordings to it. The workflow in
// .github/workflows/tailwind-releases.yml runs it four times a day. README.md
// says more.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
)

const usage = `usage: go run ./tools/releases <command>

  check
        say which versions of Tailwind on npm are newer than the engines
  compare [-o file] [-json file] [-keep] <version>
        compare an engine with a version of Tailwind in a copy of the repository,
        and write a report. The version is that of a release, or insiders for the
        newest state of Tailwind's main branch. With 3 or 4, it is the version
        that the engine matches: the command then fails when they are not the same
  update <version>
        install a version of Tailwind in the repository, and write the data of the
        engine and the recordings again with it
  issues <folder>
        file the reports in a folder as issues on GitHub, for the workflow
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := command(ctx, os.Args[1:]); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "releases:", err)
		os.Exit(1)
	}
}

var errUsage = errors.New("wrong arguments")

func command(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	name, args := args[0], args[1:]
	flags := flag.NewFlagSet(name, flag.ExitOnError)
	flags.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	switch name {
	case "check":
		flags.Parse(args)
		if flags.NArg() != 0 {
			return errUsage
		}
		return checkCommand(ctx)
	case "compare":
		output := flags.String("o", "", "")
		data := flags.String("json", "", "")
		keep := flags.Bool("keep", false, "")
		flags.Parse(args)
		if flags.NArg() != 1 {
			return errUsage
		}
		return compareCommand(ctx, flags.Arg(0), *output, *data, *keep)
	case "update":
		flags.Parse(args)
		if flags.NArg() != 1 {
			return errUsage
		}
		return updateCommand(ctx, flags.Arg(0))
	case "issues":
		flags.Parse(args)
		if flags.NArg() != 1 {
			return errUsage
		}
		return issuesCommand(ctx, flags.Arg(0))
	case "builds": // compare starts it
		return buildsCommand(args)
	}
	return errUsage
}

// checkCommand prints what is new. On GitHub it also gives the versions to the
// next jobs, as a list in JSON.
func checkCommand(ctx context.Context) error {
	news, err := check(ctx)
	if err != nil {
		return err
	}
	versions := []string{}
	for _, n := range news {
		fmt.Println(n)
		if n.engine != "" && n.isNew() {
			versions = append(versions, n.newest)
		}
	}
	name := os.Getenv("GITHUB_OUTPUT")
	if name == "" {
		return nil
	}
	list, err := json.Marshal(versions)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "versions=%s\n", list)
	return errors.Join(err, f.Close())
}

// news is about one major version of Tailwind.
type news struct {
	major  int
	engine string // the version that the engine matches, or "" without an engine
	newest string // the newest release
}

func (n news) isNew() bool { return n.engine != n.newest }

func (n news) String() string {
	switch {
	case n.engine == "":
		return fmt.Sprintf("Tailwind %d: %s is out, and there is no engine for it", n.major, n.newest)
	case n.isNew():
		return fmt.Sprintf("Tailwind %d: %s is out, and the engine matches %s", n.major, n.newest, n.engine)
	}
	return fmt.Sprintf("Tailwind %d: the engine matches the newest version, %s", n.major, n.engine)
}

// check compares the engines with the releases on npm. Major versions before the
// first engine do not count.
func check(ctx context.Context) (all []news, err error) {
	p, err := npm.read(ctx, "tailwindcss")
	if err != nil {
		return nil, err
	}
	newest := p.newest()
	for _, e := range engines {
		n := news{major: e.major, engine: e.version, newest: e.version}
		on, _ := parseRelease(e.version)
		if r, ok := newest[e.major]; ok && r.compare(on) > 0 {
			n.newest = r.String()
		}
		all = append(all, n)
		delete(newest, e.major)
	}
	last := engines[len(engines)-1].major
	for major, r := range newest {
		if major > last {
			all = append(all, news{major: major, newest: r.String()})
		}
	}
	return all, nil
}

func engineFor(major int) *engine {
	for i := range engines {
		if engines[i].major == major {
			return &engines[i]
		}
	}
	return nil
}

// find reads the version that an argument names, and finds the engine for it.
func find(ctx context.Context, argument string) (e *engine, version string, err error) {
	for i := range engines {
		if argument == fmt.Sprint(engines[i].major) {
			return &engines[i], engines[i].version, nil
		}
	}
	if argument == "insiders" {
		p, err := npm.read(ctx, "tailwindcss")
		if err != nil {
			return nil, "", err
		}
		argument = p.DistTags["insiders"]
	}
	if insiders.MatchString(argument) {
		return &engines[len(engines)-1], argument, nil // of the next version
	}
	r, ok := parseRelease(argument)
	if !ok {
		return nil, "", fmt.Errorf("%q is not a version of Tailwind", argument)
	}
	if e = engineFor(r.major); e == nil {
		return nil, "", fmt.Errorf("there is no engine for Tailwind %d", r.major)
	}
	return e, argument, nil
}

func compareCommand(ctx context.Context, argument, output, data string, keep bool) error {
	e, version, err := find(ctx, argument)
	if err != nil {
		return err
	}
	root, err := repositoryRoot(ctx)
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "releases-")
	if err != nil {
		return err
	}
	if !keep {
		defer os.RemoveAll(scratch)
	}
	c, err := e.compare(ctx, root, version, scratch, os.Stderr)
	if err != nil {
		return err
	}
	c.Run = workflowRun()
	if data != "" {
		b, err := json.MarshalIndent(c, "", " ")
		if err != nil {
			return err
		}
		if err := writeNew(data, b); err != nil {
			return err
		}
	}
	report := []byte(c.markdown())
	if output != "" {
		err = writeNew(output, report)
	} else {
		_, err = os.Stdout.Write(report)
	}
	if err == nil && version == e.version && !c.passes() {
		err = fmt.Errorf("not everything is the same as with Tailwind %s", version)
	}
	return err
}

func writeNew(name string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, content, 0o644)
}

func updateCommand(ctx context.Context, argument string) error {
	e, version, err := find(ctx, argument)
	if err != nil {
		return err
	}
	root, err := repositoryRoot(ctx)
	if err != nil {
		return err
	}
	source, err := os.MkdirTemp("", "releases-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(source)
	if err := download(ctx, version, source); err != nil {
		return err
	}
	problems, err := e.update(ctx, root, version, source, os.Stderr)
	if err != nil {
		return err
	}
	var failed []string
	for _, p := range problems {
		if p.Compares && version != e.version {
			fmt.Fprintf(os.Stderr, "%s has written its files, and passes when the engine is ported\n", p.Step)
			continue
		}
		failed = append(failed, p.Step)
	}
	if len(failed) > 0 {
		return fmt.Errorf("these failed: %s", strings.Join(failed, ", "))
	}
	return nil
}

func repositoryRoot(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return filepath.FromSlash(strings.TrimSpace(string(out))), nil
}

// workflowRun is the page of the run on GitHub that this is a part of, or "".
func workflowRun() string {
	server, repository, id := os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_RUN_ID")
	if server == "" || repository == "" || id == "" {
		return ""
	}
	return server + "/" + repository + "/actions/runs/" + id
}
