package go4wind

import (
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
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
	files := versionFiles{deps: deps{}}
	version, reason, missing, err := b.o.version(&files)
	b.versionOf, b.versionErr = files.deps, err
	if err == nil {
		b.res.Version, b.res.VersionReason = version, reason
		if version == b.version {
			if version == 3 {
				b.missing, b.names = missing, nil
				b.addNames(files.names...)
			}
			return nil
		}
	}
	if len(changed) == 0 && last != nil {
		// An import that was missing is there now, or a file was saved just after the look
		for path, s := range b.versionOf {
			if was := last[path]; s.read && (was == nil || was.sum != s.sum) {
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
		b.config, b.cfg, b.cfgPath, b.input, b.names, b.engine, b.unused, b.lost = nil, nil, "", nil, nil, nil, "", nil
		b.find, b.found, b.all, b.files, b.content = nil, nil, false, nil, nil
		b.addNames(files.names...)
	}
	return err
}

// version returns the version of Tailwind CSS that the options ask for, or the
// one that the project is written for, with what tells that. It reads the
// project with files. missing says that a stylesheet which could change the
// answer is not there.
func (o Options) version(files *versionFiles) (version int, reason string, missing bool, err error) {
	switch {
	case o.Version != 0:
		return o.Version, "", false, nil

	case o.hasInput():
		css, err := o.readInput(files.read)
		if err != nil {
			return 0, "", false, err
		}
		files.inGo = o.goFiles(o.inputDir(), files.read)
		s, missing := files.findSign(css, o.inputName(), o.inputDir())
		if version := s.Kind.Version(); version != 0 {
			return version, s.String(), false, nil
		}
		if !o.isForTailwind3() {
			if s.Kind == filekind.Stops3 {
				return 4, s.String(), missing, nil // Tailwind 3 could only stop
			}
			if name := o.packageFor4(files); name != "" {
				return 4, name + " asks for Tailwind 4", missing, nil
			}
		}
		// Tailwind 4 makes no use of a stylesheet that has nothing of it
		if s.Kind == filekind.NoSign && !missing { // no class gets its styles
			return 3, o.inputName() + ` has no @import "tailwindcss" and nothing else of Tailwind`, false, nil
		}
		return 3, "nothing in " + o.inputName() + " is only for Tailwind 4", missing, nil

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
	if o.isForBundler() { // which version 1.0 had only for Tailwind 3
		return 3, "there is no input CSS, and the pipeline is " + string(o.Pipeline), false, nil
	}
	// New projects use it
	return 4, "there is no input CSS and no tailwind.config file", false, nil
}

// packageFor4 returns the name of the first package.json in the project that asks for
// Tailwind CSS, if that is version 4, or else "". One that asks for both says nothing.
func (o Options) packageFor4(files *versionFiles) string {
	for _, dir := range o.configDirs() {
		name := filepath.Join(dir, "package.json")
		text, err := files.read(name)
		if err != nil {
			continue
		}
		if is3, is4 := packageWith3.Match(text), packageWith4.Match(text); is3 || is4 {
			if is3 {
				return ""
			}
			return name
		}
	}
	return ""
}

// isGuess reports whether nothing in the project told version.
func (b *Builder) isGuess() bool { return b.version == 4 && b.o.Version == 0 && !b.o.hasInput() }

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
// replaced the imports. So the packages of the project tell it too. One that asks
// for Tailwind 4 has that also for a stylesheet with `@tailwind base`, which does
// nothing there: many projects are updated only half.
func (o Options) versionOfSheet(css, file string) int {
	if o.Version != 0 {
		return o.Version
	}
	if o.isForTailwind3() {
		return 3
	}
	files, folder := versionFiles{deps: deps{}}, o.Dir
	is3, is4 := false, false
	if text, err := files.read(filepath.Join(o.Dir, "package.json")); err == nil {
		is3, is4 = packageWith3.Match(text), packageWith4.Match(text)
	}
	if is4 && !is3 {
		return 4
	}
	if file != "" {
		folder = filepath.Dir(file)
	}
	files.inGo = o.goFiles(folder, files.read)
	s, _ := files.findSign(css, file, folder)
	if version := s.Kind.Version(); version != 0 {
		return version
	}
	if is3 && !is4 {
		return 3
	}
	if version, ok := jsmodule.New(files.read).Installed(o.Dir, "tailwindcss"); ok {
		if versionBefore4.MatchString(version) {
			return 3
		}
		return 4
	}
	if s.Kind != filekind.Stops3 && (strings.Contains(css, "@config") || o.findConfig(files.read) != "") {
		return 3
	}
	return 4
}

// These match a package.json that asks for Tailwind 3 or older, one that asks for 4,
// and the version of Tailwind 3 or older itself. The name of another package can come
// before the version, as in "npm:@go4wind/tailwindcss@^3.4.19", and can have digits.
var (
	packageWith3   = lazyregexp.New(tailwindIs + `[0-3]\b`)
	packageWith4   = lazyregexp.New(tailwindIs + `([4-9]|\d\d)|"@tailwindcss/(postcss|vite|cli|webpack|turbopack|node)"\s*:`)
	versionBefore4 = lazyregexp.New(`^[0-3]\.`)
)

const tailwindIs = `"tailwindcss"\s*:\s*"(?:npm:@?[^"@]*@|workspace:)?[^"\d:]*`

// versionFiles are the files that tell the version of Tailwind CSS.
type versionFiles struct {
	deps
	names []named  // which the stylesheets among them import
	inGo  *goFiles // finds those that are named by their path in Go
}

// findSign returns the sign that counts in a stylesheet and in those that it
// imports. missing says that one of those is not there. It skips stylesheets
// that d has already.
func (d *versionFiles) findSign(css, file, base string) (best filekind.Sign, missing bool) {
	best, imports := filekind.FindSign(css)
	best.File = file
	for _, name := range imports {
		if best.Kind >= filekind.Loads3 {
			break
		}
		if strings.HasPrefix(name+"/", "tailwindcss/") || strings.HasPrefix(name, "go4wind/") || filekind.IsOnWeb(name) {
			continue
		}
		sheet, n, err := d.inGo.load(name, base)
		if err == nil {
			d.names = append(d.names, n)
			if d.deps[sheet.Path] != nil {
				continue
			}
			err = d.readStylesheet(&sheet, name, base)
		}
		if err != nil {
			missing = true
			continue
		}
		s, more := d.findSign(sheet.Content, sheet.Path, sheet.Base)
		if s.Kind > best.Kind {
			best = s
		}
		missing = missing || more
	}
	return best, missing
}
