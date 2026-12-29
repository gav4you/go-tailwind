package go4wind

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file is about the other files of a project that have to do with Tailwind: package.json,
// the config of PostCSS, and commands in a Makefile, a Dockerfile and the like.

// otherFiles are those files, by their absolute paths.
type otherFiles struct {
	packages, postCSS, commands []string
	calls                       []call
	isKnown                     bool // they were looked for
}

// call is a command that runs Tailwind's program.
type call struct {
	upgrade.Command
	file string
}

// maxCommands is how long a file with commands can be. Longer ones are something else.
const maxCommands = 1 << 20

// findOthers finds the files. Nothing is changed yet.
func (u *upgrader) findOthers() error {
	if u.others.isKnown {
		return nil
	}
	u.others.isKnown = true
	add := func(file string, copied bool) {
		file, err := filepath.Abs(file)
		if err != nil || copied || slices.Contains(u.others.commands, file) || slices.Contains(u.others.postCSS, file) {
			return
		}
		name := filepath.Base(file)
		isPostCSS := strings.HasPrefix(name, "postcss.config.") || strings.HasPrefix(name, ".postcssrc") || strings.HasPrefix(name, "vite.config.")
		if !isPostCSS && !upgrade.HasCommands(file) {
			return
		}
		if info, err := os.Stat(file); err != nil || info.Size() > maxCommands || !u.isTheirs(file) {
			return
		}
		if isPostCSS {
			u.others.postCSS = append(u.others.postCSS, file)
			return
		}
		if name == "package.json" {
			u.others.packages = append(u.others.packages, file)
		}
		u.others.commands = append(u.others.commands, file)
	}
	if err := u.o.walk(add); err != nil {
		return err
	}
	workflows, _ := filepath.Glob(filepath.Join(u.dir, ".github", "workflows", "*.y*ml"))
	for _, file := range workflows {
		add(file, false)
	}
	files := u.others.commands
	u.others.commands = nil
	for _, file := range files {
		b, err := jsmodule.FromDisk(file)
		if err != nil {
			return err
		}
		if !bytes.Contains(bytes.ToLower(b), []byte("tailwind")) {
			continue
		}
		u.others.commands = append(u.others.commands, file)
		for _, cmd := range upgrade.UpgradeCommands(file, string(b), tailwind4.Version, func(upgrade.Command) bool { return false }).Found {
			u.others.calls = append(u.others.calls, call{cmd, file})
		}
	}
	return nil
}

// named finds the file that a command names, seen from the folder of the file with the command or
// from one above it.
func (u *upgrader) fileOf(from, name string) string {
	if name == "" || strings.ContainsAny(name, "$%{") {
		return ""
	}
	for dir := filepath.Dir(from); within(u.dir, dir); dir = filepath.Dir(dir) {
		if file := filepath.Join(dir, filepath.FromSlash(name)); isFile(file) {
			return jsmodule.RealPath(file)
		}
		if dir == u.dir {
			break
		}
	}
	return ""
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

// calledConfig returns the config that a command names for a stylesheet, or "".
func (u *upgrader) calledConfig(sheet string) string {
	for _, c := range u.others.calls {
		if c.Config != "" && u.fileOf(c.file, c.Input) == sheet {
			if file := u.fileOf(c.file, c.Config); file != "" {
				return file
			}
		}
	}
	return ""
}

// text returns a file as it is after the upgrade so far.
func (u *upgrader) text(file string) (*UpgradedFile, error) {
	f := u.texts[file]
	if f == nil {
		b, err := jsmodule.FromDisk(file)
		if err != nil {
			return nil, err
		}
		f = &UpgradedFile{File: file, Old: string(b), New: string(b)}
		u.texts[file] = f
	}
	if !slices.Contains(u.changedOthers, file) && !slices.Contains(u.changedFiles, file) {
		u.changedOthers = append(u.changedOthers, file)
	}
	return f, nil
}

// upgradeOthers changes these files.
func (u *upgrader) upgradeOthers() error {
	noteAt := func(file, text string, notes []upgrade.Note) {
		for _, n := range notes {
			line, column := position(text, n.Pos)
			u.note(file, line, column, "%s", n.Message)
		}
	}
	added := map[string][]string{} // by the folder of the package.json
	removed := map[string][]string{}
	for _, file := range u.others.postCSS {
		b, err := jsmodule.FromDisk(file)
		if err != nil {
			return err
		}
		p, ok := upgrade.PostCSSConfig(file, string(b))
		if !ok {
			continue
		}
		f, err := u.text(file)
		if err != nil {
			return err
		}
		f.New = p.Text
		noteAt(file, p.Text, p.Notes)
		pkg := u.packageFor(file)
		added[pkg] = append(added[pkg], p.Added...)
		removed[pkg] = append(removed[pkg], p.Removed...)
	}
	for _, file := range u.others.packages {
		b, err := jsmodule.FromDisk(file)
		if err != nil {
			return err
		}
		p, ok := upgrade.PostCSSConfig(file, string(b))
		if ok {
			f, err := u.text(file)
			if err != nil {
				return err
			}
			f.New = p.Text
			added[file] = append(added[file], p.Added...)
			removed[file] = append(removed[file], p.Removed...)
		}
	}
	for _, file := range u.others.commands {
		if err := u.upgradeCommands(file, noteAt); err != nil {
			return err
		}
	}
	for _, c := range u.others.calls {
		if c.IsNpm && u.isOurs(c.file, c.Command) {
			pkg := u.packageFor(c.file)
			added[pkg] = append(added[pkg], "@tailwindcss/cli")
		}
	}
	isInstalled := false
	for _, file := range u.others.packages {
		f, err := u.text(file)
		if err != nil {
			return err
		}
		pkg := upgrade.Package{
			Versions: map[string]string{"daisyui": tailwind4.DaisyUIVersion, "prettier-plugin-tailwindcss": prettierPlugin},
			Tailwind: tailwind4.Version,
			Added:    added[file],
			Removed:  removed[file],
		}
		text, ok := pkg.Upgrade(f.New)
		if ok && text != f.New {
			f.New = text
			isInstalled = true
		}
	}
	if isInstalled {
		u.note("", 0, 0, "Run %s afterwards, which gets the packages for Tailwind 4", u.installer())
	}
	u.findConfigNames()
	return nil
}

// prettierPlugin is the version of Prettier's plugin for Tailwind that knows version 4 well.
const prettierPlugin = "0.7.0"

func (u *upgrader) upgradeCommands(file string, noteAt func(file, text string, notes []upgrade.Note)) error {
	f, err := u.text(file)
	if err != nil {
		return err
	}
	if filekind.Skip(file, []byte(f.Old)) {
		return nil
	}
	c := upgrade.UpgradeCommands(file, f.New, tailwind4.Version, func(cmd upgrade.Command) bool { return u.isOurs(file, cmd) })
	noteAt(file, f.New, c.Notes)
	f.New = c.Text
	return nil
}

// isOurs reports whether a command is for a stylesheet that is upgraded, or doesn't say.
func (u *upgrader) isOurs(file string, cmd upgrade.Command) bool {
	input := u.fileOf(file, cmd.Input)
	s := u.sheets[input]
	return input == "" || s != nil && s.root != nil
}

// packageFor returns the package.json for a file, or "".
func (u *upgrader) packageFor(file string) string {
	for dir := filepath.Dir(file); within(u.dir, dir); dir = filepath.Dir(dir) {
		if name := filepath.Join(dir, "package.json"); slices.Contains(u.others.packages, name) {
			return name
		}
		if dir == u.dir {
			break
		}
	}
	if len(u.others.packages) == 1 {
		return u.others.packages[0]
	}
	return ""
}

// installer returns the command that gets the packages of the project.
func (u *upgrader) installer() string {
	for _, l := range []struct{ file, command string }{
		{"bun.lockb", "bun install"}, {"bun.lock", "bun install"}, {"pnpm-lock.yaml", "pnpm install"}, {"yarn.lock", "yarn install"},
	} {
		if slices.ContainsFunc(u.others.packages, func(file string) bool { return isFile(filepath.Join(filepath.Dir(file), l.file)) }) {
			return l.command
		}
	}
	return "npm install"
}

// findConfigNames notes where a config that is gone is still named.
func (u *upgrader) findConfigNames() {
	for file, c := range u.configs {
		if !c.isMoved {
			continue
		}
		name := regexp.MustCompile(`(?:^|[^\w-])(` + regexp.QuoteMeta(filepath.Base(file)) + `)\b`)
		for _, other := range slices.Concat(u.others.commands, u.others.postCSS) {
			f := u.texts[other]
			if f == nil || strings.EqualFold(filepath.Ext(other), ".md") || scanner.IgnoredByGit(other) {
				continue
			}
			count := 0
			for _, m := range name.FindAllStringSubmatchIndex(f.New, -1) {
				line, column := position(f.New, m[2])
				if text := lineAt(f.New, m[2]); isCommentLine(text) {
					continue
				}
				if count++; count > 3 {
					break
				}
				u.note(other, line, column, "names %s, which is not there any more", filepath.Base(file))
			}
		}
	}
}

func lineAt(text string, at int) string {
	line, _, _ := strings.Cut(text[strings.LastIndexByte(text[:at], '\n')+1:], "\n")
	return strings.TrimSpace(line)
}

func isCommentLine(line string) bool {
	return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") && !strings.HasPrefix(line, "//go:")
}
