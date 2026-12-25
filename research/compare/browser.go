package main

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"html"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
)

// browser downloads the projects of a survey that load Tailwind in the browser
// and in no other way. It writes a stylesheet for each, and for version 3 a
// config, with what their pages give to the script, and prints what that was.
func browser(surveys []string, dir string) error {
	var list []row
	for _, survey := range surveys {
		f, err := os.Open(survey)
		if err != nil {
			return err
		}
		rows, err := csv.NewReader(f).ReadAll()
		f.Close()
		if err != nil {
			return err
		}
		install := slices.Index(rows[0], "install")
		for _, r := range rows[1:] {
			if r[install] == "cdn" {
				list = append(list, row{r[0], r[1]})
			}
		}
	}
	slices.SortFunc(list, func(a, b row) int { return cmp.Compare(a.module, b.module) })
	list = slices.CompactFunc(list, func(a, b row) bool { return a.module == b.module })

	var mu sync.Mutex
	var done sync.WaitGroup
	var jobs []job
	var found []page
	work := make(chan row)
	for range 8 {
		done.Go(func() {
			for r := range work {
				pages, more, err := browserProject(r, dir)
				mu.Lock()
				if err != nil {
					fmt.Fprintf(os.Stderr, "%s: %v\n", r.module, err)
				}
				found, jobs = append(found, pages...), append(jobs, more...)
				mu.Unlock()
			}
		})
	}
	for _, r := range list {
		work <- r
	}
	close(work)
	done.Wait()

	slices.SortFunc(found, func(a, b page) int {
		return cmp.Or(cmp.Compare(a.module, b.module), cmp.Compare(a.file, b.file))
	})
	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(out, "module\tversion\tpages\tconfig\tstyle\tplugins\tfile")
	for _, p := range found {
		fmt.Fprintf(out, "%s\t%s\t%d\t%d\t%d\t%s\t%s\n", p.module, p.tailwind, p.pages, len(p.config), len(p.style), cmp.Or(strings.Join(p.plugins, ","), "-"), p.file)
	}
	out.Flush()
	return writeJobs(dir, len(list), jobs)
}

// page is what one or more pages of a project give to the script.
type page struct {
	module, file string
	pages        int
	tailwind     string // version: "3" or "4"
	config       string // the object that they assign to tailwind.config
	style        string // of <style type="text/tailwindcss">
	plugins      []string
}

var (
	script3 = regexp.MustCompile(`cdn\.tailwindcss\.com[^"'\s>]*`)
	script4 = regexp.MustCompile(`@tailwindcss/browser[^"'\s>]*`)
	assign  = regexp.MustCompile(`tailwind\.config\s*=\s*\{`)
	style   = regexp.MustCompile(`(?s)<style[^>]*type=["']text/tailwindcss["'][^>]*>(.*?)</style>`)
	asked   = regexp.MustCompile(`plugins=([\w,-]+)`)
	pages   = []string{".templ", ".html", ".gohtml", ".tmpl", ".htm", ".tpl", ".gotmpl", ".go", ".js", ".jet", ".hbs", ".django", ".md"}
)

func browserProject(r row, dir string) ([]page, []job, error) {
	name := strings.ReplaceAll(r.module, "/", "_")
	if _, err := download(r, dir, "0"); err != nil {
		return nil, nil, err
	}
	root := filepath.Join(dir, "p", name)
	var found []page
	err := filepath.WalkDir(root, func(file string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains(pages, path.Ext(file)) || strings.HasSuffix(file, "_templ.go") {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		text := string(data)
		p := page{module: r.module, pages: 1}
		var src string
		if src = script3.FindString(text); src != "" {
			p.tailwind = "3"
		} else if src = script4.FindString(text); src != "" {
			p.tailwind = "4"
		} else {
			return nil
		}
		p.file, _ = filepath.Rel(root, file)
		if m := asked.FindStringSubmatch(html.UnescapeString(src)); m != nil {
			p.plugins = strings.Split(m[1], ",")
		}
		if at := assign.FindStringIndex(text); at != nil {
			p.config = object(text[at[1]-1:])
		}
		for _, m := range style.FindAllStringSubmatch(text, -1) {
			p.style += strings.TrimSpace(m[1]) + "\n"
		}
		for i := range found {
			if o := &found[i]; o.tailwind == p.tailwind && o.config == p.config && o.style == p.style && slices.Equal(o.plugins, p.plugins) {
				o.pages++
				return nil
			}
		}
		found = append(found, p)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	var jobs []job
	for i, p := range found {
		in := fmt.Sprintf("go4wind-%d", i)
		if err := os.MkdirAll(filepath.Join(root, in), 0o755); err != nil {
			return nil, nil, err
		}
		j := job{Name: fmt.Sprintf("%s@%d.css", name, i), Module: r.module, Version: r.version, Dir: path.Join("p", name, in), Input: "input.css"}
		css := `@import "tailwindcss" source("..");` + "\n" + p.style
		if p.tailwind == "3" {
			css = "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n" + p.style
			if strings.Contains(p.style, "@tailwind ") {
				css = p.style
			}
			j.Config = "tailwind.config.js"
			if err := os.WriteFile(filepath.Join(root, in, j.Config), []byte(p.module3()), 0o644); err != nil {
				return nil, nil, err
			}
		} else if strings.Contains(p.style, "@import") && strings.Contains(p.style, "tailwindcss") {
			css = p.style
		}
		if err := os.WriteFile(filepath.Join(root, in, j.Input), []byte(css), 0o644); err != nil {
			return nil, nil, err
		}
		jobs = append(jobs, j)
	}
	return found, jobs, nil
}

// module3 returns a config file for version 3 with what the page has.
func (p *page) module3() string {
	var b strings.Builder
	if strings.Contains(p.config, "tailwind.") { // the script's own names
		b.WriteString("const tailwind = { colors: require('tailwindcss/colors'), defaultTheme: require('tailwindcss/defaultTheme'), plugin: require('tailwindcss/plugin') }\n")
	}
	fmt.Fprintf(&b, "const page = %s\n", cmp.Or(p.config, "{}"))
	b.WriteString("module.exports = {\n  ...page,\n  content: ['../**/*.{templ,go,html,gohtml,tmpl,htm,tpl,gotmpl,js,jet,hbs,django}'],\n  plugins: [\n    ...(page.plugins || []),\n")
	for _, name := range p.plugins {
		fmt.Fprintf(&b, "    require('@tailwindcss/%s'),\n", name)
	}
	b.WriteString("  ],\n}\n")
	return b.String()
}

// object returns the JavaScript object that a text starts with.
func object(text string) string {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if depth--; depth == 0 {
				return text[:i+1]
			}
		case '"', '\'', '`':
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		case '/':
			if strings.HasPrefix(text[i:], "//") {
				end := strings.IndexByte(text[i:], '\n')
				if end < 0 {
					return ""
				}
				i += end
			} else if strings.HasPrefix(text[i:], "/*") {
				end := strings.Index(text[i:], "*/")
				if end < 0 {
					return ""
				}
				i += end + 1
			}
		}
	}
	return ""
}
