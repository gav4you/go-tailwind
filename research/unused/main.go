// Command unused says which rules of a project's own CSS no page of it needs.
//
//	go run ./unused [-only REGEXP] [-part I/N] DIR > unused.jsonl
//
// DIR is a folder of projects that compare has fetched, for version 3 or 4. It
// looks at the rules that are in each build whatever the pages use, so not at
// those in an @utility or, for version 3, in @layer components and utilities.
// A rule counts as unused when its selector asks for a class whose name stands
// in no file of the project but the stylesheets, and is not put together there
// either, as in "alert-" + kind. Each line of the output is one stylesheet.
//
// The stylesheets are changed while it runs, to build without these rules, and
// put back.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "unused:", err)
		os.Exit(1)
	}
}

type job struct{ Name, Dir, Input, Config string }

type result struct {
	Name    string
	Version int
	Rules   int // own rules whose selector has a class
	Unused  []unused
	Size    [3]int // of the minified CSS: as it is, without the unused rules, without all own rules with a class
	Gzip    [3]int
	Error   string `json:",omitempty"`
}

type unused struct {
	File     string
	Line     int // of the first rule with this selector
	Selector string
	Missing  []string // the classes that no file has
}

func run() error {
	only := flag.String("only", "", "leave out the stylesheets whose name doesn't match this `regexp`")
	part := flag.String("part", "0/1", "look only at this part of the projects, such as `0/4`")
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
		r, err := look(root, j)
		if err != nil {
			r.Error = err.Error()
		}
		r.Name = j.Name
		if err := out.Encode(r); err != nil {
			return err
		}
	}
	return nil
}

func look(root string, j job) (r result, err error) {
	dir := filepath.Join(root, j.Dir)
	if err := os.Chdir(dir); err != nil {
		return r, err
	}
	options := go4wind.Options{Dir: dir, Input: filepath.Join(dir, j.Input), Minify: true}
	if j.Config != "" {
		options.ConfigPath = filepath.Join(dir, j.Config)
	}
	built, err := go4wind.Build(options)
	if err != nil {
		return r, err
	}
	r.Version = built.Version
	r.Size[0], r.Gzip[0] = len(built.CSS), zipped(built.CSS)

	names, err := namesIn(project(root, j.Dir), built.Files)
	if err != nil {
		return r, err
	}
	s := sheets{version: built.Version, names: names, texts: map[string]string{}}
	defer func() {
		for file, text := range s.texts {
			if e := os.WriteFile(file, []byte(text), 0o644); e != nil {
				err = errors.Join(err, e)
			}
		}
	}()
	for step, all := range []bool{false, true} {
		s.all, s.seen, s.rules, s.unused = all, map[string]bool{}, 0, nil
		if err := s.read(options.Input); err != nil {
			return r, err
		}
		if !all {
			r.Rules, r.Unused = s.rules, s.unused
			for i := range r.Unused {
				r.Unused[i].File = strings.TrimPrefix(r.Unused[i].File, dir+string(filepath.Separator))
			}
		}
		if built, err = go4wind.Build(options); err != nil {
			return r, err
		}
		r.Size[step+1], r.Gzip[step+1] = len(built.CSS), zipped(built.CSS)
	}
	return r, nil
}

// project is the folder of the whole project, of which the stylesheet's may be a part.
func project(root, dir string) string {
	parts := strings.Split(filepath.ToSlash(filepath.Clean(dir)), "/")
	return filepath.Join(root, filepath.Join(parts[:min(2, len(parts))]...))
}

func zipped(css string) int {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, 9)
	w.Write([]byte(css))
	w.Close()
	return b.Len()
}

// names are the words of a project's files that a class can be.
type names map[string]bool

func namesIn(dir string, more []string) (names, error) {
	n := names{}
	add := func(file string) {
		switch strings.ToLower(filepath.Ext(file)) {
		case ".css", ".scss", ".sass", ".less", ".map", ".pcss", ".postcss", ".styl":
			return
		}
		if i, err := os.Stat(file); err != nil || i.Size() > 8<<20 {
			return
		}
		text, err := os.ReadFile(file)
		if err != nil || bytes.IndexByte(text[:min(len(text), 8000)], 0) >= 0 {
			return
		}
		for i := 0; i < len(text); i++ {
			if !inName(text[i]) {
				continue
			}
			start := i
			for i < len(text) && inName(text[i]) {
				i++
			}
			if word := text[start:i]; len(word) < 100 && !n[string(word)] {
				n[string(word)] = true
			}
		}
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			add(path)
		}
		return nil
	})
	for _, file := range more {
		if !strings.HasPrefix(file, dir+string(filepath.Separator)) {
			add(file) // of a component library
		}
	}
	return n, err
}

func inName(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c >= 0x80
}

// has reports whether a class stands in a file, whole or in parts that are put
// together: "alert-" + kind.
func (n names) has(class string) bool {
	parts := strings.FieldsFunc(class, func(r rune) bool { return r < 0x80 && !inName(byte(r)) })
	for _, part := range parts {
		if !n.hasPart(part) {
			return false
		}
	}
	return true
}

func (n names) hasPart(name string) bool {
	if n[name] {
		return true
	}
	for i := 2; i < len(name); i++ {
		if c := name[i-1]; (c == '-' || c == '_') && n[name[:i]] {
			return true
		}
		if c := name[i]; (c == '-' || c == '_') && i < len(name)-1 && n[name[i:]] {
			return true
		}
	}
	return false
}

// sheets are a project's own stylesheets.
type sheets struct {
	version int
	names   names
	all     bool              // take out all rules with a class
	texts   map[string]string // as they were
	seen    map[string]bool
	rules   int
	unused  []unused
}

// read takes the unused rules out of a stylesheet and those that it imports.
func (s *sheets) read(file string) error {
	if s.seen[file] {
		return nil
	}
	s.seen[file] = true
	text, ok := s.texts[file]
	if !ok {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		text = string(b)
	}
	css, err := parse(text)
	if err != nil {
		return err
	}
	s.texts[file] = text
	if err := s.walk(file, text, css, nil); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(css.String()), 0o644)
}

func parse(text string) (css *tailwind.Node, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return tailwind.ParseCSS(text), nil
}

var imported = regexp.MustCompile(`^(?:url\()?\s*["']?([^"')\s]+)`)

func (s *sheets) walk(file, text string, parent *tailwind.Node, classes []string) error {
	for _, n := range slices.Clone(parent.Nodes) {
		switch n.Type {
		case tailwind.AtRuleNode:
			switch n.Name {
			case "import":
				if m := imported.FindStringSubmatch(n.Params); m != nil && !strings.Contains(m[1], ":") && !strings.HasPrefix(m[1], "/") {
					for _, name := range []string{m[1], m[1] + ".css"} {
						path := filepath.Join(filepath.Dir(file), filepath.FromSlash(name))
						if i, err := os.Stat(path); err == nil && i.Mode().IsRegular() && !strings.Contains(path, "node_modules") {
							if err := s.read(path); err != nil {
								return err
							}
							break
						}
					}
				}
				continue
			case "utility", "theme", "font-face", "keyframes", "-webkit-keyframes", "property", "custom-variant", "plugin", "config", "source", "page", "counter-style", "font-feature-values":
				continue
			case "layer":
				if s.version == 3 && (n.Params == "components" || n.Params == "utilities") {
					continue
				}
			}
			if err := s.walk(file, text, n, classes); err != nil {
				return err
			}
		case tailwind.RuleNode:
			asked := classesOf(n.Selector)
			own := append(slices.Clone(classes), asked...)
			styles := slices.ContainsFunc(n.Nodes, func(c *tailwind.Node) bool {
				return c.Type == tailwind.DeclNode || c.Type == tailwind.AtRuleNode && c.Name == "apply"
			})
			if len(own) > 0 && styles {
				s.rules++
			}
			missing := missing(n.Selector, s.names.has)
			if len(missing) > 0 {
				line := 0
				if i := strings.Index(text, n.Selector); i >= 0 {
					line = 1 + strings.Count(text[:i], "\n")
				}
				s.unused = append(s.unused, unused{file, line, n.Selector, missing})
			}
			if len(missing) > 0 || s.all && len(asked) > 0 {
				s.rules += nested(n)
				n.Remove()
				continue
			}
			if err := s.walk(file, text, n, own); err != nil {
				return err
			}
		}
	}
	return nil
}

// nested counts the rules in a rule.
func nested(rule *tailwind.Node) (n int) {
	for _, c := range rule.Nodes {
		c.WalkRules(func(*tailwind.Node) { n++ })
		if c.Type == tailwind.RuleNode {
			n++
		}
	}
	return n
}

// missing are the classes that a list of selectors asks for in vain. There are
// none if one of the selectors has all of its classes.
func missing(selectors string, has func(string) bool) []string {
	s := selector{text: selectors, has: has}
	return s.list()
}

func classesOf(selectors string) (all []string) {
	missing(selectors, func(class string) bool { all = append(all, class); return true })
	return all
}

type selector struct {
	text string
	pos  int
	has  func(string) bool
}

func (s *selector) list() (missing []string) {
	one := false // of the selectors can match
	for {
		m := s.complex()
		one = one || len(m) == 0
		missing = append(missing, m...)
		if s.pos >= len(s.text) || s.text[s.pos] != ',' {
			break
		}
		s.pos++
	}
	if one {
		return nil
	}
	return missing
}

func (s *selector) complex() (missing []string) {
	for s.pos < len(s.text) {
		switch s.text[s.pos] {
		case ',', ')':
			return missing
		case '\\':
			s.pos += 2
		case '"', '\'':
			s.quoted()
		case '[':
			for s.pos++; s.pos < len(s.text) && s.text[s.pos] != ']'; {
				if c := s.text[s.pos]; c == '"' || c == '\'' {
					s.quoted()
				} else {
					s.pos++
				}
			}
			s.pos++
		case '.':
			s.pos++
			if class := s.name(); class != "" && !s.has(class) {
				missing = append(missing, class)
			}
		case ':':
			for s.pos < len(s.text) && s.text[s.pos] == ':' {
				s.pos++
			}
			name := s.name()
			if s.pos >= len(s.text) || s.text[s.pos] != '(' {
				continue
			}
			s.pos++
			if name == "not" {
				has := s.has
				s.has = func(string) bool { return true }
				s.list()
				s.has = has
			} else {
				missing = append(missing, s.list()...)
			}
			s.pos++
		default:
			s.pos++
		}
	}
	return missing
}

func (s *selector) quoted() {
	quote := s.text[s.pos]
	for s.pos++; s.pos < len(s.text) && s.text[s.pos] != quote; s.pos++ {
		if s.text[s.pos] == '\\' {
			s.pos++
		}
	}
	s.pos++
}

// name reads a name, whose escapes are those of Tailwind: a character after "\".
func (s *selector) name() string {
	var b strings.Builder
	for s.pos < len(s.text) {
		c := s.text[s.pos]
		if c == '\\' && s.pos+1 < len(s.text) {
			s.pos++
			c = s.text[s.pos]
		} else if !inName(c) {
			break
		}
		b.WriteByte(c)
		s.pos++
	}
	return b.String()
}
