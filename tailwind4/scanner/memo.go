package scanner

import (
	"math"
	"slices"
)

// memo keeps the time for a line in proportion to its length. The search for
// class names starts again after each `[` and after what turned out not to be
// one, and often reads the same text to the end each time. A list of numbers of
// 1 MB, such as `[[1,2],[3,4],…`, would take minutes.
//
// What a function finds from some position on depends only on its state there.
// So each function that can read far records the states that it comes by, and
// ends where another one was in the same state.
type memo struct {
	searched []uint64 // a bit for each position that nextCandidate searched from
	results  map[state]result
}

// state is all that decides how a function goes on.
type state struct {
	reader byte // which function: each has a letter of its own
	pos    int
	open   brackets
}

// result is what a function returns.
type result struct {
	found span // only by nextCandidate
	end   int
	ok    bool
}

// reset forgets everything, for a new line.
func (m *memo) reset(length int, inBrackets bool) {
	if inBrackets {
		words := length/64 + 1
		m.searched = slices.Grow(m.searched[:0], words)[:words]
		clear(m.searched)
	}
	if len(m.results) > 0 {
		clear(m.results)
	}
}

// isNew reports whether there was no search from pos yet.
func (m *memo) isNew(pos int) bool {
	bit := uint64(1) << (pos % 64)
	isNew := m.searched[pos/64]&bit == 0
	m.searched[pos/64] |= bit
	return isNew
}

// A trail has the states that a function came by: the first one in each part of
// the line, which are as long as far. Most functions end before the first part does.
type trail struct {
	memo   *memo
	next   int // where the next part starts
	states []state
}

const far = 64

// trail starts a trail at pos.
func (m *memo) trail(pos int) trail {
	if m == nil {
		return trail{next: math.MaxInt}
	}
	return trail{memo: m, next: (pos/far + 1) * far}
}

// visit records the state of a function that came to the next part. If another one
// was in this state, visit returns its result.
func (t *trail) visit(s state) (r result, known bool) {
	if r, known = t.memo.results[s]; !known {
		t.states = append(t.states, s)
		t.next = (s.pos/far + 1) * far
	}
	return r, known
}

// end records the result for all states of the trail.
func (t *trail) end(r result) {
	if t.states != nil {
		t.record(r)
	}
}

func (t *trail) record(r result) {
	if t.memo.results == nil {
		t.memo.results = map[state]result{}
	}
	for _, s := range t.states {
		t.memo.results[s] = r
	}
}
