// Command misses says which wrong classes go4wind check doesn't report.
//
//	go run ./misses [-only REGEXP] [-files N] [-part I/N] [-built] DIR > misses.jsonl
//
// DIR is a folder of projects that compare has fetched, for version 3 or 4. In a
// few files of each project one class is changed into a wrong one: it lacks a
// letter, or it gets a color that the theme doesn't have. Then the project is
// checked, and the files are put back. Each line of the output is one such
// mistake, with the text around it, and says if the check found it.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "misses:", err)
		os.Exit(1)
	}
}

type job struct{ Name, Dir, Input, Config string }

// A mistake is one that was put into a file.
type mistake struct {
	Name, File    string
	Line          int
	Before, After string
	Kind          string // letter or color
	Found         bool
	Beside        bool   // it is found once two of Tailwind's classes stand before it
	Checked       bool   // the check read the file
	Comment       bool   // the check takes the place for a comment
	Text          string // of the line, around the class

	pos int // of After in the changed file
}

func run() error {
	only := flag.String("only", "", "leave out the stylesheets whose name doesn't match this `regexp`")
	files := flag.Int("files", 8, "change this many files of a project at most")
	part := flag.String("part", "0/1", "look only at this part of the projects, such as `0/4`")
	afterBuild := flag.Bool("built", false, "check as after a build, with the stylesheet in the folder of the project")
	flag.Parse()
	if flag.NArg() != 1 {
		return errors.New("name the folder with the projects")
	}
	wanted, err := regexp.Compile(*only)
	if err != nil {
		return err
	}
	var i, n int
	if _, err := fmt.Sscanf(*part, "%d/%d", &i, &n); err != nil || n < 1 {
		return fmt.Errorf("bad part %q", *part)
	}
	root, err := filepath.Abs(flag.Arg(0))
	if err != nil {
		return err
	}
	text, err := os.ReadFile(filepath.Join(root, "jobs.json"))
	if err != nil {
		return err
	}
	var jobs []job
	if err := json.Unmarshal(text, &jobs); err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	for k, j := range jobs {
		if k%n != i || !wanted.MatchString(j.Name) {
			continue
		}
		found, err := look(root, j, *files, *afterBuild, rand.New(rand.NewPCG(1, uint64(k))))
		if err != nil {
			fmt.Fprintln(os.Stderr, "misses:", j.Name+":", err)
			continue
		}
		for _, m := range found {
			if err := out.Encode(m); err != nil {
				return err
			}
		}
	}
	return nil
}

func look(root string, j job, most int, afterBuild bool, random *rand.Rand) (mistakes []mistake, err error) {
	dir := filepath.Join(root, j.Dir)
	if err := os.Chdir(dir); err != nil {
		return nil, err
	}
	options := go4wind.Options{Dir: dir, Input: filepath.Join(dir, j.Input), NoLibraries: true}
	if j.Config != "" {
		options.ConfigPath = filepath.Join(dir, j.Config)
	}
	built, err := go4wind.Build(options)
	if err != nil {
		return nil, err
	}
	if afterBuild {
		name := filepath.Join(dir, "built-before-the-mistakes.css")
		if err := os.WriteFile(name, []byte(built.CSS), 0o644); err != nil {
			return nil, err
		}
		defer os.Remove(name)
	}
	before, err := go4wind.Check(options, go4wind.CheckOptions{})
	if err != nil {
		return nil, err
	}
	checked := map[string]bool{}
	for _, file := range before.Files {
		checked[absolute(file)] = true
	}
	valid := classesIn(built.CSS)

	texts := map[string][]byte{} // of the files that are changed
	defer func() {
		for file, text := range texts {
			if e := os.WriteFile(file, text, 0o644); e != nil {
				err = errors.Join(err, e)
			}
		}
	}()
	candidates := slices.Clone(built.Files)
	random.Shuffle(len(candidates), func(a, b int) { candidates[a], candidates[b] = candidates[b], candidates[a] })
	for _, file := range candidates {
		if len(texts) == most {
			break
		}
		text, err := os.ReadFile(file)
		if err != nil || !strings.HasPrefix(file, dir+string(filepath.Separator)) || filekind.Skip(file, text) || filekind.IsDocument(file) ||
			filekind.IsTest(filepath.ToSlash(strings.TrimPrefix(file, dir))) || len(text) > 1<<20 {
			continue
		}
		m, changed, ok := spoil(string(text), valid, random)
		if !ok {
			continue
		}
		texts[file] = text
		if err := os.WriteFile(file, []byte(changed), 0o644); err != nil {
			return nil, err
		}
		m.Name, m.File, m.Checked = j.Name, strings.TrimPrefix(file, dir+string(filepath.Separator)), checked[file]
		mistakes = append(mistakes, m)
	}
	if len(mistakes) == 0 {
		return nil, nil
	}
	after, err := go4wind.Check(options, go4wind.CheckOptions{})
	if err != nil {
		return nil, err
	}
	built, err = go4wind.Build(options)
	if err != nil {
		return nil, err
	}
	valid = classesIn(built.CSS)
	mistakes = slices.DeleteFunc(mistakes, func(m mistake) bool { return valid[m.After] }) // it is another class
	again := false
	for i := range mistakes {
		m := &mistakes[i]
		if m.Found = reports(after, dir, *m); m.Found || m.Comment {
			continue
		}
		file := filepath.Join(dir, m.File)
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(file, slices.Insert(text, m.pos, []byte("flex w-4 ")...), 0o644); err != nil {
			return nil, err
		}
		again = true
	}
	if !again {
		return mistakes, nil
	}
	if after, err = go4wind.Check(options, go4wind.CheckOptions{}); err != nil {
		return nil, err
	}
	for i := range mistakes {
		m := &mistakes[i]
		m.Beside = !m.Found && !m.Comment && reports(after, dir, *m)
	}
	return mistakes, nil
}

func reports(r go4wind.CheckResult, dir string, m mistake) bool {
	return slices.ContainsFunc(r.Problems, func(p go4wind.Problem) bool {
		return p.Line == m.Line && strings.Contains(p.Class, m.After) && absolute(p.File) == filepath.Join(dir, m.File)
	})
}

func absolute(file string) string {
	if a, err := filepath.Abs(file); err == nil {
		return a
	}
	return file
}

var (
	selectorRe = regexp.MustCompile(`\.((?:\\[0-9a-f]{1,6} ?|\\.|[\w-])+)`)
	escapeRe   = regexp.MustCompile(`\\(.)`)
	// placeRe is a class that can hardly be anything else.
	placeRe = regexp.MustCompile("[\\s\"'`](-?(?:[a-z][a-z0-9-]*:)*-?(?:bg|text|border|p[xytblr]?|m[xytblr]?|gap|w|h|max-w|min-h|rounded|items|justify|font|shadow|space-[xy]|grid-cols|leading|tracking|ring|divide|opacity|overflow|whitespace|cursor|from|to|via|fill|stroke)-[a-z0-9-]*[a-z0-9])[\\s\"'`]")
	colorRe = regexp.MustCompile(`-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d+$`)
)

// missing are the colors that public projects use most without having them.
var missing = []string{"primary", "primary-500", "muted", "muted-foreground", "brand", "accent"}

func classesIn(css string) map[string]bool {
	out := map[string]bool{}
	for _, m := range selectorRe.FindAllStringSubmatch(css, -1) {
		out[escapeRe.ReplaceAllString(m[1], "$1")] = true
	}
	return out
}

// spoil changes one class in a text.
func spoil(text string, valid map[string]bool, random *rand.Rand) (m mistake, changed string, ok bool) {
	var places [][]int
	for at := 0; at < len(text); {
		p := placeRe.FindStringSubmatchIndex(text[at:])
		if p == nil {
			break
		}
		if start, end := at+p[2], at+p[3]; valid[text[start:end]] {
			places = append(places, []int{start, end})
		}
		at += p[3] // the character after it can be the one before the next
	}
	if len(places) == 0 {
		return m, "", false
	}
	for range 20 {
		p := places[random.IntN(len(places))]
		m = mistake{Before: text[p[0]:p[1]], Kind: "letter"}
		if c := colorRe.FindStringIndex(m.Before); c != nil && random.IntN(2) == 0 {
			m.Kind, m.After = "color", m.Before[:c[0]]+"-"+missing[random.IntN(len(missing))]
		} else if m.After, ok = withoutLetter(m.Before, random); !ok {
			continue
		}
		if valid[m.After] || strings.Contains(text, m.After) && !strings.Contains(m.Before, m.After) {
			continue
		}
		start := strings.LastIndexByte(text[:p[0]], '\n') + 1
		end := len(text)
		if i := strings.IndexByte(text[p[1]:], '\n'); i >= 0 {
			end = p[1] + i
		}
		m.pos, m.Line = p[0], strings.Count(text[:p[0]], "\n")+1
		m.Text = strings.TrimSpace(text[max(start, p[0]-160):p[0]] + "[" + m.After + "]" + text[p[1]:min(end, p[1]+80)])
		changed = text[:p[0]] + m.After + text[p[1]:]
		m.Comment = !strings.Contains(classfind.WithoutComments(changed)[p[0]:], m.After)
		return m, changed, true
	}
	return m, "", false
}

// withoutLetter leaves out one letter of a class, not of its variants, if it has
// five or more.
func withoutLetter(class string, random *rand.Rand) (string, bool) {
	from := strings.LastIndexByte(class, ':') + 1
	var letters []int
	for i := from + 1; i < len(class); i++ {
		if 'a' <= class[i] && class[i] <= 'z' {
			letters = append(letters, i)
		}
	}
	if len(letters) < 4 {
		return "", false
	}
	i := letters[random.IntN(len(letters))]
	return class[:i] + class[i+1:], true
}
