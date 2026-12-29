package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"
)

// pack is a package for npm.
type pack struct {
	name, version string
	tag           string  // such as "latest", under which npm finds this version
	about         []field // the rest of its package.json
	files         []file
}

type file struct {
	name string
	text []byte
	runs bool // it is a program
}

// field is a line of a package.json. They stay in this order, for people who read it.
type field struct {
	name  string
	value any
}

// object is a JSON object with its keys in order.
type object []field

func (o object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		for _, v := range []any{f.name, f.value} {
			text := new(bytes.Buffer)
			enc := json.NewEncoder(text)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(v); err != nil {
				return nil, err
			}
			b.Write(bytes.TrimSpace(text.Bytes()))
			b.WriteByte(':')
		}
		b.Truncate(b.Len() - 1)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (p *pack) add(name, text string) {
	p.files = append(p.files, file{name: name, text: []byte(text)})
}

// file returns the name of the file that `npm pack` gives a package.
func (p *pack) file() string {
	return strings.ReplaceAll(strings.TrimPrefix(p.name, "@"), "/", "-") + "-" + p.version + ".tgz"
}

// packageJSON returns the text of the package.json.
func (p *pack) packageJSON() ([]byte, error) {
	about := object{{"name", p.name}, {"version", p.version}}
	var text bytes.Buffer
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(append(about, p.about...))
	return text.Bytes(), err
}

// pack returns the package as npm keeps it. The same files always give the same bytes.
func (p *pack) pack() ([]byte, error) {
	about, err := p.packageJSON()
	if err != nil {
		return nil, err
	}
	files := append([]file{{name: "package.json", text: about}}, p.files...)
	slices.SortStableFunc(files[1:], func(a, b file) int { return strings.Compare(a.name, b.name) })

	var out bytes.Buffer
	z, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	t := tar.NewWriter(z)
	for _, f := range files {
		mode := int64(0o644)
		if f.runs {
			mode = 0o755
		}
		// npm gives all files this day too
		head := &tar.Header{Name: "package/" + f.name, Mode: mode, Size: int64(len(f.text)), ModTime: time.Date(1985, 10, 26, 8, 15, 0, 0, time.UTC), Format: tar.FormatUSTAR}
		if err := t.WriteHeader(head); err != nil {
			return nil, err
		}
		if _, err := io.Copy(t, bytes.NewReader(f.text)); err != nil {
			return nil, err
		}
	}
	if err := t.Close(); err != nil {
		return nil, err
	}
	err = z.Close()
	return out.Bytes(), err
}
