package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func initWith(args ...string) (status int, stdout, stderr string) {
	var out, errs bytes.Buffer
	command = "go4wind"
	status = runInit(go4wind.Options{}, args, &out, &errs)
	return status, out.String(), errs.String()
}

// TestRunInit sets a project up whose pages load Tailwind with its script for the
// browser, and builds it with the command that this prints.
func TestRunInit(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, text := range map[string]string{
		"web/static/logo.svg": "<svg/>",
		"web/a.html": `<head>
  <script src="https://cdn.tailwindcss.com?plugins=forms"></script>
  <script>
    tailwind.config = {
      theme: { extend: { colors: { brand: '#123456' } } },
    }
  </script>
  <style type="text/tailwindcss">
    .card { @apply text-brand; }
  </style>
</head>
<p class="bg-brand">`,
		"web/b.html": `<script src="https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"></script>`,
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	status, stdout, stderr := initWith("-cwd", "web")
	want := `go4wind: Tailwind 3, because web/a.html loads it in the browser
go4wind: created web/tailwind.config.js with the settings of web/a.html:2
go4wind: created web/input.css with the styles of web/a.html:2

This builds the stylesheet:

    go4wind -cwd web -i input.css -o static/app.css

This loads it in a page, if the app serves the folder static:

    <link rel="stylesheet" href="/static/app.css">

Put that in place of the script and its settings in

    web/a.html:2
`
	if got := filepath.ToSlash(stdout); status != 0 || got != want {
		t.Errorf("status %d, %s\nwant %s", status, got, want)
	}
	want = "go4wind: warning: web/b.html:1 loads Tailwind 4 in the browser, so the stylesheet is not for that page\n"
	if got := filepath.ToSlash(stderr); got != want {
		t.Errorf("warnings %s\nwant %s", got, want)
	}

	var out, errs bytes.Buffer
	if status := runBuild(go4wind.Options{}, strings.Fields("-cwd web -i input.css -o static/app.css"), &out, &errs); status != 0 {
		t.Fatalf("status %d, %s", status, &errs)
	}
	css, err := os.ReadFile("web/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"\n.bg-brand {", "\n.card {", "[type='text']"} {
		if !strings.Contains(string(css), part) {
			t.Errorf("the stylesheet has no %q", part)
		}
	}
}

// TestInitBelow takes the setup that a project has in a folder, and builds it with
// the command that this prints.
func TestInitBelow(t *testing.T) {
	const config = "module.exports = {content: ['./views/*.html'], theme: {colors: {brand: '#123456'}}}"
	for _, tt := range []struct {
		name            string
		files           map[string]string
		args            string
		command, stderr string
	}{
		{"for its folder", map[string]string{"web/tailwind.config.js": config, "web/src/a.css": "@tailwind base; @tailwind utilities;", "web/views/a.html": "text-brand", "static/a.svg": ""}, "",
			"go4wind -cwd web -i src/a.css -o ../static/app.css", ""},
		{"for all", map[string]string{"conf/tailwind.config.js": config, "conf/a.css": "@tailwind base; @tailwind utilities;", "views/a.html": "text-brand"}, "",
			"go4wind -c conf/tailwind.config.js -i conf/a.css -o static/app.css", ""},
		{"in another project", map[string]string{"app/web/tailwind.config.js": config, "app/web/views/a.html": "text-brand"}, "-cwd app",
			"go4wind -cwd app/web -o static/app.css", ""},
		{"with a plugin that is missing", map[string]string{"web/tailwind.config.js": strings.Replace(config, "content", "plugins: [require('ours')], content", 1), "web/views/a.html": "text-brand"}, "",
			"go4wind -cwd web -o static/app.css", "go4wind: web/tailwind.config.js:1:29: cannot find \"ours\""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for name, text := range tt.files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			wantStatus, next := 0, "This builds the stylesheet"
			if tt.stderr != "" {
				wantStatus, next = 1, "When that is solved, this builds the stylesheet"
			}
			status, stdout, stderr := initWith(strings.Fields(tt.args)...)
			if want := "\n" + next + ":\n\n    " + tt.command + "\n"; status != wantStatus || !strings.Contains(stdout, want) || !strings.HasPrefix(filepath.ToSlash(stderr), tt.stderr) || tt.stderr == "" && stderr != "" {
				t.Fatalf("status %d, %s%s\nwant %d, %s%s", status, stdout, stderr, wantStatus, want, tt.stderr)
			}
			if tt.stderr != "" {
				return
			}
			args := strings.Fields(tt.command)[1:]
			args[len(args)-1] = "-"
			var out, errs bytes.Buffer
			if status := runBuild(go4wind.Options{}, args, &out, &errs); status != 0 || !strings.Contains(out.String(), ".text-brand {") {
				t.Errorf("status %d, %s%s", status, &out, &errs)
			}
		})
	}
}

// TestInitNoClasses: a setup without classes is a mistake if the project has some.
func TestInitNoClasses(t *testing.T) {
	for page, want := range map[string]string{
		"<p>":                 "",
		`<p class="text-sm">`: "go4wind: warning: the stylesheet has no classes, because the content patterns in tailwind.config.js match no file: \"./web/*.html\"\n",
	} {
		t.Chdir(t.TempDir())
		for name, text := range map[string]string{"tailwind.config.js": "module.exports = {content: ['./web/*.html']}", "a.html": page} {
			if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if status, stdout, stderr := initWith(); status != 0 || filepath.ToSlash(stderr) != want {
			t.Errorf("%s: status %d, %s%s\nwant %s", page, status, stdout, stderr, want)
		}
	}
}

func TestInitOptions(t *testing.T) {
	const next = "\nThis builds the stylesheet:\n\n    "
	for _, tt := range []struct {
		line           string
		status         int
		stdout, stderr string // they have to begin with it
	}{
		{"", 0, "go4wind: Tailwind 4, because nothing in the project is for Tailwind 3\ngo4wind: created input.css\n" + next + "go4wind -i input.css -o static/app.css\n", ""},
		{"-tailwind 3", 0, "go4wind: Tailwind 3\ngo4wind: created tailwind.config.js\n" + next + "go4wind -o static/app.css\n", ""},
		{"-tailwind 3 -i a/b.css -c c.mjs", 0, "go4wind: Tailwind 3\ngo4wind: created c.mjs\ngo4wind: created a/b.css\n" + next + "go4wind -c c.mjs -i a/b.css -o static/app.css\n", ""},
		// As for tailwindcss init
		{"-p --full", 0, "go4wind: Tailwind 4,", "go4wind: warning: ignoring --full, because there is no such option\ngo4wind: warning: ignoring -postcss, because go4wind needs no PostCSS config\n"},
		{"tailwind.config.ts", 0, "go4wind: Tailwind 3, because tailwind.config.ts is a config for it\ngo4wind: created tailwind.config.ts\n" + next + "go4wind -c tailwind.config.ts -o static/app.css\n", ""},
		{"-tailwind 4 -c a.js", 0, "go4wind: Tailwind 4\ngo4wind: created input.css\n" + next + "go4wind -i input.css -o static/app.css\n", "go4wind: warning: a.js is not used, because Tailwind 4 needs @config in the input CSS for that. If your pages look right, delete it\n"},
		// Wrong ones
		{"-tailwind 2", 2, "", "go4wind init: there is no Tailwind 2 here, only 3 and 4\nRun go4wind init -h for the options.\n"},
		{"-c a.json", 1, "", "go4wind: a new config has to be a .js file or the like, not a.json\n"},
		{"-cwd none", 1, "", "go4wind: "},
		{"-h", 0, "Usage: go4wind init [options]\n\nWrites the files that a project needs", ""},
	} {
		t.Run(tt.line, func(t *testing.T) {
			t.Chdir(t.TempDir())
			status, stdout, stderr := initWith(strings.Fields(tt.line)...)
			stdout, stderr = filepath.ToSlash(stdout), filepath.ToSlash(stderr)
			if status != tt.status || !strings.HasPrefix(stdout, tt.stdout) || !strings.HasPrefix(stderr, tt.stderr) || (tt.stdout == "") != (stdout == "") || (tt.stderr == "") != (stderr == "") {
				t.Errorf("status %d, stdout\n%s\nstderr\n%s\nwant %d,\n%s\nand\n%s", status, stdout, stderr, tt.status, tt.stdout, tt.stderr)
			}
		})
	}
}

// TestInitNodeBuild sets projects up in which a tool in Node builds the stylesheet.
func TestInitNodeBuild(t *testing.T) {
	const loads = `@import "tailwindcss";`
	for _, tt := range []struct {
		name  string
		files map[string]string
		args  string
		want  string
	}{
		{"Vite", map[string]string{
			"go.mod":             "module a\n\ntool github.com/gav4you/go4wind/cmd/go4wind\n",
			"views/home.templ":   `<p class="p-1">`,
			"web/package.json":   "{}",
			"web/vite.config.ts": "import tailwindcss from \"@tailwindcss/vite\"\n",
			"web/src/app.css":    loads + "\n@import './missing.css';",
			"Dockerfile":         "FROM node:24-alpine AS web\n",
			"web2/package.json":  `{"dependencies": {"next": "16"}}`,
			"web2/postcss.config.mjs": `export default {
  plugins: { "@tailwindcss/postcss": {} },
}`,
		}, "", `go4wind: Tailwind 4, because web/src/app.css loads it
go4wind: web/src/app.css already exists

web/vite.config.ts builds web/src/app.css with @tailwindcss/vite. This writes a file that takes its place:

    go tool go4wind -vite-plugin -o web/go4wind.ts

Then change this in web/vite.config.ts:

    - import tailwindcss from "@tailwindcss/vite"
    + import tailwindcss from "./go4wind"

The same goes for web2/postcss.config.mjs. With -cwd and the folder, this command says what to change there.

Dockerfile has a stage for Node, without go4wind. This is how to add it:

    https://github.com/gav4you/go4wind/blob/main/docs/front-ends.md#in-a-dockerfile

For templates outside web, such as views/home.templ, this makes a stylesheet in the same design:

    go tool go4wind -frontend web -i web/src/app.css -o static/app.css
`},
		{"Bun", map[string]string{
			"go.mod":            "module a\n\ntool github.com/gav4you/go4wind/cmd/go4wind\n",
			"web/package.json":  "{}",
			"web/tsconfig.json": "{}",
			"web/build.ts":      "import tailwind from \"bun-plugin-tailwind\"\n",
			"web/bunfig.toml":   "[serve.static]\nplugins = [\"bun-plugin-tailwind\"]\n",
			"web/app.css":       loads,
		}, "", `go4wind: Tailwind 4, because web/app.css loads it
go4wind: web/app.css already exists

web/build.ts builds web/app.css with bun-plugin-tailwind. This writes a file that takes its place:

    go tool go4wind -bun-plugin -o web/go4wind-tailwind.ts

Then change this in web/build.ts:

    - import tailwind from "bun-plugin-tailwind"
    + import tailwind from "./go4wind-tailwind"

And this in web/bunfig.toml:

    - plugins = ["bun-plugin-tailwind"]
    + plugins = ["./go4wind-tailwind"]
`},
		{"no stylesheet known", map[string]string{
			"web/package.json":       `{"dependencies": {"next": "14"}}`,
			"web/postcss.config.js":  "module.exports = {\n  plugins: {\n    tailwindcss: {},\n    autoprefixer: {},\n  },\n}",
			"web/tailwind.config.js": "module.exports = { content: ['./*.html'] }",
			"web/app.scss":           "@tailwind utilities;",
		}, "-cwd web", `go4wind: Tailwind 3, because there is web/tailwind.config.js
go4wind: web/tailwind.config.js already exists

web/postcss.config.js builds the stylesheet with tailwindcss. This writes a file that takes its place:

    go4wind -postcss-plugin -o web/go4wind.cjs

Then change this in web/postcss.config.js:

    - tailwindcss: {},
    + [process.cwd() + '/go4wind.cjs']: {},
`},
		{"Nuxt's module", map[string]string{
			"package.json":       `{"devDependencies": {"@nuxtjs/tailwindcss": "6"}}`,
			"nuxt.config.ts":     "export default defineNuxtConfig({ modules: ['@nuxtjs/tailwindcss'] })",
			"tailwind.config.js": "module.exports = { content: ['./*.vue'] }",
			"app.css":            "@tailwind base;\n@tailwind utilities;",
		}, "", `go4wind: Tailwind 3, because there is tailwind.config.js
go4wind: tailwind.config.js already exists
go4wind: app.css already exists

nuxt.config.ts builds app.css with @nuxtjs/tailwindcss. This writes a file that takes its place:

    go4wind -postcss-plugin -o go4wind.cjs

This is what to change in nuxt.config.ts:

    https://github.com/gav4you/go4wind/blob/main/docs/front-ends.md#in-place-of-nuxts-module
`},
		{"a stylesheet of its own too", map[string]string{
			"views/app.css":      loads,
			"views/a.html":       `<p class="p-1">`,
			"web/package.json":   "{}",
			"web/vite.config.js": "import tailwindcss from './go4wind.js'\n",
			"web/app.css":        loads,
		}, "", `go4wind: Tailwind 4, because views/app.css loads it
go4wind: views/app.css already exists

This builds the stylesheet:

    go4wind -i views/app.css -o static/app.css

This loads it in a page, if the app serves the folder static:

    <link rel="stylesheet" href="/static/app.css">

web/vite.config.js builds web/app.css with web/go4wind.js, so its CSS comes from go4wind already.
`},
		{"two configs", map[string]string{
			"web/package.json":      `{"devDependencies": {"vite": "8"}}`,
			"web/postcss.config.js": "export default { plugins: { '@tailwindcss/postcss': {} } }\n",
			"web/vite.config.js":    "import tailwindcss from '@tailwindcss/vite'\n",
			"web/app.css":           loads,
			"Dockerfile":            "FROM node:24-alpine AS web\n",
			"web/Dockerfile":        "FROM node:24\n",
		}, "", `go4wind: Tailwind 4, because web/app.css loads it
go4wind: web/app.css already exists

web/vite.config.js builds web/app.css with @tailwindcss/vite. This writes a file that takes its place:

    go4wind -vite-plugin -o web/go4wind.js

Then change this in web/vite.config.js:

    - import tailwindcss from '@tailwindcss/vite'
    + import tailwindcss from './go4wind.js'

web/postcss.config.js names @tailwindcss/postcss too. Vite gives that the finished stylesheet, so it has nothing to do. Take it out there, unless another tool needs it.

Dockerfile and web/Dockerfile have stages for Node, without go4wind. This is how to add it:

    https://github.com/gav4you/go4wind/blob/main/docs/front-ends.md#in-a-dockerfile
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for name, text := range tt.files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			status, stdout, stderr := initWith(strings.Fields(tt.args)...)
			files, advice, _ := strings.Cut(stdout, "\n\n") // on Windows, only the first part has \ in its paths
			if got := filepath.ToSlash(files) + "\n\n" + advice; status != 0 || got != tt.want || stderr != "" {
				t.Errorf("status %d\n%s\n%s\nwant\n%s", status, got, stderr, tt.want)
			}
		})
	}
}

// TestInitFromNPM sets such projects up with the command from npm, where only package.json
// has to change.
func TestInitFromNPM(t *testing.T) {
	const loads = `@import "tailwindcss";`
	for _, tt := range []struct {
		name  string
		files map[string]string
		args  string
		want  string
	}{
		{"Vite", map[string]string{
			"package.json":   `{"dependencies": {"react": "19", "tailwindcss": "^4.1.0"}, "devDependencies": {"@tailwindcss/vite": "^4.1.0", "vite": "8"}}`,
			"pnpm-lock.yaml": "",
			"vite.config.ts": "import tailwindcss from \"@tailwindcss/vite\"\n",
			"src/app.css":    loads,
			"Dockerfile":     "FROM node:24-alpine AS web\n",
		}, "", `go4wind: Tailwind 4, because src/app.css loads it
go4wind: src/app.css already exists

vite.config.ts builds src/app.css with @tailwindcss/vite. To let go4wind do it, change only this in package.json:

    - "tailwindcss": "^4.1.0"
    + "tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5"
    - "@tailwindcss/vite": "^4.1.0"
    + "@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5"

Then run pnpm install. If other packages bring Tailwind along too, this is how to tell them:

    https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages
`},
		{"Tailwind 3, with the packages in the folder above", map[string]string{
			"package.json":           `{"private": true, "workspaces": ["web"], "devDependencies": {"tailwindcss": "3"}}`,
			"web/package.json":       `{"dependencies": {"next": "14"}}`,
			"web/postcss.config.js":  "module.exports = { plugins: { tailwindcss: {} } }",
			"web/tailwind.config.js": "module.exports = { content: ['./*.html'] }",
			"web/app.css":            "@tailwind base;\n@tailwind utilities;",
		}, "", `go4wind: Tailwind 3, because there is web/tailwind.config.js
go4wind: web/tailwind.config.js already exists
go4wind: web/app.css already exists

web/postcss.config.js builds web/app.css with tailwindcss. To let go4wind do it, change only this in package.json:

    - "tailwindcss": "3"
    + "tailwindcss": "npm:@go4wind/tailwindcss@^3.4.19"

These commands do it. After a change by hand, npm would keep Tailwind's packages:

    npm uninstall tailwindcss
    npm install --save-dev tailwindcss@npm:@go4wind/tailwindcss@3

If other packages bring Tailwind along too, this is how to tell them:

    https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages
`},
		{"changed already", map[string]string{
			"package.json":       `{"dependencies": {"next": "16", "tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5", "@tailwindcss/postcss": "npm:@go4wind/postcss@^4.3.5"}}`,
			"postcss.config.mjs": `export default { plugins: ["@tailwindcss/postcss"] }`,
			"app.css":            loads,
		}, "", `go4wind: Tailwind 4, because app.css loads it
go4wind: app.css already exists

postcss.config.mjs builds app.css with @tailwindcss/postcss. By package.json, that is go4wind already.
`},
		{"several packages, with both versions", map[string]string{
			"package.json":                `{"private": true, "workspaces": {"packages": ["apps/*", "design"]}}`,
			"apps/docs/package.json":      `{"devDependencies": {"@tailwindcss/vite": "^4.1.18", "tailwindcss": "^4.1.18"}}`,
			"apps/docs/vite.config.mjs":   "import tailwindcss from '@tailwindcss/vite'\n",
			"apps/docs/app.css":           loads,
			"apps/site/package.json":      `{"dependencies": {"tailwindcss": "^3.4.18"}}`,
			"apps/api/package.json":       `{"dependencies": {"express": "5"}}`,
			"design/package.json":         `{"dependencies": {"tailwindcss": "~3.4"}}`,
			"apps/site/app/something.txt": "",
		}, "-cwd apps/docs", `go4wind: Tailwind 4, because apps/docs/app.css loads it
go4wind: apps/docs/app.css already exists

apps/docs/vite.config.mjs builds apps/docs/app.css with @tailwindcss/vite. To let go4wind do it, change only this in apps/docs/package.json:

    - "@tailwindcss/vite": "^4.1.18"
    + "@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5"
    - "tailwindcss": "^4.1.18"
    + "tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5"

And this in apps/site/package.json:

    - "tailwindcss": "^3.4.18"
    + "tailwindcss": "npm:@go4wind/tailwindcss@^3.4.19"

And this in design/package.json:

    - "tailwindcss": "~3.4"
    + "tailwindcss": "npm:@go4wind/tailwindcss@^3.4.19"

These commands do it. After a change by hand, npm would keep Tailwind's packages:

    npm uninstall -w apps/docs -w apps/site -w design @tailwindcss/vite tailwindcss
    npm install -w apps/docs --save-dev @tailwindcss/vite@npm:@go4wind/vite@4 tailwindcss@npm:@go4wind/tailwindcss@4
    npm install -w apps/site -w design tailwindcss@npm:@go4wind/tailwindcss@3

If other packages bring Tailwind along too, this is how to tell them:

    https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages
`},
		{"changed by hand, and npm kept Tailwind", map[string]string{
			"web/package.json":                            `{"dependencies": {"tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5"}, "devDependencies": {"@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5"}}`,
			"web/vite.config.mjs":                         "import tailwindcss from '@tailwindcss/vite'\n",
			"web/app.css":                                 loads,
			"node_modules/tailwindcss/package.json":       `{"name": "tailwindcss", "version": "4.3.5"}`,
			"node_modules/@tailwindcss/vite/package.json": `{"name": "@tailwindcss/vite", "version": "4.3.5"}`,
		}, "", `go4wind: Tailwind 4, because web/app.css loads it
go4wind: web/app.css already exists

web/package.json names go4wind, but npm has kept Tailwind's own tailwindcss and @tailwindcss/vite, because the version is right. These commands change that, in the folder web:

    npm uninstall tailwindcss @tailwindcss/vite
    npm install tailwindcss@npm:@go4wind/tailwindcss@4
    npm install --save-dev @tailwindcss/vite@npm:@go4wind/vite@4
`},
		{"Nuxt's module", map[string]string{
			"package.json":       `{"devDependencies": {"@nuxtjs/tailwindcss": "6"}}`,
			"nuxt.config.ts":     "export default defineNuxtConfig({ modules: ['@nuxtjs/tailwindcss'] })",
			"tailwind.config.js": "module.exports = { content: ['./*.vue'] }",
			"app.css":            "@tailwind base;\n@tailwind utilities;",
		}, "", `go4wind: Tailwind 3, because there is tailwind.config.js
go4wind: tailwind.config.js already exists
go4wind: app.css already exists

nuxt.config.ts builds app.css with @nuxtjs/tailwindcss, and another package than yours brings Tailwind along. This is what to write into package.json, so that go4wind takes its place:

    https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages
`},
		{"its own name", map[string]string{
			"package.json":   `{"devDependencies": {"go4wind": "1.2"}}`,
			"vite.config.js": "import go4wind from 'go4wind/vite'\n",
			"app.css":        loads,
		}, "", `go4wind: Tailwind 4, because app.css loads it
go4wind: app.css already exists

vite.config.js builds app.css with go4wind/vite, so its CSS comes from go4wind already.
`},
		{"Tailwind's command", map[string]string{
			"package.json": `{"scripts": {"build": "tailwindcss -i app.css -o out.css"}, "devDependencies": {"@tailwindcss/cli": "^4.3.5"}}`,
			"yarn.lock":    "",
			"app.css":      loads,
		}, "", `go4wind: Tailwind 4, because app.css loads it
go4wind: app.css already exists

To let go4wind do what Tailwind does here, change only this in package.json:

    - "@tailwindcss/cli": "^4.3.5"
    + "@tailwindcss/cli": "npm:@go4wind/cli@^4.3.5"

Then run yarn install. If other packages bring Tailwind along too, this is how to tell them:

    https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages
`},
		{"no build", map[string]string{"package.json": "{}"}, "", `go4wind: Tailwind 4, because nothing in the project is for Tailwind 3
go4wind: created input.css

This builds the stylesheet:

    npx go4wind -i input.css -o static/app.css

This loads it in a page, if the app serves the folder static:

    <link rel="stylesheet" href="/static/app.css">
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("GO4WIND_NPM", "1.2.0")
			for name, text := range tt.files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			status, stdout, stderr := initWith(strings.Fields(tt.args)...)
			files, advice, _ := strings.Cut(stdout, "\n\n")
			if got := filepath.ToSlash(files) + "\n\n" + advice; status != 0 || got != tt.want || stderr != "" {
				t.Errorf("status %d\n%s\n%s\nwant\n%s", status, got, stderr, tt.want)
			}
		})
	}
}

// TestInitNodeBuildEngine: a config that needs a JavaScript engine stops the front end's
// build too, so it is said here.
func TestInitNodeBuildEngine(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{
		"package.json":       `{"dependencies": {"next": "14"}}`,
		"postcss.config.js":  "module.exports = { plugins: { tailwindcss: {} } }",
		"tailwind.config.js": "module.exports = { content: ['*.html'], theme: { colors: require('child_process').execSync('colors') } }",
		"app.css":            "@tailwind utilities;\n@tailwind base;",
	} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	status, stdout, stderr := initWith()
	if want := "go4wind -postcss-plugin -o go4wind.cjs"; status != 1 || !strings.Contains(stdout, want) || !strings.Contains(stderr, "tailwind.config.js:1:") {
		t.Errorf("status %d, %s\n%s", status, stdout, stderr)
	}
}

// TestInitTool: a project that has the command as a tool in go.mod need not have
// it installed.
func TestInitTool(t *testing.T) {
	const tool = "github.com/gav4you/go4wind/cmd/go4wind"
	for _, tt := range []struct{ name, mod, want string }{
		{"one tool", "module a\r\n\r\ntool " + tool + "\r\n", "go tool go4wind"},
		{"several", "module a\n\ntool (\n\tgithub.com/a-h/templ/cmd/templ\n\t" + tool + " // for the CSS\n)\n", "go tool go4wind"},
		{"another tool", "module a\n\ntool github.com/gav4you/go4wind/go4windjs/cmd/go4windjs\n\nrequire github.com/gav4you/go4wind v1.1.0\n", "go4wind"},
		{"a comment", "module a\n\n// tool " + tool + "\n", "go4wind"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(tt.mod), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(dir, "web"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(filepath.Join(dir, "web"))
			status, stdout, stderr := initWith()
			if want := "\n    " + tt.want + " -i input.css -o static/app.css\n"; status != 0 || !strings.Contains(stdout, want) {
				t.Errorf("status %d, %s%s\nwant %q", status, stdout, stderr, want)
			}
		})
	}
}
