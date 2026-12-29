// Command compare builds many projects with real Tailwind and with other
// programs, and compares the stylesheets.
//
//	go run ./compare fetch -tailwind 3 projects.csv DIR
//	go run ./compare local -tailwind 3 DIR
//	go run ./compare browser projects.csv DIR
//	go run ./compare build -tool tailwind DIR
//	go run ./compare build -tool go4wind DIR
//	go run ./compare diff -got go4wind DIR
//	go run ./compare report -known FILE -o FOLDER DIR...
//	go run ./compare speed DIR tailwind go4wind
//	go run ./compare size DIR tailwind
//	go run ./compare upgrade DIR
//	go run ./compare stray DIR
//	go run ./compare conflicts DIR
//	go run ./compare unseen DIR
//	go run ./compare options -program go4wind DIR...
//	go run ./compare swap -tailwind "node DIR/node_modules/…/cli.js" DIR
//	go run ./compare emails DIR...
//	go run ./compare stale DIR
//	go run ./compare first DIR
//	go run ./compare programs DIR
//	go run ./compare sorted DIR
//	go run ./compare sort lists.txt > sorted.txt
//	go run ./compare lists DIR > lists.txt
//	go run ./compare merged DIR lists.txt npm.txt
//
// The projects are the rows of a survey (see ../survey) with that version of
// Tailwind. DIR has a node_modules folder with the npm packages that the
// projects need: tailwindcss, for version 4 also @tailwindcss/cli, and plugins.
//
// Configs are programs of people nobody here knows. Real Tailwind runs them, so
// run "compare build" where they can do no harm: without network, and as a user
// that can write to DIR/out only. ../bench/run.sh does that.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("say what to do: fetch, local, browser, build, diff, report, upgrade, speed, size, stray, conflicts, unseen, options, swap, emails, stale, first, programs, sorted, sort, lists or merged")
	}
	command, args := args[0], args[1:]
	flags := flag.NewFlagSet("compare "+command, flag.ContinueOnError)
	switch command {
	case "fetch":
		version := flags.String("tailwind", "4", "the `version` of Tailwind to take projects with")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() < 2 {
			return errors.New("name the survey's file and the folder for the projects")
		}
		return fetch(flags.Args()[:flags.NArg()-1], flags.Arg(flags.NArg()-1), *version)
	case "browser":
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() < 2 {
			return errors.New("name the survey's file and the folder for the projects")
		}
		return browser(flags.Args()[:flags.NArg()-1], flags.Arg(flags.NArg()-1))
	case "local":
		version := flags.String("tailwind", "4", "the `version` of Tailwind to look for")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return local(flags.Arg(0), *version)
	case "build":
		tool := flags.String("tool", "tailwind", "the program to build with")
		program := flags.String("program", "", "the `command` to run, if it is not the tool's name")
		parallel := flags.Int("j", 3, "how many builds at once")
		only := flags.String("only", "", "build only the jobs whose name matches this regular `expression`")
		unlike := flags.String("unlike", "", "build only the stylesheets that this `tool` has built in another way, to look twice")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return buildAll(flags.Arg(0), *tool, *program, *parallel, *only, *unlike)
	case "diff":
		ref := flags.String("ref", "tailwind", "the build to compare with")
		got := flags.String("got", "go4wind", "the build to check")
		show := flags.Int("n", 0, "how many differences to print for each stylesheet")
		only := flags.String("only", "", "compare only the jobs whose name matches this regular `expression`")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return diffAll(flags.Arg(0), *ref, *got, *show, *only)
	case "report":
		tools := flags.String("tools", "go4wind go4windjs", "the `programs` to compare with Tailwind")
		known := flags.String("known", "", "the `file` with the differences that nobody needs to hear about")
		folder := flags.String("o", "", "the `folder` for the results")
		least := flags.Int("least", 1, "how many stylesheets Tailwind has to have built, or else something is wrong with the bench")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() == 0 || *known == "" || *folder == "" {
			return errors.New("name the list of known differences, the folder for the results, and the folders with the projects")
		}
		return report(flags.Args(), strings.Fields(*tools), *known, *folder, *least)
	case "upgrade":
		program := flags.String("program", "go4windjs", "the `command` that has the command upgrade")
		parallel := flags.Int("j", 3, "how many projects at once")
		only := flags.String("only", "", "upgrade only the jobs whose name matches this regular `expression`")
		theirs := flags.String("theirs", "", "the `file` that TestUpgradeTheirs has written about Tailwind's own tool")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return upgradeAll(flags.Arg(0), *program, *parallel, *only, *theirs)
	case "speed":
		only := flags.String("only", "", "time only the jobs whose name matches this regular `expression`")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() < 2 {
			return errors.New("name the folder with the projects and at least one tool")
		}
		return speed(flags.Arg(0), flags.Args()[1:], *only)
	case "size":
		only := flags.String("only", "", "measure only the jobs whose name matches this regular `expression`")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() < 2 {
			return errors.New("name the folder with the projects and at least one tool")
		}
		return size(flags.Arg(0), flags.Args()[1:], *only)
	case "stray":
		only := flags.String("only", "", "measure only the jobs whose name matches this regular `expression`")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return strayAll(flags.Arg(0), *only)
	case "conflicts":
		only := flags.String("only", "", "look only at the jobs whose name matches this regular `expression`")
		show := flags.Int("n", 0, "how many to print")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return conflicts(flags.Arg(0), *only, *show)
	case "unseen":
		only := flags.String("only", "", "look only at the jobs whose name matches this regular `expression`")
		show := flags.Int("n", 0, "how many to print")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return unseen(flags.Arg(0), *only, *show)
	case "options":
		program := flags.String("program", "", "the `command` that would take the place of Tailwind's")
		show := flags.Int("n", 0, "how many projects to show in which it can't")
		list := flags.Bool("list", false, "print the commands of the projects in one folder, also those that build nothing")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if *list {
			return listCommands(flags.Arg(0))
		}
		return options(*program, flags.Args(), *show)
	case "swap":
		var tailwind []string
		flags.Func("tailwind", "Tailwind's `command`, such as \"node …/cli.js\"; can be given again, for where the first one stops", func(s string) error {
			tailwind = append(tailwind, s)
			return nil
		})
		program := flags.String("program", "go4wind", "the `command` that takes its place")
		modules := flags.String("modules", "", "the `folder` with the npm packages (default: DIR/node_modules)")
		only := flags.String("only", "", "take only the projects whose name matches this regular `expression`")
		parallel := flags.Int("j", 1, "how many projects at the same time")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return swap(tailwind, *program, *modules, flags.Arg(0), *only, *parallel)
	case "stale":
		show := flags.Int("n", 20, "how many projects to print, those that lack the most first")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return stale(flags.Arg(0), *show)
	case "first":
		show := flags.Int("n", 4, "how many of the rules that differ to print for each project")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return first(flags.Arg(0), *show)
	case "programs":
		real := flags.Bool("real", false, "build one program of each project and measure what it adds")
		only := flags.String("only", "", "look only at the projects whose name matches this regular `expression`")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return programs(flags.Arg(0), *real, *only)
	case "emails":
		if err := flags.Parse(args); err != nil {
			return err
		}
		return emails(flags.Args())
	case "sorted":
		only := flags.String("only", "", "look only at the jobs whose name matches this regular `expression`")
		show := flags.Int("n", 0, "how many projects to print, those with the most sorted attributes first")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return sorted(flags.Arg(0), *only, *show)
	case "sort":
		version := flags.String("tailwind", "4", "the `version` of Tailwind")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return sortLists(flags.Arg(0), *version)
	case "lists":
		only := flags.String("only", "", "take only the jobs whose name matches this regular `expression`")
		n := flags.Int("n", 20000, "how many lists to print")
		if err := flags.Parse(args); err != nil {
			return err
		}
		return lists(flags.Arg(0), *only, *n)
	case "merged":
		only := flags.String("only", "", "use the stylesheets of the jobs whose name matches this regular `expression`")
		tool := flags.String("finished", "", "use the finished stylesheets that this `tool` built, instead of one with the lists' classes only")
		show := flags.Int("n", 0, "how many differences to print")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() < 3 {
			return errors.New("name the folder with the projects, the file with the lists and the one with a merger's results")
		}
		return merged(flags.Arg(0), *only, *tool, flags.Arg(1), flags.Arg(2), flags.Arg(3), *show)
	}
	return fmt.Errorf("unknown command %q", command)
}
