package designtokens

import (
	"strconv"
	"strings"
	"testing"
)

// tokensOf writes a file with tokens: their places, each with its type, and its value or "" for any one.
func tokensOf(t *testing.T, all ...string) string {
	usual := map[string]string{"color": `"#111"`, "number": "2", "fontFamily": `"Inter"`, "string": `"Inter"`, "fontWeight": "600", "duration": `"200ms"`, "cubicBezier": "[0.4, 0, 1, 1]", "shadow": `"0 1px 2px #000"`, "typography": `{"fontSize": "16px"}`}
	root := newObject()
	for i := 0; i < len(all); i += 3 {
		in := root
		for _, name := range strings.Split(all[i], "/") {
			if in.object(name) == nil {
				in.set(name, newObject())
			}
			in = in.object(name)
		}
		in.set("$type", all[i+1])
		text := all[i+2]
		if text == "" {
			text = usual[all[i+1]]
		}
		if text == "" {
			text = `"12px"`
		}
		value, err := parse("", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		in.set("$value", value)
	}
	var b strings.Builder
	write(&b, root)
	return b.String()
}

func write(b *strings.Builder, value any) {
	switch x := value.(type) {
	case *object:
		b.WriteByte('{')
		for i, name := range x.names {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(quoted(name) + ":")
			write(b, x.values[name])
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			write(b, e)
		}
		b.WriteByte(']')
	case string:
		b.WriteString(quoted(x))
	case float64:
		b.WriteString(number(x))
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case nil:
		b.WriteString("null")
	}
}

// What tokens are for, and their names. Behind each token is its variable, or what is said about it.
func TestNames(t *testing.T) {
	for _, group := range [][][4]string{
		{ // letters
			{"Brand Color/Primary", "color", "", "--color-primary"}, {"brandColor/secondary", "color", "", "--color-secondary"}, {"Blue/500", "color", "", "--color-blue-500"}, {"HTMLColor", "color", "", "--color-html-color"},
			{"a_u", "color", "", "--color-a-u"}, {"x.y", "color", "", "--color-x-y"}, {"🎨 Colors/Brand!", "color", "", "--color-brand"}, {"Red2XL", "color", "", "--color-red2-xl"}, {"Gray-0,5", "color", "", "--color-gray-0_5"}, {"Gray-_4", "color", "", "--color-gray-4"}, {"Gray-4_", "color", `"#444"`, "--color-color-gray-4"}, {"Gray-4-5", "color", "", "--color-gray-4-5"}, {"Gray 4 6", "color", "", "--color-gray-4-6"}, {"Größe", "color", "", "the name has letters that no class can have"},
			{"tint/2XL", "color", "", "--color-tint-2xl"}, {"tint/3Xl", "color", "", "--color-tint-3xl"}, {"1_2", "color", "", "--color-1_2"}, {"tint_1", "color", "", "--color-tint-1"}, {"1_x", "color", "", "--color-1-x"}, {"x1_5", "color", "", "--color-x1-5"}, {"🎨/Sky", "color", "", "--color-sky"}, {"🎨", "color", "", "left out 1 color"},
		},
		{ // of texts
			{"font size/lg", "dimension", "", "--text-lg"}, {"typography/size/xl", "dimension", "", "--text-xl"}, {"fontSize/2xl", "dimension", "", "--text-2xl"}, {"text/small", "dimension", "", "--text-small"}, {"font/3xl", "dimension", "", "--text-3xl"},
			{"text/heading/large", "dimension", "", "--text-heading-large"}, {"text/underline/offset", "dimension", "", "--spacing-text-underline-offset"}, {"text/heading/line", "dimension", "", "--spacing-text-heading-line"}, {"text/title", "typography", "", "--text-title"},
			{"text/padding", "dimension", "", "--spacing-text-padding"}, {"text/width", "dimension", "", "--spacing-text-width"}, {"text/body/x/md", "dimension", "", "--spacing-text-body-x-md"}, {"text/tiny", "number", "", "left out 1 number that doesn't say what it is for"}, {"text/fast", "duration", "", "--transition-duration-text-fast"}, {"icon/small", "dimension", "", "--spacing-icon-small"},
			{"font/weight/bold", "fontWeight", "", "--font-weight-bold"}, {"font-weight/strong", "number", "700", "--font-weight-strong"}, {"typography/weight/light", "string", `"Light"`, "--font-weight-light"},
			{"line height/tight", "number", "", "--leading-tight"}, {"lineHeight/snug", "dimension", "", "--leading-snug"}, {"letter-spacing/wide", "dimension", "", "--tracking-wide"},
			{"font/family/sans", "fontFamily", "", "--font-sans"}, {"Heading font", "string", "", "--font-heading"}, {"typeface/code", "string", `"Fira Code"`, "--font-code"}, {"font/ui", "string", "", "--font-ui"}, {"font/cut", "fontFamily", `"Inset"`, "--font-cut"},
			// One group is one class
			{"heading/h1/size", "dimension", "", "--text-heading-h1"}, {"heading/h1/height", "number", "", "--text-heading-h1--line-height"}, {"heading/h1/weight", "number", "700", "--text-heading-h1--font-weight"}, {"heading/h1/letter spacing", "dimension", "", "--text-heading-h1--letter-spacing"},
			{"headline/size", "dimension", "", "--text-headline"}, {"body/spacing", "dimension", "", "--spacing-body-spacing"},
		},
		{ // sizes
			{"border radius/md", "dimension", "", "--radius-md"}, {"radii/lg", "dimension", "", "--radius-lg"}, {"Corner/xl", "dimension", "", "--radius-xl"}, {"size/radius/small", "dimension", "", "--radius-small"}, {"round", "borderRadius", "", "--radius-round"},
			{"border width/thin", "dimension", "", "--border-width-thin"}, {"stroke/2", "dimension", "", "--border-width-2"}, {"border/thick", "dimension", "", "--border-width-thick"},
			{"space/4", "dimension", "", "--spacing-4"}, {"space/1.5", "dimension", "", "--spacing-1_5"}, {"spacing/gutter", "dimension", "", "--spacing-gutter"}, {"gap/md", "number", "", "--spacing-md"}, {"sizing/icon", "dimension", "", "--spacing-icon"}, {"base/size/logo", "dimension", "", "--spacing-logo"}, {"text", "dimension", "", "--spacing-text"}, {"text/heading/large/wide", "dimension", "", "--spacing-text-heading-large-wide"},
			{"button/height", "dimension", "", "--spacing-button-height"}, {"button/leading/icon", "dimension", "", "--spacing-button-leading-icon"}, {"widths", "dimension", "", "--spacing-widths"},
			{"container/lg", "dimension", "", "--container-lg"}, {"container/padding", "dimension", "", "--spacing-container-padding"}, {"max width/page", "dimension", "", "--container-page"},
			{"breakpoint/md", "dimension", "", "--breakpoint-md"}, {"screen/wide", "dimension", "", "--breakpoint-wide"}, {"screen/gutter", "dimension", "", "--spacing-screen-gutter"}, {"breakpoint/print", "dimension", "", "--breakpoint-breakpoint-print"}, {"blur/sm", "dimension", "", "--blur-sm"},
			{"columns", "number", "", "left out 1 number that doesn't say what it is for"},
		},
		{ // others
			{"shadow/sm", "shadow", "", "--shadow-sm"}, {"elevation/1", "shadow", "", "--shadow-1"}, {"Drop Shadow/lg", "shadow", "", "--shadow-lg"}, {"shadow/pressed", "shadow", `"inset 0 1px 2px #000"`, "--inset-shadow-pressed"}, {"shadow/both", "shadow", `"inset 0 1px 2px rgb(0, 0, 0), 0 1px 2px #000"`, "--shadow-both"},
			{"opacity/50", "number", "0.5", "--opacity-50"}, {"opacity/off", "opacity", "0.5", "--opacity-off"}, {"z-index/modal", "number", "", "--z-index-modal"}, {"z/toast", "number", "", "--z-index-toast"}, {"layer/menu", "number", "", "--z-index-menu"}, {"aspect ratio/video", "string", `"16 / 9"`, "--aspect-video"},
			{"duration/fast", "duration", "", "--transition-duration-fast"}, {"motion/duration/slow", "duration", "", "--transition-duration-slow"}, {"motion/delay/long", "duration", "", "--transition-delay-long"}, {"time/short", "duration", "", "--transition-duration-short"},
			{"easing/out", "cubicBezier", "", "--ease-out"}, {"motion/ease/in", "string", `"ease-in"`, "--ease-in"}, {"curve/soft", "cubicBezier", "", "--ease-soft"},
		},
		{ // the same word again
			{"spacing/space-4", "dimension", "", "--spacing-4"}, {"space/section spacing", "dimension", "", "--spacing-section"}, {"spacing/gap-md", "dimension", "", "--spacing-gap-md"}, {"spacing/space", "dimension", "", "--spacing-space"},
			{"radius/radius-sm", "dimension", "", "--radius-sm"}, {"radius/radius", "dimension", "", "--radius"}, {"radius/card border radius", "dimension", "", "--radius-card"}, {"border radius/corner radius 2", "dimension", "", "--radius-2"}, {"border/border-thick", "borderWidth", "", "--border-width-thick"},
			{"shadow/shadow-card", "shadow", "", "--shadow-card"}, {"shadow/elevation-1", "shadow", "", "--shadow-elevation-1"}, {"opacity/grain-opacity", "number", "0.5", "--opacity-grain"}, {"easing/ease-in", "cubicBezier", "", "--ease-in"}, {"motion/duration/duration-fast", "duration", "", "--transition-duration-fast"},
			{"font size/size-200", "dimension", "", "--text-200"}, {"font weight/weight-bold", "fontWeight", "", "--font-weight-bold"}, {"font family/body-font", "fontFamily", "", "--font-body"}, {"line height/leading-tight", "number", "", "--leading-tight"}, {"letter spacing/tracking-wide", "dimension", "", "--tracking-wide"},
			{"size/size-icon", "dimension", "", "--spacing-icon"}, {"spacing/size-logo", "dimension", "", "--spacing-size-logo"}, {"breakpoint/screen-md", "dimension", "", "--breakpoint-md"}, {"container/container-lg", "dimension", "", "--container-lg"}, {"z index/z-modal", "number", "", "--z-index-modal"},
			{"aspect ratio/ratio-wide", "string", `"16 / 9"`, "--aspect-wide"}, {"blur/blur-sm", "dimension", "", "--blur-sm"}, {"delay/delay-long", "duration", "", "--transition-delay-long"}, {"card/shadow/big shadow", "shadow", "", "--shadow-card-big-shadow"},
		},
		{ // groups around all of them
			{"primitive/color/red", "color", "", "--color-red"}, {"Semantic/Colors/link", "color", "", "--color-link"}, {"base/color/blue", "color", "", "--color-blue"}, {"core/green", "color", "", "--color-core-green"}, {"tokens/palette/pink", "color", "", "--color-pink"},
			{"colors", "color", "", "--color-colors"}, {"color/accent/DEFAULT", "color", "", "--color-accent"}, {"color/accent/hover", "color", "", "--color-accent-hover"},
			{"button/color/text", "color", "", "--color-button-color-text"}, {"brand/color", "color", "", "--color-brand-color"}, {"button/default/bg", "color", "", "--color-button-default-bg"}, {"Default", "color", "", "--color-default"}, {"tokens/global", "color", "", "--color-global"},
		},
		{{"acme/color/red", "color", "", "--color-red"}, {"acme/space/4", "dimension", "", "--spacing-4"}, {"acme/link", "color", "", "--color-link"}}, // which all of them have
		{{"acme/web/color/brand/red", "color", "", "--color-brand-red"}, {"acme/web/space/large/4", "dimension", "", "--spacing-large-4"}},
		{{"brand/light/red", "color", "", "--color-brand-light-red"}, {"brand/blue", "color", "", "--color-brand-blue"}},                                                                              // but only colors are no reason
		{{"typography/size/sm", "dimension", "", "--text-sm"}, {"typography/weight/bold", "fontWeight", "", "--font-weight-bold"}, {"typography/line-height/tight", "number", "", "--leading-tight"}}, // but not this one
		{{"acme/x/brand/a/red", "color", "", "--color-x-brand-a-red"}, {"acme/y/brand/b/gutter", "dimension", "", "--spacing-y-brand-b-gutter"}},
		{{"acme/size/sm", "dimension", "", "--spacing-sm"}, {"acme/size/bold", "fontWeight", "", "--font-weight-size-bold"}},
		// A line height is part of a style only if the style has none of its own
		{{"text/title", "typography", `{"fontSize": "20px", "lineHeight": 1.2}`, "--text-title"}, {"text/title line height", "number", "", "--leading-title"}, {"text/lead", "dimension", "", "--text-lead"}, {"text/lead line height", "number", "", "--text-lead--line-height"}},
		{{"shell/measure", "string", `"65ch"`, "--spacing-measure"}, {"shell/gap", "string", "", "left out 1 text"}},
		{ // no type, and a name that doesn't say it either
			{"fast", "", `"200ms"`, "--transition-duration-fast"}, {"slow", "", `"0.3s"`, "--transition-duration-slow"}, {"fluid", "", `"clamp(1rem, 2vw, 3rem)"`, "--spacing-fluid"}, {"swift", "", "[0, 0, 1, 1]", "--ease-swift"},
			{"soft", "", `{"offsetX": 1, "color": "#000"}`, "--shadow-soft"}, {"round", "", `{"blur": 1, "color": "#000"}`, "--shadow-round"}, {"layers", "", `[{"offsetX": 1, "color": "#000"}]`, "--shadow-layers"}, {"dim", "", `"rgb(0 0 0 / 0.1)"`, "--color-dim"},
			{"lead", "", `{"fontSize": "18px"}`, "--text-lead"}, {"large", "", `{"fontSizes": "18px"}`, "--text-large"}, {"font/own", "", `["Inter", "Arial"]`, "--font-own"},
			{"nothing", "", "[]", "left out 2 values without a type"}, {"three", "", "[0, 0, 1]", "left out 2 values without a type"},
		},
		{ // no name
			{"radius/DEFAULT", "dimension", "", "--radius"}, {"border/width/default", "dimension", "", "--default-border-width"}, {"shadow/default", "shadow", "", "--shadow"}, {"blur", "dimension", "", "--blur"}, {"opacity", "opacity", "0.5", "--opacity"}, {"ease", "cubicBezier", "", "--ease"},
			{"font/family/default", "fontFamily", "", "--font-default"}, {"font/weight/default", "fontWeight", "", "--font-weight-font-weight-default"}, {"font/size/default", "dimension", "", "--text-default"}, {"line height", "number", "", "--leading-default"}, {"letter spacing", "dimension", "", "--tracking"},
			{"space", "dimension", "", "--spacing-default"}, {"container", "dimension", "", "--container-container"}, {"duration", "duration", "", "--transition-duration-default"}, {"z-index", "number", "", "--z-index"},
		},
		{ // names of classes that do something else already, such as text-base and rounded-s
			{"color/base", "color", "", "--color-color-base"}, {"color/none", "color", "", "--color-color-none"}, {"color/2", "color", "", "--color-color-2"}, {"color/center", "color", "", "--color-color-center"}, {"color/black", "color", "", "--color-black"}, {"color/auto", "color", "", "--color-color-auto"},
			{"color/current", "color", "", "--color-color-current"}, {"color/transparent", "color", "", "--color-color-transparent"}, {"color/inherit", "color", "", "--color-color-inherit"}, {"b", "color", "", "--color-color-b"},
			{"font size/base", "dimension", "", "--text-base"}, {"font size/center", "dimension", "", "--text-font-size-center"}, {"text/shadow", "typography", "", "--text-text-shadow"}, {"text/shadows", "typography", "", "--text-shadows"}, {"type/indent/first", "typography", "", "--text-type-indent-first"}, {"font size/lead", "dimension", "", "--text-font-size-lead"}, {"color/lead", "color", "", "--color-lead"}, {"font size/black", "dimension", "", "--text-font-size-black"}, {"font size/white", "dimension", "", "--text-font-size-white"}, {"font size/auto", "dimension", "", "--text-auto"},
			{"font weight/code", "fontWeight", "", "--font-weight-font-weight-code"}, {"font/family/code", "fontFamily", "", "--font-code"}, {"font/family/size/ui", "fontFamily", "", "--font-font-family-size-ui"}, {"font weight/mono", "fontWeight", "", "--font-weight-font-weight-mono"}, {"font weight/bold", "fontWeight", "", "--font-weight-bold"},
			{"radius/s", "dimension", "", "--radius-radius-s"}, {"radius/full", "dimension", "", "--radius-full"}, {"border width/x", "dimension", "", "--border-width-border-width-x"}, {"border width/lead", "dimension", "", "--border-width-border-width-lead"}, {"radius/lead", "dimension", "", "--radius-lead"},
			{"space/full", "dimension", "", "--spacing-space-full"}, {"space/auto", "dimension", "", "--spacing-space-auto"}, {"space/wide", "dimension", "", "--spacing-wide"},
			{"container/max", "dimension", "", "--container-container-max"}, {"container/4", "dimension", "", "--container-container-4"}, {"container/wide", "dimension", "", "--container-container-wide"}, {"container/3xl", "dimension", "", "--container-3xl"},
		},
		{{"color/current", "color", `"currentColor"`, "--color-current"}, {"color/transparent", "color", `"rgb(0 0 0 / 0)"`, "--color-transparent"}},
		{{"color/transparent", "color", `"rgb(0 0 0 / 0.5)"`, "--color-color-transparent"}},
		{ // the same name for several
			{"red/500", "color", "", "--color-red-500"}, {"color/red/500", "color", "", "--color-red-500"}, {"Colors/Red/500", "color", `"#222"`, "--color-colors-red-500"}, {"palette/red/500", "color", `"#333"`, "--color-palette-red-500"},
			{"palette/Red-500", "color", `"#444"`, "--color-color-palette-red-500"}, {"Palette/Red/500", "color", `"#555"`, "another token has the same name for a class"},
		},
		{ // also for a text style, and for its line height
			{"type/h1/size", "dimension", "", "--text-h1"}, {"type/h1/line height", "number", "", "--text-h1--line-height"}, {"type/h1/line-height", "number", "3", "another token has the same name for a class"},
			{"Type/h1/size", "dimension", `"13px"`, "--text-text-type-h1-size"}, {"type/H1/size", "dimension", `"14px"`, "--text-type-h1-size"}, {"Type/H1/size", "dimension", `"15px"`, "another token has the same name for a class"}, {"Type/H1/line height", "number", "", "another token has the same name for a class"},
		},
	} {
		var all []string
		for _, c := range group {
			all = append(all, c[:3]...)
		}
		theme := read(t, folderOf(t, "a.json", tokensOf(t, all...)), "a.json")
		got := map[string]string{}
		for _, v := range theme.Values {
			got[v.Token] = v.Variable()
		}
		for _, p := range theme.Problems {
			place, text, _ := strings.Cut(p, ": ")
			got[place] = text
		}
		for _, c := range group {
			switch name := got[c[0]]; {
			case name == "" && theme.Left != nil:
				if left := "left out " + theme.Left[0].String(); left != c[3] {
					t.Errorf("%s: %s, want %s", c[0], left, c[3])
				}
			case name != c[3] && (name != "" || !strings.Contains(theme.CSS(""), c[3]+":")): // it is the same as another one
				t.Errorf("%s is %s, want %s", c[0], name, c[3])
			}
		}
	}
}

// What a token is for if its own name doesn't say it.
func TestHints(t *testing.T) {
	const (
		x     = `{"x": {"$type": "number", "$value": 2}}`
		figma = `{"x": {"$type": "number", "$value": 2, "$extensions": {"com.figma.scopes": ["OPACITY", "CORNER_RADIUS"]}}, "radius/s2": {"$type": "number", "$value": 2, "$extensions": {"com.figma.scopes": ["GAP"]}}}`
	)
	for _, c := range []struct {
		files []string
		words string
		want  string
	}{
		{[]string{"a.json", figma}, "a.json", "--radius-s2: 0.125rem; /* 2px */ --opacity-x: 2%;"}, // the name says more than Figma
		{[]string{"a.json", x, "a2.json", `{"u": {"$type": "color", "$value": "#111"}}`}, "a.json a2.json", "--color-u: #111;"},
		{[]string{"Spacing.tokens.json", x}, "Spacing.tokens.json", "--spacing-x: 0.125rem; /* 2px */"},
		{[]string{"corner-radius/Mode 1.json", x}, ".", "--radius-radius-x: 0.125rem; /* 2px */"},
		{[]string{"spacing/a/Mode 1.json", x, "y.json", `{"u": {"$type": "color", "$value": "#111"}}`}, ".", "--color-u: #111;"}, // too far away
		{[]string{"a.json", `{"x": {"$type": "number", "$value": "{y}"}, "y": {"$type": "number", "$value": "{line height.z}"}, "line height": {"z": {"$type": "number", "$value": 2}}}`}, "a.json",
			"--leading-x: var(--leading-y); --leading-y: var(--leading-z); --leading-z: 2;"},
		{[]string{"a.json", `{"x": {"$type": "dimension", "$value": "{radius.z}"}, "gap": {"q": {"$type": "dimension", "$value": "{radius.z}"}}, "radius": {"z": {"$type": "dimension", "$value": "2px"}}}`}, "a.json",
			"--spacing-q: var(--radius-z); --radius-radius-x: var(--radius-z); --radius-z: 0.125rem; /* 2px */"},
		{[]string{"a.json", `{"x": {"$type": "dimension", "$value": "{🎨}", "$extensions": {"com.figma.scopes": ["OPACITY"]}}, "🎨": {"$type": "dimension", "$value": "2px"}}`}, "a.json", "--spacing-x: 0.125rem; /* 2px */"},
	} {
		css := lines(read(t, folderOf(t, c.files...), strings.Fields(c.words)...))
		if got := strings.Join(strings.Fields(strings.NewReplacer("@theme {", "", "}", "").Replace(css)), " "); got != c.want {
			t.Errorf("%s: %s, want %s", c.files[0], got, c.want)
		}
	}
}
