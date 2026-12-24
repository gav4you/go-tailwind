package lazyregexp

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// TestMethods compares each method with the one of a regexp.Regexp.
func TestMethods(t *testing.T) {
	const source, text = `(a+)(b?)`, "xaab ab b"
	lazy, re := reflect.ValueOf(New(source)), reflect.ValueOf(regexp.MustCompile(source))
	for i := range lazy.NumMethod() {
		name := lazy.Type().Method(i).Name
		got, want := lazy.Method(i), re.MethodByName(name)
		if !want.IsValid() || got.Type() != want.Type() {
			t.Errorf("%s has the type %v", name, got.Type())
			continue
		}
		var args []reflect.Value
		for i := range got.Type().NumIn() {
			var arg any
			switch got.Type().In(i).Kind() {
			case reflect.String:
				arg = text
			case reflect.Slice:
				arg = []byte(text)
			case reflect.Int:
				arg = -1
			case reflect.Func:
				arg = strings.ToUpper
			}
			args = append(args, reflect.ValueOf(arg))
		}
		if got, want := got.Call(args)[0].Interface(), want.Call(args)[0].Interface(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s returned %v, want %v", name, got, want)
		}
	}
}

// TestFirstUse: a program compiles an expression when it first uses it, and a
// test at once.
func TestFirstUse(t *testing.T) {
	panics := func(f func()) (panics bool) {
		defer func() { panics = recover() != nil }()
		f()
		return
	}
	if !panics(func() { New("(") }) {
		t.Error("a test does not find a wrong expression")
	}
	inTest = false
	defer func() { inTest = true }()
	var r *Regexp
	if panics(func() { r = New("(") }) {
		t.Error("New compiles the expression")
	}
	if !panics(func() { r.MatchString("") }) {
		t.Error("the first use does not compile the expression")
	}
}
