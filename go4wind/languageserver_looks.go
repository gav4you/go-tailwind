package go4wind

import (
	"encoding/json"

	"github.com/gav4you/go4wind/internal/lsp"
)

// This file has what changes how a page looks in the editor: long lists that can be hidden, and
// colors for the parts of class names. An editor with its own folds could lose them for these, and
// not everybody likes the colors, so both are only there for those who ask for them.

// folds returns the lists of class names that the editor can hide.
func (s *editorServer) folds(p lsp.DocumentParams) (any, error) {
	folds := []lsp.FoldingRange{}
	d, system, ok := s.at(p.TextDocument.URI)
	if !ok || s.eo.Fold == 0 {
		return folds, nil
	}
	for _, f := range system.Folds(s.document(d), s.eo.Fold) {
		r := d.text.Range(f.Start, f.End)
		// With this kind Sublime Text can hide them when it opens a page, and Neovim with a command
		fold := lsp.FoldingRange{StartLine: r.Start.Line, EndLine: r.End.Line, Kind: "region"}
		if s.client.TextDocument.FoldingRange.LineFoldingOnly {
			// The editor hides the lines after the first one. What follows the list in its last
			// line, such as ">, should not be among them.
			if fold.EndLine--; fold.EndLine <= fold.StartLine {
				continue
			}
		} else {
			fold.StartCharacter, fold.EndCharacter = &r.Start.Character, &r.End.Character
		}
		folds = append(folds, fold)
	}
	return folds, nil
}

// pieceTypes are the types of the protocol for each kind of intellisense.Piece. VS Code, Neovim and
// Emacs all have a color for these, but not for "modifier".
var pieceTypes = []string{"keyword", "property", "number", "operator", "class"}

// pieces returns the parts of the class names in a document, for their colors. Each has five
// numbers: how many lines and characters it is after the one before, its length and its type.
func (s *editorServer) pieces(p lsp.DocumentParams) (any, error) {
	tokens := lsp.SemanticTokens{Data: []int{}}
	d, system, ok := s.at(p.TextDocument.URI)
	if !ok || !s.eo.Colors {
		return tokens, nil
	}
	var last lsp.Position
	for _, piece := range system.Pieces(s.document(d)) {
		r := d.text.Range(piece.Start, piece.End)
		if r.Start.Line > last.Line {
			last.Character = 0
		}
		tokens.Data = append(tokens.Data, r.Start.Line-last.Line, r.Start.Character-last.Character, r.End.Character-r.Start.Character, int(piece.Kind), 0)
		last = r.Start
	}
	return tokens, nil
}

// otherColors tells the editor to ask for the parts again, because the project has other classes.
func (s *editorServer) otherColors() {
	if s.eo.Colors && s.client.Workspace.SemanticTokens.RefreshSupport {
		s.ask("workspace/semanticTokens/refresh", nil, func(json.RawMessage) {})
	}
}
