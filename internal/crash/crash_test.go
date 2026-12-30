package crash

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func caught(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = Error(r)
		}
	}()
	f()
	return nil
}

// again panics once more with what f has panicked with, as many functions of the ports do.
func again(f func()) {
	defer func() {
		if r := recover(); r != nil {
			panic(r)
		}
	}()
	f()
}

func third(list []int) int { return list[2] }

func TestError(t *testing.T) {
	var none map[string]int
	var nobody *Crash
	report := regexp.MustCompile(`^This is a mistake in go4wind, and not in your project\. Please report it at https://github\.com/gav4you/go4wind/issues ` +
		`with these two lines and the version: internal/crash/crash_test\.go:\d+(, internal/crash/crash_test\.go:\d+)*$`)
	for _, c := range []struct {
		f       func()
		want    string
		isCrash bool
	}{
		{func() { third(nil) }, "runtime error: index out of range [2] with length 0", true},
		{func() { again(func() { again(func() { third(nil) }) }) }, "runtime error: index out of range [2] with length 0", true},
		{func() { none["a"] = 1 }, "assignment to entry in nil map", true},
		{func() { nobody.places = nil }, "runtime error: invalid memory address or nil pointer dereference", true},
		{func() { _ = any(1).(string) }, "interface conversion: interface {} is int, not string", true},
		{func() { strings.Repeat("a", -1) }, "strings: negative Repeat count", true},
		{func() { slices.SortFunc([]int{2, 1}, func(a, b int) int { return third(nil) }) }, "runtime error: index out of range [2] with length 0", true},
		{func() { panic("lightningcss: not ported") }, "lightningcss: not ported", true},
		{func() { panic(errors.New("there is no class flexx")) }, "there is no class flexx", false},
		{func() { again(func() { panic(errors.New("no")) }) }, "no", false},
		{func() { caught(func() { third(nil) }); panic(errors.New("no")) }, "no", false},
	} {
		what, more, isCrash := strings.Cut(fmt.Sprint(caught(c.f)), "\n")
		if what != "go4wind: "+c.want || isCrash != c.isCrash || isCrash && !report.MatchString(more) {
			t.Errorf("%s\n%s\nwant %s, and a report %v", what, more, c.want, c.isCrash)
		}
	}
	if err := caught(func() {}); err != nil {
		t.Error(err)
	}
}

// TestKeep has a panic go on on another goroutine. The nearest place comes first.
func TestKeep(t *testing.T) {
	what := make(chan any)
	var line int
	go func() {
		defer func() { what <- Keep(recover()) }()
		_, _, line, _ = runtime.Caller(0)
		third(nil)
	}()
	r := <-what
	var goError runtime.Error
	if !errors.As(r.(error), &goError) || r.(error).Error() != "runtime error: index out of range [2] with length 0" {
		t.Errorf("%T %[1]v is no error as those of Go", r)
	}
	want := fmt.Sprintf(`: internal/crash/crash_test\.go:\d+, internal/crash/crash_test\.go:%d$`, line+1)
	if err := caught(func() { panic(r) }); !regexp.MustCompile(want).MatchString(err.Error()) {
		t.Errorf("%v\nwant %s", err, want)
	}
	if no := errors.New("no"); Keep(no) != no || Keep(nil) != nil || Keep(r) != r {
		t.Error("something else changed")
	}
}

func TestPlaces(t *testing.T) {
	for name, c := range map[string]struct{ frames, want string }{
		"a plugin in Go that somebody has written": {`
			github.com/gav4you/go4wind/go4wind.caught /go/pkg/mod/github.com/gav4you/go4wind@v1.2.0/go4wind/builder.go
			runtime.gopanic /usr/local/go/src/runtime/panic.go
			runtime.goPanicIndex /usr/local/go/src/runtime/panic.go
			example.com/shop/plugins.Buttons /home/me/shop/plugins/buttons.go
			slices.SortFunc[...] /usr/local/go/src/slices/sort.go
			example.com/shop/plugins.All /home/me/shop/plugins/all.go
			github.com/gav4you/go4wind/tailwind.(*Context).run /go/pkg/mod/github.com/gav4you/go4wind@v1.2.0/tailwind/context.go
			main.main /home/me/shop/main.go`,
			"false /home/me/shop/plugins/buttons.go:4 /home/me/shop/plugins/all.go:6"},
		"one in package main, built with -trimpath": {`
			runtime.gopanic runtime/panic.go
			strings.Repeat strings/strings.go
			main.buttons shop/main.go
			github.com/gav4you/go4wind/tailwind.(*Context).run github.com/gav4you/go4wind@v1.2.0/tailwind/context.go`,
			"false shop/main.go:3"},
		"go4wind on Windows": {`
			runtime.gopanic C:/Program Files/Go/src/runtime/panic.go
			runtime.panicmem C:/Program Files/Go/src/runtime/panic.go
			github.com/gav4you/go4wind/internal/intellisense.(*System).Find[...].func1 D:/a/go4wind/internal/intellisense/find.go
			github.com/gav4you/go4wind/internal/intellisense.(*System).Find[...] D:/a/go4wind/internal/intellisense/find.go
			main.main D:/a/go4wind/cmd/go4wind/main.go`,
			"true internal/intellisense/find.go:3 internal/intellisense/find.go:4"},
		"the engine for JavaScript, built with -trimpath": {`
			runtime.gopanic runtime/panic.go
			github.com/dop251/goja.(*vm).run github.com/dop251/goja@v0.0.0-20260311135729-065cd970411c/vm.go
			github.com/gav4you/go4wind/go4windjs.(*engine).run github.com/gav4you/go4wind/go4windjs/go4windjs.go`,
			"true github.com/dop251/goja/vm.go:2 go4windjs/go4windjs.go:3"},
		"no more than four": {`
			runtime.gopanic /usr/local/go/src/runtime/panic.go
			github.com/gav4you/go4wind/tailwind4.a /x/tailwind4/a.go
			github.com/gav4you/go4wind/tailwind4.b /x/tailwind4/b.go
			github.com/gav4you/go4wind/tailwind4.c /x/tailwind4/c.go
			github.com/gav4you/go4wind/tailwind4.d /x/tailwind4/d.go
			github.com/gav4you/go4wind/tailwind4.e /x/tailwind4/e.go`,
			"true tailwind4/a.go:2 tailwind4/b.go:3 tailwind4/c.go:4 tailwind4/d.go:5"},
	} {
		var frames []runtime.Frame
		for i, line := range strings.Split(strings.TrimSpace(c.frames), "\n") {
			function, file, _ := strings.Cut(strings.TrimSpace(line), " ")
			frames = append(frames, runtime.Frame{Function: function, File: file, Line: i + 1})
		}
		list, isOurs := places(slices.Values(frames))
		if got := strings.Join(append([]string{fmt.Sprint(isOurs)}, list...), " "); got != c.want {
			t.Errorf("%s:\n%s, want\n%s", name, got, c.want)
		}
	}
}
