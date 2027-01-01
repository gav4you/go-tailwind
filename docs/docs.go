// Package docs has the pages of the documentation as files, for "go4wind docs". It is not meant
// for other programs, and any release can change it.
package docs

import "embed"

// Pages has the files, such as "config.md".
//
//go:embed *.md
var Pages embed.FS
