package jsmodule

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gav4you/go4wind/internal/jsuri"
)

// Node's path module for config files. Paths have forward slashes on Windows
// too, because configs make content globs of them.

// Join is path.join.
func Join(parts ...string) string {
	var used []string
	for _, p := range parts {
		if p != "" {
			used = append(used, filepath.ToSlash(p))
		}
	}
	return Normalize(strings.Join(used, "/"))
}

// Normalize is path.normalize.
func Normalize(p string) string {
	p = filepath.ToSlash(p)
	out := path.Clean(p)
	if strings.HasSuffix(p, "/") && out != "/" {
		out += "/"
	}
	return out
}

// Cwd is process.cwd(). The path has no links in it, while os.Getwd can give the one
// by which the shell came to the folder.
func Cwd() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		wd = RealPath(wd)
	}
	return filepath.ToSlash(wd), nil
}

// Resolve is path.resolve.
func Resolve(parts ...string) (string, error) {
	p, err := Cwd()
	if err != nil {
		return "", err
	}
	for _, a := range parts {
		a = filepath.ToSlash(a)
		switch {
		case filepath.IsAbs(a):
			p = a
		case strings.HasPrefix(a, "/"): // on Windows: on the same drive
			p = filepath.VolumeName(p) + a
		default:
			p = path.Join(p, a)
		}
	}
	return withRoot(path.Clean(p)), nil
}

// withRoot gives a drive of Windows, such as C:, its slash back.
func withRoot(p string) string {
	if p != "" && p == filepath.VolumeName(p) {
		return p + "/"
	}
	return p
}

// IsAbs is path.isAbsolute.
func IsAbs(p string) bool { return filepath.IsAbs(p) || strings.HasPrefix(filepath.ToSlash(p), "/") }

// From is path.resolve(dir, p) for a full path dir, with the slashes of the system. On
// Windows, Node takes /p for a path on the drive of dir, and filepath.Join for one in dir.
func From(dir, p string) string {
	p = filepath.FromSlash(p)
	switch {
	case filepath.IsAbs(p):
		return filepath.Clean(p)
	case IsAbs(p):
		return filepath.Clean(filepath.VolumeName(dir) + p)
	}
	return filepath.Join(dir, p)
}

// Dirname is path.dirname.
func Dirname(p string) string {
	p = filepath.ToSlash(p)
	trimmed := strings.TrimRight(p, "/")
	if i := strings.LastIndexByte(trimmed, '/'); i > 0 {
		if i == 1 && p[0] == '/' {
			return "//"
		}
		return withRoot(trimmed[:i])
	}
	if strings.HasPrefix(p, "/") {
		return "/"
	}
	return "."
}

// Basename is path.basename.
func Basename(p, suffix string) string {
	p = strings.TrimRight(filepath.ToSlash(p), "/")
	return strings.TrimSuffix(p[strings.LastIndexByte(p, '/')+1:], suffix)
}

// Extname is path.extname.
func Extname(p string) string {
	base := Basename(p, "")
	if i := strings.LastIndexByte(base, '.'); i > 0 && base != ".." {
		return base[i:]
	}
	return ""
}

// Relative is path.relative.
func Relative(from, to string) (string, error) {
	from, err := Resolve(from)
	if err != nil {
		return "", err
	}
	to, err = Resolve(to)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(filepath.FromSlash(from), filepath.FromSlash(to))
	if err != nil {
		return to, nil // on Windows: on another drive
	}
	if rel == "." {
		return "", nil
	}
	return filepath.ToSlash(rel), nil
}

// PathToFileURL is the text of url.pathToFileURL(p).
func PathToFileURL(p string) (string, error) {
	abs, err := Resolve(p)
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(filepath.ToSlash(p), "/") && !strings.HasSuffix(abs, "/") {
		abs += "/"
	}
	return FileURL(abs), nil
}

// FileURL is the URL of a file, as in import.meta.url.
func FileURL(file string) string {
	p := filepath.ToSlash(file)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	var out strings.Builder
	out.WriteString("file://")
	for i := range len(p) {
		switch c := p[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', strings.IndexByte("!$&'()*+,-./0123456789:;=@_", c) >= 0:
			out.WriteByte(c)
		default:
			fmt.Fprintf(&out, "%%%02X", c)
		}
	}
	return out.String()
}

// NewURL is what new URL("file:" + p) makes of an absolute path. That keeps more
// characters than import.meta.url. ok is false if the path has some that mean something
// in a URL, or that not every version of Node takes in the same way.
func NewURL(p string) (href string, ok bool) {
	p = strings.TrimPrefix(filepath.ToSlash(p), "//")
	if len(p) > 2 && p[1:3] == ":/" {
		p = "/" + p // C:/
	}
	control := func(r rune) bool { return r < ' ' }
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasSuffix(p, " ") ||
		strings.ContainsAny(p, `%?#^|\`) || strings.ContainsFunc(p, control) {
		return "", false
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	return "file://" + jsuri.Escape(p, " \"<>`{}"), true
}

// FilePath is url.fileURLToPath. ok is false when s is not the URL of a file.
func FilePath(s string) (file string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[2] == ':' {
		p = p[1:]
	}
	return p, true
}
