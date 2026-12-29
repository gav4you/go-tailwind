package upgrade

import (
	"strings"
	"testing"
)

// opacityFor is an Opacity for a Tailwind that has the variants in the order of the list, each
// winning against those before it.
func opacityFor(variants ...string) *Opacity {
	place := func(all string) (sum int) {
		for _, v := range strings.Split(all, ":") {
			for i, name := range variants {
				if v == name {
					sum = max(sum, i+1)
				}
			}
		}
		return sum
	}
	order := func(a, b string) int { return place(a) - place(b) }
	colors := func(class string) string {
		_, name := CutVariants(class, ":")
		name = strings.TrimPrefix(name, "!")
		if name, ok := strings.CutPrefix(name, "bg-"); ok && !strings.HasPrefix(name, "opacity-") {
			return name
		}
		return ""
	}
	return &Opacity{
		Separator: ":",
		Sets:      func(class, _ string) bool { name := colors(class); return name != "" && name != "transparent" },
		Colors:    func(class, _ string) bool { return colors(class) != "" },
		Order3:    order,
		Order4:    order,
	}
}

func TestOpacity(t *testing.T) {
	for _, c := range []struct {
		name, classes, want string // a class with |1 is in the branch 1
		notes               int
	}{
		{"one of each", "bg-red bg-opacity-50 p-1", "bg-red/50 p-1", 0},
		{"no color", "bg-opacity-50", "bg-opacity-50", 1},
		{"a color without opacity", "bg-transparent bg-opacity-50", "bg-transparent", 0},
		{"all of it", "bg-red bg-opacity-100", "bg-red", 0},
		{"important ones", "!bg-red !bg-opacity-50 bg-blue", "!bg-red/50 bg-blue", 0},
		{"only the opacity is important", "bg-red !bg-opacity-50", "bg-red/50", 0},
		{"a state", "bg-red hover:bg-opacity-50", "bg-red hover:bg-red/50", 0},
		{"a color in brackets with a colon", "[&:hover]:bg-red [&:hover]:bg-opacity-50", "[&:hover]:bg-red/50", 0},
		{"a color for a state", "bg-red hover:bg-blue bg-opacity-50", "bg-red/50 hover:bg-blue", 0},
		{"two states", "bg-red hover:bg-opacity-50 focus:bg-blue", "bg-red hover:bg-red/50 focus:bg-blue", 0},
		{"a color in a branch", "bg-opacity-50 bg-red|1 bg-blue|2", "bg-red/50 bg-blue/50", 0},
		{"an opacity in a branch", "bg-red bg-opacity-50|1", "bg-red bg-red/50", 0},
		{"a color and an opacity in two branches", "bg-red|1 bg-opacity-50|2", "bg-red", 0},
		{"a color in a branch, and a state", "bg-red|1 hover:bg-opacity-50", "bg-red hover:bg-opacity-50", 1},
		{"a color in a branch, and one that is always there", "bg-blue bg-red|1 hover:bg-opacity-50", "bg-blue bg-red hover:bg-opacity-50", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			var classes []*Class
			for _, word := range strings.Fields(c.classes) {
				name, branch, _ := strings.Cut(word, "|")
				class := &Class{Name: name}
				if branch != "" {
					class.Branch = int(branch[0] - '0')
				}
				classes = append(classes, class)
			}
			notes := 0
			opacityFor("hover", "focus").Upgrade(classes, func(*Class, string) { notes++ })
			var got []string
			for _, class := range classes {
				if name := cmpNew(class); name != "" {
					got = append(got, name)
				}
			}
			if got := strings.Join(got, " "); got != c.want || notes != c.notes {
				t.Errorf("got %q with %d notes, want %q with %d", got, notes, c.want, c.notes)
			}
		})
	}
}
