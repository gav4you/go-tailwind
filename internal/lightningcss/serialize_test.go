package lightningcss

import (
	"hash/fnv"
	"math"
	"os"
	"testing"
)

func TestFormatF32(t *testing.T) {
	cases := []struct {
		in   float32
		want string
	}{
		{0.5, "0.5"}, {16.6666666667, "16.6667"}, {1.7777778, "1.77778"}, {100, "100"},
		{-0.25, "-0.25"}, {1e-7, "1e-7"}, {123456789, "123457000"}, {0.000001, "0.000001"},
		{0.0001, "0.0001"}, {33.333332, "33.3333"}, {0.1, "0.1"}, {2.5, "2.5"}, {999999.5, "1000000"},
		// Not the shortest digits, or the last one would be 1 more
		{0.9677625, "0.967762"}, {8.843575, "8.84357"}, {50000050, "50000000"},
		{float32(math.Inf(-1)), "-3.40282e38"}, {float32(math.NaN()), "5.10424e38"},
	}
	for _, c := range cases {
		if got, _, _ := formatF32(c.in); got != c.want {
			t.Errorf("formatF32(%v) = %q, want %q", c.in, got, c.want)
		}
	}

	// A million numbers, one per line, as dtoa_short::write itself writes them.
	h := fnv.New64a()
	for bits := uint32(0); bits < 1<<31; bits += 2111 {
		s, _, _ := formatF32(math.Float32frombits(bits))
		h.Write([]byte(s + "\n"))
	}
	if got := h.Sum64(); got != 0x3e9387080c4a487c {
		t.Errorf("the hash of a million numbers is %#x", got)
	}
}

func TestTokenizeSheet(t *testing.T) {
	b, err := os.ReadFile("../../testdata/ref/postiz-pipeline.min.css")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser(string(b[3:]))
	n := 0
	var walk func(p *Parser)
	walk = func(p *Parser) {
		for {
			tok, err := p.NextIncludingWhitespaceAndComments()
			if err != nil {
				return
			}
			n++
			switch tok.Type {
			case TFunction, TParenthesisBlock, TSquareBracketBlock, TCurlyBracketBlock:
				ParseNestedBlock(p, func(p *Parser) (struct{}, error) { walk(p); return struct{}{}, nil })
			}
		}
	}
	walk(p)
	if n < 100000 {
		t.Fatalf("only %d tokens", n)
	}
}
