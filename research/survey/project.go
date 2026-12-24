package main

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gav4you/go-tailwind/research/modules"
)

// A project is what the survey knows about one module.
type project struct {
	modules.Module
	Problem string // why it could not be read

	Templ int // templ files
	HTML  int // HTML and Go templates
	Front int // files of JavaScript frameworks: jsx, tsx, vue, svelte, astro

	Tailwind string   // its major version, "?" if that can't be told, "" without Tailwind
	Exact    string   // the full version, from the CSS that it built or the program it downloads
	Install  []string // how Tailwind gets there, see installs
	Config   string   // js, ts, css or ""
	Plugins  []string
	OnlyNode bool   // package.json is there for Tailwind alone
	Built    bool   // the stylesheet that Tailwind wrote is in the repository
	Watch    int    // how many programs run side by side during development
	Merge    string // a Go package that merges class names
	Hugo     string // the function of Hugo that builds the styles: tailwind or postcss
}

// The ways to get Tailwind, in the order of the report.
var installs = []string{"npm", "vite", "postcss", "npx", "standalone", "path", "wrapper", "cdn"}

var header = []string{"module", "version", "time", "problem", "templ", "html", "front", "tailwind", "exact", "install", "config", "plugins", "only_node", "built", "watch", "merge", "hugo"}

func (p *project) row() []string {
	date := ""
	if !p.Time.IsZero() {
		date = p.Time.UTC().Format(time.DateOnly)
	}
	return []string{p.Path, p.Version, date, p.Problem, strconv.Itoa(p.Templ), strconv.Itoa(p.HTML), strconv.Itoa(p.Front),
		p.Tailwind, p.Exact, strings.Join(p.Install, " "), p.Config, strings.Join(p.Plugins, " "),
		strconv.FormatBool(p.OnlyNode), strconv.FormatBool(p.Built), strconv.Itoa(p.Watch), p.Merge, p.Hugo}
}

var (
	banner        = regexp.MustCompile(`tailwindcss v(\d+\.\d+\.\d+[-.\w]*) \| MIT`)
	importsV4     = regexp.MustCompile(`@import\s+(url\()?["']tailwindcss(/(theme|preflight|utilities|index)(\.css)?)?["']|@(plugin|source|theme|custom-variant|utility)\b`)
	directivesV3  = regexp.MustCompile(`@tailwind\s+(base|components|utilities)`)
	importsV3     = regexp.MustCompile(`@import\s+(url\()?["']tailwindcss/(base|components)\b`)
	cssPlugin     = regexp.MustCompile(`@plugin\s+["']([^"']+)["']`)
	jsPackage     = regexp.MustCompile(`(?:require\(|from\s+|import\s+)["']([^"'.][^"']*)["']`)
	jsPurge       = regexp.MustCompile(`(?m)^\s*purge\s*:`)
	browserScript = regexp.MustCompile(`cdn\.tailwindcss\.com|@tailwindcss/browser(@\d+)?|(?:unpkg\.com|cdn\.jsdelivr\.net/npm|cdnjs\.cloudflare\.com/ajax/libs)/tailwindcss[@/^]*(\d+)`)
	release       = regexp.MustCompile(`tailwindcss/releases/(?:download/v(\d+\.\d+\.\d+)|[\w/]*)`)
	releaseFile   = regexp.MustCompile(`tailwindcss-(?:extra-)?(?:linux|macos|windows|\$|\{|%)`)
	viaNode       = regexp.MustCompile(`\b(?:npx|bunx|pnpx|(?:npm|pnpm|yarn|bun)(?: (?:exec|dlx|x|run))?)\b[^\n&|;]{0,40}\s@?tailwind`)
	localProgram  = regexp.MustCompile(`(?:\./|/|bin/|\.\\)tailwind(?:css)?(?:-cli|\.exe)?["']?\s+(?:build\b|-{1,2}\w)`)
	program       = regexp.MustCompile(`(?m)(?:^|[\s"'=@;&|(])tailwind(?:css)?(?:-cli)?["']?\s+(?:build\b|-{1,2}\w)`)
	tailwindWatch = regexp.MustCompile(`tailwind[^\n]*(?:--watch|\s-w\b)`)
	templWatch    = regexp.MustCompile(`templ generate[^\n]*(?:-{1,2}watch|\s-w\b)`)
	goWatch       = regexp.MustCompile(`(?m)(?:^|[\s"'=@;&|(/])(?:air|wgo|reflex|modd|gow|watchexec|nodemon|entr|CompileDaemon|fresh)(?:@\S+)?(?:$|[\s"'])`)
	wrapperModule = regexp.MustCompile(`(?m)^\s*(?:require\s+|tool\s+)?(github\.com/(?:hookenz/gotailwind|paganotoni/tailo|Garden-Studio/gowind|ngrash/twshim|scriptogre/tailwindcss-go-tool|sdk-tools/tailwind|housecat-inc/galewind|gotailwindcss/tailwind|dhamidi/tailwind-go|alexisbch?z/tailwind\w*|andreyvit/rocketwind|kikihakiem/tailwindcss-go|maatko/gowindcss)\S*)`)
	mergeModule   = regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/((?:Oudwins|jackielii)/tailwind-merge-go|conneroisu/twerge|alexisbcz/(?:twmerge|cn)|tylantz/go-tailwind-merge)\b[^\n]*`)
)

var (
	hugoTailwind = regexp.MustCompile(`\b(?:css|resources)\.TailwindCSS\b`)
	hugoPostCSS  = regexp.MustCompile(`\b(?:css|resources)\.PostCSS\b|\|\s*postCSS\b`)
)

var buildFile = regexp.MustCompile(`(?i)(^|/)(gnumakefile|makefile[^/]*|[^/]+\.mk|taskfile\.ya?ml|justfile|\.?air[^/]*\.toml|dockerfile[^/]*|containerfile|procfile[^/]*|flake\.nix|\.?mise\.toml|magefile\.go|modd\.conf|wgo[^/]*|[^/]+\.(sh|ps1|bat|cmd))$|^[^/]+@[^/]+/\.github/workflows/[^/]+$`)

// examine reads what a module says about its styles.
func examine(m *modules.Module) *project {
	p := &project{Module: *m}
	add := func(way string) {
		if !slices.Contains(p.Install, way) {
			p.Install = append(p.Install, way)
		}
	}
	major := func(version string) {
		if version != "" && (p.Tailwind == "" || p.Tailwind == "?" || version > p.Tailwind) {
			p.Tailwind = version
		}
	}
	plugin := func(name string) {
		if name != "" && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "tailwindcss/") && name != "tailwindcss" && !slices.Contains(p.Plugins, name) {
			p.Plugins = append(p.Plugins, name)
		}
	}

	var pages []*zip.File
	var build strings.Builder
	mentioned := false
	for _, file := range m.Files {
		name := m.Name(file)
		if strings.Contains(name, "node_modules/") || strings.Contains(name, "vendor/") {
			continue
		}
		base, size := path.Base(name), int64(file.UncompressedSize64)
		switch ext := path.Ext(base); {
		case ext == ".templ":
			p.Templ++
			pages = append(pages, file)
		case slices.Contains([]string{".html", ".tmpl", ".gohtml", ".tpl", ".htm"}, ext):
			p.HTML++
			pages = append(pages, file)
			if strings.Contains("/"+name, "/layouts/") {
				if text := modules.Read(file, 64<<10); hugoTailwind.MatchString(text) {
					p.Hugo = "tailwind"
				} else if p.Hugo == "" && hugoPostCSS.MatchString(text) {
					p.Hugo = "postcss"
				}
			}
		case slices.Contains([]string{".jsx", ".tsx", ".vue", ".svelte", ".astro"}, ext):
			p.Front++
		case base == "package.json" && size < 200<<10:
			p.packageJSON(modules.Read(file, size), add, major)
		case strings.HasPrefix(base, "tailwind.config."):
			text := modules.Read(file, 100<<10)
			p.Config = strings.TrimPrefix(ext, ".")
			mentioned = true
			if jsPurge.MatchString(text) {
				major("2")
			} else if strings.Contains(text, "content") {
				major("3")
			}
			for _, match := range jsPackage.FindAllStringSubmatch(text, -1) {
				plugin(match[1])
			}
		case strings.HasPrefix(base, "postcss.config.") || base == ".postcssrc" || base == ".postcssrc.json":
			if strings.Contains(modules.Read(file, 20<<10), "tailwindcss") {
				add("postcss")
			}
		case ext == ".css" || ext == ".pcss" || ext == ".scss" || ext == ".postcss":
			// What Tailwind wrote starts with its name, what it reads is short.
			text := modules.Read(file, 4<<10)
			if match := banner.FindStringSubmatch(text); match != nil {
				p.Exact, p.Built = max(p.Exact, match[1]), true
				major(match[1][:1])
				break
			}
			if size < 200<<10 {
				text = modules.Read(file, size)
			}
			if directivesV3.MatchString(text) || importsV3.MatchString(text) {
				mentioned = true
				if p.Tailwind == "" {
					major("?")
				}
			}
			if importsV4.MatchString(text) && !importsV3.MatchString(text) && strings.Contains(text, "tailwind") {
				major("4")
				p.Config = cmp.Or(p.Config, "css")
			}
			for _, match := range cssPlugin.FindAllStringSubmatch(text, -1) {
				plugin(match[1])
			}
		case name == "go.mod":
			text := modules.Read(file, 100<<10)
			if match := wrapperModule.FindStringSubmatch(text); match != nil && !strings.HasPrefix(match[1], m.Path) {
				add("wrapper")
				mentioned = true
			}
			if match := mergeModule.FindStringSubmatch(text); match != nil && !strings.Contains(match[0], "// indirect") {
				p.Merge = match[1]
			}
		case buildFile.MatchString(file.Name) && size < 200<<10:
			build.WriteString(modules.Read(file, size) + "\n")
		}
	}

	commands := build.String()
	if strings.Contains(commands, "tailwind") {
		mentioned = mentioned || program.MatchString(commands) || localProgram.MatchString(commands) || viaNode.MatchString(commands)
		if match := release.FindStringSubmatch(commands); match != nil {
			add("standalone")
			mentioned = true
			if match[1] != "" {
				p.Exact = cmp.Or(p.Exact, match[1])
				major(match[1][:1])
			}
		} else if releaseFile.MatchString(commands) || localProgram.MatchString(commands) && !strings.Contains(commands, "node_modules/.bin/tailwind") {
			add("standalone")
		}
		if viaNode.MatchString(commands) && !slices.Contains(p.Install, "npm") {
			add("npx")
		}
		if len(p.Install) == 0 && program.MatchString(commands) {
			add("path")
		}
	}
	for _, watcher := range []*regexp.Regexp{tailwindWatch, templWatch, goWatch} {
		if watcher.MatchString(commands) {
			p.Watch++
		}
	}

	// A page that loads Tailwind in the browser is most likely the layout.
	slices.SortStableFunc(pages, func(a, b *zip.File) int { return cmp.Compare(layout(b.Name), layout(a.Name)) })
	for _, page := range pages[:min(len(pages), 40)] {
		if match := browserScript.FindStringSubmatch(modules.Read(page, 64<<10)); match != nil {
			add("cdn")
			if p.Tailwind == "" || p.Tailwind == "?" {
				major(cmp.Or(match[2], strings.TrimPrefix(match[1], "@"), "3"))
			}
			break
		}
	}
	if p.Tailwind == "" && (mentioned || len(p.Install) > 0) {
		p.Tailwind = "?"
	}
	slices.SortFunc(p.Install, func(a, b string) int { return slices.Index(installs, a) - slices.Index(installs, b) })
	p.Files = nil
	return p
}

// layout says how likely a page is the frame of the others.
func layout(name string) int {
	base := strings.ToLower(path.Base(name))
	for _, word := range []string{"layout", "base", "head", "index", "main", "page", "root", "app", "master"} {
		if strings.Contains(base, word) {
			return 1
		}
	}
	return 0
}

// Packages that are only there to run or to help Tailwind.
var tailwindHelpers = regexp.MustCompile(`tailwind|daisyui|flowbite|preline|basecoat|postcss|autoprefixer|cssnano|prettier|concurrently|npm-run-all|nodemon|onchange|chokidar|clean-css|cross-env|rimraf|lightningcss|@iconify`)

func (p *project) packageJSON(text string, add func(string), major func(string)) {
	var file struct {
		Dependencies, DevDependencies map[string]string
	}
	if json.Unmarshal([]byte(text), &file) != nil {
		return
	}
	only, found := true, false
	for _, list := range []map[string]string{file.Dependencies, file.DevDependencies} {
		for name, version := range list {
			if !tailwindHelpers.MatchString(name) {
				only = false
			}
			switch name {
			case "tailwindcss", "@tailwindcss/cli":
				found = true
				add("npm")
				if i := strings.IndexAny(version, "0123456789"); i >= 0 {
					major(version[i : i+1])
				} else {
					major("?")
				}
			case "@tailwindcss/vite":
				found = true
				add("vite")
				major("4")
			case "@tailwindcss/postcss":
				found = true
				add("postcss")
				major("4")
			}
		}
	}
	if found {
		p.OnlyNode = only
	}
}
