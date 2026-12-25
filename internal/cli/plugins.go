package cli

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// withCommand returns the source of a plugin for Node builds so that it runs this
// command, in the way that works in the folder of the file for it.
func withCommand(plugin, file string) string {
	run := "'" + command + "'"
	dir := filepath.Dir(file)
	if toolModule(dir) != "" {
		run = "['go', 'tool', " + run + "]"
	} else if module := toolModule("."); module != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			quoted := strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(inFolder(abs, module))
			run = "['go', '-C', '" + quoted + "', 'tool', " + run + "]"
		}
	}
	return strings.Replace(plugin, "\nconst go4wind = 'go4wind'\n", "\nconst go4wind = "+run+"\n", 1)
}

// howToRun returns what to type for this command: its name, or that after "go tool"
// in a project that has it as a tool in go.mod, as it need not be installed there.
func howToRun() string {
	if toolModule(".") != "" {
		return "go tool " + command
	}
	return command
}

// toolModule returns the folder of the go.mod for the folder dir if that has this
// command as a tool, or "".
func toolModule(dir string) string {
	tool := regexp.MustCompile(`(?m)^\s*(?:tool\s+)?github\.com/gav4you/go4wind/(?:go4windjs/)?cmd/` + command + `\s*(?://.*)?$`)
	for dir, _ := filepath.Abs(dir); ; dir = filepath.Dir(dir) {
		text, err := jsmodule.FromDisk(filepath.Join(dir, "go.mod"))
		if tool.Match(text) {
			return dir
		}
		if err == nil || dir == filepath.Dir(dir) {
			return ""
		}
	}
}
