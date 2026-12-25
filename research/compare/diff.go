package main

import (
	"bufio"
	"bytes"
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

// readBuilt reads a file in the folder that the builds write to. The configs that
// they run can leave links in there, and none of them leads out of the folder.
func readBuilt(root, name string) ([]byte, error) {
	out, err := os.OpenRoot(filepath.Join(root, "out"))
	if err != nil {
		return nil, err
	}
	defer out.Close()
	return out.ReadFile(name)
}

func readResults(root, tool string) (map[string]result, error) {
	data, err := readBuilt(root, strings.TrimSuffix(tool, ".normal")+".jsonl")
	if err != nil {
		return nil, err
	}
	results := map[string]result{}
	lines := bufio.NewScanner(bytes.NewReader(data))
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

// A comparison is what two tools made of the same stylesheets.
type comparison struct {
	same             int
	differ           []difference
	failed           map[string][]result // of what only the reference builds, by the reason
	neither, onlyGot int
}

type difference struct {
	name string
	*cssdiff.Result
}

// notBuilt counts the stylesheets that only the reference builds.
func (c *comparison) notBuilt() int {
	n := 0
	for _, results := range c.failed {
		n += len(results)
	}
	return n
}

// total counts the stylesheets that the reference builds.
func (c *comparison) total() int { return c.same + len(c.differ) + c.notBuilt() }

// compare reads what two tools built.
func compare(root, ref, got, only string) (*comparison, error) {
	jobs, err := readJobs(root, only)
	if err != nil {
		return nil, err
	}
	refs, err := readResults(root, ref)
	if err != nil {
		return nil, err
	}
	gots, err := readResults(root, got)
	if err != nil {
		return nil, err
	}
	c := &comparison{failed: map[string][]result{}}
	for _, j := range jobs {
		r, g := refs[j.Name], gots[j.Name]
		switch {
		case r.Error != "" && g.Error != "":
			c.neither++
			continue
		case r.Error != "":
			c.onlyGot++
			continue
		case g.Error != "":
			reason := reason(g)
			c.failed[reason] = append(c.failed[reason], g)
			continue
		}
		want, err := readBuilt(root, filepath.Join(ref, j.Name))
		if err != nil {
			return nil, err
		}
		have, err := readBuilt(root, filepath.Join(got, j.Name))
		if err != nil {
			return nil, err
		}
		if string(want) == string(have) {
			c.same++
			continue
		}
		c.differ = append(c.differ, difference{j.Name, cssdiff.Compare(string(want), string(have))})
	}
	slices.SortStableFunc(c.differ, func(a, b difference) int { return a.Total() - b.Total() })
	return c, nil
}

func (d difference) counts() string {
	return fmt.Sprintf("%d missing, %d extra, %d changed, %d elsewhere, of %d rules", len(d.Missing), len(d.Extra), len(d.Changed), len(d.Misordered), d.RefBlocks)
}

// diffAll compares what two tools built, and says which stylesheets differ and
// which errors one has and the other has not.
func diffAll(root, ref, got string, show int, only string) error {
	c, err := compare(root, ref, got, only)
	if err != nil {
		return err
	}
	fmt.Printf("%d stylesheets that %s builds: %d the same, %d differ, %d not built by %s\n", c.total(), ref, c.same, len(c.differ), c.notBuilt(), got)
	fmt.Printf("%d that neither builds, %d that only %s builds\n\n", c.neither, c.onlyGot, got)
	reasons := slices.SortedFunc(maps.Keys(c.failed), func(a, b string) int {
		return cmp.Or(len(c.failed[b])-len(c.failed[a]), strings.Compare(a, b))
	})
	for _, reason := range reasons {
		fmt.Printf("%4d  %s   (%s)\n", len(c.failed[reason]), reason, c.failed[reason][0].Name)
	}
	fmt.Println()
	for _, d := range c.differ {
		fmt.Printf("%s: %s\n", d.name, d.counts())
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
