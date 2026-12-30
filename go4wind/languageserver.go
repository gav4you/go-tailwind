package go4wind

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/lsp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// LanguageServer answers an editor that speaks the Language Server Protocol, until in
// ends or the editor says so. The command go4wind has it as lsp.
//
// The editor gets suggestions while somebody writes class names, the CSS of a class under the
// mouse, the colors of classes, and the problems that [Check] finds in a file, with
// repairs. It does all of this for the files that the editor has open, as they are there.
//
// The projects are found in the folders that the editor names: one for each stylesheet that
// loads Tailwind 4, and one for each config for Tailwind 3. With an Input, a ConfigPath or a
// Version in o there is only that one. The other options of o are for all projects, and so
// are those of eo.
func LanguageServer(o Options, eo EditorOptions, in io.Reader, out io.Writer) error {
	return newEditorServer(o, eo, in, out).run()
}

// EditorOptions are those of [LanguageServer].
type EditorOptions struct {
	Check CheckOptions // for the problems, without Files
	Sort  SortOptions  // for sorting class names, without Files

	// Fold is how many characters a list of class names has at least so that the editor can hide
	// it. With 0 it can hide none.
	//
	// Some editors only hide whole lines, so they need lists on several lines. And some then have
	// no other folds in a file, if no other server says what they are.
	Fold int

	// Colors gives the parts of class names colors of their own, as the theme of the editor has
	// them for other code: the variants, the names, the values in brackets, and the classes that
	// the project has without Tailwind. A name that doesn't exist keeps the color of the text.
	Colors bool
}

// editorServer is a language server. One goroutine does all the work, in the order in which
// the messages come. Others only read them, wait, or check a project.
type editorServer struct {
	projectSearch
	eo   EditorOptions
	conn *lsp.Conn
	work chan func() // for the goroutine that does it

	mu      sync.Mutex
	pending map[string]bool // the requests that have no answer yet, and whether they are cancelled

	client   lsp.Client
	inBytes  bool // positions count bytes
	isVSCode bool
	docs     map[string]*editorDoc // by URI

	suggesting *intellisense.System // of the last suggestions
	finder     *problemFinder

	asked    int // our own requests
	answers  map[string]func(json.RawMessage)
	isReady  bool        // after initialize
	isEnding bool        // after shutdown
	waits    *time.Timer // while there are no settings yet
	early    []*lsp.Message
	ended    error
	hasEnded bool

	background sync.WaitGroup
	stop       chan struct{} // closed at the end
}

func newEditorServer(o Options, eo EditorOptions, in io.Reader, out io.Writer) *editorServer {
	s := &editorServer{
		projectSearch: newProjectSearch(o), eo: eo, conn: lsp.NewConn(in, out), work: make(chan func(), 64), pending: map[string]bool{},
		docs: map[string]*editorDoc{}, answers: map[string]func(json.RawMessage){}, stop: make(chan struct{}),
	}
	s.finder = newProblemFinder(s)
	s.report, s.onSearch, s.onLoad = s.log, func() { s.finder.keep(s.allProjects()) }, s.reloaded
	return s
}

// run works until the end of the messages.
func (s *editorServer) run() error {
	defer close(s.stop)
	go s.read()
	s.background.Add(1)
	go func() { defer s.background.Done(); s.finder.run() }()
	for !s.hasEnded {
		(<-s.work)()
	}
	return s.ended
}

// do gives the main goroutine something to do, from another one.
func (s *editorServer) do(work func()) {
	select {
	case s.work <- work:
	case <-s.stop:
	}
}

// read reads the messages.
func (s *editorServer) read() {
	for {
		m, err := s.conn.Read()
		var bad *lsp.Error
		switch {
		case errors.As(err, &bad):
			s.do(func() { s.conn.Write(&lsp.Message{ID: json.RawMessage("null"), Error: bad}) })
		case err != nil:
			if err == io.EOF {
				err = nil
			}
			s.do(func() { s.ended, s.hasEnded = err, true })
			return
		case m.Method == "$/cancelRequest":
			var params struct {
				ID json.RawMessage `json:"id"`
			}
			json.Unmarshal(m.Params, &params)
			s.mu.Lock()
			if _, ok := s.pending[string(params.ID)]; ok {
				s.pending[string(params.ID)] = true
			}
			s.mu.Unlock()
		default:
			if m.Method != "" && m.ID != nil {
				s.mu.Lock()
				s.pending[string(m.ID)] = false
				s.mu.Unlock()
			}
			s.do(func() { s.handle(m) })
		}
	}
}

// handle does what a message asks for.
func (s *editorServer) handle(m *lsp.Message) {
	switch {
	case m.Method == "": // an answer
		if answer := s.answers[string(m.ID)]; answer != nil {
			delete(s.answers, string(m.ID))
			if m.Error == nil {
				answer(m.Result)
			}
		}
		return
	case s.waits != nil && m.Method != "shutdown" && m.Method != "exit":
		s.early = append(s.early, m) // without the settings the answer can be a wrong one
		return
	case m.ID == nil:
		if notice := notices[m.Method]; notice != nil && s.isReady {
			if err := guard(func() error { return notice(s, m.Params) }); err != nil {
				s.log(err)
			}
		} else if m.Method == "exit" {
			s.hasEnded = true
			if !s.isEnding {
				s.ended = errors.New("go4wind: the editor ended the language server without shutdown")
			}
		}
		return
	}

	s.mu.Lock()
	isCancelled := s.pending[string(m.ID)]
	delete(s.pending, string(m.ID))
	s.mu.Unlock()
	answer := &lsp.Message{ID: m.ID}
	request := requests[m.Method]
	switch {
	case isCancelled:
		answer.Error = &lsp.Error{Code: lsp.RequestCancelled, Message: "cancelled"}
	case s.isEnding || s.isReady && m.Method == "initialize":
		answer.Error = &lsp.Error{Code: lsp.InvalidRequest, Message: "too late for " + m.Method}
	case !s.isReady && m.Method != "initialize":
		answer.Error = &lsp.Error{Code: lsp.NotInitialized, Message: "initialize comes first"}
	case request == nil:
		answer.Error = &lsp.Error{Code: lsp.MethodNotFound, Message: "go4wind does not know " + m.Method}
	default:
		var result any
		err := guard(func() (err error) { result, err = request(s, m.Params); return err })
		if wait, ok := result.(later); ok && err == nil {
			wait(func(result any, err error) { s.answer(m.ID, result, err) })
			return
		}
		s.answer(m.ID, result, err)
		return
	}
	s.conn.Write(answer)
}

// later is the result of a request that has none yet. It calls answer with it.
type later func(answer func(result any, err error))

// answer answers a request.
func (s *editorServer) answer(id json.RawMessage, result any, err error) {
	answer := &lsp.Message{ID: id}
	if err == nil {
		answer.Result, err = lsp.Raw(result)
	}
	if e := (*lsp.Error)(nil); errors.As(err, &e) {
		answer.Error = e
	} else if err != nil {
		answer.Error = &lsp.Error{Code: lsp.InternalError, Message: err.Error()}
	}
	s.conn.Write(answer)
}

// request is a function for the requests of a kind. A nil result is null.
type request func(s *editorServer, params json.RawMessage) (result any, err error)

// withParams returns a request that gets its parameters read.
func withParams[P any](answer func(s *editorServer, p P) (any, error)) request {
	return func(s *editorServer, params json.RawMessage) (any, error) {
		var p P
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &lsp.Error{Code: lsp.InvalidParams, Message: err.Error()}
		}
		return answer(s, p)
	}
}

func noticeOf[P any](take func(s *editorServer, p P)) func(*editorServer, json.RawMessage) error {
	return func(s *editorServer, params json.RawMessage) error {
		var p P
		if err := json.Unmarshal(params, &p); err != nil {
			return err
		}
		take(s, p)
		return nil
	}
}

var (
	requests map[string]request
	notices  map[string]func(s *editorServer, params json.RawMessage) error
)

func init() {
	requests = map[string]request{
		"initialize":                       withParams((*editorServer).initialize),
		"shutdown":                         func(s *editorServer, _ json.RawMessage) (any, error) { s.isEnding = true; return nil, nil },
		"textDocument/hover":               withParams((*editorServer).hover),
		"textDocument/completion":          withParams((*editorServer).complete),
		"completionItem/resolve":           withParams((*editorServer).resolve),
		"textDocument/documentColor":       withParams((*editorServer).colors),
		"textDocument/colorPresentation":   func(*editorServer, json.RawMessage) (any, error) { return []lsp.ColorPresentation{}, nil },
		"textDocument/documentLink":        withParams((*editorServer).links),
		"textDocument/codeLens":            withParams((*editorServer).lenses),
		"textDocument/codeAction":          withParams((*editorServer).actions),
		"textDocument/foldingRange":        withParams((*editorServer).folds),
		"textDocument/semanticTokens/full": withParams((*editorServer).pieces),
		// Those of Tailwind's own server
		"@/tailwindCSS/getProject":    withParams((*editorServer).getProject),
		"@/tailwindCSS/sortSelection": withParams((*editorServer).sortSelection),
	}
	notices = map[string]func(*editorServer, json.RawMessage) error{
		"initialized":                         func(s *editorServer, _ json.RawMessage) error { s.initialized(); return nil },
		"textDocument/didOpen":                noticeOf((*editorServer).didOpen),
		"textDocument/didChange":              noticeOf((*editorServer).didChange),
		"textDocument/didClose":               noticeOf((*editorServer).didClose),
		"textDocument/didSave":                noticeOf((*editorServer).didSave),
		"workspace/didChangeConfiguration":    noticeOf((*editorServer).didChangeConfiguration),
		"workspace/didChangeWatchedFiles":     noticeOf((*editorServer).didChangeWatchedFiles),
		"workspace/didChangeWorkspaceFolders": noticeOf((*editorServer).didChangeWorkspaceFolders),
	}
}

// ask sends a request to the editor. then gets the answer.
func (s *editorServer) ask(method string, params any, then func(json.RawMessage)) {
	s.asked++
	id := fmt.Sprintf(`"go4wind-%d"`, s.asked)
	s.answers[id] = then
	raw, err := lsp.Raw(params)
	if err != nil {
		panic(err)
	}
	s.conn.Write(&lsp.Message{ID: json.RawMessage(id), Method: method, Params: raw})
}

// tell sends a notification.
func (s *editorServer) tell(method string, params any) {
	raw, err := lsp.Raw(params)
	if err != nil {
		panic(err)
	}
	s.conn.Write(&lsp.Message{Method: method, Params: raw})
}

// log writes something into the editor's log.
func (s *editorServer) log(what any) {
	s.tell("window/logMessage", map[string]any{"type": 2, "message": fmt.Sprint(what)})
}

// initialize answers the first request.
func (s *editorServer) initialize(p lsp.InitializeParams) (any, error) {
	s.isReady = true
	s.client, s.inBytes, s.isVSCode = p.Capabilities, p.Capabilities.InBytes(), isVSCode(p.ClientInfo.Name)
	for _, f := range p.WorkspaceFolders {
		s.addFolder(lsp.FileOf(f.URI))
	}
	if len(s.folders) == 0 {
		s.addFolder(cmp.Or(lsp.FileOf(p.RootURI), p.RootPath))
	}
	s.settings.read(p.Options)

	var res lsp.InitializeResult
	res.ServerInfo.Name = "go4wind"
	c := &res.Capabilities
	c.PositionEncoding = "utf-16"
	if s.inBytes {
		c.PositionEncoding = "utf-8"
	}
	c.TextDocumentSync.OpenClose, c.TextDocumentSync.Change, c.TextDocumentSync.Save = true, 2, true
	c.HoverProvider, c.ColorProvider = true, true
	c.CompletionProvider.ResolveProvider = true
	c.CompletionProvider.TriggerCharacters = strings.Split("\"'` .[(])!/:-@_", "")
	c.CodeActionProvider.CodeActionKinds = actionKinds
	c.FoldingRangeProvider = s.eo.Fold > 0
	if s.eo.Colors {
		c.SemanticTokensProvider = &lsp.SemanticTokensOptions{Full: true}
		c.SemanticTokensProvider.Legend.TokenTypes, c.SemanticTokensProvider.Legend.TokenModifiers = pieceTypes, []string{}
	}
	c.Workspace.WorkspaceFolders.Supported, c.Workspace.WorkspaceFolders.ChangeNotifications = true, true
	return res, nil
}

// initialized asks the editor for its settings, and to say when files change.
func (s *editorServer) initialized() {
	var registrations []any
	register := func(method string, options any) {
		registrations = append(registrations, map[string]any{"id": method, "method": method, "registerOptions": options})
	}
	if s.client.Workspace.DidChangeWatchedFiles.DynamicRegistration {
		// Emacs refuses braces with others or with a * inside
		register("workspace/didChangeWatchedFiles", map[string]any{"watchers": []any{
			map[string]any{"globPattern": "**/*.{css,scss,sass,less,pcss,postcss,styl}"},
			map[string]any{"globPattern": "**/{package.json,go.mod,go.sum}"},
			map[string]any{"globPattern": "**/tailwind*.{js,cjs,mjs,ts,cts,mts,json}"},
		}})
	}
	if s.client.Workspace.DidChangeConfiguration.DynamicRegistration {
		register("workspace/didChangeConfiguration", map[string]any{"section": []string{"tailwindCSS", "editor"}})
	}
	if len(registrations) > 0 {
		s.ask("client/registerCapability", map[string]any{"registrations": registrations}, func(json.RawMessage) {})
	}
	s.waits = time.AfterFunc(longestWait, func() { s.do(s.goOn) })
	s.askSettings()
}

// goOn does what came in while the server waited for the settings.
func (s *editorServer) goOn() {
	if s.waits != nil {
		s.waits.Stop()
	}
	early := s.early
	s.waits, s.early = nil, nil
	for _, m := range early {
		s.handle(m)
	}
}

// ---- settings ----

// editorSettings are those of the editor, under the names that they have for Tailwind's own
// extension. So they need no change.
type editorSettings struct {
	Editor struct {
		TabSize float64 `json:"tabSize"`
	} `json:"editor"`
	Tailwind struct {
		ClassAttributes      []string          `json:"classAttributes"`
		ClassFunctions       []string          `json:"classFunctions"`
		IncludeLanguages     map[string]string `json:"includeLanguages"`
		CodeActions          bool              `json:"codeActions"`
		CodeLens             bool              `json:"codeLens"`
		Hovers               bool              `json:"hovers"`
		Suggestions          bool              `json:"suggestions"`
		Validate             bool              `json:"validate"`
		ColorDecorators      bool              `json:"colorDecorators"`
		ShowPixelEquivalents bool              `json:"showPixelEquivalents"`
		RootFontSize         float64           `json:"rootFontSize"`
		Lint                 map[string]string `json:"lint"`
		Files                struct {
			Exclude []string `json:"exclude"`
		} `json:"files"`
		Experimental struct {
			ClassRegex []json.RawMessage `json:"classRegex"`
			ConfigFile json.RawMessage   `json:"configFile"`
		} `json:"experimental"`
	} `json:"tailwindCSS"`

	forDocs *intellisense.Settings
	named   []namedProject // of configFile
	wrong   []string       // what can't be used
}

func defaultEditorSettings() (e editorSettings) {
	e.Editor.TabSize = 2
	t := &e.Tailwind
	t.CodeActions, t.CodeLens, t.Hovers, t.Suggestions, t.Validate, t.ColorDecorators, t.ShowPixelEquivalents = true, true, true, true, true, true, true
	t.RootFontSize = 16
	t.Lint = map[string]string{}
	e.forDocs = &intellisense.Settings{}
	return e
}

// read takes the settings from JSON: {"tailwindCSS": {…}, "editor": {…}}, or only what is in
// the first of these. Settings of a wrong type stay as they are.
func (e *editorSettings) read(settings json.RawMessage) {
	var sections map[string]json.RawMessage
	json.Unmarshal(settings, &sections)
	if sections == nil {
		return
	}
	if sections["tailwindCSS"] == nil && sections["editor"] == nil {
		json.Unmarshal(settings, &e.Tailwind)
	} else {
		json.Unmarshal(settings, e)
	}
	var older struct { // as Tailwind's server has it in initializationOptions
		UserLanguages map[string]string `json:"userLanguages"`
	}
	json.Unmarshal(settings, &older)
	if e.Tailwind.IncludeLanguages == nil {
		e.Tailwind.IncludeLanguages = map[string]string{}
	}
	for from, to := range older.UserLanguages {
		e.Tailwind.IncludeLanguages[from] = to
	}

	e.wrong = nil
	isWrong := func(what, setting string, err error) bool {
		if err != nil {
			e.wrong = append(e.wrong, fmt.Sprintf("go4wind can't use %s in the setting tailwindCSS.%s: %v", what, setting, err))
		}
		return err != nil
	}
	var err error
	e.named, err = readNamedProjects(e.Tailwind.Experimental.ConfigFile)
	isWrong(string(e.Tailwind.Experimental.ConfigFile), "experimental.configFile", err)
	names := func(patterns []string, setting string) (all []*regexp.Regexp) {
		for _, name := range patterns {
			switch name {
			case "class", "className", "ngClass", "class:list": // found anyway
				continue
			}
			if re, err := regexp.Compile("(?i)^(?:" + name + ")$"); !isWrong(name, setting, err) {
				all = append(all, re)
			}
		}
		return all
	}
	e.forDocs = &intellisense.Settings{ClassAttributes: names(e.Tailwind.ClassAttributes, "classAttributes"), ClassFunctions: names(e.Tailwind.ClassFunctions, "classFunctions")}
	for _, raw := range e.Tailwind.Experimental.ClassRegex {
		if p, err := readPattern(raw); !isWrong(string(raw), "experimental.classRegex", err) {
			e.forDocs.ClassRegex = append(e.forDocs.ClassRegex, p)
		}
	}
}

// askSettings asks the editor for the settings, if it can say them.
func (s *editorServer) askSettings() {
	if !s.client.Workspace.Configuration {
		s.settled()
		return
	}
	items := []any{map[string]any{"section": "tailwindCSS"}, map[string]any{"section": "editor"}}
	s.ask("workspace/configuration", map[string]any{"items": items}, func(answer json.RawMessage) {
		var sections []json.RawMessage
		if json.Unmarshal(answer, &sections); len(sections) == 2 {
			s.newSettings(sections[0], sections[1])
		}
		s.settled()
	})
}

// newSettings takes the two sections of the settings. One that is not there is null.
func (s *editorServer) newSettings(tailwind, editor json.RawMessage) {
	old := s.settings
	s.settings = defaultEditorSettings()
	s.settings.Tailwind.IncludeLanguages = old.Tailwind.IncludeLanguages
	raw, err := lsp.Raw(map[string]json.RawMessage{"tailwindCSS": orNull(tailwind), "editor": orNull(editor)})
	if err == nil {
		s.settings.read(raw)
	}
	if !reflect.DeepEqual(s.settings.named, old.named) || !slices.Equal(s.settings.Tailwind.Files.Exclude, old.Tailwind.Files.Exclude) {
		s.searched = time.Time{} // the projects are others
	}
}

func orNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

// settled is called when there are new settings.
func (s *editorServer) settled() {
	for _, wrong := range s.settings.wrong {
		s.log(wrong)
	}
	for _, p := range s.allProjects() {
		s.settings.applyTo(p.system)
	}
	for _, d := range s.docs {
		d.parsed = nil
		s.lookSoon(d, 0)
	}
	s.goOn()
}

// applyTo sets what an editor shows about a project.
func (e *editorSettings) applyTo(system *intellisense.System) {
	if system == nil {
		return
	}
	system.Values.Pixels = e.Tailwind.ShowPixelEquivalents
	system.Values.Root = cmp.Or(e.Tailwind.RootFontSize, 16)
	system.Indent = strings.Repeat(" ", min(max(int(e.Editor.TabSize), 1), 16))
}

func (s *editorServer) didChangeConfiguration(p struct {
	Settings map[string]json.RawMessage `json:"settings"`
}) {
	if s.client.Workspace.Configuration {
		s.askSettings()
	} else if p.Settings != nil {
		s.newSettings(p.Settings["tailwindCSS"], p.Settings["editor"])
		s.settled()
	}
}

// ---- documents ----

// editorDoc is a document that is open in the editor.
type editorDoc struct {
	uri, file string // file is "" for one that has none yet
	language  string
	version   int
	text      *lsp.Text
	parsed    *intellisense.Document // of text, or nil
	edited    time.Time              // when somebody wrote something, and where that ends
	editedAt  int
	facts     uint64 // of the file as it was saved, see factsOf

	timer    *time.Timer                  // for the next look at its problems
	problems []intellisense.Problem       // of the last look
	looked   *lsp.Text                    // that they are in
	sheets   map[string]string            // the texts that it was built with then, see openSheets, or nil
	told     lsp.PublishDiagnosticsParams // what the editor knows of them
	waiting  []func()                     // what is to be done after the next look
	unsorted outOfOrder

	project  *editorProject // that it belongs to, or nil
	searches int            // when that was found out: as projectSearch.searches then, or 0
	isNew    bool           // it had no file then
}

func (s *editorServer) didOpen(p lsp.DidOpenParams) {
	t := p.TextDocument
	d := &editorDoc{uri: t.URI, file: lsp.FileOf(t.URI), language: t.LanguageID, version: t.Version, text: lsp.NewText(t.Text, s.inBytes)}
	s.docs[t.URI] = d
	if text, err := jsmodule.FromDisk(d.file); err == nil && d.file != "" {
		d.facts = factsOf(string(text))
	}
	s.lookSoon(d, 0)
}

func (s *editorServer) didChange(p lsp.DidChangeParams) {
	d := s.docs[p.TextDocument.URI]
	if d == nil {
		return
	}
	old := d.text.Content
	for _, change := range p.ContentChanges {
		d.text = d.text.With(change)
	}
	d.version, d.parsed = p.TextDocument.Version, nil
	d.edited, d.editedAt = time.Now(), endOfChange(old, d.text.Content)
	pause := lookPause
	if d.isSheet() {
		pause = lookPauseInSheet
		if referenceRe.MatchString(old) != referenceRe.MatchString(d.text.Content) {
			d.searches = 0 // it can have a project of its own now, or none any more
		}
	}
	s.lookSoon(d, pause)
}

func (d *editorDoc) isSheet() bool { return d.file != "" && filekind.IsStylesheet(d.file) }

// endOfChange returns where the part of a text ends that is not as it was.
func endOfChange(old, text string) int {
	end, oldEnd := len(text), len(old)
	for end > 0 && oldEnd > 0 && text[end-1] == old[oldEnd-1] {
		end--
		oldEnd--
	}
	return end
}

func (s *editorServer) didClose(p lsp.DocumentParams) {
	if d := s.docs[p.TextDocument.URI]; d != nil {
		if d.timer != nil {
			d.timer.Stop()
		}
		delete(s.docs, d.uri)
		s.finder.drop(d)
		s.tell("textDocument/publishDiagnostics", lsp.PublishDiagnosticsParams{URI: d.uri, Diagnostics: []lsp.Diagnostic{}})
		s.lookAtSheetsWith(d)
	}
}

func (s *editorServer) didSave(p lsp.DocumentParams) {
	if d := s.docs[p.TextDocument.URI]; d != nil && d.file != "" {
		if d.isNew {
			d.searches = 0 // a project can name the file, now that it is there
		}
		s.filesChanged([]string{d.file})
	}
}

func (s *editorServer) didChangeWatchedFiles(p lsp.WatchedFilesParams) {
	var files []string
	for _, change := range p.Changes {
		if file := lsp.FileOf(change.URI); file != "" {
			files = append(files, file)
		}
	}
	s.filesChanged(files)
}

func (s *editorServer) didChangeWorkspaceFolders(p lsp.WorkspaceFoldersParams) {
	for _, f := range p.Event.Removed {
		folder := lsp.FileOf(f.URI)
		s.folders = slices.DeleteFunc(s.folders, func(f string) bool { return f == filepath.Clean(folder) })
	}
	for _, f := range p.Event.Added {
		s.addFolder(lsp.FileOf(f.URI))
	}
	s.findProjects()
	s.lookAtAll()
}

// document returns what intellisense makes of the text of a document.
func (s *projectSearch) document(d *editorDoc) *intellisense.Document {
	if d.parsed == nil {
		name := filepath.ToSlash(cmp.Or(d.file, d.uri))
		language := d.language
		if as := s.settings.Tailwind.IncludeLanguages[language]; as != "" {
			language = as
		}
		d.parsed = intellisense.NewDocument(name, language, d.text.Content, s.settings.forDocs)
	}
	return d.parsed
}

// folder returns the folder that a document is in.
func (d *editorDoc) folder() string {
	if d.file == "" {
		return ""
	}
	return filepath.Dir(d.file)
}

// ---- answers ----

// at finds the document and the place that a request is about, and its project. ok is false
// if there is none.
func (s *editorServer) at(uri string) (d *editorDoc, system *intellisense.System, ok bool) {
	d = s.docs[uri]
	if d == nil {
		return nil, nil, false
	}
	p := s.projectOf(d)
	if p == nil || p.system == nil {
		return d, nil, false
	}
	return d, p.system, true
}

func (s *editorServer) hover(p lsp.PositionParams) (any, error) {
	d, system, ok := s.at(p.TextDocument.URI)
	if !ok || !s.settings.Tailwind.Hovers {
		return nil, nil
	}
	doc, offset := s.document(d), d.text.Offset(p.Position)
	h, ok := system.Hover(doc, offset)
	if w, _, isClass := doc.WordAt(offset); isClass && !ok {
		h.Start, h.End, h.Markdown = w.Start, w.End, s.aboutOwn(system, w.Text)
		ok = h.Markdown != ""
	}
	if !ok {
		return nil, nil
	}
	return lsp.Hover{Contents: s.markup(h.Markdown, s.client.TextDocument.Hover.ContentFormat), Range: d.text.Range(h.Start, h.End)}, nil
}

var fenceRe = lazyregexp.New("(?m)^```.*\n?")

// aboutOwn shows what a class does that the project has without Tailwind: its rules as they are
// written, and where they are. It returns "" for any other class.
func (s *editorServer) aboutOwn(system *intellisense.System, class string) string {
	file := system.Own(class)
	if file == "" {
		return ""
	}
	var text string
	if d := s.docs[lsp.URIOf(file)]; d != nil {
		text = d.text.Content
	} else if b, err := jsmodule.FromDisk(file); err == nil {
		text = string(b)
	}
	about := "In `" + s.nameOf(file) + "`"
	if rules := ownRules(class, file, text); len(rules) > 0 {
		about = "```css\n" + system.Values.CSS(rules, system.Indent) + "\n```\n" + about
	}
	return about
}

// ownRules returns the rules that a stylesheet, or a page with style elements, has for a class.
func ownRules(class, file, text string) (rules []*tailwind4.TreeNode) {
	if filekind.IsStylesheet(file) {
		return intellisense.RulesFor(class, text)
	}
	for _, style := range styleRe.FindAllStringSubmatch(text, -1) {
		rules = append(rules, intellisense.RulesFor(class, style[1])...)
	}
	return rules
}

// markup returns a text in the format that the editor likes best.
func (s *editorServer) markup(markdown string, formats []string) lsp.Markup {
	if len(formats) > 0 && !slices.Contains(formats, "markdown") {
		return lsp.Markup{Kind: "plaintext", Value: strings.TrimSpace(fenceRe.ReplaceAllString(markdown, ""))}
	}
	return lsp.Markup{Kind: "markdown", Value: markdown}
}

func (s *editorServer) colors(p lsp.DocumentParams) (any, error) {
	marks := []lsp.ColorInformation{}
	if d, system, ok := s.at(p.TextDocument.URI); ok && s.settings.Tailwind.ColorDecorators {
		for _, m := range system.Marks(s.document(d)) {
			red, green, blue, alpha := m.Color.Clamped()
			marks = append(marks, lsp.ColorInformation{Range: d.text.Range(m.Start, m.End), Color: lsp.Color{Red: red, Green: green, Blue: blue, Alpha: alpha}})
		}
	}
	return marks, nil
}

func (s *editorServer) links(p lsp.DocumentParams) (any, error) {
	links := []lsp.DocumentLink{}
	if d, system, ok := s.at(p.TextDocument.URI); ok && d.file != "" {
		for _, l := range system.Links(s.document(d), d.folder(), func(rule, name string) string { return s.o.findPackage(rule, name, d.folder()) }) {
			links = append(links, lsp.DocumentLink{Range: d.text.Range(l.Start, l.End), Target: lsp.URIOf(l.File)})
		}
	}
	return links, nil
}

func (s *editorServer) lenses(p lsp.DocumentParams) (any, error) {
	lenses := []lsp.CodeLens{}
	if d, system, ok := s.at(p.TextDocument.URI); ok && s.settings.Tailwind.CodeLens {
		for _, r := range system.Remarks(s.document(d)) {
			lenses = append(lenses, lsp.CodeLens{Range: d.text.Range(r.Start, r.End), Command: &lsp.Command{Title: r.Text}})
		}
	}
	return lenses, nil
}

// readDir lists a folder, by its name relative to that of a document.
func (d *editorDoc) readDir(name string) []fs.DirEntry {
	folder := filepath.FromSlash(name)
	if !filepath.IsAbs(folder) {
		if d.file == "" {
			return nil
		}
		folder = filepath.Join(filepath.Dir(d.file), folder)
	}
	entries, _ := os.ReadDir(folder)
	return entries
}

// ---- suggestions ----

func (s *editorServer) complete(p lsp.PositionParams) (any, error) {
	d, system, ok := s.at(p.TextDocument.URI)
	if !ok || !s.settings.Tailwind.Suggestions {
		return nil, nil
	}
	known := s.client.TextDocument.Completion.CompletionItem
	found, ok := system.Suggest(s.document(d), d.text.Offset(p.Position), intellisense.SuggestOptions{
		Snippets: known.SnippetSupport, ReadDir: d.readDir, Plugins: tailwind4.PluginNames(),
	})
	if !ok {
		return nil, nil
	}
	s.suggesting = system
	list := lsp.CompletionList{IsIncomplete: found.IsPart, Items: make([]lsp.CompletionItem, len(found.Items))}
	// VS Code orders suggestions by how well their names fit in its own view, and leaves some
	// out. It takes them as they are when each fits what is written in the same way, and that
	// is only so until the next letter.
	written := ""
	if s.isVSCode && found.AreClasses {
		written = d.text.Content[found.Start:found.End]
		list.IsIncomplete = true
	}
	insert, replace := d.text.Range(found.Start, found.End), d.text.Range(found.Start, found.After)
	digits := len(strconv.Itoa(len(found.Items)))
	for i, f := range found.Items {
		item := lsp.CompletionItem{Label: f.Label, Kind: int(f.Kind), Detail: f.Detail, FilterText: cmp.Or(written, f.Filter), SortText: fmt.Sprintf("%0*d", digits, i)}
		edit := &lsp.CompletionEdit{NewText: cmp.Or(f.Insert, f.Label)}
		if known.InsertReplaceSupport {
			edit.Insert, edit.Replace = &insert, &replace
		} else {
			edit.Range = &insert
		}
		item.TextEdit = edit
		if f.Snippet {
			item.InsertTextFormat = 2
		}
		if f.Color != "" {
			item.Documentation = f.Color // for which editors show the color
		} else if f.Text != "" {
			item.Documentation = s.markup(f.Text, known.DocumentationFormat)
		}
		if f.Bracket {
			item.AdditionalTextEdits = []lsp.TextEdit{{Range: d.text.Range(found.Start-1, found.Start), NewText: "["}}
		}
		if f.More && s.isVSCode {
			item.Command = &lsp.Command{Title: "Suggest", Command: "editor.action.triggerSuggest"}
		}
		if f.Class != "" {
			item.Data, _ = lsp.Raw(f.Class)
		}
		list.Items[i] = item
	}
	return list, nil
}

// resolve adds the CSS to a suggestion for a class once an editor shows it. The others would
// only take time.
func (s *editorServer) resolve(item map[string]json.RawMessage) (any, error) {
	var class string
	if json.Unmarshal(item["data"], &class); class == "" || s.suggesting == nil {
		return item, nil
	}
	detail, css := s.suggesting.Describe(class)
	if detail != "" {
		item["detail"], _ = lsp.Raw(detail)
	}
	about := "```css\n" + css + "\n```"
	if css == "" {
		about = s.aboutOwn(s.suggesting, class)
	}
	if about != "" && len(item["documentation"]) == 0 {
		item["documentation"], _ = lsp.Raw(s.markup(about, s.client.TextDocument.Completion.CompletionItem.DocumentationFormat))
	}
	return item, nil
}

// isVSCode reports whether an editor is Visual Studio Code or made from it, going by its
// name. They know commands that others would report as unknown.
func isVSCode(name string) bool {
	return slices.ContainsFunc([]string{"Code", "Codium", "Cursor", "Windsurf", "Kiro", "Positron", "Trae", "Antigravity"}, func(part string) bool {
		return strings.Contains(name, part)
	})
}

// readPattern reads one of the patterns of the setting classRegex: a regular expression with
// a group around the class names, or two, of which the second is for what is in the group of
// the first.
func readPattern(raw json.RawMessage) (p intellisense.Pattern, err error) {
	var parts []string
	var one string
	if json.Unmarshal(raw, &one) == nil {
		parts = []string{one}
	} else if err := json.Unmarshal(raw, &parts); err != nil || len(parts) == 0 || len(parts) > 2 {
		return p, errors.New("it is a regular expression, or a list of two")
	}
	for i, part := range parts {
		re, err := regexp.Compile(part)
		if err != nil {
			return p, err
		}
		if re.NumSubexp() == 0 {
			return p, errors.New("it needs a group (…) around the class names")
		}
		if i == 0 {
			p.Container = re
		} else {
			p.Class = re
		}
	}
	return p, nil
}

// namedProject is one that the setting configFile names. Then there are no others.
type namedProject struct {
	file  string   // its stylesheet, or its config for Tailwind 3
	globs []string // of the files that it is for
}

// readNamedProjects reads the setting configFile: the path of a stylesheet or config, or an
// object that has the files for each. All are relative to the folder that is open.
func readNamedProjects(raw json.RawMessage) (all []namedProject, err error) {
	wrong := errors.New("it is the path of a stylesheet, or an object with a pattern for the files of each stylesheet")
	var one string
	if len(raw) == 0 || json.Unmarshal(raw, &one) == nil { // null is no string either, but leaves it empty
		if one != "" {
			all = append(all, namedProject{one, []string{"**"}})
		}
		return all, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, wrong
	}
	for d.More() { // the first that fits a file counts, so not as a map
		file, err := d.Token()
		var value json.RawMessage
		if err != nil || d.Decode(&value) != nil {
			return nil, wrong
		}
		var globs []string
		if json.Unmarshal(value, &one) == nil {
			globs = []string{one}
		} else if json.Unmarshal(value, &globs) != nil {
			return nil, wrong
		}
		all = append(all, namedProject{file.(string), globs})
	}
	return all, nil
}

// ---- what Tailwind's own server answers besides the protocol ----

func (s *editorServer) getProject(p struct {
	URI string `json:"uri"`
}) (any, error) {
	d := s.docs[p.URI]
	if d == nil {
		return nil, nil
	}
	project := s.projectOf(d)
	if project == nil || project.system == nil {
		return nil, nil
	}
	version := tailwind.Version
	if project.system.Version == 4 {
		version = tailwind4.Version
	}
	return map[string]string{"version": version}, nil
}

func (s *editorServer) sortSelection(p struct {
	URI        string   `json:"uri"`
	ClassLists []string `json:"classLists"`
}) (any, error) {
	d := s.docs[p.URI]
	if d == nil {
		return map[string]string{"error": "no-project"}, nil
	}
	project := s.projectOf(d)
	if project == nil || project.system == nil {
		return map[string]string{"error": "no-project"}, nil
	}
	sorted := make([]string, len(p.ClassLists))
	for i, list := range p.ClassLists {
		sorted[i] = project.sorter.List(list)
	}
	return map[string][]string{"classLists": sorted}, nil
}
