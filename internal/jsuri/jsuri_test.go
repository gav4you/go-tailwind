package jsuri

import "testing"

// The results are Node's.
func TestDecode(t *testing.T) {
	for _, c := range []struct{ s, decoded, component string }{
		{"", "", ""},
		{"a b/é", "a b/é", "a b/é"},
		{"%20", " ", " "},
		{"%2F%3f%23", "%2F%3f%23", "/?#"},
		{"%C3%A9", "é", "é"},
		{"%c3%A9x", "éx", "éx"},
		{"%F0%9F%98%80", "😀", "😀"},
		{"%E2%82%AC;,", "€;,", "€;,"},
		{"%00", "\x00", "\x00"},
		{"a%25b", "a%b", "a%b"},
	} {
		if got, ok := Decode(c.s); !ok || got != c.decoded {
			t.Errorf("Decode(%q) = %q, %v, want %q", c.s, got, ok, c.decoded)
		}
		if got, ok := DecodeComponent(c.s); !ok || got != c.component {
			t.Errorf("DecodeComponent(%q) = %q, %v, want %q", c.s, got, ok, c.component)
		}
	}
	for _, s := range []string{"%", "%4", "%zz", "%+1", "%C3", "%C3x", "%C3%28", "%ED%A0%80", "%80", "%F8%88%80%80%80", "100%"} {
		if got, ok := Decode(s); ok {
			t.Errorf("Decode(%q) = %q, want an error", s, got)
		}
		if got, ok := DecodeComponent(s); ok {
			t.Errorf("DecodeComponent(%q) = %q, want an error", s, got)
		}
	}
}

func TestEncode(t *testing.T) {
	const s = "a b\"%<>[\\]^`{|}é😀\n\x7f;/?:@&=+$,#-_.!~*()'"
	const want = "a%20b%22%25%3C%3E%5B%5C%5D%5E%60%7B%7C%7D%C3%A9%F0%9F%98%80%0A%7F;/?:@&=+$,#-_.!~*()'"
	if got := Encode(s); got != want {
		t.Errorf("Encode(%q)\n got  %q\n want %q", s, got, want)
	}
	if got, want := Escape("a b%é", " "), "a%20b%%C3%A9"; got != want {
		t.Errorf("Escape = %q, want %q", got, want)
	}
}
