// Command inside builds stylesheets inside of a running program, from texts in
// memory, as an app would that keeps its pages in a database.
//
//	go run ./inside [-only REGEXP] [-each] DIR
//	go run ./inside -values N
//
// DIR is a folder of version 4 projects that compare has built. For each of
// them, the files are read first. What is timed is only the work on them:
// finding the class names, compiling the stylesheet and building it. The output
// is compared with what Tailwind's own command wrote.
//
// -values builds one page with N different sizes in place of the projects, which
// is what somebody would send who wants to use up the memory.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "inside:", err)
		os.Exit(1)
	}
}

func run() error {
	only := flag.String("only", "", "leave out the stylesheets whose name doesn't match this `regexp`")
	each := flag.Bool("each", false, "print a line for each stylesheet: time, memory, size of the files, name")
	values := flag.Int("values", 0, "build one page with this `number` of different sizes")
	flag.Parse()
	if *values > 0 {
		return many(*values)
	}
	if flag.NArg() != 1 {
		return errors.New("name the folder with the projects")
	}
	wanted, err := regexp.Compile(*only)
	if err != nil {
		return err
	}
	return projects(flag.Arg(0), wanted, *each)
}

// site is all that a stylesheet is made from.
type site struct {
	name   string
	css    string
	base   string
	sheets map[string]tailwind4.Stylesheet // what the stylesheet imports
	module map[string]tailwind4.Module     // its configs and plugins
	pages  []page
	want   string
}

type page struct {
	text      []byte
	extension string
}

// build makes the stylesheet. It reads no file.
func (s *site) build() (string, error) {
	names := map[string]bool{}
	for _, p := range s.pages {
		for _, name := range scanner.Extract(p.text, p.extension) {
			names[name] = true
		}
	}
	c, err := tailwind4.Compile(s.css, tailwind4.Options{
		Base: s.base,
		LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
			if sheet, ok := s.sheets[base+"\x00"+id]; ok {
				return sheet, nil
			}
			return tailwind4.Stylesheet{}, fmt.Errorf("%s: %w", id, fs.ErrNotExist)
		},
		LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			if module, ok := s.module[r.Base+"\x00"+r.ID]; ok {
				return module, nil
			}
			return tailwind4.Module{}, fmt.Errorf("%s: %w", r.ID, fs.ErrNotExist)
		},
	})
	if err != nil {
		return "", err
	}
	return c.Build(slices.Sorted(maps.Keys(names)))
}

// read puts a project of the bench into memory.
func read(root, name, dir, input string) (*site, error) {
	want, err := os.ReadFile(filepath.Join(root, "out", "tailwind", name))
	if err != nil {
		return nil, nil // Tailwind doesn't build it either
	}
	folder := filepath.Join(root, dir)
	path := filepath.Join(folder, input)
	css, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := &site{name: name, css: string(css), base: filepath.Dir(path), want: string(want),
		sheets: map[string]tailwind4.Stylesheet{}, module: map[string]tailwind4.Module{}}
	c, err := tailwind4.Compile(s.css, tailwind4.Options{
		Base: s.base,
		LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
			sheet, err := tailwind4.LoadFile(id, base)
			s.sheets[base+"\x00"+id] = sheet
			return sheet, err
		},
		LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			module, err := tailwind4.LoadModule(r)
			s.module[r.Base+"\x00"+r.ID] = module
			return module, err
		},
	})
	if err != nil {
		return nil, err
	}
	sources := append(scanner.Sources(c, folder), tailwind4.Source{Base: s.base, Pattern: filepath.Base(path)})
	files, err := scanner.Files(sources)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		s.pages = append(s.pages, page{text, strings.TrimPrefix(filepath.Ext(file), ".")})
	}
	return s, nil
}

func projects(root string, wanted *regexp.Regexp, each bool) error {
	text, err := os.ReadFile(filepath.Join(root, "jobs.json"))
	if err != nil {
		return err
	}
	var jobs []struct{ Name, Dir, Input string }
	if err := json.Unmarshal(text, &jobs); err != nil {
		return err
	}
	var times []time.Duration
	var memories []uint64
	same, differ, refused := 0, 0, 0
	for _, j := range jobs {
		if !wanted.MatchString(j.Name) {
			continue
		}
		s, err := read(root, j.Name, j.Dir, j.Input)
		if err != nil {
			fmt.Printf("%s: %v\n", j.Name, err)
			refused++
			continue
		}
		if s == nil {
			continue
		}
		memory := watch()
		start := time.Now()
		css, err := s.build()
		if err != nil {
			return fmt.Errorf("%s: %w", j.Name, err)
		}
		times = append(times, time.Since(start))
		memories = append(memories, memory()>>20)
		if each {
			size := 0
			for _, p := range s.pages {
				size += len(p.text)
			}
			fmt.Printf("%.1f ms\t%d MB\t%d KB\t%s\n", times[len(times)-1].Seconds()*1000, memories[len(memories)-1], size>>10, j.Name)
		}
		if css == s.want {
			same++
		} else {
			fmt.Printf("%s: %d bytes, %d with Tailwind\n", j.Name, len(css), len(s.want))
			differ++
		}
	}
	fmt.Printf("%d the same as with Tailwind, %d differ, %d need a JavaScript engine\n", same, differ, refused)
	slices.Sort(times)
	slices.Sort(memories)
	for _, part := range []int{50, 90, 100} {
		i := (len(times) - 1) * part / 100
		fmt.Printf("%d%% take at most %v and %d MB\n", part, times[i].Round(100*time.Microsecond), memories[i])
	}
	return nil
}

// many is one page with many different class names.
func many(n int) error {
	var text strings.Builder
	for i := range n {
		fmt.Fprintf(&text, "w-[%dpx] ", i)
	}
	s := &site{css: `@import "tailwindcss";`, pages: []page{{[]byte(text.String()), "html"}}}
	memory := watch()
	start := time.Now()
	css, err := s.build()
	if err != nil {
		return err
	}
	fmt.Printf("a page of %d KB, a stylesheet of %d KB, %v, the heap grew by at most %d MB\n",
		text.Len()>>10, len(css)>>10, time.Since(start).Round(time.Millisecond), memory()>>20)
	return nil
}

// watch returns a function that says by how much the heap was larger at most
// than it is now.
func watch() func() uint64 {
	var stats runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&stats)
	before, most := stats.HeapAlloc, stats.HeapAlloc
	stop, done := make(chan bool), make(chan bool)
	go func() {
		defer close(done)
		for {
			var now runtime.MemStats
			runtime.ReadMemStats(&now)
			most = max(most, now.HeapAlloc)
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	return func() uint64 {
		stop <- true
		<-done
		return most - before
	}
}
