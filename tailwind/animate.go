package tailwind

// Port of tailwindcss-animate 1.0.7 (MIT, Jamie Kyle).

import "strings"

func animatePlugin(options *Obj) (*PluginDef, error) {
	// like is a section of the theme with the values of another one
	like := func(section string, own ...any) ConfigFunc {
		return func(a *FuncArgs) any {
			values := NewObj(own...)
			section, _ := a.Theme(section, nil).(*Obj)
			for name, value := range section.All() {
				values.Set(name, value)
			}
			return values
		}
	}
	same := func(names ...string) *Obj {
		values := NewObj()
		for _, name := range names {
			values.Set(name, name)
		}
		return values
	}
	frame := func(motion string) *Obj {
		return NewObj(
			"opacity", "var(--tw-"+motion+"-opacity, 1)",
			"transform", strings.ReplaceAll("translate3d(var(--tw-*-translate-x, 0), var(--tw-*-translate-y, 0), 0) "+
				"scale3d(var(--tw-*-scale, 1), var(--tw-*-scale, 1), var(--tw-*-scale, 1)) rotate(var(--tw-*-rotate, 0))", "*", motion),
		)
	}
	d, err := handlerOnly(animate)(options)
	if err != nil {
		return nil, err
	}
	d.Config = NewObj("theme", NewObj("extend", NewObj(
		"animationDelay", like("transitionDelay"),
		"animationDuration", like("transitionDuration", "0", "0ms"),
		"animationTimingFunction", like("transitionTimingFunction"),
		"animationFillMode", same("none", "forwards", "backwards", "both"),
		"animationDirection", same("normal", "reverse", "alternate", "alternate-reverse"),
		"animationOpacity", like("opacity", "DEFAULT", 0.0),
		"animationTranslate", like("translate", "DEFAULT", "100%"),
		"animationScale", like("scale", "DEFAULT", 0.0),
		"animationRotate", like("rotate", "DEFAULT", "30deg"),
		"animationRepeat", same("0", "1", "infinite"),
		"keyframes", NewObj("enter", NewObj("from", frame("enter")), "exit", NewObj("to", frame("exit"))),
	)))
	return d, nil
}

func animate(api *PluginAPI) {
	motion := func(name string) *Obj {
		o := NewObj("animationName", name, "animationDuration", api.Theme("animationDuration.DEFAULT"))
		for _, part := range []string{"opacity", "scale", "rotate", "translate-x", "translate-y"} {
			o.Set("--tw-"+name+"-"+part, "initial")
		}
		return o
	}
	// match adds utilities that set a property to a value of the theme; each has
	// its name, the property, and what goes before the value
	match := func(section string, withDefault bool, utilities ...[3]string) {
		var values *Obj
		if withDefault {
			values = api.ThemeObj(section)
		} else {
			values = api.themeEntries(section).Clone()
			values.Delete("DEFAULT")
		}
		var named []NamedUtility
		for _, u := range utilities {
			named = append(named, NamedUtility{Name: u[0], Fn: func(value, _ any) []*Obj {
				if u[2] != "" {
					value = u[2] + jsString(value)
				}
				return []*Obj{NewObj(u[1], value)}
			}})
		}
		api.MatchUtilities(named, MatchOptions{Values: values})
	}

	api.AddUtilities(NewObj(
		"@keyframes enter", api.Theme("keyframes.enter"),
		"@keyframes exit", api.Theme("keyframes.exit"),
		".animate-in", motion("enter"),
		".animate-out", motion("exit"),
	), nil)
	match("animationOpacity", true, [3]string{"fade-in", "--tw-enter-opacity"}, [3]string{"fade-out", "--tw-exit-opacity"})
	match("animationScale", true, [3]string{"zoom-in", "--tw-enter-scale"}, [3]string{"zoom-out", "--tw-exit-scale"})
	match("animationRotate", true, [3]string{"spin-in", "--tw-enter-rotate"}, [3]string{"spin-out", "--tw-exit-rotate"})
	match("animationTranslate", true,
		[3]string{"slide-in-from-top", "--tw-enter-translate-y", "-"},
		[3]string{"slide-in-from-bottom", "--tw-enter-translate-y"},
		[3]string{"slide-in-from-left", "--tw-enter-translate-x", "-"},
		[3]string{"slide-in-from-right", "--tw-enter-translate-x"},
		[3]string{"slide-out-to-top", "--tw-exit-translate-y", "-"},
		[3]string{"slide-out-to-bottom", "--tw-exit-translate-y"},
		[3]string{"slide-out-to-left", "--tw-exit-translate-x", "-"},
		[3]string{"slide-out-to-right", "--tw-exit-translate-x"})
	match("animationDuration", false, [3]string{"duration", "animationDuration"})
	match("animationDelay", true, [3]string{"delay", "animationDelay"})
	match("animationTimingFunction", false, [3]string{"ease", "animationTimingFunction"})
	api.AddUtilities(NewObj(
		".running", NewObj("animationPlayState", "running"),
		".paused", NewObj("animationPlayState", "paused"),
	), nil)
	match("animationFillMode", true, [3]string{"fill-mode", "animationFillMode"})
	match("animationDirection", true, [3]string{"direction", "animationDirection"})
	match("animationRepeat", true, [3]string{"repeat", "animationIterationCount"})
}
