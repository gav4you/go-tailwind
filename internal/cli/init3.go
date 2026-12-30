package cli

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
)

// standsFor is the variable with which the packages for npm tell the program for which command
// of Tailwind it runs: "tailwindcss@3" for that of version 3, whose init people know from the
// guides of their framework.
const standsFor = "GO4WIND_AS"

func isTailwind3() bool { return os.Getenv(standsFor) == "tailwindcss@3" }

// ownPlugins returns the project's own autoprefixer and cssnano, which the command of Tailwind 3
// takes in place of those that it brings along, where they are installed next to it. The
// package from npm says so, because it is found from there.
func ownPlugins(o go4wind.Options) (files []string, prefixes, minifies bool) {
	if !isTailwind3() {
		return nil, false, false
	}
	if file := os.Getenv("GO4WIND_AUTOPREFIXER"); file != "" && !o.NoAutoprefixer {
		files, prefixes = append(files, file), true
	}
	if file := os.Getenv("GO4WIND_CSSNANO"); file != "" && o.Minify {
		files, minifies = append(files, file), true
	}
	return files, prefixes, minifies
}

// configFull is stubs/config.full.js of tailwindcss 3.4.19: all default values, for init --full.
//
//go:embed config.full.js
var configFull string

const (
	configSimple = `{
  content: [],
  theme: {
    extend: {},
  },
  plugins: [],
}`
	postcssConfig = `{
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
}
`
)

// runInit3 is the init of Tailwind 3: it writes an empty config, and with -p that of PostCSS.
// It leaves files alone that are there.
func runInit3(args []string, stdout, stderr io.Writer) int {
	f := NewFlags()
	esm := f.Bool("esm", "write the config as an ES module (default: if the package.json says that the project has these)")
	ts := f.Bool("ts", "write the config in TypeScript")
	postcss := f.Bool("p, postcss", "write a postcss.config.js too")
	full := f.Bool("f, full", "write all default values into the config")
	var notes []string
	f.Unknown = func(option string) { notes = append(notes, "ignoring "+option+", because there is no such option") }
	words, err := f.Parse(args)
	if err == flag.ErrHelp {
		fmt.Fprint(stdout, "Usage: tailwindcss init [options] [file]\n\nWrites a config for Tailwind 3, unless it is there (default: tailwind.config.js).\n\n")
		f.List(stdout)
		return 0
	}
	if err != nil {
		return Misused(stderr, "tailwindcss init", err)
	}
	for _, note := range notes {
		fmt.Fprintln(stderr, warning(note))
	}

	isModule := *ts || *esm || hasModules("package.json")
	name, before, after := "tailwind.config.js", "/** @type {import('tailwindcss').Config} */\nmodule.exports = ", ""
	switch {
	case *ts:
		name, before, after = "tailwind.config.ts", "import type { Config } from 'tailwindcss'\n\nexport default ", " satisfies Config"
	case isModule:
		before = "/** @type {import('tailwindcss').Config} */\nexport default "
	}
	if len(words) > 0 {
		name = words[0]
	}
	config := configSimple
	if *full {
		_, config, _ = strings.Cut(configFull, "module.exports = ")
		config = strings.TrimSpace(config)
	}
	files := [][3]string{{name, "Tailwind CSS", before + config + after + "\n\n"}}
	if *postcss {
		export := "module.exports = "
		if isModule {
			export = "export default "
		}
		files = append(files, [3]string{"postcss.config.js", "PostCSS", export + postcssConfig})
	}
	fmt.Fprintln(stdout)
	for _, file := range files {
		if _, err := os.Stat(file[0]); err == nil {
			fmt.Fprintf(stdout, "%s already exists.\n", filepath.Base(file[0]))
			continue
		}
		if err := os.WriteFile(file[0], []byte(file[2]), 0o644); err != nil {
			fmt.Fprintln(stderr, message(err))
			return 1
		}
		fmt.Fprintf(stdout, "Created %s config file: %s\n", file[1], filepath.Base(file[0]))
	}
	return 0
}

// hasModules reports whether a package.json says that its .js files are ES modules.
func hasModules(file string) bool {
	var pkg struct{ Type string }
	text, err := os.ReadFile(file)
	return err == nil && json.Unmarshal(text, &pkg) == nil && pkg.Type == "module"
}
