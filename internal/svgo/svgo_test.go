package svgo

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestOptimize makes the examples in reference/fuzz/images.txt smaller, and
// expects what the svgo in npm tailwindcss makes of them
// (reference/fuzz/images.mjs).
func TestOptimize(t *testing.T) {
	f, err := os.Open("../../testdata/images.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if refused, _ := testImages(t, f); refused > 0 {
		t.Errorf("%d examples have a style that this package doesn't know", refused)
	}
}

// TestRandomImages does the same with random images. IMAGE_CASES names a
// recording of others. The package may refuse an image, but not many.
func TestRandomImages(t *testing.T) {
	file := "../../testdata/random/images.json.gz"
	if other := os.Getenv("IMAGE_CASES"); other != "" {
		file = other
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	refused, all := testImages(t, z)
	t.Logf("%d of %d images refused", refused, all)
	most := all / 20
	if os.Getenv("IMAGE_CASES") == "" {
		most = 2
	}
	if refused > most {
		t.Error("the package refuses too many of these images")
	}
}

func testImages(t *testing.T, recording io.Reader) (refused, all int) {
	var recorded struct {
		Cases []struct {
			SVG       string
			Optimized *string // nil if svgo can't read the image
		}
	}
	if err := json.NewDecoder(recording).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Cases) == 0 {
		t.Fatal("no images")
	}
	for i, c := range recorded.Cases {
		got, err := Optimize(c.SVG)
		if errors.Is(err, errStyle) {
			refused++
			continue
		}
		if err == nil && c.Optimized != nil && got == *c.Optimized || err != nil && c.Optimized == nil {
			continue
		}
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			want := "an error"
			if c.Optimized != nil {
				want = *c.Optimized
			}
			t.Errorf("for images: %v\n in   %s\n got  %s\n want %s", err, c.SVG, got, want)
		})
	}
	return refused, len(recorded.Cases)
}

// TestRefused has images that svgo makes smaller and this package doesn't. They
// stay as they are, which is always right.
func TestRefused(t *testing.T) {
	refused := func(name, svg string, want error) {
		t.Helper()
		if got, err := Optimize(svg); !errors.Is(err, want) {
			t.Errorf("%s: got %.100q, %v", name, got, err)
		}
	}
	for _, style := range []string{
		"Fill:red", "fill:$", `fill:re\64`, `width:1\9`, `fill:#fff\9`, "fill:red!ie", "fill:red)", "fill:rgb(1,2",
		"width:calc(1px + 2px)", "margin:0% 1px", "border:1px none red", "background:linear-gradient(red,blue)",
		"margin:1px;margin-top:2px", "display:block;display:none", "font:12px serif;font-weight:bold",
	} {
		refused(style, `<svg><path d="M0 0h5v5z" style="`+style+`"/></svg>`, errStyle)
	}
	refused("a stylesheet", "<svg><style>a{fill:red}</style></svg>", errStyle)

	many := strings.Repeat
	refused("depth", many("<g>", maxDepth)+many("</g>", maxDepth), nil)
	refused("too deep", many("<g>", maxDepth+1)+many("</g>", maxDepth+1), errTooMuch)
	refused("elements", "<svg>"+many("<g/>", maxElements-1)+"</svg>", nil)
	refused("too many elements", "<svg>"+many("<g/>", maxElements)+"</svg>", errTooMuch)
	attrs := "<svg"
	for i := range maxAttrs + 1 {
		attrs += " a" + strconv.Itoa(i) + `=""`
	}
	refused("too many attributes", attrs+"/>", errTooMuch)
	entity := func(value string) string { return `<!DOCTYPE svg [<!ENTITY a "` + value + `">]><svg>` }
	refused("too much markup in entities", entity("<g/>")+many("&a;", maxInserted+1)+"</svg>", errTooMuch)
	refused("an entity in itself", entity("<g/>&a;")+"&a;</svg>", errTooMuch)
	refused("long entities", entity(many("a", maxSize/100))+many("&a;", 101)+"</svg>", errTooMuch)
}
