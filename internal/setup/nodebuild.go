package setup

import (
	"bytes"
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file is about front ends whose stylesheet comes from Vite, Next.js, webpack or
// another tool that runs in Node, or from Bun's bundler. A package of Tailwind makes it
// there, which the config of that tool or of PostCSS names. A file that this command
// writes can take the place of the package.

// NodeBuild is the build of such a front end.
type NodeBuild struct {
	Folder     string   // that of the front end
	Stylesheet string   // which it makes, or "" if that is not known
	Config     string   // the file that names the package
	Package    string   // of Tailwind, or "" if Plugin has its place already
	Option     string   // the one that writes Plugin
	Plugin     string   // the file that takes the place of the package
	Changes    []Change // the lines of Config that name the package, or nil if they don't tell all

	// Also are other files that name the package for Plugin, such as Bun's build.ts when
	// Config is bunfig.toml.
	Also []*NodeBuild

	// Idle is the config for PostCSS of the same front end, if it names a package of Tailwind
	// although Vite's config has one. Vite's plugin runs first, so that gets finished CSS.
	Idle *NodeBuild

	version int      // of Tailwind CSS, 0 for both
	users   []string // the folders of all front ends that take Config, Folder first
}

// Change is a line of a file and what it should be.
type Change struct{ Old, New string }

// nodePackages are the packages that bring Tailwind into tools that run in Node or Bun.
var nodePackages = map[string]NodeBuild{
	"tailwindcss":                 {version: 3, Option: "-postcss-plugin", Plugin: "go4wind.cjs"},
	"@tailwindcss/postcss":        {version: 4, Option: "-postcss-plugin", Plugin: "go4wind.cjs"},
	"@tailwindcss/vite":           {version: 4, Option: "-vite-plugin", Plugin: "go4wind"},
	"@tailwindcss/webpack":        {version: 4, Option: "-webpack-loader", Plugin: "go4wind-loader.cjs"},
	"@tailwindcss/turbopack":      {version: 4, Option: "-webpack-loader", Plugin: "go4wind-loader.cjs"},
	"@rsbuild/plugin-tailwindcss": {version: 4, Option: "-webpack-loader", Plugin: "go4wind-loader.cjs"},
	bunPackage:                    {version: 4, Option: "-bun-plugin", Plugin: "go4wind-tailwind"},
	nuxtModule:                    {Option: "-postcss-plugin", Plugin: "go4wind.cjs"},
}

// nuxtModule adds a stylesheet and patterns for the files to look for classes in, too.
const nuxtModule = "@nuxtjs/tailwindcss"

// bunPackage has no config of its own. bunfig.toml names it for Bun's development server,
// and a script for a build.
const bunPackage = "bun-plugin-tailwind"

var (
	toolConfigRe = lazyregexp.New(`^(?:[\w.-]+\.)?config\.[cm]?[jt]s$|^\.postcssrc(?:\.(?:json|[cm]?[jt]s))?$|^webpack\.mix\.[cm]?js$`)
	forDocusRe   = lazyregexp.New(`^[\w.-]*(?:tailwind|postcss)[\w.-]*\.[cm]?[jt]s$`) // a plugin of the project
	forBunRe     = lazyregexp.New(`^bunfig\.toml$|^[\w.-]*(?:build|bundle)[\w.-]*\.[cm]?[jt]s$`)
	postCSSRe    = lazyregexp.New(`^(?:postcss\.config|\.postcssrc)`)
	ignoredRe    = lazyregexp.New(`^(?://|#|/?\*|import type\b)`)
	namedRe      = lazyregexp.New(`"(?:@tailwindcss/(?:vite|postcss|webpack|turbopack)|(?:@rsbuild/plugin-|@nuxtjs/)?tailwindcss|bun-plugin-tailwind)"|'(?:@tailwindcss/(?:vite|postcss|webpack|turbopack)|(?:@rsbuild/plugin-|@nuxtjs/)?tailwindcss|bun-plugin-tailwind)'`)
	optionRe     = lazyregexp.New(`\bpostcss\s*:`)
	keyRe        = lazyregexp.New(`(?:^|[\s{,])(tailwindcss)\s*:`)
	namesFileRe  = lazyregexp.New(`\b(?:from|import|(?:require|import|resolve)\()\s*$`)
	inListRe     = lazyregexp.New(`(?:^|[\[{,]|\bpush\()\s*$`)
	ownRe        = lazyregexp.New(`["'/](go4wind(?:-loader|-tailwind)?(?:\.[cm]?[jt]s)?|go4wind/(?:vite|postcss|webpack|bun-tailwind|esbuild))["']`)

	nodeStageRe = lazyregexp.New(`(?im)^\s*FROM\s+(?:--\S+\s+)*\S*(?:node|\bbun\b)`) // in a Dockerfile
)

// readNodeBuild returns the build that a config is for, or nil. The folder is that of the
// front end, or "" for the one with the config.
func readNodeBuild(config, folder string) *NodeBuild {
	name := filepath.Base(config)
	isConfig, isForBun := toolConfigRe.MatchString(name), forBunRe.MatchString(name)
	if !isConfig && !isForBun && !forDocusRe.MatchString(name) || strings.HasPrefix(name, "tailwind.") {
		return nil
	}
	content, err := jsmodule.FromDisk(config)
	text := string(content)
	isPostCSS := postCSSRe.MatchString(name)
	isJSON := isPostCSS && strings.HasPrefix(strings.TrimSpace(text), "{")
	isForBun = isForBun && (strings.Contains(text, bunPackage) || strings.Contains(text, nodePackages[bunPackage].Plugin))
	if err != nil || name == ".postcssrc" && !isJSON || !isConfig && !isForBun && !strings.Contains(text, "configurePostCss") {
		return nil
	}
	var b *NodeBuild
	option := -1 // how far Nuxt's option postcss is indented, in the lines that belong to it
	for line := range strings.Lines(text) {
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if line = strings.TrimSpace(line); line == "" || ignoredRe.MatchString(line) {
			continue
		}
		if optionRe.MatchString(line) {
			option = indent
		} else if indent <= option {
			option = -1
		}
		isPostCSS = isPostCSS || strings.Contains(line, "postcssOptions") // of webpack's loader
		hasPlugins := isPostCSS || option >= 0
		at := namedRe.FindStringIndex(line)
		if at == nil && hasPlugins && !isJSON {
			if m := keyRe.FindStringSubmatchIndex(line); m != nil {
				at = m[2:4]
			}
		}
		if at == nil {
			if m := ownRe.FindStringSubmatch(line); b == nil && m != nil {
				return ownNodeBuild(config, folder, m[1], hasPlugins)
			}
			continue
		}
		before, named, after := line[:at[0]], line[at[0]:at[1]], line[at[1]:]
		found := strings.Trim(named, `"'`)
		if found == nuxtModule {
			return newNodeBuild(config, folder, found)
		}
		isLoaded := namesFileRe.MatchString(before) || filepath.Ext(name) == ".toml" && inListRe.MatchString(before)
		isLoader := nodePackages[found].Option == "-webpack-loader"
		if b != nil && b.Package != found || !isLoaded && !isLoader && !(hasPlugins && inListRe.MatchString(before)) {
			continue // for example a list of the packages that go into one file
		}
		if b == nil {
			b = newNodeBuild(config, folder, found)
		}
		quote := "'"
		if named != found {
			quote = named[:1]
		}
		isKey := strings.HasPrefix(strings.TrimSpace(after), ":")
		if isJSON || isLoaded || isLoader {
			named = quote + b.pathFrom(filepath.Dir(config)) + quote
		} else { // PostCSS would look for a path in node_modules
			named = "process.cwd() + '/" + strings.TrimPrefix(b.pathFrom(b.Folder), "./") + "'"
			if isKey {
				named = "[" + named + "]"
			}
		}
		b.Changes = append(b.Changes, Change{line, before + named + after})
	}
	return b
}

func newNodeBuild(config, folder, name string) *NodeBuild {
	b := nodePackages[name]
	dir, ext := filepath.Dir(config), filepath.Ext(config)
	b.Folder, b.Config, b.Package = cmp.Or(folder, packageOf(dir)), config, name
	if b.Option != "-vite-plugin" {
		dir = packageOf(dir) // where the build runs, or next to a config that front ends share
	}
	switch {
	case filepath.Ext(b.Plugin) != "":
	case ext == ".ts", ext == ".mts", ext == ".cts", name == bunPackage && exists(filepath.Join(dir, "tsconfig.json")):
		b.Plugin += ".ts"
	case ext == ".mjs":
		b.Plugin += ".mjs"
	default:
		b.Plugin += ".js"
	}
	b.Plugin = filepath.Join(dir, b.Plugin)
	return &b
}

// ownNodeBuild returns a build that has a file of this command already, or its package.
func ownNodeBuild(config, folder, name string, isPostCSS bool) *NodeBuild {
	dir := filepath.Dir(config)
	b := &NodeBuild{Folder: cmp.Or(folder, packageOf(dir)), Config: config, Plugin: filepath.Join(dir, name), version: 4}
	if strings.Contains(name, "/") { // in the package for npm
		b.Plugin = name
	}
	if isPostCSS {
		b.version = 0
	}
	return b
}

// pathFrom returns how a file in a folder names the plugin.
func (b *NodeBuild) pathFrom(dir string) string {
	path := strings.TrimSuffix(b.Plugin, ".ts") // which TypeScript wants to be left out
	if rel, err := filepath.Rel(dir, path); err == nil {
		path = rel
	}
	if path = filepath.ToSlash(path); !strings.HasPrefix(path, "../") {
		path = "./" + path
	}
	return path
}

// isForVite reports whether the plugin is the one for Vite.
func (b *NodeBuild) isForVite() bool {
	name := filepath.Base(b.Plugin)
	return b.Option == "-vite-plugin" || b.Package == "" && b.version == 4 && (name == "go4wind" || strings.HasPrefix(name, "go4wind.") && name != "go4wind.cjs")
}

// isInPostCSS returns 1 if the config is that of PostCSS and 0 if it is that of a tool.
func (b *NodeBuild) isInPostCSS() int {
	if postCSSRe.MatchString(filepath.Base(b.Config)) {
		return 1
	}
	return 0
}

// packageOf returns the folder with the package.json for the files in a folder, or
// that folder if there is none.
func packageOf(dir string) string {
	for at := dir; ; at = filepath.Dir(at) {
		if exists(filepath.Join(at, "package.json")) {
			return at
		}
		if at == filepath.Dir(at) || filepath.Base(at) == ".." { // whose Dir is not the one above
			return dir
		}
	}
}

// findNodeBuilds finds the stylesheets that a build in Node makes, and takes them out of
// p.inputs if there are others. Those of apps for phones are only left if there is
// nothing else.
func (p *project) findNodeBuilds() {
	others, byNode, native := map[int][]string{}, map[int][]string{}, map[int][]string{}
	for _, version := range []int{4, 3} {
		for _, stylesheet := range p.inputs[version] {
			b := p.nodeBuildOf(stylesheet, version)
			switch {
			case b != nil:
				p.byNode = append(p.byNode, b)
				version := max(version, b.version)
				byNode[version] = append(byNode[version], stylesheet)
			case p.packageIn(packageOf(filepath.Dir(stylesheet))).has(nativeRe.MatchString):
				native[version] = append(native[version], stylesheet)
			default:
				others[version] = append(others[version], stylesheet)
			}
		}
	}
	for _, p.inputs = range []map[int][]string{others, byNode, native} {
		if len(p.inputs) > 0 {
			break
		}
	}
}

// nodeBuild returns the first build that can be for a version of Tailwind CSS, or nil.
func (p *project) nodeBuild(version int) *NodeBuild {
	for _, b := range p.builds {
		if b.version == version || b.version == 0 {
			return b
		}
	}
	return nil
}

// configFor returns the config of the first build that is for this version of Tailwind CSS
// and no other, or "". One that has the plugin of this command for PostCSS does not tell the
// version, because that is for both.
func (p *project) configFor(version int) string {
	for _, b := range p.builds {
		if b.version == version {
			return b.Config
		}
	}
	return ""
}

// nodeBuildFor returns the build to speak of when input is the stylesheet of the
// project: the one that makes it, or else the first of all. Without input, that is one
// whose stylesheet is not known, for example because it is in SCSS. More are the configs
// of the others.
func (p *project) nodeBuildFor(input string, version int) (b *NodeBuild, more []string) {
	i := slices.IndexFunc(p.byNode, func(b *NodeBuild) bool { return b.Stylesheet == input })
	switch {
	case i >= 0:
		b = p.byNode[i]
	case input != "":
		if b = p.nodeBuildOf(input, version); b == nil && len(p.byNode) > 0 {
			b = p.byNode[0]
		}
	case len(p.pages) == 0:
		b = p.nodeBuild(version)
	}
	if b == nil {
		return nil, nil
	}
	folders := []string{b.Folder}
	for _, other := range p.builds {
		if other.Config != b.Config && other.Package == b.Package && other.Plugin == b.Plugin && len(other.Changes) > 0 {
			b.Also = append(b.Also, other)
		}
		if b.isForVite() && other.isInPostCSS() == 1 && other.Folder == b.Folder {
			b.Idle = other
		}
		if !slices.Contains(folders, other.Folder) {
			folders = append(folders, other.Folder)
			more = append(more, other.Config)
		}
	}
	return b, more
}

// isTemplate reports whether a file is a template for Go.
func isTemplate(ext string, text []byte) bool {
	switch ext {
	case ".templ":
		return true
	case ".html", ".gohtml", ".gotmpl", ".tmpl", ".tpl":
		return bytes.Contains(text, []byte("{{"))
	}
	return false
}

// templateOutside returns a template that is not in a folder, or "".
func (p *project) templateOutside(dir string) string {
	for _, file := range p.templates {
		if !isIn(file, dir) {
			return file
		}
	}
	return ""
}

// isDockerfileForNode reports whether a file is a Dockerfile, or one with a name such as
// Dockerfile.dev, that has a stage for Node without this command.
func isDockerfileForNode(file string) bool {
	name := strings.ToLower(filepath.Base(file))
	if !strings.Contains(name, "dockerfile") && !strings.Contains(name, "containerfile") {
		return false
	}
	text, err := jsmodule.FromDisk(file)
	return err == nil && nodeStageRe.Match(text) && !bytes.Contains(text, []byte("go4wind"))
}
