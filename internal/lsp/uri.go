package lsp

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// FileOf returns the path of the file that a URI names, or "" for one that is no file, such
// as untitled:Untitled-1.
func FileOf(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || !strings.EqualFold(u.Scheme, "file") || u.Path == "" {
		return ""
	}
	return pathOf(u.Host, u.Path, runtime.GOOS == "windows")
}

func pathOf(host, path string, onWindows bool) string {
	if !onWindows {
		return path
	}
	if host != "" && !strings.EqualFold(host, "localhost") {
		return `\\` + host + strings.ReplaceAll(path, "/", `\`)
	}
	if p := strings.TrimPrefix(path, "/"); len(p) > 1 && p[1] == ':' {
		path = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.ReplaceAll(path, "/", `\`)
}

// URIOf returns the URI of a file, whose path is absolute.
func URIOf(file string) string {
	path := filepath.ToSlash(file)
	u := url.URL{Scheme: "file", Path: path}
	if host, ok := strings.CutPrefix(path, "//"); ok { // \\server\share on Windows
		u.Host, u.Path, _ = strings.Cut(host, "/")
		u.Path = "/" + u.Path
	} else if !strings.HasPrefix(path, "/") { // C:/
		u.Path = "/" + path
	}
	return u.String()
}
