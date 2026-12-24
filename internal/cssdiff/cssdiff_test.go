package cssdiff

import "testing"

func TestEscapedQuoteSelector(t *testing.T) {
	src := ".after\\:content-\\[\\'\\'\\]::after {\n  content: '';\n}\n\n.a {\n  color: red;\n}\n\n.b {\n  color: blue;\n}\n"
	bl := Flatten(src)
	if len(bl) != 3 {
		t.Fatalf("got %d blocks, want 3: %+v", len(bl), bl)
	}
	if bl[2].Key != ".b" {
		t.Fatalf("last key %q", bl[2].Key)
	}
}

func TestSelectorChangeCounts(t *testing.T) {
	ref := "@media (min-width: 1px) {\n  .lg\\:x {\n    a: b;\n  }\n}\n"
	got := "@media (min-width: 1px) {\n  .x {\n    a: b;\n  }\n}\n"
	r := Compare(ref, got)
	if len(r.Missing) != 1 || len(r.Extra) != 1 {
		t.Fatalf("missing=%d extra=%d", len(r.Missing), len(r.Extra))
	}
}

func TestCommentStart(t *testing.T) {
	for src, want := range map[string]int{
		".a { b: url(/c/*.png); }\n.d { e: url('/f/*'); }\n.g { h: i; }": 3,
		".a { b: c; }\n.d { e: f; } /* no end":                           2,
		".a { b: url(":                                                   0,
	} {
		if bl := Flatten(src); len(bl) != want {
			t.Errorf("%s\ngot %d blocks, want %d: %+v", src, len(bl), want, bl)
		}
	}
}

func TestIdentical(t *testing.T) {
	s := ".a {\n  color: red;\n}\n"
	if r := Compare(s, s); r.Total() != 0 || !r.ByteEqual {
		t.Fatalf("total %d", r.Total())
	}
}
