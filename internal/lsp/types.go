package lsp

import (
	"encoding/json"
	"slices"
)

// This file has the parts of the protocol that go4wind uses, under their names there.

type (
	InitializeParams struct {
		RootURI          string            `json:"rootUri"`
		RootPath         string            `json:"rootPath"`
		WorkspaceFolders []WorkspaceFolder `json:"workspaceFolders"`
		Options          json.RawMessage   `json:"initializationOptions"`
		Capabilities     Client            `json:"capabilities"`
		ClientInfo       struct {
			Name string `json:"name"`
		} `json:"clientInfo"`
	}

	WorkspaceFolder struct {
		URI string `json:"uri"`
	}

	// Client is what an editor can do.
	Client struct {
		General struct {
			PositionEncodings []string `json:"positionEncodings"`
		} `json:"general"`
		Workspace struct {
			Configuration          bool       `json:"configuration"`
			DidChangeConfiguration Registered `json:"didChangeConfiguration"`
			DidChangeWatchedFiles  Registered `json:"didChangeWatchedFiles"`
			CodeLens               Refreshed  `json:"codeLens"`
			SemanticTokens         Refreshed  `json:"semanticTokens"`
		} `json:"workspace"`
		Window struct {
			ShowDocument struct {
				Support bool `json:"support"`
			} `json:"showDocument"`
		} `json:"window"`
		TextDocument struct {
			Completion struct {
				CompletionItem struct {
					SnippetSupport       bool     `json:"snippetSupport"`
					InsertReplaceSupport bool     `json:"insertReplaceSupport"`
					DocumentationFormat  []string `json:"documentationFormat"`
				} `json:"completionItem"`
			} `json:"completion"`
			Hover struct {
				ContentFormat []string `json:"contentFormat"`
			} `json:"hover"`
			CodeAction struct {
				Literals *struct{} `json:"codeActionLiteralSupport"`
			} `json:"codeAction"`
			PublishDiagnostics struct {
				RelatedInformation bool `json:"relatedInformation"`
			} `json:"publishDiagnostics"`
			FoldingRange struct {
				LineFoldingOnly bool `json:"lineFoldingOnly"`
			} `json:"foldingRange"`
		} `json:"textDocument"`
	}

	Registered struct {
		DynamicRegistration bool `json:"dynamicRegistration"`
	}
	Refreshed struct {
		RefreshSupport bool `json:"refreshSupport"`
	}

	InitializeResult struct {
		Capabilities Server `json:"capabilities"`
		ServerInfo   struct {
			Name    string `json:"name"`
			Version string `json:"version,omitempty"`
		} `json:"serverInfo"`
	}

	// Server is what a server can do.
	Server struct {
		PositionEncoding string `json:"positionEncoding"`
		TextDocumentSync struct {
			OpenClose bool `json:"openClose"`
			Change    int  `json:"change"` // 2 for only what is new
			Save      bool `json:"save"`
		} `json:"textDocumentSync"`
		HoverProvider      bool `json:"hoverProvider"`
		ColorProvider      bool `json:"colorProvider"`
		CompletionProvider struct {
			TriggerCharacters []string `json:"triggerCharacters"`
			ResolveProvider   bool     `json:"resolveProvider"`
		} `json:"completionProvider"`
		DocumentLinkProvider struct{} `json:"documentLinkProvider"`
		CodeLensProvider     struct{} `json:"codeLensProvider"`
		CodeActionProvider   struct {
			CodeActionKinds []string `json:"codeActionKinds"`
		} `json:"codeActionProvider"`
		FoldingRangeProvider   bool                   `json:"foldingRangeProvider,omitempty"`
		SemanticTokensProvider *SemanticTokensOptions `json:"semanticTokensProvider,omitempty"`
		Workspace              struct {
			WorkspaceFolders struct {
				Supported           bool `json:"supported"`
				ChangeNotifications bool `json:"changeNotifications"`
			} `json:"workspaceFolders"`
		} `json:"workspace"`
	}

	SemanticTokensOptions struct {
		Legend struct {
			TokenTypes     []string `json:"tokenTypes"`
			TokenModifiers []string `json:"tokenModifiers"`
		} `json:"legend"`
		Full bool `json:"full"`
	}

	TextDocument struct {
		URI string `json:"uri"`
	}

	DidOpenParams struct {
		TextDocument struct {
			URI        string `json:"uri"`
			LanguageID string `json:"languageId"`
			Version    int    `json:"version"`
			Text       string `json:"text"`
		} `json:"textDocument"`
	}
	DidChangeParams struct {
		TextDocument struct {
			URI     string `json:"uri"`
			Version int    `json:"version"`
		} `json:"textDocument"`
		ContentChanges []TextChange `json:"contentChanges"`
	}
	// DocumentParams are those of requests about a whole document.
	DocumentParams struct {
		TextDocument TextDocument `json:"textDocument"`
	}
	// PositionParams are those of requests about a place in one.
	PositionParams struct {
		TextDocument TextDocument `json:"textDocument"`
		Position     Position     `json:"position"`
	}
	CodeActionParams struct {
		TextDocument TextDocument `json:"textDocument"`
		Range        Range        `json:"range"`
		// Context has the problems there too. They can be those of other servers, and so in
		// another form.
		Context struct {
			Only []string `json:"only"`
		} `json:"context"`
	}
	FileEvent struct {
		URI string `json:"uri"`
	}
	WatchedFilesParams struct {
		Changes []FileEvent `json:"changes"`
	}
	WorkspaceFoldersParams struct {
		Event struct {
			Added   []WorkspaceFolder `json:"added"`
			Removed []WorkspaceFolder `json:"removed"`
		} `json:"event"`
	}

	Markup struct {
		Kind  string `json:"kind"` // markdown or plaintext
		Value string `json:"value"`
	}
	Hover struct {
		Contents Markup `json:"contents"`
		Range    Range  `json:"range"`
	}

	// FoldingRange is hidden from its first character on, or without one from the end of the first
	// line on, and so with its last.
	FoldingRange struct {
		StartLine      int    `json:"startLine"`
		StartCharacter *int   `json:"startCharacter,omitempty"`
		EndLine        int    `json:"endLine"`
		EndCharacter   *int   `json:"endCharacter,omitempty"`
		Kind           string `json:"kind"` // comment, imports or region
	}
	SemanticTokens struct {
		Data []int `json:"data"`
	}

	TextEdit struct {
		Range   Range  `json:"range"`
		NewText string `json:"newText"`
	}
	// CompletionEdit is a TextEdit, or an InsertReplaceEdit when it has Insert and Replace.
	CompletionEdit struct {
		NewText string `json:"newText"`
		Range   *Range `json:"range,omitempty"`
		Insert  *Range `json:"insert,omitempty"`
		Replace *Range `json:"replace,omitempty"`
	}
	Command struct {
		Title   string `json:"title"`
		Command string `json:"command"`
	}
	CompletionItem struct {
		Label               string          `json:"label"`
		Kind                int             `json:"kind,omitempty"`
		Detail              string          `json:"detail,omitempty"`
		Documentation       any             `json:"documentation,omitempty"` // a string or Markup
		SortText            string          `json:"sortText,omitempty"`
		FilterText          string          `json:"filterText,omitempty"`
		InsertTextFormat    int             `json:"insertTextFormat,omitempty"` // 2 for a snippet
		TextEdit            *CompletionEdit `json:"textEdit,omitempty"`
		AdditionalTextEdits []TextEdit      `json:"additionalTextEdits,omitempty"`
		Command             *Command        `json:"command,omitempty"`
		Data                json.RawMessage `json:"data,omitempty"`
	}
	CompletionList struct {
		IsIncomplete bool             `json:"isIncomplete"`
		Items        []CompletionItem `json:"items"`
	}

	Color struct {
		Red   float64 `json:"red"`
		Green float64 `json:"green"`
		Blue  float64 `json:"blue"`
		Alpha float64 `json:"alpha"`
	}
	ColorInformation struct {
		Range Range `json:"range"`
		Color Color `json:"color"`
	}
	ColorPresentation struct {
		Label string `json:"label"`
	}
	DocumentLink struct {
		Range  Range  `json:"range"`
		Target string `json:"target"`
	}
	CodeLens struct {
		Range   Range    `json:"range"`
		Command *Command `json:"command"`
	}

	Location struct {
		URI   string `json:"uri"`
		Range Range  `json:"range"`
	}
	Related struct {
		Location Location `json:"location"`
		Message  string   `json:"message"`
	}
	Diagnostic struct {
		Range    Range     `json:"range"`
		Severity int       `json:"severity,omitempty"` // 1 is an error, 2 a warning, 3 information, 4 a hint
		Code     string    `json:"code,omitempty"`
		Source   string    `json:"source,omitempty"`
		Message  string    `json:"message"`
		Tags     []int     `json:"tags,omitempty"` // 1 for what has no effect
		Related  []Related `json:"relatedInformation,omitempty"`
	}
	PublishDiagnosticsParams struct {
		URI         string       `json:"uri"`
		Version     int          `json:"version"`
		Diagnostics []Diagnostic `json:"diagnostics"`
	}

	WorkspaceEdit struct {
		Changes map[string][]TextEdit `json:"changes"`
	}
	CodeAction struct {
		Title       string         `json:"title"`
		Kind        string         `json:"kind"`
		Diagnostics []Diagnostic   `json:"diagnostics,omitempty"`
		IsPreferred bool           `json:"isPreferred,omitempty"`
		Edit        *WorkspaceEdit `json:"edit"`
	}
)

// InBytes reports whether an editor can count the letters of a line in bytes, not only in
// UTF-16.
func (c Client) InBytes() bool { return slices.Contains(c.General.PositionEncodings, "utf-8") }
