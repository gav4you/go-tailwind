// Package crash says where in its code go4wind has crashed.
//
// The ports refuse some input with a panic that has an error with the reason. What Go itself
// panics with, such as an index out of range, is a mistake in go4wind. Mostly nobody else can
// repeat it, because that takes the project of whoever has it. So the message says where it is.
package crash

import (
	"fmt"
	"iter"
	"path"
	"runtime"
	"slices"
	"strings"
)

const module = "github.com/gav4you/go4wind"

// Error returns an error for what recover has returned. The function that is deferred has to call
// it, or one that it calls: the places are known until that one returns.
func Error(r any) error {
	c, ok := Keep(r).(*Crash)
	if !ok {
		return fmt.Errorf("go4wind: %v", r)
	}
	at := strings.Join(c.places, ", ")
	if !c.isOurs {
		return fmt.Errorf("go4wind: %v, at %s", c.what, at)
	}
	return fmt.Errorf("go4wind: %v\nThis is a mistake in go4wind, and not in your project. Please report it at https://%s/issues with these two lines and the version: %s", c.what, module, at)
}

// Crash is a panic that knows where it began.
type Crash struct {
	what   any
	places []string // the nearest first
	isOurs bool     // and not of a function that go4wind was given
}

func (c *Crash) Error() string { return fmt.Sprint(c.what) }

// RuntimeError makes it an error as those of Go, which nothing takes for a refusal.
func (c *Crash) RuntimeError() {}

// Keep returns what to panic with on another goroutine, or later, for what recover has returned
// here. The places are gone by then.
func Keep(r any) any {
	switch r.(type) {
	case nil, *Crash:
		return r
	case runtime.Error:
	case error:
		return r
	}
	callers := make([]uintptr, 1000)
	n := runtime.Callers(2, callers)
	for n == len(callers) && n < 1e6 {
		callers = make([]uintptr, 10*n)
		n = runtime.Callers(2, callers)
	}
	c := &Crash{what: r}
	c.places, c.isOurs = places(func(yield func(runtime.Frame) bool) {
		frames := runtime.CallersFrames(callers[:n])
		for f, more := frames.Next(); yield(f) && more; {
			f, more = frames.Next()
		}
	})
	return c
}

// places returns where a panic began, and what has called that, up to four places.
func places(frames iter.Seq[runtime.Frame]) (list []string, isOurs bool) {
	goRoot, isAll := "", false
	for f := range frames {
		if f.Function == "runtime.gopanic" {
			// What was deferred may have panicked again with what it got. The first one is the last here
			list, isAll = nil, false
			goRoot = strings.TrimSuffix(f.File, "runtime/panic.go")
			continue
		}
		if isAll || isGo(f, goRoot) {
			continue
		}
		file, ours := inOurs(f)
		if len(list) == 0 {
			isOurs = ours
		}
		// Who has called a function that go4wind was given doesn't matter
		isAll = ours != isOurs || len(list) == 4
		if place := fmt.Sprintf("%s:%d", file, f.Line); !isAll && !slices.Contains(list, place) {
			list = append(list, place)
		}
	}
	return list, isOurs
}

// isGo reports whether a function is one of Go's own, such as strings.Repeat. With -trimpath the
// files have no root, and those of modules have a domain in front.
func isGo(f runtime.Frame, root string) bool {
	first, _, _ := strings.Cut(f.File, "/")
	return strings.HasPrefix(f.File, root) && !strings.HasPrefix(f.Function, "main.") && (root != "" || !strings.Contains(first, "."))
}

// inOurs returns the file of a function. If it is one of go4wind, or of what go4windjs uses, that is
// the path in the repository.
func inOurs(f runtime.Frame) (file string, isOurs bool) {
	for _, m := range []string{module, "github.com/dop251/goja", "github.com/dlclark/regexp2"} {
		if rest, ok := strings.CutPrefix(f.Function, m); ok && (rest[0] == '/' || rest[0] == '.') {
			folder, name := path.Split(strings.TrimPrefix(f.Function, module+"/"))
			name, _, _ = strings.Cut(name, ".")
			return path.Join(folder, name, path.Base(f.File)), true
		}
	}
	return f.File, false
}
