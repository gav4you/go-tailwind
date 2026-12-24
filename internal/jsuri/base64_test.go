package jsuri

import "testing"

// The results are Node's.
func TestAtob(t *testing.T) {
	for s, want := range map[string]string{
		"": "", "aGVsbG8=": "hello", "aGVsbG8": "hello", " aGV\nsbG8= ": "hello", "ab": "i", "ab==": "i",
		"abc": "i·", "abc=": "i·", "/+8=": "ÿï", "gICA": "\u0080\u0080\u0080", "YR==": "a",
	} {
		if got, ok := Atob(s); !ok || got != want {
			t.Errorf("Atob(%q) = %q, %v, want %q", s, got, ok, want)
		}
	}
	for _, s := range []string{"aGVsbG8==", "a", "ab=", "abc==", "abcd=", "abcd==", "abcd====", "=", "==", "====", "_-8=", "ab=c", "YWJj\u00a0", "YWJj\v", "é"} {
		if got, ok := Atob(s); ok {
			t.Errorf("Atob(%q) = %q, want an error", s, got)
		}
	}
}

func TestBtoa(t *testing.T) {
	for s, want := range map[string]string{"": "", "a": "YQ==", "ab": "YWI=", "abc": "YWJj", "é": "6Q==", "ÿ\x00": "/wA="} {
		if got, ok := Btoa(s); !ok || got != want {
			t.Errorf("Btoa(%q) = %q, %v, want %q", s, got, ok, want)
		}
	}
	for _, s := range []string{"€", "😀"} {
		if got, ok := Btoa(s); ok {
			t.Errorf("Btoa(%q) = %q, want an error", s, got)
		}
	}
}
