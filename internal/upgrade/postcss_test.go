package upgrade

import (
	"slices"
	"testing"
)

func TestPostCSSConfig(t *testing.T) {
	for _, c := range []struct {
		name, file, src, want string
		added, removed        []string
		config                string
		notes                 int
	}{
		{
			name: "as in Tailwind's documentation",
			src: `module.exports = {
  plugins: {
    'postcss-import': {},
    'tailwindcss/nesting': 'postcss-nesting',
    tailwindcss: {},
    autoprefixer: {},
  }
}
`,
			want: `module.exports = {
  plugins: {
    '@tailwindcss/postcss': {},
  }
}
`,
			removed: []string{"postcss-import", "autoprefixer"},
		},
		{
			name: "double quotes",
			src: `module.exports = {
  plugins: {
    "tailwindcss/nesting": {},
    "tailwindcss": {},
  },
}
`,
			want: `module.exports = {
  plugins: {
    "@tailwindcss/postcss": {},
  },
}
`,
		},
		{
			name: "with a plugin between that needs the imports",
			src:  `export default { plugins: { "postcss-import": {}, "postcss-mixins": {}, tailwindcss: {}, autoprefixer: { grid: true } } }`,
			want: `export default { plugins: { "postcss-import": {}, "postcss-mixins": {}, "@tailwindcss/postcss": {}, autoprefixer: { grid: true } } }`,
		},
		{
			name: "modules in a list",
			src: `// postcss.config.js
module.exports = {
  plugins: [
    require('postcss-import'), // Enables imports
    require('tailwindcss/nesting')(require('postcss-nesting')),
    require('tailwindcss'),
    require('autoprefixer'),
    ...(process.env.NODE_ENV === "production" ? [require("cssnano")({ preset: "default" })] : []),
  ]
}`,
			want: `// postcss.config.js
module.exports = {
  plugins: [
    require('@tailwindcss/postcss'),
    ...(process.env.NODE_ENV === "production" ? [require("cssnano")({ preset: "default" })] : []),
  ]
}`,
			removed: []string{"postcss-import", "autoprefixer"},
		},
		{
			name: "modules in variables",
			src: `const tailwindcss = require('tailwindcss');
const nesting = require('tailwindcss/nesting');
const autoprefixer = require('autoprefixer');

const config = {
	plugins: [
		nesting(),
		//Some plugins need to run before Tailwind,
		tailwindcss(),
		autoprefixer
	]
};

module.exports = config;
`,
			want: `const tailwindcss = require('@tailwindcss/postcss');

const config = {
	plugins: [
		//Some plugins need to run before Tailwind,
		tailwindcss()
	]
};

module.exports = config;
`,
			removed: []string{"autoprefixer"},
		},
		{
			name: "imports",
			src: `import tailwindcss from "tailwindcss"
import nesting from "tailwindcss/nesting"
import autoprefixer from "autoprefixer"
import { defineConfig } from "vite"

export default defineConfig({
  css: { postcss: { plugins: [nesting, tailwindcss("./tailwind.admin.js"), autoprefixer()] } },
})
`,
			want: `import tailwindcss from "@tailwindcss/postcss"
import { defineConfig } from "vite"

export default defineConfig({
  css: { postcss: { plugins: [tailwindcss()] } },
})
`,
			removed: []string{"autoprefixer"},
			config:  "./tailwind.admin.js",
		},
		{
			name: "a config in the options",
			src: `const path = require("node:path");
module.exports = {
  plugins: {
    tailwindcss: {
      config: path.resolve(__dirname, "tailwind.config.js"),
    },
  },
};
`,
			want: `const path = require("node:path");
module.exports = {
  plugins: {
    "@tailwindcss/postcss": {},
  },
};
`,
			config: "tailwind.config.js",
		},
		{
			name:   "a config next to other options",
			src:    `module.exports = { plugins: [require('tailwindcss')({ config: './a.js', base: 'x' })] }`,
			want:   `module.exports = { plugins: [require('@tailwindcss/postcss')({ base: 'x' })] }`,
			config: "./a.js",
		},
		{
			name:    "names, as Next.js has them",
			src:     `module.exports = { plugins: ["tailwindcss/nesting", ["tailwindcss", {}], ["autoprefixer", { flexbox: true }], "autoprefixer"] }`,
			want:    `module.exports = { plugins: [["@tailwindcss/postcss", {}], ["autoprefixer", { flexbox: true }]] }`,
			removed: []string{"autoprefixer"},
		},
		{
			name: "JSON",
			file: ".postcssrc",
			src: `{
  "plugins": {
    "postcss-import": {},
    "tailwindcss": {},
    "autoprefixer": {}
  }
}
`,
			want: `{
  "plugins": {
    "@tailwindcss/postcss": {}
  }
}
`,
			removed: []string{"postcss-import", "autoprefixer"},
		},
		{
			name: "a function, and a variable that something else uses",
			file: "postcss.config.ts",
			src: `import autoprefixer from 'autoprefixer'
console.log(autoprefixer)
export default () => ({ plugins: [require('tailwindcss').default, autoprefixer] })
`,
			want: `import autoprefixer from 'autoprefixer'
console.log(autoprefixer)
export default () => ({ plugins: [require('@tailwindcss/postcss').default] })
`,
			removed: []string{"autoprefixer"},
		},
		{
			name: "nesting that is no item of the list",
			src: `const nesting = process.env.X ? require('tailwindcss/nesting') : null
module.exports = { plugins: [require('tailwindcss'), nesting] }`,
			want: `const nesting = process.env.X ? require('tailwindcss/nesting') : null
module.exports = { plugins: [require('@tailwindcss/postcss'), nesting] }`,
			notes: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := c.file
			if file == "" {
				file = "postcss.config.js"
			}
			p, ok := PostCSSConfig(file, c.src)
			if !ok {
				t.Fatal("is no config")
			}
			if p.Text != c.want {
				t.Errorf("got\n%s\nwant\n%s", p.Text, c.want)
			}
			if !slices.Equal(p.Added, []string{"@tailwindcss/postcss"}) || !slices.Equal(p.Removed, c.removed) || p.Config != c.config || len(p.Notes) != c.notes {
				t.Errorf("%+v", p)
			}
		})
	}
	for name, src := range map[string]string{
		"package.json":      `{"devDependencies": {"tailwindcss": "^3.4.1", "autoprefixer": "10"}}`,
		"vite.config.js":    `import tailwindcss from "@tailwindcss/vite"; export default { plugins: [tailwindcss()] }`,
		"postcss.config.js": `module.exports = { plugins: [require("autoprefixer")] }`,
		"broken.js":         `module.exports = {`,
	} {
		if p, ok := PostCSSConfig(name, src); ok || p.Text != src {
			t.Errorf("%s: %+v", name, p)
		}
	}
}
