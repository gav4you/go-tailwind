package lsp

import (
	"runtime"
	"testing"
)

func TestFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("see TestWindowsFiles")
	}
	for uri, want := range map[string]string{
		"file:///home/me/a%20b/%C3%A4.html":  "/home/me/a b/ä.html",
		"FILE:///a.css":                      "/a.css",
		"untitled:Untitled-1":                "",
		"vscode-remote://ssh-remote/a/b.css": "",
		"%zz":                                "",
	} {
		if got := FileOf(uri); got != want {
			t.Errorf("%s is %q, want %q", uri, got, want)
		}
	}
	for _, file := range []string{"/home/me/a b/ä.html", "/a/[id]/50%.tsx", "/a#b?c.css"} {
		if got := FileOf(URIOf(file)); got != file {
			t.Errorf("%s came back as %s, by way of %s", file, got, URIOf(file))
		}
	}
}

func TestWindowsFiles(t *testing.T) {
	for _, c := range []struct{ host, path, want string }{
		{"", "/c:/Users/me/a b.css", `C:\Users\me\a b.css`},
		{"", "/D:/a.css", `D:\a.css`},
		{"localhost", "/c:/a.css", `C:\a.css`},
		{"", "/c", `\c`},
		{"server", "/share/a.css", `\\server\share\a.css`},
	} {
		if got := pathOf(c.host, c.path, true); got != c.want {
			t.Errorf("%s%s is %s, want %s", c.host, c.path, got, c.want)
		}
	}
	for file, want := range map[string]string{
		"C:/Users/me/a b.css":  "file:///C:/Users/me/a%20b.css",
		"//server/share/a.css": "file://server/share/a.css",
	} {
		if got := URIOf(file); got != want {
			t.Errorf("%s is %s, want %s", file, got, want)
		}
	}
}
