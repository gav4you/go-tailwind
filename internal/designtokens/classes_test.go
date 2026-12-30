package designtokens

import (
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// uses has a class for each kind of value, and the property that it sets.
var uses = map[kind][2]string{
	color: {"bg", "background-color"}, font: {"font", "font-family"}, text: {"text", "font-size"}, weight: {"font", "font-weight"}, leading: {"leading", "line-height"}, tracking: {"tracking", "letter-spacing"},
	spacing: {"p", "padding"}, radius: {"rounded", "border-radius"}, borderWidth: {"border", "border-width"}, shadow: {"shadow", "box-shadow"}, insetShadow: {"inset-shadow", "box-shadow"}, blur: {"blur", "filter"}, opacity: {"opacity", "opacity"},
	container: {"max-w", "max-width"}, aspect: {"aspect", "aspect-ratio"}, zIndex: {"z", "z-index"}, duration: {"duration", "transition-duration"}, delay: {"delay", "transition-delay"}, ease: {"ease", "transition-timing-function"},
}

// classOf returns a class that uses a value, and what its CSS has with Tailwind 4. property is what has to
// be in it once, or "" for the part of a text style and for a breakpoint.
func classOf(v *Value) (class, property, want string) {
	k, name, value := kind(v.Group), v.Name, "var("+v.Variable()+")"
	if k != breakpoint && k != shadow && k != insetShadow { // with these, Tailwind takes _ as it is
		name = strings.ReplaceAll(name, "_", ".")
	}
	if style, _, isPart := strings.Cut(name, "--"); isPart {
		return "text-" + style, "", value
	}
	if k == breakpoint {
		return name + ":flex", "", "(width >= " + v.In[""].Plain + ")"
	}
	class, property = uses[k][0], uses[k][1]
	if name != "" {
		class += "-" + name
	}
	switch {
	case k == shadow || k == insetShadow: // the class changes the color in it
		return class, property, "--tw-" + string(k) + ": "
	case k == blur:
		return class, property, "--tw-blur: blur(" + value + ")"
	case name == "" && k == borderWidth:
		return class, property, property + ": " + v.In[""].CSS
	}
	return class, property, property + ": " + value
}

// Each value has a class that uses it, with Tailwind 4 and with Tailwind 3.
func TestClasses(t *testing.T) {
	theme := read(t, folderOf(t, "a.json", tokensOf(t,
		"color/brand", "color", "", "color/gray/500", "color", `"oklch(55.1% 0.027 264.364)"`, "color/gray", "color", `"rgb(0 0 0 / 0.5)"`, "color/gray/0,5", "color", "", "color/base", "color", "", "color/text/muted", "color", "", "color/none", "color", "", "background/gray", "color", `"#222"`,
		"font/family/sans", "fontFamily", "", "font/family/code", "fontFamily", `["Fira Code", "monospace"]`, "font/family/default", "fontFamily", "",
		"font size/md", "dimension", "", "font size/base", "dimension", "", "font size/brand", "dimension", "", "font size/center", "dimension", "", "font size/default", "dimension", "",
		"text/title", "typography", `{"fontFamily": "Inter", "fontSize": "20px", "lineHeight": 1.2, "fontWeight": "bold", "letterSpacing": "1px"}`, "heading/h1/size", "dimension", "", "heading/h1/height", "number", "", "heading/h1/weight", "number", "700",
		"font weight/bold", "fontWeight", "", "font weight/code", "fontWeight", "", "font weight/default", "fontWeight", "", "line height/tight", "number", "", "line height/6", "dimension", "", "line height", "number", "", "letter spacing/wide", "dimension", "", "letter spacing", "dimension", "",
		"space/4", "dimension", "", "space/0.5", "dimension", "", "space/md", "dimension", "", "space/full", "dimension", "", "space/none", "dimension", `"0"`, "space/negative/2", "dimension", `"-8px"`, "space", "dimension", "",
		"radius/md", "dimension", "", "radius/s", "dimension", "", "radius/full", "dimension", `"999px"`, "radius/default", "dimension", "", "border width/2", "dimension", "", "border width/brand", "dimension", "", "border width/x", "dimension", "", "border width/default", "dimension", "",
		"shadow/sm", "shadow", "", "shadow/default", "shadow", "", "shadow/pressed", "shadow", `"inset 0 1px 2px #000"`, "blur/sm", "dimension", "", "blur/default", "dimension", "", "opacity/50", "opacity", "0.55", "opacity/default", "opacity", "0.5",
		"container/md", "dimension", "", "container/4", "dimension", "", "container/max", "dimension", "", "container", "dimension", "", "breakpoint/md", "dimension", `"800px"`, "breakpoint/wide", "dimension", `"100rem"`, "aspect ratio/video", "string", `"4 / 3"`, "aspect ratio/card", "number", "",
		"z index/10", "number", "", "z index/modal", "number", "", "z index/default", "number", "", "duration/150", "duration", "", "duration/fast", "duration", "", "duration/default", "duration", "", "delay/fast", "duration", "", "ease/out", "cubicBezier", "", "ease/default", "cubicBezier", "")), "a.json")
	if theme.Left != nil || theme.Problems != nil {
		t.Errorf("%s", said(theme))
	}

	four, err := tailwind4.Compile("@import \"tailwindcss\";\n"+theme.CSS("x"), tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	editor := four.Editor()
	config, err := tailwind.ParseJSON([]byte(`{"content": [], "theme": {"extend": ` + theme.JSON() + `}}`))
	if err != nil {
		t.Fatal(err)
	}
	three := func(class string) string {
		cfg, err := tailwind.ResolveConfig(config.(*tailwind.Obj))
		if err != nil {
			t.Fatal(err)
		}
		css, err := tailwind.Build(cfg, "@tailwind utilities;", []string{class})
		if err != nil {
			t.Fatal(err)
		}
		return css
	}
	seen := map[kind]bool{}
	for _, v := range theme.Values {
		k := kind(v.Group)
		seen[k] = true
		class, property, want := classOf(v)
		if css := " " + textOfCSS(editor.CSS(class)); !strings.Contains(css, want) || property != "" && strings.Count(css, " "+property+": ") != 1 {
			t.Errorf("%s has no %s with Tailwind 4: %s", class, want, css)
		}
		if k == breakpoint {
			if css := three(class); !strings.Contains(css, "(min-width: "+map[string]string{"md": "800px", "wide": "1600px"}[v.Name]+")") {
				t.Errorf("%s is %s with Tailwind 3", class, css)
			}
		}
		if property == "" {
			continue
		}
		switch class { // Tailwind 3 has no classes for the first one, and has the second one in transition
		case "inset-shadow-pressed":
			class = "shadow-inset-pressed"
		case "ease":
			class = "transition"
		}
		if css := three(class); !strings.Contains(css, property+": ") || strings.Count(css, "{") != 1 {
			t.Errorf("%s has no %s with Tailwind 3: %s", class, property, css)
		}
	}
	for k := range uses {
		if !seen[k] {
			t.Errorf("there is no %s", k)
		}
	}

	// All that a few of them do. text-muted is for color/text/muted, max-w-md isn't the small size, and gray
	// has shades and a value of its own
	for class, want := range map[string][2]string{
		"text-muted":     {"color: var(--color-text-muted);", "--tw-text-opacity: 1; color: rgb(17 17 17 / var(--tw-text-opacity, 1))"},
		"bg-gray":        {"background-color: var(--color-gray);", "background-color: rgb(0 0 0 / 0.5)"},
		"bg-gray-500/40": {"background-color: color-mix(in oklab, var(--color-gray-500) 40%, transparent);", "background-color: rgb(106 114 130 / 0.4)"},
		"max-w-md":       {"max-width: var(--container-md);", "max-width: 0.75rem"},
		"max-w-none":     {"max-width: none;", "max-width: none"},
		"text-title": {"font-size: var(--text-title); line-height: var(--tw-leading, var(--text-title--line-height)); letter-spacing: var(--tw-tracking, var(--text-title--letter-spacing)); font-weight: var(--tw-font-weight, var(--text-title--font-weight));",
			"font-size: 1.25rem; line-height: 1.2; letter-spacing: 1px; font-weight: 700"},
		"text-heading-h1": {"font-size: var(--text-heading-h1); line-height: var(--tw-leading, var(--text-heading-h1--line-height)); font-weight: var(--tw-font-weight, var(--text-heading-h1--font-weight));", "font-size: 0.75rem; line-height: 2; font-weight: 700"},
		"text-base":       {"font-size: var(--text-base); line-height: var(--tw-leading, var(--text-base--line-height));", "font-size: 0.75rem"},
		"text-center":     {"text-align: center;", "text-align: center"},
		"font-code":       {"font-family: var(--font-code);", "font-family: Fira Code, monospace"},
	} {
		if got := textOfCSS(editor.CSS(class)); got != want[0] {
			t.Errorf("%s is %s with Tailwind 4, want %s", class, got, want[0])
		}
		_, got, _ := strings.Cut(three(class), "{")
		if got = strings.Join(strings.Fields(strings.TrimSuffix(strings.TrimSpace(got), "}")), " "); got != want[1] {
			t.Errorf("%s is %s with Tailwind 3, want %s", class, got, want[1])
		}
	}
}

func textOfCSS(nodes []*tailwind4.TreeNode) string {
	var all []string
	for _, n := range nodes {
		switch {
		case n.Name != "" && n.Name != "property":
			all = append(all, "@"+n.Name+" "+n.Params+" { "+textOfCSS(n.Nodes)+" }")
		case n.Prop != "":
			all = append(all, n.Prop+": "+n.Value+";")
		default:
			all = append(all, textOfCSS(n.Nodes))
		}
	}
	return strings.TrimSpace(strings.Join(all, " "))
}
