package nodejs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	_ "embed"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

//go:embed run.cjs
var runScript string

// LoadScript is load.cjs, which runs the files that go4wind compiles.
//
//go:embed load.cjs
var LoadScript string

// Node is the command that runs Node, such as []string{"node"}.
type Node []string

// Variable is the environment variable with the path of Node. The npm package sets it, so that
// go4wind uses the same one as the project.
const Variable = "GO4WIND_NODE"

// FromEnvironment returns the Node of [Variable], or nil.
func FromEnvironment() Node {
	if path := os.Getenv(Variable); path != "" {
		return Node{path}
	}
	return nil
}

// ReadConfig runs a config for Tailwind 3 and returns it for [tailwind.ResolveConfigFile]. It is
// for go4wind.Options.ReadConfig. What needs no JavaScript is read without Node, as
// [tailwind.ReadConfigFile] does.
func (n Node) ReadConfig(name string, readFile func(string) ([]byte, error)) (config *tailwind.Obj, err error) {
	if !isScript(name) {
		return tailwind.ReadConfigFile(name, readFile)
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	if !NeedsNode(abs) {
		config, readErr := tailwind.ReadConfigFile(name, readFile)
		if readErr == nil {
			ReadInGo(abs)
			return config, nil
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, readErr
		}
	}
	return n.runConfig(abs, readFile)
}

func (n Node) runConfig(abs string, readFile func(string) ([]byte, error)) (config *tailwind.Obj, err error) {
	defer Catch(abs, &err)
	link, err := n.link(false)
	if err != nil {
		return nil, err
	}
	value := link.load(abs, "", readFile)
	if !isObject(value) {
		return nil, fmt.Errorf("%s: the file exports no config (module.exports = {...} or export default {...})", jsmodule.RelPath(abs))
	}
	return link.Config(value), nil
}

// LoadModule runs a plugin or a config that a stylesheet for Tailwind 4 names. It is for
// [tailwind4.Options.LoadModule]. What needs no JavaScript is read without Node, as
// [tailwind4.LoadModule] does.
//
// The module can be kept while pages are edited, as Tailwind does. When the stylesheet is
// compiled again, the file is loaded again too: what else it depends on isn't known.
func (n Node) LoadModule(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
	module, err := n.loadModule(r)
	module.Repeatable = func() bool { return false }
	return module, err
}

func (n Node) loadModule(r tailwind4.ModuleRequest) (module tailwind4.Module, err error) {
	path, findErr := tailwind4.FindModule(r.ID, r.Base)
	canRun := findErr == nil && isScript(path)
	if canRun && NeedsNode(path) {
		return n.runModule(path, r)
	}
	module, readErr := tailwind4.LoadModule(r)
	if !canRun || readErr == nil {
		if canRun && !isInGo(r) {
			ReadInGo(path)
		}
		return module, readErr
	}
	return n.runModule(path, r)
}

// isInGo reports whether it is a plugin that go4wind has itself, in the project's version.
func isInGo(r tailwind4.ModuleRequest) bool {
	return r.Kind == tailwind4.PluginModule && slices.Contains(tailwind4.PluginNames(), r.ID) && !tailwind4.HasOtherVersion(r)
}

func (n Node) runModule(path string, r tailwind4.ModuleRequest) (module tailwind4.Module, err error) {
	kind := "plugin"
	if r.Kind == tailwind4.ConfigModule {
		kind = "config"
	}
	defer Catch(path, &err)
	link, err := n.linkFor(r)
	if err != nil {
		return module, err
	}
	return link.Module(link.load(path, kind, r.ReadFile), r.Kind, filepath.Dir(path)), nil
}

type sharedLink struct{}

// linkFor returns the link for the modules of a stylesheet. They share one Node, because they
// can give each other their functions, and because it takes time to start one.
func (n Node) linkFor(r tailwind4.ModuleRequest) (*Link, error) {
	if r.Shared == nil {
		return n.link(true)
	}
	if link, ok := r.Shared.Load(sharedLink{}); ok {
		return link.(*Link), nil
	}
	link, err := n.link(true)
	if err == nil {
		r.Shared.Store(sharedLink{}, link)
	}
	return link, err
}

// Module converts what a file for Tailwind 4 exports. base is its folder.
func (l *Link) Module(value any, kind tailwind4.ModuleKind, base string) (module tailwind4.Module) {
	module.Base = base
	if kind == tailwind4.ConfigModule {
		if part(value, "o") == nil {
			fail("the file exports no config (module.exports = {...} or export default {...})")
		}
		module.Config = l.Config(value)
		return module
	}
	number, isFunction := function(value)
	if isFunction && property(value, "__isOptionsFunction") == true {
		module.PluginWithOptions = func(options *tailwind.Obj) (d *tailwind.PluginDef, err error) {
			defer Catch(base, &err)
			var args []any
			if options != nil {
				args = append(args, l.toJS(options))
			}
			d, _ = l.plugin(l.call(number, args...).Value).(*tailwind.PluginDef)
			return d, nil
		}
		return module
	}
	if part(value, "o") == nil {
		fail("the file exports no plugin (module.exports = plugin(...) or export default plugin(...))")
	}
	module.Plugin, _ = l.plugin(value).(*tailwind.PluginDef)
	return module
}

func isScript(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".js", ".cjs", ".mjs", ".ts", ".cts", ".mts":
		return true
	}
	return false
}

// link starts a new Node. It stays as long as something of the link is used.
func (n Node) link(v4 bool) (*Link, error) {
	p, err := n.start()
	if err != nil {
		return nil, err
	}
	link := NewLink(v4, p.exchange)
	runtime.AddCleanup(link, func(p *process) { p.stop() }, p)
	return link, nil
}

// load runs a file and returns what it exports.
func (l *Link) load(path, kind string, readFile func(string) ([]byte, error)) any {
	loaded := l.send(Message{Load: path, Kind: kind})
	if loaded.Error != nil {
		panic(loaded.Error.err())
	}
	if readFile != nil { // who wants to know what the config depends on
		files := loaded.Files
		if loaded.MissesImports {
			files = l.withImports(append(files, path))
		}
		for _, file := range files {
			if !isInstalled(file) {
				_, _ = readFile(file)
			}
		}
	}
	return loaded.Value
}

// withImports adds the files that these import, and those that they import and so on. It leaves
// out packages.
func (l *Link) withImports(names []string) []string {
	seen, all := map[string]bool{}, []string{}
	files := jsmodule.New(jsmodule.FromDisk)
	for len(names) > 0 {
		name := names[0]
		if names = names[1:]; seen[name] || isInstalled(name) {
			continue
		}
		seen[name], all = true, append(all, name)
		src, err := files.Read(name)
		if err != nil || !isScript(name) {
			continue
		}
		parsed, err := jsread.Parse(name, string(src))
		if err != nil {
			continue
		}
		for _, s := range parsed.Body {
			from := ""
			switch s := s.(type) {
			case *jsread.Import:
				from = s.From
			case *jsread.ExportNames:
				from = s.From
			}
			if from == "" {
				continue
			}
			if file, _ := l.find(files, Find{Name: from, From: name, Import: true}); file != "" {
				names = append(names, file)
			}
		}
	}
	return all
}

// process is a Node that runs run.cjs.
type process struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Reader
	ended  error
}

func (n Node) start() (*process, error) {
	script := runScript
	for _, file := range []string{aroundScript, LoadScript, Script} {
		script = "(() => { const __filename = '';\n" + file + "\n})();\n" + script
	}
	cmd := exec.Command(n[0], append(n[1:len(n):len(n)], "-e", script)...)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("go4wind could not start Node, which this config needs: %w", err)
	}
	return &process{cmd: cmd, input: input, output: bufio.NewReader(output)}, nil
}

// exchange sends a message and returns the next one.
func (p *process) exchange(m Message) (next Message, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ended != nil {
		return next, p.ended
	}
	text, err := json.Marshal(m)
	if err != nil {
		return next, err
	}
	if _, err = p.input.Write(append(text, '\n')); err == nil {
		var line []byte
		if line, err = p.output.ReadBytes('\n'); err == nil {
			return next, json.Unmarshal(line, &next)
		}
	}
	p.ended = errors.New("Node ended while it ran a config or a plugin")
	_ = p.input.Close()
	if state := p.cmd.Wait(); state != nil {
		p.ended = fmt.Errorf("%w (%w)", p.ended, state)
	}
	return next, p.ended
}

func (p *process) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ended == nil {
		p.ended = errors.New("Node was stopped")
		_ = p.input.Close()
		_ = p.cmd.Wait()
	}
}
