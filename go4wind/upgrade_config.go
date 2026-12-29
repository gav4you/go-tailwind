package go4wind

import (
	"cmp"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/edit"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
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
	alone  *tailwind.Config // the same without plugins
	others *tailwind.Config // the same without daisyUI, or nil
	source upgrade.ConfigSource

	before  string   // what Tailwind 3 makes of the stylesheet, or "" when that failed
	files   []string // of the project, with class names
	names   *tailwind4.Upgrader
	rules   upgrade.Rules
	isMoved bool             // nothing of it is left
	plugins []upgrade.Plugin // for the stylesheet
	daisyUI *upgrade.DaisyUI // nil without it
	opacity *upgrade.Opacity
	names4  *tailwind4.Upgrader // names, but for the new stylesheet
	theme   string              // that of a config that stays, as a stylesheet has it
	left    []string            // the settings in it that a stylesheet can't have
	// gradients are those of a config that stays
	gradients []tailwind4.UpgradedGradient
	old       *oldClasses
	contents  []content3
	broken    map[int]bool // plugins that Tailwind 4 can't run
	elements  []fileElements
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
		file = u.calledConfig(root.File)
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
		file = jsmodule.RealPath(file)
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
		if !u.uo.likeTailwind {
			c.user = withPresets(c.user)
		}
		c.source = upgrade.ReadSource(file, c.src)
		u.texts[file] = &UpgradedFile{File: file, Old: c.src, New: c.src}
	}
	var err error
	if c.cfg, _, err = o.readConfig(file, jsmodule.FromDisk); err != nil {
		return nil, err
	}
	alone := c.user.Clone()
	alone.Set("plugins", []any{})
	if c.alone, err = tailwind.ResolveConfigFile(file, alone); err != nil {
		return nil, err
	}
	c.old = newOldClasses(c.cfg)
	if i := slices.IndexFunc(c.source.Plugins, func(p upgrade.Plugin) bool { return p.Name == "daisyui" }); i >= 0 {
		c.others = c.alone
		if plugins := listOf(c.user, "plugins"); len(plugins) == len(c.source.Plugins) && len(plugins) > 1 {
			alone.Set("plugins", slices.Delete(slices.Clone(plugins), i, i+1))
			if c.others, err = tailwind.ResolveConfigFile(file, alone); err != nil {
				return nil, err
			}
		}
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
	if !u.uo.likeTailwind {
		r.Important = c.cfg.Important == true
		if selector, ok := c.cfg.Important.(string); ok && !u.uo.likeTailwind {
			r.ImportantIn = selector
		}
		r.NoPreflight = c.cfg.CorePlugins != nil && !slices.Contains(c.cfg.CorePlugins, "preflight")
	}
	prefix := c.cfg.Prefix
	if prefix != "" {
		r.Prefix = tailwind4.NewPrefix(prefix)
	}
	o := u.o
	o.Version, o.Input, o.ConfigPath, o.NoAutoprefixer = 3, root.File, c.file, true
	if built, err := Build(o); err != nil {
		u.note(root.File, 0, 0, "could not be built with Tailwind 3, so nothing is known about how it looked: %v", err)
	} else {
		c.before = built.CSS
	}
	if err := u.newNames(c); err != nil {
		return err
	}
	if c.file != "" {
		moved, err := c.names.Config(u.configFor4(c, c.user, func(int) bool { return true }))
		if err != nil {
			return err
		}
		c.isMoved = u.canMove(c, moved)
		if !c.isMoved && !u.uo.likeTailwind {
			c.theme, c.left, c.gradients = moved.Theme, moved.Left, moved.Gradients
			// Tailwind 4 has its own line heights for sizes of the config that have none
			for _, m := range noLineHeight.FindAllStringSubmatch(moved.Theme, -1) {
				r.Theme = append(r.Theme, m[0])
			}
		}
		if c.isMoved {
			r.Config = moved
		} else if c.daisyUI != nil || len(c.broken) > 0 {
			// They stop Tailwind 4. The stylesheet has what comes in their place
			f, ok := u.texts[c.file], false
			f.New, ok = upgrade.WithoutPlugins(c.file, f.Old, func(i int, p upgrade.Plugin) bool { return p.Name == "daisyui" || c.broken[i] })
			if !ok {
				u.note(c.file, 0, 0, "has plugins for Tailwind 3, which have to go out of it by hand")
			}
		}
	}
	if err := u.findFiles(c); err != nil {
		return err
	}
	u.addCompatible(c)
	u.replaceLost(c)
	return nil
}

var noLineHeight = lazyregexp.New(`--text-[^\s:]+--line-height: initial;`)

// newNames makes what finds the new class names, which knows the theme of the project. It also
// finds out which plugins work with Tailwind 4.
func (u *upgrader) newNames(c *upgradeConfig) (err error) {
	head := `@import "tailwindcss"`
	if c.rules.Prefix != "" {
		head += " prefix(" + c.rules.Prefix + ")"
	}
	head += ";\n"
	isNamed := len(listOf(c.user, "plugins")) == len(c.source.Plugins)
	hasDaisyUI := c.user.Has("daisyui")
	for _, p := range c.source.Plugins {
		hasDaisyUI = hasDaisyUI || p.Name == "daisyui"
	}
	for _, p := range c.source.Plugins {
		if p.Name != "daisyui" {
			c.plugins = append(c.plugins, p)
		}
	}
	if hasDaisyUI {
		rules := u.daisyUI(c, c.before)
		c.plugins = append(c.plugins, rules...)
		prefix, _ := orDefault(objectOf(c.user, "daisyui"), "prefix", "").(string)
		c.daisyUI = &upgrade.DaisyUI{Prefix: c.cfg.Prefix, Own: prefix, Separator: c.cfg.Separator, Has: c.old.has}
		for _, p := range rules {
			head += p.Rule("", "", `"`) + "\n"
		}
	}
	if c.file == "" {
		c.names, err = tailwind4.NewUpgrader(head, u.options(u.dir), u.nameOptions(c))
		return err
	}

	compile := func(isLeftOut func(i int) bool) (*tailwind4.Upgrader, error) {
		options := u.options(u.dir)
		load := options.LoadModule
		options.LoadModule = func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			if r.Kind != tailwind4.ConfigModule || r.ID != "config" {
				return load(r)
			}
			r.ID = c.file
			m, err := load(r)
			if err == nil {
				m.Config = u.configFor4(c, m.Config, func(i int) bool {
					return isNamed && c.source.Plugins[i].Name == "daisyui" || isLeftOut(i)
				})
			}
			return m, err
		}
		return tailwind4.NewUpgrader(head+"@config \"config\";\n", options, u.nameOptions(c))
	}
	if c.names, err = compile(func(int) bool { return false }); err == nil {
		return nil
	}
	broken := map[int]error{}
	for only := range listOf(c.user, "plugins") {
		if _, err := compile(func(i int) bool { return i != only }); err != nil {
			broken[only] = err
		}
	}
	if len(broken) == 0 {
		return err
	}
	c.broken = map[int]bool{}
	for _, i := range slices.Sorted(maps.Keys(broken)) {
		err := broken[i]
		name := "a plugin of the config"
		if isNamed && c.source.Plugins[i].Name != "" {
			if name = "the plugin " + c.source.Plugins[i].Name; name == "the plugin tailwindcss/plugin" {
				name = "a plugin of the config"
			}
			c.plugins = slices.DeleteFunc(c.plugins, func(p upgrade.Plugin) bool { return p.Name == c.source.Plugins[i].Name })
		}
		if isNamed && c.source.Plugins[i].Name == "daisyui" {
			continue
		}
		c.broken[i] = true
		u.note(c.file, 0, 0, "%s doesn't work with Tailwind 4, so it is left out, and the stylesheet has what the project uses of it: %v", name, err)
	}
	c.names, err = compile(func(i int) bool { return broken[i] != nil })
	return err
}

// read reads a file of the project, as it is after the upgrade.
func (u *upgrader) read(name string) ([]byte, error) {
	if f := u.texts[name]; f != nil && !f.Removed {
		return []byte(f.New), nil
	}
	return jsmodule.FromDisk(name)
}

func objectOf(o *tailwind.Obj, name string) *tailwind.Obj {
	v, _ := o.Get(name)
	if o, _ := v.(*tailwind.Obj); o != nil {
		return o
	}
	return tailwind.NewObj()
}

func listOf(o *tailwind.Obj, name string) []any {
	v, _ := o.Get(name)
	list, _ := v.([]any)
	return list
}

// configFor4 returns a config without some of its plugins and without what Tailwind 3 let
// pass, and Tailwind 4 stops at. Where it has functions, their results in Tailwind 3 are in
// their place: Tailwind 4 calls them with other values.
func (u *upgrader) configFor4(c *upgradeConfig, config *tailwind.Obj, isLeftOut func(i int) bool) *tailwind.Obj {
	o := config.Clone()
	var plugins []any
	for i, p := range listOf(o, "plugins") {
		if _, isText := p.(string); !isText && !isLeftOut(i) {
			plugins = append(plugins, p)
		}
	}
	o.Set("plugins", plugins)
	if o.Has("presets") && len(listOf(o, "presets")) == 0 {
		o.Delete("presets")
	}
	theme := objectOf(o, "theme").Clone()
	if theme.Len() == 0 {
		return o
	}
	o.Set("theme", theme)
	extend := objectOf(theme, "extend").Clone()
	if theme.Has("extend") {
		theme.Set("extend", extend)
	}
	for _, sections := range []*tailwind.Obj{theme, extend} {
		for name, v := range sections.Clone().All() {
			switch v := v.(type) {
			case string, float64, bool, []any:
				sections.Delete(name)
			case *tailwind.Obj:
				if name != "extend" && !u.uo.likeTailwind {
					sections.Set(name, withoutFunctions(v, objectOf(c.alone.Theme, name)))
				}
			default:
				if sections == extend && isText(objectOf(c.alone.Theme, name)) {
					sections.Delete(name)
				} else if old, ok := c.alone.Theme.Get(name); ok && sections == theme && !u.uo.likeTailwind {
					if o, ok := old.(*tailwind.Obj); ok {
						old = withoutFunctions(o, o)
					}
					sections.Set(name, old)
				}
			}
		}
		if container, ok := sections.Get("container"); ok && !u.uo.likeTailwind {
			if o, ok := container.(*tailwind.Obj); ok {
				sections.Set("container", u.containerFor4(c, o))
			}
		}
	}
	if !u.uo.likeTailwind { // what `tailwindcss init --full` writes is what there is anyway
		defaults := tailwind.DefaultTheme()
		for name := range theme.Clone().All() {
			if !extend.Has(name) && name != "extend" && isSame(c.alone.Theme, defaults, name) {
				theme.Delete(name)
			}
		}
	}
	return o
}

// isText reports whether a section of the theme got a text from a function, as in
// `borderColor: ({ theme }) => theme('colors.border')`. Tailwind 3 took that for a list of
// letters, and Tailwind 4 stops.
func isText(section *tailwind.Obj) bool {
	isLetter := false
	for i := 0; ; i++ {
		value, ok := section.Get(strconv.Itoa(i))
		if !ok {
			return isLetter && i > 1
		}
		text, _ := value.(string)
		if utf8.RuneCountInString(text) != 1 {
			return false
		}
		isLetter = isLetter || text < "0" || text > "9"
	}
}

func isSame(a, b *tailwind.Obj, name string) bool {
	x, inA := a.Get(name)
	y, inB := b.Get(name)
	if !inA || !inB {
		return false
	}
	first, err1 := json.Marshal(x)
	second, err2 := json.Marshal(y)
	return err1 == nil && err2 == nil && string(first) == string(second)
}

// withoutFunctions returns values with what Tailwind 3 got from the functions among them. old
// has the same values as they were there.
func withoutFunctions(values, old *tailwind.Obj) *tailwind.Obj {
	out := values.Clone()
	for name, v := range values.All() {
		was, _ := old.Get(name)
		switch v := v.(type) {
		case *tailwind.Obj:
			inner, _ := was.(*tailwind.Obj)
			if inner == nil {
				inner = tailwind.NewObj()
			}
			out.Set(name, withoutFunctions(v, inner))
		case string, float64, bool, nil, []any:
		default:
			if f, ok := was.(tailwind.ColorFunc); ok {
				color, err := f(tailwind.ColorOptions{OpacityValue: "<alpha-value>"})
				if text, ok := color.(string); ok && err == nil {
					was = text
				}
			}
			switch was.(type) {
			case string, float64, []any, *tailwind.Obj:
				out.Set(name, was)
			}
		}
	}
	return out
}

// containerFor4 leaves out the padding for screens that there are not.
func (u *upgrader) containerFor4(c *upgradeConfig, container *tailwind.Obj) *tailwind.Obj {
	padding := objectOf(container, "padding")
	screens := objectOf(c.alone.Theme, "screens")
	if own := objectOf(container, "screens"); own.Len() > 0 {
		screens = own
	}
	kept := padding.Clone()
	for name := range padding.All() {
		if name != "DEFAULT" && !screens.Has(name) {
			kept.Delete(name)
		}
	}
	if kept.Len() == padding.Len() {
		return container
	}
	container = container.Clone()
	container.Set("padding", kept)
	return container
}

func (u *upgrader) nameOptions(c *upgradeConfig) tailwind4.UpgradeOptions {
	if u.variables == nil {
		u.variables = map[string][]string{}
		for _, s := range u.order {
			s.Variables(u.variables)
		}
	}
	sets := func(name string) bool {
		// A script can set one that only the config names
		return len(u.variables[name]) > 0 || strings.Contains(c.src, "var("+name+")") || strings.Contains(c.src, "var("+name+",")
	}
	return tailwind4.UpgradeOptions{Prefix: c.cfg.Prefix, Respell: u.uo.Respell, NewLook: u.uo.NewLook, LikeTailwind: u.uo.likeTailwind, SetsVariable: sets}
}

// options are those for a stylesheet of the upgraded project in the folder base. It reads
// the new texts of the files.
func (u *upgrader) options(base string) tailwind4.Options {
	load := u.o.LoadModule
	if load == nil {
		load = tailwind4.LoadModule
	}
	return tailwind4.Options{
		Base: base,
		LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
			if r.Kind == tailwind4.PluginModule && (r.ID == "daisyui" || r.ID == "daisyui/theme") {
				r.Base = string(filepath.Separator) // the project has the old version installed still
				return tailwind4.LoadModule(r)
			}
			r.ReadFile = u.read
			return load(r)
		},
		LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
			sheet, err := tailwind4.LoadFile(id, base)
			if f := u.texts[sheet.Path]; err == nil && f != nil {
				sheet.Content = f.New
			}
			return sheet, err
		},
	}
}

// plainPlugins are plugins that read nothing of the config that isn't known here.
var plainPlugins = []string{"@tailwindcss/typography", "@tailwindcss/forms", "@tailwindcss/aspect-ratio", "@tailwindcss/container-queries", "@tailwindcss/line-clamp", "daisyui"}

// canMove is canMigrateConfig: it reports whether all of a config can be in the stylesheet.
func (u *upgrader) canMove(c *upgradeConfig, moved *tailwind4.UpgradedConfig) bool {
	plugins := slices.Clone(c.source.Plugins)
	isNamed := len(listOf(c.user, "plugins")) == len(plugins)
	for i := range slices.Backward(plugins) {
		if c.broken[i] && isNamed {
			plugins = slices.Delete(plugins, i, i+1)
		}
	}
	if !isNamed || slices.ContainsFunc(plugins, func(p upgrade.Plugin) bool {
		return p.IsOther || p.IsCalled && !u.uo.likeTailwind && !u.takesOptions(c, p.Name)
	}) {
		u.note(c.file, 0, 0, "stays, and the stylesheet loads it, because a plugin is written in it or has options that a stylesheet can't have")
		return false
	}
	// Anything else is for a plugin, or for nothing
	var others []string
	for name := range c.user.All() {
		if !slices.Contains(knownSettings, name) {
			others = append(others, name)
		}
	}
	others = append(others, moved.Left...)
	if len(listOf(c.user, "presets")) > 0 {
		u.note(c.file, 0, 0, "stays, and the stylesheet loads it, because it has presets that a stylesheet can't have")
		return false
	}
	if len(others) == 0 {
		return true
	}
	hasTypography := slices.ContainsFunc(plugins, func(p upgrade.Plugin) bool { return p.Name == "@tailwindcss/typography" })
	isRead := slices.ContainsFunc(plugins, func(p upgrade.Plugin) bool { return !slices.Contains(plainPlugins, p.Name) })
	if isRead || hasTypography && slices.Contains(others, "theme.typography") {
		u.note(c.file, 0, 0, "stays, and the stylesheet loads it, because a stylesheet can't have %s", enumerate(others))
		return false
	}
	if u.uo.likeTailwind {
		return false
	}
	u.note(c.file, 0, 0, "has %s, which nothing reads, so it is left out", enumerate(others))
	return true
}

// takesOptions reports whether `@plugin` can call a plugin, which needs one that is made with
// plugin.withOptions.
func (u *upgrader) takesOptions(c *upgradeConfig, name string) bool {
	m, err := u.options(u.dir).LoadModule(tailwind4.ModuleRequest{Kind: tailwind4.PluginModule, ID: name, Base: filepath.Dir(c.file)})
	return err != nil || m.PluginWithOptions != nil
}

// addConfig adds what a stylesheet has of a config that depends on where the stylesheet is.
func (u *upgrader) addConfig(c *upgradeConfig, s *upgradeSheet, r *upgrade.Rules) {
	dir := filepath.Dir(s.File)
	if c.file == "" {
		return
	}
	r.ConfigFile = upgrade.Relative(dir, c.file)
	for _, p := range c.plugins {
		if !c.isMoved && !strings.HasPrefix(p.Name, "daisyui") || p.Name == "" {
			continue
		}
		r.Plugins = append(r.Plugins, p.Rule(dir, filepath.Dir(c.file), r.Quote))
	}
	if !u.uo.likeTailwind {
		r.Inlined = append(r.Inlined, u.inlined(c, r.Quote)...)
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
	if err := u.readFiles(c); err != nil {
		return err
	}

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
				u.note(c.file, 0, 0, "has a pattern in its content that Tailwind 4 can't read: %v", err)
				continue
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

// readFiles reads the files with class names, and leaves out those that are something else.
func (u *upgrader) readFiles(c *upgradeConfig) error {
	kept := c.files[:0]
	for _, file := range c.files {
		if u.texts[file] == nil {
			if filekind.IsStylesheet(file) {
				continue
			}
			b, err := jsmodule.FromDisk(file)
			if err != nil {
				return err
			}
			if filekind.Skip(file, b) || !utf8.Valid(b) {
				continue
			}
			u.texts[file] = &UpgradedFile{File: file, Old: string(b), New: string(b)}
			u.changedFiles = append(u.changedFiles, file)
		} else if !slices.Contains(u.changedFiles, file) {
			continue // a stylesheet or a config
		}
		kept = append(kept, file)
	}
	c.files = kept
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

// ruledClasses returns the classes that a stylesheet has rules for.
func ruledClasses(css string) map[string]bool {
	names := map[string]bool{}
	if css != "" {
		upgrade.Parse("", css).Classes(names)
	}
	return names
}
