package upgrade

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"testing"
	"unicode/utf16"

	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// The tests compare this package with Tailwind's upgrade tool. What that does is recorded in
// testdata/tailwind4 by the scripts in reference/upgrade, so the tests need no Node.

// parts is what is recorded of the single parts of the tool.
type parts struct {
	Designs []string
	Calls   []struct {
		Test, Name string
		V3         *bool // whether the project has version 3, nil when the part doesn't ask
		Design     *int  // the number of the stylesheet
		Args       []json.RawMessage
		Result     json.RawMessage
	}
}

func read(t *testing.T, name string, data any) {
	t.Helper()
	f, err := os.Open("../../testdata/tailwind4/" + name + ".json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(data); err != nil {
		t.Fatal(err)
	}
}

func unmarshal(t *testing.T, raw json.RawMessage, data any) {
	t.Helper()
	if err := json.Unmarshal(raw, data); err != nil {
		t.Fatal(err)
	}
}

// bytesOf returns the byte at which a position in JavaScript is.
func bytesOf(text string, position int) int {
	return len(string(utf16.Decode(utf16.Encode([]rune(text))[:position])))
}

// TestNames compares where class names are found in a text, and what comes of changes there.
func TestNames(t *testing.T) {
	var data parts
	read(t, "upgrade-parts", &data)
	count := 0
	for _, call := range data.Calls {
		switch call.Name {
		case "extractRawCandidates":
			var text string
			var want []struct {
				RawCandidate string
				Start, End   int
			}
			unmarshal(t, call.Args[0], &text)
			unmarshal(t, call.Result, &want)
			words := scanner.Words([]byte(text), "")
			for i, w := range want {
				if i >= len(words) || words[i].Text != w.RawCandidate || words[i].Start != bytesOf(text, w.Start) {
					t.Fatalf("%s: %v, want %v", call.Test, words, want)
				}
			}
			if len(words) != len(want) {
				t.Errorf("%s: %v, want %v", call.Test, words, want)
			}
		case "spliceChangesIntoString":
			var text, want string
			var changes []struct {
				Start, End  int
				Replacement string
			}
			unmarshal(t, call.Args[0], &text)
			unmarshal(t, call.Args[1], &changes)
			unmarshal(t, call.Result, &want)
			var all []change
			for _, c := range changes {
				all = append(all, change{span{bytesOf(text, c.Start), bytesOf(text, c.End)}, c.Replacement})
			}
			if got := splice(text, all); got != want {
				t.Errorf("%s: %q, want %q", call.Test, got, want)
			}
		default:
			continue
		}
		count++
	}
	if count < 3 {
		t.Errorf("only %d tests", count)
	}
}

// TestSafe runs the tests that the tool has for class names in text that says something
// else.
func TestSafe(t *testing.T) {
	var data parts
	read(t, "upgrade-parts", &data)
	type key struct {
		design int
		from3  bool
	}
	upgraders := map[key]*tailwind4.Upgrader{}
	count := 0
	for _, call := range data.Calls {
		if call.Name != "migrateCandidate" || len(call.Args) != 3 {
			continue
		}
		count++
		k := key{*call.Design, call.V3 == nil || *call.V3}
		u := upgraders[k]
		if u == nil {
			c, err := tailwind4.Compile(data.Designs[k.design], tailwind4.Options{})
			if err != nil {
				t.Fatal(err)
			}
			u = c.Upgrader(tailwind4.UpgradeOptions{From3: k.from3})
			upgraders[k] = u
		}
		var name, want string
		var at struct {
			Contents   string
			Start, End int
		}
		unmarshal(t, call.Args[1], &name)
		unmarshal(t, call.Args[2], &at)
		unmarshal(t, call.Result, &want)
		start, end := bytesOf(at.Contents, at.Start), bytesOf(at.Contents, at.End)
		got := name
		if newPlace(at.Contents).isSafe(u, name, start, end, k.from3) {
			got = u.Class(name)
		}
		if got != want {
			t.Errorf("%s: %s in %q (version 3: %t)\n got %s\nwant %s", call.Test, name, at.Contents, k.from3, got, want)
		}

		// It is the same for a name that comes after others of the line
		p := newPlace(at.Contents)
		for _, w := range scanner.Words([]byte(at.Contents), "") {
			if w.Start < start {
				p.isSafe(u, w.Text, w.Start, w.Start+len(w.Text), k.from3)
			}
		}
		if p.isSafe(u, name, start, end, k.from3) != newPlace(at.Contents).isSafe(u, name, start, end, k.from3) {
			t.Errorf("%s: %s in %q depends on what was asked before", call.Test, name, at.Contents)
		}
	}
	if count < 100 {
		t.Errorf("only %d tests", count)
	}
}

// TestTexts compares changes in random texts, in which class names are next to what tells
// whether they are class names.
func TestTexts(t *testing.T) {
	var data struct {
		Texts   []string
		Records []struct {
			Version int
			Results []any // 0 for no change
		}
	}
	read(t, "upgrade-texts", &data)
	c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range data.Records {
		from3 := record.Version == 3
		u := c.Upgrader(tailwind4.UpgradeOptions{From3: from3})
		for i, text := range data.Texts {
			want, ok := record.Results[i].(string)
			if !ok {
				want = text
			}
			if got := template(u, text, "html", from3); got != want {
				t.Errorf("version %d: %q\n got %q\nwant %q", record.Version, text, got, want)
			}
		}
	}
}
