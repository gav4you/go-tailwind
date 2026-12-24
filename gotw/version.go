package gotw

import (
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds out which version of Tailwind CSS a project is written for.
// NOTES.md, "Tailwind 3 or 4", has the reasons for the rules.

// loadVersion chooses the version of Tailwind CSS to build with.
func (b *Builder) loadVersion() error {
	last, changed := b.versionOf, []string{}
	note := func(path string) { changed = append(changed, path) }
	if last != nil && !last.changed(note) && !b.missing {
		return b.versionErr
	}
	b.versionOf = deps{}
	version, reason, missing, err := b.o.version(b.versionOf)
	b.versionErr = err
	if err == nil {
		b.res.Version, b.res.VersionReason = version, reason
		if version == b.version {
			if version == 3 {
				b.missing = missing
			}
			return nil
		}
	}
	if len(changed) == 0 && last != nil {
		// An import that was missing is there now
		for path := range b.versionOf {
			if last[path] == nil {
				note(path)
			}
		}
	}
	for _, path := range changed {
		b.note(path)
	}
	if err == nil {
		// Nothing of the other version is of use
		b.version, b.missing, b.stale = version, missing, true
		b.config, b.cfg, b.input, b.engine, b.unused = nil, nil, nil, nil, ""
		b.find, b.found, b.all, b.files, b.content = nil, nil, false, nil, nil
	}
	return err
}

// version returns the version of Tailwind CSS that the options ask for, or the
// one that the project is written for, with what tells that. It reads the
// project with files. missing says that a stylesheet which could change the
// answer is not there.
func (o Options) version(files deps) (version int, reason string, missing bool, err error) {
	switch {
	case o.Version != 0:
		return o.Version, "", false, nil

	case o.Input != "":
		css, err := files.read(o.Input)
		if err != nil {
			return 0, "", false, err
		}
		s, missing := files.findSign(string(css), o.Input, filepath.Dir(o.Input))
		if version := s.kind.version(); version != 0 {
			return version, s.String(), false, nil
		}
		if s.kind == stops3 && !o.isForTailwind3() {
			return 4, s.String(), missing, nil // Tailwind 3 could only stop
		}
		// Tailwind 4 makes no use of a stylesheet that has nothing of it
		return 3, "nothing in " + o.Input + " is only for Tailwind 4", missing, nil

	case o.isForTailwind3():
		return 3, "there are options that are only for Tailwind 3", false, nil
	}
	if config := o.findConfig(files.read); config != "" {
		return 3, "there is " + config, false, nil
	}
	for _, dir := range o.configDirs() {
		name := filepath.Join(dir, "package.json")
		if text, err := files.read(name); err == nil && packageWith3.Match(text) {
			return 3, name + " asks for Tailwind 3", false, nil
		}
	}
	// New projects use it
	return 4, "there is no input CSS and no tailwind.config file", false, nil
}

// isGuess reports whether nothing in the project told version.
func (b *Builder) isGuess() bool { return b.version == 4 && b.o.Version == 0 && b.o.Input == "" }

// otherVersion warns when it was the wrong guess, going by a page with
// Tailwind's script for the browser. That does not decide on the version,
// because the script goes away when the stylesheet takes its place.
func (b *Builder) otherVersion() (warnings []string) {
	if b.isGuess() && b.found != nil {
		for _, file := range b.found.files {
			if s := b.files[file]; s != nil && s.loads3 {
				return []string{file + " loads Tailwind 3 in the browser, but this stylesheet is for Tailwind 4. The option -tailwind 3 makes one for Tailwind 3, or Version in Go"}
			}
		}
	}
	return nil
}

// versionOfSheet returns the version of Tailwind CSS for one of the stylesheets
// in a Node build. Many have no sign of it: those of components and CSS modules
// only use what the main one has, and a plugin such as postcss-import can have
// replaced the imports. So the packages of the project tell it too.
func (o Options) versionOfSheet(css, file string) int {
	if o.Version != 0 {
		return o.Version
	}
	if o.isForTailwind3() {
		return 3
	}
	files, folder := deps{}, o.Dir
	if file != "" {
		folder = filepath.Dir(file)
	}
	s, _ := files.findSign(css, file, folder)
	if version := s.kind.version(); version != 0 {
		return version
	}
	if text, err := files.read(filepath.Join(o.Dir, "package.json")); err == nil {
		is3, is4 := packageWith3.Match(text), packageWith4.Match(text)
		if is3 && !is4 {
			return 3
		}
		if is4 && !is3 {
			return 4
		}
	}
	for dir := o.Dir; ; dir = filepath.Dir(dir) {
		text, err := files.read(filepath.Join(dir, "node_modules", "tailwindcss", "package.json"))
		if err == nil && versionBefore4.Match(text) {
			return 3
		}
		if err == nil {
			return 4
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if s.kind != stops3 && (strings.Contains(css, "@config") || o.findConfig(files.read) != "") {
		return 3
	}
	return 4
}

// These match a package.json: one that asks for Tailwind 3 or older, one that
// asks for 4, and that of Tailwind 3 or older itself.
var (
	packageWith3   = lazyregexp.New(`"tailwindcss"\s*:\s*"[^"\d]*[0-3]\b`)
	packageWith4   = lazyregexp.New(`"tailwindcss"\s*:\s*"[^"\d]*([4-9]|\d\d)|"@tailwindcss/(postcss|vite|cli|webpack|node)"\s*:`)
	versionBefore4 = lazyregexp.New(`"version"\s*:\s*"[0-3]\.`)
)

// sign is what tells the version of Tailwind CSS that a stylesheet is written
// for.
type sign struct {
	kind signKind
	text string // as in signs, or with an option
	at   int    // where in the stylesheet it is
	file string // the stylesheet
}

func (s sign) String() string {
	text := s.text
	if strings.HasSuffix(text, "(") {
		text += ")"
	}
	return s.file + " has " + text
}

// signKind says how much a sign counts: in a stylesheet the highest one does.
type signKind int

const (
	noSign signKind = iota
	// A layer that Tailwind 3 takes for its own, and stops at because there is no
	// @tailwind rule for it. To Tailwind 4 it is like any other layer.
	stops3
	// The utilities, which both versions load, or a file in url(…). With the
	// utilities, such a layer is more likely a mistake in a stylesheet for
	// Tailwind 3. The file can have the rule, and only Tailwind 3 reads it.
	either
	// What only Tailwind 4 has. Tailwind 3 leaves it as it is, and there are
	// stylesheets for Tailwind 3 with one.
	uses4
	// The base styles and the theme of Tailwind 3. Tailwind 4 knows neither by
	// these names, so it would make a stylesheet without them.
	loads3
	// The base styles and the theme of Tailwind 4. Tailwind 3 cannot find them.
	loads4
)

var signs = map[string]signKind{
	"--alpha(":        uses4,
	"--spacing(":      uses4,
	"--theme(":        uses4,
	"@custom-variant": uses4,
	"@plugin":         uses4,
	"@reference":      uses4,
	"@source":         uses4,
	"@theme":          uses4,
	"@utility":        uses4,
	"@variant":        uses4,

	"@tailwind utilities":             either,
	`@import "tailwindcss/utilities"`: either,

	"@tailwind base":                   loads3,
	"@tailwind components":             loads3,
	"@tailwind preflight":              loads3,
	"@tailwind screens":                loads3,
	"@tailwind variants":               loads3,
	`@import "tailwindcss/base"`:       loads3,
	`@import "tailwindcss/components"`: loads3,
	`@import "tailwindcss/screens"`:    loads3,
	`@import "tailwindcss/tailwind"`:   loads3,
	`@import "tailwindcss/variants"`:   loads3,

	`@import "tailwindcss"`:           loads4,
	`@import "tailwindcss/index"`:     loads4,
	`@import "tailwindcss/preflight"`: loads4,
	`@import "tailwindcss/theme"`:     loads4,
}

// version returns the version that a sign stands for, or 0 if other things in the
// project can tell more.
func (k signKind) version() int {
	switch k {
	case loads3:
		return 3
	case uses4, loads4:
		return 4
	}
	return 0
}

// findSign returns the sign that counts in a stylesheet and in those that it
// imports. missing says that one of those is not there. It skips stylesheets
// that d has already.
func (d deps) findSign(css, file, base string) (best sign, missing bool) {
	best, imports := findSign(css)
	best.file = file
	for _, name := range imports {
		if best.kind >= loads3 {
			break
		}
		if strings.HasPrefix(name+"/", "tailwindcss/") || isOnWeb(name) {
			continue
		}
		sheet, err := tailwind4.LoadFile(name, base)
		if err != nil {
			missing = true
			continue
		}
		if d[sheet.Path] != nil {
			continue
		}
		css, err := d.read(sheet.Path)
		if err != nil {
			missing = true
			continue
		}
		s, more := d.findSign(string(css), sheet.Path, sheet.Base)
		if s.kind > best.kind {
			best = s
		}
		missing = missing || more
	}
	return best, missing
}

// findSign returns the sign that counts in a stylesheet, and the names of the
// stylesheets that it imports. The stylesheet can have mistakes, as while one
// is being edited.
func findSign(css string) (best sign, imports []string) {
	var inside sign // the @import or @tailwind that a token is in
	for at, end := 0, 0; at < len(css); at = end {
		end = tokenEnd(css, at)
		s := sign{text: css[at:end], at: at}
		switch s.text {
		case "@import", "@tailwind":
			name, after := nextToken(css, end)
			if id := strings.Trim(name, `"'`); id != name {
				imports = append(imports, id)
				name = `"` + strings.TrimSuffix(id, ".css") + `"`
			}
			s.text += " " + name
			s.kind = signs[s.text]
			if address, ok := strings.CutPrefix(name, "url("); ok {
				if address == "" { // it is in quotes
					address, _ = nextToken(css, after)
				}
				if !isOnWeb(strings.TrimLeft(address, "\"' \t\r\n\f")) {
					s.kind = either
				}
			}
			inside = s
		case "source(", "prefix(":
			if inside.text != "" {
				s = sign{kind: uses4, text: inside.text + " " + s.text, at: inside.at}
			}
		case "@layer":
			if name := layerOf3(css, end, "{;}"); name != "" {
				s = sign{kind: stops3, text: "@layer " + name + " without @tailwind " + name, at: at}
			}
		case "layer(", "layer", "important":
			if inside.text == `@import "tailwindcss/utilities"` {
				// Both versions have this stylesheet, but Tailwind 3 leaves such an import
				// as it is. Tailwind's upgrade tool writes one with layer(…).
				s = sign{kind: uses4, text: inside.text + " " + s.text, at: inside.at}
			} else if file, ok := strings.CutPrefix(inside.text, `@import "`); ok && !isOnWeb(file) && s.text == "layer(" {
				if name := layerOf3(css, end, ")"); name != "" {
					s = sign{kind: stops3, text: "layer(" + name + ") without @tailwind " + name, at: at}
				}
			}
		case ";", "{", "}":
			inside = sign{}
		default:
			s.kind = signs[s.text]
		}
		if s.kind > best.kind {
			best = s
		}
	}
	return best, imports
}

// layerOf3 returns the name of the layer at css[i:] if Tailwind 3 takes it for its
// own. One of the characters in next has to follow: Tailwind 3 leaves lists of
// layers alone, and layers in a layer.
func layerOf3(css string, i int, next string) string {
	name, end := nextToken(css, i)
	if token, _ := nextToken(css, end); strings.Contains(next, token) {
		switch name {
		case "base", "components", "utilities":
			return name
		}
	}
	return ""
}

// isOnWeb reports whether an import has an address, not the name of a file. Both
// versions leave it as it is.
func isOnWeb(name string) bool {
	return strings.Contains(name, ":") || strings.HasPrefix(name, "//")
}

// nextToken returns the first token in css[i:] that is not white space or a
// comment, or "", and where it ends.
func nextToken(css string, i int) (token string, end int) {
	for i < len(css) {
		end := tokenEnd(css, i)
		if token := css[i:end]; strings.TrimSpace(token) != "" && !strings.HasPrefix(token, "/*") {
			return token, end
		}
		i = end
	}
	return "", i
}

// tokenEnd returns where the token at css[i:] ends. That is a comment, a string,
// an escaped character, an address in url(…), a name with the "@" before it and
// the "(" after it, or any other character.
func tokenEnd(css string, i int) int {
	rest := css[i:]
	first := rest[0]
	switch {
	case strings.HasPrefix(rest, "/*"):
		if n := strings.Index(rest[2:], "*/"); n >= 0 {
			return i + n + 4
		}
		return len(css)
	case first == '"' || first == '\'':
		for n := 1; n < len(rest); n++ {
			switch rest[n] {
			case first:
				return i + n + 1
			case '\n': // the string has no end
				return i + n
			case '\\':
				n++
			}
		}
		return len(css)
	case first == '\\':
		return min(i+2, len(css))
	}
	n := 1
	for n < len(rest) && (first == '@' || isNameByte(first)) && isNameByte(rest[n]) {
		n++
	}
	if n < len(rest) && rest[n] == '(' && isNameByte(first) {
		n++
	}
	if rest[:n] == "url(" {
		address := strings.TrimLeft(rest[n:], " \t\r\n\f")
		if address != "" && address[0] != '"' && address[0] != '\'' {
			if end := strings.IndexByte(address, ')'); end >= 0 {
				return len(css) - len(address) + end + 1
			}
		}
	}
	return i + n
}

func isNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
