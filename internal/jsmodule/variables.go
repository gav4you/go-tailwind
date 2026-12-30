package jsmodule

import (
	"slices"
	"sync"
	"sync/atomic"
)

// HasNode says that configs and plugins which Go can't run will run in Node.
var HasNode atomic.Bool

var asked struct {
	mu    sync.Mutex
	names []string
}

// AskFor remembers that a config or a plugin has asked for environment variables, whether they
// are set or not. A build that keeps what it made has to know them.
func AskFor(variables ...string) {
	if len(variables) == 0 {
		return
	}
	asked.mu.Lock()
	defer asked.mu.Unlock()
	for _, name := range variables {
		if !slices.Contains(asked.names, name) {
			asked.names = append(asked.names, name)
		}
	}
}

// Variables returns the names that AskFor was called with so far.
func Variables() []string {
	asked.mu.Lock()
	defer asked.mu.Unlock()
	return slices.Clone(asked.names)
}
