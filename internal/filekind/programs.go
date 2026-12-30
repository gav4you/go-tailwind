package filekind

import "strings"

// HasNoClasses reports whether the words in a file are no class names, although
// some look like them. That is so in a compiled program or library, for Linux
// and the BSDs (ELF), macOS (Mach-O) or Windows (PE), and in the files that this
// command writes for builds in Node, which lie next to a front end's pages.
func HasNoClasses[Text string | []byte](content Text) bool {
	start := string(content[:min(len(content), 1024)])
	return strings.HasPrefix(start, "\x7fELF") ||
		strings.HasPrefix(start, "\xcf\xfa\xed\xfe") || // Mach-O for one processor
		strings.HasPrefix(start, "\xca\xfe\xba\xbe") || // and for two
		strings.HasPrefix(start, "MZ") && strings.Contains(start, "PE\x00\x00") ||
		strings.HasPrefix(start, "// The PostCSS plugin of go4wind") ||
		strings.HasPrefix(start, "// The Vite plugin of go4wind") ||
		strings.HasPrefix(start, "// The loader of go4wind") ||
		strings.HasPrefix(start, "// The Bun plugin of go4wind")
}
