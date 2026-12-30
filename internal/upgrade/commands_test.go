package upgrade

import (
	"slices"
	"testing"
)

func TestUpgradeCommands(t *testing.T) {
	for _, c := range []struct {
		name, file, src, want string
		found                 []Command // without Pos
		notes                 int
	}{
		{
			name: "npx", file: "Makefile",
			src:   "css:\n\t@npx tailwindcss -i ./in.css -o ./out.css --minify\n",
			want:  "css:\n\t@npx @tailwindcss/cli -i ./in.css -o ./out.css --minify\n",
			found: []Command{{Input: "./in.css", IsNpm: true}},
		},
		{
			name: "with a version, a config and the word build", file: "run.sh",
			src:   "npx --yes tailwindcss@3.4.17 build -c ./tailwind.config.js -i in.css -o out.css && echo done",
			want:  "npx --yes @tailwindcss/cli@4.3.5 build -i in.css -o out.css && echo done",
			found: []Command{{Input: "in.css", Config: "./tailwind.config.js", IsNpm: true}},
		},
		{
			name: "over several lines", file: "Dockerfile",
			src:   "RUN tailwindcss --config configs/tailwind.config.js \\\n  -i in.css \\\n  --config=x.js \\\n  -o out.css; ls\n",
			want:  "RUN tailwindcss \\\n  -i in.css \\\n  -o out.css; ls\n",
			found: []Command{{Input: "in.css", Config: "x.js"}},
		},
		{
			name: "scripts", file: "package.json",
			src:   `{"scripts": {"a": "tailwind -m -i ../in.css --output ../out.css", "b": "tailwindcss -i \"my in.css\" -c x.js --watch", "c": "npx tailwind -i ./a.css"}}`,
			want:  `{"scripts": {"a": "tailwindcss -m -i ../in.css --output ../out.css", "b": "tailwindcss -i \"my in.css\" --watch", "c": "npx @tailwindcss/cli -i ./a.css"}}`,
			found: []Command{{Input: "../in.css", IsNpm: true}, {Input: "my in.css", Config: "x.js", IsNpm: true}, {Input: "./a.css", IsNpm: true}},
		},
		{
			name: "in a text", file: ".air.toml",
			src:   "pre_cmd = [\"templ generate\", \"bunx tailwindcss -i ./main.css -o ./out.css -c tailwind.config.js\"]\n",
			want:  "pre_cmd = [\"templ generate\", \"bunx @tailwindcss/cli -i ./main.css -o ./out.css\"]\n",
			found: []Command{{Input: "./main.css", Config: "tailwind.config.js", IsNpm: true}},
		},
		{
			name: "variables", file: "Makefile",
			src:   "TAILWIND_VERSION := v3.4.1\ncss: bin/tailwindcss\n\t./bin/tailwindcss -c $(DIR)/tailwind.config.js -i $(call in,a) -o $(OUT)\n\t$(TAILWIND) -i a.css --config $(CONFIG)\n",
			want:  "TAILWIND_VERSION := v4.3.5\ncss: bin/tailwindcss\n\t./bin/tailwindcss -i $(call in,a) -o $(OUT)\n\t$(TAILWIND) -i a.css\n",
			found: []Command{{Input: "$(call in,a)", Config: "$(DIR)/tailwind.config.js"}, {Input: "a.css", Config: "$(CONFIG)"}},
		},
		{
			name: "downloads", file: "Dockerfile",
			src:   "ARG TAILWIND_VERSION=3.4.1\nRUN curl -sLO https://github.com/tailwindlabs/tailwindcss/releases/download/v3.4.17/tailwindcss-linux-x64\nRUN echo 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nRUN curl https://github.com/tailwindlabs/tailwindcss/releases/latest/download/tailwindcss-linux-armv7\nRUN npm install -D tailwindcss@3\n",
			want:  "ARG TAILWIND_VERSION=4.3.5\nRUN curl -sLO https://github.com/tailwindlabs/tailwindcss/releases/download/v4.3.5/tailwindcss-linux-x64\nRUN echo 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nRUN curl https://github.com/tailwindlabs/tailwindcss/releases/latest/download/tailwindcss-linux-armv7\nRUN npm install -D tailwindcss@4.3.5\n",
			notes: 2,
		},
		{
			name: "YAML", file: "Taskfile.yml",
			src:   "vars:\n  TAILWIND_VERSION: 3.4.17\ntasks:\n  css: pnpm exec tailwindcss -i a.css --content './web/**/*.html' --postcss\n",
			want:  "vars:\n  TAILWIND_VERSION: 4.3.5\ntasks:\n  css: pnpm exec tailwindcss -i a.css --content './web/**/*.html' --postcss\n",
			found: []Command{{Input: "a.css"}},
			notes: 2,
		},
		{
			name: "lists of words", file: "gen.go",
			src:  `cmd := exec.Command("npx", "tailwindcss", "-i", "a.css"); exec.Command("npx", "--yes", "tailwindcss@3.4.1", "-i")`,
			want: `cmd := exec.Command("npx", "@tailwindcss/cli", "-i", "a.css"); exec.Command("npx", "--yes", "@tailwindcss/cli@4.3.5", "-i")`,
		},
		{
			name: "one for another stylesheet", file: "Makefile",
			src:   "\tnpx tailwindcss -c x.js -i other.css\n",
			want:  "\tnpx tailwindcss -c x.js -i other.css\n",
			found: []Command{{Input: "other.css", Config: "x.js", IsNpm: true}},
		},
		{
			name: "no commands", file: "README.md",
			src:  "Made with tailwindcss - a framework. Run `npx tailwindcss init`. pkgs.tailwindcss_3, tailwindcss: 4\n",
			want: "Made with tailwindcss - a framework. Run `npx tailwindcss init`. pkgs.tailwindcss_4, tailwindcss: 4\n",
		},
		{
			name: "in Markdown", file: "README.md",
			src:   "Run `npx tailwindcss -i 'a.css' -c 'b.js'` or\r\n\r\n    tailwindcss.exe -c b.js \\\r\n      -i a.css\r\n",
			want:  "Run `npx @tailwindcss/cli -i 'a.css'` or\r\n\r\n    tailwindcss.exe \\\r\n      -i a.css\r\n",
			found: []Command{{Input: "a.css", Config: "b.js", IsNpm: true}, {Input: "a.css", Config: "b.js"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !HasCommands(c.file) {
				t.Error("is no file for commands")
			}
			got := UpgradeCommands(c.file, c.src, "4.3.5", func(c Command) bool { return c.Input != "other.css" })
			if got.Text != c.want {
				t.Errorf("got\n%s\nwant\n%s", got.Text, c.want)
			}
			for i := range got.Found {
				if at := got.Found[i].Pos; at <= 0 || at >= len(c.src) {
					t.Error(at)
				}
				got.Found[i].Pos = 0
			}
			if !slices.Equal(got.Found, c.found) || len(got.Notes) != c.notes {
				t.Errorf("%+v", got)
			}
		})
	}
	for _, name := range []string{"pnpm-lock.yaml", "index.html", "main.js", "input.css", "data.json"} {
		if HasCommands(name) {
			t.Error(name)
		}
	}
}
