package go4wind

import (
	"strings"
	"testing"
)

// iconPlugin makes a class for each SVG file in a folder, as the plugins for icons do.
const iconPlugin = `const plugin = require('tailwindcss/plugin')
const fs = require('fs')
const path = require('path')

module.exports = plugin(({ matchComponents }) => {
  const dir = path.join(__dirname, 'icons')
  const values = Object.fromEntries(fs.readdirSync(dir).map((file) => [path.basename(file, '.svg'), file]))
  matchComponents({ icon: (file) => ({ '--icon': fs.readFileSync(path.join(dir, file), 'utf8').trim() }) }, { values })
})
`

// TestWatchIcons: Watch sees when a file is new in a folder that a plugin has listed,
// and when one has changed that it only read for a class.
func TestWatchIcons(t *testing.T) {
	for name, o := range map[string]Options{"Tailwind 3": {Version: 3}, "Tailwind 4": {Version: 4}} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, map[string]string{
				"icons.js": iconPlugin, "icons/a.svg": "<svg>a1</svg>\n", "page.html": "icon-a icon-b",
				"tailwind.config.js": "module.exports = { content: ['./page.html'], plugins: [require('./icons')] }\n",
				"app.css":            "@tailwind components;\n",
			})
			if o.Version == 4 {
				p.write("app.css", "@import 'tailwindcss/utilities' source(none);\n@source './page.html';\n@plugin './icons';\n")
			}
			o.Dir, o.Input = p.dir, p.path("app.css")
			w := watcher{b: NewBuilder(o)}
			want := func(changed, icons string) {
				t.Helper()
				e, report, wait := w.look()
				for wait == pause {
					e, report, wait = w.look()
				}
				if !report {
					t.Fatal("no event")
				}
				p.check(e, changed, "", "")
				got := []string{}
				for _, line := range strings.Split(e.CSS, "\n") {
					if _, icon, ok := strings.Cut(line, "--icon: "); ok {
						got = append(got, strings.TrimSuffix(icon, ";"))
					}
				}
				if got := strings.Join(got, " "); got != icons {
					t.Errorf("got %s, want %s", got, icons)
				}
			}
			want("", "<svg>a1</svg>")
			p.write("icons/b.svg", "<svg>b1</svg>")
			want("icons/", "<svg>a1</svg> <svg>b1</svg>")
			p.write("icons/a.svg", "<svg>a2</svg>")
			want("icons/a.svg", "<svg>a2</svg> <svg>b1</svg>")
			p.remove("icons/b.svg")
			want("icons/ icons/b.svg", "<svg>a2</svg>")
		})
	}
}
