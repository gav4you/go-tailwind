// Command survey finds out how Go projects are set up with Tailwind. It reads
// the public modules that import given packages, from pkg.go.dev and the Go
// module proxy, and writes one row for each module.
//
//	go run ./survey importers [-sample N] PACKAGE... > modules.txt
//	go run ./survey scan [-newest] modules.txt > projects.csv
//	go run ./survey report projects.csv
//	go run ./survey evidence projects.csv > evidence.jsonl
//
// Only parts of each module are read: the list of its files, and the files that
// say something about its styles. The evidence is what the rows are based on, to
// check them by hand: it holds text from the projects, so keep it out of this
// repository.
package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go-tailwind/research/modules"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "survey:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 2 {
		return errors.New("say what to do: importers, scan, report or evidence")
	}
	switch args[0] {
	case "importers":
		return importers(args[1:])
	case "scan":
		return scan(args[1:])
	case "report":
		return report(args[1])
	case "evidence":
		return evidence(args[1])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

// importers prints the packages that import the given ones, one for each
// repository. With -sample, it takes that many of each at random, always the
// same ones.
func importers(args []string) error {
	flags := flag.NewFlagSet("importers", flag.ContinueOnError)
	sample := flags.Int("sample", 0, "how many repositories to take for each package, 0 for all")
	if err := flags.Parse(args); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, pkg := range flags.Args() {
		packages := map[string]string{} // by repository
		token := ""
		for {
			query := url.Values{"limit": {"1000"}}
			if token != "" {
				query.Set("token", token)
			}
			data, err := modules.Get("https://pkg.go.dev/v1/imported-by/" + pkg + "?" + query.Encode())
			if err != nil {
				return err
			}
			var page struct {
				ImportedBy struct {
					Items         []string
					Total         int
					NextPageToken string
				}
			}
			if err := json.Unmarshal(data, &page); err != nil {
				return err
			}
			for _, path := range page.ImportedBy.Items {
				if root := repository(path); packages[root] == "" {
					packages[root] = path
				}
			}
			if token = page.ImportedBy.NextPageToken; token == "" {
				break
			}
		}
		roots := slices.Sorted(maps.Keys(packages))
		if *sample > 0 && *sample < len(roots) {
			random := rand.New(rand.NewPCG(1, 2))
			random.Shuffle(len(roots), func(i, j int) { roots[i], roots[j] = roots[j], roots[i] })
			roots = roots[:*sample]
		}
		fmt.Fprintf(os.Stderr, "%s: %d repositories\n", pkg, len(roots))
		for _, root := range roots {
			if !seen[root] {
				seen[root] = true
				fmt.Println(packages[root])
			}
		}
	}
	return nil
}

// repository gives the root of the repository that a package is in. Where its
// path doesn't tell, that is the package itself.
func repository(path string) string {
	parts := strings.Split(path, "/")
	switch parts[0] {
	case "github.com", "gitlab.com", "bitbucket.org", "codeberg.org":
		if len(parts) > 3 {
			parts = parts[:3]
		}
	}
	return strings.Join(parts, "/")
}

func scan(args []string) error {
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	newest := flags.Bool("newest", false, "the file lists modules, and not packages that pkg.go.dev knows")
	if err := flags.Parse(args); err != nil {
		return err
	}
	open := modules.Open
	if *newest {
		open = modules.Newest
	}
	file, err := os.Open(flags.Arg(0))
	if err != nil {
		return err
	}
	defer file.Close()
	var paths []string
	for lines := bufio.NewScanner(file); lines.Scan(); {
		paths = append(paths, lines.Text())
	}
	out := csv.NewWriter(os.Stdout)
	out.Write(header)
	for _, p := range parallel(paths, func(path string) *project {
		m, err := open(path)
		if err != nil {
			return &project{Module: modules.Module{Path: path}, Problem: strings.ReplaceAll(err.Error(), "\n", " ")}
		}
		return examine(m)
	}) {
		out.Write(p.row())
	}
	out.Flush()
	return out.Error()
}

// parallel calls f for each of the items, many at once, as most of the time
// goes into waiting for servers.
func parallel[In, Out any](items []In, f func(In) Out) []Out {
	results := make([]Out, len(items))
	work := make(chan int)
	var done sync.WaitGroup
	for range 24 {
		done.Go(func() {
			for i := range work {
				results[i] = f(items[i])
				if i%100 == 0 {
					fmt.Fprintf(os.Stderr, "%d of %d\n", i, len(items))
				}
			}
		})
	}
	for i := range items {
		work <- i
	}
	close(work)
	done.Wait()
	return results
}
