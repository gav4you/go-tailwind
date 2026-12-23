package tailwind4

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

type walkFrame[T any] struct {
	nodes  *[]T
	offset int
	parent T // nil at the top level
}

// visit says where in the tree the walk is.
type visit[T any] struct {
	parent T // nil at the top level
	depth  int
	index  int
	list   *[]T
	stack  []walkFrame[T]
}

func (v *visit[T]) siblings() []T { return *v.list }

// path lists the node's ancestors, outermost first.
func (v *visit[T]) path() []T {
	path := make([]T, 0, len(v.stack))
	for _, frame := range v.stack[1:] {
		path = append(path, frame.parent)
	}
	return path
}

// walk visits every node of the tree. Either function may be nil.
func walk[T treeNode[T]](ast *[]T, enter, exit func(T, *visit[T]) walkAction[T]) {
	at := &visit[T]{list: ast, stack: make([]walkFrame[T], 1, 8)}
	at.stack[0] = walkFrame[T]{nodes: ast}

	for len(at.stack) > 0 {
		frame := &at.stack[len(at.stack)-1]
		list, offset := frame.nodes, frame.offset

		// Done with this level
		if offset >= len(*list) {
			at.stack = at.stack[:len(at.stack)-1]
			at.depth--
			continue
		}

		at.parent = frame.parent
		at.list = list

		// Enter phase: offsets are positive
		if offset >= 0 {
			at.index = offset
			n := (*list)[offset]
			var result walkAction[T]
			if enter != nil {
				result = enter(n, at)
			}
			switch result.kind {
			case walkContinue:
				frame.offset = ^offset // the exit phase is next, for the same node
				if children := n.children(); children != nil && len(*children) > 0 {
					at.depth++
					at.stack = append(at.stack, walkFrame[T]{nodes: children, parent: n})
				}
			case walkSkip:
				frame.offset = ^offset
			case walkStop:
				return
			case walkReplace:
				splice(list, offset, 1, result.nodes...)
			case walkReplaceStop:
				splice(list, offset, 1, result.nodes...)
				return
			case walkReplaceSkip:
				splice(list, offset, 1, result.nodes...)
				frame.offset += len(result.nodes)
			}
			continue
		}

		// Exit phase
		index := ^offset
		at.index = index
		var result walkAction[T]
		if exit != nil {
			result = exit((*list)[index], at)
		}
		switch result.kind {
		case walkContinue, walkSkip:
			frame.offset = index + 1
		case walkStop:
			return
		case walkReplaceStop:
			splice(list, index, 1, result.nodes...)
			return
		case walkReplace, walkReplaceSkip:
			splice(list, index, 1, result.nodes...)
			frame.offset = index + len(result.nodes)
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
