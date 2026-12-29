// Command scorecard works out how far go4wind is, one area at a time: how much
// of Tailwind it matches, and how many of Tailwind's own gaps it fills. The
// numbers are in matching.json and gaps.json in this folder, and README.md says
// what they mean and when they may change.
//
//	go run ./scorecard              the scores of today
//	go run ./scorecard write        write the tables in README.md, matching.md and gaps.md
//	go run ./scorecard record       add the scores to history.csv, and write the tables
//	go run ./scorecard json         everything with its scores, for a page or another tool
//	go run ./scorecard reports TAILWINDCSS GO4WIND
//	                                build the cases in reports.json with both
//	                                commands, and say where they differ
//	go run ./scorecard cover FILE   how much of each package the tests run, from a
//	                                profile of go test -coverpkg=./... -coverprofile=FILE
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "scorecard:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 2 && args[0] == "cover" {
		return cover(args[1])
	}
	if len(args) == 3 && args[0] == "reports" {
		return reports("scorecard", args[1], args[2])
	}
	c, err := load("scorecard")
	if err != nil {
		return err
	}
	if errs := c.check(); len(errs) > 0 {
		return errors.Join(errs...)
	}
	if len(args) == 0 {
		c.print()
		return nil
	}
	switch args[0] {
	case "write":
		return c.write()
	case "record":
		if err := c.record(time.Now().Format(time.DateOnly)); err != nil {
			return err
		}
		return c.write()
	case "json":
		out := json.NewEncoder(os.Stdout)
		out.SetEscapeHTML(false)
		return out.Encode(c.export())
	}
	return errors.New("say what to do: nothing, write, record, json, reports TAILWINDCSS GO4WIND or cover FILE")
}

// write brings the files up to date that are made from the data.
func (c *card) write() error {
	files, err := c.files()
	if err != nil {
		return err
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(c.dir, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (c *card) print() {
	for _, s := range c.sides() {
		fmt.Printf("%s: %s\n", s.Name, percent(s.Score))
		for _, a := range s.Areas {
			fmt.Printf("  %6s  %-34s weakest: %s, %s\n", percent(a.Score), a.Name, a.Weakest.Name, percent(a.Weakest.Score))
		}
	}
}
