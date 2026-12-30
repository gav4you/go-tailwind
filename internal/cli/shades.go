package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/outfile"
	"github.com/gav4you/go4wind/internal/shades"
)

// This file makes the shades of a color: "go4wind theme -shades brand=#3f3cbb".

// shaded is a color with its shades.
type shaded struct {
	name   string // such as brand
	word   string // that asked for it: brand, or brand=#3f3cbb
	color  string // as #3f3cbb, or "" until the theme is read
	place  int    // among the shades, from 0 for white to 1000 for black
	shades [11]string
}

var colorName = regexp.MustCompile(shades.Name)

// shadesOf reads what comes after -shades. The color of a name alone is in the theme.
func shadesOf(words []string) (all []*shaded, err error) {
	if len(words) == 0 {
		return nil, errors.New("-shades needs a name and a color, such as brand=#3f3cbb, or the name of a color in the theme")
	}
	for _, word := range words {
		name, color, isGiven := strings.Cut(word, "=")
		s := &shaded{name: name, word: name}
		switch {
		case !isGiven && intellisense.PlainColor(name) != "" && !colorName.MatchString(name):
			return nil, fmt.Errorf("%s needs a name, as in brand=%[1]s", name)
		case !colorName.MatchString(name):
			return nil, fmt.Errorf("%q can't be the name of a color. It has to be like brand or brand-dark", name)
		case slices.ContainsFunc(all, func(other *shaded) bool { return other.name == name }):
			return nil, fmt.Errorf("%s is there twice", name)
		case isGiven:
			if err := s.set(color); err != nil {
				return nil, err
			}
			s.word += "=" + s.color
		}
		all = append(all, s)
	}
	return all, nil
}

func (s *shaded) set(color string) (err error) {
	switch plain := intellisense.PlainColor(color); len(plain) {
	case len("#3f3cbb"):
		s.color = plain
	case len("#3f3cbb80"):
		return fmt.Errorf("one can see through %s, which is for %s. Take a color without that", color, s.name)
	default:
		return fmt.Errorf("%q, which is for %s, is no color", color, s.name)
	}
	if s.shades, err = shades.Of(s.color); err != nil {
		return err
	}
	s.place, err = shades.Place(s.color)
	return err
}

// writeShades writes the shades of colors into a file, whose name says for what they are, or prints
// them if it has no name.
func writeShades(o go4wind.Options, all []*shaded, file string, asJSON bool, stdout, stderr io.Writer) error {
	var theme []go4wind.ThemeValue
	for _, s := range all {
		if s.color != "" {
			continue
		}
		if theme == nil {
			res, err := go4wind.Theme(o)
			if err != nil {
				return err
			}
			theme = res.Values
		}
		i := slices.IndexFunc(theme, func(v go4wind.ThemeValue) bool { return v.Theme == "" && v.Group == "color" && v.Name == s.name })
		if i < 0 {
			return fmt.Errorf("the theme has no color %s. Write which one it is, as in %[1]s=#3f3cbb", s.name)
		}
		if err := s.set(theme[i].Value); err != nil {
			return err
		}
	}
	text := shadesCSS(all)
	if asJSON || filepath.Ext(file) == ".json" {
		text = shadesJSON(all)
	}
	if file == "" {
		_, err := io.WriteString(stdout, text)
		return err
	}
	wrote, err := writeOwn(file, text)
	switch {
	case err != nil:
		return err
	case wrote:
		fmt.Fprintf(stderr, "%s: wrote %s. For how to use it, see %[1]s docs themes#shades-of-a-color\n", command, file)
	default:
		fmt.Fprintf(stderr, "%s: %s is up to date\n", command, file)
	}
	return nil
}

// writeOwn writes a file, but not in place of a stylesheet that somebody wrote. The one that a project has
// is easily named behind -o.
func writeOwn(file, text string) (wrote bool, err error) {
	if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() && filepath.Ext(file) == ".css" {
		old, err := os.ReadFile(file)
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(string(old)) != "" && !strings.Contains(string(old), `Made by "`+command+` theme -`) {
			return false, fmt.Errorf("%s isn't from this command, so it stays as it is. Write into a file of its own, and import that one in %[1]s", file)
		}
	}
	return outfile.Write(file, text)
}

// shadesCSS writes the colors for the stylesheet of a project with Tailwind 4.
func shadesCSS(all []*shaded) string {
	var b strings.Builder
	how := command + " theme -shades"
	for _, s := range all {
		how += " " + s.word
	}
	fmt.Fprintf(&b, `/* Text can be read on a shade that is 500 away, such as %[1]s-600 on %[1]s-100. For large text and
   icons 400 are enough. White counts as 0, and black as 1000.
   Made by %[2]q */
@theme {
`, all[0].name, how)
	for i, s := range all {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "  --color-%s: %s; /* counts as %d */\n", s.name, s.color, s.place)
		for i, shade := range s.shades {
			fmt.Fprintf(&b, "  --color-%s-%d: %s;\n", s.name, shades.Steps[i], shade)
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// shadesJSON writes them for the config of a project with Tailwind 3.
func shadesJSON(all []*shaded) string {
	var b strings.Builder
	b.WriteString("{\n")
	for i, s := range all {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "  %q: {\n    \"DEFAULT\": %q", s.name, s.color)
		for i, shade := range s.shades {
			fmt.Fprintf(&b, ",\n    \"%d\": %q", shades.Steps[i], shade)
		}
		b.WriteString("\n  }")
	}
	b.WriteString("\n}\n")
	return b.String()
}
