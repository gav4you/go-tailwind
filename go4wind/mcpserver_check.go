package go4wind

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lsp"
	"github.com/gav4you/go4wind/internal/mcp"
)

// This file has the question of an assistant about mistakes in files.

func (s *mcpServer) check(a mcp.Arguments) (string, error) {
	before := s.searches
	if err := s.find(); err != nil {
		return "", err
	}
	names := a.List("files")
	isFolder := func(name string) bool {
		path, err := s.fileIn(name)
		return err == nil && slices.ContainsFunc(s.folders, func(folder string) bool { return realFile(path) == realFile(folder) })
	}
	if len(names) == 0 || slices.ContainsFunc(names, isFolder) {
		if s.searches == before { // to find all projects takes less than to check them
			s.findProjects()
		}
		return s.checkAll()
	}
	return s.checkSome(names)
}

// askedFile is a file that an assistant asks about.
type askedFile struct {
	path string
	name string // the file's, or that of the folder that the assistant has named
	isIn bool   // it is in a folder
	// stopped is a project with a mistake, so that nobody knows its files in the folder
	stopped *editorProject
}

// filesOf returns the files that a name stands for. A folder stands for those in it that the
// projects have class names from, and for their stylesheets there.
func (s *mcpServer) filesOf(name string) ([]askedFile, error) {
	path, err := s.fileIn(name)
	if err != nil {
		return nil, err
	}
	s.named(path)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return []askedFile{{path: path, name: s.nameOf(path)}}, err
	}
	folder := realFile(path)
	var projects []*editorProject
	for _, p := range s.projects {
		if isInFolder(realFile(p.main()), folder) {
			s.load(p)
			projects = append(projects, p)
		}
	}
	if p, err := s.projectAt(path); err == nil && !slices.Contains(projects, p) {
		projects = append(projects, p)
	}
	var files []askedFile
	for _, p := range projects {
		c := s.checkedOf(p, true)
		if c.isBefore {
			files = append(files, askedFile{name: s.nameOf(path), stopped: p})
		}
		for _, file := range slices.AppendSeq(c.files, maps.Keys(p.sheets)) {
			file = realFile(file)
			rel, err := filepath.Rel(folder, file)
			if err == nil && filepath.IsLocal(rel) && !slices.ContainsFunc(strings.Split(filepath.ToSlash(rel), "/"), filekind.IsOthers) {
				files = append(files, askedFile{path: file, name: s.nameOf(path), isIn: true})
			}
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("go4wind finds no files with class names in %s", name)
	}
	slices.SortFunc(files, func(a, b askedFile) int { return strings.Compare(a.path, b.path) })
	return slices.Compact(files), nil
}

// saidByCheck are the rules of an editor that go4wind check has too, which knows the whole pages that
// a component is in.
var saidByCheck = map[string]string{
	unknownClass: "ignore", invalidValue: "ignore", forbiddenClass: "ignore", hiddenClass: "ignore", classNameRule: "ignore", needsPlugin: "ignore",
	textNotCut: "ignore", needsMouse: "ignore", noFocus: "ignore", neverSticks: "ignore", smallOnPhones: "ignore", noColorScheme: "ignore", darkBySystem: "ignore", unseenPage: "ignore",
}

// checkSome checks files as go4wind check does. What an editor says about stylesheets is there too, and
// for files that have a name of their own what it says about classes that have no effect next to
// others and about shorter forms.
func (s *mcpServer) checkSome(names []string) (string, error) {
	var files []askedFile
	var wrong []string // why some can't be checked
	for _, name := range names {
		found, err := s.filesOf(name)
		if err != nil {
			wrong = append(wrong, err.Error())
		}
		files = append(files, found...)
	}
	found, shorter := map[string][]Problem{}, map[string][]Problem{} // by file
	pages, stopped := map[*editorProject][]string{}, map[*editorProject][]string{}
	isSaid := map[*editorProject]bool{} // the mistake that stops its builds, at its place
	stop := func(p *editorProject, name string) {
		if !slices.Contains(stopped[p], name) {
			stopped[p] = append(stopped[p], name)
		}
	}
	asked := map[string]string{} // the files by their real paths
	var without []string         // class names
	checked, classes := 0, 0
	for _, f := range files {
		path, name := f.path, f.name
		if f.stopped != nil {
			stop(f.stopped, name)
			continue
		}
		if asked[realFile(path)] != "" {
			continue
		}
		asked[realFile(path)] = path
		text, err := jsmodule.FromDisk(path)
		if err != nil {
			wrong = append(wrong, err.Error())
			continue
		}
		isSheet := filekind.IsStylesheet(path)
		if len(text) > maxSource || !isSheet && filekind.Skip(path, text) {
			if !f.isIn {
				wrong = append(wrong, name+" is data, or a program made it")
			}
			continue
		}
		d := &editorDoc{uri: lsp.URIOf(path), file: path, text: lsp.NewText(string(text), false)}
		p := s.projectOf(d)
		if p == nil {
			wrong = append(wrong, name+" belongs to no project with Tailwind CSS")
			continue
		}
		c := s.checkedOf(p, true)
		if f.isIn && !isSheet {
			if c.isBefore {
				stop(p, name)
			} else {
				pages[p] = append(pages[p], path)
			}
			continue
		}
		j := &toLook{
			doc: d, project: p, o: p.o, file: path, text: d.text.Content, settings: s.settings.forDocs, root: s.settings.Tailwind.RootFontSize,
			severities: saidByCheck,
		}
		parsed := s.document(d)
		j.name = parsed.Name
		j.lookInside(parsed, p.system)
		looks := &c.checkedProject
		if c.isBefore { // the rest is from before the mistake
			looks = &checkedProject{o: c.o, isOwn: c.isOwn, b: c.b, err: c.err}
		}
		problems, errs := looks.look(j, func([]intellisense.Problem) {})
		for _, one := range append(j.sure, problems...) {
			of := found
			if one.Code == shorterClass || one.Code == fewerClasses {
				of = shorter
			}
			line, column := position(j.text, one.Start)
			of[path] = append(of[path], Problem{File: path, Line: line, Column: column, Message: s.said(one.Message)})
		}
		for _, err := range errs {
			s.report(err)
		}
		words := 0
		for _, list := range parsed.Lists() {
			words += len(list.Words)
		}
		if _, isHere := j.mistake(c.err); isHere {
			isSaid[p] = true
		}
		switch {
		case isSheet && isSaid[p]:
		case c.isBefore:
			stop(p, name)
		case isSheet:
			checked, classes = checked+1, classes+words
		case words == 0:
			without = append(without, name)
		default:
			pages[p] = append(pages[p], path)
		}
	}

	var elsewhere mistakes // in other files, or in none
	var remarks []string
	for _, p := range s.allProjects() {
		if c := s.checked[p]; c != nil && c.err != nil && !isSaid[p] && len(stopped[p])+len(pages[p]) > 0 {
			elsewhere.add(saidAt{}, s.said(c.err))
		}
		if len(pages[p]) == 0 {
			continue
		}
		co := s.co
		co.Files = pages[p]
		var known error // it is said already
		res, err := checkLike(s.checked[p].b, p.o, co, &known)
		if err != nil {
			return "", err
		}
		checked, classes = checked+len(res.Files), classes+res.Classes
		remarks = append(remarks, res.Remarks...)
		for _, one := range res.Problems {
			one.Message = s.said(one.Message)
			file := asked[realFile(one.File)]
			if file == "" {
				elsewhere.add(s.placeOf(one), one.Message)
			} else if !slices.ContainsFunc(found[file], func(p Problem) bool { return byPlace(p, one) == 0 && p.Message == one.Message }) {
				found[file] = append(found[file], one)
			}
		}
	}
	list := func(of map[string][]Problem) (all mistakes) {
		for _, f := range files {
			slices.SortStableFunc(of[f.path], byPlace)
			for _, one := range of[f.path] {
				all.add(s.placeOf(one), one.Message)
			}
			delete(of, f.path)
		}
		return all
	}

	var b strings.Builder
	all := append(list(found), elsewhere...)
	if len(all) == 0 && checked > 0 {
		b.WriteString("No mistakes in " + counted(checked, "file") + " with " + counted(classes, "class name") + ".\n")
	}
	all.write(&b, longestAnswer)
	for _, p := range s.allProjects() {
		if names := stopped[p]; len(names) > 0 {
			b.WriteString("The class names in " + strings.Join(names, ", ") + " can only be checked once that is corrected.\n")
		}
	}
	if len(without) > 0 {
		b.WriteString("go4wind finds no class names in " + strings.Join(without, ", ") + ".\n")
	}
	if b.Len() == 0 && len(wrong) > 0 {
		return "", errors.New(strings.Join(wrong, "\n"))
	}
	for _, why := range wrong {
		b.WriteString("Not checked: " + s.said(why) + "\n")
	}
	for _, remark := range remarks {
		b.WriteString("\n" + s.said(remark) + "\n")
	}
	if all := list(shorter); len(all) > 0 {
		b.WriteString("\nThese are no mistakes, but there is a shorter form:\n")
		all.write(&b, longestList)
	}
	return b.String(), nil
}

// saidAt is where a mistake is, as in "index.html" and ":3:7".
type saidAt struct{ file, at string }

func (s *mcpServer) placeOf(p Problem) saidAt {
	is := saidAt{file: s.nameOf(realFile(p.File))}
	if p.Line > 0 {
		is.at = fmt.Sprintf(":%d:%d", p.Line, p.Column)
	}
	return is
}

// mistakes are messages with all places where each of them is to be said. Pages often have the
// same mistake many times.
type mistakes []struct {
	places []saidAt
	text   string
}

func (m *mistakes) add(at saidAt, text string) {
	for i, one := range *m {
		if one.text == text {
			(*m)[i].places = append(one.places, at)
			return
		}
	}
	*m = append(*m, struct {
		places []saidAt
		text   string
	}{[]saidAt{at}, text})
}

// write writes the first of them, one in a line, and says how many others there are. longest is for
// all of them, in bytes.
func (m mistakes) write(b *strings.Builder, longest int) {
	const most = 10 // places
	start := b.Len()
	for i, one := range m {
		if i == mostProblems || b.Len()-start > longest {
			fmt.Fprintf(b, "… and %d more\n", len(m)-i)
			break
		}
		if at := one.places[0]; at.file != "" {
			b.WriteString(at.file + at.at + ": ")
		}
		b.WriteString(one.text)
		if n := len(one.places); n > 1 {
			b.WriteString(" (also at")
			for i, at := range one.places[1:min(n, most+1)] {
				name := at.file + at.at
				if one.places[i].file == at.file {
					name = strings.TrimPrefix(at.at, ":")
				}
				b.WriteString(" " + name)
			}
			if more := n - 1 - most; more > 0 {
				fmt.Fprintf(b, " and %d more", more)
			}
			b.WriteByte(')')
		}
		b.WriteByte('\n')
	}
}

func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// checkAll checks all files of the projects.
func (s *mcpServer) checkAll() (string, error) {
	var b strings.Builder
	const most = 10 // projects
	for i, p := range s.projects {
		if i == most {
			fmt.Fprintf(&b, "\nThere are %d more projects. Name files in them to check these.\n", len(s.projects)-most)
			break
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		if len(s.projects) > 1 {
			b.WriteString("Of " + s.nameOf(p.main()) + ":\n")
		}
		var mistake error
		res, err := checkLike(p.b, p.o, s.co, &mistake)
		if err != nil {
			b.WriteString(s.said(err) + "\nThe class names can only be checked once that is corrected.\n")
			continue
		}
		var found mistakes
		if mistake != nil {
			found.add(saidAt{}, s.said(mistake))
		}
		for _, one := range res.Problems {
			found.add(s.placeOf(one), s.said(one.Message))
		}
		if len(found) == 0 {
			b.WriteString("No mistakes in " + counted(len(res.Files), "file") + " with " + counted(res.Classes, "class name") + ".\n")
		}
		found.write(&b, longestAnswer)
		for _, remark := range res.Remarks {
			b.WriteString("\n" + s.said(remark) + "\n")
		}
	}
	return b.String(), nil
}
