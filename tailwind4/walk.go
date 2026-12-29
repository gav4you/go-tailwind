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
	new     *newNodes[T]
}

// newNodes is the start of the list that takes the place of another one, once nodes
// in it were replaced.
type newNodes[T any] struct {
	done  []T
	added []T // the walk visits these before it goes on with the old list, the first one last
}

// next is the node to visit, and false at the end of the list.
func (f *walkFrame[T]) next() (n T, ok bool) {
	if f.new != nil && len(f.new.added) > 0 {
		return f.new.added[len(f.new.added)-1], true
	}
	if f.offset < len(*f.nodes) {
		return (*f.nodes)[f.offset], true
	}
	return n, false
}

// leave goes on to the node after this one.
func (f *walkFrame[T]) leave(n T) {
	if f.new == nil {
		f.offset++
	} else {
		f.replace(n)
	}
}

// replace puts other nodes in the place of this one, which the walk does not visit.
// The old list stays as it is, because nodes can share it.
func (f *walkFrame[T]) replace(nodes ...T) {
	f.remove()
	f.new.done = append(f.new.done, nodes...)
}

// insert puts other nodes in the place of this one, which are the next ones to visit.
func (f *walkFrame[T]) insert(nodes ...T) {
	f.remove()
	for _, n := range slices.Backward(nodes) {
		f.new.added = append(f.new.added, n)
	}
}

func (f *walkFrame[T]) remove() {
	if f.new == nil {
		f.new = &newNodes[T]{done: append(make([]T, 0, len(*f.nodes)), (*f.nodes)[:f.offset]...)}
	}
	if len(f.new.added) > 0 {
		f.new.added = f.new.added[:len(f.new.added)-1]
	} else {
		f.offset++
	}
}

// index is the place of this node in the new list.
func (f *walkFrame[T]) index() int {
	if f.new == nil {
		return f.offset
	}
	return len(f.new.done)
}

// after lists the nodes after this one.
func (f *walkFrame[T]) after() []T {
	if f.new == nil || len(f.new.added) == 0 {
		return (*f.nodes)[f.offset+1:]
	}
	nodes := slices.Clone(f.new.added[:len(f.new.added)-1])
	slices.Reverse(nodes)
	return append(nodes, (*f.nodes)[f.offset:]...)
}

// finish puts the new nodes in the list.
func (f *walkFrame[T]) finish(changed changedLists[T]) {
	if f.new == nil {
		return
	}
	old := *f.nodes
	slices.Reverse(f.new.added)
	*f.nodes = slices.Concat(f.new.done, f.new.added, old[f.offset:])
	if changed != nil && len(old) > 0 {
		changed[&old[0]] = changedList[T]{old, *f.nodes}
	}
}

// changedLists has the lists where nodes were replaced, by the first element of the
// old ones. In JavaScript several nodes can have one array of children, and what takes
// the place of a node in it is then the same for all of them. That matters for a source
// map, which has only the last place of a node.
type changedLists[T any] map[*T]changedList[T]

type changedList[T any] struct{ old, new []T }

// update changes a list that is one of the old ones.
func (c changedLists[T]) update(list *[]T) {
	if len(c) == 0 || len(*list) == 0 {
		return
	}
	if l, ok := c[&(*list)[0]]; ok && len(l.old) == len(*list) {
		*list = l.new
	}
}

// visit says where in the tree the walk is.
type visit[T any] struct {
	parent T // nil at the top level
	stack  []walkFrame[T]
}

// index is the place of the node in the list that it is in.
func (v *visit[T]) index() int { return v.stack[len(v.stack)-1].index() }

// after lists the node's siblings that come after it.
func (v *visit[T]) after() []T { return v.stack[len(v.stack)-1].after() }

// siblings lists the nodes that are in the same list now, the node itself too.
func (v *visit[T]) siblings() []T {
	f := &v.stack[len(v.stack)-1]
	if f.new == nil {
		return *f.nodes
	}
	nodes := slices.Clone(f.new.done)
	for _, n := range slices.Backward(f.new.added) {
		nodes = append(nodes, n)
	}
	return append(nodes, (*f.nodes)[f.offset:]...)
}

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
	walkShared(ast, nil, enter, exit)
}

// walkShared is walk for a tree with lists that several nodes share: what replaces a
// node is the same for all of them.
func walkShared[T treeNode[T]](ast *[]T, changed changedLists[T], enter, exit func(T, *visit[T]) walkAction[T]) {
	changed.update(ast)
	at := &visit[T]{stack: make([]walkFrame[T], 1, 4)}
	at.stack[0] = walkFrame[T]{nodes: ast}

	stop := func() {
		for i := range at.stack {
			at.stack[i].finish(changed)
		}
	}
	frame := &at.stack[0]
	for {
		n, ok := frame.next()
		if !ok {
			frame.finish(changed)
			at.stack = at.stack[:len(at.stack)-1]
			if len(at.stack) == 0 {
				return
			}
			frame = &at.stack[len(at.stack)-1]
			at.parent = frame.parent
			continue
		}

		if !frame.entered {
			var result walkAction[T]
			if enter != nil {
				result = enter(n, at)
			}
			switch result.kind {
			case walkContinue:
				if children := n.children(); children != nil && len(*children) > 0 {
					if len(at.stack) == maxTreeDepth {
						throw(tooDeep)
					}
					changed.update(children)
					frame.entered = true
					at.stack = append(at.stack, walkFrame[T]{nodes: children, parent: n})
					frame = &at.stack[len(at.stack)-1]
					at.parent = n
					continue
				}
			case walkStop:
				stop()
				return
			case walkReplace, walkReplaceStop:
				frame.insert(result.nodes...)
				if result.kind == walkReplaceStop {
					stop()
					return
				}
				continue
			case walkReplaceSkip:
				frame.replace(result.nodes...)
				continue
			}
		}

		// The walk is through with the node and those in it
		frame.entered = false
		if exit == nil {
			frame.leave(n)
			continue
		}
		switch result := exit(n, at); result.kind {
		case walkContinue, walkSkip:
			frame.leave(n)
		case walkStop:
			stop()
			return
		case walkReplace, walkReplaceSkip, walkReplaceStop:
			frame.replace(result.nodes...)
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
