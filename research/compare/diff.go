package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/cssdiff"
)

func readResults(root, tool string) (map[string]result, error) {
	f, err := os.Open(filepath.Join(root, "out", strings.TrimSuffix(tool, ".normal")+".jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	results := map[string]result{}
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var r result
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			return nil, err
		}
		results[r.Name] = r
	}
	return results, lines.Err()
}

// diffAll compares what two tools built, and says which stylesheets differ and
// which errors one has and the other has not.
func diffAll(root, ref, got string, show int, only string) error {
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	refs, err := readResults(root, ref)
	if err != nil {
		return err
	}
	gots, err := readResults(root, got)
	if err != nil {
		return err
	}
	var neither, onlyGot, same int
	failed := map[string][]string{}
	type difference struct {
		name string
		*cssdiff.Result
	}
	var differ []difference
	for _, j := range jobs {
		r, g := refs[j.Name], gots[j.Name]
		switch {
		case r.Error != "" && g.Error != "":
			neither++
			continue
		case r.Error != "":
			onlyGot++
			continue
		case g.Error != "":
			reason := reason(g)
			failed[reason] = append(failed[reason], j.Name)
			continue
		}
		want, err := os.ReadFile(filepath.Join(root, "out", ref, j.Name))
		if err != nil {
			return err
		}
		have, err := os.ReadFile(filepath.Join(root, "out", got, j.Name))
		if err != nil {
			return err
		}
		if string(want) == string(have) {
			same++
			continue
		}
		differ = append(differ, difference{j.Name, cssdiff.Compare(string(want), string(have))})
	}
	errorCount := 0
	for _, names := range failed {
		errorCount += len(names)
	}
	total := same + len(differ) + errorCount
	fmt.Printf("%d stylesheets that %s builds: %d the same, %d differ, %d not built by %s\n", total, ref, same, len(differ), errorCount, got)
	fmt.Printf("%d that neither builds, %d that only %s builds\n\n", neither, onlyGot, got)
	reasons := slices.SortedFunc(maps.Keys(failed), func(a, b string) int {
		return cmp.Or(len(failed[b])-len(failed[a]), strings.Compare(a, b))
	})
	for _, reason := range reasons {
		fmt.Printf("%4d  %s   (%s)\n", len(failed[reason]), reason, failed[reason][0])
	}
	slices.SortStableFunc(differ, func(a, b difference) int { return a.Total() - b.Total() })
	fmt.Println()
	for _, d := range differ {
		fmt.Printf("%s: %d missing, %d extra, %d changed, %d elsewhere, of %d rules\n", d.name, len(d.Missing), len(d.Extra), len(d.Changed), len(d.Misordered), d.RefBlocks)
		if show > 0 {
			fmt.Println(d.Report(show))
		}
	}
	return nil
}

var (
	paths   = regexp.MustCompile(`(/|\./|\.\./)?[\w.@~-]+(/[\w.@~-]+)+`)
	numbers = regexp.MustCompile(`\b\d+`) // not the 4 of go4wind
	quoted  = regexp.MustCompile("[\"'`][^\"'`]*[\"'`]")
)

// reason shortens the message of a failed build so that the same ones look the
// same.
func reason(r result) string {
	text := r.Error
	for line := range strings.Lines(r.Log) {
		line = strings.Trim(line, " \t\r\n│┌└|")
		if strings.HasPrefix(line, "go4wind: Tailwind ") {
			continue // it says which version it took, and why
		}
		if len(line) > len("Error:") {
			text = line
			if strings.Contains(strings.ToLower(line), "error") || strings.Contains(line, ":") {
				break
			}
		}
	}
	text = numbers.ReplaceAllString(paths.ReplaceAllString(text, "PATH"), "N")
	return text[:min(len(text), 160)]
}
