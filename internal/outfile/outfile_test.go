package outfile

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestWrite writes to a file in the folder project, next to a folder home. A
// file whose text starts with "-> " is a link.
func TestWrite(t *testing.T) {
	const text = "p{}"
	for _, tt := range []struct {
		name, path string
		files      map[string]string
		written    string // the file that has the text now, if it is new
		problem    string
	}{
		{"new", "a/b/app.css", nil, "project/a/b/app.css", ""},
		{"old", "app.css", map[string]string{"project/app.css": "old"}, "project/app.css", ""},
		{"same", "app.css", map[string]string{"project/app.css": text}, "", ""},
		{"a link to a stylesheet", "app.css", map[string]string{"project/app.css": "-> ../home/site.css", "home/site.css": "old"}, "home/site.css", ""},
		{"a link to a new stylesheet", "app.css", map[string]string{"project/app.css": "-> ../home/site.CSS"}, "home/site.CSS", ""},
		{"a link to a folder", "static/app.css", map[string]string{"project/static": "-> ../home"}, "home/app.css", ""},
		{"no extension", "out", map[string]string{"project/out": "-> ../home/1"}, "home/1", ""},
		{"a link to a script", "app.css", map[string]string{"project/app.css": "-> ../home/.bashrc", "home/.bashrc": "old"}, "", "which is not a .css file"},
		{"a link to a file without extension", "app.css", map[string]string{"project/app.css": "-> ../home/profile", "home/profile": "old"}, "", "which is not a .css file"},
		{"a link to a new file", "app.css", map[string]string{"project/app.css": "-> ../home/x.desktop"}, "", "which is not a .css file"},
		{"a link to a link", "static/app.css", map[string]string{"project/static/app.css": "-> ../b.css", "project/b.css": "-> ../home/.bashrc"}, "", "which is not a .css file"},
		{"a link in a linked folder", "static/app.css", map[string]string{"project/static": "-> ../home/s", "home/s/app.css": "-> ../.bashrc"}, "", "which is not a .css file"},
		{"a link to itself", "app.css", map[string]string{"project/app.css": "-> app.css"}, "", "app.css"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, folder := range []string{"project", "home"} {
				if err := os.Mkdir(filepath.Join(dir, folder), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			// A folder comes before the link to it, or it is a link to a file on Windows.
			for _, name := range slices.Sorted(maps.Keys(tt.files)) {
				content := tt.files[name]
				file := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if to, ok := strings.CutPrefix(content, "-> "); !ok {
					if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				} else if err := os.Symlink(filepath.FromSlash(to), file); err != nil {
					t.Skip("no links here: ", err)
				}
			}
			want := contents(t, dir)
			if tt.written != "" {
				want[tt.written] = text
			}
			wrote, err := Write(filepath.Join(dir, "project", filepath.FromSlash(tt.path)), text)
			if tt.problem == "" && (err != nil || wrote != (tt.written != "")) || tt.problem != "" && (err == nil || !strings.Contains(err.Error(), tt.problem)) {
				t.Errorf("wrote %v, err %v, want %q", wrote, err, tt.problem)
			}
			if got := contents(t, dir); !maps.Equal(got, want) {
				t.Errorf("the files are %v, want %v", got, want)
			}
		})
	}
}

// TestWriteStylesheet has stylesheets of two versions, and one that nobody built.
func TestWriteStylesheet(t *testing.T) {
	const from1, from2 = "/*! tailwindcss v4.3.4 | MIT License | https://tailwindcss.com */", "/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */"
	path := filepath.Join(t.TempDir(), "app.css")
	for _, step := range []struct {
		css    string
		wrote  bool
		update string
	}{
		{"a{}", true, ""}, {from1, true, ""}, {from1, false, ""}, {from1 + "a{}", true, ""}, {from2, true, "was from Tailwind 4.3.4, and now it is from 4.3.5."}, {"a{}", true, ""},
	} {
		wrote, update, err := WriteStylesheet(path, step.css)
		if wrote != step.wrote || !strings.Contains(update, step.update) || step.update == "" && update != "" || err != nil {
			t.Errorf("%s: wrote %v, %q, %v", step.css, wrote, update, err)
		}
	}
}

// TestWritePipe writes to a pipe, as /dev/stdout can be. Reading what is there
// already would take what it writes, or wait for that.
func TestWritePipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	path := fmt.Sprint("/dev/fd/", w.Fd())
	if _, err := os.Stat(path); err != nil {
		t.Skip("pipes have no path here: ", err)
	}
	for _, text := range []string{"p{}", "p{}"} {
		if wrote, err := Write(path, text); !wrote || err != nil {
			t.Errorf("wrote %v, err %v", wrote, err)
		}
	}
	w.Close()
	if got, err := io.ReadAll(r); err != nil || string(got) != "p{}p{}" {
		t.Errorf("the pipe has %q, %v", got, err)
	}
}

// TestWriteWhileRead reads a stylesheet all the time while longer and shorter ones replace it.
// It is never empty then, and never shorter than the shortest of them. It stays the same file
// too, for its other name and for a container that it is mounted into.
func TestWriteWhileRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.css")
	texts := []string{strings.Repeat(".a{b:c}\n", 5000), strings.Repeat(".d{e:f}\n", 4000)}
	if _, err := Write(path, texts[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if b, err := os.ReadFile(path); err != nil || len(b) < len(texts[1]) {
				t.Errorf("a read got %d bytes, %v", len(b), err)
				return
			}
		}
	}()
	for i := range 1000 {
		text := texts[(i+1)%2]
		if wrote, err := Write(path, text); !wrote || err != nil {
			t.Errorf("wrote %v, err %v", wrote, err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != text {
			t.Fatalf("the file has %d bytes, %v, want %d", len(b), err, len(text))
		}
	}
	close(stop)
	<-stopped
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
		t.Errorf("another file took its place: %v, %v, was %v", after, err, before)
	}
}

// contents are the texts of the files in dir, without links.
func contents(t *testing.T, dir string) map[string]string {
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		text, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		files[name] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
