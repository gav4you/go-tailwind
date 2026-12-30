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

	"github.com/gav4you/go4wind/internal/designtokens"
)

// This file makes a theme of what a design program saves: "go4wind theme -tokens Light.tokens.json".

// A theme can be a variant such as dark, ocean:dark or data-[theme=ocean].
var themeName = regexp.MustCompile(`^[a-z][\w\-:=\[\]]*$`)

// tokenFiles reads what comes after -tokens: files, folders and .zip files, each one also with a theme
// in front of it, as in dark=night.json.
func tokenFiles(words []string, cwd string) (files []designtokens.Source, err error) {
	if len(words) == 0 {
		return nil, errors.New("-tokens needs what your design program has saved, such as tokens.json. It can be a folder or a .zip file too")
	}
	for _, word := range words {
		file := designtokens.Source{Path: PathIn(cwd, word)}
		if i := strings.LastIndexByte(word, '='); i >= 0 && !isThere(file.Path) {
			switch file.Theme, file.Path = word[:i], PathIn(cwd, word[i+1:]); {
			case !themeName.MatchString(file.Theme):
				return nil, fmt.Errorf("%q can't be the name of a theme. It has to be like dark or ocean", file.Theme)
			case word[i+1:] == "":
				return nil, fmt.Errorf("there is no file behind %s. Write it as in %[1]s%s.json", word, file.Theme)
			}
		}
		files = append(files, file)
	}
	return files, nil
}

func isThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// writeTokens writes the theme into a file, whose name says which version of Tailwind it is for, or
// prints it if it has no name. words are the files as they are in the command.
func writeTokens(files []designtokens.Source, words []string, file string, asJSON bool, stdout, stderr io.Writer) error {
	for i, f := range files {
		switch in, err := filepath.Rel(f.Path, file); {
		case file == "" || err != nil || !filepath.IsLocal(in):
		case in == ".":
			return fmt.Errorf("%s has the design tokens. Write the theme into another file", file)
		case filepath.Ext(file) == ".json":
			return fmt.Errorf("%s would be read as design tokens the next time, because it is in %s. Write it into another folder", file, filepath.ToSlash(words[i]))
		}
	}
	theme, err := designtokens.Read(files)
	if err != nil {
		return err
	}
	asJSON = asJSON || filepath.Ext(file) == ".json"
	text := ""
	if asJSON {
		text = theme.JSON()
	} else {
		quoted := slices.Clone(words)
		for i, word := range quoted {
			if quoted[i] = filepath.ToSlash(word); strings.ContainsAny(word, " ()&;") {
				quoted[i] = "'" + quoted[i] + "'"
			}
		}
		text = theme.CSS(fmt.Sprintf(`Made by "%s theme -tokens %s".
   Values of your own belong in another file, because this one is made again when the design changes.`, command, strings.Join(quoted, " ")))
	}
	say := func(format string, a ...any) { fmt.Fprintf(stderr, command+": "+format+"\n", a...) }
	typed := func(path string) string { // a file as it is in the command
		i := slices.IndexFunc(files, func(f designtokens.Source) bool { return f.Path == path })
		return filepath.ToSlash(strings.TrimPrefix(words[i], files[i].Theme+"="))
	}
	if file == "" {
		if _, err := io.WriteString(stdout, text); err != nil {
			return err
		}
	} else {
		wrote, err := writeOwn(file, text)
		if err != nil {
			return err
		}
		if !wrote { // and all else was said when it was written
			say("%s is up to date", file)
			return nil
		}
		var others []string
		for _, name := range theme.Themes {
			n := 0
			for _, v := range theme.Values {
				if v.In[name] != nil {
					n++
				}
			}
			are := ""
			if len(others) == 0 {
				are = "of them " + oneOr(n, "is", "are") + " different "
			}
			others = append(others, fmt.Sprintf("%d %sin %s", n, are, name))
		}
		different := ""
		if len(others) > 0 && !asJSON {
			different = ". " + and(others)
		}
		say("wrote %s with %s%s. For how to use it, see %s docs themes#colors-from-a-design-program", file, count(len(theme.Values), "value"), different, command)
	}
	if asJSON && len(theme.Themes) > 0 {
		say("Tailwind 3 has one value for each name, so those for %s aren't in it", and(theme.Themes))
	}
	for i, f := range files {
		if f.Theme != "" && f.Theme != "light" && !slices.Contains(theme.Themes, f.Theme) {
			say("there is nothing for %s, because %s has the same values as without it", f.Theme, filepath.ToSlash(strings.TrimPrefix(words[i], f.Theme+"=")))
		}
	}
	if n := theme.Numbers; len(n) > 0 {
		more := ""
		if len(n) > 1 {
			more = fmt.Sprintf(". %s in classes like this one %s something else too", count(len(n)-1, "other number"), oneOr(len(n)-1, "means", "mean"))
		}
		say("p-%s is %s with these sizes, and not %s%s", n[0].Name, n[0].Is, n[0].Was, more)
	}
	for _, r := range theme.Replaced {
		say("%s has other values for %s of the files before it, and they count. If they are for a theme, write which one, as in dark=%[1]s", typed(r.What), count(r.N, "token"))
	}
	for _, o := range theme.Others {
		names := o.Themes
		if len(names) > 5 {
			names = append(names[:5:5], fmt.Sprintf("%d more", len(names)-5))
		}
		say("%s has other themes too: %s. To have one as well, write %s=%[1]s", typed(o.Path), and(names), o.Themes[0])
	}
	if len(theme.Left) > 0 {
		n, all := 0, []string{}
		for _, l := range theme.Left {
			n += l.N
			all = append(all, l.String())
		}
		say("%s %s no place in a theme: %s", count(n, "design token"), oneOr(n, "has", "have"), and(all))
	}
	const most = 10 // where there are more, it is mostly a file that is missing
	for _, p := range theme.Problems[:min(len(theme.Problems), most)] {
		say("left out %s", p)
	}
	if n := len(theme.Problems) - most; n > 0 {
		say("left out %s for such reasons", count(n, "more token"))
	}
	return nil
}

// and writes a list as in a sentence: a, b and c.
func and(list []string) string {
	if n := len(list) - 1; n > 0 {
		return strings.Join(list[:n], ", ") + " and " + list[n]
	}
	return strings.Join(list, "")
}

func oneOr(n int, one, more string) string {
	if n == 1 {
		return one
	}
	return more
}
