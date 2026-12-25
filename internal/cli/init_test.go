package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/gotw"
)

func initWith(args ...string) (status int, stdout, stderr string) {
	var out, errs bytes.Buffer
	command = "gotw"
	status = runInit(gotw.Options{}, args, &out, &errs)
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
	want := `gotw: Tailwind 3, because web/a.html loads it in the browser
gotw: created web/tailwind.config.js with the settings of web/a.html:2
gotw: created web/input.css with the styles of web/a.html:2

This builds the stylesheet:

    gotw -cwd web -i input.css -o static/app.css

This loads it in a page, if the app serves the folder static:

    <link rel="stylesheet" href="/static/app.css">

Put that in place of the script and its settings in

    web/a.html:2
`
	if got := filepath.ToSlash(stdout); status != 0 || got != want {
		t.Errorf("status %d, %s\nwant %s", status, got, want)
	}
	want = "gotw: warning: web/b.html:1 loads Tailwind 4 in the browser, so the stylesheet is not for that page\n"
	if got := filepath.ToSlash(stderr); got != want {
		t.Errorf("warnings %s\nwant %s", got, want)
	}

	var out, errs bytes.Buffer
	if status := runBuild(gotw.Options{}, strings.Fields("-cwd web -i input.css -o static/app.css"), &out, &errs); status != 0 {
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
			"gotw -cwd web -i src/a.css -o ../static/app.css", ""},
		{"for all", map[string]string{"conf/tailwind.config.js": config, "conf/a.css": "@tailwind base; @tailwind utilities;", "views/a.html": "text-brand"}, "",
			"gotw -c conf/tailwind.config.js -i conf/a.css -o static/app.css", ""},
		{"in another project", map[string]string{"app/web/tailwind.config.js": config, "app/web/views/a.html": "text-brand"}, "-cwd app",
			"gotw -cwd app/web -o static/app.css", ""},
		{"with a plugin that is missing", map[string]string{"web/tailwind.config.js": strings.Replace(config, "content", "plugins: [require('ours')], content", 1), "web/views/a.html": "text-brand"}, "",
			"gotw -cwd web -o static/app.css", "gotw: web/tailwind.config.js:1:29: cannot find \"ours\""},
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
			if status := runBuild(gotw.Options{}, args, &out, &errs); status != 0 || !strings.Contains(out.String(), ".text-brand {") {
				t.Errorf("status %d, %s%s", status, &out, &errs)
			}
		})
	}
}

// TestInitNoClasses: a setup without classes is a mistake if the project has some.
func TestInitNoClasses(t *testing.T) {
	for page, want := range map[string]string{
		"<p>":                 "",
		`<p class="text-sm">`: "gotw: warning: the stylesheet has no classes, because the content patterns in tailwind.config.js match no file: \"./web/*.html\"\n",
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
		{"", 0, "gotw: Tailwind 4, because nothing in the project is for Tailwind 3\ngotw: created input.css\n" + next + "gotw -i input.css -o static/app.css\n", ""},
		{"-tailwind 3", 0, "gotw: Tailwind 3\ngotw: created tailwind.config.js\n" + next + "gotw -o static/app.css\n", ""},
		{"-tailwind 3 -i a/b.css -c c.mjs", 0, "gotw: Tailwind 3\ngotw: created c.mjs\ngotw: created a/b.css\n" + next + "gotw -c c.mjs -i a/b.css -o static/app.css\n", ""},
		// As for tailwindcss init
		{"-p --full", 0, "gotw: Tailwind 4,", "gotw: warning: ignoring --full, because there is no such option\ngotw: warning: ignoring -postcss, because gotw needs no PostCSS config\n"},
		{"tailwind.config.ts", 0, "gotw: Tailwind 3, because tailwind.config.ts is a config for it\ngotw: created tailwind.config.ts\n" + next + "gotw -c tailwind.config.ts -o static/app.css\n", ""},
		{"-tailwind 4 -c a.js", 0, "gotw: Tailwind 4\ngotw: created input.css\n" + next + "gotw -i input.css -o static/app.css\n", "gotw: warning: a.js is not used, because Tailwind 4 needs @config in the input CSS for that. If your pages look right, delete it\n"},
		// Wrong ones
		{"-tailwind 2", 2, "", "gotw init: there is no Tailwind 2 here, only 3 and 4\nRun gotw init -h for the options.\n"},
		{"-c a.json", 1, "", "gotw: a new config has to be a .js file or the like, not a.json\n"},
		{"-cwd none", 1, "", "gotw: "},
		{"-h", 0, "Usage: gotw init [options]\n\nWrites the files that a project needs", ""},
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

// TestInitTool: a project that has the command as a tool in go.mod need not have
// it installed.
func TestInitTool(t *testing.T) {
	const tool = "github.com/gav4you/go4wind/cmd/gotw"
	for _, tt := range []struct{ name, mod, want string }{
		{"one tool", "module a\r\n\r\ntool " + tool + "\r\n", "go tool gotw"},
		{"several", "module a\n\ntool (\n\tgithub.com/a-h/templ/cmd/templ\n\t" + tool + " // for the CSS\n)\n", "go tool gotw"},
		{"another tool", "module a\n\ntool github.com/gav4you/go4wind/gotwjs/cmd/gotwjs\n\nrequire github.com/gav4you/go4wind v1.1.0\n", "gotw"},
		{"a comment", "module a\n\n// tool " + tool + "\n", "gotw"},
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
