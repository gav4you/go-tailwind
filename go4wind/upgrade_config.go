package go4wind

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/edit"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file is about the config of a project that is upgraded: what of it goes into the
// stylesheet, and which files with class names it is for.

// upgradeConfig is a config of the project, or none at all.
type upgradeConfig struct {
	file   string // "" when there is none
	src    string
	user   *tailwind.Obj    // as it is written
	cfg    *tailwind.Config // with all that Tailwind 3 adds
	source upgrade.ConfigSource

	files    []string // of the project, with class names
	names    *tailwind4.Upgrader
	rules    upgrade.Rules
	isMoved  bool // nothing of it is left
	plugins  []upgrade.Plugin
	contents []content3
}

// content3 is a pattern for files with class names.
type content3 struct {
	base, pattern string
	isNegated     bool
}

// configOf finds the config for a stylesheet: the one that it names, or the nearest one above
// it.
func (u *upgrader) configOf(root *upgradeSheet) (*upgradeConfig, error) {
	file := root.ConfigFile()
	if file == "" && u.o.ConfigPath != "" {
		file = u.o.ConfigPath
	}
	if file == "" {
		for dir := filepath.Dir(root.File); within(u.dir, dir); dir = filepath.Dir(dir) {
			if o := (Options{Dir: dir}); file == "" {
				file = o.findConfig(jsmodule.FromDisk)
			}
			if dir == u.dir {
				break
			}
		}
	}
	if file == "" {
		file = u.o.findConfig(jsmodule.FromDisk)
	}
	if file != "" {
		var err error
		if file, err = filepath.Abs(file); err != nil {
			return nil, err
		}
	}
	if c := u.configs[file]; c != nil {
		return c, nil
	}
	c := &upgradeConfig{file: file, user: tailwind.NewObj()}
	o := u.o
	o.ConfigPath = file
	if file != "" {
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return nil, err
		}
		c.src = string(text)
		read := o.ReadConfig
		if read == nil {
			read = tailwind.ReadConfigFile
		}
		if c.user, err = read(file, jsmodule.FromDisk); err != nil {
			return nil, err
		}
		c.source = upgrade.ReadSource(file, c.src)
		u.texts[file] = &UpgradedFile{File: file, Old: c.src, New: c.src}
	}
	var err error
	if c.cfg, _, err = o.readConfig(file, jsmodule.FromDisk); err != nil {
		return nil, err
	}
	u.configs[file] = c
	return c, nil
}

// knownSettings are those of a config that this file does something about.
var knownSettings = strings.Fields(`darkMode content purge theme plugins presets prefix corePlugins future
	experimental mode separator safelist blocklist important variants variantOrder daisyui`)

// prepare finds out what the config is in Tailwind 4.
func (u *upgrader) prepare(root *upgradeSheet) error {
	c := root.config
	if c.names != nil {
		return nil // another stylesheet has the same config
	}
	r := &c.rules
	prefix := c.cfg.Prefix
	if prefix != "" {
		r.Prefix = tailwind4.NewPrefix(prefix)
	}
	if err := u.newNames(c); err != nil {
		return err
	}
	if c.file != "" {
		moved, err := c.names.Config(c.user)
		if err != nil {
			return err
		}
		c.isMoved = u.canMove(c, moved)
		if c.isMoved {
			r.Config = moved
		}
	}
	if err := u.findFiles(c); err != nil {
		return err
	}
	return u.addCompatible(c)
}

// newNames makes what finds the new class names, which knows the theme of the project.
func (u *upgrader) newNames(c *upgradeConfig) error {
	css := `@import "tailwindcss"`
	if c.rules.Prefix != "" {
		css += " prefix(" + c.rules.Prefix + ")"
	}
	css += ";\n"
	if c.file != "" {
		css += "@config \"config\";\n"
	}
	options := u.options(u.dir)
	load := options.LoadModule
	options.LoadModule = func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
		if r.Kind == tailwind4.ConfigModule && r.ID == "config" {
			r.ID = c.file
		}
		return load(r)
	}
	names, err := tailwind4.NewUpgrader(css, options, u.nameOptions(c))
	c.names = names
	return err
}

func (u *upgrader) nameOptions(c *upgradeConfig) tailwind4.UpgradeOptions {
	if u.variables == nil {
		u.variables = map[string]bool{}
		for _, s := range u.order {
			s.Variables(u.variables)
		}
	}
	return tailwind4.UpgradeOptions{Prefix: c.cfg.Prefix, Respell: u.uo.Respell, SetsVariable: func(name string) bool { return u.variables[name] }}
}

// options are those for a stylesheet of the upgraded project in the folder base. It reads
// the new texts of the files.
func (u *upgrader) options(base string) tailwind4.Options {
	load := u.o.LoadModule
	if load == nil {
		load = tailwind4.LoadModule
	}
	return tailwind4.Options{
		Base:       base,
		LoadModule: load,
		LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
			sheet, err := tailwind4.LoadFile(id, base)
			if f := u.texts[sheet.Path]; err == nil && f != nil {
				sheet.Content = f.New
			}
			return sheet, err
		},
	}
}

// canMove is canMigrateConfig: it reports whether all of a config can be in the stylesheet.
func (u *upgrader) canMove(c *upgradeConfig, moved *tailwind4.UpgradedConfig) bool {
	if len(moved.Left) > 0 {
		u.note(c.file, 0, 0, "stays, because a stylesheet can't have %s", enumerate(moved.Left))
		return false
	}
	for name := range c.user.All() {
		if !slices.Contains(knownSettings, name) {
			u.note(c.file, 0, 0, "stays, because of the setting %s, which is not one of Tailwind's", name)
			return false
		}
	}
	plugins, _ := c.user.Get("plugins")
	if list, _ := plugins.([]any); len(list) != len(c.source.Plugins) || slices.ContainsFunc(c.source.Plugins, func(p upgrade.Plugin) bool { return p.IsOther }) {
		u.note(c.file, 0, 0, "stays, because a stylesheet can only have plugins by their name")
		return false
	}
	c.plugins = c.source.Plugins
	return true
}

// addTo adds what a stylesheet has of a config that depends on where the stylesheet is.
func (c *upgradeConfig) addTo(s *upgradeSheet, r *upgrade.Rules) {
	dir := filepath.Dir(s.File)
	if c.file == "" {
		return
	}
	r.ConfigFile = upgrade.Relative(dir, c.file)
	for _, p := range c.plugins {
		r.Plugins = append(r.Plugins, p.Rule(dir, filepath.Dir(c.file), r.Quote))
	}
	for _, source := range c.contents {
		path := upgrade.Relative(dir, filepath.Join(source.base, filepath.FromSlash(source.pattern)))
		text := r.Quote + path + r.Quote
		if source.isNegated {
			text = "not " + text
		}
		r.Sources = append(r.Sources, text)
	}
}

// findFiles finds the files with class names, and which of them Tailwind 4 has to be told of.
func (u *upgrader) findFiles(c *upgradeConfig) (err error) {
	if u.auto == nil {
		if u.auto, err = scans(tailwind4.Source{Base: u.dir, Pattern: "**/*"}); err != nil {
			return err
		}
	}
	patterns := c.cfg.Content
	if u.o.Content != nil {
		patterns = u.o.Content
	}
	var files []string
	if c.file == "" && len(patterns) == 0 {
		files = slices.Collect(maps.Keys(u.auto))
	} else if files, err = tailwind.GlobFiles(u.dir, patterns); err != nil {
		return err
	}
	for _, file := range files {
		file = filepath.Clean(filepath.FromSlash(file))
		if u.isTheirs(file) {
			c.files = append(c.files, file)
		}
	}
	slices.Sort(c.files)

	scanned := maps.Clone(u.auto)
	for _, isNegated := range []bool{false, true} {
		for _, pattern := range patterns {
			text, not := strings.CutPrefix(pattern, "!")
			if not != isNegated {
				continue
			}
			s := content3{base: u.dir, pattern: text, isNegated: not}
			if filepath.IsAbs(filepath.FromSlash(text)) {
				s.pattern = upgrade.Relative(u.dir, filepath.FromSlash(text))
			}
			matched, err := scans(tailwind4.Source{Base: s.base, Pattern: s.pattern})
			if err != nil {
				return err
			}
			isNeeded := false
			for file := range matched {
				isNeeded = isNeeded || scanned[file] == not
				scanned[file] = !not
			}
			if isNeeded {
				c.contents = append(c.contents, s)
			}
		}
	}
	return nil
}

// removeConfigs takes away the configs that are in the stylesheets now.
func (u *upgrader) removeConfigs() {
	for file, c := range u.configs {
		if f := u.texts[file]; f != nil && c.isMoved {
			f.New, f.Removed = "", true
		}
	}
}

// isTheirs reports whether a file is one of the project that people write. Git ignores those
// that a program makes from another one, so a change to them would be lost.
func (u *upgrader) isTheirs(file string) bool {
	top := cmp.Or(edit.RepositoryOf(u.dir), u.dir)
	return within(top, file) && !slices.ContainsFunc(strings.Split(filepath.ToSlash(file[len(top):]), "/"), filekind.IsOthers) && !scanner.IgnoredByGit(file)
}

func (u *upgrader) addCompatible(c *upgradeConfig) error {
	border := "currentColor"
	if colors, ok := c.cfg.Theme.Get("borderColor"); ok {
		if o, ok := colors.(*tailwind.Obj); ok {
			if value, ok := o.Get("DEFAULT"); ok {
				border, _ = value.(string)
			}
		}
	}
	if !strings.EqualFold(border, "currentColor") {
		value := border
		if c.names.Variable("borderColor.DEFAULT") == "" {
			value = "var(--color-gray-200, currentcolor)"
		}
		c.rules.Compatible = append(c.rules.Compatible, strings.Replace(borderRule, "COLOR", cmp.Or(value, "currentcolor"), 1))
	}
	return nil
}

const borderRule = `
/*
  In Tailwind 3 a border without a color was gray, and in Tailwind 4 it has the color of the
  text. This keeps the gray ones. It can go once every border has a color.
*/
@layer base {
  *,
  ::after,
  ::before,
  ::backdrop,
  ::file-selector-button {
    border-color: COLOR;
  }
}`
