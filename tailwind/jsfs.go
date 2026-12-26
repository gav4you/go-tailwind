package tailwind

// Node's fs module as far as configs and plugins look something up with it: icons,
// design tokens, or whether a file is there.

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
)

// fsNames are the functions that fs has in all or some versions of Node.
var fsNames = strings.Fields(`appendFile appendFileSync access accessSync chown chownSync chmod chmodSync close closeSync copyFile
	copyFileSync cp cpSync createReadStream createWriteStream exists existsSync fchown fchownSync fchmod fchmodSync fdatasync
	fdatasyncSync fstat fstatSync fsync fsyncSync ftruncate ftruncateSync futimes futimesSync glob globSync lchown lchownSync
	lchmod lchmodSync link linkSync lstat lstatSync lutimes lutimesSync mkdir mkdirSync mkdtemp mkdtempSync
	mkdtempDisposableSync open openSync openAsBlob readdir readdirSync read readSync readv readvSync readFile readFileSync
	readlink readlinkSync realpath realpathSync rename renameSync rm rmSync rmdir rmdirSync stat statfs statSync statfsSync
	symlink symlinkSync truncate truncateSync unwatchFile unlink unlinkSync utimes utimesSync watch watchFile writeFile
	writeFileSync write writeSync writev writevSync Dirent Stats ReadStream WriteStream FileReadStream FileWriteStream Utf8Stream
	_toUnixTimestamp Dir opendir opendirSync`)

// fsModule is fs. What it does not have here needs an engine once it is called.
func (r *jsRun) fsModule() *jsHost {
	if r.fs == nil {
		r.fs = &jsHost{name: "fs", props: NewObj("promises", &jsHost{name: "fs.promises"}), names: append([]string{"F_OK", "R_OK", "W_OK", "X_OK", "constants"}, fsNames...)}
		for _, name := range fsNames {
			r.fs.props.Set(name, notHere("fs."+name))
		}
		for name, call := range map[string]func(c *jsCall) any{
			"existsSync": existsSync, "lstatSync": statSync, "readFileSync": readFileSync, "readdirSync": readdirSync, "statSync": statSync,
		} {
			r.fs.props.Set(name, &jsNative{name: name, partly: true, call: call})
		}
	}
	return r.fs
}

// file returns the path that a function of fs is called with, as it is and as the
// name of a file on this system.
func (c *jsCall) file() (given, abs string) {
	switch v := c.arg(0).(type) {
	case string:
		given = v
	case *jsHost:
		if v.text == nil {
			c.m.unsupported(c.at, "fs."+c.name+"() of this value")
		}
		given = *v.text
		if v.name == urlName {
			given, _ = jsmodule.FilePath(given)
		}
	default:
		e := c.m.mistake(c.at, "fs.%s() needs a path", c.name)
		e.code = "ERR_INVALID_ARG_TYPE"
		panic(e)
	}
	abs, err := jsmodule.Resolve(given)
	if err != nil {
		c.m.reject(c.at, "%v", err)
	}
	return given, filepath.FromSlash(abs)
}

// lookUp reads a file, and tells whether it is a folder in its place. All goes through
// the function that the config itself is read with: watch mode follows what it was
// asked for, and it can hold files that are not on the disk.
func (c *jsCall) lookUp(given, abs string) (data []byte, isFolder bool, err error) {
	if given == "" {
		return nil, false, fs.ErrNotExist
	}
	data, err = c.m.run.readFile(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist) && c.m.run.reader == nil && jsmodule.ReadFile(c.m.run.readFile).IsBaseStyles(abs):
		return []byte(preflightCSS), false, nil
	case errors.Is(err, syscall.EISDIR):
		return nil, true, nil
	case err == nil && strings.HasSuffix(filepath.ToSlash(given), "/"):
		err = syscall.ENOTDIR
	case err != nil && os.IsPathSeparator(abs[len(abs)-1]): // Windows has several errors for a file in this place
		if _, e := c.m.run.readFile(filepath.Clean(abs)); e == nil {
			err = errNoFolder
		}
	}
	return data, false, err
}

var errNoFolder = errors.New("this is no folder")

// mustLookUp is lookUp for a place where something has to be.
func (c *jsCall) mustLookUp(given, abs string) (data []byte, isFolder bool) {
	data, isFolder, err := c.lookUp(given, abs)
	if err == nil {
		return data, isFolder
	}
	e := c.m.mistake(c.at, "fs.%s(): %v", c.name, err)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		e.msg = c.m.mistake(c.at, "fs.%s(): there is no %q", c.name, given).msg
		e.code = "ENOENT"
	case err == errNoFolder, errors.Is(err, syscall.ENOTDIR):
		e.code = "ENOTDIR"
	case errors.Is(err, fs.ErrPermission) && strings.HasPrefix(c.name, "read"):
		e.code = "EACCES"
	default:
		e.final = true
	}
	panic(e)
}

func existsSync(c *jsCall) any {
	if _, ok := c.arg(0).(*jsHost); !ok && !isText(c.arg(0)) {
		return false
	}
	given, abs := c.file()
	_, _, err := c.lookUp(given, abs)
	if errors.Is(err, fs.ErrPermission) { // perhaps only to read it
		_, err = os.Stat(abs)
	}
	return !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) && !errors.Is(err, syscall.ENOTDIR)
}

// readFileSync only gives the text of files that a stylesheet shows anyway. A config or
// a plugin with bad intentions could else take the keys in your home folder, and hide
// them in the stylesheet that you publish.
func readFileSync(c *jsCall) any {
	given, abs := c.file()
	encoding := c.arg(1)
	if o, ok := encoding.(*Obj); ok {
		if flag := c.m.property(o, "flag", c.at); flag != nil && flag != "r" {
			c.m.unsupported(c.at, "fs.readFileSync() with this flag")
		}
		encoding = c.m.property(o, "encoding", c.at)
	}
	data, isFolder := c.mustLookUp(given, abs)
	if isFolder {
		e := c.m.mistake(c.at, "fs.readFileSync(): %s is a folder", given)
		e.code = "EISDIR"
		panic(e)
	}
	switch real := strings.ToLower(jsmodule.RealPath(abs)); { // a link does not change what a file is
	case filepath.Ext(real) != ".json" && filepath.Ext(real) != ".svg" && !filekind.IsStylesheet(real):
		c.m.unsupported(c.at, given+", which is neither JSON nor SVG nor a stylesheet,")
	case !utf8.Valid(data):
		c.m.unsupported(c.at, given+", which is not in UTF-8,")
	}
	c.m.run.steps += len(data) / 64 // as for a text that the config makes, which can't be as long
	c.m.run.count(c.m, c.at)
	return c.decode(string(data), encoding)
}

// decode is what an encoding makes of the bytes of a text: a Buffer without one.
func (c *jsCall) decode(text string, encoding any) any {
	if isNullish(encoding) {
		return newBuffer(text)
	}
	name, _ := encoding.(string)
	switch strings.ToLower(name) {
	case "utf8", "utf-8":
		return text
	case "base64":
		c.m.grow(c.at, len(text), 2*len(text))
		return base64.StdEncoding.EncodeToString([]byte(text))
	}
	c.m.unsupported(c.at, "this encoding of a text")
	return nil
}

const bufferName = "a Buffer"

// newBuffer makes a Buffer with the bytes of a text.
func newBuffer(text string) *jsHost {
	return &jsHost{name: bufferName, text: &text, props: NewObj("length", float64(len(text))), methods: func(name string) func(c *jsCall) any {
		if name != "toString" {
			return nil
		}
		return func(c *jsCall) any {
			if len(c.args) > 1 {
				c.m.unsupported(c.at, "a part of a Buffer")
			}
			encoding := c.arg(0)
			if encoding == nil {
				encoding = "utf8"
			}
			return c.decode(text, encoding)
		}
	}}
}

// statSync tells what is in a place. lstatSync does not follow a link.
func statSync(c *jsCall) any {
	given, abs := c.file()
	if o, ok := c.arg(1).(*Obj); ok && c.m.property(o, "throwIfNoEntry", c.at) == false && existsSync(c) == false {
		return nil
	}
	isLink := false
	if c.name == "lstatSync" {
		info, err := os.Lstat(abs)
		isLink = err == nil && info.Mode()&fs.ModeSymlink != 0
	}
	isFolder := false
	if !isLink {
		_, isFolder = c.mustLookUp(given, abs)
	}
	return &jsHost{name: "the stats", methods: kindMethods(!isLink && !isFolder, isFolder, isLink)}
}

// kindMethods are the functions that tell files from folders.
func kindMethods(isFile, isFolder, isLink bool) jsMethods {
	is := map[string]bool{"isFile": isFile, "isDirectory": isFolder, "isSymbolicLink": isLink}
	return func(name string) func(c *jsCall) any {
		v, ok := is[name]
		if !ok {
			return nil
		}
		return func(c *jsCall) any { return v }
	}
}

func readdirSync(c *jsCall) any {
	given, abs := c.file()
	kinds := false
	if o, ok := c.arg(1).(*Obj); ok {
		if truthy(c.m.property(o, "recursive", c.at)) || !isNullish(c.m.property(o, "encoding", c.at)) {
			c.m.unsupported(c.at, "fs.readdirSync() with these options")
		}
		kinds = truthy(c.m.property(o, "withFileTypes", c.at))
	} else if encoding, ok := c.arg(1).(string); ok && encoding != "utf8" && encoding != "utf-8" {
		c.m.unsupported(c.at, "fs.readdirSync() with this encoding")
	}
	// The slash at the end says that it is about the names in the folder: see deps.read
	// in go4wind.
	_, isFolder := c.mustLookUp(given, abs+string(filepath.Separator))
	if !isFolder {
		c.m.unsupported(c.at, "the names in "+given)
	}
	entries, err := readDir(abs)
	if err != nil {
		c.m.reject(c.at, "%v", err)
	}
	list := &jsList{}
	for _, e := range entries {
		name := e.Name()
		if !utf8.ValidString(name) {
			c.m.unsupported(c.at, "a file name that is not in UTF-8")
		}
		if !kinds {
			list.items = append(list.items, name)
			continue
		}
		list.items = append(list.items, &jsHost{name: "the entry of a folder", props: NewObj("name", name),
			methods: kindMethods(e.Type().IsRegular(), e.IsDir(), e.Type()&fs.ModeSymlink != 0)})
	}
	c.m.grow(c.at, len(list.items), entrySize*len(list.items))
	return list
}

// readDir lists a folder in Node's order: that is os.ReadDir's, but on Windows the one
// of the file system.
func readDir(dir string) ([]fs.DirEntry, error) {
	if runtime.GOOS != "windows" {
		return os.ReadDir(dir)
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}
