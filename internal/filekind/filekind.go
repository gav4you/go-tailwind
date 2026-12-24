// Package filekind tells the files of a project apart.
package filekind

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// IsStylesheet reports whether a file is a stylesheet.
func IsStylesheet(file string) bool {
	switch filepath.Ext(file) {
	case ".css", ".scss", ".sass", ".less", ".pcss", ".postcss", ".styl":
		return true
	}
	return false
}

// IsCode reports whether a file is a template or a program.
func IsCode(file string) bool {
	switch filepath.Ext(file) {
	case ".templ", ".go", ".js", ".mjs", ".cjs", ".jsx", ".ts", ".mts", ".cts", ".tsx", ".vue", ".svelte", ".astro", ".mdx",
		".html", ".htm", ".xsl", ".gohtml", ".tmpl", ".gotmpl", ".tpl", ".template", ".qtpl", ".jet", ".hbs", ".handlebars", ".mustache", ".django", ".pongo2", ".njk", ".twig", ".liquid",
		".gsx", ".vugu", ".goht", ".got", ".ego", ".ace", ".amber", ".pug", ".haml", ".slim":
		return true
	}
	return false
}

// IsScript reports whether a file with this extension is a JavaScript program.
func IsScript(ext string) bool { return ext == ".js" || ext == ".mjs" || ext == ".cjs" }

// IsDocument reports whether a file is one that Tailwind 4 looks for classes in
// because it looks everywhere: they are not in use there.
func IsDocument(file string) bool {
	switch strings.ToLower(filepath.Ext(file)) {
	case "", ".md", ".markdown", ".mdc", ".rst", ".adoc", ".txt", ".json", ".yaml", ".yml", ".toml", ".csv", ".tsv", ".sql", ".sh", ".env", ".ini", ".mod", ".sum", ".po", ".map":
		return true
	}
	return false
}

// IsOthers reports whether a folder has other projects' code in it.
func IsOthers(name string) bool { return name == "node_modules" || name == "vendor" }

var testRe = lazyregexp.New(`_test\.go$|\.(?:test|spec|stories)\.\w+$|\.(?:golden|snap)$|(?:^|/)(?:testdata|__tests__)/`)

// IsTest reports whether a file is a part of the tests, going by its path in the
// project.
func IsTest(file string) bool { return testRe.MatchString(file) }

var generatedRe = lazyregexp.New(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`)

// Skip reports whether a file is not one that classes are written in. The Go
// files that templ generates repeat the classes of the .templ files, as the
// scripts of a bundler do with those of its sources. A drawing with a <style>
// comes from a program.
func Skip(file string, b []byte) bool {
	if IsStylesheet(file) || bytes.IndexByte(b, 0) >= 0 {
		return true
	}
	switch ext := filepath.Ext(file); ext {
	case ".go":
		return bytes.Contains(b, []byte("// Code generated ")) && generatedRe.Match(b)
	case ".svg":
		return bytes.Contains(b, []byte("<style"))
	default:
		return IsScript(ext) && (strings.HasSuffix(file, ".min"+ext) || HasLongLine(b))
	}
}

const maxLine = 3000 // of code that a person wrote

// HasLongLine reports whether a bundler wrote a script.
func HasLongLine(text []byte) bool {
	for line := range bytes.Lines(text) {
		if len(line) > maxLine {
			return true
		}
	}
	return false
}
