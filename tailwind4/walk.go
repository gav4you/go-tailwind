package tailwind4

import "slices"

// Port of walk.ts: a depth-first walk over a tree that may change while it is
// being walked.

type walkKind uint8

const (
	// walkContinue visits the node's children. It is the zero value.
	walkContinue walkKind = iota
	// walkSkip does not visit the node's children.
	walkSkip
	// walkStop ends the walk.
	walkStop
	// walkReplace puts other nodes in the node's place and visits those.
	walkReplace
	// walkReplaceSkip puts other nodes in the node's place, unvisited.
	walkReplaceSkip
	// walkReplaceStop puts other nodes in the node's place and ends the walk.
	walkReplaceStop
)

// walkAction is what a visit asks walk to do next.
type walkAction[T any] struct {
	kind  walkKind
	nodes []T
}

type (
	nodeAction     = walkAction[*node]
	valueAction    = walkAction[*valueNode]
	selectorAction = walkAction[*selectorNode]
)

// treeNode is a node of one of the three trees: CSS, values and selectors.
type treeNode[T any] interface {
	comparable
	// children is the node's list of children, nil when it cannot have any.
	children() *[]T
}

// walkFrame is a list of nodes that the walk is in.
type walkFrame[T any] struct {
	nodes   *[]T
	offset  int  // the next node
	entered bool // whether the walk is in that node
	parent  T    // nil at the top level

	// Once nodes were replaced: the new list up to here, and the nodes that the walk
	// visits before it goes on with the old list, the first one last
	replaced bool
	done     []T
	added    []T
}

// next is the node to visit, and false at the end of the list.
func (f *walkFrame[T]) next() (n T, ok bool) {
	if len(f.added) > 0 {
		return f.added[len(f.added)-1], true
	}
	if f.offset < len(*f.nodes) {
		return (*f.nodes)[f.offset], true
	}
	return n, false
}

// leave goes on to the node after this one.
func (f *walkFrame[T]) leave() {
	if !f.replaced {
		f.offset++
		return
	}
	n, _ := f.next()
	f.remove()
	f.done = append(f.done, n)
}

// remove takes the node out of the list. The old list stays as it is, because nodes
// can share it.
func (f *walkFrame[T]) remove() {
	if !f.replaced {
		f.replaced = true
		f.done = append(make([]T, 0, len(*f.nodes)), (*f.nodes)[:f.offset]...)
	}
	if len(f.added) > 0 {
		f.added = f.added[:len(f.added)-1]
	} else {
		f.offset++
	}
}

// after lists the nodes after this one.
func (f *walkFrame[T]) after() []T {
	if len(f.added) == 0 {
		return (*f.nodes)[f.offset+1:]
	}
	nodes := slices.Clone(f.added[:len(f.added)-1])
	slices.Reverse(nodes)
	return append(nodes, (*f.nodes)[f.offset:]...)
}

// finish puts the new nodes in the list.
func (f *walkFrame[T]) finish() {
	if f.replaced {
		slices.Reverse(f.added)
		*f.nodes = slices.Concat(f.done, f.added, (*f.nodes)[f.offset:])
	}
}

// visit says where in the tree the walk is.
type visit[T any] struct {
	parent T // nil at the top level
	depth  int
	index  int
	stack  []walkFrame[T]
}

// after lists the node's siblings that come after it.
func (v *visit[T]) after() []T { return v.stack[len(v.stack)-1].after() }

// path lists the node's ancestors, outermost first.
func (v *visit[T]) path() []T {
	path := make([]T, 0, len(v.stack))
	for _, frame := range v.stack[1:] {
		path = append(path, frame.parent)
	}
	return path
}

// walk visits every node of the tree. Either function may be nil. A list where
// nodes are replaced only changes when the walk is through with it, so that many of
// them don't take the square of their number.
func walk[T treeNode[T]](ast *[]T, enter, exit func(T, *visit[T]) walkAction[T]) {
	at := &visit[T]{stack: make([]walkFrame[T], 1, 8)}
	at.stack[0] = walkFrame[T]{nodes: ast}

	stop := func() {
		for i := range at.stack {
			at.stack[i].finish()
		}
	}
	for len(at.stack) > 0 {
		frame := &at.stack[len(at.stack)-1]
		n, ok := frame.next()

		// Done with this level
		if !ok {
			frame.finish()
			at.stack = at.stack[:len(at.stack)-1]
			at.depth--
			continue
		}

		at.parent = frame.parent
		at.index = frame.offset
		if frame.replaced {
			at.index = len(frame.done)
		}

		var result walkAction[T]
		if !frame.entered {
			if enter != nil {
				result = enter(n, at)
			}
			switch result.kind {
			case walkContinue:
				frame.entered = true
				if children := n.children(); children != nil && len(*children) > 0 {
					if len(at.stack) == maxTreeDepth {
						throw(tooDeep)
					}
					at.depth++
					at.stack = append(at.stack, walkFrame[T]{nodes: children, parent: n})
				}
			case walkSkip:
				frame.entered = true
			case walkStop:
				stop()
				return
			case walkReplace, walkReplaceStop:
				frame.remove()
				for _, n := range slices.Backward(result.nodes) {
					frame.added = append(frame.added, n)
				}
				if result.kind == walkReplaceStop {
					stop()
					return
				}
			case walkReplaceSkip:
				frame.remove()
				frame.done = append(frame.done, result.nodes...)
			}
			continue
		}

		if exit != nil {
			result = exit(n, at)
		}
		frame.entered = false
		switch result.kind {
		case walkContinue, walkSkip:
			frame.leave()
		case walkStop:
			stop()
			return
		case walkReplace, walkReplaceSkip, walkReplaceStop:
			frame.remove()
			frame.done = append(frame.done, result.nodes...)
			if result.kind == walkReplaceStop {
				stop()
				return
			}
		}
	}
}

// splice is Array.prototype.splice. It always writes a new array: lists of
// children are shared between nodes in places, and only the list it is given
// may change.
func splice[T any](list *[]T, start, remove int, insert ...T) {
	old := *list
	out := make([]T, 0, len(old)-remove+len(insert))
	out = append(out, old[:start]...)
	out = append(out, insert...)
	*list = append(out, old[start+remove:]...)
}
