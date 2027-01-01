package tailwind4

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of @tailwindcss/node/src/urls.ts: the addresses in the declarations of a
// stylesheet start from another folder once they are in the one that imports it.
//
// That file is a modified version of code from Vite
// <https://github.com/vitejs/vite>
// Copyright (c) 2019-present, VoidZero Inc. and Vite contributors
// Released under the MIT License.

// rebaseURLs makes the relative addresses in the declarations of a stylesheet
// start from the folder root. They start from folder now.
func (f fixes) rebaseURLs(nodes []*node, folder, root string) {
	walk(&nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind == declarationNode {
			n.value = f.rebaseValue(n.value, func(url string) string { return rebaseAddress(url, folder, root) })
		}
		return nodeAction{}
	}, nil)
}

// rebaseAddress returns the address for a stylesheet in the folder root of what one in
// folder names url. On another drive of Windows, or in another shared folder of a
// network, that is the whole address: no path leads there.
func rebaseAddress(url, folder, root string) string {
	if volume, _ := splitVolume(url); volume != "" && len(url) > len(volume) {
		return url
	}
	// What follows a `?` or a `#` is no path
	name, suffix := url, ""
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		name, suffix = url[:i], url[i:]
		if last := name[strings.LastIndexByte(name, '/')+1:]; last == "." || last == ".." {
			name += "/"
		}
	}
	isFolder := strings.HasSuffix(name, "/")

	folderVolume, folder := splitVolume(folder)
	rootVolume, root := splitVolume(root)
	var address string
	if folderVolume != rootVolume {
		address = folderVolume + path.Join("/", folder, name)
	} else {
		address = rebase(name, folder, root)
		isFolder = isFolder && suffix != "" // else it loses the slash
	}
	if isFolder && !strings.HasSuffix(address, "/") {
		address += "/"
	}
	return address + suffix
}

// splitVolume returns the drive of a path, such as `C:`, or the shared folder of a
// network, such as `//server/share`, and the rest with slashes, which starts with one.
// Windows makes no difference between upper and lower case in them. Other paths have no
// volume.
func splitVolume(name string) (volume, rest string) {
	switch {
	case len(name) > 1 && name[1] == ':' && (isLower(name[0]) || isUpper(name[0])) && (len(name) == 2 || name[2] == '/' || name[2] == '\\'):
		return strings.ToUpper(name[:2]), "/" + strings.ReplaceAll(name[2:], `\`, "/")
	case strings.HasPrefix(name, `\\`):
		parts := strings.SplitN(strings.ReplaceAll(name[2:], `\`, "/"), "/", 3)
		if len(parts) > 1 && parts[0] != "" && parts[1] != "" {
			return strings.ToLower("//" + parts[0] + "/" + parts[1]), "/" + strings.Join(parts[2:], "")
		}
	}
	return "", name
}

// rebase returns the path from the folder root to what a path that starts from
// folder names. It starts with a dot.
func rebase(name, folder, root string) string {
	isSlash := func(r rune) bool { return r == '/' }
	from := strings.FieldsFunc(path.Clean(filepath.ToSlash(root)), isSlash)
	to := strings.FieldsFunc(path.Join(filepath.ToSlash(folder), name), isSlash)
	for len(from) > 0 && len(to) > 0 && from[0] == to[0] {
		from, to = from[1:], to[1:]
	}
	relative := strings.Join(append(slices.Repeat([]string{".."}, len(from)), to...), "/")
	if !strings.HasPrefix(relative, ".") {
		relative = "./" + relative
	}
	return relative
}

// rebaseValue calls replace for the addresses in a value: those in image-set(…),
// or those in url(…) when it has none of these.
func (f fixes) rebaseValue(value string, replace func(url string) string) string {
	if start, _ := findImageSet(value); start < 0 {
		return f.rebaseURLFunctions(value, replace)
	}
	var b strings.Builder
	for {
		start, end := findImageSet(value)
		if start < 0 {
			break
		}
		b.WriteString(value[:start])
		b.WriteString(f.rebaseImageSet(value[start:end], replace))
		value = value[end:]
	}
	b.WriteString(value)
	return b.String()
}

func (f fixes) rebaseURLFunctions(value string, replace func(url string) string) string {
	var b strings.Builder
	for {
		start, end, address := findURL(value)
		if start < 0 {
			break
		}
		b.WriteString(value[:start])
		b.WriteString(f.rebaseURL(trim(address), value[start:end], replace))
		value = value[end:]
	}
	b.WriteString(value)
	return b.String()
}

// findURL finds the first url(…) in a value, or returns a negative start. The
// address still has its quotes and the white space around them.
func findURL(value string) (start, end int, address string) {
	const function = "url("
	for at := 0; ; at += len(function) {
		next := strings.Index(value[at:], function)
		if next < 0 {
			return -1, 0, ""
		}
		at += next
		before := value[:at]
		if before != "" {
			if c := before[at-1]; c == '-' || c >= 0x80 || isWord(c) {
				continue
			}
			if words := trimEnd(before); len(words) < len(before) && strings.HasSuffix(words, "@import") {
				continue
			}
		}
		inside := value[at+len(function):]
		length := -1
		if quoted := trimStart(inside); quoted != "" && (quoted[0] == '"' || quoted[0] == '\'') {
			if i := strings.IndexByte(quoted[1:], quoted[0]); i > 0 {
				length = len(inside) - len(trimStart(quoted[i+2:]))
			}
		} else if i := strings.IndexAny(inside, `'")`); i > 0 {
			length = i
		}
		if length >= 0 && length < len(inside) && inside[length] == ')' {
			return at, at + len(function) + length + 1, inside[:length]
		}
	}
}

// findImageSet finds what is in the brackets of the first image-set(…) in a
// value, or returns a negative start. There can be functions in it, but none in
// those.
func findImageSet(value string) (start, end int) {
	const function = "image-set("
	for start = 0; ; {
		next := strings.Index(value[start:], function)
		if next < 0 {
			return -1, 0
		}
		start += next + len(function)
		last := -1 // where the last function in it ends
		for i := start; i < len(value); i++ {
			if value[i] == ')' {
				return start, i
			}
			name := i
			for i < len(value) && (isWord(value[i]) || value[i] == '-') {
				i++
			}
			if i == name {
				continue
			}
			if i < len(value) && value[i] == '(' {
				if closing := strings.IndexByte(value[i:], ')'); closing >= 0 {
					i += closing
					last = i
					continue
				}
			}
			i-- // it is only a word
		}
		if last >= 0 {
			return start, last // the bracket of the image-set is missing
		}
	}
}

func isWord(c byte) bool { return c == '_' || isDigit(c) || isLower(c) || isUpper(c) }

// jsSpace is what \s matches in JavaScript.
const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var (
	escapedSpaces  = lazyregexp.New(`(?: |\\t|\\n|\\f|\\r)+`)
	spaces         = lazyregexp.New(`[` + jsSpace + `]+`)
	imageCandidate = lazyregexp.New(`(?:^|[` + jsSpace + `])([\w-]+\([^)]*\)|"[^"]*"|'[^']*'|[^,][^` + jsSpace + `]*[^,])[` + jsSpace + `]*(?:[` + jsSpace + `](\w[^,]+))?(?:,|$)`)
	imageFunction  = lazyregexp.New(`(?:gradient|element|cross-fade|image)\(`)
	functionCall   = lazyregexp.New(`^[A-Za-z_][.\w-]*\(`)
	externalURL    = lazyregexp.New(`^([a-z]+:)?//`)
)

// rebaseImageSet does it for the images in the brackets of image-set(…).
func (f fixes) rebaseImageSet(images string, replace func(url string) string) string {
	images = escapedSpaces.ReplaceAllString(trim(images), " ")
	if i := strings.IndexByte(images, '\n'); i >= 0 {
		images = strings.TrimSuffix(images[:i], "\r") + images[i+1:]
	}
	images = spaces.ReplaceAllString(images, " ")

	var list []string
	for _, match := range imageCandidate.FindAllStringSubmatch(images, -1) {
		image, descriptor := trim(match[1]), trim(match[2])
		if start, _, _ := findURL(image); start >= 0 {
			image = f.rebaseURLFunctions(image, replace)
		} else if !imageFunction.MatchString(image) {
			image = f.rebaseURL(image, image, replace)
		}
		if image == "" {
			continue
		}
		if descriptor != "" {
			image += " " + descriptor
		}
		list = append(list, image)
	}
	return strings.Join(list, ", ")
}

// rebaseURL returns the url(…) for an address, or source when it is not one that
// is relative.
func (f fixes) rebaseURL(address, source string, replace func(url string) string) string {
	quote := ""
	if address != "" && (address[0] == '"' || address[0] == '\'') {
		quote = address[:1]
		address = inner(address, 1)
	}
	if address == "" || address[0] != '.' && !isWord(address[0]) || externalURL.MatchString(f.urlScheme(address)) ||
		strings.HasPrefix(asciiLower(address), "data:") || functionCall.MatchString(address) {
		return source
	}
	address = replace(address)

	if quote == "" && strings.ContainsFunc(address, needsQuotes) || quote == "'" && strings.Contains(address, "'") {
		quote = `"`
	}
	if quote == `"` {
		var b strings.Builder
		for i := range len(address) {
			if address[i] == '"' && (i == 0 || address[i-1] != '\\') {
				b.WriteByte('\\')
			}
			b.WriteByte(address[i])
		}
		address = b.String()
	}
	return "url(" + quote + address + quote + ")"
}

// needsQuotes reports whether encodeURI escapes a character.
func needsQuotes(r rune) bool {
	return r >= 0x80 || !isWord(byte(r)) && !strings.ContainsRune(";,/?:@&=+$-.!~*'()#", r)
}
