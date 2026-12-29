package edit

import (
	"fmt"
	"strings"
)

// around is how many lines that stay the same stand around a change in a diff.
const around = 3

// Diff returns what `git diff` would show for a file whose text changes, with names in front of
// its paths. `git apply` can read it.
func Diff(name, old, new string, isRemoved bool) string {
	a, b := splitLines(old), splitLines(new)
	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n", name)
	if isRemoved {
		out.WriteString("+++ /dev/null\n")
	} else {
		fmt.Fprintf(&out, "+++ b/%s\n", name)
	}
	changes := compare(a, b)
	for i := 0; i < len(changes); {
		last := i
		for last+1 < len(changes) && changes[last+1].a-(changes[last].a+changes[last].removed) <= 2*around {
			last++
		}
		first, end := changes[i], changes[last]
		fromA, fromB := max(0, first.a-around), max(0, first.b-around)
		toA := min(len(a), end.a+end.removed+around)
		toB := min(len(b), end.b+end.added+around)
		fmt.Fprintf(&out, "@@ -%s +%s @@\n", span(fromA, toA), span(fromB, toB))
		at := fromA
		for ; i <= last; i++ {
			c := changes[i]
			writeLines(&out, " ", a[at:c.a])
			writeLines(&out, "-", a[c.a:c.a+c.removed])
			writeLines(&out, "+", b[c.b:c.b+c.added])
			at = c.a + c.removed
		}
		writeLines(&out, " ", a[at:toA])
	}
	return out.String()
}

func span(from, to int) string {
	if to == from {
		return fmt.Sprintf("%d,0", from)
	}
	if to == from+1 {
		return fmt.Sprint(to)
	}
	return fmt.Sprintf("%d,%d", from+1, to-from)
}

func writeLines(out *strings.Builder, lead string, lines []string) {
	for _, line := range lines {
		out.WriteString(lead + line)
		if !strings.HasSuffix(line, "\n") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

// splitLines returns lines with their ends.
func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// change is where lines of a are gone and lines of b are new.
type change struct{ a, b, removed, added int }

// maxSteps is how many lines can differ before a diff is no longer the shortest one. A file with
// more is mostly a new one.
const maxSteps = 2000

// compare finds what is different, with the algorithm of Myers.
func compare(a, b []string) (changes []change) {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	a, b = a[start:endA], b[start:endB]
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	n, m := len(a), len(b)
	most := min(n+m, maxSteps)
	reach := make([]int, 2*most+3) // the furthest line of a on each diagonal
	var trace [][]int
	found := -1
search:
	for d := 0; d <= most; d++ {
		trace = append(trace, append([]int(nil), reach[most+1-d:most+2+d]...))
		for k := -d; k <= d; k += 2 {
			x := reach[most+1+k-1] + 1
			if k == -d || k != d && reach[most+1+k-1] < reach[most+1+k+1] {
				x = reach[most+1+k+1]
			}
			if d == 0 {
				x = 0
			}
			for x < n && x-k < m && a[x] == b[x-k] {
				x++
			}
			reach[most+1+k] = x
			if x >= n && x-k >= m {
				found = d
				break search
			}
		}
	}
	if found < 0 {
		return []change{{start, start, n, m}}
	}
	// Back to the start
	x, y := n, m
	for d := found; d > 0; d-- {
		before := func(k int) int { // reach before step d, whose diagonals go from -d to d in trace
			if k < -d || k > d {
				return -1
			}
			return trace[d][k+d]
		}
		k := x - y
		from := k - 1
		if k == -d || k != d && before(k-1) < before(k+1) {
			from = k + 1
		}
		x = before(from)
		y = x - from
		c := change{a: start + x, b: start + y, removed: 1}
		if from == k+1 {
			c.removed, c.added = 0, 1
		}
		if len(changes) > 0 {
			next := &changes[len(changes)-1]
			if c.a+c.removed == next.a && c.b+c.added == next.b {
				next.a, next.b = c.a, c.b
				next.removed += c.removed
				next.added += c.added
				continue
			}
		}
		changes = append(changes, c)
	}
	for i, j := 0, len(changes)-1; i < j; i, j = i+1, j-1 {
		changes[i], changes[j] = changes[j], changes[i]
	}
	return changes
}
