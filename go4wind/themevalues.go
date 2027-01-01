package go4wind

import (
	"errors"
	"slices"
	"strings"
)

// ThemeResult is what [Theme] found.
type ThemeResult struct {
	Version int    // of Tailwind CSS: 3 or 4
	Input   string // the stylesheet, or "" if there is only a config
	Config  string // the config for Tailwind 3, or ""
	Values  []ThemeValue
}

// ThemeValue is a value of a theme for a program that is no browser.
type ThemeValue struct {
	// Variable is its name, such as "--color-brand", without the prefix of the project. Tailwind 3
	// has no variables, so there it is the name that Tailwind 4 has for such a value.
	Variable string
	// Group and Name are the two parts of that, "color" and "brand". Name is "" for a variable
	// such as "--spacing", and Group for one that is in no group of Tailwind's.
	Group, Name string
	// Theme is "" for the usual value. Another theme, such as "dark", has only what is different
	// in it.
	Theme string
	// Value is what needs no browser: "#3f3cbb" for a color, or "#3f3cbb80" if one can see through
	// it, and "18px" for a size. A variable that no stylesheet sets stays in it. Breakpoints are as
	// the project has them, because a script asks a browser about these.
	Value string
	// CSS is the value as the project has it, such as "oklch(0.43 0.19 279)".
	CSS string
}

// Theme returns the values of a project's theme: its colors, sizes, fonts and so on, with those of
// Tailwind that it has. They are for what is made without a browser, such as mails, images and PDF
// files, and for scripts that draw charts. The command writes them into a file for Go or
// JavaScript, with "go4wind theme -o theme.go".
//
// It is the theme of the stylesheet and the config in o. Without these it looks for them in o.Dir,
// and with several takes the ones that are nearest to it. Another theme can come from a
// `@theme dark { … }`, or from a rule such as .dark or [data-theme=dark] with variables.
func Theme(o Options) (res ThemeResult, err error) {
	err = guard(func() error {
		if err := o.check(); err != nil {
			return err
		}
		s := newMCPServer(o, CheckOptions{})
		p, _, err := s.project("")
		if err != nil {
			return err
		}
		if p.err != nil {
			return p.err
		}
		res = ThemeResult{Version: p.system.Version, Input: p.o.Input, Config: p.b.o.ConfigPath}
		for _, v := range p.system.PlainValues() {
			res.Values = append(res.Values, ThemeValue{v.Variable(), v.Group, v.Name, v.Theme, v.Value, v.CSS})
		}
		return nil
	})
	if err != nil && !strings.HasPrefix(err.Error(), "go4wind") {
		err = errors.New("go4wind: " + err.Error())
	}
	return res, err
}

// ValueOf returns the usual value of a variable, such as "--color-brand", or "" if there is none.
func (r ThemeResult) ValueOf(variable string) string {
	i := slices.IndexFunc(r.Values, func(v ThemeValue) bool { return v.Variable == variable && v.Theme == "" })
	if i < 0 {
		return ""
	}
	return r.Values[i].Value
}
