package go4windcolor_test

import (
	"html/template"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4windcolor"
)

// Each customer of this app has a color, which came from a field in a form.
func ExampleShades() {
	page := template.Must(template.New("page").Parse(
		`<html style="{{.}}"><body class="bg-shop-50 text-shop-700">Hello</body></html>`))

	shades, err := go4windcolor.Shades("shop", "#1db954")
	if err != nil {
		panic(err) // the color was not like #1db954
	}
	page.Execute(os.Stdout, shades)
	// Output:
	// <html style="--color-shop:#1db954;--color-shop-50:#f0fdf4;--color-shop-100:#d6fae1;--color-shop-200:#a6f3bf;--color-shop-300:#5fe28b;--color-shop-400:#16aa4b;--color-shop-500:#14873e;--color-shop-600:#167739;--color-shop-700:#186533;--color-shop-800:#16502b;--color-shop-900:#083219;--color-shop-950:#001f0b"><body class="bg-shop-50 text-shop-700">Hello</body></html>
}

// TestShades: nothing that a customer sends gets into the page but a color.
func TestShades(t *testing.T) {
	safe := regexp.MustCompile(`^--color-[\w-]+:#[0-9a-f]{3,6}(;--color-[\w-]+-\d+:#[0-9a-f]{6}){11}$`)
	for _, name := range []string{"brand", "brand-dark", "Brand_2", "2nd"} {
		for _, color := range []string{"#0a7", "#1DB954", "#000000"} {
			if got, err := go4windcolor.Shades(name, color); err != nil || !safe.MatchString(string(got)) || !strings.Contains(string(got), "--color-"+name+"-50:#") {
				t.Errorf("%s=%s: %s, %v", name, color, got, err)
			}
		}
	}
	for _, c := range []struct{ name, color, want string }{
		{"", "#0a7", `go4windcolor: "" can't be the name of a color`},
		{"a b", "#0a7", `go4windcolor: "a b" can't be the name of a color`},
		{"a:red;--b", "#0a7", `go4windcolor: "a:red;--b" can't be the name of a color`},
		{"-a", "#0a7", `go4windcolor: "-a" can't be the name of a color`},
		{"a\n", "#0a7", `go4windcolor: "a\n" can't be the name of a color`},
		{"brand", "", `go4windcolor: a color has to be like #3f3cbb, not ""`},
		{"brand", "red", `go4windcolor: a color has to be like #3f3cbb, not "red"`},
		{"brand", "#0a7;x:y", `go4windcolor: a color has to be like #3f3cbb, not "#0a7;x:y"`},
		{"brand", "#0a7\n", `go4windcolor: a color has to be like #3f3cbb, not "#0a7\n"`},
	} {
		if got, err := go4windcolor.Shades(c.name, c.color); got != "" || err == nil || err.Error() != c.want {
			t.Errorf("%q=%q: %q, %v", c.name, c.color, got, err)
		}
	}
}
