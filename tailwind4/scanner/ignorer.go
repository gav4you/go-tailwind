package scanner

import (
	"path/filepath"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// An Ignorer tells which files git leaves out of a repository, because a .gitignore file or
// .git/info/exclude says so. It is for programs that change files: what git leaves out is made
// by other programs or belongs to them. It must not be used by more than one goroutine at a
// time.
//
// Tailwind itself also passes over some folders that git has. An Ignorer knows nothing of that.
type Ignorer struct {
	// Root is the folder of the repository without links. Outside of a repository it is the
	// folder that NewIgnorer was called with.
	Root string
	// InRepository says that there is a repository.
	InRepository bool

	walk    *walk
	folders map[string]ignoredFolder
}

type ignoredFolder struct {
	ignored bool
	files   ignoreFiles // those that count in it
}

// NewIgnorer returns the one for the repository that a folder is in.
func NewIgnorer(folder string) (*Ignorer, error) {
	real, err := resolve(folder)
	if err != nil {
		return nil, err
	}
	i := &Ignorer{Root: real, walk: &walk{rulesIn: rulesOnce(jsmodule.FromDisk)}, folders: map[string]ignoredFolder{}}
	for path := range upwards(real) {
		if exists(filepath.Join(path, ".git")) {
			i.Root, i.InRepository = path, true
			break
		}
	}
	i.walk.inRepository = i.InRepository
	return i, nil
}

// Has reports whether a file or folder is in the repository, or in its .git folder. The path
// must be a whole one without links.
func (i *Ignorer) Has(path string) bool { return isIn(path, i.Root) }

// Ignores reports whether git leaves out a file or folder. It is false for what is not in the
// repository. The path must be a whole one without links.
func (i *Ignorer) Ignores(path string, isFolder bool) bool {
	if !i.Has(path) || path == i.Root {
		return false
	}
	above := i.folder(filepath.Dir(path))
	return above.ignored || above.files.ignoredByGit(path, isFolder)
}

func (i *Ignorer) folder(path string) ignoredFolder {
	f, ok := i.folders[path]
	if ok {
		return f
	}
	f.files.count = !i.InRepository
	if path != i.Root {
		above := i.folder(filepath.Dir(path))
		f.files = above.files
		f.ignored = above.ignored || above.files.ignoredByGit(path, true)
	}
	if !f.ignored {
		could := func(string) bool { return true }
		f.files = i.walk.enter(f.files, path, could, path, "")
	}
	i.folders[path] = f
	return f
}

// ignoredByGit is ignore without the .ignore files, which are for other programs.
func (f ignoreFiles) ignoredByGit(path string, folder bool) bool {
	f.lists[dotIgnore] = nil
	return f.ignore(path, folder)
}
