package tailwind

import (
	"fmt"
	"os"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Config is a resolved Tailwind configuration (theme fully resolved, as
// tailwindcss/resolveConfig returns it). Colours written as functions are
// ColorFunc leaves of Theme. LoadConfigFile reads one from a project's config
// file, ResolveConfig makes one from a config written in Go.
type Config struct {
	Theme      *Obj
	Prefix     string
	Important  any // false, true or a selector string
	Separator  string
	DarkMode   any // "media", "class", "selector", []any{"class", ".dark"} ...
	Content    []string
	RawContent []RawContent
	Future     map[string]bool
	FutureAll  bool
	Experiment map[string]bool
	ExpAll     bool
	// CorePlugins is the list of enabled core plugins (nil = all).
	CorePlugins      []string
	Plugins          []Plugin
	Safelist         []string
	SafelistPatterns []SafelistPattern
	Blocklist        []string

	// Extract and Transform replace how class names are found in content, and
	// change content before that, by file extension ("DEFAULT": all others).
	Extract   map[string]func(content string) []string
	Transform map[string]func(content string) string
	// Warnings are what Tailwind prints about the config.
	Warnings []string

	contentRelative bool // content.relative: LoadConfigFile makes the globs absolute
	resolved        *Obj // the resolved config as an object, for config() in plugins
}

// Object returns the config as an object, as resolveConfig() returns it in
// JavaScript: keys that Tailwind does not know included, plugins left out.
func (c *Config) Object() *Obj {
	o := c.resolved
	if o == nil {
		o = NewObj("theme", c.Theme, "prefix", c.Prefix, "important", c.Important, "separator", c.Separator, "darkMode", c.DarkMode)
	}
	return o
}

// Plugin is a Tailwind plugin written in Go.
type Plugin func(api *PluginAPI)

// LoadResolvedConfigFile reads a JSON export of a resolved config
// (see reference/export-config.cjs).
func LoadResolvedConfigFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadResolvedConfig(data)
}

// LoadResolvedConfig parses a JSON export of a resolved config.
func LoadResolvedConfig(data []byte) (cfg *Config, err error) {
	defer catchBuildError(&err)
	v, err := ParseJSON(data)
	if err != nil {
		return nil, err
	}
	o, ok := v.(*Obj)
	if !ok {
		return nil, fmt.Errorf("config: not an object")
	}
	if err := decodeExport(o); err != nil {
		return nil, err
	}
	r := &configResolver{}
	cfg = r.newConfig(o)
	if cfg.Theme == nil {
		return nil, fmt.Errorf("config: no theme")
	}
	cfg.Warnings = r.warnings
	return cfg, nil
}

func flags(v any) (map[string]bool, bool) {
	if s, ok := v.(string); ok && s == "all" {
		return nil, true
	}
	m := map[string]bool{}
	if o, ok := v.(*Obj); ok {
		for _, k := range o.Keys {
			if b, ok := o.M[k].(bool); ok {
				m[k] = b
			}
		}
	}
	return m, false
}

var flagDefaults = map[string]bool{
	"optimizeUniversalDefaults":             false,
	"generalizedModifiers":                  true,
	"disableColorOpacityUtilitiesByDefault": false,
	"relativeContentPathsByDefault":         false,
}

// flagEnabled mirrors featureFlags.flagEnabled.
func (c *Config) flagEnabled(flag string) bool {
	switch flag {
	case "hoverOnlyWhenSupported", "respectDefaultRingColorOpacity", "disableColorOpacityUtilitiesByDefault", "relativeContentPathsByDefault":
		if c.FutureAll {
			return true
		}
		if v, ok := c.Future[flag]; ok {
			return v
		}
		return flagDefaults[flag]
	case "optimizeUniversalDefaults", "generalizedModifiers":
		if c.ExpAll {
			return true
		}
		if v, ok := c.Experiment[flag]; ok {
			return v
		}
		return flagDefaults[flag]
	}
	return false
}

var toPathRe = lazyregexp.New(`\.|[\[\]]`)

// toPath splits "a.b[1].c" or "spacing[2.5]" into parts.
func toPath(path string) []string {
	// split on "." not inside [...] and on brackets
	var parts []string
	cur := strings.Builder{}
	inBracket := false
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch {
		case c == '[':
			inBracket = true
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		case c == ']':
			inBracket = false
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		case c == '.' && !inBracket && !dotInsideLaterBracket(path, i):
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	_ = toPathRe
	return parts
}

// dotInsideLaterBracket implements the (?![^\[]*\]) lookahead: a dot is not a
// separator when a "]" follows before any "[".
func dotInsideLaterBracket(s string, i int) bool {
	for j := i + 1; j < len(s); j++ {
		if s[j] == '[' {
			return false
		}
		if s[j] == ']' {
			return true
		}
	}
	return false
}
