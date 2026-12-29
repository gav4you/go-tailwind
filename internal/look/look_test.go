package look

import (
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

func TestDebug(t *testing.T) {
	c, _ := tailwind4.Compile(`@import "tailwindcss/utilities"; @import "tailwindcss/theme";`, tailwind4.Options{})
	k := "shadow-[rgba(255,_255,_255,_0.1)_0px_0.5px_0px_0px_inset,_rgb(248,_249,_250)_0px_1px_5px_0px_inset]"
	css, _ := c.Build([]string{k})
	t.Log(css[:900])
	s := New(css)
	for c := range s.rules { t.Logf("%q", c) }
	t.Log(s.Of(Class{k, k}))
}
