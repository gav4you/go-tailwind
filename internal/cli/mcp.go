package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

const mcpUsage = `Usage: %s mcp [options]

A server for AI assistants that speak the Model Context Protocol (MCP), such as
Claude Code, Cursor and VS Code. The assistant starts it and talks to it over
standard input and output. It can ask what class names do in this project, which
classes do the same as some CSS, what the theme has, and what is wrong in files.
The server only reads, and only what is in the project's folder.

`

// runMCP runs the server for assistants and returns its exit status. o has what no argument sets.
func runMCP(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	return serveAssistant(o, args, os.Stdin, isTerminal(os.Stdin), stdout, stderr)
}

func serveAssistant(o go4wind.Options, args []string, stdin io.Reader, noAssistant bool, stdout, stderr io.Writer) int {
	f := NewFlags()
	cwd := f.String("cwd", "", "`folder` of the project (default: the one that is open in the assistant, or else the current folder)")
	input := f.String("i, input", "", "`file` with the stylesheet of the only project, if the server should not look for the projects itself")
	config := f.String("c, config", "", "config `file` for Tailwind 3 of the only project")
	css := f.String("css", "", "comma-separated `globs` of more stylesheets with classes the project uses, as for check")
	plugins := f.String("plugins", "", "comma-separated `names` of Go plugins to use with Tailwind 3 besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	ignore := f.String("ignore", "", "comma-separated `classes` not to report; * stands for any text, e.g. \"js-*\"")
	forbid := f.String("forbid", "", "comma-separated `classes` to report although they exist, as for check")
	strict := f.Bool("strict", "report every class that is in no stylesheet, also those that do not look like Tailwind's")
	words, err := f.Parse(args)
	name := command + " mcp"
	switch {
	case err == flag.ErrHelp:
		fmt.Fprintf(stdout, mcpUsage, command)
		f.List(stdout)
		return 0
	case err != nil:
		return Misused(stderr, name, err)
	case len(words) > 0:
		return Misused(stderr, name, fmt.Errorf("it takes no arguments besides options, but there is %s", words[0]))
	case noAssistant:
		return Misused(stderr, name, errors.New("it is for an AI assistant to start, not for a terminal"))
	}
	co := go4wind.CheckOptions{Strict: *strict}
	o.Dir = *cwd
	forEditor(&o, &co, *cwd, *input, *config, *plugins, *css, *ignore, *forbid)
	if err := go4wind.MCPServer(o, co, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, message(err))
		return 1
	}
	return 0
}

// forEditor sets what the options of lsp and mcp have in common.
func forEditor(o *go4wind.Options, co *go4wind.CheckOptions, cwd, input, config, plugins, css, ignore, forbid string) {
	if input != "" || config != "" {
		o.Dir, o.Input, o.ConfigPath = PathIn(cwd, "."), PathIn(cwd, input), PathIn(cwd, config)
	}
	if plugins != "" {
		o.Plugins = strings.Split(plugins, ",")
	}
	for _, list := range []struct {
		option string
		to     *[]string
	}{{css, &co.CSS}, {ignore, &co.Ignore}, {forbid, &co.Forbid}} {
		if list.option != "" {
			*list.to = SplitGlobs(list.option)
		}
	}
}
