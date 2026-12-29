package jsread

import (
	"reflect"
	"strings"
	"testing"
)

// TestTypes: types are read over. What is between the marks is only for TypeScript, and
// with blanks in its place a file has the same tree, places included.
func TestTypes(t *testing.T) {
	for _, src := range []string{
		// Type arguments that start with a function type, for which the lexer has "<<"
		"x = y« as Array<<T>(a: T) => T>», z = 1",
		"class A« <in out T>» extends B«<<T>(a: T) => T>» { m«<U>»(a«: Array<<V>() => V>») {} }",
		"x = f«<<T>(a: T) => T>»(1)", "x = new F«<<T>(a: T) => T>»(1)", "const x«: Set<<T>() => void>» = 1",
		// Type arguments without a call
		"x = f«<string>»", "x = f«<string>»\ny = 2", "x = [f«<string>», g«<Array<Array<number>>>»]", "x = { f: f«<A>», g: g«<B>» }",
		"x = f«<A>» || g«<B>» ? h«<C>» : i«<D>»", "x = f«<A>» in g || f«<A>» instanceof g", "x = (f«<A>»)(1)", "x = f«<A>».b", "x = f«<A>»?.(1)", "x = `${f«<A>»}`",
		"x = f«<A>»`b${1}c`", "x = a.f«<A>»`b`.c", "x = new F«<A>»", "x = new F«<A>»\ny = 2", "x = new F«<A, B<C<D>>>»()",
		"x = f«<A>»\nlet y = 2", "x = f«<A>»\nclass B {}", "x = f« satisfies F<A>»",
		// A type that takes no type arguments, so this compares
		"x = y« as number» < 6", "x = y« as any» < 6 || z« as string» > 'a'", "x = y« as unknown as number» < 6",
		// What is in round brackets are parameters or a type
		"x = y« as (string)»", "x = y« as (string)[]»", "x = y« as (string | number)[]»", "x = y« as (typeof z)[]»", "x = y« as (keyof A)[]»",
		"x = y« as ({ a: 1 } | [b: 2])[]»", "x = y« as ({ a: 1 })»", "x = y« as ([a, b])»", "x = y« as ({ a, b: c }: A) => B»", "x = y« as ([a, ...b]: A) => B»",
		"x = y« as ({ a, b: [c] }?: A) => B»", "x = y« as (this: A) => B»", "x = y« as (this)»", "x = y« as (a?, b?) => c»", "x = y« as (...a) => b»", "x = y« as () => b»",
		"x = y« as (new () => A)[]»", "x = y« as ((a: A) => B)[]»", "x = y« as (a) => (b) => c»", "x = y« as ({ 'a-b': string, 1: number }) | A»", "x = y« as ({ a(): void; get: 1 })»",
		"const f = (a«: (b: A) => B») => a", "const f = (a«?: (b) => B», b«: ({ c }: A) => D») => a",
		// Types in a template
		"x = y« as `a-${string[]}`»", "x = y« as `${number}px` | `${A extends `${infer B}-${infer C}` ? B : `x${C}`}`»", "x = y« as `${{ a: `${1}` }['a']}`»",
		"x = y« as { [K in keyof A as `x-${K & string}`]: `${A[K]}` }»", "x = y« as `}${`{`}`»", "let x«: { a: `{${'}'}` }» = 1", "x = f«<`${readonly A[]}`>»(1)",
		// All kinds of types next to each other
		"let x«: A | B | undefined», y«!: abstract new () => A», z«: unique symbol» = 1", "let x«: typeof a.b['c'] extends infer D extends E ? D : never» = 1",
		"let x«: import('a').B<C>['d'][]» = 1", "function f«<const T extends readonly A[], U = V>»(« this: A, »a«?: B», ...b«: C[]»)«: asserts a is B» {}",
		"for (const x of y« as A[]») {}",
	} {
		var typed, plain strings.Builder
		for i, part := range strings.FieldsFunc(src+" ", func(c rune) bool { return c == '«' || c == '»' }) {
			typed.WriteString(part)
			if i%2 == 1 {
				part = strings.Repeat(" ", len(part))
			}
			plain.WriteString(part)
		}
		want, err := Parse("a.ts", plain.String())
		if err != nil {
			t.Fatal(err)
		}
		got, err := Parse("a.ts", typed.String())
		if err != nil {
			t.Error(err, "\n", typed.String())
			continue
		}
		if !got.Types || want.Types {
			t.Errorf("%s: it has types: %v, and %v without them", typed.String(), got.Types, want.Types)
		}
		if got.Types, got.src, want.src = false, "", ""; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: not the same as\n%s", typed.String(), plain.String())
		}
	}
}

// TestComparing: "<" and ">" compare in front of what can't stand behind type arguments.
func TestComparing(t *testing.T) {
	for _, src := range []string{
		"x = a < b > c", "x = a < b >> c", "x = a < b >= c", "x = a < b > (c)", "x = a < b > -c", "x = a < b > 'c'", "x = a < b > 1", "x = [a < b, c > d]", "f(a < b, c > d)",
		"x = a < b > new C", "x = a < b > function () {}", "x = a < b > [c]", "x = a < b > !c", "x = a < b >>> c", "x = a << b > (c)",
	} {
		f, err := Parse("a.ts", src)
		if err != nil {
			t.Error(err)
		} else if want := src == "x = a < b > (c)"; f.Types != want { // TypeScript takes it for a call
			t.Errorf("%s: it has types: %v", src, f.Types)
		}
	}
}
