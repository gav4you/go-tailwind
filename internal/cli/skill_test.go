package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/skills"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// skillText returns the skill for AI assistants as "go4wind docs skill" prints it.
func skillText(t *testing.T) string {
	t.Helper()
	var out, errs bytes.Buffer
	if status := runDocs(go4wind.Options{}, []string{"skill"}, &out, &errs); status != 0 || errs.Len() > 0 {
		t.Fatalf("status %d, %s", status, errs.String())
	}
	return out.String()
}

// TestSkill looks at the lines that a skill begins with. The rules for them are those of
// https://agentskills.io/specification, and Claude Code cuts what is longer.
func TestSkill(t *testing.T) {
	m := regexp.MustCompile(`^---\nname: (\S+)\ndescription: (.+)\nlicense: Apache-2\.0\nmetadata:\n  version: "([^"\n]*)"\n---\n\n# `).FindStringSubmatch(skillText(t))
	if m == nil {
		t.Fatalf("the skill begins with %.900q", skillText(t))
	}
	if files, err := filepath.Glob("../../skills/*/SKILL.md"); err != nil || len(files) != 1 || filepath.Base(filepath.Dir(files[0])) != m[1] {
		t.Errorf("the skill %s is in %q, but its folder has to have its name", m[1], files)
	}
	if about := m[2]; len(about) > 1024 || regexp.MustCompile(`: | #|^["'&*!|>%@{\[]`).MatchString(about) {
		t.Errorf("the description has %d characters, and at most 1024 are allowed, or is no plain text in YAML: %s", len(about), about)
	}
	if m[3] != ownVersion() {
		t.Errorf("the skill has the version %q, and the program %q", m[3], ownVersion())
	}

	// A skill should be short, because an assistant loads all of it
	if lines, letters := strings.Count(skills.Go4wind, "\n"), len(skills.Go4wind); lines > 120 || letters > 10_000 {
		t.Errorf("the skill has %d lines and %d characters", lines, letters)
	}
	if want := "Tailwind CSS " + tailwind.Version + " and " + tailwind4.Version + " write"; !strings.Contains(skills.Go4wind, want) {
		t.Errorf("the skill lacks %q", want)
	}
	pages := regexp.MustCompile(`(?m)^\| [^|]+ \| `+"`"+`([a-z][^`+"`"+` ]*)`+"`"+` \|$|go4wind docs ([a-z]\S+)`).FindAllStringSubmatch(skills.Go4wind, -1)
	if len(pages) < 10 {
		t.Errorf("found only the pages %q in the skill", pages)
	}
	for _, page := range pages {
		if _, err := docsFor(page[1] + page[2]); err != nil {
			t.Error(err)
		}
	}
}

// skillPart returns what is under a heading of the skill.
func skillPart(t *testing.T, heading string) string {
	t.Helper()
	for _, part := range partsOf(skills.Go4wind) {
		if part.title == heading {
			return part.text
		}
	}
	t.Fatalf("the skill has no part %q", heading)
	return ""
}

// namesIn returns the class names in the code of a text. In a list, such as
// `scrollbar-thin, scrollbar-none, …`, each is one.
func namesIn(text string) (names []string) {
	for _, code := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(text, -1) {
		for _, name := range strings.Split(code[1], ", ") {
			if name != "…" {
				names = append(names, name)
			}
		}
	}
	return names
}

// cssOf returns the CSS of a class name with one of the versions of Tailwind, "" if it has none.
func cssOf(t *testing.T, version int, plugin, name string) string {
	t.Helper()
	o := go4wind.Options{Dir: t.TempDir(), Version: version, Candidates: []string{name}, InputCSS: "@tailwind components; @tailwind utilities;"}
	if version == 4 {
		o.InputCSS = `@import "tailwindcss/theme" theme(inline reference); @import "tailwindcss/utilities";`
		if plugin != "" {
			o.InputCSS += ` @plugin "` + plugin + `";`
		}
	} else if plugin != "" {
		o.Plugins = []string{plugin}
	}
	res, err := go4wind.Build(o)
	if err != nil {
		t.Fatal(err)
	}
	if class := strings.NewReplacer(`\2c `, ",", `\`, "").Replace(res.CSS); !strings.Contains(class, "."+name) {
		return ""
	}
	return res.CSS
}

// TestSkillNames tries the class names that the skill has about Tailwind 4 with both versions.
func TestSkillNames(t *testing.T) {
	text := skillPart(t, "Tailwind 4 is not Tailwind 3")
	table, rest, ok := strings.Cut(text, "\n\n- **")
	if !ok {
		t.Fatal("there is no list after the table")
	}

	// What the old name has with version 3 and the new one with version 4
	looks := map[string]string{
		"bg-opacity-50":         `opacity: 0\.5|#000 50%`,
		"border-opacity-…":      `opacity: 0\.5`,
		"text-opacity-…":        `opacity: 0\.5`,
		"ring-opacity-…":        `opacity: 0\.5`,
		"shadow-sm":             `0 1px 2px 0 `,
		"rounded-sm":            `0\.125rem`,
		"blur-sm":               ` blur\(4px\)`,
		"backdrop-blur-sm":      ` blur\(4px\)`,
		"drop-shadow-sm":        `0 1px 1px `,
		"ring":                  `calc\(3px `,
		"outline-none":          `outline: 2px solid transparent`,
		"w-[--size]":            `width: var\(--size\)`,
		"grid-cols-[200px,1fr]": `columns: 200px 1fr`,
	}
	for _, name := range namesIn(table) {
		old, now, isPair := strings.Cut(name, "→")
		look, isKnown := looks[old]
		delete(looks, old)
		if !isKnown {
			t.Errorf("this test doesn't know what %q looks like", old)
			continue
		}
		if !isPair && strings.HasSuffix(old, "-sm") {
			now, isPair = strings.TrimSuffix(old, "sm")+"xs", true
		}
		old = strings.Replace(old, "…", "50", 1)
		has := regexp.MustCompile(look)
		if css := cssOf(t, 3, "", old); !has.MatchString(css) {
			t.Errorf("with Tailwind 3, %s isn't %s:\n%s", old, look, css)
		}
		if css := cssOf(t, 4, "", old); has.MatchString(css) {
			t.Errorf("with Tailwind 4, %s is as with 3:\n%s", old, css)
		}
		if css := cssOf(t, 4, "", now); isPair && !has.MatchString(css) {
			t.Errorf("with Tailwind 4, %s isn't %s:\n%s", now, look, css)
		}
	}
	if len(looks) > 0 {
		t.Errorf("the skill lacks %v", looks)
	}

	// Which of its lists say what of the names in them
	plugins := map[string]string{"animate-in": "tailwindcss-animate", "prose": "@tailwindcss/typography"}
	exists := func(version int, plugin, name string) bool { return cssOf(t, version, plugin, name) != "" }
	seen := map[string]int{}
	for _, line := range strings.Split(skillPart(t, "What goes wrong most often")+"\n"+rest, "\n") {
		about := regexp.MustCompile(`^- \*\*(4|daisyUI 5|Names that don't exist|Names that the theme lacks|Names of a plugin)`).FindString(line)
		if about == "" {
			continue
		}
		line, _, _ = strings.Cut(line, ". ") // the names are in the first sentence
		for _, name := range namesIn(line) {
			seen[about]++
			if example := examples[name]; example != "" {
				name = example
			}
			ok := !exists(3, "", name) && !exists(4, "", name)
			switch about {
			case "- **4":
				ok = !exists(3, "", name) && exists(4, "", name)
			case "- **daisyUI 5":
				ok = exists(3, "daisyui", name) && !exists(4, "daisyui", name)
			case "- **Names of a plugin":
				ok = ok && exists(3, plugins[name], name) && exists(4, plugins[name], name)
			}
			if !ok {
				t.Errorf("%s is no name for the list %q", name, about)
			}
		}
	}
	if seen["- **4"] < 30 || len(seen) != 5 {
		t.Errorf("found these numbers of names in the lists: %v", seen)
	}
}

// TestSkillLines puts each line for a stylesheet that the skill has into one, and looks whether a
// class is there without the line and with it, and with what.
func TestSkillLines(t *testing.T) {
	var lines []string
	for _, code := range regexp.MustCompile("`(@[a-z-]+ [^`\n]+[;}])`").FindAllStringSubmatch(skills.Go4wind, -1) {
		lines = append(lines, code[1])
	}
	for _, tt := range []struct {
		line, class   string
		before, after string // in the stylesheet, or "" if the class isn't
	}{
		{"@source inline(", "text-green-700", "", "text-red-700"},
		{"@theme {", "bg-brand", "", "--color-brand: #3f3cbb"},
		{"@plugin ", "prose", "", "max-width: 65ch"},
		{"@config ", "bg-config", "", "#123456"},
		{"@custom-variant dark ", "dark:flex", "prefers-color-scheme: dark", ":where(.dark, .dark *)"},
		{"@layer components {", "hover:cta", "", ""},
		{"@utility cta {", "hover:cta", "", "hover: hover"},
	} {
		i := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, tt.line) })
		if i < 0 {
			t.Errorf("the skill has no line with %s", tt.line)
			continue
		}
		line := lines[i]
		lines = slices.Delete(lines, i, i+1)
		dir := t.TempDir()
		for _, with := range []string{"", line} {
			want := tt.before
			if with != "" {
				want = tt.after
			}
			if strings.HasPrefix(with, "@config") {
				if err := os.WriteFile(filepath.Join(dir, "tailwind.config.js"), []byte(`module.exports = { theme: { extend: { colors: { config: "#123456" } } } }`), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			o := go4wind.Options{Dir: dir, Version: 4, Candidates: []string{tt.class}, InputCSS: `@import "tailwindcss";` + with}
			if strings.HasPrefix(line, "@source") {
				o.Candidates = []string{} // the line has it
			}
			if strings.HasPrefix(line, "@layer") {
				o.InputCSS = strings.Replace(o.InputCSS, "…", ".cta { color: red }", 1)
			}
			o.InputCSS = strings.Replace(o.InputCSS, "…", "color: red", 1)
			res, err := go4wind.Build(o)
			if err != nil {
				t.Fatal(err)
			}
			css := strings.ReplaceAll(res.CSS, `\`, "")
			if isThere := strings.Contains(css, "."+tt.class); isThere != (want != "") || !strings.Contains(css, want) {
				t.Errorf("with %q, %s is there: %v, and should be with %q", with, tt.class, isThere, want)
			}
			if len(res.Warnings) > 0 {
				t.Errorf("with %q: %q", with, res.Warnings)
			}
		}
	}
	if len(lines) > 0 {
		t.Errorf("this test doesn't try %q", lines)
	}
}

// examples has a class for each beginning of a name in the skill.
var examples = map[string]string{
	"inset-shadow-…": "inset-shadow-sm", "inset-ring-…": "inset-ring-2", "field-sizing-…": "field-sizing-content",
	"bg-radial-…": "bg-radial-[at_top]", "perspective-…": "perspective-near",
	"starting:…": "starting:flex", "not-hover:…": "not-hover:flex", "nth-3:…": "nth-3:flex", "inert:…": "inert:flex",
	"text-shadow-…": "text-shadow-lg", "mask-…": "mask-t-from-50%",
	"pointer-coarse:…": "pointer-coarse:flex", "user-invalid:…": "user-invalid:flex", "noscript:…": "noscript:flex",
	"mauve-…": "bg-mauve-500", "olive-…": "bg-olive-500", "mist-…": "bg-mist-500", "taupe-…": "bg-taupe-500",
	"pbs-…": "pbs-4", "mbe-…": "mbe-4", "inset-s-…": "inset-s-4", "inline-…": "inline-4", "max-block-…": "max-block-4",
	"scrollbar-thumb-…": "scrollbar-thumb-red-500", "scrollbar-track-…": "scrollbar-track-red-500", "scrollbar-gutter-…": "scrollbar-gutter-stable",
	"zoom-…": "zoom-50", "tab-…": "tab-4",
}

// TestSkillAddsNothing builds a project with the skill in it and without. Tailwind 4 looks for class
// names in all texts of a project, so a word such as "table" or an example in the skill would add CSS
// to every stylesheet. The patterns of Tailwind 3 leave out folders such as .claude.
func TestSkillAddsNothing(t *testing.T) {
	text := skillText(t)
	for _, tt := range []struct {
		name   string
		isRead int // how many copies of the skill
		files  map[string]string
	}{
		{"Tailwind 4", 2, map[string]string{"input.css": `@import "tailwindcss";`}},
		{"plugins", 2, map[string]string{"input.css": `@import "tailwindcss"; @import "tw-animate-css"; @import "go4wind/extra.css";
@plugin "daisyui"; @plugin "@tailwindcss/typography"; @plugin "@tailwindcss/forms"; @plugin "@tailwindcss/aspect-ratio"; @plugin "@tailwindcss/container-queries";`}},
		{"tailwindcss-animate", 2, map[string]string{"input.css": `@import "tailwindcss"; @plugin "tailwindcss-animate";`}},
		{"Tailwind 3", 0, map[string]string{
			"input.css":          "@tailwind base; @tailwind components; @tailwind utilities;",
			"tailwind.config.js": `module.exports = { content: ["./**/*.{html,md}"], plugins: [` + plugins3() + `] }`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, text string) {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for name, text := range tt.files {
				write(name, text)
			}
			write("page.html", `<p class="p-4">`)
			build := func() go4wind.Result {
				res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "input.css")})
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			before := build()
			write(".claude/skills/go4wind/SKILL.md", text)
			write(".agents/skills/go4wind/SKILL.md", text)
			after := build()
			if len(after.Files) != len(before.Files)+tt.isRead {
				t.Fatalf("the build reads %q", after.Files)
			}
			classes := func(css string) map[string]bool {
				found := map[string]bool{}
				for _, name := range regexp.MustCompile(`\.[a-z][\w-]*`).FindAllString(css, -1) {
					found[name] = true
				}
				return found
			}
			if after.CSS != before.CSS {
				old := classes(before.CSS)
				var added []string
				for name := range classes(after.CSS) {
					if !old[name] {
						added = append(added, name)
					}
				}
				t.Errorf("the skill adds %d characters of CSS, for %q", len(after.CSS)-len(before.CSS), added)
			}

			var out, errs bytes.Buffer
			if status := runCheck(go4wind.Options{}, []string{"-cwd", dir, "-i", "input.css"}, &out, &errs); status != 0 {
				t.Errorf("the check ends with status %d:\n%s%s", status, out.String(), errs.String())
			}
		})
	}
}

// plugins3 returns the plugins for Tailwind 3 that are part of go4wind, for a config.
func plugins3() string {
	var list []string
	for _, name := range tailwind.PluginNames() {
		list = append(list, `require("`+name+`")`)
	}
	return strings.Join(list, ", ")
}
