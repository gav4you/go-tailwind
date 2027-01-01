// Package skills has the text from which AI assistants learn how to use go4wind, for "go4wind docs
// skill". It is not meant for other programs, and any release can change it.
//
// The text is in a folder of its own, because that is where programs look that fetch such texts
// from a repository, such as "gh skill install" and "npx skills add".
package skills

import _ "embed"

// Go4wind is the text, with the lines about it that a skill begins with.
//
//go:embed go4wind/SKILL.md
var Go4wind string
