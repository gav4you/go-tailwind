package filekind

import "strings"

// IsProgram reports whether a file is a compiled program or library, for Linux
// and the BSDs (ELF), macOS (Mach-O) or Windows (PE), by how it starts.
func IsProgram[Text string | []byte](content Text) bool {
	start := string(content[:min(len(content), 1024)])
	return strings.HasPrefix(start, "\x7fELF") ||
		strings.HasPrefix(start, "\xcf\xfa\xed\xfe") || // Mach-O for one processor
		strings.HasPrefix(start, "\xca\xfe\xba\xbe") || // and for two
		strings.HasPrefix(start, "MZ") && strings.Contains(start, "PE\x00\x00")
}
