// Copyright (c) 2001, 2002, 2003, 2004, 2005, 2006, 2007, 2008, 2009, 2010,
// 2011, 2012, 2013, 2014, 2015, 2016, 2017, 2018 Python Software Foundation;
// All Rights Reserved
//
// This is a port of the sort of V8 (third_party/v8/builtins/array-sort.tq), which
// is based on the one of Python (Objects/listobject.c), under Python's licence, see
// licenses/python.txt. Changed: it is in Go, and sorts a slice, without the steps
// for arrays with holes or ones that change meanwhile.

// Package jssort sorts lists as JavaScript does in Node.
package jssort

import "slices"

// Sort sorts a copy of list as Array.prototype.sort does in Node 11 to 26.
//
// Every stable sort has the same result, unless cmp contradicts itself: a
// before b, b before c and c before a. Tailwind's comparison of two rules with
// several variants can. The result then depends on which items are compared,
// so this is TimSort as V8 has it, comparison by comparison.
func Sort[T any](list []T, cmp func(a, b T) int) []T {
	s := timSort[T]{items: slices.Clone(list), cmp: cmp, minGallop: gallopWins}
	// Runs of 32 to 64 items, so that their number is a power of 2 or just less
	n, minRun, odd := len(list), len(list), 0
	for minRun >= 64 {
		odd |= minRun & 1
		minRun >>= 1
	}
	minRun += odd
	for start := 0; start < n; {
		length := s.countRun(start)
		if length < minRun {
			sorted := length
			length = min(minRun, n-start)
			s.insert(start, start+sorted, start+length)
		}
		s.runs = append(s.runs, run{start, length})
		s.collapse()
		start += length
	}
	for len(s.runs) > 1 {
		i := len(s.runs) - 2
		if i > 0 && s.runs[i-1].length < s.runs[i+1].length {
			i--
		}
		s.merge(i)
	}
	return s.items
}

// timSort merges runs, which are parts that are sorted.
type timSort[T any] struct {
	items     []T
	cmp       func(a, b T) int
	runs      []run // one after the other, still to be merged
	minGallop int   // how often in a row one of two runs has to win before the merge gallops
}

type run struct{ start, length int }

// gallopWins is how much galloping has to skip at a time to go on with it.
const gallopWins = 7

// countRun returns the length of the run at start. A falling one is reversed.
func (s *timSort[T]) countRun(start int) int {
	items := s.items[start:]
	if len(items) == 1 {
		return 1
	}
	falling, end := s.cmp(items[1], items[0]) < 0, 2
	for end < len(items) && (s.cmp(items[end], items[end-1]) < 0) == falling {
		end++
	}
	if falling {
		slices.Reverse(items[:end])
	}
	return end
}

// insert sorts the items from start to end, of which those before next are
// sorted.
func (s *timSort[T]) insert(start, next, end int) {
	for ; next < end; next++ {
		item := s.items[next]
		low, high := start, next
		for low < high {
			if mid := low + (high-low)>>1; s.cmp(item, s.items[mid]) < 0 {
				high = mid
			} else {
				low = mid + 1
			}
		}
		copy(s.items[low+1:next+1], s.items[low:next])
		s.items[low] = item
	}
}

// collapse merges runs until each is longer than the next one, and than the
// next two together.
func (s *timSort[T]) collapse() {
	longer := func(i int) bool {
		return i < 2 || s.runs[i-2].length > s.runs[i-1].length+s.runs[i].length
	}
	for len(s.runs) > 1 {
		i := len(s.runs) - 2
		if !longer(i+1) || !longer(i) {
			if s.runs[i-1].length < s.runs[i+1].length {
				i--
			}
		} else if s.runs[i].length > s.runs[i+1].length {
			return
		}
		s.merge(i)
	}
}

// merge merges a run with the next one.
func (s *timSort[T]) merge(i int) {
	a, b := s.runs[i], s.runs[i+1]
	left, right := s.items[a.start:b.start], s.items[b.start:b.start+b.length]
	s.runs[i].length += b.length
	s.runs = slices.Delete(s.runs, i+1, i+2)

	// What stays where it is: the start of the left one and the end of the
	// right one
	skip := s.upTo(right[0], left, 0)
	if skip == len(left) {
		return
	}
	left = left[skip:]
	right = right[:s.before(left[len(left)-1], right, len(right)-1)]
	if len(right) == 0 {
		return
	}
	items := s.items[a.start+skip : b.start+len(right)]
	if len(left) <= len(right) {
		s.mergeUp(items, slices.Clone(left), right)
	} else {
		s.mergeDown(items, left, slices.Clone(right))
	}
}

// before returns how many items of a sorted list are less than item, and upTo
// how many are less or equal. Both look at the one at hint first.
func (s *timSort[T]) before(item T, list []T, hint int) int {
	return gallop(list, hint, func(other T) bool { return s.cmp(other, item) < 0 })
}

func (s *timSort[T]) upTo(item T, list []T, hint int) int {
	return gallop(list, hint, func(other T) bool { return s.cmp(item, other) >= 0 })
}

// gallop returns how many items at the start of list are ahead. It goes away
// from hint in steps that double, and then halves the last step.
func gallop[T any](list []T, hint int, ahead func(T) bool) int {
	near, far := 0, 1
	if ahead(list[hint]) {
		for far < len(list)-hint && ahead(list[hint+far]) {
			near, far = far, far<<1+1
		}
		near, far = hint+near, min(hint+far, len(list))
	} else {
		for far < hint+1 && !ahead(list[hint-far]) {
			near, far = far, far<<1+1
		}
		near, far = max(hint-far, -1), hint-near
	}
	for near++; near < far; {
		if mid := near + (far-near)>>1; ahead(list[mid]) {
			near = mid + 1
		} else {
			far = mid
		}
	}
	return far
}

// mergeUp merges left and right into items, from the start. The items of right
// are at the end of items already. Its first belongs before all of left, and
// the last of left after all of right.
func (s *timSort[T]) mergeUp(items, left, right []T) {
	move := func(from *[]T, n int) {
		copy(items, (*from)[:n])
		items, *from = items[n:], (*from)[n:]
	}
	// done tells whether one of the two is used up, but for the last of left
	done := func() bool { return len(right) == 0 || len(left) <= 1 }
	defer func() { copy(items[copy(items, right):], left) }()

	if move(&right, 1); done() {
		return
	}
	for minGallop := s.minGallop; ; s.minGallop = minGallop {
		for leftWins, rightWins := 0, 0; leftWins < minGallop && rightWins < minGallop; {
			if s.cmp(right[0], left[0]) < 0 {
				move(&right, 1)
				leftWins, rightWins = 0, rightWins+1
			} else {
				move(&left, 1)
				leftWins, rightWins = leftWins+1, 0
			}
			if done() {
				return
			}
		}
		// One of them wins so often that it is quicker to look for where that ends
		minGallop++
		for more := true; more; {
			minGallop = max(1, minGallop-1)
			s.minGallop = minGallop
			leftWins := s.upTo(right[0], left, 0)
			if move(&left, leftWins); done() {
				return
			}
			if move(&right, 1); done() {
				return
			}
			rightWins := s.before(left[0], right, 0)
			if move(&right, rightWins); done() {
				return
			}
			if move(&left, 1); done() {
				return
			}
			more = leftWins >= gallopWins || rightWins >= gallopWins
		}
		minGallop++
	}
}

// mergeDown is mergeUp from the end. The items of left are at the start of
// items already. Its last belongs after all of right, and the first of right
// before all of left.
func (s *timSort[T]) mergeDown(items, left, right []T) {
	move := func(from *[]T, n int) {
		rest := len(*from) - n
		copy(items[len(items)-n:], (*from)[rest:])
		items, *from = items[:len(items)-n], (*from)[:rest]
	}
	last := func(list []T) T { return list[len(list)-1] }
	done := func() bool { return len(left) == 0 || len(right) <= 1 }
	defer func() {
		copy(items[len(right):], left)
		copy(items, right)
	}()

	if move(&left, 1); done() {
		return
	}
	for minGallop := s.minGallop; ; s.minGallop = minGallop {
		for leftWins, rightWins := 0, 0; leftWins < minGallop && rightWins < minGallop; {
			if s.cmp(last(right), last(left)) < 0 {
				move(&left, 1)
				leftWins, rightWins = leftWins+1, 0
			} else {
				move(&right, 1)
				leftWins, rightWins = 0, rightWins+1
			}
			if done() {
				return
			}
		}
		minGallop++
		for more := true; more; {
			minGallop = max(1, minGallop-1)
			s.minGallop = minGallop
			leftWins := len(left) - s.upTo(last(right), left, len(left)-1)
			if move(&left, leftWins); done() {
				return
			}
			if move(&right, 1); done() {
				return
			}
			rightWins := len(right) - s.before(last(left), right, len(right)-1)
			if move(&right, rightWins); done() {
				return
			}
			if move(&left, 1); done() {
				return
			}
			more = leftWins >= gallopWins || rightWins >= gallopWins
		}
		minGallop++
	}
}
