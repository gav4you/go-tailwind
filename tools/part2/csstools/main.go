package main

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

func main() {
	src, _ := os.ReadFile(os.Args[1])
	// 1. tdewolff lexer: concatenating tokens must give the input back.
	t := time.Now()
	l := css.NewLexer(parse.NewInputBytes(src))
	var buf bytes.Buffer
	n := 0
	for {
		tt, data := l.Next()
		if tt == css.ErrorToken {
			break
		}
		buf.Write(data)
		n++
	}
	fmt.Printf("tdewolff lexer: %d tokens in %v, exact round-trip=%v\n", n, time.Since(t), bytes.Equal(buf.Bytes(), src))
	// 2. tdewolff grammar parser: re-print rules/decls from its events.
	t = time.Now()
	p := css.NewParser(parse.NewInputBytes(src), false)
	var out bytes.Buffer
	for {
		gt, _, data := p.Next()
		if gt == css.ErrorGrammar {
			break
		}
		switch gt {
		case css.BeginAtRuleGrammar, css.BeginRulesetGrammar:
			out.Write(data)
			for _, v := range p.Values() {
				out.Write(v.Data)
			}
			out.WriteString("{")
		case css.EndAtRuleGrammar, css.EndRulesetGrammar:
			out.WriteString("}")
		case css.DeclarationGrammar, css.CustomPropertyGrammar:
			out.Write(data)
			out.WriteString(":")
			for _, v := range p.Values() {
				out.Write(v.Data)
			}
			out.WriteString(";")
		case css.AtRuleGrammar, css.QualifiedRuleGrammar:
			out.Write(data)
			for _, v := range p.Values() {
				out.Write(v.Data)
			}
			if gt == css.AtRuleGrammar {
				out.WriteString(";")
			} else {
				out.WriteString(",")
			}
		}
	}
	fmt.Printf("tdewolff parser: %v, re-printed %d bytes (whitespace/comments/raws dropped)\n", time.Since(t), out.Len())
	os.WriteFile(os.Args[2], out.Bytes(), 0o644)
	// 3. esbuild CSS printer via the public Transform API.
	t = time.Now()
	r := api.Transform(string(src), api.TransformOptions{Loader: api.LoaderCSS, LogLevel: api.LogLevelSilent})
	fmt.Printf("esbuild transform: %v, %d errors, %d warnings, %d bytes\n", time.Since(t), len(r.Errors), len(r.Warnings), len(r.Code))
	os.WriteFile(os.Args[3], r.Code, 0o644)
}
