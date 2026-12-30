package nodejs

import (
	"errors"
	"sync"

	"github.com/gav4you/go4wind/tailwind"
)

// late has the files that Go has read for a [Node], and whether they have to run in it from now
// on. A function in a config or a plugin runs when its classes are made, and only then it can
// turn out that it needs JavaScript.
var late struct {
	sync.Mutex
	inNode map[string]bool
}

// ReadInGo notes that Go could read a file.
func ReadInGo(file string) {
	late.Lock()
	defer late.Unlock()
	if late.inNode == nil {
		late.inNode = map[string]bool{}
	}
	if !late.inNode[file] {
		late.inNode[file] = false
	}
}

// NeedsNode reports whether a file has to run in Node, because Again was called since Go read it.
func NeedsNode(file string) bool {
	late.Lock()
	defer late.Unlock()
	return late.inNode[file]
}

// Again reports whether a build that has stopped with err can go well if everything is loaded
// again, because the configs and plugins will run in Node then.
func Again(err error) bool {
	if needs := (*tailwind.UnsupportedError)(nil); !errors.As(err, &needs) {
		return false
	}
	late.Lock()
	defer late.Unlock()
	for file := range late.inNode {
		late.inNode[file] = true
	}
	return len(late.inNode) > 0
}

// MayMove reports whether Again can be true.
func MayMove() bool {
	late.Lock()
	defer late.Unlock()
	return len(late.inNode) > 0
}
