package go4wind

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// The files of each side that can hold class names.
const (
	goContent       = "./**/*.{templ,go,gohtml,gotmpl,tmpl,tpl,html}"
	frontendContent = "**/*.{html,js,jsx,mjs,cjs,ts,tsx,mts,cts,vue,svelte,astro,md,mdx}"
)

// addFrontends returns the globs that scan a Go project together with the
// front ends in o.Frontend: the given ones, which are Options.Content or those
// of the config file, and what Options.Frontend says.
//
// A folder that is left out is still scanned for a glob that starts in it,
// such as ./node_modules/flowbite/**/*.js.
func (o Options) addFrontends(globs []string, config string) []string {
	if len(o.Frontend) == 0 {
		return globs
	}
	own := "" // the front end that the globs describe
	if o.Content == nil && len(globs) > 0 {
		own = o.frontendOf(config)
	}
	var out []string
	for _, g := range globs {
		out = append(out, rebase(g, own))
	}
	out = append(out, goContent, "!./**/node_modules")
	for _, f := range o.Frontend {
		f = slashPath(f)
		dir := tailwind.EscapeGlob(f)
		if f != own {
			// Scripts in public and static are ready to serve: libraries and
			// builds, with much in them that looks like a class.
			out = append(out, dir+"/"+frontendContent, "!"+dir+"/{public,static}/**/*.{js,mjs,cjs}")
		}
		out = append(out, "!"+dir+"/**/node_modules", "!"+dir+"/{dist,build,out,coverage}")
	}
	return out
}

// frontendSources returns the folders of both sides, for Tailwind 4. It finds
// the files in them by itself. They are there also when the stylesheet names
// only one side, as that of a front end can do with `source(…)`.
func (o Options) frontendSources() []tailwind4.Source {
	if len(o.Frontend) == 0 {
		return nil
	}
	sources := []tailwind4.Source{{Base: o.Dir, Pattern: "**/*"}}
	for _, f := range o.Frontend {
		sources = append(sources, tailwind4.Source{Base: o.frontendPath(f), Pattern: "**/*"})
	}
	return sources
}

func slashPath(p string) string { return filepath.ToSlash(filepath.Clean(p)) }

// checkFrontends returns an error for a front end that isn't there, because
// the stylesheet would lack its classes.
func (o Options) checkFrontends() error {
	for _, f := range o.Frontend {
		if st, err := os.Stat(o.frontendPath(f)); err != nil || !st.IsDir() {
			return fmt.Errorf("go4wind: front end %q: there is no such folder", f)
		}
	}
	return nil
}

func (o Options) frontendPath(f string) string {
	if filepath.IsAbs(f) {
		return f
	}
	return filepath.Join(o.Dir, f)
}

// frontendOf returns the front end that the config file is in, or "".
func (o Options) frontendOf(config string) string {
	if config == "" {
		return ""
	}
	config, err := filepath.Abs(config)
	if err != nil {
		return ""
	}
	for _, f := range o.Frontend {
		dir, err := filepath.Abs(o.frontendPath(f))
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(dir, config); err == nil && filepath.IsLocal(rel) {
			return slashPath(f)
		}
	}
	return ""
}

// rebase makes a glob that is relative to dir start where dir does.
func rebase(glob, dir string) string {
	not := ""
	if strings.HasPrefix(glob, "!") && !strings.HasPrefix(glob, "!(") {
		not, glob = "!", glob[1:]
	}
	if dir == "" || jsmodule.IsAbs(glob) {
		return not + glob
	}
	return not + filepath.ToSlash(filepath.Join(tailwind.EscapeGlob(dir), glob))
}
