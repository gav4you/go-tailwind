package upgrade

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// A Command is a call of Tailwind's program in a file such as a Makefile.
type Command struct {
	Pos int
	// Input is the stylesheet that it builds, and Config the config that it names, both as they
	// are written.
	Input, Config string
	// IsNpm says that the program comes from npm.
	IsNpm bool
}

// Commands is a file with commands after the upgrade.
type Commands struct {
	Text  string
	Found []Command
	Notes []Note
}

// HasCommands reports whether people write commands into a file of this name.
func HasCommands(file string) bool {
	name := strings.ToLower(filepath.Base(file))
	if name == "pnpm-lock.yaml" {
		return false // it has a checksum for each version
	}
	switch filepath.Ext(name) {
	case ".mk", ".toml", ".yml", ".yaml", ".sh", ".bash", ".zsh", ".fish", ".bat", ".cmd", ".ps1", ".nix", ".just", ".go", ".md", ".dockerfile", ".tiltfile":
		return true
	}
	if name == "package.json" || name == "deno.json" || name == "deno.jsonc" {
		return true
	}
	return slices.ContainsFunc([]string{"makefile", "gnumakefile", "dockerfile", "containerfile", "justfile", "procfile", "tiltfile", "earthfile", "jenkinsfile"}, func(lead string) bool {
		return strings.HasPrefix(name, lead) || strings.HasSuffix(name, lead)
	})
}

var (
	// The program with what runs it: npx --yes tailwindcss@3.4.17
	program = lazyregexp.New("(^|[\\s\"'`;&|(@=\\[])" +
		`((?:npx|bunx|pnpx|(?:pnpm|yarn) dlx|npm (?:exec|x)|bun x)(?:\s+(?:-y|--yes|--bun|--))*\s+)?` +
		`((?:[\w.~-]|\$[({]?\w+[)}]?|/)*/)?(tailwind(?:css)?(?:-extra)?|\$[({]\w*(?:TAILWIND|tailwind)\w*[)}])(\.exe)?(@[\w.^~-]+)?`)
	// The same as a list of words, for a Dockerfile or Go
	programInList = lazyregexp.New(`(["'](?:npx|bunx|pnpx)["']\s*,\s*(?:["'](?:-y|--yes)["']\s*,\s*)?["'])tailwind(?:css)?(@[\w.^~-]+)?(["'])`)

	tailwindName = lazyregexp.New(`(?i)tailwind`)

	option     = lazyregexp.New(`^--?[a-z]`)
	download   = lazyregexp.New(`(tailwindcss/releases/(?:download/)?v?)3\.\d+(?:\.\d+)?`)
	versionSet = lazyregexp.New(`(?i)(\btailwind\w*?_?-?version["'\s)}]*(?:\?=|:=|:-|=|:|\s)["'\s]*v?)3\.\d+(?:\.\d+)?\b`)
	install    = lazyregexp.New(`(\btailwindcss@[\^~]?v?)3(?:\.[\dx]+)*`)
	nixPackage = lazyregexp.New(`\btailwindcss_3\b`)
	noProgram  = lazyregexp.New(`tailwindcss-(?:linux-armv7|windows-arm64)`)
	checksum   = regexp.MustCompile(`\b[0-9a-f]{64}\b`)
)

// UpgradeCommands changes the commands that run Tailwind's program. version is the one of Tailwind
// 4 to use. isOurs says whether a command is one for what is upgraded.
//
// In Tailwind 4 the package tailwindcss has no program any more, so `npx tailwindcss` fails. The
// program has no option for a config either, and passes over it without a word.
func UpgradeCommands(file, src, version string, isOurs func(c Command) bool) (c Commands) {
	if !tailwindName.MatchString(src) {
		return Commands{Text: src}
	}
	var edits []textEdit
	isPackage := strings.EqualFold(filepath.Base(file), "package.json")
	for _, m := range program.FindAllStringSubmatchIndex(src, -1) {
		group := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return src[m[2*i]:m[2*i+1]]
		}
		end := m[1]
		words := readWords(src, end)
		if len(words) > 0 && words[0].text == "build" {
			words = words[1:]
		}
		if len(words) == 0 || !option.MatchString(words[0].text) || end >= len(src) || !isSpace(src[end]) {
			continue
		}
		runner, called := group(2), group(4)
		cmd := Command{Pos: m[8], IsNpm: runner != "" || isPackage && group(3) == "" || strings.Contains(group(3), "node_modules/")}
		var cuts []textEdit
		last := words[0].start
		for last > 0 && isSpace(src[last-1]) {
			last--
		}
		for i := 0; i < len(words); i++ {
			name, value, hasValue := strings.Cut(words[i].text, "=")
			end := words[i].end
			takesValue := slices.Contains([]string{"-i", "--input", "-o", "--output", "-c", "--config", "--content", "--purge", "--postcss", "--cwd"}, name)
			if takesValue && !hasValue && i+1 < len(words) && !strings.HasPrefix(words[i+1].text, "-") {
				i++
				value, end = words[i].text, words[i].end
			}
			switch name {
			case "-i", "--input":
				cmd.Input = value
			case "-c", "--config":
				cmd.Config = value
				cuts = append(cuts, textEdit{start: last, end: end})
			case "--content", "--purge":
				c.Notes = append(c.Notes, Note{words[i].start, "Tailwind 4 has no option " + name + ". Write it into the stylesheet: @source " + `"` + strings.Trim(value, `\"'`) + `";`})
			case "--postcss":
				c.Notes = append(c.Notes, Note{words[i].start, "Tailwind 4 has no option --postcss: its program runs no plugins for PostCSS"})
			}
			last = end
		}
		c.Found = append(c.Found, cmd)
		if !isOurs(cmd) {
			continue
		}
		edits = append(edits, cuts...)
		newName := ""
		switch {
		case runner != "" && group(3) == "":
			newName = "@tailwindcss/cli"
		case isPackage && called == "tailwind" && group(3) == "": // it has only one name now
			newName = "tailwindcss"
		}
		if newName != "" {
			edits = append(edits, textEdit{start: m[8], end: m[9], text: newName})
		}
		if at := group(6); strings.HasPrefix(strings.TrimLeft(at, "@^~v"), "3") {
			edits = append(edits, textEdit{start: m[12], end: m[13], text: "@" + version})
		}
	}
	for _, m := range programInList.FindAllStringSubmatchIndex(src, -1) {
		text := "@tailwindcss/cli"
		if m[4] >= 0 {
			text += "@" + version
		}
		edits = append(edits, textEdit{start: m[3], end: m[6], text: text})
	}
	isOther := false
	for _, re := range []*lazyregexp.Regexp{download, versionSet, install} {
		for _, m := range re.FindAllStringSubmatchIndex(src, -1) {
			edits = append(edits, textEdit{start: m[3], end: m[1], text: version})
			isOther = isOther || re != install
		}
	}
	for _, m := range nixPackage.FindAllStringIndex(src, -1) {
		edits = append(edits, textEdit{start: m[0], end: m[1], text: "tailwindcss_4"})
	}
	if isOther {
		if m := checksum.FindStringIndex(src); m != nil {
			c.Notes = append(c.Notes, Note{m[0], "this checksum may be the one of the program for Tailwind 3"})
		}
	}
	for _, m := range noProgram.FindAllStringIndex(src, -1) {
		c.Notes = append(c.Notes, Note{m[0], "Tailwind 4 has no program for " + strings.TrimPrefix(src[m[0]:m[1]], "tailwindcss-")})
	}
	c.Text = applyEdits(src, edits)
	return c
}

// applyEdits changes a text. Of two edits that overlap, the first one counts.
func applyEdits(src string, edits []textEdit) string {
	slices.SortStableFunc(edits, func(a, b textEdit) int { return a.start - b.start })
	var b strings.Builder
	at := 0
	for _, e := range edits {
		if e.start < at {
			continue
		}
		b.WriteString(src[at:e.start] + e.text)
		at = e.end
	}
	return b.String() + src[at:]
}

type word struct {
	start, end int
	text       string // without quotes
}

// readWords returns the words of a command after its program, up to where it ends.
func readWords(src string, at int) (words []word) {
	for {
		for at < len(src) {
			switch c := src[at]; {
			case c == ' ' || c == '\t':
				at++
			case c == '\\' && strings.HasPrefix(src[at+1:], "\n"):
				at += 2
			case c == '\\' && strings.HasPrefix(src[at+1:], "\r\n"):
				at += 3
			default:
				goto word
			}
		}
		return words
	word:
		w := word{start: at}
		var text strings.Builder
		quote := ""
	read:
		for at < len(src) {
			c := src[at]
			rest := src[at:]
			switch {
			case quote != "":
				if c == '\n' {
					return words // it was the end of a text around the command
				}
				if strings.HasPrefix(rest, quote) {
					at += len(quote)
					quote = ""
					continue
				}
			case strings.HasPrefix(rest, `\"`) || strings.HasPrefix(rest, `\'`):
				if !closes(src[at+2:], rest[:2]) {
					break read
				}
				quote = rest[:2]
				at += 2
				continue
			case c == '"' || c == '\'':
				if !closes(src[at+1:], rest[:1]) || text.Len() > 0 && src[at-1] != '=' {
					break read
				}
				quote = rest[:1]
				at++
				continue
			case c == '$' && len(rest) > 1 && (rest[1] == '(' || rest[1] == '{'):
				end := endOfVariable(src, at+1)
				text.WriteString(src[at:end])
				at = end
				continue
			case isSpace(c) || strings.IndexByte("`;|&)]<>,", c) >= 0:
				break read
			case c == '\\' && len(rest) > 1 && (rest[1] == '\n' || rest[1] == '\r'):
				break read
			}
			text.WriteByte(c)
			at++
		}
		if at == w.start {
			return words
		}
		w.end, w.text = at, text.String()
		words = append(words, w)
	}
}

// endOfVariable returns the end of $(…) or ${…} from its bracket on.
func endOfVariable(src string, at int) int {
	open, shut := src[at], map[byte]byte{'(': ')', '{': '}'}[src[at]]
	for depth := 0; at < len(src) && src[at] != '\n'; at++ {
		switch src[at] {
		case open:
			depth++
		case shut:
			if depth--; depth == 0 {
				return at + 1
			}
		}
	}
	return at
}

// closes reports whether a quote that begins before a text ends in the same line, with something
// in it that a file or an option can be.
func closes(text, quote string) bool {
	line, _, _ := strings.Cut(text, "\n")
	inner, _, ok := strings.Cut(line, quote)
	return ok && inner != "" && !strings.ContainsAny(inner, ",;&|") && !strings.HasPrefix(inner, " ")
}
