package go4wind

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file is the part of Stdio for programs that run in Node. The npm package go4wind
// has a function in JavaScript for each of the calls here, which only hands over what it
// is given. So everything that they do is in Go.

// nodeCalls are the calls by name.
var nodeCalls = map[string]func(s *stdio, req stdioRequest) (any, error){
	"build":    (*stdio).callBuild,
	"optimize": (*stdio).callOptimize,

	"flattenColors": (*stdio).callFlattenColors,
	"resolveConfig": (*stdio).callResolveConfig,

	// These make something that stays until release, and return its number
	"compile": (*stdio).callCompile,
	"scanner": (*stdio).callScanner,
	"release": (*stdio).callRelease,

	"css":              compilerCall(callCSS),
	"nodes":            compilerCall(callNodes),
	"sourceMap":        compilerCall(callSourceMap),
	"writeSourceMap":   (*stdio).callWriteSourceMap,
	"rebaseURLs":       (*stdio).callRebaseURLs,
	"classOrder":       compilerCall(callClassOrder),
	"classCSS":         compilerCall(callClassCSS),
	"classTree":        compilerCall(callClassTree),
	"classList":        compilerCall(callClassList),
	"canonicalize":     compilerCall(callCanonicalize),
	"themeValue":       compilerCall(callThemeValue),
	"theme":            compilerCall(callTheme),
	"variants":         compilerCall(callVariants),
	"variantSelectors": compilerCall(callVariantSelectors),
	"variantOrder":     compilerCall(callVariantOrder),
	"parseClass":       compilerCall(callParseClass),
	"parseVariant":     compilerCall(callParseVariant),
	"printClass":       compilerCall(callPrintClass),
	"printVariant":     compilerCall(callPrintVariant),
	"compileCandidate": compilerCall(callCompileCandidate),

	"scan":      scannerCall(callScan),
	"scanTexts": scannerCall(callScanTexts),
	"scanned":   scannerCall(callScanned),
	"positions": (*stdio).callPositions,
}

func (s *stdio) call(req stdioRequest, a *stdioAnswer) (err error) {
	call := nodeCalls[req.Call]
	if call == nil {
		return fmt.Errorf("go4wind: this program is older than the package that calls it, and has no function %q. Update the program", req.Call)
	}
	a.Result, err = call(s, req)
	a.fail(err)
	return err
}

// arguments reads the arguments of a call. A name that is not one of them is a slip of
// the program, which nobody would notice otherwise.
func (req stdioRequest) arguments(to any) error {
	d := json.NewDecoder(bytes.NewReader(req.Args))
	d.DisallowUnknownFields()
	if err := d.Decode(to); err != nil {
		return fmt.Errorf("go4wind: %s: %w", req.Call, err)
	}
	return nil
}

// nodeObjects are what calls have made and later ones use.
type nodeObjects struct {
	mu       sync.Mutex
	builders []*nodeBuilder // the one that was used last at the end
	made     map[int]any    // *nodeCompiler and *nodeScanner, by their numbers
	last     int
}

// nodeBuilder is a Builder for the options of a call. It is used by one call at a time.
type nodeBuilder struct {
	sync.Mutex
	*Builder
	key string
}

// buildArguments has the options of the function build.
type buildArguments struct {
	Input     string   `json:"input"`
	CSS       string   `json:"css"`
	Dir       string   `json:"dir"`
	Version   int      `json:"version"`
	Config    string   `json:"config"`
	Content   []string `json:"content"`
	Classes   []string `json:"classes"`
	Minify    bool     `json:"minify"`
	Optimize  bool     `json:"optimize"`
	Browsers  []string `json:"browsers"`
	SourceMap bool     `json:"sourceMap"`
}

type builtSheet struct {
	CSS      string   `json:"css"`
	Map      string   `json:"map,omitempty"`
	Files    []string `json:"files"`
	Inputs   []string `json:"inputs"`
	Version  int      `json:"version"`
	Warnings []string `json:"warnings"`
}

// callBuild builds a stylesheet as the command does. The builder stays for the next call
// with the same options, which then only does again what changed.
func (s *stdio) callBuild(req stdioRequest) (any, error) {
	var args buildArguments
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	b := s.nodeBuilder(req.Cwd+"\x00"+string(req.Args), func() *Builder {
		o := s.o
		o.Input, o.InputCSS, o.Dir, o.Version, o.ConfigPath = args.Input, args.CSS, args.Dir, args.Version, args.Config
		o.Content, o.Candidates, o.Browsers = args.Content, args.Classes, args.Browsers
		o.Minify, o.Optimize, o.SourceMap = args.Minify, args.Optimize, args.SourceMap
		return NewBuilder(o)
	})
	b.Lock()
	defer b.Unlock()
	res, err := b.Build()
	if err != nil {
		return nil, err
	}
	return builtSheet{
		CSS: res.CSS, Map: res.SourceMap, Version: res.Version, Warnings: append([]string{}, res.Warnings...),
		Files: absolute(res.Files), Inputs: absolute(res.Inputs),
	}, nil
}

// nodeBuilder returns the builder with a key, or a new one.
func (s *stdio) nodeBuilder(key string, make func() *Builder) *nodeBuilder {
	s.objects.mu.Lock()
	defer s.objects.mu.Unlock()
	builders := s.objects.builders
	var b *nodeBuilder
	if i := slices.IndexFunc(builders, func(b *nodeBuilder) bool { return b.key == key }); i >= 0 {
		b = builders[i]
		builders = slices.Delete(builders, i, i+1)
	} else {
		b = &nodeBuilder{Builder: make(), key: key}
		if len(builders) == maxSheets {
			builders = slices.Delete(builders, 0, 1)
		}
	}
	s.objects.builders = append(builders, b)
	return b
}

// absolute returns paths that a program can use from any folder.
func absolute(paths []string) []string {
	all := make([]string, len(paths))
	for i, path := range paths {
		all[i] = path
		if abs, err := filepath.Abs(path); err == nil {
			all[i] = abs
		}
	}
	return all
}

// callFlattenColors is the helper of the same name, for plugins that another tool runs. The
// colors are JSON in a text, because their order counts.
func (s *stdio) callFlattenColors(req stdioRequest) (any, error) {
	var args struct {
		Colors string `json:"colors"`
	}
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	colors, err := tailwind.ParseJSON([]byte(args.Colors))
	if err != nil {
		return nil, err
	}
	flatten, _ := tailwind4.JSModule("tailwindcss/lib/util/flattenColorPalette")
	return flatten.(tailwind.JSFunc)(colors), nil
}

// callResolveConfig returns a config for Tailwind 3 with all of its defaults, as
// tailwindcss/resolveConfig does. The config is JSON in a text here too.
func (s *stdio) callResolveConfig(req stdioRequest) (any, error) {
	var args struct {
		Config string `json:"config"`
	}
	if err := req.arguments(&args); err != nil {
		return nil, err
	}
	config, err := tailwind.ParseJSON([]byte(args.Config))
	if err != nil {
		return nil, err
	}
	user, ok := config.(*tailwind.Obj)
	if !ok {
		return nil, errors.New("go4wind: a config is an object")
	}
	resolved, err := tailwind.ResolveConfig(user)
	if err != nil {
		return nil, err
	}
	return resolved.Object(), nil
}
