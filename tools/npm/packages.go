package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/nodejs"
)

// maker makes the packages from the repository in the folder root.
type maker struct {
	version string
	root    string
}

// system is one that there is a program for.
type system struct {
	os, cpu      string // as Node calls them
	goos, goarch string
}

func (s system) name() string { return s.os + "-" + s.cpu }

// systems are those of the programs to download (tools/programs/build.sh). Go's programs
// for Linux need no C library, so there is one for all kinds of Linux.
var systems = []system{
	{"linux", "x64", "linux", "amd64"},
	{"linux", "arm64", "linux", "arm64"},
	{"linux", "arm", "linux", "arm"},
	{"linux", "ia32", "linux", "386"},
	{"linux", "ppc64", "linux", "ppc64le"},
	{"linux", "riscv64", "linux", "riscv64"},
	{"linux", "s390x", "linux", "s390x"},
	{"darwin", "x64", "darwin", "amd64"},
	{"darwin", "arm64", "darwin", "arm64"},
	{"win32", "x64", "windows", "amd64"},
	{"win32", "arm64", "windows", "arm64"},
	{"freebsd", "x64", "freebsd", "amd64"},
	{"freebsd", "arm64", "freebsd", "arm64"},
	{"openbsd", "x64", "openbsd", "amd64"},
	{"openbsd", "arm64", "openbsd", "arm64"},
	{"netbsd", "x64", "netbsd", "amd64"},
	{"netbsd", "arm64", "netbsd", "arm64"},
}

const site = "https://github.com/gav4you/go4wind"

// always is what the package.json of every package says.
func always(description string) []field {
	return []field{
		{"description", description},
		{"license", "Apache-2.0 AND MPL-2.0"},
		{"homepage", site + "#readme"},
		{"bugs", site + "/issues"},
		{"repository", object{{"type", "git"}, {"url", "git+" + site + ".git"}}},
	}
}

func (m *maker) read(name string) string {
	text, err := os.ReadFile(filepath.Join(m.root, filepath.FromSlash(name)))
	if err != nil {
		panic(err) // a part of the repository is missing
	}
	return string(text)
}

// program makes the package with the program for a system.
func (m *maker) program(s system) (*pack, error) {
	name := "go4wind"
	if s.os == "win32" {
		name += ".exe"
	}
	dir, err := os.MkdirTemp("", "go4wind-npm-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, name)
	args := []string{"build", "-trimpath", "-ldflags=-s -w -X github.com/gav4you/go4wind/internal/cli.version=v" + m.version, "-o", path, "./cmd/go4wind"}
	cmd := exec.Command("go", args...)
	cmd.Dir = m.root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+s.goos, "GOARCH="+s.goarch, "GOARM=6")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%w\n%s", err, out)
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := &pack{name: "@go4wind/" + s.name(), version: m.version, tag: "latest"}
	p.about = append(always("The program of go4wind for "+s.name()+". Install go4wind, which brings it along."),
		field{"os", []string{s.os}},
		field{"cpu", []string{s.cpu}},
		field{"preferUnplugged", true}, // Yarn could not start it in its zip file
	)
	p.files = append(p.files, file{name, text, true})
	p.add("README.md", "This is the program of [go4wind]("+site+") for "+s.name()+". Install `go4wind`, which brings it along.\n")
	m.addLicences(p)
	return p, nil
}

// addLicences adds the texts that have to come with the program and with Tailwind's
// stylesheets.
func (m *maker) addLicences(p *pack) {
	for _, name := range []string{"LICENSE", "NOTICE"} {
		p.add(name, m.read(name))
	}
	p.add("licences/lightningcss.txt", m.read("internal/lightningcss/LICENSE"))
}

// main makes the package go4wind.
func (m *maker) main() (*pack, error) {
	p := &pack{name: "go4wind", version: m.version, tag: "latest"}
	types := func(name, file string) object {
		return object{{"types", "./" + name + ".d.ts"}, {"default", "./" + file}}
	}
	css := func(name string) object {
		return object{{"style", "./" + name + ".css"}, {"default", "./" + name + ".css"}}
	}
	programs := object{}
	for _, s := range systems {
		programs = append(programs, field{"@go4wind/" + s.name(), m.version})
	}
	p.about = append(always("Tailwind CSS 3 and 4, written in Go, for Vite, Next.js, webpack, Bun, esbuild, PostCSS and the command line"),
		field{"keywords", []string{"tailwindcss", "tailwind", "css", "vite-plugin", "postcss-plugin", "webpack-loader", "bun-plugin", "esbuild-plugin"}},
		field{"bin", object{{"go4wind", "bin.cjs"}}},
		field{"main", "index.cjs"},
		field{"types", "index.d.ts"},
		field{"exports", object{
			{".", object{{"types", "./index.d.ts"}, {"style", "./index.css"}, {"import", "./index.mjs"}, {"default", "./index.cjs"}}},
			{"./vite", object{{"types", "./vite.d.mts"}, {"default", "./vite.mjs"}}},
			{"./postcss", types("postcss", "postcss.cjs")},
			{"./webpack", types("webpack", "webpack.cjs")},
			// Bun's development server looks for tailwind in the name of a plugin
			{"./bun-tailwind", object{{"types", "./bun-tailwind.d.mts"}, {"default", "./bun-tailwind.mjs"}}},
			{"./esbuild", object{{"types", "./bun-tailwind.d.mts"}, {"default", "./bun-tailwind.mjs"}}},
			{"./index.css", css("index")},
			{"./theme.css", css("theme")},
			{"./preflight.css", css("preflight")},
			{"./utilities.css", css("utilities")},
			{"./bin.cjs", "./bin.cjs"},
			// For the packages that stand in for Tailwind's
			{"./helpers", "./helpers.cjs"},
			{"./tailwind3", "./tailwind3.cjs"},
			{"./package.json", "./package.json"},
		}},
		field{"browser", object{{"./outside.cjs", "./browser.mjs"}}},
		field{"engines", object{{"node", ">=18"}}},
		field{"optionalDependencies", programs},
		field{"peerDependencies", object{{"postcss", "^8.0.0"}, {"vite", "^5.2.0 || ^6 || ^7 || ^8"}, {"webpack", "^5.0.0"}}},
		field{"peerDependenciesMeta", object{{"postcss", optional}, {"vite", optional}, {"webpack", optional}}},
	)
	files, err := os.ReadDir(filepath.Join(m.root, "npm", "go4wind"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		p.files = append(p.files, file{f.Name(), []byte(m.read("npm/go4wind/" + f.Name())), f.Name() == "bin.cjs"})
	}
	for _, name := range []string{"index", "theme", "preflight", "utilities"} {
		p.add(name+".css", m.read("tailwind4/css/"+name+".css"))
	}
	// A bundler sees only these of the files with functions
	for _, f := range []struct{ name, from string }{{"index", "calls"}, {"tailwind3", "calls3"}, {"helpers", "sync"}} {
		p.add(f.name+".cjs", "'use strict'\n\nmodule.exports = require('./outside.cjs')('./"+f.from+".cjs')\n")
	}
	service, plugins, err := split()
	if err != nil {
		return nil, err
	}
	p.add("service.cjs", service)
	p.add("link.cjs", nodejs.Script)
	p.add("loader.cjs", nodejs.LoadScript)
	plugins["postcss.cjs"] += "module.exports.give = require('./given.cjs')\n"
	for name, text := range plugins {
		p.add(name, text)
	}
	m.addLicences(p)
	return p, nil
}

var optional = object{{"optional", true}}

// split takes apart the files with the plugins that the command writes. Those have all
// that they need, and here they share one file.
func split() (service string, plugins map[string]string, err error) {
	const begin = "// The part that the plugins for PostCSS and Vite and the loader for webpack share"
	plugins = map[string]string{}
	for _, f := range []struct{ name, text, spawns, uses string }{
		{"vite.mjs", go4wind.VitePlugin, "import { spawn } from 'node:child_process'\n", "import { ask, go4wind } from './service.cjs'\n"},
		{"postcss.cjs", go4wind.PostCSSPlugin, "const { spawn } = require('child_process')\n", "const { ask, go4wind } = require('./service.cjs')\n"},
		{"bun-tailwind.mjs", go4wind.BunPlugin, "import { spawn } from 'node:child_process'\n", "import { ask, go4wind } from './service.cjs'\n"},
		{"webpack.cjs", go4wind.WebpackLoader, "const { spawn } = require('child_process')\n", "const { ask, go4wind } = require('./service.cjs')\n"},
	} {
		at := strings.Index(f.text, begin)
		if at < 0 || strings.Count(f.text, f.spawns) != 1 {
			return "", nil, fmt.Errorf("%s: the plugin has other parts than before", f.name)
		}
		plugins[f.name] = strings.Replace(f.text[:at], f.spawns, f.uses, 1)
		service = f.text[at:]
	}
	command, notFound := "\n// The command that wrote this file, as this project runs it.\nconst go4wind = 'go4wind'\n", strings.Index(service, "\nconst notFound = ")
	if strings.Count(service, command) != 1 || notFound < 0 {
		return "", nil, fmt.Errorf("program.js has other parts than before")
	}
	service = strings.Replace(service[:notFound], command, "", 1)
	service = "'use strict'\n\nconst { spawn } = require('child_process')\nconst { go4wind, notFound } = require('./program.cjs')\n\n" +
		service + fail + "\nmodule.exports = { ask, fail, go4wind }\n"
	return service, plugins, nil
}

// fail is the end of service.cjs.
const fail = `
// fail makes the error for a mistake in a stylesheet, with its place.
function fail({ reason, file, line, column }) {
  const error = new Error(line ? ` + "`${file}:${line}:${column}: ${reason}`" + ` : reason)
  return Object.assign(error, line && { reason, file, line, column })
}
`
