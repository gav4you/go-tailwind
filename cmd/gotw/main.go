// Command gotw builds a Tailwind CSS 3.4 stylesheet in pure Go.
//
//	gotw -c resolved-config.json [-cwd dir] [-i input.css] [-o out.css] [-candidates file] [-plugins a,b]
//
// The config is a JSON export of the resolved Tailwind config
// (reference/export-config.cjs). Without -candidates, the config's content
// globs are scanned (relative to -cwd) with the Go port of Tailwind's
// default extractor.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/gav4you/go-tailwind/lightningcss"
	"github.com/gav4you/go-tailwind/tailwind"
)

func main() {
	cfgPath := flag.String("c", "", "resolved config JSON")
	input := flag.String("i", "", "input CSS (default: @tailwind base/components/utilities)")
	output := flag.String("o", "", "output file (default stdout)")
	candPath := flag.String("candidates", "", "file with one candidate per line (default: scan the config's content globs)")
	cwd := flag.String("cwd", ".", "directory content globs are relative to (Tailwind uses the process cwd)")
	plugins := flag.String("plugins", "", "comma-separated Go plugins to enable ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	noPrefix := flag.Bool("no-autoprefixer", false, "skip the autoprefixer pass (the Tailwind CLI runs it by default)")
	pipeline := flag.String("pipeline", "cli", "cli: like the Tailwind CLI (postcss-import, formatNodes, autoprefixer); postcss: like postcss([tailwindcss]) in a bundler's PostCSS config (Postiz/Next.js), no autoprefixer; next: postcss, then the lightningcss minify Next 16's Turbopack build runs (what Postiz ships)")
	flag.Parse()
	if *cfgPath == "" {
		fmt.Fprintln(os.Stderr, "gotw: -c is required")
		os.Exit(2)
	}
	cfg, err := tailwind.LoadResolvedConfigFile(*cfgPath)
	check(err)
	if *plugins != "" {
		for _, name := range strings.Split(*plugins, ",") {
			p, ok := tailwind.LookupPlugin(strings.TrimSpace(name))
			if !ok {
				fmt.Fprintf(os.Stderr, "gotw: unknown plugin %q\n", name)
				os.Exit(2)
			}
			cfg.Plugins = append(cfg.Plugins, p)
		}
	}
	css := "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n"
	if *input != "" {
		b, err := os.ReadFile(*input)
		check(err)
		css = string(b)
	}
	var cands []string
	if *candPath != "" {
		f, err := os.Open(*candPath)
		check(err)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if l := strings.TrimRight(sc.Text(), "\r"); l != "" {
				cands = append(cands, l)
			}
		}
		f.Close()
	} else {
		files, err := tailwind.GlobFiles(*cwd, cfg.Content)
		check(err)
		set, err := tailwind.ExtractFiles(cfg, files)
		check(err)
		for c := range set {
			cands = append(cands, c)
		}
		fmt.Fprintf(os.Stderr, "gotw: %d files, %d candidates\n", len(files), len(cands))
	}
	opts := tailwind.Options{Autoprefixer: !*noPrefix}
	switch *pipeline {
	case "cli":
	case "postcss", "next":
		opts = tailwind.Options{PostCSS: true}
	default:
		check(fmt.Errorf("-pipeline must be cli, postcss or next, not %q", *pipeline))
	}
	out, err := tailwind.BuildWith(cfg, css, cands, opts)
	check(err)
	if *pipeline == "next" {
		out = lightningcss.Run(out, lightningcss.NextTargets)
	}
	if *output == "" {
		os.Stdout.WriteString(out)
		return
	}
	check(os.WriteFile(*output, []byte(out), 0o644))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "gotw:", err)
		os.Exit(1)
	}
}
