package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

var checkConfig, _ = filepath.Abs("../../testdata/default-resolved-config.json")

func checkWith(args ...string) (status int, stdout, stderr string) {
	var out, errs bytes.Buffer
	command = "go4wind"
	status = runCheck(go4wind.Options{}, args, &out, &errs)
	return status, out.String(), errs.String()
}

func TestRunCheck(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home.templ")
	files := map[string]string{
		home:                             `<p class="flx js-menu p-4 card"></p>`,
		filepath.Join(dir, "good.templ"): `<p class="flex p-4"></p>`,
		filepath.Join(dir, "more.html"):  `<p class="grid mb-22"></p>`,
	}
	for name, text := range files {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{"-c", checkConfig, "-cwd", dir}
	flx := home + `:1:11: unknown class "flx"; did you mean "flex"?` + "\n"
	for _, tt := range []struct {
		name           string
		args           []string
		status         int
		stdout, stderr string // stderr has to contain it
	}{
		{"problems", append(base, "-content", "./*.templ"), 1, flx, "go4wind: 1 problem in 2 files\n"},
		{"two globs", append(base, "-content", "./*.{html,htm},./*.templ"), 1, flx + filepath.Join(dir, "more.html") + `:1:16: unknown class "mb-22"; did you mean "mb-20", "mb-24" or "mb-[5.5rem]"?` + "\n", "go4wind: 2 problems in 3 files\n"},
		{"files", append(base, filepath.Join(dir, "good.templ")), 0, "", "go4wind: 0 problems in 1 file\n"},
		{"strict", append(base, "-strict", "-ignore", "js-*, flx", home), 1, home + `:1:27: unknown class "card"` + "\n", "go4wind: 1 problem in 1 file\n"},
		{"no content", base, 2, "", "go4wind: no classes to check, because there are no content patterns\n"},
		{"no files", append(base, "-content", "./*.none"), 2, "", `go4wind: no classes to check, because the content patterns match no file: "./*.none"` + "\n"},
		{"no such file", append(base, filepath.Join(dir, "none.templ")), 2, "", "none.templ"},
		{"no such plugin", append(base, "-plugins", "flowbite"), 2, "", "flowbite"},
		{"no such version", []string{"-cwd", dir, "-tailwind", "5"}, 2, "", "go4wind: Version must be 3 or 4, not 5"},
		{"no such option", append(base, "-nothing"), 2, "", "go4wind check: there is no option -nothing\nRun go4wind check -h for the options.\n"},
		{"options after a file", append(base, home, "-ignore", "flx", "--strict"), 1, home + `:1:15: unknown class "js-menu"` + "\n" + home + `:1:27: unknown class "card"` + "\n", "go4wind: 2 problems in 1 file\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			status, stdout, stderr := checkWith(tt.args...)
			if status != tt.status || stdout != tt.stdout || !strings.Contains(stderr, tt.stderr) {
				t.Errorf("status %d, stdout\n%s\nstderr\n%s\nwant %d,\n%s\nand\n%s", status, stdout, stderr, tt.status, tt.stdout, tt.stderr)
			}
		})
	}
}

func TestCheckHelp(t *testing.T) {
	status, stdout, stderr := checkWith("-h")
	if status != 0 || !strings.HasPrefix(stdout, "Usage: go4wind check [options] [files]\n") || !strings.Contains(stdout, "\n  -i, -input file\n      input CSS file, or - for standard input; ") || stderr != "" {
		t.Errorf("status %d, stdout\n%s\nstderr\n%s", status, stdout, stderr)
	}
}

// TestRunCheckConfig checks a project by its own tailwind.config.js, which has
// the content globs, a colour and two plugins.
func TestRunCheckConfig(t *testing.T) {
	dir := t.TempDir()
	config, home := filepath.Join(dir, "tailwind.config.js"), filepath.Join(dir, "home.html")
	write := func(file, text string) {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(config, `module.exports = {
		content: ['./*.html'],
		theme: { extend: { colors: { brand: '#0f766e' } } },
		plugins: [
			require('@tailwindcss/forms')({ strategy: 'class' }),
			({ addComponents }) => addComponents({ '.btn': { padding: '1rem' } }),
		],
	}`)
	write(home, `<input class="form-input hover:btn text-brand"> <p class="form-inptu hover:btm text-brnd">`)
	status, stdout, stderr := checkWith("-cwd", dir)
	want := home + `:1:59: unknown class "form-inptu"; did you mean "form-input"?
` + home + `:1:70: unknown class "hover:btm"; did you mean "hover:btn"?
` + home + `:1:80: unknown class "text-brnd"; did you mean "text-brand"?
`
	if status != 1 || stdout != want || stderr != "go4wind: Tailwind 3, because there is "+config+"\ngo4wind: 3 problems in 1 file\n" {
		t.Errorf("status %d, stdout\n%s\nstderr\n%s\nwant\n%s", status, stdout, stderr, want)
	}

	write(config, `module.exports = { content: eval('["./*.html"]') }`)
	if status, stdout, stderr = checkWith("-cwd", dir); status != 2 || stdout != "" || !strings.Contains(stderr, "eval() can't be read without a JavaScript engine\nThe command go4windjs has one") {
		t.Errorf("status %d, stdout\n%s\nstderr\n%s\nfor a config that needs an engine", status, stdout, stderr)
	}
}

// TestRunCheckTailwind4 checks a project by its stylesheet, whether it is named
// or not, and with the version that -tailwind says.
func TestRunCheckTailwind4(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	input, home := filepath.Join(dir, "app.css"), filepath.Join(dir, "home.html")
	for file, text := range map[string]string{
		input:                                    `@import "tailwindcss"; @theme { --color-brand: red; }`,
		home:                                     `<p class="text-brand text-brnd p-13 bg-opacity-50">`,
		filepath.Join(dir, "tailwind.config.js"): `module.exports = { content: ["./*.html"] }`,
	} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	brnd := home + `:1:22: unknown class "text-brnd"; did you mean "text-brand"?` + "\n" + home + `:1:37: "bg-opacity-50" is not in Tailwind 4, where opacities are written as in "bg-black/50"` + "\n"
	for _, tt := range []struct {
		args           []string
		stdout, stderr string
	}{
		{[]string{"-i", input}, brnd, "go4wind: Tailwind 4, because " + input + ` has @import "tailwindcss"` + "\ngo4wind: 2 problems in 2 files\n"},
		{[]string{"-tailwind", "4"}, brnd, "go4wind: Tailwind 4\ngo4wind: 2 problems in 2 files\n"},
		{[]string{"-tailwind", "3", home}, "", "go4wind: Tailwind 3\ngo4wind: 0 problems in 1 file\n"}, // app.css has the others
	} {
		status, stdout, stderr := checkWith(append([]string{"-cwd", dir}, tt.args...)...)
		if status != min(1, len(tt.stdout)) || stdout != tt.stdout || stderr != tt.stderr {
			t.Errorf("%q: status %d, stdout\n%s\nstderr\n%s\nwant\n%s\nand\n%s", tt.args, status, stdout, stderr, tt.stdout, tt.stderr)
		}
	}
}

// TestRunCheckRemark checks a project without mistakes, in which most of the
// stylesheet is for the notes.
func TestRunCheckRemark(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var list strings.Builder
	for i := range 800 {
		fmt.Fprintf(&list, "p-%d\n", i+1)
	}
	input, notes := filepath.Join(dir, "app.css"), filepath.Join(dir, "notes.md")
	for file, text := range map[string]string{
		input:                           `@import "tailwindcss";`,
		notes:                           list.String(),
		filepath.Join(dir, "home.html"): `<p class="flex">`,
	} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remark := " KB of CSS are only for class names in " + notes + ". If your app does not use them, add this at the end of " + input + `: @source not "./notes.md";` + "\ngo4wind: 0 problems in 1 file\n"
	for _, tt := range []struct {
		option, stdout string
	}{{"-tailwind=4", ""}, {"-json", "[]\n"}} {
		if status, stdout, stderr := checkWith("-cwd", dir, "-i", input, tt.option); status != 0 || stdout != tt.stdout || !strings.HasSuffix(stderr, remark) {
			t.Errorf("%s: status %d, stdout\n%s\nstderr\n%s\nwant 0,\n%s\nand\n%s", tt.option, status, stdout, stderr, tt.stdout, remark)
		}
	}
}

// TestRunCheckFrontend checks the example app that has a front end with the
// config, and the same with a mistake on each side.
func TestRunCheckFrontend(t *testing.T) {
	if status, stdout, stderr := checkWith("-cwd", "../../examples/mixed", "-frontend", "web", "-strict"); status != 0 || stdout != "" || !strings.HasSuffix(stderr, " files\n") {
		t.Errorf("status %d, stdout\n%s\nstderr\n%s", status, stdout, stderr)
	}

	dir := t.TempDir()
	page, form := filepath.Join(dir, "page.gohtml"), filepath.Join(dir, "web", "Form.jsx")
	if err := os.Mkdir(filepath.Dir(form), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		page: `<p class="flx">`,
		form: `<p className="grd">`,
		filepath.Join(dir, "web", "tailwind.config.js"): `export default { content: ["./*.jsx"] }`,
	} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := page + `:1:11: unknown class "flx"; did you mean "flex"?` + "\n" + form + `:1:15: unknown class "grd"; did you mean "grid"?` + "\n"
	if status, stdout, stderr := checkWith("-cwd", dir, "-frontend", "web"); status != 1 || stdout != want {
		t.Errorf("status %d, stdout\n%s\nstderr\n%s\nwant\n%s", status, stdout, stderr, want)
	}
}

func TestRunCheckJSON(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.templ")
	write := func(text string) {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"-c", checkConfig, "-cwd", dir, "-json", file}

	write(`<p class="[&>a]:flx"></p>`)
	status, stdout, _ := checkWith(args...)
	var got []go4wind.Problem
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if status != 1 || len(got) != 1 || got[0].File != file || got[0].Line != 1 || got[0].Column != 11 || got[0].Class != "[&>a]:flx" ||
		len(got[0].Suggestions) != 1 || got[0].Suggestions[0] != "[&>a]:flex" || !strings.Contains(stdout, `"[&>a]:flex"`) {
		t.Errorf("status %d, %s", status, stdout)
	}

	write(`<p class="flex"></p>`)
	if status, stdout, _ = checkWith(args...); status != 0 || stdout != "[]\n" {
		t.Errorf("status %d, %q for no problems", status, stdout)
	}
}
