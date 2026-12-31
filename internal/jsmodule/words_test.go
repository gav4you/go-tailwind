package jsmodule

import (
	"bytes"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

// The same as single expressions, which are too slow for files with megabytes.
var (
	moduleSyntaxInOne = regexp.MustCompile(`(?m)([\s;]|^)(import[\s\w*,{}]*from|import\s*["'*{]|export\b\s*(?:[*{]|default|class|type|function|const|var|let|async function)|import\.meta\b)`)
	saysESInOne       = regexp.MustCompile(`\bexports\s*(?:\.\s*|\[\s*["']|,\s*["'])__esModule|\bmodule\.exports\s*=\s*(?:require\b|\{[^{}]*__esModule)|__export(?:Star)?\(\s*require\b|\.\.\.\s*require\b`)
)

func TestWords(t *testing.T) {
	for _, test := range []struct {
		name  string
		parts string
		inOne *regexp.Regexp
		words func([]byte) bool
	}{
		{"HasModuleSyntax", `import export . meta from Star ( ) async function = { } * " ' , a _ $ é default const ; class type var`, moduleSyntaxInOne, HasModuleSyntax},
		{"SaysES", `exports module . ... .. __esModule __export Star ( ) require = { } [ " ' , a _ $ é module.exports`, saysESInOne, SaysES},
	} {
		parts := append(strings.Fields(test.parts), " ", "\n", "\t", "\f", "\v")
		random := rand.New(rand.NewPCG(1, 2))
		yes := 0
		for range 300_000 {
			var text []byte
			for range 1 + random.IntN(8) {
				text = append(text, parts[random.IntN(len(parts))]...)
			}
			want := test.inOne.Match(text)
			if want {
				yes++
			}
			if test.words(text) != want {
				t.Fatalf("%s(%q) is %v", test.name, text, !want)
			}
		}
		if yes < 1000 {
			t.Errorf("only %d of the texts have what %s looks for", yes, test.name)
		}
	}
}

// Icons of a set in one file, as npm packages have them.
func BenchmarkSaysES(b *testing.B) {
	src := bytes.Repeat([]byte(`"house":{"body":"<path fill=\"none\" stroke=\"currentColor\" d=\"M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5\"/>"},`), 10_000)
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		SaysES(src)
	}
}
