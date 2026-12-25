package setup

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file is about front ends whose stylesheet comes from Vite, Next.js, webpack or
// another tool that runs in Node. A package of Tailwind makes it there, which the
// config of that tool or of PostCSS names. A file that this command writes can take
// the place of the package.

// NodeBuild is the build of such a front end.
type NodeBuild struct {
	Folder     string   // that of the front end
	Stylesheet string   // which it makes, or "" if that is not known
	Config     string   // the file that names the package
	Package    string   // of Tailwind, or "" if Plugin has its place already
	Option     string   // the one that writes Plugin
	Plugin     string   // the file that takes the place of the package
	Changes    []Change // the lines of Config that name the package

	version int // of Tailwind CSS, 0 for both
}

// Change is a line of a file and what it should be.
type Change struct{ Old, New string }

// nodePackages are Tailwind's packages for tools that run in Node.
var nodePackages = map[string]NodeBuild{
	"tailwindcss":            {version: 3, Option: "-postcss-plugin", Plugin: "go4wind.cjs"},
	"@tailwindcss/postcss":   {version: 4, Option: "-postcss-plugin", Plugin: "go4wind.cjs"},
	"@tailwindcss/vite":      {version: 4, Option: "-vite-plugin", Plugin: "go4wind"},
	"@tailwindcss/webpack":   {version: 4, Option: "-webpack-loader", Plugin: "go4wind-loader.cjs"},
	"@tailwindcss/turbopack": {version: 4, Option: "-webpack-loader", Plugin: "go4wind-loader.cjs"},
}

var (
	toolConfigRe = lazyregexp.New(`^(?:[\w.-]+\.)?config\.[cm]?[jt]s$|^\.postcssrc(?:\.(?:json|[cm]?[jt]s))?$`)
	postCSSRe    = lazyregexp.New(`^(?:postcss\.config|\.postcssrc)`)
	ignoredRe    = lazyregexp.New(`^(?://|/?\*|import type\b)`)
	namedRe      = lazyregexp.New(`"(?:@tailwindcss/(?:vite|postcss|webpack|turbopack)|tailwindcss)"|'(?:@tailwindcss/(?:vite|postcss|webpack|turbopack)|tailwindcss)'`)
	keyRe        = lazyregexp.New(`(?:^|[\s{,])(tailwindcss)\s*:`)
	namesFileRe  = lazyregexp.New(`\b(?:from|import|(?:require|import|resolve)\()\s*$`)
	ownRe        = lazyregexp.New(`["'/](go4wind(?:-loader)?(?:\.[cm]?[jt]s)?)["']`)

	// These match a package.json: one that has a tool which builds stylesheets with the
	// config for PostCSS, and one with a script that runs Tailwind's own command, or
	// react-scripts, where the package tailwindcss is fixed. Many projects have such a
	// config that nothing reads.
	toolRe    = lazyregexp.New(`"(?:vite|next|nuxt|astro|webpack|parcel|rollup|gatsby|vitepress|electron-vite|laravel-mix|postcss-cli|postcss-loader|gulp-postcss|esbuild-postcss|@rspack/core|@rsbuild/core|@sveltejs/kit|@remix-run/dev|@react-router/dev|@vue/cli-service|@angular/build|@angular-devkit/build-angular|@craco/craco)"\s*:`)
	commandRe = lazyregexp.New(`\b(?:tailwindcss|@tailwindcss/cli)(?:@[\w.^~-]+)?\s[^"]*?-(?:i|o|-input|-output)\b|"react-scripts\s+build\b`)

	nodeStageRe = lazyregexp.New(`(?im)^\s*FROM\s+(?:--\S+\s+)*\S*(?:node|\bbun\b)`) // in a Dockerfile
)

// readNodeBuild returns the build that a config is for, or nil.
func readNodeBuild(config string) *NodeBuild {
	name := filepath.Base(config)
	if !toolConfigRe.MatchString(name) || strings.HasPrefix(name, "tailwind.") {
		return nil
	}
	content, err := jsmodule.FromDisk(config)
	text := string(content)
	isPostCSS := postCSSRe.MatchString(name)
	isJSON := isPostCSS && strings.HasPrefix(strings.TrimSpace(text), "{")
	if err != nil || name == ".postcssrc" && !isJSON {
		return nil
	}
	var b *NodeBuild
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if ignoredRe.MatchString(line) {
			continue
		}
		at := namedRe.FindStringIndex(line)
		if at == nil && isPostCSS && !isJSON {
			if m := keyRe.FindStringSubmatchIndex(line); m != nil {
				at = m[2:4]
			}
		}
		if at == nil {
			if m := ownRe.FindStringSubmatch(line); b == nil && m != nil {
				return ownNodeBuild(config, m[1], isPostCSS)
			}
			continue
		}
		before, named, after := line[:at[0]], line[at[0]:at[1]], line[at[1]:]
		found := strings.Trim(named, `"'`)
		isLoaded, isLoader := namesFileRe.MatchString(before), nodePackages[found].Option == "-webpack-loader"
		if b != nil && b.Package != found || !isLoaded && !isPostCSS && !isLoader {
			continue // for example a list of the packages that go into one file
		}
		if b == nil {
			b = newNodeBuild(config, found)
		}
		quote := "'"
		if named != found {
			quote = named[:1]
		}
		path := b.pathFrom(filepath.Dir(config))
		isKey := strings.HasPrefix(strings.TrimSpace(after), ":")
		switch {
		case isJSON, isLoaded, isLoader:
			named = quote + path + quote
		case isKey: // PostCSS would look for a path in node_modules
			named = "[process.cwd() + '/go4wind.cjs']"
		default:
			named = "process.cwd() + '/go4wind.cjs'"
		}
		b.Changes = append(b.Changes, Change{line, before + named + after})
	}
	return b
}

func newNodeBuild(config, name string) *NodeBuild {
	b := nodePackages[name]
	dir, ext := filepath.Dir(config), filepath.Ext(config)
	b.Folder, b.Config, b.Package = packageOf(dir), config, name
	switch {
	case b.Option != "-vite-plugin":
		dir = b.Folder // where the build runs
	case ext == ".ts", ext == ".mts", ext == ".cts":
		b.Plugin += ".ts"
	case ext == ".mjs":
		b.Plugin += ".mjs"
	default:
		b.Plugin += ".js"
	}
	b.Plugin = filepath.Join(dir, b.Plugin)
	return &b
}

// ownNodeBuild returns a build that has a file of this command already.
func ownNodeBuild(config, name string, isPostCSS bool) *NodeBuild {
	dir := filepath.Dir(config)
	b := &NodeBuild{Folder: packageOf(dir), Config: config, Plugin: filepath.Join(dir, name), version: 4}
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

// packageOf returns the folder with the package.json for the files in a folder, or
// that folder if there is none.
func packageOf(dir string) string {
	for at := dir; ; at = filepath.Dir(at) {
		if exists(filepath.Join(at, "package.json")) {
			return at
		}
		if at == filepath.Dir(at) {
			return dir
		}
	}
}

// isUsed reports whether the front end has a tool that reads the config.
func (b *NodeBuild) isUsed() bool {
	if b.Option != "-postcss-plugin" {
		return true
	}
	text, err := jsmodule.FromDisk(filepath.Join(b.Folder, "package.json"))
	return err == nil && toolRe.Match(text) && !commandRe.Match(text)
}

// findNodeBuilds finds the stylesheets that a build in Node makes. It takes them out of
// p.inputs if there are others.
func (p *project) findNodeBuilds() {
	byNode, others := map[int][]string{}, map[int][]string{}
	for _, version := range []int{4, 3} {
		for _, stylesheet := range p.inputs[version] {
			b := p.nodeBuildOf(stylesheet, version)
			if b == nil {
				others[version] = append(others[version], stylesheet)
				continue
			}
			p.byNode = append(p.byNode, b)
			byNode[max(version, b.version)] = append(byNode[max(version, b.version)], stylesheet)
		}
	}
	if p.inputs = others; len(others) == 0 {
		p.inputs = byNode
	}
}

// nodeBuildOf returns the build that makes a stylesheet: the one with its config in the
// nearest folder above, and if there are two, that for its version of Tailwind CSS. It
// returns nil if there is none.
func (p *project) nodeBuildOf(stylesheet string, version int) *NodeBuild {
	var best *NodeBuild
	for _, b := range p.builds {
		dir := filepath.Dir(b.Config)
		if !isIn(stylesheet, dir) {
			continue
		}
		if best == nil || isIn(dir, filepath.Dir(best.Config)) || filepath.Dir(best.Config) == dir && b.version == version && best.version != version {
			best = b
		}
	}
	if best == nil {
		return nil
	}
	b := *best
	b.Stylesheet = stylesheet
	return &b
}

// nodeBuild returns the first build for a version of Tailwind CSS, or nil.
func (p *project) nodeBuild(version int) *NodeBuild {
	for _, b := range p.builds {
		if b.version == version || b.version == 0 {
			return b
		}
	}
	return nil
}

// nodeBuildFor returns the build to speak of when input is the stylesheet of the
// project: the one that makes it, or else the first of all. Without input, that is one
// whose stylesheet is not known, for example because it is in SCSS. More are the configs
// of the others.
func (p *project) nodeBuildFor(input string, version int) (b *NodeBuild, more []string) {
	switch {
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
