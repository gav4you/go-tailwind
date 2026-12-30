package main

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// cover adds up a profile that go test wrote with -coverpkg=./... In such a
// profile each statement is there once for every package with tests, so go tool
// cover counts it as not run when only one of them runs it.
func cover(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()

	type block struct {
		pkg        string
		statements int
		run        bool
	}
	blocks := map[string]*block{}
	in := bufio.NewScanner(f)
	for in.Scan() {
		line := in.Text()
		if strings.HasPrefix(line, "mode:") {
			continue
		}
		// github.com/gav4you/go4wind/go4wind/build.go:10.2,12.3 2 1
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return fmt.Errorf("%s: can't read %q", file, line)
		}
		b := blocks[fields[0]]
		if b == nil {
			name, _, _ := strings.Cut(fields[0], ":")
			n, err := strconv.Atoi(fields[1])
			if err != nil {
				return fmt.Errorf("%s: can't read %q", file, line)
			}
			b = &block{pkg: path.Dir(name), statements: n}
			blocks[fields[0]] = b
		}
		b.run = b.run || fields[2] != "0"
	}
	if err := in.Err(); err != nil {
		return err
	}

	all, run := map[string]int{}, map[string]int{}
	for _, b := range blocks {
		for _, name := range []string{b.pkg, "all"} {
			all[name] += b.statements
			if b.run {
				run[name] += b.statements
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if name != "all" && all[name] > 0 {
			fmt.Printf("%6s  %6d of %6d  %s\n", percent(100*float64(run[name])/float64(all[name])), run[name], all[name], name)
		}
	}
	if all["all"] > 0 {
		fmt.Printf("%6s  %6d of %6d  all\n", percent(100*float64(run["all"])/float64(all["all"])), run["all"], all["all"])
	}
	return nil
}
