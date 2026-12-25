package jsuri

import (
	"encoding/base64"
	"strings"
)

// Atob is atob(s): what is in base64, with a character for each byte. ok is
// false where that throws.
func Atob(s string) (decoded string, ok bool) {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune("\t\n\f\r ", r) {
			return -1
		}
		return r
	}, s)
	if len(s)%4 == 0 {
		s = strings.TrimSuffix(strings.TrimSuffix(s, "="), "=")
	}
	codes, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return "", false
	}
	out := make([]rune, len(codes))
	for i, b := range codes {
		out[i] = rune(b)
	}
	return string(out), true
}

// Btoa is btoa(s). ok is false where that throws.
func Btoa(s string) (encoded string, ok bool) {
	var codes []byte
	for _, r := range s {
		if r > 0xFF {
			return "", false
		}
		codes = append(codes, byte(r))
	}
	return base64.StdEncoding.EncodeToString(codes), true
}
