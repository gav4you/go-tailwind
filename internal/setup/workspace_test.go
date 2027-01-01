package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWorkspace has repositories with several packages, of which one can have the
// stylesheet, one the config for PostCSS, and another one the tool that reads it.
func TestWorkspace(t *testing.T) {
	const (
		web      = `{"name": "web", "dependencies": {"@acme/ui": "workspace:*", "next": "16"}}`
		ui       = `{"name": "@acme/ui", "devDependencies": {"@tailwindcss/postcss": "4", "tailwindcss": "4"}}`
		vite     = `{"name": "admin", "dependencies": {"@acme/ui": "workspace:*"}, "devDependencies": {"@tailwindcss/vite": "4", "vite": "8"}}`
		viteFile = "import tailwindcss from '@tailwindcss/vite'\n\nexport default { plugins: [tailwindcss()] }\n"
		config   = "export default {\n  plugins: { '@tailwindcss/postcss': {} },\n}\n"
		byName   = "export { default } from '@acme/ui/postcss.config'\n"
		top      = `{"private": true, "workspaces": ["apps/*", "packages/*"]}`

		makes      = " makes packages/ui/src/a.css with @tailwindcss/postcss | -postcss-plugin -o "
		changes    = " | plugins: { '@tailwindcss/postcss': {} }, > plugins: { [process.cwd() + '/"
		inWeb      = "4 | packages/ui/src/a.css | apps/web/postcss.config.mjs" + makes + "apps/web/go4wind.cjs" + changes + "go4wind.cjs']: {} },"
		inUI       = "4 | packages/ui/src/a.css | packages/ui/postcss.config.mjs" + makes + "packages/ui/go4wind.cjs" + changes + "../../packages/ui/go4wind.cjs']: {} },"
		inVite     = " | apps/admin/vite.config.ts makes packages/ui/src/a.css with @tailwindcss/vite | -vite-plugin -o apps/admin/go4wind.ts | import tailwindcss from '@tailwindcss/vite' > import tailwindcss from './go4wind'"
		moreInVite = " | apps/admin/vite.config.ts"
	)
	// A template of shadcn/ui
	shared := files{"package.json": top, "packages/ui/package.json": ui, "packages/ui/src/a.css": base4, "packages/ui/postcss.config.mjs": config, "apps/web/package.json": web, "apps/web/postcss.config.mjs": byName}
	with := func(project files, more ...string) files {
		all := files{}
		for name, text := range project {
			all[name] = text
		}
		for i := 0; i < len(more); i += 2 {
			if all[more[i]] = more[i+1]; more[i+1] == "" {
				delete(all, more[i])
			}
		}
		return all
	}
	for _, tt := range []struct {
		name    string
		project files
		o       Options
		want    string // as for TestNodeBuild
	}{
		// The stylesheet is in another package
		{"a stylesheet that an app takes", with(shared, "apps/web/postcss.config.mjs", config, "packages/ui/postcss.config.mjs", ""), Options{}, inWeb},
		{"with Vite", files{"apps/admin/package.json": vite, "apps/admin/vite.config.ts": viteFile, "packages/ui/package.json": ui, "packages/ui/src/a.css": base4}, Options{}, "4 | packages/ui/src/a.css" + inVite},
		{"by way of another package", with(shared, "apps/web/postcss.config.mjs", config, "packages/ui/postcss.config.mjs", "", "apps/web/package.json", `{"dependencies": {"@acme/app": "*", "next": "16"}}`,
			"packages/app/package.json", `{"name": "@acme/app", "devDependencies": {"@acme/ui": "*"}}`), Options{}, inWeb},
		{"two packages that need each other", with(shared, "apps/web/postcss.config.mjs", config, "packages/ui/postcss.config.mjs", "", "apps/web/package.json", `{"dependencies": {"@acme/app": "*", "next": "16"}}`,
			"packages/app/package.json", `{"name": "@acme/app", "dependencies": {"@acme/more": "*"}}`, "packages/more/package.json", `{"name": "@acme/more", "dependencies": {"@acme/app": "*", "@acme/ui": "*"}}`), Options{}, inWeb},
		{"a stylesheet that no app takes", with(shared, "apps/web/postcss.config.mjs", config, "packages/ui/postcss.config.mjs", "", "apps/web/package.json", `{"dependencies": {"next": "16"}}`), Options{}, "4 | packages/ui/src/a.css"},

		// The config is in another package
		{"a config that an app loads by its name", shared, Options{}, inUI},
		{"by its path", with(shared, "apps/web/postcss.config.mjs", "", "apps/web/postcss.config.cjs", "module.exports = require('../../packages/ui/postcss.config.mjs')\n"), Options{}, inUI},
		{"by its path without the end", with(shared, "apps/web/postcss.config.mjs", "import config from \"../../packages/ui/postcss.config\"\n\nexport default config\n"), Options{}, inUI},
		{"two apps load it", with(shared, "apps/docs/package.json", web, "apps/docs/postcss.config.mjs", byName), Options{}, inUI},
		{"another app has its own", with(shared, "apps/admin/package.json", vite, "apps/admin/vite.config.ts", viteFile), Options{}, inUI + moreInVite},
		{"no app loads it", with(shared, "apps/web/postcss.config.mjs", "", "apps/web/package.json", "", "apps/admin/package.json", vite, "apps/admin/vite.config.ts", viteFile), Options{}, "4 | packages/ui/src/a.css" + inVite},
		{"a config above an app", files{"package.json": `{"devDependencies": {"@tailwindcss/postcss": "4"}}`, "postcss.config.mjs": config, "apps/web/package.json": web, "apps/web/a.css": base4}, Options{},
			"4 | apps/web/a.css | postcss.config.mjs makes apps/web/a.css with @tailwindcss/postcss | -postcss-plugin -o go4wind.cjs" + changes + "../../go4wind.cjs']: {} },"},
		{"the same with a tool there", files{"package.json": `{"scripts": {"dev": "next dev apps/web"}, "devDependencies": {"next": "16"}}`, "postcss.config.mjs": config, "apps/web/package.json": web, "apps/web/a.css": base4}, Options{},
			"4 | apps/web/a.css | postcss.config.mjs makes apps/web/a.css with @tailwindcss/postcss | -postcss-plugin -o go4wind.cjs" + changes + "go4wind.cjs']: {} },"},
		{"the tool is above the app", files{"package.json": `{"devDependencies": {"vite": "8"}}`, "web/package.json": `{"name": "web"}`, "web/postcss.config.mjs": config, "web/a.css": base4}, Options{},
			"4 | web/a.css | web/postcss.config.mjs makes web/a.css with @tailwindcss/postcss | -postcss-plugin -o web/go4wind.cjs" + changes + "go4wind.cjs']: {} },"},

		// In the folder of a package
		{"in that of an app", shared, Options{Dir: "apps/web"}, inUI},
		{"for pnpm", with(shared, "package.json", "", "pnpm-workspace.yaml", "packages: ['*/*']\n"), Options{Dir: "apps/web"}, inUI},
		{"in that of an app with its own config", with(shared, "apps/web/postcss.config.mjs", config, "packages/ui/postcss.config.mjs", ""), Options{Dir: "apps/web"}, inWeb},
		{"whose stylesheet is not known", with(shared, "apps/web/postcss.config.mjs", config, "packages/ui/postcss.config.mjs", "", "packages/ui/src/a.css", "", "apps/web/a.scss", base4), Options{Dir: "apps/web"},
			"4 | | apps/web/postcss.config.mjs makes something with @tailwindcss/postcss | -postcss-plugin -o apps/web/go4wind.cjs" + changes + "go4wind.cjs']: {} },"},
		{"in that of the shared package", shared, Options{Dir: "packages/ui"}, inUI},
		{"another app is not as deep", files{"package.json": top, "postcss.config.mjs": config, "apps/web/package.json": web, "apps/more/admin/package.json": web, "packages/ui/package.json": ui, "packages/ui/src/a.css": base4}, Options{Dir: "apps/more/admin"},
			"4 | packages/ui/src/a.css | postcss.config.mjs" + makes + "go4wind.cjs" + changes + "../../../go4wind.cjs']: {} },"},
		{"another app has its own stylesheet", with(shared, "apps/admin/package.json", vite, "apps/admin/vite.config.ts", viteFile, "apps/admin/a.css", base4), Options{Dir: "apps/web"}, inUI},
		{"an app with its own", with(shared, "apps/web/postcss.config.mjs", config, "apps/web/b.css", base4), Options{Dir: "apps/web"},
			"4 | apps/web/b.css | apps/web/postcss.config.mjs makes apps/web/b.css with @tailwindcss/postcss | -postcss-plugin -o apps/web/go4wind.cjs" + changes + "go4wind.cjs']: {} },"},
		{"a package that has nothing to do with it", with(shared, "packages/server/package.json", `{"name": "@acme/server"}`), Options{Dir: "packages/server"}, "4 | packages/server/input.css"},
		{"it is no workspace", with(shared, "package.json", "{}"), Options{Dir: "packages/ui"}, "4 | packages/ui/src/a.css"},
	} {
		checkNodeBuild(t, tt.name, tt.project, tt.o, tt.want)
	}
}

// TestInWorkspace has the names of the files as they are from the folder of an app.
func TestInWorkspace(t *testing.T) {
	dir := write(t, files{
		"pnpm-workspace.yaml": "packages: ['*/*']\n",
		"ui/lib/package.json": `{"name": "lib"}`, "ui/lib/a.css": base4,
		"apps/web/package.json":       `{"dependencies": {"lib": "workspace:*"}, "devDependencies": {"vite": "8"}}`,
		"apps/web/postcss.config.mjs": "export default { plugins: ['@tailwindcss/postcss'] }",
	})
	t.Chdir(filepath.Join(dir, "apps/web"))
	r, err := Init(Options{Dir: "."})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range [][2]string{{r.Input, "../../ui/lib/a.css"}, {r.Node.Stylesheet, "../../ui/lib/a.css"}, {r.Node.Config, "postcss.config.mjs"}, {r.Node.Plugin, "go4wind.cjs"}, {r.Node.Folder, "."}} {
		if got := filepath.ToSlash(name[0]); got != name[1] {
			t.Errorf("got %s, want %s", got, name[1])
		}
	}
	if _, err := os.Stat("input.css"); err == nil {
		t.Error("it wrote a stylesheet")
	}
}
