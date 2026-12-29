package go4wind

import (
	"errors"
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
func (s *stdio) loadGiven(r tailwind4.ModuleRequest, request int, link func() *nodeLink) (module tailwind4.Module, err error) {
	kind := "plugin"
	if r.Kind == tailwind4.ConfigModule {
		kind = "config"
	}
	found, err := s.askFor(stdioQuestion{request, fileQuestion{Kind: kind, Name: r.ID, Base: r.Base}})
	if err != nil {
		return module, err
	}
	if path := filepath.FromSlash(found.Found); filepath.IsAbs(path) && isFile(path) {
		file := r
		file.ID, file.Base = path, filepath.Dir(path)
		if module, err := tailwind4.LoadModule(file); err == nil {
			return module, nil
		}
	}
	given, err := s.askFor(stdioQuestion{request, fileQuestion{Kind: "module", Name: r.ID, Base: r.Base}})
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

// callResolveConfig returns a config for Tailwind 3 with all of its defaults, as
// tailwindcss/resolveConfig does.
func (s *stdio) callResolveConfig(req stdioRequest) (result any, err error) {
	defer nodejs.Catch("", &err)
	l, cfg, err := s.givenConfig(req)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": s.keep(l), "config": l.ToJS(cfg.JS())}, nil
}

func (s *stdio) givenConfig(req stdioRequest) (*nodeLink, *tailwind.Config, error) {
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
	l, cfg, err := s.givenConfig(req)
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
