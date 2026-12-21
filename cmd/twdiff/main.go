// Command twdiff compares a generated stylesheet with the reference rule by rule.
//
//	twdiff [-n 20] [-summary] reference.css output.css
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gav4you/go-tailwind/internal/cssdiff"
)

func main() {
	limit := flag.Int("n", 20, "entries to show per section")
	summary := flag.Bool("summary", false, "print only the one-line summary")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: twdiff [-n 20] [-summary] reference.css output.css")
		os.Exit(2)
	}
	ref, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	got, err := os.ReadFile(flag.Arg(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	r := cssdiff.Compare(string(ref), string(got))
	if *summary {
		fmt.Println(r.Summary())
	} else {
		fmt.Print(r.Report(*limit))
	}
	if r.Total() != 0 {
		os.Exit(1)
	}
}
