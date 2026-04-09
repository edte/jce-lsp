package protocol

import (
	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func (h *Handler) references(_ *glsp.Context, params *protocol.ReferenceParams) ([]protocol.Location, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	word := getWordAtPosition(doc.Content, line, col)
	if word == "" {
		return nil, nil
	}

	// For qualified names, search references by the type part
	searchWord := word
	if idx := lastIndex(word, "::"); idx >= 0 {
		searchWord = word[idx+2:]
	}

	// Determine the module scope of the symbol at cursor
	module := ""
	sym := h.Project.Index.FindAtPosition(uri, line, col)
	if sym != nil {
		module = sym.Module
	}

	syms := h.Project.Index.FindReferencesInModule(searchWord, module)
	if len(syms) == 0 {
		return nil, nil
	}

	// Check if we should exclude the declaration
	includeDecl := params.Context.IncludeDeclaration

	// Determine the kind of the symbol at cursor for filtering duplicates
	var cursorKind workspace.SymbolKind = -1
	if sym != nil {
		cursorKind = sym.Kind
	}

	var locations []protocol.Location
	for _, s := range syms {
		// Skip declarations when includeDeclaration is false
		if !includeDecl && s.Name == searchWord && isDeclarationKind(s.Kind) {
			continue
		}
		// Skip other definitions of the same name and kind in different files
		// (e.g., module QMF_SERVICE defined in two files)
		if s.Name == searchWord && s.Kind == cursorKind && s.URI != uri {
			continue
		}

		conv := h.converterForURI(s.URI)
		locations = append(locations, protocol.Location{
			URI:   s.URI,
			Range: conv.rangeToProtocol(s.NameRange),
		})
	}
	return locations, nil
}

// isDeclarationKind returns true for symbol kinds that are declarations.
func isDeclarationKind(kind workspace.SymbolKind) bool {
	switch kind {
	case workspace.SymbolModule, workspace.SymbolStruct, workspace.SymbolEnum,
		workspace.SymbolInterface, workspace.SymbolConst, workspace.SymbolEnumMember:
		return true
	default:
		return false
	}
}

func lastIndex(s, substr string) int {
	for i := len(s) - len(substr); i >= 0; i-- {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
