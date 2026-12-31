package tailwind

// cssnano's postcss-normalize-url: addresses in their shortest form, and
// without quotes where they need none.

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"path"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsuri"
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
					*p = vpNode{typ: "string", value: first.value, quote: `"`, unclosed: p.unclosed}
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
// that stays as it is: other schemes, and what is no URL. Names that are not ASCII
// count as those.
func normalizeURL(s string) (short string, ok bool) {
	s = jsTrim(s)
	relative := strings.HasPrefix(s, "//")
	if relative {
		s = "http:" + s[2:]
	} else {
		scheme, rest, _ := strings.Cut(s, ":")
		switch strings.ToLower(scheme) {
		case "data":
			return normalizeDataURL(s)
		case "http", "https", "file":
			if !strings.HasPrefix(rest, "//") {
				s = "http:" + s
			}
		default:
			if !strings.ContainsAny(scheme, "+-.") || isOtherURL(rest) {
				return "", false
			}
			// The original doesn't take view-source://a:b/c for a URL, because "b" is
			// no port, nor its scheme for one, because of the "-"
			s = "http:" + s
		}
	}
	u, ok := parseWebURL(s)
	if !ok {
		return "", false
	}
	u.setPath(joinSlashes(u.pathname()))
	if decoded, ok := jsuri.Decode(u.pathname()); ok {
		u.setPath(decoded)
	}
	if before := u.host; strings.HasSuffix(before, ".") && !u.setHost(before[:len(before)-1]) { // 1.. is an address now
		u.host = before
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

// normalizeDataURL shortens the type that is in front of the data. An address gets here only
// when that has a line break.
func normalizeDataURL(s string) (short string, ok bool) {
	s, found := strings.CutPrefix(s, "data:")
	kind, data, hasData := strings.Cut(s, ",")
	data, hash, _ := strings.Cut(data, "#")
	if !found || !hasData || strings.ContainsAny(hash, "\n\r\u2028\u2029") {
		return "", false
	}
	parts := strings.Split(kind, ";")
	isBase64 := parts[len(parts)-1] == "base64"
	if isBase64 {
		data, parts = jsTrim(data), parts[:len(parts)-1]
	}
	var attributes []string
	for i, part := range parts {
		if i == 0 {
			kind = strings.ToLower(part)
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		value, _, _ = strings.Cut(value, "=")
		key, value = jsTrim(key), jsTrim(value)
		if key == "charset" {
			if value = strings.ToLower(value); value == "us-ascii" {
				continue
			}
		}
		if value != "" {
			key += "=" + value
		}
		if key != "" {
			attributes = append(attributes, key)
		}
	}
	if len(parts) == 0 {
		kind = ""
	}
	if isBase64 {
		attributes = append(attributes, "base64")
	}
	if len(attributes) > 0 || kind != "text/plain" {
		kind = strings.Join(append([]string{kind}, attributes...), ";")
	} else {
		kind = ""
	}
	short = "data:" + kind + "," + data
	if hash != "" {
		short += "#" + hash
	}
	return short, true
}

// isOtherURL reports whether the URL's standard allows what follows a scheme that
// it doesn't know. It has rules only for a host and its port.
func isOtherURL(s string) bool {
	s, found := strings.CutPrefix(s, "//")
	if !found {
		return true
	}
	if end := strings.IndexAny(s, "/?#"); end >= 0 {
		s = s[:end]
	}
	at := strings.LastIndexByte(s, '@')
	host, port, hasPort := cutPort(s[at+1:])
	switch {
	case strings.HasPrefix(host, "["):
		if _, ok := shortIPv6(host); !ok {
			return false
		}
	case host == "" && (at >= 0 || hasPort) || strings.ContainsAny(host, "\x00 <>[\\]^|"):
		return false
	}
	_, err := strconv.ParseUint(port, 10, 16)
	return port == "" || err == nil
}

// cutPort cuts a host off the port behind it. An address in brackets has colons.
func cutPort(s string) (host, port string, found bool) {
	inside := false
	for i := range len(s) {
		switch s[i] {
		case '[':
			inside = true
		case ']':
			inside = false
		case ':':
			if !inside {
				return s[:i], s[i+1:], true
			}
		}
	}
	return s, "", false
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
		u.rest = "#" + jsuri.Escape(s[start+1:], " \"<>`")
		s = s[:start]
	}
	if start := strings.IndexByte(s, '?'); start >= 0 {
		u.rest = "?" + jsuri.Escape(s[start+1:], ` "<>'`) + u.rest
		s = s[:start]
	}
	u.setPath(s)
	return u, true
}

// setAuthority reads user:password@host:port, or the host of a file.
func (u *webURL) setAuthority(s string) bool {
	if u.scheme == "file" {
		if s != "" && !u.setHost(s) {
			return false
		}
		if u.host == "localhost" {
			u.host = ""
		}
		return true
	}
	if at := strings.LastIndexByte(s, '@'); at >= 0 {
		const special = " \"#<>?^`{}/:;=@[\\]|"
		name, password, _ := strings.Cut(s[:at], ":")
		u.credentials = jsuri.Escape(name, special)
		if password != "" {
			u.credentials += ":" + jsuri.Escape(password, special)
		}
		if u.credentials != "" {
			u.credentials += "@"
		}
		s = s[at+1:]
	}
	host, port, _ := cutPort(s)
	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return false
		}
		if !(n == 80 && u.scheme == "http" || n == 443 && u.scheme == "https") {
			u.port = ":" + strconv.FormatUint(n, 10)
		}
	}
	return u.setHost(host)
}

// setHost reads a name or an address. It reports false where the standard has no host,
// and for names that are not ASCII, which would take the tables of IDNA.
func (u *webURL) setHost(s string) (ok bool) {
	if strings.HasPrefix(s, "[") {
		u.host, ok = shortIPv6(s)
		return ok
	}
	if s, ok = jsuri.DecodeComponent(s); s == "" || !ok {
		return false
	}
	for i := range len(s) {
		if c := s[i]; c <= ' ' || c >= 0x7f || strings.IndexByte(`#%/:<>?@[\]^|`, c) >= 0 {
			return false
		}
	}
	u.host = strings.ToLower(s)
	parts := strings.Split(strings.TrimSuffix(u.host, "."), ".")
	last := parts[len(parts)-1]
	if _, err := ipv4Number(last); last == "" || strings.Trim(last, "0123456789") != "" && err != nil {
		return true
	}
	// A host that ends in a number is an address: its last number stands for all bytes that
	// are missing
	if len(parts) > 4 {
		return false
	}
	var address uint64
	for i, part := range parts {
		size := 8
		if i == len(parts)-1 {
			size = 8 * (4 - i)
		}
		n, err := ipv4Number(part)
		if err != nil || n>>size > 0 {
			return false
		}
		address = address<<size | n
	}
	u.host = netip.AddrFrom4([4]byte(binary.BigEndian.AppendUint32(nil, uint32(address)))).String()
	return true
}

// ipv4Number reads a part of an address, such as 127, 0177 and 0x7f.
func ipv4Number(s string) (uint64, error) {
	base := 10
	if digits, found := strings.CutPrefix(s, "0x"); found {
		s, base = "0"+digits, 16
	} else if len(s) > 1 && s[0] == '0' {
		base = 8
	}
	return strconv.ParseUint(s, base, 64)
}

// shortIPv6 writes an address in brackets in its shortest form.
func shortIPv6(s string) (short string, ok bool) {
	address, closed := strings.CutSuffix(s[1:], "]")
	ip, err := netip.ParseAddr(address)
	if !closed || err != nil || !ip.Is6() || ip.Zone() != "" {
		return "", false
	}
	if short = ip.String(); ip.Is4In6() { // has the last four bytes as 1.2.3.4
		b := ip.As16()
		short = fmt.Sprintf("::ffff:%x:%x", binary.BigEndian.Uint16(b[12:]), binary.BigEndian.Uint16(b[14:]))
	}
	return "[" + short + "]", true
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
			u.path = append(u.path, jsuri.Escape(segment, " \"#<>?^`{}"))
		}
	}
}

func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isDriveLetter(s string) bool {
	return len(s) == 2 && isLetter(s[0]) && (s[1] == ':' || s[1] == '|')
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
