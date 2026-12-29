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
	"strings"
	"sync"

	_ "embed"

	"github.com/gav4you/go4wind/internal/jsmodule"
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
	config, readErr := tailwind.ReadConfigFile(name, readFile)
	if readErr == nil || !isScript(name) {
		return config, readErr
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, readErr
	}
	return n.runConfig(abs, readFile)
}

func (n Node) runConfig(abs string, readFile func(string) ([]byte, error)) (config *tailwind.Obj, err error) {
	defer Catch(abs, &err)
	link, value, err := n.load(abs, "", readFile)
	if err != nil {
		return nil, err
	}
	if !isObject(value) {
		return nil, fmt.Errorf("%s: the file exports no config (module.exports = {...} or export default {...})", jsmodule.RelPath(abs))
	}
	return link.Config(value), nil
}

// LoadModule runs a plugin or a config that a stylesheet for Tailwind 4 names. It is for
// [tailwind4.Options.LoadModule]. What needs no JavaScript is read without Node, as
// [tailwind4.LoadModule] does.
func (n Node) LoadModule(r tailwind4.ModuleRequest) (module tailwind4.Module, err error) {
	module, readErr := tailwind4.LoadModule(r)
	if readErr == nil {
		return module, nil
	}
	path, err := tailwind4.FindModule(r.ID, r.Base)
	if err != nil || !isScript(path) {
		return module, readErr
	}
	return n.runModule(path, r)
}

func (n Node) runModule(path string, r tailwind4.ModuleRequest) (module tailwind4.Module, err error) {
	kind := "plugin"
	if r.Kind == tailwind4.ConfigModule {
		kind = "config"
	}
	defer Catch(path, &err)
	link, value, err := n.load(path, kind, r.ReadFile)
	if err != nil {
		return module, err
	}
	return link.Module(value, r.Kind, filepath.Dir(path)), nil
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

// load runs a file in a new Node, which stays as long as the functions of the file are used.
func (n Node) load(path, kind string, readFile func(string) ([]byte, error)) (link *Link, value any, err error) {
	defer Catch(path, &err)
	p, err := n.start()
	if err != nil {
		return nil, nil, err
	}
	link = NewLink(kind != "", p.exchange)
	runtime.AddCleanup(link, func(p *process) { p.stop() }, p)
	loaded := link.send(Message{Load: path, Kind: kind})
	if loaded.Error != nil {
		return nil, nil, loaded.Error.err()
	}
	if readFile != nil { // who wants to know what the config depends on
		for _, file := range loaded.Files {
			if !strings.Contains(filepath.ToSlash(file), "/node_modules/") {
				_, _ = readFile(file)
			}
		}
	}
	return link, loaded.Value, nil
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
	for _, file := range []string{LoadScript, Script} {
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
