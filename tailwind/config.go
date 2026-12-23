package tailwind

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Config is a resolved Tailwind configuration (theme fully resolved, as
// tailwindcss/resolveConfig returns it). Colours written as functions are
// ColorFunc leaves of Theme.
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
func LoadResolvedConfig(data []byte) (*Config, error) {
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
	c := &Config{Separator: ":", Important: false, DarkMode: "media"}
	if t, ok := o.Get("theme"); ok {
		c.Theme, _ = t.(*Obj)
	}
	if c.Theme == nil {
		return nil, fmt.Errorf("config: no theme")
	}
	if p, ok := o.Get("prefix"); ok {
		c.Prefix, _ = p.(string)
	}
	if s, ok := o.Get("separator"); ok {
		if str, ok := s.(string); ok && str != "" {
			c.Separator = str
		}
	}
	if i, ok := o.Get("important"); ok && i != nil {
		c.Important = i
	}
	if d, ok := o.Get("darkMode"); ok && d != nil {
		c.DarkMode = d
	}
	if ct, ok := o.Get("content"); ok {
		c.Content = contentFiles(ct)
		c.RawContent = rawContent(ct)
	}
	if f, ok := o.Get("future"); ok {
		c.Future, c.FutureAll = flags(f)
	}
	if e, ok := o.Get("experimental"); ok {
		c.Experiment, c.ExpAll = flags(e)
	}
	if cp, ok := o.Get("corePlugins"); ok {
		if arr, ok := cp.([]any); ok {
			for _, x := range arr {
				if s, ok := x.(string); ok {
					c.CorePlugins = append(c.CorePlugins, s)
				}
			}
		}
	}
	if sl, ok := o.Get("safelist"); ok {
		if arr, ok := sl.([]any); ok {
			for _, x := range arr {
				switch e := x.(type) {
				case string:
					c.Safelist = append(c.Safelist, e)
				case SafelistPattern:
					c.SafelistPatterns = append(c.SafelistPatterns, e)
				}
			}
		}
	}
	if bl, ok := o.Get("blocklist"); ok {
		if arr, ok := bl.([]any); ok {
			for _, x := range arr {
				if s, ok := x.(string); ok {
					c.Blocklist = append(c.Blocklist, s)
				}
			}
		}
	}
	return c, nil
}

func contentFiles(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	case *Obj:
		if f, ok := x.Get("files"); ok {
			return contentFiles(f)
		}
	}
	return out
}

// rawContent returns the content entries given as text ({raw, extension}).
func rawContent(v any) []RawContent {
	var out []RawContent
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			o, _ := e.(*Obj)
			raw, _ := o.Get("raw")
			if s, ok := raw.(string); ok {
				extension, _ := o.M["extension"].(string)
				out = append(out, RawContent{Raw: s, Extension: extension})
			}
		}
	case *Obj:
		if f, ok := x.Get("files"); ok {
			return rawContent(f)
		}
	}
	return out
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

var toPathRe = regexp.MustCompile(`\.|[\[\]]`)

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
