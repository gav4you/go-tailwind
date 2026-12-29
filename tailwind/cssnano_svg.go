package tailwind

// cssnano's postcss-svgo: SVG images in data: addresses.

import (
	"encoding/base64"
	"errors"
	"strings"

	"github.com/gav4you/go4wind/internal/jsuri"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/svgo"
)

var (
	svgAddress    = lazyregexp.New(`(?i)data:image/svg\+xml(?:;(?:(?:charset=)?utf-8|base64))?,`)
	svgInBase64   = lazyregexp.New(`(?i)data:image/svg\+xml;base64,`)
	cssEscapeRe   = lazyregexp.New(`\\(?s:\r\n|.)`)
	escapedQuotes = lazyregexp.New(jsRe(`\b([\w-]+)\s*=\s*\\"((?s:.)+?)\\"`))
)

func (m *cssnano) minifySVGs(root *Node) {
	root.eachDecl(func(d *Node) {
		if !svgAddress.MatchString(d.Value) {
			return
		}
		nodes := vpParse(d.Value)
		vpWalk(nodes, func(f *vpNode, _ int) bool {
			if f.typ != "function" || strings.ToLower(f.value) != "url" || len(f.nodes) == 0 {
				return true
			}
			n := f.nodes[0]
			address, quote, err := minifySVGAddress(n.value, n.quote)
			if err != nil {
				return true // It stays as it is, in the original with a warning.
			}
			f.nodes[0] = &vpNode{typ: "string", value: address, quote: quote}
			return false
		})
		d.Value = vpStringify(nodes)
	})
}

var errSVG = errors.New("no address of an SVG image that can be shorter")

func minifySVGAddress(s, quote string) (address, newQuote string, err error) {
	prefix := svgAddress.FindStringIndex(s)
	if prefix == nil {
		return "", "", errSVG
	}
	if svgInBase64.MatchString(s) { // The original also takes an address for base64 that has this in its image.
		// What new URL() leaves out
		s = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }))
		if prefix = svgAddress.FindStringIndex(s); prefix[0] != 0 {
			return "", "", errSVG
		}
		data, hash, hasHash := strings.Cut(s[prefix[1]:], "#")
		if hasHash && hash != "" {
			hash = "#" + jsuri.Escape(hash, " \"<>`")
		}
		data, _, _ = strings.Cut(data, "?") // the original leaves out what follows
		svg, _, err := minifySVG(string([]rune(decodeBase64(jsuri.Escape(data, "")))))
		return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)) + hash, quote, err
	}
	svg, encoded, err := minifySVG(s[:prefix[0]] + s[prefix[1]:])
	endsEarly := func(s string) bool { return strings.ContainsAny(cssEscapeRe.ReplaceAllString(s, ""), "\n\r\f") }
	wasBroken := quote != "" && endsEarly(s)
	quote = "'"
	if encoded {
		quote = `"`
		svg = strings.NewReplacer(`"`, "'", "%", "%25", "<", "%3C", ">", "%3E", "&", "%26").Replace(svg)
		svg = strings.Join(strings.FieldsFunc("|"+svg+"|", isJSSpaceRune), " ")
		svg = svg[1 : len(svg)-1]
	} else if strings.Contains(cssEscapeRe.ReplaceAllString(svg, ""), "'") || !wasBroken && endsEarly(svg) {
		return "", "", errSVG // The original would write a string that ends in the middle.
	}
	return "data:image/svg+xml;charset=utf-8," + strings.ReplaceAll(svg, "#", "%23"), quote, err
}

func minifySVG(s string) (svg string, encoded bool, err error) {
	if decoded, ok := jsuri.DecodeComponent(s); ok && decoded != s {
		s, encoded = decoded, true
	}
	svg, err = svgo.Optimize(escapedQuotes.ReplaceAllString(s, `$1="$2"`))
	return svg, encoded, err
}
