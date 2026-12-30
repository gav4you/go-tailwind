package nodejs

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/internal/around"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
)

//go:embed around.cjs
var aroundScript string

// Around asks for what plugins for PostCSS make of a stylesheet: those of a config, with
// Tailwind between them, or without one only more plugins, on a tree that Go has made.
type Around struct {
	Config string `json:"config"` // "" if there is none
	CSS    string `json:"css,omitempty"`
	From   string `json:"from,omitempty"`
	// Also are the files of more plugins that come last.
	Also []string `json:"also,omitempty"`
}

// Input is a file that nodes of a stylesheet come from.
type Input struct {
	File string `json:"file,omitempty"`
	CSS  string `json:"css"`
}

type (
	plugins = around.Plugins[*tailwind.Node]
	sheet   = around.Sheet[*tailwind.Node]
)

// Around returns the plugins of a PostCSS config, and those in the files also, which come last.
// config is its path, or "" to look for it in dir and the folders above, as PostCSS does. When
// the config changes, it is loaded again before the next stylesheet.
func (n Node) Around(config, dir string, also ...string) *plugins {
	p := &postCSS{node: n, config: config, dir: dir, also: also}
	return &plugins{All: func(css, from string, uses func(string), tailwind func(sheet) (sheet, error)) (sheet, error) {
		return p.run(Message{PostCSS: &Around{CSS: css, From: from}}, uses, tailwind)
	}}
}

// After returns the plugins in some files, which come after Tailwind.
func (n Node) After(files ...string) *plugins {
	p := &postCSS{node: n, also: files, isAlone: true}
	return &plugins{After: func(s sheet, from string, uses func(string)) (sheet, error) {
		m := sheetToJS(s)
		m.PostCSS = &Around{From: from}
		return p.run(m, uses, nil)
	}}
}

type postCSS struct {
	mu          sync.Mutex
	node        Node
	config, dir string
	also        []string
	isAlone     bool // there is no config
	link        *Link
	at          string
	files       map[string]time.Time // that the config is made of, and when they were saved
}

func (p *postCSS) run(m Message, uses func(string), tailwind func(sheet) (sheet, error)) (changed sheet, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.link == nil || p.isOld() {
		p.files = map[string]time.Time{}
		if !p.isAlone {
			if p.at, err = findPostCSS(p.config, p.dir); err != nil {
				return changed, err
			}
			p.files[p.at] = savedAt(p.at)
		}
		if p.link, err = p.node.link(false); err != nil {
			return changed, err
		}
	}
	defer func() {
		for file := range p.files {
			uses(file)
		}
		if err != nil {
			p.link = nil // so that the next build asks a new one
		}
	}()
	defer Catch(p.at, &err)
	m.PostCSS.Config, m.PostCSS.Also = p.at, p.also
	answer := p.link.send(m)
	for answer.Tailwind {
		built, err := tailwind(sheetToGo(answer))
		if err != nil {
			return changed, err
		}
		answer = p.link.send(sheetToJS(built))
	}
	for _, file := range answer.Files {
		if _, ok := p.files[file]; !ok && !isInstalled(file) {
			p.files[file] = savedAt(file)
		}
	}
	for _, file := range answer.Needs {
		uses(file)
	}
	if answer.Error != nil {
		if err = answer.Error.err(); !p.isAlone {
			err = fmt.Errorf("with the plugins of %s: %w", jsmodule.RelPath(p.at), err)
		}
		return changed, err
	}
	return sheetToGo(answer), nil
}

func sheetToJS(s sheet) (m Message) {
	inputs := map[string]int{}
	m.Tree = nodeToJS(s.Root, func(n *tailwind.Node, out *cssNode) {
		at, ok := s.Sources[n]
		if !ok {
			return
		}
		number, isKnown := inputs[at.File]
		if !isKnown {
			number = len(m.Inputs)
			inputs[at.File], m.Inputs = number, append(m.Inputs, Input{at.File, at.CSS})
		}
		out.Source = &[2]int{number, at.Offset}
	})
	return m
}

func sheetToGo(m Message) sheet {
	s := sheet{Sources: map[*tailwind.Node]around.Source{}}
	s.Root = nodeToGo(m.Tree, func(n *cssNode, out *tailwind.Node) {
		if at := n.Source; at != nil && at[0] < len(m.Inputs) {
			input := m.Inputs[at[0]]
			s.Sources[out] = around.Source{File: input.File, CSS: input.CSS, Offset: at[1]}
		}
	})
	return s
}

func (p *postCSS) isOld() bool {
	for file, saved := range p.files {
		if !savedAt(file).Equal(saved) {
			return true
		}
	}
	return false
}

// isInstalled reports whether a file is one of a package, which nobody edits.
func isInstalled(file string) bool {
	return strings.Contains(filepath.ToSlash(file), "/node_modules/")
}

func savedAt(file string) time.Time {
	info, err := os.Stat(file)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// postCSSFiles are the names that a PostCSS config can have, the first one first.
var postCSSFiles = []string{
	"package.json", ".postcssrc", ".postcssrc.json", ".postcssrc.yaml", ".postcssrc.yml",
	".postcssrc.ts", ".postcssrc.cts", ".postcssrc.mts", ".postcssrc.js", ".postcssrc.cjs", ".postcssrc.mjs",
	"postcss.config.ts", "postcss.config.cts", "postcss.config.mts", "postcss.config.js", "postcss.config.cjs", "postcss.config.mjs",
}

func findPostCSS(config, dir string) (path string, err error) {
	if config != "" {
		if path, err = filepath.Abs(config); err == nil {
			_, err = os.Stat(path)
		}
		return path, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return "", err
	}
	for at := dir; ; at = filepath.Dir(at) {
		for _, name := range postCSSFiles {
			path := filepath.Join(at, name)
			if info, err := os.Stat(path); err != nil || info.IsDir() || name == "package.json" && !configuresPostCSS(path) {
				continue
			}
			return path, nil
		}
		if at == filepath.Dir(at) {
			return "", fmt.Errorf("there is no PostCSS config for -postcss, such as postcss.config.js, in %s or a folder above", dir)
		}
	}
}

func configuresPostCSS(file string) bool {
	var pkg struct{ PostCSS json.RawMessage }
	text, err := os.ReadFile(file)
	return err == nil && json.Unmarshal(text, &pkg) == nil && len(pkg.PostCSS) > 0
}
