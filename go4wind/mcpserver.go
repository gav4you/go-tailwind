package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lsp"
	"github.com/gav4you/go4wind/internal/mcp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// MCPServer answers AI assistants that speak the Model Context Protocol, until in ends. The
// command go4wind has it as mcp.
//
// An assistant can ask what class names do in the project, which ones do the same as some CSS or
// have certain words in them, what the project's theme has besides Tailwind's own, and what is
// wrong in files. The server only reads, and only the files in the folder of the project.
//
// That is the Dir in o or, without one, what the assistant has open or the current folder. The
// projects in it are found as [LanguageServer] finds them. The other options of o and those of co
// are for all of them. co has no Files here.
func MCPServer(o Options, co CheckOptions, in io.Reader, out io.Writer) error {
	return newMCPServer(o, co).run(in, out)
}

// mcpServer is a server for assistants. It answers one question after the other.
type mcpServer struct {
	projectSearch
	co      CheckOptions
	checked map[*editorProject]*checkedProject
	used    map[*editorProject]*usage
	isFixed bool     // nothing but the options says which folder there is
	refused []string // folders that are too large to look for projects in
	notes   []string // that the next answer has
}

func newMCPServer(o Options, co CheckOptions) *mcpServer {
	s := &mcpServer{projectSearch: newProjectSearch(o), co: co, checked: map[*editorProject]*checkedProject{}, used: map[*editorProject]*usage{}}
	s.isFixed = o.Dir != "" || o.isPinned()
	s.report = func(what any) { s.notes = append(s.notes, s.said(what)) }
	s.onSearch = func() {
		all := s.allProjects()
		maps.DeleteFunc(s.checked, func(p *editorProject, _ *checkedProject) bool { return !slices.Contains(all, p) })
		maps.DeleteFunc(s.used, func(p *editorProject, _ *usage) bool { return !slices.Contains(all, p) })
	}
	s.onLoad = func(p *editorProject) {
		if p.err == nil {
			p.system.Sheet = p.b.withoutPages
			p.system.Used = func(name string) int {
				if u := s.used[p]; u != nil {
					return u.counts[name]
				}
				return 0
			}
		}
	}
	s.use(cmp.Or(o.Dir, "."))
	return s
}

// withoutPages returns the stylesheet of a build that finds no classes in pages. Tailwind 3 has
// rules for a class that is written in the stylesheet, such as .dark with the colors of a theme,
// only if it finds the class, so that these are given to it.
func (b *Builder) withoutPages() (css string) {
	guard(func() (err error) {
		if b.version == 4 {
			css, err = b.compiled().Build(nil)
			return err
		}
		texts := []string{b.css}
		for file := range b.input {
			text, _ := jsmodule.FromDisk(file)
			texts = append(texts, string(text))
		}
		var classes []string
		for _, text := range texts {
			for _, m := range inSelectorRe.FindAllStringSubmatch(cssCommentRe.ReplaceAllString(text, ""), -1) {
				classes = append(classes, m[1])
			}
		}
		slices.Sort(classes)
		css, err = b.inputWith(slices.Compact(classes))
		return err
	})
	return css
}

var inSelectorRe = lazyregexp.New(`\.([a-zA-Z_][\w-]*)`)

func (s *mcpServer) run(in io.Reader, out io.Writer) error {
	server := &mcp.Server{Name: "go4wind", Version: moduleVersion(), Instructions: s.instructions, Tools: s.tools()}
	if !s.isFixed {
		server.Folders = s.open
	}
	return server.Serve(in, out)
}

// moduleVersion returns the version of go4wind in this program.
func moduleVersion() string {
	const module = "github.com/gav4you/go4wind"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
			if m.Path == module && m.Version != "" {
				return m.Version
			}
		}
	}
	return "(devel)"
}

// nameOf returns the name of a file that an assistant can use. With several folders that is the
// whole path, because two can have a file with the same name.
func (s *mcpServer) nameOf(file string) string {
	if len(s.folders) > 1 {
		return filepath.ToSlash(file)
	}
	return s.projectSearch.nameOf(file)
}

// said returns an error with such names.
func (s *mcpServer) said(what any) string {
	text := strings.TrimSpace(strings.TrimPrefix(fmt.Sprint(what), "go4wind: "))
	for _, folder := range s.folders {
		for _, folder := range []string{folder, realFile(folder)} {
			folder += string(filepath.Separator)
			parts := strings.Split(text, folder)
			for i, part := range parts[1:] {
				end := strings.IndexAny(part, ":,;'`\") \t\n")
				if end < 0 {
					end = len(part)
				}
				name := part[:end]
				if len(s.folders) > 1 {
					name = folder + name
				}
				parts[i+1] = filepath.ToSlash(name) + part[end:]
			}
			text = strings.Join(parts, "")
		}
	}
	return text
}

// ---- folders ----

// open takes the folders that an assistant has open.
func (s *mcpServer) open(uris []string) {
	var folders []string
	for _, uri := range uris {
		if folder := lsp.FileOf(uri); folder != "" {
			folders = append(folders, folder)
		}
	}
	if len(folders) > 0 {
		s.folders, s.refused, s.searched = nil, nil, time.Time{}
		s.use(folders...)
	}
}

// use looks for projects in these folders. The one that all of somebody's files are in is not one
// of them, and neither is that of the whole computer.
func (s *mcpServer) use(folders ...string) {
	home, _ := os.UserHomeDir()
	for _, folder := range folders {
		if abs, err := filepath.Abs(folder); err == nil {
			folder = abs
		}
		if real := realFile(folder); !s.isFixed && (real == filepath.Dir(real) || home != "" && real == realFile(home)) {
			s.refused = append(s.refused, folder)
			continue
		}
		s.addFolder(folder)
	}
}

// find looks for the projects, unless that was done a short while ago.
func (s *mcpServer) find() error {
	if s.searched.IsZero() || time.Since(s.searched) > s.searchPause {
		s.findProjects()
	}
	for _, names := range [][]string{rootNames, rootNames[:1]} { // the assistant can work in a part of the project
		if len(s.projects) == 0 && !s.isFixed && len(s.folders) == 1 {
			above := folderAbove(s.folders[0], "", names)
			if n := len(s.folders); above != "" {
				if s.use(above); len(s.folders) > n {
					s.folders = s.folders[n:]
					s.findProjects()
				}
			}
		}
	}
	if len(s.projects) > 0 {
		return nil
	}
	start := "Start go4wind mcp in the folder of the project, or with the option -cwd and that folder"
	if len(s.folders) == 0 {
		return fmt.Errorf("go4wind does not look for projects in %s, because all that somebody has can be there. %s", strings.Join(s.refused, " or "), start)
	}
	return fmt.Errorf("%w: no stylesheet in %s loads Tailwind CSS, as with @import \"tailwindcss\", and there is no tailwind.config.js. %s, if it is another one", errNoProject, strings.Join(s.folders, " or "), start)
}

var errNoProject = errors.New("there is no project")

// fileIn returns the path of a file that an assistant names: from the folder of the project, or in
// full. Only what is in one of the folders can be asked for.
func (s *mcpServer) fileIn(name string) (string, error) {
	path := lsp.FileOf(name)
	if path == "" {
		path = filepath.FromSlash(name)
	}
	outside := ""
	for _, folder := range s.folders {
		file := path
		if !filepath.IsAbs(file) {
			file = filepath.Join(folder, file)
		}
		if !isInFolder(realFile(file), realFile(folder)) {
			outside = folder
			continue
		}
		if _, err := os.Stat(file); err == nil {
			return file, nil
		}
	}
	switch {
	case outside != "":
		return "", fmt.Errorf("%s is not in %s, and go4wind only looks at what is there", name, outside)
	case strings.Contains(name, "*"):
		return "", fmt.Errorf("%s is a pattern: name files or folders", name)
	}
	return "", fmt.Errorf("there is no %s in %s", name, strings.Join(s.folders, " or "))
}

// ---- projects ----

// project returns the project that a question is about: that of a file, or the only one. With
// several, about says which one it is.
func (s *mcpServer) project(file string) (p *editorProject, about string, err error) {
	if err := s.find(); err != nil {
		return nil, "", err
	}
	if file != "" {
		path, err := s.fileIn(file)
		if err != nil {
			return nil, "", err
		}
		if p, err = s.projectAt(path); err != nil {
			return nil, "", err
		}
	} else {
		p = s.main()
	}
	if p.system == nil {
		return nil, "", fmt.Errorf("go4wind can't load %s: %s", s.nameOf(p.main()), s.said(p.err))
	}
	if n := len(s.projects); n > 1 {
		about = "For " + s.nameOf(p.main())
		if file == "" {
			var others []string
			for _, other := range s.projects {
				if other != p && len(others) < 10 {
					name := s.nameOf(other.main())
					if other.err != nil {
						name += " (which go4wind can't load)"
					}
					others = append(others, name)
				}
			}
			verb := "are"
			if n == 2 {
				verb = "is"
			}
			about += ". There " + verb + " also " + strings.Join(others, ", ")
			if more := n - 1 - len(others); more > 0 {
				about += fmt.Sprintf(" and %d more", more)
			}
			about += ": name a file to ask about its project"
		}
		about += ".\n\n"
	}
	if p.err != nil {
		about += "There is a mistake in the project now, so this is from before it: " + s.said(p.err) + "\n\n"
	}
	return p, about, nil
}

// projectAt returns the project that a file is in.
func (s *mcpServer) projectAt(path string) (*editorProject, error) {
	p := s.projectOf(&editorDoc{file: path, text: lsp.NewText("", false)})
	if p == nil {
		return nil, fmt.Errorf("%s belongs to no project with Tailwind CSS", s.nameOf(path))
	}
	return p, nil
}

// main returns the project whose files are nearest to the folder, which most likely is not an
// example or a test. One that go4wind can't load only is it if there is no other.
func (s *mcpServer) main() *editorProject {
	far := func(p *editorProject) int { return strings.Count(s.projectSearch.nameOf(p.main()), "/") }
	nearest := slices.SortedFunc(slices.Values(s.projects), func(a, b *editorProject) int {
		return cmp.Or(far(a)-far(b), cmp.Compare(a.main(), b.main()))
	})
	for _, p := range nearest {
		if s.load(p); p.err == nil {
			return p
		}
	}
	return nearest[0]
}

// checkedOf returns what it takes to check the files of a project. The files are read again if that
// was longer ago, because the assistant and others change them meanwhile.
func (s *mcpServer) checkedOf(p *editorProject, longest time.Duration) *checkedProject {
	c := s.checked[p]
	if c == nil {
		c = &checkedProject{o: p.o, isOwn: p.isOwn}
		s.checked[p] = c
	}
	if c.b == nil || time.Since(c.loaded) > longest {
		c.load(s.co)
		if c.c != nil && p.system != nil {
			p.own = c.c.missing.own.ruled
			p.system.SetOwn(p.own)
		}
	}
	return c
}

// countUsed finds out which classes the pages of a project have.
func (s *mcpServer) countUsed(p *editorProject) {
	u := s.used[p]
	if u == nil {
		u = &usage{}
		s.used[p] = u
	}
	if u.system != p.system || time.Since(u.read) > 30*time.Second {
		u.update(p.system, s.checkedOf(p, 30*time.Second).files)
	}
}

// ---- what an assistant knows from the start ----

const mcpInstructions = `go4wind knows the Tailwind CSS of this project: the version, the theme, the plugins and the project's own classes. It works without Node.
- Before you write class names that the project may not have, or for a value in a design, ask find_classes, with CSS such as "padding: 18px; color: #ff3e00" or with words. It answers with the project's own names, and says when there is none.
- explain_classes says what class names do here, which do not exist, and which have no effect together.
- show_theme lists the colors, sizes, breakpoints, variants and classes that the project has besides Tailwind's own.
- After you have changed templates, components or stylesheets, call check_files with their names, and correct what it reports.
- How go4wind is set up and run is in its documentation, which "go4wind docs" prints, or "go tool go4wind docs" where go.mod has it as a tool.
`

// instructions returns them, with the names that the project has. If the assistant will say which
// folders it has open, that there is no project yet is no news.
func (s *mcpServer) instructions(saysFolders bool) string {
	about := ""
	err := guard(func() error {
		s.longest = longestAtStart
		err := s.find()
		if s.longest = longestSearch; s.wasCut {
			s.searched = time.Time{} // all of it once there is a question
		}
		if err != nil {
			return err
		}
		p := s.main()
		if p.system == nil {
			return p.err
		}
		about = "\nThe project has " + s.sheetOf(p) + ".\n" + p.system.Names()
		if n := len(s.projects); n > 1 {
			about = fmt.Sprintf("\nThe folder has %d projects with Tailwind CSS. Name a file to ask about its project. This is the first one: %s.\n", n, s.sheetOf(p)) + p.system.Names()
		}
		return nil
	})
	s.notes = nil
	if err != nil && !errors.Is(err, errNoProject) && !saysFolders {
		text, _, _ := strings.Cut(s.said(err), "\n")
		about = "\nThis is wrong now: " + shortened(text, shortRule) + "\n"
	}
	if longest := longestInstructions - len(mcpInstructions); len(about) > longest {
		about = about[:strings.LastIndexByte(about[:longest], '\n')+1] + "…\n"
	}
	return mcpInstructions + about
}

// longestInstructions is how many characters they can have. Claude Code cuts them after 4,096.
const longestInstructions = 4_000

// longestAtStart is how long the server looks for projects before it says anything, because the
// assistant waits for it.
var longestAtStart = 2 * time.Second

// sheetOf says which Tailwind a project has, and from which files.
func (s *mcpServer) sheetOf(p *editorProject) string {
	version := tailwind4.Version
	if p.system.Version == 3 {
		version = tailwind.Version
	}
	var files []string
	config := p.o.ConfigPath
	if p.system.Version == 3 && config == "" && p.b.cfg != nil {
		config = p.b.o.ConfigPath
	}
	for _, file := range []string{p.o.Input, config} {
		if file != "" {
			files = append(files, s.nameOf(file))
		}
	}
	text := "Tailwind CSS " + version
	if len(files) > 0 {
		text += " with " + strings.Join(files, " and ")
	}
	if prefix := p.system.Prefix; prefix != "" {
		text += ", and class names start with " + prefix + ", as in " + prefix + "flex"
	}
	return text
}
