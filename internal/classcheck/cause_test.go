package classcheck

import (
	"fmt"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

func TestCause(t *testing.T) {
	three := newChecker(t, func(cfg *tailwind.Config) {
		colors, _ := cfg.Theme.Get("colors")
		colors.(*tailwind.Obj).Set("brand", tailwind.NewObj("600", "#111", "700", "#222", "900", "#333"))
	})
	alpha, err := tailwind.ResolveConfig(tailwind.NewObj("theme", tailwind.NewObj("extend", tailwind.NewObj("colors", tailwind.NewObj("primary", "var(--primary)")))))
	if err != nil {
		t.Fatal(err)
	}
	four := newChecker4(t, defaults4+` @theme { --color-brand-600: #111; --color-brand-700: #222; }`, "btn")
	prefixed := newChecker4(t, `@import "tailwindcss" prefix(tw);`)
	daisy, _ := daisyUI5(t, defaults4)
	for _, tt := range []struct {
		c           *Checker
		class, want string // the kind, what and the name
	}{
		{three, "hover:bg-muted", "ThemeLacks color muted"},
		{three, "text-muted-foreground/80", "ThemeLacks color muted-foreground"},
		{three, "!border-input", "ThemeLacks color input"},
		{three, "text-heading", "ThemeLacks color heading"}, // or a size
		{three, "font-heading", "ThemeLacks font heading"},
		{three, "text-brand-500", "ThemeLacks color brand-500"}, // and not a slip for brand-600
		{three, "dark:bg-brand-500/20", "ThemeLacks color brand-500"},
		{three, "xs:flex", "ThemeLacks breakpoint xs"},
		{three, "text-gry-500", "Wrong class text-gry-500"},
		{three, "md:hover:flx", "Wrong class flx"},
		{three, "h-13", "Wrong class h-13"},
		{three, "hovr:flex", "Wrong variant hovr"},
		{three, "animate-in", "NotLoaded  tailwindcss-animate"},
		{three, "prose-headings:mt-2", "NotLoaded  @tailwindcss/typography"},
		{Tailwind3(alpha, tailwind.NewContext(alpha), noOwn), "hover:bg-primary/90", "NoAlpha  var(--primary)"},
		{four, "bg-muted", "ThemeLacks color muted"},
		{four, "md:text-brand-500!", "ThemeLacks color brand-500"},
		{four, "md:bg-opacity-50", "Outdated Tailwind bg-opacity-50"},
		{four, "hover:w-[--width]", "Outdated Tailwind w-[--width]"},
		{four, "hover:btn", "NotUtility  btn"},
		{prefixed, "tw:hover:flx", "Wrong class flx"},
		{prefixed, "tw:bg-muted", "ThemeLacks color muted"},
		{daisy, "md:input-bordered", "Outdated daisyUI input-bordered"},
		{daisy, "form-control", "Outdated daisyUI form-control"},
	} {
		cause := tt.c.Judge(tt.class).Cause
		kind := [...]string{NoCause: "NoCause", Wrong: "Wrong", ThemeLacks: "ThemeLacks", NotLoaded: "NotLoaded", Outdated: "Outdated", NotUtility: "NotUtility", NoAlpha: "NoAlpha"}[cause.Kind]
		if got := fmt.Sprint(kind, " ", cause.What, " ", cause.Name); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.class, got, tt.want)
		}
	}
}
