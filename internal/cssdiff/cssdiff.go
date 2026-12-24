// Package cssdiff compares two stylesheets rule by rule.
//
// Both sheets are flattened into leaf blocks. A block's key is its at-rule
// context plus its selector (e.g. "@media (min-width: 640px) > .sm\:flex"); its
// body is the declarations (and comments) inside, in order, raw.
//
// The metric (fixed, so milestone counts stay comparable):
//   - Missing:    keys in the reference but not in the output
//   - Extra:      keys in the output but not in the reference
//   - Changed:    keys in both whose bodies differ
//   - Misordered: keys in both that are not in the longest common subsequence
//     of the two key orders
//   - ByteEqual:  the two files are identical byte for byte
//
// Total = Missing + Extra + Changed + Misordered (+1 if not ByteEqual but all
// four are zero: a whitespace-only difference).
package cssdiff

import (
	"fmt"
	"sort"
	"strings"
)

// Block is one leaf rule (or a body-less at-rule like @import).
type Block struct {
	Key  string
	Body string
	Line int
}

// Flatten parses CSS into leaf blocks in source order. Duplicate keys get a
// "#n" suffix so each occurrence is compared separately.
func Flatten(src string) []Block {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	var out []Block
	seen := map[string]int{}
	var stack []string
	i, n := 0, len(src)
	line := 1
	type frame struct {
		head  string
		body  []string
		start int
		leaf  bool
	}
	var frames []*frame
	emit := func(key, body string, ln int) {
		seen[key]++
		if c := seen[key]; c > 1 {
			key = fmt.Sprintf("%s#%d", key, c)
		}
		out = append(out, Block{Key: key, Body: body, Line: ln})
	}
	ctx := func(head string) string {
		if len(stack) == 0 {
			return head
		}
		return strings.Join(stack, " > ") + " > " + head
	}
	var buf strings.Builder
	bufLine := 1
	flushDecl := func() {
		t := strings.TrimSpace(buf.String())
		buf.Reset()
		if t == "" {
			return
		}
		if len(frames) > 0 {
			frames[len(frames)-1].body = append(frames[len(frames)-1].body, t)
		} else {
			// top-level statement like @import or @charset
			emit(ctx(t), "", bufLine)
		}
	}
	for i < n {
		c := src[i]
		switch {
		case c == '\n':
			line++
			buf.WriteByte(c)
			i++
		case c == '/' && i+1 < n && src[i+1] == '*':
			com := src[i:]
			if end := strings.Index(com[2:], "*/"); end >= 0 {
				com = com[:2+end+2]
			}
			line += strings.Count(com, "\n")
			if strings.TrimSpace(buf.String()) == "" {
				buf.Reset()
				if len(frames) > 0 {
					frames[len(frames)-1].body = append(frames[len(frames)-1].body, com)
				}
			} else {
				buf.WriteString(com)
			}
			i += len(com)
		case c == '\\':
			// escape: keep the next byte verbatim (selectors like .a\'b)
			if buf.Len() == 0 || strings.TrimSpace(buf.String()) == "" {
				bufLine = line
			}
			j := i + 2
			if j > n {
				j = n
			}
			if src[j-1] == '\n' {
				line++
			}
			buf.WriteString(src[i:j])
			i = j
		case c == '"' || c == '\'':
			j := i + 1
			for j < n && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j < n {
				j++
			}
			buf.WriteString(src[i:j])
			i = j
		case strings.HasPrefix(src[i:], "url("):
			// An address without quotes can have a /* in it
			end := i + len("url(")
			if !strings.HasPrefix(src[end:], `"`) && !strings.HasPrefix(src[end:], "'") {
				if j := strings.IndexByte(src[end:], ')'); j >= 0 {
					end += j + 1
				}
			}
			buf.WriteString(src[i:end])
			i = end
		case c == '{':
			head := normSpace(buf.String())
			buf.Reset()
			frames = append(frames, &frame{head: head, start: line, leaf: true})
			if len(frames) > 1 {
				frames[len(frames)-2].leaf = false
			}
			stack = append(stack, head)
			i++
		case c == ';':
			flushDecl()
			i++
		case c == '}':
			flushDecl()
			if len(frames) == 0 {
				i++
				continue
			}
			f := frames[len(frames)-1]
			frames = frames[:len(frames)-1]
			stack = stack[:len(stack)-1]
			if f.leaf || len(f.body) > 0 {
				emit(ctx(f.head), strings.Join(f.body, ";\n"), f.start)
			}
			i++
		default:
			if buf.Len() == 0 || strings.TrimSpace(buf.String()) == "" {
				bufLine = line
			}
			buf.WriteByte(c)
			i++
		}
	}
	return out
}

func normSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// Result is the outcome of a comparison.
type Result struct {
	RefBlocks, GotBlocks int
	Missing, Extra       []Block
	Changed              [][2]Block // [ref, got]
	Misordered           []Block    // from the output
	ByteEqual            bool
	RefBytes, GotBytes   int
}

// Total is the single difference count reported at milestones.
func (r *Result) Total() int {
	t := len(r.Missing) + len(r.Extra) + len(r.Changed) + len(r.Misordered)
	if t == 0 && !r.ByteEqual {
		t = 1
	}
	return t
}

// Compare diffs got against ref.
func Compare(ref, got string) *Result {
	rb, gb := Flatten(ref), Flatten(got)
	res := &Result{RefBlocks: len(rb), GotBlocks: len(gb), ByteEqual: ref == got, RefBytes: len(ref), GotBytes: len(got)}
	rm := map[string]Block{}
	for _, b := range rb {
		rm[b.Key] = b
	}
	gm := map[string]Block{}
	for _, b := range gb {
		gm[b.Key] = b
	}
	var rk, gk []string
	for _, b := range rb {
		g, ok := gm[b.Key]
		if !ok {
			res.Missing = append(res.Missing, b)
			continue
		}
		rk = append(rk, b.Key)
		if g.Body != b.Body {
			res.Changed = append(res.Changed, [2]Block{b, g})
		}
	}
	for _, b := range gb {
		if _, ok := rm[b.Key]; !ok {
			res.Extra = append(res.Extra, b)
			continue
		}
		gk = append(gk, b.Key)
	}
	inLCS := lcs(rk, gk)
	for _, k := range gk {
		if !inLCS[k] {
			res.Misordered = append(res.Misordered, gm[k])
		}
	}
	return res
}

// lcs returns the set of keys of b that are in a longest common subsequence of
// a and b. Keys are unique within each slice. Uses patience-style LIS on the
// positions, O(n log n).
func lcs(a, b []string) map[string]bool {
	pos := make(map[string]int, len(a))
	for i, k := range a {
		pos[k] = i
	}
	seq := make([]int, len(b))
	for i, k := range b {
		seq[i] = pos[k]
	}
	// LIS with predecessor links
	tails := []int{}
	tailIdx := []int{}
	prev := make([]int, len(seq))
	for i, v := range seq {
		j := sort.SearchInts(tails, v)
		if j == len(tails) {
			tails = append(tails, v)
			tailIdx = append(tailIdx, i)
		} else {
			tails[j] = v
			tailIdx[j] = i
		}
		if j > 0 {
			prev[i] = tailIdx[j-1]
		} else {
			prev[i] = -1
		}
	}
	keep := map[string]bool{}
	if len(tailIdx) == 0 {
		return keep
	}
	for i := tailIdx[len(tailIdx)-1]; i >= 0; i = prev[i] {
		keep[b[i]] = true
	}
	return keep
}

// Summary is a one-line summary for NOTES and milestone reports.
func (r *Result) Summary() string {
	return fmt.Sprintf("total=%d missing=%d extra=%d changed=%d misordered=%d byteEqual=%v (ref %d blocks/%d bytes, got %d blocks/%d bytes)",
		r.Total(), len(r.Missing), len(r.Extra), len(r.Changed), len(r.Misordered), r.ByteEqual, r.RefBlocks, r.RefBytes, r.GotBlocks, r.GotBytes)
}

// Report writes a human-readable report with up to limit entries per section.
func (r *Result) Report(limit int) string {
	var b strings.Builder
	b.WriteString(r.Summary())
	b.WriteString("\n")
	sec := func(name string, bl []Block) {
		if len(bl) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n== %s (%d)\n", name, len(bl))
		for i, x := range bl {
			if i >= limit {
				fmt.Fprintf(&b, "  ... %d more\n", len(bl)-limit)
				break
			}
			fmt.Fprintf(&b, "  L%d %s\n", x.Line, x.Key)
		}
	}
	sec("missing", r.Missing)
	sec("extra", r.Extra)
	if len(r.Changed) > 0 {
		fmt.Fprintf(&b, "\n== changed (%d)\n", len(r.Changed))
		for i, c := range r.Changed {
			if i >= limit {
				fmt.Fprintf(&b, "  ... %d more\n", len(r.Changed)-limit)
				break
			}
			fmt.Fprintf(&b, "  L%d %s\n    ref: %s\n    got: %s\n", c[0].Line, c[0].Key,
				strings.ReplaceAll(c[0].Body, "\n", " "), strings.ReplaceAll(c[1].Body, "\n", " "))
		}
	}
	sec("misordered", r.Misordered)
	return b.String()
}
