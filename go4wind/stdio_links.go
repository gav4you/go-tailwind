package go4wind

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// A program can have a config or a plugin as an object, with functions in it. They stay in
// that program, and go4wind calls them there while it answers a request.

// nodeLink is the link to the functions that a program has given with a call.
type nodeLink struct {
	sync.Mutex
	*nodejs.Link
	request int // the one that is answered now
}

// newLink returns the link that has this number in the program.
func (s *stdio) newLink(number, request int, v4 bool) *nodeLink {
	l := &nodeLink{request: request}
	l.Link = nodejs.NewLink(v4, func(m nodejs.Message) (nodejs.Message, error) {
		answer, err := s.askFor(stdioQuestion{l.request, fileQuestion{Kind: "call", Link: number, Message: &m}})
		if err == nil && answer.Message == nil {
			err = errors.New("go4wind: the program did not answer a call of one of its functions")
		}
		if err != nil {
			return nodejs.Message{}, err
		}
		return *answer.Message, nil
	})
	return l
}

// callLink is for a function in Go that the program calls while it waits for nothing else.
func (s *stdio) callLink(req stdioRequest) (any, error) {
	l, args, err := argumentsFor[*nodeLink, struct{ Message nodejs.Message }](s, req)
	if err != nil {
		return nil, err
	}
	l.Lock()
	defer l.Unlock()
	l.request = req.ID
	return l.Run(args.Message), nil
}

// loadGiven loads a plugin or a config with the function of a program for that. The file is
// read in Go if it can be. Otherwise the program says what it exports.
func (s *stdio) loadGiven(r tailwind4.ModuleRequest, ask func(fileQuestion) (stdioRequest, error), link func() *nodeLink) (module tailwind4.Module, err error) {
	kind := "plugin"
	if r.Kind == tailwind4.ConfigModule {
		kind = "config"
	}
	found, err := ask(fileQuestion{Kind: kind, Name: r.ID, Base: r.Base})
	if err != nil {
		return module, err
	}
	if path := filepath.FromSlash(found.Found); filepath.IsAbs(path) && isFile(path) {
		file := r
		file.ID, file.Base = path, filepath.Dir(path)
		if s.o.LoadModule != nil && nodejs.NeedsNode(path) {
			return s.o.LoadModule(file)
		}
		if module, err := tailwind4.LoadModule(file); err == nil {
			if s.o.LoadModule != nil {
				nodejs.ReadInGo(path)
			}
			return module, nil
		}
	}
	given, err := ask(fileQuestion{Kind: "module", Name: r.ID, Base: r.Base})
	if err != nil {
		return module, err
	}
	defer nodejs.Catch(r.ID, &err)
	return link().Module(given.Module, r.Kind, found.Base), nil
}

func isFile(path string) bool {
	info, err := jsmodule.Stat(path)
	return err == nil && !info.IsDir() || err != nil && !os.IsNotExist(err)
}

// callLoad finds and compiles files for a program that loads a config itself.
func (s *stdio) callLoad(req stdioRequest) (any, error) {
	var args struct {
		Version int
		Message nodejs.Message
	}
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	return nodejs.Asked(args.Version == 4, args.Message), nil
}

// callHelpers makes the link for all that a program gives to Tailwind's helpers.
func (s *stdio) callHelpers(req stdioRequest) (any, error) {
	var args struct{ Link int }
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	return s.keep(s.newLink(args.Link, req.ID, false)), nil
}

// callHelper calls one of the helpers in Tailwind 3 that plugins load, such as
// tailwindcss/lib/util/toColorValue.
func (s *stdio) callHelper(req stdioRequest) (result any, err error) {
	l, args, err := argumentsFor[*nodeLink, struct {
		Module, Name string
		Args         any
	}](s, req)
	if err != nil {
		return nil, err
	}
	l.Lock()
	defer l.Unlock()
	defer nodejs.Catch("", &err)
	l.request = req.ID
	exports, _ := tailwind.JSModule(args.Module)
	module, _ := exports.(*tailwind.Obj)
	f, _ := module.Get(args.Name)
	call, ok := f.(tailwind.JSFunc)
	if !ok {
		return nil, fmt.Errorf("go4wind has no function %s of %s", args.Name, args.Module)
	}
	return l.ToJS(call(l.Arguments(args.Args)...)), nil
}

// givenConfig is a config for Tailwind 3 that a program has as an object.
type givenConfig struct {
	Link   int             `json:"link"`
	Config json.RawMessage `json:"config"`
}

// give returns the project for a request with such a config. It is a new one when something in
// the config has changed.
func (s *stdio) give(req stdioRequest, key projectKey, p *stdioProject) (_ *stdioProject, err error) {
	defer nodejs.Catch("", &err)
	if p != nil && bytes.Equal(p.given, req.Given.Config) {
		p.link.request = req.ID
		return p, nil
	}
	var config any
	if err := json.Unmarshal(req.Given.Config, &config); err != nil {
		return nil, err
	}
	link := s.newLink(req.Given.Link, req.ID, false)
	o := s.optionsFor(req)
	o.ConfigPath, o.Config = "", link.Config(config)
	p = projectWith(o, key.at)
	p.given, p.link = req.Given.Config, link
	return p, nil
}

// callResolveConfig returns a config for Tailwind 3 with all of its defaults, as
// tailwindcss/resolveConfig does.
func (s *stdio) callResolveConfig(req stdioRequest) (result any, err error) {
	defer nodejs.Catch("", &err)
	l, cfg, err := s.configFrom(req)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": s.keep(l), "config": l.ToJS(cfg.JS())}, nil
}

func (s *stdio) configFrom(req stdioRequest) (*nodeLink, *tailwind.Config, error) {
	var args struct {
		Link   int `json:"link"`
		Config any `json:"config"`
	}
	if err := req.arguments(&args); err != nil {
		return nil, nil, err
	}
	l := s.newLink(args.Link, req.ID, false)
	cfg, err := tailwind.ResolveConfig(l.Config(args.Config))
	return l, cfg, err
}

// nodeContext is what Tailwind 3 knows with a config, for programs such as linters.
type nodeContext struct {
	*nodeLink
	context *tailwind.Context
}

// callContext is the function createContext of Tailwind 3.
func (s *stdio) callContext(req stdioRequest) (result any, err error) {
	defer nodejs.Catch("", &err)
	l, cfg, err := s.configFrom(req)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": s.keep(&nodeContext{l, tailwind.NewContext(cfg)}), "link": s.keep(l)}, nil
}

func contextCall(f func(c *tailwind.Context, classes []string) (any, error)) func(*stdio, stdioRequest) (any, error) {
	return func(s *stdio, req stdioRequest) (any, error) {
		c, args, err := argumentsFor[*nodeContext, classesArgument](s, req)
		if err != nil {
			return nil, err
		}
		c.Lock()
		defer c.Unlock()
		c.request = req.ID
		return f(c.context, args.Classes)
	}
}

func callContextOrder(c *tailwind.Context, classes []string) (any, error) {
	return c.ClassOrder(classes)
}

func callContextRules(c *tailwind.Context, classes []string) (any, error) {
	rules, err := c.ClassRules(classes)
	return append([]string{}, rules...), err
}

func callContextList(c *tailwind.Context, _ []string) (any, error) {
	return slices.Sorted(slices.Values(c.ClassList())), nil
}
