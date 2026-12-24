package tailwind

// cssnano's postcss-normalize-url: addresses in their shortest form, and
// without quotes where they need none.

import (
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (m *cssnano) normalizeURLs(root *Node) {
	root.walkLive(func(n *Node) bool {
		switch {
		case n.Type == DeclNode && strings.Contains(strings.ToLower(n.Value), "url("):
			nodes := vpParse(n.Value)
			for _, f := range nodes {
				if f.typ == "function" && strings.ToLower(f.value) == "url" {
					minifyURL(f)
				}
			}
			n.Value = vpStringify(nodes)
		case n.Type == AtRuleNode && strings.ToLower(n.Name) == "namespace":
			nodes := vpParse(n.Params)
			for _, p := range nodes {
				if p.typ == "function" && strings.ToLower(p.value) == "url" && len(p.nodes) > 0 {
					first := p.nodes[0]
					*p = vpNode{typ: "string", value: first.value, quote: `"`}
					if first.typ == "string" {
						p.quote = first.quote
					}
				}
				if p.typ == "string" {
					p.value = jsTrim(p.value)
				}
			}
			n.Params = vpStringify(nodes)
		}
		return true
	})
}

// minifyURL does the work for one url().
func minifyURL(f *vpNode) {
	f.before, f.after = "", ""
	if len(f.nodes) == 0 {
		return
	}
	n := f.nodes[0]
	url := jsTrim(n.value)
	for i := 1; i < len(url); i++ {
		if url[i-1] == '\\' && (url[i] == '\n' || url[i] == '\r') {
			url = url[:i-1] + url[i+1:]
			break
		}
	}
	n.value = url
	if url == "" {
		n.quote = ""
		return
	}
	line := strings.ToLower(url)
	if end := strings.IndexAny(line, "\n\r\u2028\u2029"); end >= 0 {
		line = line[:end]
	}
	if strings.HasPrefix(line, "data:") && strings.Contains(line, ",") {
		return
	}
	if strings.LastIndex(line, "-extension:/") <= 0 {
		url = shortURL(url)
	}
	n.value = url
	special := func(r rune) bool { return strings.ContainsRune(`()"'`, r) || isJSSpaceRune(r) }
	if n.typ == "string" {
		first := strings.IndexFunc(url, special)
		if first >= 0 {
			if strings.LastIndexFunc(url, special) != first {
				return // the quotes are as short as the backslashes
			}
			n.value = url[:first] + `\` + url[first:]
		}
	}
	n.typ = "word"
}

func shortURL(url string) string {
	scheme := 0
	for scheme < len(url) && (isLetter(url[scheme]) || scheme > 0 && strings.IndexByte("0123456789+-.", url[scheme]) >= 0) {
		scheme++
	}
	absolute := scheme > 0 && scheme < len(url) && url[scheme] == ':'
	if absolute && scheme == 1 && len(url) > 2 && url[2] == '\\' {
		absolute = false // C:\
	}
	if absolute || strings.HasPrefix(url, "//") {
		if short, ok := normalizeURL(url); ok {
			return short
		}
		return url
	}
	short := path.Clean(url)
	if strings.HasSuffix(url, "/") && short != "/" {
		short += "/"
	}
	return short
}

// webURL is a URL of the WHATWG's standard, with a scheme that Node's URL
// changes and normalize-url takes: http, https or file.
type webURL struct {
	scheme, credentials, host, port string
	path                            []string
	rest                            string // the query and the fragment
}

// normalizeURL is npm normalize-url as cssnano has it. ok is false for a URL
// that stays as it is: other schemes, and what is no URL. Hosts that need more
// than lower case, such as names that are not ASCII, count as those.
func normalizeURL(s string) (short string, ok bool) {
	s = jsTrim(s)
	relative := strings.HasPrefix(s, "//")
	if relative {
		s = "http:" + s[2:]
	} else {
		scheme, rest, _ := strings.Cut(s, ":")
		if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" && scheme != "file" {
			return "", false
		}
		if !strings.HasPrefix(rest, "//") {
			s = "http:" + s
		}
	}
	u, ok := parseWebURL(s)
	if !ok {
		return "", false
	}
	u.setPath(joinSlashes(u.pathname()))
	if decoded, ok := decodeURI(u.pathname()); ok {
		u.setPath(decoded)
	}
	if host := strings.TrimSuffix(u.host, "."); host != "" {
		u.host = host
	}
	u.setPath(strings.TrimSuffix(u.pathname(), "/"))

	short = u.scheme + "://" + u.credentials + u.host + u.port + u.pathname() + u.rest
	if _, hash, _ := strings.Cut(u.rest, "#"); u.pathname() == "/" && hash == "" {
		short = strings.TrimSuffix(short, "/")
	}
	if relative {
		short = strings.TrimPrefix(short, "http:")
	}
	return short, true
}

func parseWebURL(s string) (*webURL, bool) {
	s = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }))
	scheme, s, _ := strings.Cut(s, ":")
	u := &webURL{scheme: strings.ToLower(scheme)}
	isFile := u.scheme == "file"
	if isFile {
		s = s[2:]
	} else {
		s = strings.TrimLeft(s, `/\`)
	}
	authority := s
	if end := strings.IndexAny(s, `/\?#`); end >= 0 {
		authority = s[:end]
	}
	if !isFile || !isDriveLetter(authority) {
		s = s[len(authority):]
		if !u.setAuthority(authority) {
			return nil, false
		}
	}
	if start := strings.IndexByte(s, '#'); start >= 0 {
		u.rest = "#" + percentEncode(s[start+1:], " \"<>`")
		s = s[:start]
	}
	if start := strings.IndexByte(s, '?'); start >= 0 {
		u.rest = "?" + percentEncode(s[start+1:], ` "<>'`) + u.rest
		s = s[:start]
	}
	u.setPath(s)
	return u, true
}

// setAuthority reads user:password@host:port, or the host of a file.
func (u *webURL) setAuthority(s string) bool {
	if u.scheme == "file" {
		if s = strings.ToLower(s); s == "localhost" {
			s = ""
		}
		u.host = s
		return s == "" || isPlainHost(s)
	}
	if at := strings.LastIndexByte(s, '@'); at >= 0 {
		const special = " \"#<>?^`{}/:;=@[\\]|"
		name, password, _ := strings.Cut(s[:at], ":")
		u.credentials = percentEncode(name, special)
		if password != "" {
			u.credentials += ":" + percentEncode(password, special)
		}
		if u.credentials != "" {
			u.credentials += "@"
		}
		s = s[at+1:]
	}
	host, port, _ := strings.Cut(s, ":")
	u.host = strings.ToLower(host)
	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return false
		}
		if !(n == 80 && u.scheme == "http" || n == 443 && u.scheme == "https") {
			u.port = ":" + strconv.FormatUint(n, 10)
		}
	}
	return isPlainHost(u.host)
}

// isPlainHost reports a name in ASCII, or an address with four numbers.
func isPlainHost(host string) bool {
	for i := range len(host) {
		if c := host[i]; c <= ' ' || c >= 0x7f || strings.IndexByte(`#%/:<>?@[\]^|`, c) >= 0 {
			return false
		}
	}
	parts := strings.Split(strings.TrimSuffix(host, "."), ".")
	if last := parts[len(parts)-1]; last == "" || !isDigit(last[0]) || strings.Trim(last, "0123456789") != "" && !strings.HasPrefix(last, "0x") {
		return host != ""
	}
	for _, part := range parts {
		if n, err := strconv.ParseUint(part, 10, 8); err != nil || strconv.FormatUint(n, 10) != part {
			return false
		}
	}
	return len(parts) == 4 && !strings.HasSuffix(host, ".")
}

func (u *webURL) pathname() string { return "/" + strings.Join(u.path, "/") }

// setPath takes a path without query and fragment, and resolves the . and ..
// in it.
func (u *webURL) setPath(s string) {
	s = strings.NewReplacer("\t", "", "\n", "", "\r", "", `\`, "/").Replace(s)
	segments := strings.Split(strings.TrimPrefix(s, "/"), "/")
	u.path = nil
	for i, segment := range segments {
		last := i == len(segments)-1
		switch strings.ReplaceAll(strings.ToLower(segment), "%2e", ".") {
		case "..":
			if n := len(u.path); n > 1 || n == 1 && !(u.scheme == "file" && isDriveLetter(u.path[0])) {
				u.path = u.path[:n-1]
			}
			segment = ""
		case ".":
			segment = ""
		default:
			last = true
		}
		if last {
			if u.scheme == "file" && len(u.path) == 0 && isDriveLetter(segment) {
				segment = segment[:1] + ":"
			}
			u.path = append(u.path, percentEncode(segment, " \"#<>?`{}"))
		}
	}
}

func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isDriveLetter(s string) bool {
	return len(s) == 2 && isLetter(s[0]) && (s[1] == ':' || s[1] == '|')
}

// percentEncode encodes the characters in special, control characters and all
// that are not ASCII.
func percentEncode(s, special string) string {
	var b strings.Builder
	for i := range len(s) {
		if c := s[i]; c < ' ' || c >= 0x7f || strings.IndexByte(special, c) >= 0 {
			b.WriteString("%" + strings.ToUpper(strconv.FormatUint(0x100|uint64(c), 16)[1:]))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// decodeURI is JavaScript's. ok is false where that throws.
func decodeURI(s string) (decoded string, ok bool) {
	var b strings.Builder
	for s != "" {
		if s[0] != '%' {
			b.WriteByte(s[0])
			s = s[1:]
			continue
		}
		var char []byte
		n := 0 // how much of s stands for char
		for !utf8.FullRune(char) {
			if n+3 > len(s) || s[n] != '%' {
				return "", false
			}
			c, err := strconv.ParseUint(s[n+1:n+3], 16, 8)
			if err != nil {
				return "", false
			}
			char = append(char, byte(c))
			n += 3
		}
		switch r, size := utf8.DecodeRune(char); {
		case r == utf8.RuneError && size == 1:
			return "", false
		case strings.ContainsRune(";/?:@&=+$,#", r):
			b.WriteString(s[:n])
		default:
			b.Write(char)
		}
		s = s[n:]
	}
	return b.String(), true
}

// joinSlashes makes one slash of several, except behind a scheme.
func joinSlashes(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); {
		if path[i] != '/' {
			b.WriteByte(path[i])
			i++
			continue
		}
		run := i
		for i < len(path) && path[i] == '/' {
			i++
		}
		b.WriteByte('/')
		if i-run > 1 && endsInScheme(path[:run]) {
			b.WriteByte('/')
		}
	}
	return b.String()
}

// endsInScheme matches \b[a-z][a-z\d+\-.]{1,50}:$
func endsInScheme(s string) bool {
	s, found := strings.CutSuffix(s, ":")
	if !found {
		return false
	}
	for n := 1; n <= 51 && n <= len(s); n++ {
		c := s[len(s)-n]
		letter := c >= 'a' && c <= 'z'
		if !letter && !isDigit(c) && strings.IndexByte("+-.", c) < 0 {
			return false
		}
		if letter && n > 1 && (n == len(s) || !isWordByte(s[len(s)-n-1])) {
			return true
		}
	}
	return false
}
