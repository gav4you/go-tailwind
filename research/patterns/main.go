// Command patterns says which of the patterns that a project names for its pages
// match no file: "content" in the config of version 3, and @source in the
// stylesheet of version 4.
//
//	go run ./patterns [-only REGEXP] DIR > patterns.jsonl
//
// DIR is a folder of projects that compare has fetched, for version 3 or 4. Each
// line is one pattern, with the number of files that it matches from the folder
// where the project is built. When there is none, elsewhere names the nearest
// folder of the project from which the pattern does match a file.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "patterns:", err)
		os.Exit(1)
	}
}

type job struct{ Name, Module, Dir, Input, Config string }

// A result is one pattern of a project.
type result struct {
	Name, Pattern string
	Version       int
	Files         int
	Elsewhere     string `json:",omitempty"` // a folder of the project, from its top
	Error         string `json:",omitempty"` // the project's patterns can't be read
}

func run() error {
	only := flag.String("only", "", "look only at the jobs whose name matches this regular `expression`")
	flag.Parse()
	if flag.NArg() != 1 {
		return errors.New("name the folder with the projects")
	}
	root, err := filepath.Abs(flag.Arg(0))
	if err != nil {
		return err
	}
	wanted, err := regexp.Compile(*only)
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
	for _, j := range jobs {
		if !wanted.MatchString(j.Name) {
			continue
		}
		results, err := look(root, j)
		if err != nil {
			results = []result{{Name: j.Name, Error: err.Error()}}
		}
		for _, r := range results {
			if err := out.Encode(r); err != nil {
				return err
			}
		}
	}
	return nil
}

func look(root string, j job) ([]result, error) {
	dir := filepath.Join(root, j.Dir)
	input := filepath.Join(dir, j.Input)
	css, err := os.ReadFile(input)
	if err != nil {
		return nil, err
	}
	top := filepath.Join(root, "p", strings.ReplaceAll(j.Module, "/", "_"))
	if version4Re.Match(css) {
		return version4(input, string(css), top, j)
	}
	return version3(dir, top, j)
}

var version4Re = regexp.MustCompile(`@import\s+(?:url\()?["']tailwindcss(?:["')]|/(?:index|theme|preflight))|@theme|@source|@plugin|@utility`)

// version4 takes an empty plugin or stylesheet for one that isn't there: it is
// about the patterns, and most of the projects have no node_modules folder.
func version4(input, css, top string, j job) (results []result, err error) {
	c, err := tailwind4.Compile(css, tailwind4.Options{
		Base: filepath.Dir(input),
		From: input,
		LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
			sheet, err := tailwind4.LoadFile(id, base)
			if err != nil {
				return tailwind4.Stylesheet{Base: base}, nil
			}
			if sheet.Content == "" && sheet.Path != "" {
				text, err := os.ReadFile(sheet.Path)
				sheet.Content = string(text)
				return sheet, err
			}
			return sheet, nil
		},
		LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			m, err := tailwind4.LoadModule(r)
			if err == nil {
				return m, nil
			}
			if r.Kind == tailwind4.ConfigModule {
				return tailwind4.Module{Base: r.Base, Config: &tailwind.Obj{}}, nil
			}
			return tailwind4.Module{Base: r.Base, Plugin: &tailwind.PluginDef{}}, nil
		},
	})
	if err != nil {
		return nil, err
	}
	sources := c.Sources()
	if r := c.Root(); r != nil && !r.None {
		sources = append(sources, tailwind4.Source{Base: r.Base, Pattern: r.Pattern})
	}
	for _, s := range sources {
		if s.Negated {
			continue
		}
		find := func(dir string) ([]string, error) {
			return scanner.Files([]tailwind4.Source{{Base: dir, Pattern: s.Pattern}})
		}
		files, err := find(s.Base)
		if err != nil {
			return nil, err
		}
		r := result{Name: j.Name, Pattern: s.Pattern, Version: 4, Files: len(files)}
		if len(files) == 0 && !filepath.IsAbs(s.Pattern) {
			r.Elsewhere = elsewhere(top, find, s.Base)
		}
		results = append(results, r)
	}
	return results, nil
}

func version3(dir, top string, j job) (results []result, err error) {
	config := j.Config
	if config == "" {
		for _, name := range tailwind.ConfigFiles {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				config = name
				break
			}
		}
	}
	if config == "" {
		return nil, nil
	}
	config = filepath.Join(dir, config)
	user, err := tailwind.ReadConfigFile(config, os.ReadFile)
	if err != nil {
		return nil, err
	}
	cfg, err := tailwind.ResolveConfigFile(config, user)
	if err != nil {
		return nil, err
	}
	for _, p := range cfg.Content {
		if strings.HasPrefix(p, "!") {
			continue
		}
		find := func(dir string) ([]string, error) { return tailwind.GlobFiles(dir, []string{p}) }
		files, err := find(dir)
		if err != nil {
			return nil, err
		}
		r := result{Name: j.Name, Pattern: p, Version: 3, Files: len(files)}
		if len(files) == 0 && !filepath.IsAbs(p) {
			r.Elsewhere = elsewhere(top, find, filepath.Dir(config), filepath.Dir(filepath.Join(dir, j.Input)), dir)
		}
		results = append(results, r)
	}
	return results, nil
}

// elsewhere returns the nearest of the folders, and those above them, from which
// find finds a file.
func elsewhere(top string, find func(dir string) ([]string, error), folders ...string) string {
	for _, folder := range folders {
		for d := folder; strings.HasPrefix(d+string(filepath.Separator), top+string(filepath.Separator)); d = filepath.Dir(d) {
			if files, err := find(d); err == nil && len(files) > 0 {
				rel, _ := filepath.Rel(top, d)
				return filepath.ToSlash(rel)
			}
		}
	}
	return ""
}
