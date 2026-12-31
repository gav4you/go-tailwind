package go4wind

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/lsp"
)

// This file tells an editor the problems in its documents, and has their repairs.

const (
	// lookPause is how long nobody has to write anything before a document is looked at, and
	// lookPauseInSheet the same for a stylesheet, where a build has to tell the mistakes.
	lookPause        = 150 * time.Millisecond
	lookPauseInSheet = 600 * time.Millisecond
	// savePause is how long to wait for more files before a project is read again.
	savePause = 2 * time.Second
)

// Tests on a slow computer need more time.
var (
	// stillWriting is for how long a class at the cursor can be one that isn't finished.
	stillWriting = 1500 * time.Millisecond
	// longestWait is how long an editor waits for repairs. It asks for them while it saves.
	longestWait = 3 * time.Second
)

// lookSoon looks for problems in a document after a while, unless there is something new in it
// until then.
func (s *editorServer) lookSoon(d *editorDoc, after time.Duration) {
	if d.timer != nil {
		d.timer.Stop()
	}
	text := d.text
	d.timer = time.AfterFunc(after, func() {
		s.do(func() {
			if s.docs[d.uri] == d && d.text == text {
				s.look(d)
			}
		})
	})
}

// look has the finder look for problems in a document.
func (s *editorServer) look(d *editorDoc) {
	if d.timer != nil {
		d.timer.Stop()
	}
	d.sheets = nil
	j := &toLook{doc: d, project: s.projectOf(d), text: d.text.Content, settings: s.settings.forDocs, severities: s.settings.Tailwind.Lint, root: cmp.Or(s.settings.Tailwind.RootFontSize, 16)}
	if j.project == nil {
		s.finder.drop(d)
		s.found(j, nil)
		return
	}
	parsed := s.document(d)
	j.o, j.file, j.name, j.isFirst = j.project.o, d.file, parsed.Name, d.looked == nil
	if j.isUnchecked = !s.settings.Tailwind.Validate; j.isUnchecked {
		s.found(j, nil)
		s.finder.want(j)
		return
	}
	j.lookInside(parsed, j.project.system)
	if filekind.IsStylesheet(j.name) && d.file != "" && !isPreprocessed(d.file) && j.project.sheets[realFile(d.file)] {
		d.sheets = s.openSheets()
		j.unsaved = d.sheets
	}
	s.finder.want(j)
	s.lookAtSheetsWith(d)
}

// openSheets returns the texts of the stylesheets that are open, by their real paths.
func (s *editorServer) openSheets() map[string]string {
	texts := map[string]string{}
	for _, d := range s.docs {
		if d.isSheet() {
			texts[realFile(d.file)] = d.text.Content
		}
	}
	return texts
}

// lookAtSheetsWith looks again at the stylesheets that are built together with this one, if it is
// another one now. What somebody writes in the one can be a mistake in the other, also before it
// is saved.
func (s *editorServer) lookAtSheetsWith(d *editorDoc) {
	if !d.isSheet() {
		return
	}
	texts, file := s.openSheets(), realFile(d.file)
	for _, other := range s.docs {
		if other.sheets != nil && (other.project == d.project || other.project.sheets[file]) && !maps.Equal(other.sheets, texts) {
			s.lookSoon(other, 0)
		}
	}
}

// isCurrent reports whether a look is at a document as it is, in the project that it is in now
// and with the settings. If not, there will be another one.
func (s *editorServer) isCurrent(j *toLook) bool {
	d := j.doc
	return s.docs[d.uri] == d && d.text.Content == j.text && d.project == j.project && j.settings == s.settings.forDocs
}

// foundSome takes the first problems of a look that takes longer.
func (s *editorServer) foundSome(j *toLook, problems []intellisense.Problem) {
	d := j.doc
	if !s.isCurrent(j) {
		return
	}
	d.problems = slices.DeleteFunc(slices.Concat(j.sure, problems), func(p intellisense.Problem) bool { return s.severity(p.Code) == 0 })
	slices.SortStableFunc(d.problems, func(a, b intellisense.Problem) int { return cmp.Or(a.Start-b.Start, a.End-b.End) })
	s.publish(d)
}

// found takes what the finder has found in a document.
func (s *editorServer) found(j *toLook, problems []intellisense.Problem) {
	s.foundSome(j, problems)
	d := j.doc
	if !s.isCurrent(j) {
		return
	}
	d.looked = d.text
	waiting := d.waiting
	d.waiting = nil
	for _, then := range waiting {
		then()
	}
}

// publish tells the editor the problems in a document.
func (s *editorServer) publish(d *editorDoc) {
	p := lsp.PublishDiagnosticsParams{URI: d.uri, Version: d.version, Diagnostics: []lsp.Diagnostic{}}
	held := time.Duration(0)
	for _, problem := range d.problems {
		if left := stillWriting - time.Since(d.edited); left > 0 && isUnfinished(problem, d.editedAt) {
			held = max(held, left)
			continue
		}
		p.Diagnostics = append(p.Diagnostics, s.diagnostic(d, problem))
	}
	if !reflect.DeepEqual(p, d.told) {
		s.tell("textDocument/publishDiagnostics", p)
		d.told = p
	}
	if held > 0 {
		text := d.text
		d.timer = time.AfterFunc(held, func() {
			s.do(func() {
				if s.docs[d.uri] == d && d.text == text && d.looked == text {
					s.publish(d)
				}
			})
		})
	}
}

// isUnfinished reports whether a problem can be about something that somebody is still
// writing, at the place of the last change.
func isUnfinished(p intellisense.Problem, at int) bool {
	switch p.Code {
	case noEffect, shorterClass, classNameRule:
		return false
	}
	return p.Start <= at && at <= p.End+1
}

// severities are those of the rules that stop a build, and of one that is a matter of taste.
// All others warn.
var severities = map[string]string{
	fewerClasses: "hint", buildError: "error", unknownApplied: "error", "invalidScreen": "error", "invalidVariant": "error", "invalidConfigPath": "error",
	"invalidTailwindDirective": "error", "invalidSourceDirective": "error",
}

// severity returns the number of the protocol for how bad a problem is: 1 for an error, 2 for a
// warning, 3 for an information, 4 for a hint and 0 for one that nobody wants to know.
func (s *editorServer) severity(code string) int {
	switch cmp.Or(s.settings.Tailwind.Lint[code], severities[code]) {
	case "ignore", "off":
		return 0
	case "error":
		return 1
	case "info", "information":
		return 3
	case "hint":
		return 4
	}
	return 2
}

func (s *editorServer) diagnostic(d *editorDoc, p intellisense.Problem) lsp.Diagnostic {
	out := lsp.Diagnostic{Range: d.text.Range(p.Start, p.End), Severity: s.severity(p.Code), Code: p.Code, Source: "go4wind", Message: p.Message}
	if p.HasNoEffect {
		out.Tags = append(out.Tags, 1)
	}
	if p.IsOld {
		out.Tags = append(out.Tags, 2)
	}
	if s.client.TextDocument.PublishDiagnostics.RelatedInformation {
		for _, note := range p.Related {
			out.Related = append(out.Related, lsp.Related{Location: lsp.Location{URI: d.uri, Range: d.text.Range(note.Start, note.End)}, Message: note.Message})
		}
	}
	return out
}

// ---- projects ----

// reloaded is called when a project was loaded again.
func (s *editorServer) reloaded(p *editorProject) {
	s.finder.changed(p, 0)
	s.lookAtAllOf(p)
	s.otherColors()
}

// lookAtAllOf looks for problems in all documents of a project again, and in those that can be in
// another one now.
func (s *editorServer) lookAtAllOf(p *editorProject) {
	for _, d := range s.docs {
		if d.project == p || d.searches != s.searches {
			s.lookSoon(d, 0)
		}
	}
}

// wasBuilt is called when the finder has read the files of a project. own are the classes that
// these have rules for, see ownClasses.ruled. A mistake in a file that is not open is shown
// there, because it stops all builds.
func (s *editorServer) wasBuilt(p *editorProject, own map[string]string, err error) {
	isNew := !maps.Equal(p.own, own)
	if p.own = own; p.system != nil {
		p.system.SetOwn(own)
	}
	if isNew {
		s.otherColors()
	}
	was := p.wrong
	p.wrong = ""
	if err != nil {
		m := mistakeIn(err, p.o)
		if m.file == "" {
			m.file, m.line, m.column = cmp.Or(p.o.Input, p.o.ConfigPath), 1, 1
		}
		if uri := lsp.URIOf(m.file); m.file == "" {
			s.reportOnce(err)
		} else if s.docs[uri] == nil && s.severity(buildError) != 0 {
			p.wrong = uri
			raw, _ := os.ReadFile(m.file)
			text := lsp.NewText(string(raw), s.inBytes)
			s.tell("textDocument/publishDiagnostics", lsp.PublishDiagnosticsParams{URI: uri, Diagnostics: []lsp.Diagnostic{{
				Range: text.Range(m.placeIn(text.Content)), Severity: s.severity(buildError), Code: buildError, Source: "go4wind", Message: m.what,
			}}})
		}
	}
	if was != "" && was != p.wrong && s.docs[was] == nil {
		s.tell("textDocument/publishDiagnostics", lsp.PublishDiagnosticsParams{URI: was, Diagnostics: []lsp.Diagnostic{}})
	}
}

// ---- repairs ----

// The kinds of the repairs. An editor can make those that start with "source" when it saves a
// file.
const (
	quickFix  = "quickfix"
	fixAll    = "source.fixAll.go4wind"
	sortOne   = "refactor.rewrite.sortClasses"
	sortAll   = "source.sortClasses.go4wind"
	manyTimes = 2 // from how many repairs of a rule on there is one for all of them
)

var actionKinds = []string{quickFix, fixAll, sortOne, sortAll}

// actions returns the repairs for a part of a document. It waits until the document was looked
// at.
func (s *editorServer) actions(p lsp.CodeActionParams) (any, error) {
	d := s.docs[p.TextDocument.URI]
	if d == nil || !s.settings.Tailwind.CodeActions {
		return []lsp.CodeAction{}, nil
	}
	if d.looked == d.text || !s.settings.Tailwind.Validate {
		return s.actionsIn(d, p), nil
	}
	s.look(d)
	if d.looked == d.text {
		return s.actionsIn(d, p), nil
	}
	return later(func(answer func(any, error)) {
		var timer *time.Timer
		isDone := false
		finish := func() {
			if !isDone {
				isDone = true
				timer.Stop()
				answer(s.actionsIn(d, p), nil)
			}
		}
		timer = time.AfterFunc(longestWait, func() { s.do(finish) })
		d.waiting = append(d.waiting, finish)
	}), nil
}

func (s *editorServer) actionsIn(d *editorDoc, p lsp.CodeActionParams) []lsp.CodeAction {
	actions := []lsp.CodeAction{}
	// An editor asks for "quickfix" or for "source", which stands for all that start with it
	wants := func(kind string) bool {
		if len(p.Context.Only) == 0 { // for a menu, not for all of the document
			return !strings.HasPrefix(kind, "source.")
		}
		return slices.ContainsFunc(p.Context.Only, func(only string) bool { return only == kind || strings.HasPrefix(kind, only+".") })
	}
	add := func(title, kind string, edits []intellisense.Edit) *lsp.CodeAction {
		a := lsp.CodeAction{Title: title, Kind: kind, Edit: &lsp.WorkspaceEdit{Changes: map[string][]lsp.TextEdit{d.uri: d.textEdits(edits)}}}
		actions = append(actions, a)
		return &actions[len(actions)-1]
	}
	problems := d.problems
	if d.looked != d.text {
		problems = nil
	}
	start, end := d.text.Offset(p.Range.Start), d.text.Offset(p.Range.End)
	isHere := func(from, to int) bool { return from <= end && start <= to }
	if wants(quickFix) {
		codes := map[string]bool{}
		for _, problem := range problems {
			if !isHere(problem.Start, problem.End) {
				continue
			}
			for i, repair := range problem.Repairs {
				a := add(repair.Title, quickFix, repair.Edits)
				a.IsPreferred, a.Diagnostics = i == 0, []lsp.Diagnostic{s.diagnostic(d, problem)}
				codes[problem.Code] = codes[problem.Code] || repair.IsSafe
			}
		}
		for _, code := range slices.Sorted(maps.Keys(codes)) {
			if edits, n := allRepairs(problems, code); codes[code] && n >= manyTimes {
				add("Repair all of this kind in the file ("+code+")", quickFix, edits)
			}
		}
	}
	if wants(fixAll) {
		plain := slices.DeleteFunc(slices.Clone(problems), func(p intellisense.Problem) bool { return s.severity(p.Code) > 2 })
		if edits, n := allRepairs(plain, ""); n > 0 {
			add("Repair all that is safe to repair", fixAll, edits)
		}
	}
	if wants(sortOne) || wants(sortAll) {
		if lists := s.unsorted(d); len(lists) > 0 {
			var all []intellisense.Edit
			for _, l := range lists {
				one := []intellisense.Edit{{Start: l.start, End: l.end, Text: l.text}}
				if l.space.end > 0 {
					one = []intellisense.Edit{{Start: l.space.start, End: l.space.end, Text: l.space.text}, one[0]}
				}
				all = append(all, one...)
				if !wants(sortOne) || !isHere(l.start, l.end) {
					continue
				}
				if slices.Equal(l.names, l.sorted) {
					add("Wrap the class names", sortOne, one)
				} else {
					add("Sort the class names", sortOne, one)
				}
			}
			if wants(sortAll) && s.eo.Sort.Wrap > 0 {
				add("Sort and wrap all class names", sortAll, all)
			} else if wants(sortAll) {
				add("Sort all class names", sortAll, all)
			}
		}
	}
	return actions
}

// allRepairs returns the repairs of all problems of a rule that are safe, or of all rules for
// "", and how many they are.
func allRepairs(problems []intellisense.Problem, code string) (edits []intellisense.Edit, n int) {
	end := 0
	for _, p := range problems {
		if len(p.Repairs) == 0 || !p.Repairs[0].IsSafe || code != "" && p.Code != code {
			continue
		}
		if r := p.Repairs[0]; r.Edits[0].Start >= end { // not in one that is repaired already
			edits, n = append(edits, r.Edits...), n+1
			end = r.Edits[len(r.Edits)-1].End
		}
	}
	return edits, n
}

func (d *editorDoc) textEdits(edits []intellisense.Edit) []lsp.TextEdit {
	out := make([]lsp.TextEdit, len(edits))
	for i, e := range edits {
		out[i] = lsp.TextEdit{Range: d.text.Range(e.Start, e.End), NewText: e.Text}
	}
	return out
}

// outOfOrder is what is out of order in a text. Many editors ask for repairs each time that the
// cursor moves.
type outOfOrder struct {
	text  *lsp.Text
	by    *Sorter
	lists []sorting
}

// unsorted returns the lists of class names in a document that are not in order, but for those
// whose order matters.
func (s *editorServer) unsorted(d *editorDoc) []sorting {
	p := s.projectOf(d)
	if p == nil || p.sorter == nil {
		return nil
	}
	if d.unsorted.text != d.text || d.unsorted.by != p.sorter {
		d.unsorted = outOfOrder{text: d.text, by: p.sorter}
		p.sorter.Wrap = s.eo.Sort.Wrap
		if name := s.document(d).Name; isWritten(name, []byte(d.text.Content)) {
			var err error
			d.unsorted.lists, err = p.sorter.lists(filepath.ToSlash(name), d.text.Content)
			s.reportOnce(err)
		}
	}
	return d.unsorted.lists
}
