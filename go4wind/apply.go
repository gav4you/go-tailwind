package go4wind

import (
	"cmp"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Tailwind stops at an @apply with a class that it doesn't know. This file adds to
// its message what that class needs, as `go4wind check` does for one in a page.

var (
	unknown3Re = lazyregexp.New("The `(.+)` class does not exist\\. If ")
	unknown4Re = lazyregexp.New("^Cannot apply (?:unknown utility class `(.+)`$|utility class `(.+)` because the `.+` variant does not exist\\.$)")
	// utilityRe matches the names that @utility takes.
	utilityRe = lazyregexp.New(`^-?[a-z][a-zA-Z0-9/%._-]*$`)
)

func noOther(string) bool { return false }

// explain3 is for an error of Tailwind 3. That says itself how to write a class of
// one's own.
func (b *Builder) explain3(err error) error {
	var e *tailwind.BuildError
	if !errors.As(err, &e) {
		return err
	}
	why := ""
	if m := unknown3Re.FindStringSubmatch(e.Msg); m != nil {
		why = whyUnknown(3, classcheck.Tailwind3(b.cfg, b.shared().Context(), noOther).Judge(m[1]))
	} else if strings.HasPrefix(e.Msg, "Failed to find 'go4wind/") {
		why = "The stylesheets of go4wind itself are only for Tailwind 4."
	}
	if why == "" {
		return err
	}
	explained := *e
	explained.Msg += " " + why
	return &explained
}

// explain4 is for an error of Tailwind 4 in the stylesheet that options are for.
func (b *Builder) explain4(err error, options tailwind4.Options) error {
	var e *tailwind4.Error
	if b.sheet != nil || !errors.As(err, &e) || e.Place == nil {
		return err // in a Node build it is Tailwind's plugin that says it
	}
	m := unknown4Re.FindStringSubmatch(e.Message)
	if m == nil {
		return err
	}
	class, others := cmp.Or(m[1], m[2]), appliedWith(e.Place)
	why := ""
	switch name, _, _ := strings.Cut(class, "/"); name {
	case "!important":
		for _, other := range others {
			if !strings.HasSuffix(other, "!") && !strings.Contains(":"+other, ":!") {
				other += "!"
			}
			if other != class {
				why += " " + other
			}
		}
		why = "In Tailwind 4 each class has a `!` of its own: write `@apply" + why + "`"
	case "group", "peer":
		why = "It has no CSS of its own, so it has to be in the page: `class=\"" + class + "\"`"
	default:
		why = b.whyNotApplied(class, e.Place, others, options)
	}
	if why == "" {
		return err
	}
	return &tailwind4.Error{Message: strings.TrimSuffix(e.Message, ".") + ". " + why, Place: e.Place}
}

// whyNotApplied is for a class that is applied at a place, along with others.
func (b *Builder) whyNotApplied(class string, at *tailwind4.Place, others []string, options tailwind4.Options) string {
	// What the stylesheet has besides, it has without any @apply too
	files := map[string]string{} // of its own classes
	withoutApply := func(file, css string) string {
		for _, own := range classfind.Styled(file, css).Classes {
			files[own] = file
		}
		return strings.ReplaceAll(css, "@apply", "--apply:")
	}
	load := options.LoadStylesheet
	options.LoadStylesheet = func(id, base string) (tailwind4.Stylesheet, error) {
		sheet, err := load(id, base)
		sheet.Content = withoutApply(sheet.Path, sheet.Content)
		return sheet, err
	}
	css, err := b.o.readInput(b.input.read)
	if err != nil {
		return ""
	}
	compiled, err := tailwind4.Compile(withoutApply(options.From, css), options)
	if err != nil {
		return ""
	}

	own := strings.Trim(class[strings.LastIndexByte(class, ':')+1:], "!")
	file, ok := files[own]
	if !ok || !utilityRe.MatchString(own) {
		return whyUnknown(4, classcheck.Tailwind4(compiled, noOther).Judge(class, others...))
	}
	rule := "`." + own + " { … }`"
	if at.File.Path != file {
		rule += " in " + display(file)
	}
	if strings.Contains(filepath.ToSlash(file), "/node_modules/") {
		return "In Tailwind 4 `@apply` only takes utilities, and " + rule + " is none"
	}
	return "In Tailwind 4 `@apply` only takes utilities: write " + rule + " as `@utility " + own + " { … }`"
}

// appliedWith returns the classes of the @apply that has a class at p.
func appliedWith(p *tailwind4.Place) []string {
	code := utf16.Encode([]rune(p.File.Text))
	before, after := string(utf16.Decode(code[:p.Start])), string(utf16.Decode(code[p.Start:]))
	before = before[strings.LastIndex(before, "@apply")+len("@apply"):]
	if end := strings.IndexAny(after, ";}"); end >= 0 {
		after = after[:end]
	}
	return strings.Fields(before + after)
}

// inTheme is where a theme has its values, by what classcheck calls them: the start
// of a variable in @theme, and a section of the config of Tailwind 3.
var inTheme = map[string][2]string{
	"color":      {"--color-", "colors"},
	"image":      {"--background-image-", "backgroundImage"},
	"size":       {"--text-", "fontSize"},
	"shadow":     {"--shadow-", "boxShadow"},
	"font":       {"--font-", "fontFamily"},
	"animation":  {"--animate-", "animation"},
	"breakpoint": {"--breakpoint-", "screens"},
}

// whyUnknown says what an unknown class needs, or what it can be meant for. It is
// "" when neither is known.
func whyUnknown(version int, f classcheck.Finding) string {
	var out []string
	switch {
	case f.Reason != "":
		out = append(out, "It "+strings.ReplaceAll(f.Reason, `"`, "`"))
	case f.Lacks != "":
		kinds, name, _ := strings.Cut(strings.TrimSuffix(f.Lacks, `"`), ` "`)
		add := ""
		for i, kind := range strings.Split(kinds, " or ") {
			if i > 0 {
				add += " or "
			}
			if version == 4 {
				add += "`" + inTheme[kind][0] + name + "`"
			} else {
				add += "`theme.extend." + inTheme[kind][1] + "`"
			}
		}
		if version == 4 {
			add = "add " + add + " to `@theme`"
		} else {
			add = "add it to " + add
		}
		out = append(out, "The theme has no "+kinds+" `"+name+"`: "+add)
	case f.Plugin != "" && version == 4:
		out = append(out, "It is in a plugin: add `@plugin \""+f.Plugin+"\";`")
	case f.Plugin != "":
		out = append(out, "It is in a plugin: add `require(\""+f.Plugin+"\")` to `plugins`")
	case f.Default:
		out = append(out, "Only Tailwind's default theme has it")
	}
	if n := len(f.Suggestions); n > 0 {
		names := "`" + strings.Join(f.Suggestions, "`, `") + "`"
		if n > 1 {
			i := strings.LastIndex(names, ", ")
			names = names[:i] + " or " + names[i+2:]
		}
		out = append(out, "Did you mean "+names+"?")
	}
	return strings.Join(out, ". ")
}
