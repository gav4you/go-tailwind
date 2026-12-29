package upgrade

import "testing"

func TestPackage(t *testing.T) {
	p := Package{
		Tailwind: "4.3.5",
		Versions: map[string]string{"daisyui": "5.8.3", "prettier-plugin-tailwindcss": "0.7.0"},
		Added:    []string{"@tailwindcss/postcss", "@tailwindcss/cli", "@tailwindcss/cli"},
		Removed:  []string{"autoprefixer", "postcss-import"},
	}
	for _, c := range []struct{ name, src, want string }{
		{"as npm writes it", `{
  "name": "x",
  "scripts": { "css": "tailwindcss -i a.css" },
  "devDependencies": {
    "autoprefixer": "^10.4.19",
    "daisyui": "^4.12.10",
    "postcss": "^8.4.38",
    "prettier-plugin-tailwindcss": "^0.6.1",
    "tailwindcss": "^3.4.4"
  }
}
`, `{
  "name": "x",
  "scripts": { "css": "tailwindcss -i a.css" },
  "devDependencies": {
    "@tailwindcss/cli": "^4.3.5",
    "@tailwindcss/postcss": "^4.3.5",
    "daisyui": "^5.8.3",
    "postcss": "^8.4.38",
    "prettier-plugin-tailwindcss": "^0.7.0",
    "tailwindcss": "^4.3.5"
  }
}
`},
		{
			"on one line, with an exact version",
			`{"dependencies": {"tailwindcss": "3.4.1", "daisyui": "latest", "postcss-import": "16"}}`,
			`{"dependencies": {"@tailwindcss/cli": "4.3.5", "@tailwindcss/postcss": "4.3.5", "tailwindcss": "4.3.5", "daisyui": "latest"}}`,
		},
		{
			"in two sections, and nothing old",
			`{"dependencies": {"b": "1", "@tailwindcss/cli": "~4.0.0"}, "devDependencies": {"@tailwindcss/postcss": "^4.0.0", "daisyui": ">=5", "prettier-plugin-tailwindcss": "0.8.1", "tailwindcss": "~3.x"}}`,
			`{"dependencies": {"b": "1", "@tailwindcss/cli": "~4.0.0"}, "devDependencies": {"@tailwindcss/postcss": "^4.0.0", "daisyui": ">=5", "prettier-plugin-tailwindcss": "0.8.1", "tailwindcss": "~4.3.5"}}`,
		},
	} {
		if got, ok := p.Upgrade(c.src); !ok || got != c.want {
			t.Errorf("%s: %v\n%s\nwant\n%s", c.name, ok, got, c.want)
		}
	}
	for _, src := range []string{`{"dependencies": {"react": "18"}}`, `[]`, `{`, ``, `1; 2`} {
		if got, ok := p.Upgrade(src); ok || got != src {
			t.Errorf("%s: %s", src, got)
		}
	}
}
