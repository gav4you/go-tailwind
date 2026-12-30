package designtokens

import (
	"strings"
	"testing"
)

// The values of tokens as CSS. "" stands for what is no value for that.
func TestValues(t *testing.T) {
	for k, all := range map[kind][][2]string{
		color: {
			{`"#3F3CBB"`, "#3f3cbb"}, {`" #abc "`, "#abc"}, {`"#ABCD"`, "#abcd"}, {`"#3f3cbb80"`, "#3f3cbb80"}, {`"#12"`, ""}, {`"#12345"`, ""}, {`"#1234567"`, ""}, {`"#ggg"`, ""},
			{`"red"`, "red"}, {`"transparent"`, "transparent"}, {`"currentColor"`, "currentColor"}, {`"inherit"`, ""}, {`"reddish"`, ""}, {`""`, ""}, {`7`, ""}, {`null`, ""}, {`true`, ""}, {`["#fff"]`, ""},
			{`"rgb(0 0 0 / 0.5)"`, "rgb(0 0 0 / 0.5)"}, {`"rgba(0, 0, 0, 0.5)"`, "rgba(0, 0, 0, 0.5)"}, {`"hsl(210 40% 96%)"`, "hsl(210 40% 96%)"}, {`"oklch(62.3% 0.214 259.815)"`, "oklch(62.3% 0.214 259.815)"},
			{`"rgba(#3F3CBB, 0.5)"`, "rgb(63 60 187 / 0.5)"}, {`"rgba( #00a / 50% )"`, "rgb(0 0 170 / 50%)"}, {`"rgba(#3f3cbb80, 0.5)"`, ""},
			{`"color-mix(in srgb, #fff 10%, #000)"`, "color-mix(in srgb, #fff 10%, #000)"}, {`"light-dark(#fff, #000)"`, "light-dark(#fff, #000)"}, {`"oklch(from #00a l c h / 0.5)"`, "oklch(from #00a l c h / 0.5)"},
			{`"color-mix(in srgb, var(--a) 10%, #000)"`, ""}, {`"linear-gradient(red, blue)"`, ""}, {`"red; } body { color: red"`, ""}, {`"light-dark(#fff, #000) /* a */"`, ""}, {`"light-dark(#fff, #000); b: c(d)"`, ""},

			// The standard's form: https://www.designtokens.org/tr/2025.10/color/
			{`{"colorSpace": "srgb", "components": [0.2470588, 0.2352941, 0.7333333]}`, "#3f3cbb"}, {`{"colorSpace": "srgb", "components": [1, 0, 0], "alpha": 1, "hex": "#FF0000"}`, "#ff0000"},
			{`{"colorSpace": "srgb", "components": [1, 0.5, 0], "alpha": 0.47999998927116394}`, "rgb(255 128 0 / 0.48)"}, {`{"colorSpace": "srgb", "components": [1, 0.5, 0], "alpha": 0}`, "rgb(255 128 0 / 0)"},
			{`{"colorSpace": "srgb", "components": [1.2, 0.5, -0.1], "alpha": 0.5}`, "color(srgb 1.2 0.5 -0.1 / 0.5)"}, {`{"colorSpace": "srgb", "components": [1.0004, 0, "none"]}`, "#ff0000"}, {`{"colorSpace": "srgb", "components": [-0.001, 0, 1.001]}`, "#0000ff"},
			{`{"colorSpace": "srgb", "components": [1.2, 0, 0]}`, "color(srgb 1.2 0 0)"}, {`{"colorSpace": "srgb", "components": [0, 0, -0.1]}`, "color(srgb 0 0 -0.1)"},
			{`{"colorSpace": "srgb-linear", "components": [1, 0, 0]}`, "color(srgb-linear 1 0 0)"}, {`{"colorSpace": "a98-rgb", "components": [1, 0, 0]}`, "color(a98-rgb 1 0 0)"}, {`{"colorSpace": "prophoto-rgb", "components": [1, 0, 0]}`, "color(prophoto-rgb 1 0 0)"},
			{`{"colorSpace": "xyz-d65", "components": [1, 0, 0]}`, "color(xyz-d65 1 0 0)"}, {`{"colorSpace": "xyz", "components": [1, 0, 0]}`, "color(xyz 1 0 0)"},
			{`{"colorSpace": "hsl", "components": [210, 40, 96]}`, "hsl(210 40% 96%)"}, {`{"colorSpace": "hsl", "components": ["none", 0, "none"], "alpha": 0.5}`, "hsl(none 0% none / 0.5)"}, {`{"colorSpace": "hwb", "components": [210, 10, 20]}`, "hwb(210 10% 20%)"},
			{`{"colorSpace": "oklch", "components": [0.6231, 0.188, 259.81]}`, "oklch(0.6231 0.188 259.81)"}, {`{"colorSpace": "oklab", "components": [0.5, -0.1, 0.1]}`, "oklab(0.5 -0.1 0.1)"}, {`{"colorSpace": "lab", "components": [50, 20, -30]}`, "lab(50 20 -30)"}, {`{"colorSpace": "lch", "components": [50, 20, 30]}`, "lch(50 20 30)"},
			{`{"colorSpace": "display-p3", "components": [0.2, 0.4, 0.6], "alpha": 0.5}`, "color(display-p3 0.2 0.4 0.6 / 0.5)"}, {`{"colorSpace": "xyz-d50", "components": [0.2, 0.4, 0.6]}`, "color(xyz-d50 0.2 0.4 0.6)"}, {`{"colorSpace": "rec2020", "components": [0.2, 0.4, 0.6]}`, "color(rec2020 0.2 0.4 0.6)"},
			{`{"colorSpace": "srgb", "channels": [1, 0, 0]}`, "#ff0000"}, {`{"hex": "#FF0000"}`, "#ff0000"}, {`{"hex": "#FF0000", "alpha": 0.5}`, ""}, {`{"hex": "red"}`, ""},
			{`{"colorSpace": "cmyk", "components": [0.2, 0.4, 0.6]}`, ""}, {`{"colorSpace": "srgb", "components": [1, "a", 0]}`, ""}, {`{"colorSpace": "srgb", "components": [1, true, 0]}`, ""}, {`{"colorSpace": "srgb", "components": [1, 0]}`, ""},
		},
		font: {
			{`"Inter"`, "Inter, sans-serif"}, {`"Source Sans 3"`, `"Source Sans 3", sans-serif`}, {`"Open Sans"`, "Open Sans, sans-serif"}, {`["Inter", "Helvetica Neue", "sans-serif"]`, "Inter, Helvetica Neue, sans-serif"},
			{`"'Fira Code', monospace"`, "Fira Code, monospace"}, {`"Fira Code"`, "Fira Code, monospace"}, {`"JetBrains Mono"`, "JetBrains Mono, monospace"}, {`"Playfair Display"`, "Playfair Display, serif"}, {`"Source Serif 4"`, `"Source Serif 4", serif`},
			{`"PT Sans Serif"`, "PT Sans Serif, sans-serif"}, {`"system-ui, Arial"`, "system-ui, Arial"}, {`"ui-monospace, Menlo"`, "ui-monospace, Menlo"}, {`"Inter, Georgia"`, "Inter, Georgia, sans-serif"},
			{`["Inter, Arial"]`, "Inter, Arial, sans-serif"}, {`"Inter,"`, ""}, {`""`, ""}, {`[]`, ""}, {`["Inter", 7]`, ""}, {`7`, ""}, {`"a\"b"`, ""}, {`"var(--font)"`, ""}, {`"a; b"`, ""}, {`"Inherit"`, ""}, {`"italic"`, ""}, {`"auto"`, ""},
		},
		weight: {
			{`700`, "700"}, {`"650"`, "650"}, {`"Bold"`, "700"}, {`"SemiBold"`, "600"}, {`"semi-bold"`, "600"}, {`"Semi Bold"`, "600"}, {`"extra-light"`, "200"}, {`"Regular"`, "400"}, {`"Hairline"`, "100"}, {`"heavy"`, "900"}, {`"ultra-black"`, "950"},
			{`1`, "1"}, {`1000`, "1000"}, {`0`, ""}, {`1001`, ""}, {`"700px"`, ""}, {`"Bold Italic"`, ""}, {`{}`, ""},
		},
		leading: {
			{`1.5`, "1.5"}, {`"1.5"`, "1.5"}, {`"150%"`, "1.5"}, {`4`, "4"}, {`5`, "0.3125rem /* 5px */"}, {`24`, "1.5rem /* 24px */"}, {`"24px"`, "1.5rem /* 24px */"}, {`"1.5rem"`, "1.5rem"}, {`{"value": 24, "unit": "px"}`, "1.5rem /* 24px */"}, {`"1.5em"`, "1.5em"},
			{`"AUTO"`, "normal"}, {`"normal"`, "normal"}, {`"calc(1em + 4px)"`, "calc(1em + 4px)"}, {`"tight"`, ""}, {`-1`, ""},
		},
		tracking: {
			{`"-0.02em"`, "-0.02em"}, {`"-2%"`, "-0.02em"}, {`0`, "0px"}, {`"0.5px"`, "0.5px"}, {`{"value": -0.4, "unit": "px"}`, "-0.4px"}, {`{"value": "1", "unit": "PX"}`, "1px"}, {`"wide"`, ""},
		},
		spacing: {
			{`16`, "1rem /* 16px */"}, {`"16"`, "1rem /* 16px */"}, {`"16px"`, "1rem /* 16px */"}, {`{"value": 16, "unit": "px"}`, "1rem /* 16px */"}, {`{"value": 1, "unit": "rem"}`, "1rem"}, {`{"value": "1rem"}`, "1rem"}, {`1`, "0.0625rem /* 1px */"}, {`"-.5px"`, "-0.03125rem /* -0.5px */"}, {`"1e2px"`, "6.25rem /* 100px */"},
			{`0`, "0px"}, {`"0px"`, "0px"}, {`"-0"`, "0px"}, {`"50%"`, "50%"}, {`"2 REM"`, "2rem"}, {`"100dvh"`, "100dvh"}, {`5.333333333`, "0.33333rem /* 5.33333px */"},
			{`"clamp(1rem, 2vw + 1rem, 3rem)"`, "clamp(1rem, 2vw + 1rem, 3rem)"}, {`"min(100%, 40rem)"`, "min(100%, 40rem)"}, {`"calc((1px + 2px) * 2)"`, "calc((1px + 2px) * 2)"}, {`"calc(1px)2"`, ""}, {`"calc(1px) minmax(0, 1fr)"`, ""}, {`"calc(1px"`, ""}, {`"min(1px; 2px)"`, ""},
			{`"2dp"`, ""}, {`"1fr"`, ""}, {`"auto"`, ""}, {`"4px 8px"`, ""}, {`{"unit": "px"}`, ""}, {`{"value": "a", "unit": "px"}`, ""}, {`[4, 8]`, ""}, {`true`, ""},
		},
		text:        {{`16`, "1rem /* 16px */"}, {`"0.875rem"`, "0.875rem"}, {`-1`, ""}},
		radius:      {{`4`, "0.25rem /* 4px */"}, {`9999`, "9999px"}, {`"100px"`, "100px"}, {`99`, "6.1875rem /* 99px */"}, {`"50%"`, "50%"}, {`0`, "0px"}, {`-4`, ""}},
		borderWidth: {{`1`, "1px"}, {`"1.5px"`, "1.5px"}, {`{"value": 0.0625, "unit": "rem"}`, "0.0625rem"}, {`-1`, ""}, {`"thin"`, ""}},
		offset:      {{`-1`, "-1px"}},
		blur:        {{`8`, "8px"}, {`-8`, ""}},
		opacity:     {{`0.5`, "0.5"}, {`50`, "50%"}, {`"50px"`, ""}, {`"50%"`, "50%"}, {`1`, "1"}, {`0`, "0"}, {`"0.5px"`, ""}, {`-1`, ""}, {`"red"`, ""}},
		breakpoint:  {{`768`, "48rem /* 768px */"}, {`"40em"`, "40em"}, {`"(min-width: 40em)"`, ""}},
		container:   {{`768`, "48rem /* 768px */"}, {`"65ch"`, "65ch"}},
		aspect:      {{`"16 / 9"`, "16 / 9"}, {`"16:9"`, "16 / 9"}, {`"4/3"`, "4 / 3"}, {`1.5`, "1.5"}, {`0.5`, "0.5"}, {`0`, ""}, {`"auto"`, ""}, {`"2px"`, ""}},
		zIndex:      {{`10`, "10"}, {`-1`, "-1"}, {`"100"`, "100"}, {`1.5`, ""}, {`"1px"`, ""}, {`"auto"`, ""}},
		duration:    {{`200`, "200ms"}, {`"200ms"`, "200ms"}, {`"0.2s"`, "0.2s"}, {`{"value": 200, "unit": "ms"}`, "200ms"}, {`-1`, ""}, {`"fast"`, ""}, {`"2px"`, ""}},
		delay:       {{`200`, "200ms"}, {`"-0.2s"`, "-0.2s"}},
		ease: {{`[0.4, 0, 0.2, 1]`, "cubic-bezier(0.4, 0, 0.2, 1)"}, {`"cubic-bezier(0.4, 0, 0.2, 1)"`, "cubic-bezier(0.4, 0, 0.2, 1)"}, {`"ease-in"`, "ease-in"}, {`"linear"`, "linear"}, {`"linear(0, 1)"`, "linear(0, 1)"}, {`"steps(4, end)"`, "steps(4, end)"},
			{`[0.4, 0, 0.2]`, ""}, {`[0.4, 0, "a", 1]`, ""}, {`"spring"`, ""}, {`"cubic-bezier(0; 1)"`, ""}, {`7`, ""}},
		shadow: {{`"0 1px 2px #000"`, "0 1px 2px #000"}, {`"0 1px #000"`, "0 1px #000"}, {`"none"`, "none"}, {`"0 1px"`, ""}, {`"0 1px 2px red;"`, ""}, {`7`, ""}},
	} {
		for _, c := range all {
			value, err := parse("a.json", []byte(c[0]))
			if err != nil {
				t.Errorf("%s: %v", c[0], err)
				continue
			}
			got, note, ok := css(value, k)
			if note != "" {
				got += " /* " + note + " */"
			}
			if !ok {
				got = ""
			}
			if got != c[1] {
				t.Errorf("%s %s is %q, want %q", k, c[0], got, c[1])
			}
		}
	}
}

// What is in a value must not end the variable that it is for.
func TestIsSafe(t *testing.T) {
	for text, want := range map[string]bool{
		"a b": true, "f(a, (b))": true, `"a;b"`: true, "'a}'": true, `"a'"`: true, "'(' a": true, "a / b": true,
		"": false, " ": false, "a;": false, "a{b": false, "a}": false, "a<b": false, `a\b`: false, "a\nb": false, "a\rb": false, `"a`: false, "a'": false, "f(a": false, "a)": false, "a)(": false, "a /* b": false,
	} {
		if got := isSafe(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		`{"a": 1} // a comment`:              "",
		"\ufeff{a: 'x', /* b */ b: [-1,],}":  "",
		`{"a": 1`:                            "a.json ends too early",
		`{"a": f()}`:                         "a.json:1:7: this is not JSON",
		`{"a": 1 2}`:                         `a.json:1:9: expected ",", found a number`,
		`{"a": [1, ...b]}`:                   "a.json:1:11: this is not JSON",
		`{"a": [1, , 2]}`:                    "a.json:1:7: this is not JSON",
		`{"a": +5}`:                          "a.json:1:7: this is not JSON",
		`{"a": -"5"}`:                        "a.json:1:7: this is not JSON",
		`{...{"a": 5}}`:                      "a.json:1:1: this is not JSON",
		`{a}`:                                "a.json:1:2: this is not JSON",
		`{"a": 1}); ({"b": 2}`:               "a.json:1:12: this is not JSON",
		`{"a": "b}`:                          "a.json:1:",
		"{\"a\": 1,\n \"b\": undefined}":     "a.json:2:7: this is not JSON",
		`{["a"]: 1}`:                         "a.json:1:1: this is not JSON",
		`{get a() { return 1 }}`:             "a.json:1:",
		" \n":                                "a.json is empty",
		`module.exports = {"$value": "red"}`: "a.json:1:1: this is not JSON",
		`{"a": 1}, {"b": 2}`:                 "a.json:1:9: this is not JSON",
		"{\"a\": 1}\n{\"b\": 2}":             "a.json:2:1: this is not JSON",
		`body { color: red }`:                "a.json:1:6: this is not JSON",
	} {
		_, err := parse("a.json", []byte(text))
		if err == nil && want != "" || err != nil && (want == "" || !strings.HasPrefix(err.Error(), want)) {
			t.Errorf("%s: %v, want %s", text, err, want)
		}
	}
}
