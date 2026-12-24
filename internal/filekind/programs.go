package filekind

import "bytes"

// IsProgram reports whether a file is a compiled program or library, by how it
// starts. On Windows its name says so.
func IsProgram(content []byte) bool {
	return bytes.HasPrefix(content, []byte("\x7fELF")) || // Linux and the BSDs
		bytes.HasPrefix(content, []byte("\xcf\xfa\xed\xfe")) || // macOS
		bytes.HasPrefix(content, []byte("\xca\xfe\xba\xbe")) // macOS, for two processors
}
