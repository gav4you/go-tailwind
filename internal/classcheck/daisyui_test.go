package classcheck

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

func noOwn(string) bool { return false }

// daisyUI4 and daisyUI5 return a checker, and the classes in the whole stylesheet.
func daisyUI4(t *testing.T, options *tailwind.Obj) (*Checker, []string) {
	t.Helper()
	cfg, err := tailwind.ResolveConfig(options, "daisyui")
	if err != nil {
		t.Fatal(err)
	}
	css, err := tailwind.Build(cfg, "@tailwind components; @tailwind utilities;", tailwind.NewContext(cfg).ClassList())
	if err != nil {
		t.Fatal(err)
	}
	return Tailwind3(cfg, tailwind.NewContext(cfg), noOwn), classfind.Styled("", css).Classes
}

func daisyUI5(t *testing.T, importing string) (*Checker, []string) {
	t.Helper()
	compiled, err := tailwind4.Compile(importing+` @plugin "daisyui";`, tailwind4.Options{LoadModule: tailwind4.LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	c := Tailwind4(compiled, noOwn)
	css, err := compiled.Build(c.withLead(compiled.ClassList()...))
	if err != nil {
		t.Fatal(err)
	}
	return c, classfind.Styled("", css).Classes
}

func TestDaisyUI(t *testing.T) {
	four, _ := daisyUI4(t, nil)
	five, _ := daisyUI5(t, defaults4)
	prefixed4, _ := daisyUI4(t, tailwind.NewObj("prefix", "tw-"))
	prefixed5, _ := daisyUI5(t, `@import "tailwindcss" prefix(tw);`)
	for _, tt := range []struct {
		c                            *Checker
		classes, reason, suggestions string
	}{
		{five, "card-bordered", "is not in daisyUI 5", "card-border"},
		{five, "md:tabs-boxed!", "is not in daisyUI 5", "md:tabs-box!"},
		{five, "input-bordered", `is not in daisyUI 5, where "input" has a border without it`, ""},
		{five, "hover:form-control", `is not in daisyUI 5, which has "fieldset" in its place`, ""},
		{five, "label-text p-4 label", `is not in daisyUI 5, where "label" is enough`, ""},
		{five, "artboard", "is not in daisyUI 5", ""},
		{five, "rounded-btn", "is not in daisyUI 5", "rounded-field"},
		{five, "rounded-t-badge", "is not in daisyUI 5", "rounded-t-selector"},
		{five, "online p-4 avatar", "is not in daisyUI 5", "avatar-online"},
		{five, "phone-3 artboard", "is not in daisyUI 5", ""},
		{five, "hover " + Row, "is not in daisyUI 5", "hover:bg-base-300"},
		{five, "drawer-mobile", "is not in daisyUI 5", "lg:drawer-open"},
		{five, "tab-lifted tab", `is not in daisyUI 5, which has "tabs-lift" for the whole row of tabs`, ""},
		{five, "tab-sm", `is not in daisyUI 5, which has "tabs-sm" for the whole row of tabs`, ""},
		{five, "btn-group", `is not in daisyUI 5, which has "join" in its place`, ""},
		{prefixed5, "tw:md:card-bordered", "is not in daisyUI 5", "tw:md:card-border"},
		{prefixed5, "tw:form-control", `is not in daisyUI 5, which has "tw:fieldset" in its place`, ""},
		{prefixed5, "tw:offline tw:avatar", "is not in daisyUI 5", "tw:avatar-offline"},
		{prefixed5, "tw:hover " + Row, "is not in daisyUI 5", "tw:hover:bg-base-300"},

		{four, "table-compact", "is not in daisyUI 4", "table-sm"},
		{four, "tab-lifted tab", `is not in daisyUI 4, which has "tabs-lifted" for the whole row of tabs`, ""},
		{prefixed4, "md:!tw-menu-compact", "is not in daisyUI 4", "md:!tw-menu-sm"},
		{prefixed4, "tw-input-group", `is not in daisyUI 4, which has "tw-join" in its place`, ""},

		// Any other class, and one that is not where daisyUI had it
		{five, "form-control-lg", "", ""},
		{five, "-form-control", "", ""},
		{five, "online p-4", "", ""},
		{five, "phone-3 avatar", "", ""},
		{five, "phone-6", "", ""},
		{five, "hover btn", "", ""},
		{prefixed5, "form-control", "", ""},
		{prefixed5, "tw:offline avatar", "", ""},
		{prefixed4, "table-compact", "", ""},
	} {
		classes := strings.Fields(tt.classes)
		if tt.c.Exists(classes[0]) {
			t.Errorf("%s exists", classes[0])
		}
		f := tt.c.Judge(classes[0], classes[1:]...)
		got := strings.Join(f.Suggestions, " ")
		if f.Reason != tt.reason || tt.reason != "" && (got != tt.suggestions || !f.Likely) {
			t.Errorf("%s: likely %v, reason %q, suggestions %q; want %q, %q", tt.classes, f.Likely, f.Reason, got, tt.reason, tt.suggestions)
		}
	}

	// Without daisyUI they can be anything
	for _, c := range []*Checker{newChecker(t, nil), newChecker4(t, defaults4)} {
		for class := range dropped {
			if f := c.Judge(class, alone[class]); f.Reason != "" {
				t.Errorf("Tailwind %d without daisyUI: %s %s", c.version, class, f.Reason)
			}
		}
	}
}

// TestDropped compares the table with both versions of daisyUI.
func TestDropped(t *testing.T) {
	four, in4 := daisyUI4(t, nil)
	five, in5 := daisyUI5(t, defaults4)

	quotedRe := regexp.MustCompile(`"(.*?)"`)
	for class, now := range dropped {
		if slices.Contains(in5, class) {
			t.Errorf("daisyUI 5 has %s", class)
		}
		if size := class[strings.LastIndexByte(class, '-')+1:]; len(size) == 2 && now.class != "" && !strings.HasSuffix(now.class, "-"+size) {
			t.Errorf("%s has %s in its place, which is another size", class, now.class)
		}
		for _, v := range []struct {
			c  *Checker
			in []string
		}{{four, in4}, {five, in5}} {
			f := v.c.Judge(class, alone[class])
			if v.c.Exists(class) || f.Reason == "" && slices.Contains(v.in, class) { // artboard.phone-1
				continue
			}
			names := f.Suggestions
			for _, m := range quotedRe.FindAllStringSubmatch(f.Reason, -1) {
				names = append(names, m[1])
			}
			if len(names) == 0 && now.class != "" {
				t.Errorf("%s %s, without another name", class, f.Reason)
			}
			for _, name := range names {
				if !v.c.Exists(name) && !slices.Contains(v.in, name) {
					t.Errorf("%s %s, but there is no %s", class, f.Reason, name)
				}
			}
		}
	}

	// The first two parts of the table are what version 4 has no more. The table
	// lacks a few that only version 4 has: words that can be anything, and parts of
	// daisyUI that its documentation does not name.
	var gone, others []string
	for class := range dropped {
		if !slices.Contains(in4, class) {
			gone = append(gone, class)
		}
	}
	plain := newChecker(t, nil)
	for _, class := range in4 {
		if _, ok := dropped[class]; !ok && !slices.Contains(in5, class) && !cornersRe.MatchString(class) && !plain.Exists(class) {
			others = append(others, class)
		}
	}
	compare := func(what string, got []string, want string) {
		slices.Sort(got)
		if got, want := slices.Compact(got), strings.Fields(want); !slices.Equal(got, want) {
			t.Errorf("%s: got %s, want %s", what, got, want)
		}
	}
	compare("not in version 4", gone, `btn-group btn-group-horizontal btn-group-vertical drawer-mobile
		input-group input-group-lg input-group-md input-group-sm input-group-vertical input-group-xs
		menu-compact menu-normal tab-bordered tab-lg tab-lifted tab-md tab-sm tab-xs table-compact table-normal`)
	compare("only in version 4", others, `active bordered camera checkbox-mark compact display file-input-disabled focus horizontal
		input-disabled modal-scroll phone radio-mark select-disabled select-multiple tab-border tab-border-2 tab-border-3
		tab-border-none tab-rounded-lg tab-rounded-none table-zebra-zebra textarea-disabled toggle-mark`)
}
