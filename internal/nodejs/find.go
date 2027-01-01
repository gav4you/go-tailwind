package nodejs

import (
	"errors"
	"path/filepath"

	"github.com/gav4you/go4wind/internal/jscompile"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// Find is a question of load.cjs: which file does an import mean?
type Find struct {
	Name   string `json:"name"`
	From   string `json:"from"` // the file that imports it
	Import bool   `json:"import"`
}

// Asked answers a question of load.cjs in a program that has loaded a config itself.
func Asked(v4 bool, m Message) Message {
	answer, _ := (&Link{v4: v4}).asked(m)
	return answer
}

// asked answers the questions of load.cjs, and passes on all other messages.
func (l *Link) asked(m Message) (answer Message, ok bool) {
	files := jsmodule.New(jsmodule.FromDisk)
	switch {
	case m.Find != nil:
		file, src := l.find(files, *m.Find)
		if src == nil {
			return answer, true
		}
		es := isES(files, file)
		node := files.IsForNode(file, src)
		if l.v4 {
			node = es && m.Find.Import || !es && files.IsForNode(file, src)
		} else if found, _ := files.RequireOlder(filepath.Dir(m.Find.From), m.Find.Name); found != file {
			node = false // it hands the name to Node, which does not find a file without its extension .cjs
		}
		return Message{File: file, Node: node, ES: es, SaysES: jsmodule.SaysES(src)}, true
	case m.Compile != "":
		src, err := files.Read(m.Compile)
		if err != nil {
			return Message{Error: &problem{Reason: err.Error()}}, true
		}
		code, err := jscompile.Compile(m.Compile, jsmodule.Text(src), l.v4)
		var at *jsread.Error
		if errors.As(err, &at) {
			return Message{Error: &problem{Reason: at.Msg, File: at.File, Line: at.Line, Column: at.Col}}, true
		}
		return Message{Code: code}, true
	}
	return answer, false
}

func (l *Link) find(files *jsmodule.Finder, f Find) (string, []byte) {
	if l.v4 {
		return files.Find4(filepath.Dir(f.From), f.Name, f.Import)
	}
	return files.Find(filepath.Dir(f.From), f.Name)
}

// isES reports whether a file is an ES module by its name.
func isES(files *jsmodule.Finder, file string) bool {
	ext := filepath.Ext(file)
	return ext == ".mjs" || ext == ".js" && files.PackageType(file) == "module"
}
