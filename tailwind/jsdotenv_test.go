package tailwind

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestDotenv: a config that calls dotenv gets NODE_ENV from the file .env, and of all other
// variables there only an error that says where the value is.
func TestDotenv(t *testing.T) {
	t.Setenv("NODE_ENV", "")
	t.Setenv("FROM_OUTSIDE", "secret")
	for _, tt := range []struct{ env, src, want string }{
		{"NODE_ENV=production\n", "[process.env.NODE_ENV, process.env.NOT_THERE]", `["",null]`},
		{"A=1\r\nNODE_ENV=\"production\"\r\n# B=2\r\nC='a b'", "process.env.NODE_ENV", `"production"`},
		{"A=1 2\nNODE_ENV = test \nNODE_ENV=last", "[process.env.NODE_ENV, process.env.B ?? 'none']", `["last","none"]`},
		{"KEY=secret", "process.env.KEY", "process.env.KEY, which has a value in .env,"},
		{"export KEY=secret", "'KEY' in process.env", "process.env.KEY, which has a value in .env,"},
		{"FROM_OUTSIDE=x", "process.env.FROM_OUTSIDE", "process.env.FROM_OUTSIDE, which has a value in .env,"},
		{"OTHER=x", "process.env.FROM_OUTSIDE", "process.env.FROM_OUTSIDE, which has a value here,"},
		{"NODE_ENV=a # b", "process.env.NODE_ENV", "process.env.NODE_ENV, which has a value in .env,"}, // versions differ
		{"A=\"\nNODE_ENV=b\n\"", "process.env.NODE_ENV", "process.env.NODE_ENV, which has a value in .env,"},
		{"KEY=secret", "result.parsed", "dotenv.config().parsed"},
		{"KEY=secret", "result.error", "null"},
		{"", "[result.error.code, result.error instanceof Error]", `["ENOENT",true]`},
	} {
		for _, load := range []string{"const result = require('dotenv').config({ override: true })", "import dotenv from 'dotenv'\nconst result = dotenv.config({ path: ['.env'], override: 1 })"} {
			if tt.want == `["",null]` {
				load = strings.NewReplacer("override: true", "", "override: 1", "").Replace(load)
			}
			o, err := ReadConfigFile("tailwind.config.js", func(name string) ([]byte, error) {
				switch {
				case filepath.Base(name) == "tailwind.config.js":
					return []byte(load + "\nmodule.exports = { x: " + tt.src + " }"), nil
				case filepath.Base(name) == ".env" && tt.env != "":
					return []byte(tt.env), nil
				}
				return nil, fs.ErrNotExist
			})
			if err != nil {
				if !strings.Contains(err.Error(), ": "+tt.want+" can't be read without") {
					t.Errorf("%q with %s: %v", tt.env, tt.src, err)
				}
			} else if got := toJSON(t, o.lookup("x")); got != tt.want {
				t.Errorf("%q with %s: got %s, want %s", tt.env, tt.src, got, tt.want)
			}
		}
	}
	for _, path := range []string{"'~/.env'", "['.env', '~/.env']", "5", "new URL('.env', import.meta.url)"} {
		_, err := ReadConfigFile("tailwind.config.mjs", func(name string) ([]byte, error) {
			if filepath.Base(name) == "tailwind.config.mjs" {
				return []byte("import dotenv from 'dotenv'\ndotenv.config({ path: " + path + " })\nexport default {}"), nil
			}
			return nil, fs.ErrNotExist
		})
		if err == nil || !strings.Contains(err.Error(), ": dotenv with this path can't be read without") {
			t.Errorf("path: %s: %v", path, err)
		}
	}
}
