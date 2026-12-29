package look

import (
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

func TestDebug(t *testing.T) {
	c, _ := tailwind4.Compile(`@import "tailwindcss/utilities"; @import "tailwindcss/theme";`, tailwind4.Options{})
	css, _ := c.Build([]string{"2xl:px-0", "2xl:w-4/12"})
	t.Log(css)
	s := New(css)
	for class, r := range s.rules {
		for _, r := range r {
			t.Log(class, "=", r.where)
		}
	}
}
