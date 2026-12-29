// Command npm makes the packages of go4wind for npm: the one with the plugins, the
// command and the functions for programs, one for each system with the program, and those
// that stand in for Tailwind's own packages.
//
//	go run ./tools/npm -version 1.2.0 -o /tmp/npm
//
// It needs neither Node nor npm. In the folder is a .tgz file for each package, which
// `npm publish` and `npm install` take, and order.txt with the order to publish them in.
// npm/README.md says how the packages belong together.
//
// With -systems host it makes only the program for this system, to try the packages here.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

func main() {
	version := flag.String("version", "", "the `version` of go4wind, such as 1.2.0")
	out := flag.String("o", "", "the `folder` to write to, which must be empty or missing")
	systems := flag.String("systems", "all", "the `systems` to build the program for, separated by commas, such as linux-x64; all, or host for this one")
	engine := flag.Bool("js", true, "put go4windjs in the packages, which also runs configs and plugins that are programs. With -js=false it is go4wind")
	flag.Parse()
	if err := run(*version, *out, *systems, *engine); err != nil {
		fmt.Fprintln(os.Stderr, "npm:", err)
		os.Exit(1)
	}
}

// versionRe is a version as npm takes it. It can say that it is one to try, such as 1.2.0-rc.1.
var versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[\w.-]+)?$`)

func run(version, out, names string, engine bool) error {
	if !versionRe.MatchString(version) || out == "" {
		return fmt.Errorf("it needs -version, such as 1.2.0 without a v, and -o")
	}
	if files, _ := os.ReadDir(out); len(files) > 0 {
		return fmt.Errorf("%s is not empty", out)
	}
	built, err := chosen(names)
	if err != nil {
		return err
	}
	m := maker{version: version, root: ".", engine: engine}
	programs := make([]*pack, len(built))
	var wait sync.WaitGroup
	errs := make([]error, len(built))
	turns := make(chan bool, max(1, runtime.NumCPU()/2)) // each build uses several processors
	for i, s := range built {
		wait.Add(1)
		go func() {
			defer wait.Done()
			turns <- true
			defer func() { <-turns }()
			programs[i], errs[i] = m.program(s)
		}()
	}
	wait.Wait()
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("%s: %w", built[i].name(), err)
		}
	}
	main, err := m.main()
	if err != nil {
		return err
	}
	others, err := m.standIns()
	if err != nil {
		return err
	}
	// A package has to be there when another one that needs it comes out
	all := append(append(programs, main), others...)
	var order strings.Builder
	for _, p := range all {
		file := p.file()
		text, err := p.pack()
		if err == nil {
			err = os.MkdirAll(out, 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(out, file), text, 0o644)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
		fmt.Fprintln(&order, file, p.tag)
		fmt.Printf("%-36s %-10s %6d KB\n", p.name, p.version, len(text)/1000)
	}
	return os.WriteFile(filepath.Join(out, "order.txt"), []byte(order.String()), 0o644)
}

// chosen returns the systems with these names.
func chosen(names string) ([]system, error) {
	switch names {
	case "all":
		return systems, nil
	case "host":
		for _, s := range systems {
			if s.goos == runtime.GOOS && s.goarch == runtime.GOARCH {
				return []system{s}, nil
			}
		}
		return nil, fmt.Errorf("there is no package for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	var list []system
next:
	for name := range strings.SplitSeq(names, ",") {
		for _, s := range systems {
			if s.name() == name {
				list = append(list, s)
				continue next
			}
		}
		return nil, fmt.Errorf("there is no system %s", name)
	}
	return list, nil
}
