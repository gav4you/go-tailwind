package tailwind

// Port of tailwindcss src/lib/defaultExtractor.js, src/lib/regex.js and
// getClassCandidates (src/lib/expandTailwindAtRules.js) (MIT).
// The regex sources are kept verbatim and run on jsregex.go.

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
)

// bt stands for a backtick inside the regex sources below.
func reSrc(s string) string { return strings.ReplaceAll(s, "Ⓑ", "`") }

func reAny(parts ...string) string     { return "(?:" + strings.Join(parts, "|") + ")" }
func reOptional(part string) string    { return "(?:" + part + ")?" }
func rePattern(parts ...string) string { return strings.Join(parts, "") }
func reEscape(s string) string {
	return regexp.MustCompile(`[\\^$.*+?()[\]{}|]`).ReplaceAllString(s, `\$0`)
}

func buildExtractorRegexps(separator, prefix string) []*jsRegex {
	sep := separator // not escaped, as in Tailwind: "." is any character
	pfx := ""
	if prefix != "" {
		pfx = reOptional(rePattern(`-?`, reEscapeIfSpecial(prefix)))
	}
	utility := reAny(
		reSrc(`\[[^\s:'"Ⓑ]+:[^\s\[\]]+\]`),
		reSrc(`\[[^\s:'"Ⓑ\]]+:[^\s]+?\[[^\s]+\][^\s]+?\]`),
		rePattern(
			reAny(`-?(?:\w+)`, `@(?:\w+)`),
			reOptional(reAny(
				rePattern(
					reAny(
						`-(?:\w+-)*\['[^\s]+'\]`,
						`-(?:\w+-)*\["[^\s]+"\]`,
						reSrc(`-(?:\w+-)*\[Ⓑ[^\s]+Ⓑ\]`),
						`-(?:\w+-)*\[(?:[^\s\[\]]+\[[^\s\[\]]+\])*[^\s:\[\]]+\]`,
					),
					`(?![{([]])`,
					reSrc(`(?:\/[^\s'"Ⓑ\\><$]*)?`),
				),
				rePattern(
					reAny(
						`-(?:\w+-)*\['[^\s]+'\]`,
						`-(?:\w+-)*\["[^\s]+"\]`,
						reSrc(`-(?:\w+-)*\[Ⓑ[^\s]+Ⓑ\]`),
						`-(?:\w+-)*\[(?:[^\s\[\]]+\[[^\s\[\]]+\])*[^\s\[\]]+\]`,
					),
					`(?![{([]])`,
					reSrc(`(?:\/[^\s'"Ⓑ\\$]*)?`),
				),
				reSrc(`[-\/][^\s'"Ⓑ\\$={><]*`),
			)),
		),
	)
	variantPatterns := []string{
		reAny(
			rePattern(reSrc(`@\[[^\s"'Ⓑ]+\](\/[^\s"'Ⓑ]+)?`), sep),
			rePattern(reSrc(`([^\s"'Ⓑ\[\\]+-)?\[[^\s"'Ⓑ]+\]\/[\w_-]+`), sep),
			rePattern(reSrc(`([^\s"'Ⓑ\[\\]+-)?\[[^\s"'Ⓑ]+\]`), sep),
			rePattern(reSrc(`[^\s"'Ⓑ\[\\]+`), sep),
		),
		reAny(
			rePattern(reSrc(`([^\s"'Ⓑ\[\\]+-)?\[[^\sⒷ]+\]\/[\w_-]+`), sep),
			rePattern(reSrc(`([^\s"'Ⓑ\[\\]+-)?\[[^\sⒷ]+\]`), sep),
			rePattern(reSrc(`[^\sⒷ\[\\]+`), sep),
		),
	}
	var out []*jsRegex
	for _, vp := range variantPatterns {
		out = append(out, mustJSRegex(rePattern(`((?=((`, vp, `)+))\2)?`, `!?`, pfx, utility)))
	}
	out = append(out, mustJSRegex(reSrc(`[^<>"'Ⓑ\s.(){}[\]#=%$][^<>"'Ⓑ\s(){}[\]#=%$]*[^<>"'Ⓑ\s.(){}[\]#=%:$]`)))
	return out
}

// reEscapeIfSpecial is regex.escape: only escapes when a special char is present.
func reEscapeIfSpecial(s string) string {
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, `\^$.*+?()[]{}|`) {
		return reEscape(s)
	}
	return s
}

// Extractor finds class candidates in content, like Tailwind's default extractor.
type Extractor struct {
	cfg      *Config
	patterns []*jsRegex
	seen     map[string]bool
	cache    map[string][]string
}

// NewExtractor builds the default extractor for a config.
func NewExtractor(cfg *Config) *Extractor {
	sep := cfg.Separator
	if sep == "" {
		sep = ":"
	}
	if _, err := compileJSRegex("a?" + sep); err != nil {
		sep = reEscape(sep) // Tailwind throws, for "(" for example
	}
	return &Extractor{cfg: cfg, patterns: buildExtractorRegexps(sep, cfg.Prefix), seen: map[string]bool{}, cache: map[string][]string{}}
}

// ExtractLine returns the candidates of one (already trimmed) line, in the
// order defaultExtractor produces them (with duplicates).
func (e *Extractor) ExtractLine(line string) []string {
	var results []string
	in := utf16Encode(line)
	ascii := len(in) == len(line)
	for _, p := range e.patterns {
		for _, m := range p.matchAllUnits(in) {
			var match string
			if ascii {
				match = line[m[0]:m[1]]
			} else {
				match = utf16Decode(in[m[0]:m[1]])
			}
			results = append(results, clipAtBalancedParens(match))
		}
	}
	n := len(results)
	for _, result := range results[:n] {
		if !strings.Contains(result, ".") {
			results = append(results, result)
			continue
		}
		segs := splitAtTopLevelOnly(result, ".")
		for idx := 0; idx < len(segs); idx++ {
			if idx >= len(segs)-1 {
				results = append(results, segs[idx])
				continue
			}
			if _, isNum := jsToNumber(segs[idx+1]); !isNum {
				results = append(results, segs[idx])
			} else {
				idx++
			}
		}
	}
	return results
}

// AddContent extracts candidates from file content into set
// (getClassCandidates: per line, trimmed, each distinct line once).
func (e *Extractor) AddContent(content string, set map[string]bool) {
	e.addContent(content, e.ExtractLine, set)
}

// AddFile is AddContent for a file with the given extension ("html"), with
// the config's Transform and Extract functions for it. Tailwind's built-in
// transformers change only Svelte's, where a class can be written
// class:p-4={big}.
func (e *Extractor) AddFile(ext, content string, set map[string]bool) {
	extract, _ := e.extractor(ext)
	e.addContent(e.transform(ext, content), extract, set)
}

// transform returns content as the transformer for its extension leaves it.
// Nothing is left of a compiled program, which is full of words that are class
// names too.
func (e *Extractor) transform(ext, content string) string {
	if filekind.IsProgram(content) {
		return ""
	}
	for _, key := range []string{ext, "DEFAULT"} {
		if f := e.cfg.Transform[key]; f != nil {
			return f(content)
		}
	}
	if ext == "svelte" {
		content = svelteClassRe.ReplaceAllString(content, " ")
	}
	return content
}

// extractor returns the function that finds the candidates in the lines of
// files with the extension, and its key in the config: "." for ExtractLine,
// which no extension is.
func (e *Extractor) extractor(ext string) (extract func(line string) []string, key string) {
	for _, key := range []string{ext, "DEFAULT"} {
		if f := e.cfg.Extract[key]; f != nil {
			return f, key
		}
	}
	return e.ExtractLine, "."
}

func extension(file string) string { return strings.TrimPrefix(filepath.Ext(file), ".") }

func (e *Extractor) addContent(content string, extract func(string) []string, set map[string]bool) {
	for _, line := range strings.Split(content, "\n") {
		line = jsTrim(line)
		if e.seen[line] {
			continue
		}
		e.seen[line] = true
		for _, m := range extract(line) {
			if m != "!*" {
				set[m] = true
			}
		}
	}
}

// clipAtBalancedParens clips an arbitrary-value candidate where its brackets
// balance (defaultExtractor.js).
func clipAtBalancedParens(input string) string {
	if !strings.Contains(input, "-[") {
		return input
	}
	type ent struct {
		ch    string // "" = undefined
		index int
	}
	var ents []ent
	isSpecial := func(c byte) bool { return c == '[' || c == ']' || c == '\'' || c == '"' || c == '`' }
	for i := 0; i < len(input); {
		idx := strings.IndexAny(input[i:], "[]'\"`")
		if idx < 0 {
			break
		}
		idx += i
		ents = append(ents, ent{input[idx : idx+1], idx})
		j := idx + 1
		if j < len(input) && !isSpecial(input[j]) {
			_, size := decodeRuneAt(input, j)
			ents = append(ents, ent{input[j : j+size], j})
			i = j + size
		} else {
			ents = append(ents, ent{"", j})
			i = j
		}
	}
	depth := 0
	var open []string
	for _, m := range ents {
		ch := m.ch
		inString := ""
		if len(open) > 0 {
			inString = open[len(open)-1]
		}
		if ch == inString {
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		} else if ch == "'" || ch == `"` || ch == "`" {
			open = append(open, ch)
		}
		if inString != "" {
			continue
		} else if ch == "[" {
			depth++
			continue
		} else if ch == "]" {
			depth--
			continue
		}
		if depth < 0 {
			return input[:m.index-1]
		}
		if depth == 0 && ch != "" && !allowedClassChar(ch) {
			return input[:m.index]
		}
	}
	return input
}

// ALLOWED_CLASS_CHARACTERS = /[^"'`\s<>\]]+/ tested on one character.
func allowedClassChar(ch string) bool {
	u := utf16Encode(ch)
	if len(u) == 0 {
		return false
	}
	for _, c := range u {
		if !(c == '"' || c == '\'' || c == '`' || c == '<' || c == '>' || c == ']' || isJSSpace(c)) {
			return true
		}
	}
	return false
}

var svelteClassRe = regexp.MustCompile(`(^|\s)class:`)

// ExtractFiles reads files and returns the candidate set Tailwind would
// collect from them. Content keeps such a set up to date while files are
// edited.
func ExtractFiles(cfg *Config, files []string) (set map[string]bool, err error) {
	defer catchBuildError(&err) // from the config's content.extract and transform
	e := NewExtractor(cfg)
	set = map[string]bool{}
	for _, f := range files {
		b, err := jsmodule.FromDisk(f)
		if err != nil {
			return nil, err
		}
		e.AddFile(extension(f), string(b), set)
	}
	return set, nil
}
