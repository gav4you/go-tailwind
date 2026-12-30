package jsread

import (
	"strings"
	"testing"
)

// What a statement says of the file that it names, and where the name is in it.
func TestSourceOf(t *testing.T) {
	for _, c := range []struct{ src, name, says string }{
		{`import 'a'`, `'a'`, "only runs"},
		{`import {} from "a";`, `"a"`, ""},
		{`import { type T } from 'a'`, `'a'`, "types"},
		{`import { type T, b } from 'a'`, `'a'`, "types b"},
		{`import b, { c as d } from 'a' // e`, `'a'`, "b d"},
		{`import * as b from 'a'`, `'a'`, "b"},
		{`import b from './a.json' with { type: 'json' } ;`, `'./a.json' with { type: 'json' }`, "with b"},
		{`import b from './a.json' assert { type: 'json' }`, `'./a.json' assert { type: 'json' }`, "with b"},
		{`import b = require( 'a' ) ;`, `'a' )`, "requires b"},
		{`export * from 'a'`, `'a'`, ""},
		{`export * as b from 'a' with {}`, `'a' with {}`, "with"},
		{`export { b, type C } from 'a'`, `'a'`, "types"},
		{`export {} from 'a'`, `'a'`, ""},
		// These name no file, or only its types
		{`export { b }`, "", ""}, {`export const b = 1`, "", ""}, {`import type b from 'a'`, "", ""}, {`export type * from 'a'`, "", ""}, {`require('a')`, "", ""},
	} {
		src := "x();\n" + c.src + "\n"
		f, err := Parse("", src)
		if err != nil {
			t.Error(err)
			continue
		}
		name, says := "", ""
		for _, s := range f.Body {
			from := SourceOf(s)
			if from == nil {
				continue
			}
			if name = src[from.Place.Start:from.Place.End]; from.From != strings.FieldsFunc(name, func(r rune) bool { return r == '\'' || r == '"' })[0] {
				t.Errorf("%s: it names %s", c.src, from.From)
			}
			if !strings.HasPrefix(src[s.Offset():], c.src) {
				t.Errorf("%s: the statement begins at %q", c.src, src[s.Offset():])
			}
			is := func(does bool, what string) {
				if does {
					says += " " + what
				}
			}
			switch d := s.(type) {
			case *Import:
				is(d.OnlyRuns(), "only runs")
				is(d.Types, "types")
				is(d.Requires, "requires")
				is(d.With, "with")
				is(len(d.Locals()) > 0, strings.Join(d.Locals(), " "))
			case *ExportNames:
				is(d.Types, "types")
				is(d.With, "with")
			}
		}
		if says = strings.TrimSpace(says); name != c.name || says != c.says {
			t.Errorf("%s: got %q, %q, want %q, %q", c.src, name, says, c.name, c.says)
		}
	}
}
