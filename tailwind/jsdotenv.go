package tailwind

// The package dotenv, which takes variables of the environment from a file .env. Like the
// others, these can be secrets, so a config only learns what environment tells it.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// dotenvConfig is the module that calls config() when it is imported.
const dotenvConfig = "dotenv/config"

func dotenvModule() *Obj {
	o := ownObj()
	for _, name := range strings.Fields("configDotenv config") {
		o.Set(name, &jsNative{name: name, partly: true, call: readDotenv})
	}
	for _, name := range strings.Fields("_configVault _parseVault decrypt parse populate") {
		o.Set(name, notHere("dotenv."+name))
	}
	return o
}

var (
	// dotenvName finds what can be a variable in a file for any version of dotenv.
	dotenvName = lazyregexp.New(`(?m)^[\s\x{feff}]*(?:export\s+)?([\w.-]+)(?:\s*=|:\s)`)
	// dotenvPlain matches a file that all versions read alike, and dotenvValue its lines.
	dotenvPlain = lazyregexp.New(`^(?:[ \t]*(?:#[^\r\n]*|[\w.-]+[ \t]*=(?:[^#'"` + "`" + `\\\r\n]*|[ \t]*"[^"\\\r\n]*"[ \t]*|[ \t]*'[^'\\\r\n]*'[ \t]*))?(?:\r?\n|$))*$`)
	dotenvValue = lazyregexp.New(`(?m)^[ \t]*([\w.-]+)[ \t]*=[ \t]*["']?([^\r\n]*?)["']?[ \t]*\r?$`)
)

// dotenvVariable is a variable in such a file.
type dotenvVariable struct {
	file, value string
	known       bool // whether value is the one
}

// readDotenv is dotenv.config(options).
func readDotenv(c *jsCall) any {
	r, override := c.m.run, false
	r.nodeProcess()
	c.m.environment(c.at, "DOTENV_KEY")
	paths := []any{".env"}
	if o := c.arg(0); !isNullish(o) {
		for _, name := range []string{"processEnv", "DOTENV_KEY"} {
			if !isNullish(c.m.property(o, name, c.at)) {
				c.m.unsupported(c.at, "dotenv with the option "+name)
			}
		}
		override = truthy(c.m.property(o, "override", c.at))
		if path := c.m.property(o, "path", c.at); truthy(path) {
			isList := false
			if paths, isList = listOf(path); !isList {
				paths = []any{path}
			}
		}
	}
	found, result := map[string]dotenvVariable{}, ownObj("parsed", &jsGetter{m: c.m, at: jsread.At(c.at.Offset()), no: "dotenv.config().parsed"})
	for _, path := range paths {
		file, ok := path.(string)
		if !ok || strings.HasPrefix(file, "~") {
			c.m.unsupported(c.at, "dotenv with this path")
		}
		abs, err := jsmodule.Resolve(file)
		if err != nil {
			c.m.reject(c.at, "%v", err)
		}
		data, err := r.finder.Read(filepath.FromSlash(abs))
		if err != nil {
			code := ""
			if errors.Is(err, fs.ErrNotExist) {
				code = "ENOENT"
			}
			result.Set("error", errorValue(code))
			continue
		}
		text, here := string(data), map[string]dotenvVariable{}
		for _, line := range dotenvName.FindAllStringSubmatch(text, -1) {
			here[line[1]] = dotenvVariable{file: file}
		}
		if dotenvPlain.MatchString(text) {
			for _, line := range dotenvValue.FindAllStringSubmatch(text, -1) {
				here[line[1]] = dotenvVariable{file, line[2], true}
			}
		}
		for name, v := range here {
			if _, ok := found[name]; !ok || override {
				found[name] = v
			}
		}
	}
	for name, v := range found {
		_, isSet := os.LookupEnv(name)
		if (isSet || r.env.props.Has(name)) && !override {
			continue
		}
		if v.known && (name == "NODE_ENV" || slices.Contains(openVariables, name)) {
			r.env.props.Set(name, v.value)
			continue
		}
		r.env.props.drop(name)
		if r.dotenv == nil {
			r.dotenv = map[string]string{}
		}
		r.dotenv[name] = v.file
	}
	return result
}
