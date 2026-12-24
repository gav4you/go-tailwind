package main

import (
	"fmt"
	"slices"
	"time"
)

// speed prints how long some tools took for the stylesheets that all of them
// build, and how much memory they used, as a Markdown table. Build them one at
// a time for this, with -j 1.
func speed(root string, tools []string, only string) error {
	jobs, err := readJobs(root, only)
	if err != nil {
		return err
	}
	results := map[string]map[string]result{}
	for _, tool := range tools {
		if results[tool], err = readResults(root, tool); err != nil {
			return err
		}
	}
	jobs = slices.DeleteFunc(jobs, func(j job) bool {
		return slices.ContainsFunc(tools, func(tool string) bool {
			r, ok := results[tool][j.Name]
			return !ok || r.Error != ""
		})
	})
	if len(jobs) == 0 {
		return fmt.Errorf("no stylesheet was built by all of %q", tools)
	}

	fmt.Printf("%d stylesheets\n\n", len(jobs))
	fmt.Println("| Program | Half take at most | 9 of 10 take at most | Longest | Memory, half need at most | Most memory |")
	fmt.Println("|---|---:|---:|---:|---:|---:|")
	for _, tool := range tools {
		var took []time.Duration
		var memory []int64
		for _, j := range jobs {
			took = append(took, results[tool][j.Name].Took)
			memory = append(memory, results[tool][j.Name].Memory)
		}
		slices.Sort(took)
		slices.Sort(memory)
		last := len(jobs) - 1
		fmt.Printf("| %s | %d ms | %d ms | %d ms | %d MB | %d MB |\n", tool,
			took[last/2].Milliseconds(), took[last*9/10].Milliseconds(), took[last].Milliseconds(),
			memory[last/2]>>10, memory[last]>>10)
	}
	return nil
}
