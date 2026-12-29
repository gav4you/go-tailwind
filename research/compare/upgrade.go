package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// upgraded says how the upgrade of one stylesheet to Tailwind 4 went. The other fields are
// those of go4wind.UpgradeResult.
type upgraded struct {
	Name, Error string
	Files       int
	Notes       []json.RawMessage
	Looks       []lookChange
	Compared    int // how many lists of classes were compared
}

// lookChange is a go4wind.LookChange.
type lookChange struct {
	Condition, WasNothing bool
	Before, After         string
}

var hexColor = regexp.MustCompile(`#([0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})\b`)

// kind sorts what looks different: "new" is a class that did nothing before, "shade" another
// shade of a color or a style for hover that touch screens don't get, both of which Tailwind 4 has
// on purpose, and "other" everything else.
func (l lookChange) kind() string {
	alphas := func(text string) string {
		return hexColor.ReplaceAllStringFunc(text, func(color string) string {
			switch len(color) {
			case 5:
				return "#" + color[4:]
			case 9:
				return "#" + color[7:]
			}
			return "#"
		})
	}
	switch {
	case l.WasNothing:
		return "new"
	case l.Condition && strings.ReplaceAll(l.After, "@media (hover: hover) | ", "") == l.Before,
		!l.Condition && l.Before != l.After && hexColor.MatchString(l.Before) && alphas(l.Before) == alphas(l.After):
		return "shade"
	}
	return "other"
}

// count adds how a project looks afterwards.
func (u upgraded) count(into map[string]int) {
	if u.Error != "" {
		into["stopped"]++
		return
	}
	into["through"]++
	if u.Compared == 0 {
		return
	}
	into["compared"]++
	into["lists"] += u.Compared
	kinds := map[string]bool{}
	for _, l := range u.Looks {
		kinds[l.kind()] = true
	}
	switch {
	case kinds["other"]:
		into["other"]++
	case kinds["shade"]:
		into["shade"]++
	default:
		into["same"]++
		if len(kinds) == 0 {
			into["unchanged"]++
		}
	}
}

// upgradeAll asks a program what it would change in each project to move it to Tailwind 4, and
// says how many it can move and how they look then. theirs is a file with the same about
// Tailwind's own tool, which TestUpgradeTheirs in the package go4wind writes, or "".
func upgradeAll(root, program string, parallel int, only, theirs string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	results := make([]upgraded, len(jobs))
	work := make(chan int)
	var done sync.WaitGroup
	for range parallel {
		done.Go(func() {
			for i := range work {
				results[i] = upgrade(root, program, jobs[i])
			}
		})
	}
	for i := range jobs {
		work <- i
	}
	close(work)
	done.Wait()

	var lines bytes.Buffer
	ours := map[string]upgraded{}
	all := map[string]int{}
	for _, r := range results {
		ours[r.Name] = r
		r.count(all)
		if err := json.NewEncoder(&lines).Encode(r); err != nil {
			return err
		}
	}
	print := func(title string, n map[string]int) {
		fmt.Printf("%s: %d went through, %d stopped. %d with elements to compare: %d look the same (%d of them with nothing new either), %d have other shades or styles for hover, %d differ in something else\n",
			title, n["through"], n["stopped"], n["compared"], n["same"], n["unchanged"], n["shade"], n["other"])
	}
	print("go4wind", all)
	if theirs != "" {
		b, err := os.ReadFile(theirs)
		if err != nil {
			return err
		}
		tailwind, both, bothTheirs := map[string]int{}, map[string]int{}, map[string]int{}
		for line := range bytes.Lines(b) {
			var r upgraded
			if err := json.Unmarshal(line, &r); err != nil {
				return err
			}
			r.count(tailwind)
			if own, ok := ours[r.Name]; ok && r.Error == "" && own.Error == "" && min(r.Compared, own.Compared) > 0 {
				r.count(bothTheirs)
				own.count(both)
			}
		}
		print("Tailwind's tool, where it didn't stop", tailwind)
		print("where both went through, go4wind", both)
		print("where both went through, Tailwind's tool", bothTheirs)
	}
	return os.WriteFile(filepath.Join(root, "out/upgrade.jsonl"), lines.Bytes(), 0o644)
}

func upgrade(root, program string, j job) upgraded {
	r := upgraded{Name: j.Name}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	args := append(strings.Fields(program), "upgrade", "-format", "json", "-i", j.Input)
	if j.Config != "" {
		args = append(args, "-c", j.Config)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = filepath.Join(root, j.Dir)
	var out, log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &log
	ownGroup(cmd)
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var res struct {
		Files, Notes []json.RawMessage
		Looks        []lookChange
		Compared     int
	}
	// The status is 1 when there is something to change
	if bad := json.Unmarshal(out.Bytes(), &res); bad != nil {
		r.Error = cmp.Or(strings.TrimSpace(log.String()), fmt.Sprint(err))
		return r
	}
	r.Files, r.Notes, r.Looks, r.Compared = len(res.Files), res.Notes, res.Looks, res.Compared
	return r
}
