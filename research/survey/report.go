package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strings"
)

// report prints what the rows of a survey add up to, as Markdown.
func report(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return err
	}
	column := map[string]int{}
	for i, name := range rows[0] {
		column[name] = i
	}
	type filter func(row []string) bool
	has := func(name string, values ...string) filter {
		return func(row []string) bool {
			for _, field := range strings.Fields(row[column[name]]) {
				if slices.Contains(values, field) {
					return true
				}
			}
			return false
		}
	}
	count := func(rows [][]string, f filter) int {
		n := 0
		for _, row := range rows {
			if f(row) {
				n++
			}
		}
		return n
	}
	only := func(rows [][]string, f filter) [][]string {
		var some [][]string
		for _, row := range rows {
			if f(row) {
				some = append(some, row)
			}
		}
		return some
	}
	percent := func(n, of int) string {
		if of == 0 {
			return "0"
		}
		return fmt.Sprintf("%d (%d%%)", n, (n*100+of/2)/of)
	}

	all := rows[1:]
	readable := only(all, func(row []string) bool { return row[column["problem"]] == "" })
	pages := only(readable, func(row []string) bool { return row[column["templ"]] != "0" || row[column["html"]] != "0" })
	tailwind := only(readable, func(row []string) bool { return row[column["tailwind"]] != "" })
	fmt.Printf("%d modules, %d readable, %d with templ or HTML templates, %d with Tailwind\n\n", len(all), len(readable), len(pages), len(tailwind))

	periods := []struct {
		name string
		rows [][]string
	}{
		{"all", tailwind},
		{"last changed in 2026", only(tailwind, func(row []string) bool { return row[column["time"]] >= "2026" })},
		{"last changed in 2025", only(tailwind, func(row []string) bool { return strings.HasPrefix(row[column["time"]], "2025") })},
		{"before", only(tailwind, func(row []string) bool { return row[column["time"]] < "2025" })},
	}
	print := func(title string, lines []string, f func(line string) filter) {
		fmt.Printf("| %s |", title)
		for _, period := range periods {
			fmt.Printf(" %s |", period.name)
		}
		fmt.Printf("\n|---|%s\n", strings.Repeat("---:|", len(periods)))
		for _, line := range lines {
			fmt.Printf("| %s |", line)
			for _, period := range periods {
				fmt.Printf(" %s |", percent(count(period.rows, f(line)), len(period.rows)))
			}
			fmt.Println()
		}
		fmt.Println()
	}
	// The ways that need Node, and those that need another program.
	node, other := has("install", "npm", "vite", "postcss", "npx"), has("install", "standalone", "path", "wrapper")
	alone := func(row []string) bool { return row[column["front"]] == "0" && !has("install", "npm")(row) }
	groups := map[string]filter{
		"with Node": node,
		"with Node, needed for nothing else": func(row []string) bool {
			return node(row) && (has("only_node", "true")(row) || alone(row))
		},
		"with a program and no Node":   func(row []string) bool { return other(row) && !node(row) },
		"only as a script in the page": func(row []string) bool { return row[column["install"]] == "cdn" },
		"not found out":                func(row []string) bool { return row[column["install"]] == "" },
	}
	print("How Tailwind gets there", []string{"with Node", "with Node, needed for nothing else", "with a program and no Node", "only as a script in the page", "not found out"},
		func(line string) filter { return groups[line] })
	official := []string{"@tailwindcss/typography", "@tailwindcss/forms", "@tailwindcss/aspect-ratio", "@tailwindcss/container-queries", "@tailwindcss/line-clamp"}
	needs := map[string]filter{
		"no plugin":      func(row []string) bool { return row[column["plugins"]] == "" },
		"Tailwind's own": has("plugins", official...),
		"daisyUI":        has("plugins", "daisyui", "daisyui/theme"),
		"any other package": func(row []string) bool {
			for _, name := range strings.Fields(row[column["plugins"]]) {
				if !slices.Contains(official, name) && !strings.HasPrefix(name, "daisyui") {
					return true
				}
			}
			return false
		},
	}
	print("Plugins", []string{"no plugin", "Tailwind's own", "daisyUI", "any other package"}, func(line string) filter { return needs[line] })
	print("Version", []string{"4", "3", "2", "1", "0", "?"}, func(line string) filter { return has("tailwind", line) })
	print("Tailwind from", installs, func(line string) filter { return has("install", line) })
	print("Pages in", []string{"templ", "html", "front"}, func(line string) filter {
		return func(row []string) bool { return row[column[line]] != "0" }
	})
	print("Also", []string{"only_node", "built"}, func(line string) filter { return has(line, "true") })
	print("Programs at once", []string{"0", "1", "2", "3"}, func(line string) filter { return has("watch", line) })
	print("Config", []string{"js", "cjs", "mjs", "ts", "css"}, func(line string) filter { return has("config", line) })

	plugins := map[string]int{}
	merge := map[string]int{}
	for _, row := range tailwind {
		for _, name := range strings.Fields(row[column["plugins"]]) {
			plugins[name]++
		}
		if name := row[column["merge"]]; name != "" {
			merge[name]++
		}
	}
	top := func(title string, counts map[string]int) {
		var names []string
		for name := range counts {
			names = append(names, name)
		}
		slices.SortFunc(names, func(a, b string) int {
			if counts[a] != counts[b] {
				return counts[b] - counts[a]
			}
			return strings.Compare(a, b)
		})
		fmt.Printf("| %s | Modules |\n|---|---:|\n", title)
		for _, name := range names[:min(len(names), 25)] {
			fmt.Printf("| `%s` | %s |\n", name, percent(counts[name], len(tailwind)))
		}
		fmt.Println()
	}
	top("Plugin or package in the config", plugins)
	top("Class merging", merge)
	return nil
}
