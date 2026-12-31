// Command mutate changes the code of a package in small ways and says which of
// the changes no test notices.
//
//	go run ./mutate [-n N] [-seed N] [-cover PROFILE] [-files REGEXP] DIR PACKAGE TESTS... > mutants.jsonl
//	go run ./mutate -again mutants.jsonl DIR PACKAGE TESTS... > again.jsonl
//
// DIR is a copy of the repository, PACKAGE the folder of the package in it, and
// each of TESTS one step: the packages whose tests run, and other arguments of go
// test, with spaces between them. A change that a step notices does not come to
// the next one. With a profile that go test -coverprofile wrote, only code is
// changed that a test runs. The files stay as they are, because go test gets the
// changed one with -overlay.
//
// With -again it tries those that no test noticed before, for example once there
// are new tests. Their lines can have moved since.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}

// A change puts New in the place of the bytes from start to end.
type change struct {
	File, Func string
	Line       int
	Column     int
	Kind       string
	Old, New   string
	Text       string // the line as it was

	start, end int
}

// result is what became of a change.
type result struct {
	change
	Noticed string // the step that noticed it, "compiler", "killed", or "" for none
	By      string `json:",omitempty"` // the first test that failed
	Seconds float64
}

func run() error {
	n := flag.Int("n", 100, "how many changes to try")
	seed := flag.Uint64("seed", 1, "chooses the changes")
	cover := flag.String("cover", "", "change only code that is run, going by this `profile`")
	files := flag.String("files", "", "change only files whose name matches this `regexp`")
	timeout := flag.Duration("timeout", 10*time.Minute, "stop a step after this time, which counts as noticed")
	skip := flag.Int("skip", 0, "leave out the first changes")
	list := flag.Bool("list", false, "only print the changes, without trying them")
	again := flag.String("again", "", "try the changes that no test noticed according to this `file`, which mutate wrote")
	flag.Parse()
	if flag.NArg() < 3 {
		return errors.New("name the folder, the package and the tests")
	}
	dir, err := filepath.Abs(flag.Arg(0))
	if err != nil {
		return err
	}
	wanted, err := regexp.Compile(*files)
	if err != nil {
		return err
	}
	ran, err := profile(*cover)
	if err != nil {
		return err
	}
	changes, err := find(dir, flag.Arg(1), wanted, ran)
	if err != nil {
		return err
	}
	if *again != "" {
		if changes, err = unnoticed(*again, changes); err != nil {
			return err
		}
	} else {
		random := rand.New(rand.NewPCG(*seed, 1))
		random.Shuffle(len(changes), func(i, j int) { changes[i], changes[j] = changes[j], changes[i] })
	}
	fmt.Fprintln(os.Stderr, len(changes), "places")
	scratch, err := os.MkdirTemp("", "mutate")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	for i, c := range changes[min(*skip, len(changes)):] {
		if i == *n {
			break
		}
		r := result{change: c}
		if !*list {
			if r, err = try(dir, scratch, c, flag.Args()[2:], *timeout); err != nil {
				return err
			}
		}
		if err := out.Encode(r); err != nil {
			return err
		}
	}
	return nil
}

// unnoticed returns those of the changes that no test noticed according to a file with
// results. Of equal lines in a function it takes the one that is nearest.
func unnoticed(file string, changes []change) (out []change, err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	for in := json.NewDecoder(f); ; {
		var old result
		if err := in.Decode(&old); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		if old.Noticed != "" {
			continue
		}
		var found *change
		away := func(c *change) int { return max(c.Line-old.Line, old.Line-c.Line) }
		for i := range changes {
			c := &changes[i]
			isSame := c.File == old.File && c.Func == old.Func && c.Text == old.Text && c.Column == old.Column && c.Kind == old.Kind && c.New == old.New
			if isSame && (found == nil || away(c) < away(found)) {
				found = c
			}
		}
		if found == nil {
			fmt.Fprintf(os.Stderr, "%s:%d: %q is no longer there\n", old.File, old.Line, old.Text)
			continue
		}
		out = append(out, *found)
	}
}

// block is a part of a file that a test runs.
type block struct{ from, to int } // line and column in one number

func at(line, column int) int { return line<<12 | min(column, 1<<12-1) }

var blockRe = regexp.MustCompile(`^(.+):(\d+)\.(\d+),(\d+)\.(\d+) \d+ (\d+)$`)

// profile reads what go test -coverprofile wrote.
func profile(name string) (map[string][]block, error) {
	if name == "" {
		return nil, nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string][]block{}
	for lines := bufio.NewScanner(f); lines.Scan(); {
		m := blockRe.FindStringSubmatch(lines.Text())
		if m == nil || m[6] == "0" {
			continue
		}
		var v [4]int
		for i := range v {
			v[i], _ = strconv.Atoi(m[i+2])
		}
		key := filepath.Base(filepath.Dir(m[1])) + "/" + filepath.Base(m[1])
		out[key] = append(out[key], block{at(v[0], v[1]), at(v[2], v[3])})
	}
	return out, nil
}

var others = map[token.Token]string{
	token.LSS: "<=", token.LEQ: "<", token.GTR: ">=", token.GEQ: ">", token.EQL: "!=", token.NEQ: "==",
	token.LAND: "||", token.LOR: "&&", token.ADD: "-", token.SUB: "+",
}

// find returns all changes that there are for a package.
func find(dir, pkg string, wanted *regexp.Regexp, ran map[string][]block) ([]change, error) {
	names, err := filepath.Glob(filepath.Join(dir, pkg, "*.go"))
	if err != nil {
		return nil, err
	}
	var out []change
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") || !wanted.MatchString(filepath.Base(name)) {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(src[:min(len(src), 2000)], []byte("DO NOT EDIT")) {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, src, 0)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(src), "\n")
		blocks := ran[filepath.Base(filepath.Dir(name))+"/"+filepath.Base(name)]
		rel, _ := filepath.Rel(dir, name)
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			add := func(kind string, from, to token.Pos, text string) {
				p := set.Position(from)
				if ran != nil && !slices.ContainsFunc(blocks, func(b block) bool { return b.from <= at(p.Line, p.Column) && at(p.Line, p.Column) < b.to }) {
					return
				}
				start, end := p.Offset, set.Position(to).Offset
				out = append(out, change{File: rel, Func: fn.Name.Name, Line: p.Line, Column: p.Column, Kind: kind, Old: string(src[start:end]), New: text,
					Text: strings.TrimSpace(lines[p.Line-1]), start: start, end: end})
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BinaryExpr:
					if op := others[n.Op]; op != "" {
						kind := "comparison"
						switch n.Op {
						case token.LAND, token.LOR:
							kind = "logic"
						case token.ADD, token.SUB:
							kind = "sum"
						}
						add(kind, n.OpPos, n.OpPos+token.Pos(len(n.Op.String())), op)
					}
				case *ast.IfStmt:
					cond := string(src[set.Position(n.Cond.Pos()).Offset:set.Position(n.Cond.End()).Offset])
					add("condition", n.Cond.Pos(), n.Cond.End(), "!("+cond+")")
				case *ast.BasicLit:
					if v, err := strconv.Atoi(n.Value); n.Kind == token.INT && err == nil {
						add("number", n.Pos(), n.End(), strconv.Itoa(v+1))
					}
				case *ast.ExprStmt:
					add("call left out", n.Pos(), n.End(), "")
				case *ast.AssignStmt:
					if n.Tok != token.DEFINE {
						add("assignment left out", n.Pos(), n.End(), "")
					}
				case *ast.BranchStmt:
					if n.Tok == token.CONTINUE && n.Label == nil {
						add("branch", n.Pos(), n.End(), "break")
					}
				}
				return true
			})
		}
	}
	return out, nil
}

var failedRe = regexp.MustCompile(`(?m)^\s*--- FAIL: (\S+)`)

// try runs the tests with a change, step by step.
func try(dir, scratch string, c change, steps []string, timeout time.Duration) (r result, err error) {
	r.change = c
	name := filepath.Join(dir, c.File)
	src, err := os.ReadFile(name)
	if err != nil {
		return r, err
	}
	changed, overlay := filepath.Join(scratch, "changed.go"), filepath.Join(scratch, "overlay.json")
	text := string(src[:c.start]) + c.New + string(src[c.end:])
	if err := os.WriteFile(changed, []byte(text), 0o644); err != nil {
		return r, err
	}
	list, _ := json.Marshal(map[string]map[string]string{"Replace": {name: changed}})
	if err := os.WriteFile(overlay, list, 0o644); err != nil {
		return r, err
	}
	begin := time.Now()
	defer func() { r.Seconds = time.Since(begin).Seconds() }()
	command := func(args ...string) (string, error) {
		// The tests stop by themselves after this time. go gets longer, since what is
		// stopped from outside leaves its files behind.
		ctx, cancel := context.WithTimeout(context.Background(), timeout+time.Minute)
		defer cancel()
		temporary, err := os.MkdirTemp(scratch, "go")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(temporary)
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir, cmd.WaitDelay = dir, 5*time.Second
		cmd.Env = append(os.Environ(), "GOTMPDIR="+temporary)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			out = append(out, "\n--- FAIL: (too slow)"...)
		}
		return string(out), err
	}
	if _, err := command("build", "-overlay", overlay, "./"+filepath.Dir(c.File)); err != nil {
		r.Noticed = "compiler"
		return r, nil
	}
	for _, step := range steps {
		// Without -count, go writes down each file that a test opens. A test that
		// opened one again and again filled the disk with that.
		args := append([]string{"test", "-overlay", overlay, "-failfast", "-vet=off", "-count=1", "-timeout", timeout.String()}, strings.Fields(step)...)
		if out, err := command(args...); err != nil {
			r.Noticed = step
			if m := failedRe.FindStringSubmatch(out); m != nil {
				r.By = m[1]
			} else if strings.Contains(out, "panic: test timed out") {
				r.By = "(too slow)"
			} else if strings.Contains(out, "signal: killed") {
				r.Noticed = "killed" // the change, or something else, took all the memory
			} else {
				r.By = strings.TrimSpace(out[max(0, len(out)-200):])
			}
			return r, nil
		}
	}
	return r, nil
}
