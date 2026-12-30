package go4wind

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestUpgradeTheirs measures how real projects look after Tailwind's own upgrade tool, in the same
// way as after this one. reference/tailwind4/upgrade-real.mjs says how to run it.
func TestUpgradeTheirs(t *testing.T) {
	bench := os.Getenv("GO4WIND_UPGRADE_BENCH")
	if bench == "" {
		t.Skip("GO4WIND_UPGRADE_BENCH names no folder with projects")
	}
	// `go list` in a project asks for its modules, and those are of people nobody here knows
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	var jobs []struct{ Name, Dir, Input, Config string }
	b, err := os.ReadFile(filepath.Join(bench, "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &jobs); err != nil {
		t.Fatal(err)
	}
	type row struct {
		Name   string
		Status int
		Files  map[string]*string // the new texts, nil for a file that is gone
	}
	theirs := map[string]row{}
	f, err := os.Open(filepath.Join(bench, "out/upgrade-tailwind.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	lines := bufio.NewReader(f)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			break
		}
		var r row
		if err := json.Unmarshal(line, &r); err != nil {
			t.Fatal(err)
		}
		theirs[r.Name] = r
	}
	out, err := os.Create(filepath.Join(bench, "out/upgrade-tailwind.looks.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	for _, j := range jobs {
		r, ok := theirs[j.Name]
		if !ok || r.Status != 0 {
			continue
		}
		dir := filepath.Join(bench, j.Dir)
		o := Options{Dir: dir, Input: filepath.Join(dir, j.Input)}
		if j.Config != "" {
			o.ConfigPath = filepath.Join(dir, j.Config)
		}
		result := struct {
			Name, Error string
			Looks       []LookChange
			Compared    int
		}{Name: j.Name}
		err := guard(func() error {
			u := &upgrader{o: o, losing: losers{map[string]bool{}, map[string]bool{}, map[string]bool{}}, sheets: map[string]*upgradeSheet{}, configs: map[string]*upgradeConfig{}, texts: map[string]*UpgradedFile{}}
			roots, err := u.change()
			if err != nil {
				return err
			}
			u.take(roots, r.Files)
			for _, root := range roots {
				u.prove(root)
			}
			result.Looks, result.Compared = u.looks, u.compared
			return nil
		})
		if err != nil {
			result.Error = err.Error()
		}
		if err := json.NewEncoder(out).Encode(result); err != nil {
			t.Fatal(err)
		}
	}
}

// take puts the texts that another tool wrote in the place of those of this one.
func (u *upgrader) take(roots []*upgradeSheet, files map[string]*string) {
	u.uo.NewLook = true // or else the old values would get into its stylesheet
	for file, f := range u.texts {
		name, _ := filepath.Rel(u.dir, file)
		f.New, f.Removed = f.Old, false
		if text := files[filepath.ToSlash(name)]; text != nil {
			f.New = *text
		}
	}
	for name, text := range files {
		if file := filepath.Join(u.dir, name); text != nil && u.texts[file] == nil {
			u.texts[file] = &UpgradedFile{File: file, New: *text}
		}
	}
	for _, root := range roots {
		for _, f := range root.config.elements {
			// It changes names only, so there are as many words before and after
			old, now := u.texts[f.file].Old, u.texts[f.file].New
			before, after := wordsAt(old), wordsAt(now)
			for _, element := range f.elements {
				for i := range element.Pairs {
					pair := &element.Pairs[i]
					pair.New = pair.Old
					if len(before) != len(after) {
						continue
					}
					for k, at := range before {
						if at[0] > pair.Pos || pair.Pos >= at[1] {
							continue
						}
						word := now[after[k][0]:after[k][1]]
						lead, tail := old[at[0]:pair.Pos], old[pair.Pos+len(pair.Old):max(at[1], pair.Pos+len(pair.Old))]
						if len(word) >= len(lead)+len(tail) && strings.HasPrefix(word, lead) && strings.HasSuffix(word, tail) {
							pair.New = word[len(lead) : len(word)-len(tail)]
						}
						break
					}
				}
			}
		}
	}
}

var betweenWords = regexp.MustCompile("[^\\s\"'`<>]+")

func wordsAt(text string) [][]int { return betweenWords.FindAllStringIndex(text, -1) }
