// Command gotw builds a Tailwind CSS 3.4 stylesheet in pure Go.
//
//	gotw -c resolved-config.json [-cwd dir] [-content globs] [-i input.css] [-o out.css] [-candidates file] [-plugins a,b] [-pipeline cli|postcss|next] [-watch]
//
// The config is a JSON export of the resolved Tailwind config
// (reference/export-config.cjs). Without -candidates, the content globs (the
// config's, or -content) are scanned relative to -cwd with the Go port of
// Tailwind's default extractor. With -watch it keeps running, and builds again
// each time one of those files, the config or the input CSS is saved. The
// library form is package gotw.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/tailwind"
)

func main() {
	cfgPath := flag.String("c", "", "resolved config JSON")
	input := flag.String("i", "", "input CSS (default: @tailwind base/components/utilities)")
	output := flag.String("o", "", "output file (default stdout)")
	candPath := flag.String("candidates", "", "file with one candidate per line (default: scan the content globs)")
	cwd := flag.String("cwd", ".", "directory content globs are relative to (Tailwind uses the process cwd)")
	content := flag.String("content", "", "comma-separated content globs replacing the config's, e.g. \"./**/*.templ,./**/*.go\"")
	plugins := flag.String("plugins", "", "comma-separated Go plugins to enable ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	noPrefix := flag.Bool("no-autoprefixer", false, "skip the autoprefixer pass (the Tailwind CLI runs it by default)")
	pipeline := flag.String("pipeline", "cli", "cli: like the Tailwind CLI (postcss-import, formatNodes, autoprefixer); postcss: like postcss([tailwindcss]) in a bundler's PostCSS config (Postiz/Next.js), no autoprefixer; next: postcss, then the lightningcss minify Next 16's Turbopack build runs (what Postiz ships)")
	watching := flag.Bool("watch", false, "keep running, and build again each time a file is saved (needs -o)")
	flag.BoolVar(watching, "w", false, "short for -watch")
	flag.Parse()
	if *cfgPath == "" {
		fmt.Fprintln(os.Stderr, "gotw: -c is required")
		os.Exit(2)
	}
	if *watching && (*output == "" || *candPath != "") {
		fmt.Fprintln(os.Stderr, "gotw: -watch needs -o and cannot be used with -candidates")
		os.Exit(2)
	}
	o := gotw.Options{
		ConfigPath:     *cfgPath,
		Dir:            *cwd,
		Input:          *input,
		Pipeline:       gotw.Pipeline(*pipeline),
		NoAutoprefixer: *noPrefix,
	}
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *content != "" {
		o.Content = splitGlobs(*content)
	}
	if *candPath != "" {
		f, err := os.Open(*candPath)
		check(err)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		o.Candidates = []string{}
		for sc.Scan() {
			if l := strings.TrimRight(sc.Text(), "\r"); l != "" {
				o.Candidates = append(o.Candidates, l)
			}
		}
		f.Close()
	}
	if *watching {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		check(watch(ctx, o, *output, os.Stderr))
		return
	}
	res, err := gotw.Build(o)
	check(err)
	if o.Candidates == nil {
		fmt.Fprintf(os.Stderr, "gotw: %d files, %d candidates\n", len(res.Files), res.Candidates)
	}
	if *output == "" {
		os.Stdout.WriteString(res.CSS)
		return
	}
	check(os.WriteFile(*output, []byte(res.CSS), 0o644))
}

// splitGlobs splits a comma-separated glob list at commas outside braces,
// so "./**/*.{templ,go},./x/*.html" is two globs.
func splitGlobs(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range s {
		switch c {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "gotw:", err)
		os.Exit(1)
	}
}
