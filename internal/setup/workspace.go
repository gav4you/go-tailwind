package setup

import (
	"cmp"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds the front ends for the configs and stylesheets of a repository. It can
// have several packages, as a workspace of npm or pnpm has: apps, and libraries with a
// config for PostCSS or a stylesheet that the apps share.

// packageJSON is what a package.json says of that.
type packageJSON struct {
	Name                          string
	Workspaces                    json.RawMessage
	Scripts                       map[string]string
	Dependencies, DevDependencies map[string]string
}

var (
	// toolRe is for the packages that build stylesheets with the config for PostCSS, and
	// runsToolRe for the scripts that run them.
	toolRe     = lazyregexp.New(`^(?:vite|next|nuxt|astro|webpack|parcel|rollup|tsup|gatsby|vitepress|vinxi|waku|wxt|plasmo|extension|expo|electron-vite|laravel-mix|postcss-cli|postcss-loader|gulp-postcss|esbuild-postcss|@rspack/core|@rsbuild/core|@rslib/core|@rspress/core|@modern-js/app-tools|@farmfe/core|@docusaurus/core|@sveltejs/kit|@remix-run/dev|@react-router/dev|@vue/cli-service|@quasar/app-\w+|@wordpress/scripts|@angular/build|@angular-devkit/build-angular|@craco/craco)$`)
	runsToolRe = lazyregexp.New(`(?:^|[\s/;&|"'])(?:vite|next|nuxt|astro|webpack|parcel|rollup|tsup|gatsby|vitepress|vinxi|waku|wxt|plasmo|expo|electron-vite|postcss|rspack|rsbuild|rslib|rspress|docusaurus|react-router|vue-cli-service|quasar|wp-scripts|ng|craco)(?:$|[\s;&|"'])`)
	// commandRe is for the scripts that run Tailwind's own command, or react-scripts, where
	// the package tailwindcss is fixed. Many projects with one of them have a config for
	// PostCSS that nothing reads.
	commandRe = lazyregexp.New(`\b(?:tailwindcss|@tailwindcss/cli)(?:@[\w.^~-]+)?\s.*?-(?:i|o|-input|-output)\b|^react-scripts\s+build\b`)

	tailwindRe = lazyregexp.New(`^(?:tailwindcss|@tailwindcss/\w+)$`)
	nativeRe   = lazyregexp.New(`^(?:nativewind|uniwind)$`) // make styles for React Native
	importRe   = lazyregexp.New(`\b(?:from|(?:require|import)\()\s*["']([^"']+)["']`)
)

// packageIn returns the package.json of a folder, or nil if there is none.
func (p *project) packageIn(folder string) *packageJSON {
	pkg, isKnown := p.packages[folder]
	if !isKnown {
		if text, err := jsmodule.FromDisk(filepath.Join(folder, "package.json")); err == nil {
			pkg = new(packageJSON)
			json.Unmarshal(text, pkg) // without what is not as npm wants it
		}
		p.packages[folder] = pkg
	}
	return pkg
}

// has reports whether a package names one of these packages.
func (pkg *packageJSON) has(fits func(name string) bool) bool {
	return pkg != nil && (slices.ContainsFunc(slices.Collect(maps.Keys(pkg.Dependencies)), fits) ||
		slices.ContainsFunc(slices.Collect(maps.Keys(pkg.DevDependencies)), fits))
}

func (pkg *packageJSON) needs(name string) bool {
	return name != "" && pkg != nil && (pkg.Dependencies[name] != "" || pkg.DevDependencies[name] != "")
}

// reach returns the folders of the packages of the project that a package needs, maybe by
// way of others.
func (p *project) reach(folder string) map[string]bool {
	if folders, isKnown := p.reached[folder]; isKnown {
		return folders
	}
	if p.named == nil {
		p.named = map[string][]string{}
		for folder, pkg := range p.packages {
			if pkg != nil {
				p.named[pkg.Name] = append(p.named[pkg.Name], folder)
			}
		}
	}
	folders, next := map[string]bool{}, []string{folder}
	for len(next) > 0 {
		pkg := p.packageIn(next[0])
		next = next[1:]
		pkg.has(func(name string) bool {
			for _, other := range p.named[name] {
				if !folders[other] {
					folders[other] = true
					next = append(next, other)
				}
			}
			return false
		})
	}
	p.reached[folder] = folders
	return folders
}

// runs reports whether a script of the package matches.
func (pkg *packageJSON) runs(re *lazyregexp.Regexp) bool {
	return pkg != nil && slices.ContainsFunc(slices.Collect(maps.Values(pkg.Scripts)), re.MatchString)
}

// hasTool reports whether a package has a tool that reads a config for PostCSS.
func (pkg *packageJSON) hasTool() bool {
	return !pkg.runs(commandRe) && (pkg.has(toolRe.MatchString) || pkg.runs(runsToolRe))
}

// workspace returns the folder of the workspace that the project is a package of, and that
// of the package as one gets there from it. Both are "" if there is none.
func (p *project) workspace() (top, folder string) {
	dir, err := filepath.Abs(p.dir)
	if err != nil || p.packageIn(p.dir) == nil {
		return "", ""
	}
	top = p.dir
	for at := filepath.Dir(dir); at != dir; at = filepath.Dir(at) {
		top = filepath.Join(top, "..")
		if pkg := p.packageIn(at); exists(filepath.Join(at, "pnpm-workspace.yaml")) || pkg != nil && len(pkg.Workspaces) > 0 {
			rel, _ := filepath.Rel(at, dir)
			return top, filepath.Join(top, rel)
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	return "", ""
}

// lookAbove looks in the whole workspace for the build of a package, whose stylesheet or
// config can be in another one.
func (p *project) lookAbove() error {
	top, folder := p.workspace()
	if top == "" || len(p.byNode) > 0 || len(p.pages) > 0 {
		return nil
	}
	whole, err := look(top)
	if err != nil {
		return err
	}
	isApp := whole.packageIn(folder).hasTool()
	if isApp {
		whole.builds = slices.DeleteFunc(whole.builds, func(b *NodeBuild) bool { return !slices.Contains(b.users, folder) })
		for _, b := range whole.builds {
			b.runIn(folder)
		}
	}
	for version, files := range whole.inputs {
		whole.inputs[version] = slices.DeleteFunc(files, func(file string) bool {
			return !isIn(file, folder) && !(isApp && whole.isFor(file, folder))
		})
	}
	whole.findNodeBuilds()
	if len(whole.byNode) == 0 {
		return nil
	}
	here := func(path *string) { // for the files of the package
		if rel, err := filepath.Rel(folder, *path); err == nil && (*path == folder || isIn(*path, folder)) {
			*path = filepath.Join(p.dir, rel)
		}
	}
	for _, files := range whole.inputs {
		for i := range files {
			here(&files[i])
		}
	}
	for _, b := range whole.byNode {
		here(&b.Folder)
		here(&b.Stylesheet)
		here(&b.Config)
		here(&b.Plugin)
	}
	p.inputs, p.builds, p.byNode, p.templates = whole.inputs, whole.byNode, whole.byNode, nil
	return nil
}

// A frontEnd is a package with a tool that reads a config for PostCSS.
type frontEnd struct {
	folder, config string
	imports        []string // of the config
}

// findUsers finds the front ends that take the configs, and leaves out what none takes.
func (p *project) findUsers() {
	var fronts []frontEnd
	for _, folder := range slices.Sorted(maps.Keys(p.packages)) {
		if !p.packages[folder].hasTool() {
			continue
		}
		at := folder // or one above it, where the tools look too
		for p.postCSS[at] == "" && isIn(at, p.dir) {
			at = filepath.Dir(at)
		}
		if config := p.postCSS[at]; config != "" {
			f := frontEnd{folder: folder, config: config}
			if text, err := jsmodule.FromDisk(config); err == nil {
				for _, m := range importRe.FindAllStringSubmatch(string(text), -1) {
					f.imports = append(f.imports, m[1])
				}
			}
			fronts = append(fronts, f)
		}
	}
	p.builds = slices.DeleteFunc(p.builds, func(b *NodeBuild) bool {
		b.users = []string{b.Folder}
		if b.isInPostCSS() == 0 {
			return b.Option == "-postcss-plugin" && p.packageIn(b.Folder).runs(commandRe)
		}
		if b.users = p.usersOf(b, fronts); len(b.users) > 0 {
			b.runIn(b.users[0])
		}
		return len(b.users) == 0
	})

	// If a front end names Tailwind in two configs, that of its tool comes first. Vite runs
	// its own plugins before PostCSS, and reads no config for PostCSS if its own has plugins
	// for that.
	first := map[string]int{} // of the configs of a front end
	for i, b := range slices.Backward(p.builds) {
		first[b.Folder] = i
	}
	slices.SortStableFunc(p.builds, func(a, b *NodeBuild) int {
		return cmp.Or(first[a.Folder]-first[b.Folder], a.isInPostCSS()-b.isInPostCSS())
	})
}

// runIn makes a build that of another front end that takes its config.
func (b *NodeBuild) runIn(folder string) {
	if users := b.users; b.Folder != folder {
		*b = *readNodeBuild(b.Config, folder)
		b.users = users
	}
}

// usersOf returns the folders of the front ends that take a config for PostCSS.
func (p *project) usersOf(b *NodeBuild, fronts []frontEnd) []string {
	own := p.packageIn(b.Folder)
	var by, below []string
	for _, f := range fronts {
		switch {
		case f.config == b.Config && f.folder != b.Folder && p.usesTailwind(f.folder):
			below = append(below, f.folder)
		case f.config != b.Config && f.takes(b, own):
			by = append(by, f.folder)
		}
	}
	switch {
	case len(by) > 0:
		return by
	case own.hasTool() && (len(below) == 0 || own.runs(runsToolRe)):
		return []string{b.Folder}
	case own == nil || own.runs(commandRe) || own.needs("react-scripts"):
		return nil
	case len(below) > 0:
		return below
	}
	// It can also be the config of an app whose tool is in the package.json above. A
	// library is what others need.
	for _, other := range p.packages {
		if other.needs(own.Name) {
			return nil
		}
	}
	at, err := filepath.Abs(b.Folder)
	for err == nil && at != filepath.Dir(at) {
		if at = filepath.Dir(at); p.packageIn(at).hasTool() {
			return []string{b.Folder}
		}
	}
	return nil
}

// takes reports whether the config of a front end loads that of a build, such as
//
//	export { default } from '@workspace/ui/postcss.config'
//
// The package.json is that of the build's config.
func (f frontEnd) takes(b *NodeBuild, pkg *packageJSON) bool {
	return slices.ContainsFunc(f.imports, func(name string) bool {
		if strings.HasPrefix(name, ".") {
			file := filepath.Join(filepath.Dir(f.config), filepath.FromSlash(name))
			return file == b.Config || file == strings.TrimSuffix(b.Config, filepath.Ext(b.Config))
		}
		return pkg != nil && pkg.Name != "" && strings.HasPrefix(name+"/", pkg.Name+"/")
	})
}

// usesTailwind reports whether a front end has a package of Tailwind or a stylesheet
// that loads it.
func (p *project) usesTailwind(folder string) bool {
	return p.packageIn(folder).has(tailwindRe.MatchString) || slices.ContainsFunc(slices.Concat(p.inputs[3], p.inputs[4]), func(file string) bool {
		return p.isFor(file, folder)
	})
}

// isFor reports whether a file is in a front end or in a package that this needs.
func (p *project) isFor(file, folder string) bool {
	return isIn(file, folder) || p.reach(folder)[packageOf(filepath.Dir(file))]
}

// nodeBuildOf returns the build that makes a stylesheet: the one whose config or front end
// is in the nearest folder above, and if there are two, that for its version of Tailwind
// CSS. If there is none, it is that of a front end that needs the package with the
// stylesheet. It returns nil if there is none either.
func (p *project) nodeBuildOf(stylesheet string, version int) *NodeBuild {
	var (
		best   *NodeBuild
		in     string
		isNext bool // whether the config is in that folder
	)
	for _, b := range p.builds {
		for _, folder := range append([]string{filepath.Dir(b.Config)}, b.users...) {
			next := folder == filepath.Dir(b.Config)
			switch {
			case !isIn(stylesheet, folder):
			case best == nil, isIn(folder, in), folder == in && next && !isNext,
				folder == in && next == isNext && b.version == version && best.version != version:
				best, in, isNext = b, folder, next
			}
		}
	}
	if best == nil {
		for _, b := range p.builds {
			if (best == nil || b.version == version && best.version != version) && slices.ContainsFunc(b.users, func(folder string) bool { return p.isFor(stylesheet, folder) }) {
				best = b
			}
		}
	}
	if best == nil {
		return nil
	}
	b := *best
	b.Stylesheet = stylesheet
	return &b
}
