package go4wind

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// spacings returns n classes, a line each. Each one takes some 55 bytes of CSS.
func spacings(kind string, n int) string {
	var out strings.Builder
	for i := range n {
		fmt.Fprintf(&out, "%s-%d\n", kind, i+1)
	}
	return out.String()
}

// TestCheckRemarks has files that are no pages and that most of the stylesheet
// comes from. The line that the remark gives has to do what it says.
func TestCheckRemarks(t *testing.T) {
	t.Parallel()
	list := spacings("p", 800)
	inLine := strings.ReplaceAll(list, "\n", " ")
	const plain = `@import "tailwindcss";`
	for _, tt := range []struct {
		name, css string
		files     string // with $list and $line for the classes
		found     []string
		rules     string // for the files
		frontend  []string
	}{
		{"a document", plain, "\n-- .github/instructions/ui.instructions.md --\n$list", []string{".github/instructions/ui.instructions.md"}, `@source not "../.github/instructions/ui.instructions.md";`, nil},
		{"beside the stylesheet", plain, "\n-- css/classes.txt --\n$list", []string{"css/classes.txt"}, `@source not "./classes.txt";`, nil},
		{"the script of a bundler", plain, "\n-- static/app.js --\nx=\"$line\"", []string{"static/app.js"}, `@source not "../static/app.js";`, nil},
		{"the script of a minifier", plain, "\n-- static/app.min.js --\nx=`$list`", []string{"static/app.min.js"}, `@source not "../static/app.min.js";`, nil},
		{"a test", plain, "\n-- views/home_test.go --\nvar all = `$list`", []string{"views/home_test.go"}, `@source not "../views/home_test.go";`, nil},
		{"a config", plain + ` @config "./theme.mjs";`, "\n-- css/theme.mjs --\n/* $list */ export default {}", []string{"css/theme.mjs"}, `@source not "./theme.mjs";`, nil},
		{"in a folder that the stylesheet names", `@import "tailwindcss" source(none); @source "../docs"; @source "../views/*.templ";`, "\n-- docs/all.md --\n$list", []string{"docs/all.md"}, `@source not "../docs/all.md";`, nil},
		{"left out too early", plain + ` @source not "../docs/all.md"; @source "../docs/*.md";`, "\n-- docs/all.md --\n$list", []string{"docs/all.md"}, `@source not "../docs/all.md";`, nil},
		{"a name that looks like a pattern", plain, "\n-- docs/{a,b}/[id] (1)!/ü.md --\n$list", []string{"docs/{a,b}/[id] (1)!/ü.md"}, `@source not "../docs/*a,b*/*id* (1)!/ü.md";`, nil},
		{"two copies", plain, "\n-- .claude/ui.md --\n$list\n-- .cursor/ui.md --\n$list", []string{".claude/ui.md", ".cursor/ui.md"}, `@source not "../.claude/ui.md"; @source not "../.cursor/ui.md";`, nil},
		{"three that differ", plain, "\n-- a.md --\n$list\n-- b.md --\n" + spacings("m", 700) + "\n-- c.md --\n" + spacings("w", 700) + "\n-- d.md --\n" + spacings("h", 100), []string{"a.md", "b.md", "c.md"}, `@source not "../a.md"; @source not "../b.md"; @source not "../c.md";`, nil},
		{"behind longer ones", plain, "\n-- a.html --\n" + spacings("m", 900) + strings.Repeat("\n-- $n.md --\n"+spacings("m", 900), 5) + strings.Repeat("\n-- $n.md --\n"+spacings("word", 900), 5) + "\n-- z.md --\n$list", []string{"z.md"}, `@source not "../z.md";`, nil},
		{"in a front end", plain, "\n-- web/docs/all.md --\n$list", []string{"web/docs/all.md"}, `@source not "../web/docs/all.md";`, []string{"web"}},
		{"outside of a front end", plain, "\n-- docs/all.md --\n$list\n-- web/a.jsx --\n<p className=\"grid\">", []string{"docs/all.md"}, `@source not "../docs/all.md";`, []string{"web"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := "\n-- views/home.templ --\n<p class=\"flex p-4\"></p>" + strings.NewReplacer("$list", list, "$line", inLine).Replace(tt.files)
			for i := 1; strings.Contains(project, "$n"); i++ {
				project = strings.Replace(project, "$n", fmt.Sprint(i), 1)
			}
			dir := writeProject(t, project).Dir
			input := filepath.Join(dir, "css", "in.css")
			write := func(css string) {
				if err := os.MkdirAll(filepath.Dir(input), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(input, []byte(css), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			o := Options{Dir: dir, Input: input, Frontend: tt.frontend}
			build := func() (size int, files []string) {
				res, err := Build(o)
				if err != nil {
					t.Fatal(err)
				}
				for _, file := range res.Files {
					rel, _ := filepath.Rel(dir, filepath.FromSlash(file))
					files = append(files, filepath.ToSlash(rel))
				}
				return len(res.CSS), files
			}
			check := func() []string {
				res, err := Check(o, CheckOptions{})
				if err != nil || len(res.Problems) > 0 {
					t.Fatal(res.Problems, err)
				}
				return res.Remarks
			}

			write(tt.css)
			all, _ := build()
			remarks := check()
			write(tt.css + "\n" + tt.rules)
			rest, files := build()
			names := make([]string, len(tt.found))
			for i, file := range tt.found {
				names[i] = filepath.Join(dir, filepath.FromSlash(file))
				if slices.Contains(files, file) {
					t.Errorf("%s does not leave out %s", tt.rules, file)
				}
			}
			want := fmt.Sprintf("%d of the %d KB of CSS are only for class names in %s. If your app does not use them, add this at the end of %s: %s",
				(all-rest+500)/1000, (all+500)/1000, strings.Join(names, " and "), input, tt.rules)
			if len(remarks) != 1 || remarks[0] != want {
				t.Errorf("got  %q\nwant %q", remarks, want)
			}
			if again := check(); len(again) > 0 {
				t.Errorf("with the line: %q", again)
			}
		})
	}
}

// TestCheckNoRemarks has files that are pages, that are there on purpose, or that
// add little.
func TestCheckNoRemarks(t *testing.T) {
	t.Parallel()
	list := spacings("p", 800)
	const input = "\n-- in.css --\n@import \"tailwindcss\";"
	smaller := "" // than 20 KB each
	for i, part := range strings.SplitAfter(list, "00\n") {
		smaller += fmt.Sprintf("\n-- %d.md --\n%s", i, part)
	}
	var theme strings.Builder
	for i := range 1500 {
		fmt.Fprintf(&theme, "--color-a%d: red; --color-b%d: var(--color-a%d);\n", i, i, i)
	}
	for _, tt := range []struct{ name, files string }{
		{"nothing else", input},
		{"a page", input + "\n-- all.html --\n" + list},
		{"a script", input + "\n-- all.js --\nx = `" + list + "`"},
		{"Go code", input + "\n-- all.go --\nvar all = `" + list + "`"},
		{"Go code that a program wrote", input + "\n-- all.go --\n// Code generated by x. DO NOT EDIT.\nvar all = `" + list + "`"},
		{"a stylesheet", input + "\n-- all.css --\n/* " + list + "*/"},
		{"a file that the stylesheet names", input + " @source \"./all.txt\";\n-- all.txt --\n" + list},
		{"a library", input + " @source \"./node_modules/ui\";\n-- node_modules/ui/README.md --\n" + list},
		{"what a page has too", input + "\n-- all.md --\n" + list + "\n-- all.html --\n" + list},
		{"what small files have too", input + "\n-- all.md --\n" + list + smaller},
		{"an imported stylesheet", input + "\n@import \"./theme.css\";\n-- theme.css --\n@theme {\n" + theme.String() + "}"},
		{"less than 20 KB", input + "\n-- all.md --\n" + spacings("p", 300)},
		{"less than a fifth", input + "\n-- all.md --\n" + list + "\n-- all.html --\n" + spacings("m", 1600) + spacings("w", 1600)},
		{"many small files", input + smaller},
		{"no classes", input + "\n-- all.md --\n" + strings.ReplaceAll(list, "-", "_")},
	} {
		o := writeProject(t, "\n-- a.templ --\n<p class=\"flex\"></p>"+tt.files)
		o = Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}
		if res, err := Check(o, CheckOptions{}); err != nil || len(res.Remarks) > 0 {
			t.Errorf("%s: %q, %v", tt.name, res.Remarks, err)
		}
	}

	o := writeProject(t, "\n-- a.templ --\n<p class=\"flex\"></p>"+input+"\n-- all.md --\n"+list)
	dir, css := o.Dir, filepath.Join(o.Dir, "in.css")
	for _, tt := range []struct {
		name string
		o    Options
		co   CheckOptions
		want int
	}{
		{"as it is", Options{Dir: dir, Input: css}, CheckOptions{}, 1},
		{"found by itself", Options{Dir: dir}, CheckOptions{}, 1},
		{"some files", Options{Dir: dir, Input: css}, CheckOptions{Files: []string{filepath.Join(dir, "a.templ")}}, 0},
		{"names from elsewhere", Options{Dir: dir, Input: css, Candidates: []string{"flex"}}, CheckOptions{}, 0},
		{"Tailwind 3", Options{Dir: dir, Version: 3, Content: []string{"./*"}}, CheckOptions{}, 0},
	} {
		if res, err := Check(tt.o, tt.co); err != nil || len(res.Remarks) != tt.want {
			t.Errorf("%s: %q, %v", tt.name, res.Remarks, err)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err == nil { // it can fail on Windows
		res, err := Check(Options{Dir: link, Input: filepath.Join(link, "in.css")}, CheckOptions{})
		if err != nil || len(res.Remarks) != 1 || !strings.HasSuffix(res.Remarks[0], `@source not "./all.md";`) {
			t.Errorf("through a link: %q, %v", res.Remarks, err)
		}
	}
	if err := os.Remove(css); err != nil {
		t.Fatal(err)
	}
	if res, err := Check(Options{Dir: dir, Version: 4}, CheckOptions{}); err != nil || len(res.Remarks) > 0 {
		t.Errorf("without a stylesheet: %q, %v", res.Remarks, err)
	}
}
