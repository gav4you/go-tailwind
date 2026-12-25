//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package notify

type system struct{}

func open() (system, bool) { return system{}, false }

func (system) listen() {}

// Follow says what to listen to from now on.
func (system) Follow(f Files) (all, isNew bool) { return false, false }

func (system) end() {}
