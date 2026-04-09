package protocol

import (
	"strings"

	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// prepareRename validates that the cursor is on a renameable symbol and returns its range.
func (h *Handler) prepareRename(_ *glsp.Context, params *protocol.PrepareRenameParams) (any, error) {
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

	// For qualified names, resolve which part the cursor is on
	word = resolveQualifiedPart(doc.Content, line, col, word)
	if strings.Contains(word, "::") {
		word = word[strings.Index(word, "::")+2:]
	}

	// Check that this word refers to a known symbol
	syms := h.findSymbols(word)
	if len(syms) == 0 {
		return nil, nil
	}

	// Find the symbol at cursor to get its precise range
	sym := h.Project.Index.FindAtPosition(uri, line, col)
	if sym != nil && sym.Name == word {
		conv := h.converterForURI(uri)
		return &protocol.Range{
			Start: conv.posToProtocol(sym.NameRange.Start),
			End:   conv.posToProtocol(sym.NameRange.End),
		}, nil
	}

	// Fallback: compute range from word position in text
	r := wordRangeAtPosition(doc.Content, line, col, word)
	if r != nil {
		conv := h.converterForURI(uri)
		startCol := conv.byteColToUTF16(line, r.startCol)
		endCol := conv.byteColToUTF16(line, r.endCol)
		return &protocol.Range{
			Start: protocol.Position{Line: uint32(line), Character: startCol},
			End:   protocol.Position{Line: uint32(line), Character: endCol},
		}, nil
	}

	return nil, nil
}

// rename performs the actual rename across all files.
func (h *Handler) rename(_ *glsp.Context, params *protocol.RenameParams) (*protocol.WorkspaceEdit, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)
	newName := params.NewName

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	word := getWordAtPosition(doc.Content, line, col)
	if word == "" {
		return nil, nil
	}

	// For qualified names, resolve which part the cursor is on
	word = resolveQualifiedPart(doc.Content, line, col, word)
	if strings.Contains(word, "::") {
		word = word[strings.Index(word, "::")+2:]
	}

	// Collect all locations: definitions + references
	defs := h.Project.Index.FindDefinition(word)
	refs := h.Project.Index.FindReferences(word)

	// Deduplicate by (URI, start line, start column)
	type locKey struct {
		uri  string
		line int
		col  int
	}
	seen := make(map[locKey]bool)
	changes := make(map[string][]protocol.TextEdit)

	addEdit := func(symURI string, nameRange protocol.Range) {
		key := locKey{symURI, int(nameRange.Start.Line), int(nameRange.Start.Character)}
		if seen[key] {
			return
		}
		seen[key] = true
		changes[symURI] = append(changes[symURI], protocol.TextEdit{
			Range:   nameRange,
			NewText: newName,
		})
	}

	for _, sym := range defs {
		if sym.Name == word {
			conv := h.converterForURI(sym.URI)
			addEdit(sym.URI, conv.rangeToProtocol(sym.NameRange))
		}
	}

	for _, sym := range refs {
		conv := h.converterForURI(sym.URI)
		if sym.Name == word {
			// Direct name match (definition or same-name symbol)
			addEdit(sym.URI, conv.rangeToProtocol(sym.NameRange))
		}
		// For type references, we need to find the word in the type string
		// and create edits at the actual text location
		if sym.Type != "" && strings.Contains(sym.Type, word) {
			edits := findTypeRenameEdits(h, sym.URI, word, newName)
			for _, edit := range edits {
				addEdit(sym.URI, edit.Range)
			}
		}
	}

	// Also scan all documents for qualified references (Module::OldName)
	for _, doc := range h.Project.Docs.All() {
		lines := strings.Split(doc.Content, "\n")
		for lineIdx, lineStr := range lines {
			// Look for OldName in qualified form (e.g., Module::OldName)
			qualPattern := "::" + word
			offset := 0
			for {
				idx := strings.Index(lineStr[offset:], qualPattern)
				if idx < 0 {
					break
				}
				pos := offset + idx + 2 // skip ::

				// the :: already acts as separator for the left side
				after := pos+len(word) >= len(lineStr) || !isIdentRune(rune(lineStr[pos+len(word)]))

				if after {
					conv := h.converterForURI(doc.URI)
					startCol := conv.byteColToUTF16(lineIdx, pos)
					endCol := conv.byteColToUTF16(lineIdx, pos+len(word))
					addEdit(doc.URI, protocol.Range{
						Start: protocol.Position{Line: uint32(lineIdx), Character: startCol},
						End:   protocol.Position{Line: uint32(lineIdx), Character: endCol},
					})
				}

				offset = pos + len(word)
			}
		}
	}

	if len(changes) == 0 {
		return nil, nil
	}

	return &protocol.WorkspaceEdit{
		Changes: changes,
	}, nil
}

// findTypeRenameEdits scans a document's text to find occurrences of oldName
// used as a type reference and returns TextEdits to rename them.
func findTypeRenameEdits(h *Handler, uri, oldName, newName string) []protocol.TextEdit {
	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil
	}

	conv := h.converterForURI(uri)
	lines := strings.Split(doc.Content, "\n")
	var edits []protocol.TextEdit

	for lineIdx, lineStr := range lines {
		offset := 0
		for {
			idx := strings.Index(lineStr[offset:], oldName)
			if idx < 0 {
				break
			}
			pos := offset + idx

			// Check word boundaries
			before := pos == 0 || !isIdentRune(rune(lineStr[pos-1]))
			after := pos+len(oldName) >= len(lineStr) || !isIdentRune(rune(lineStr[pos+len(oldName)]))

			if before && after {
				startCol := conv.byteColToUTF16(lineIdx, pos)
				endCol := conv.byteColToUTF16(lineIdx, pos+len(oldName))
				edits = append(edits, protocol.TextEdit{
					Range: protocol.Range{
						Start: protocol.Position{Line: uint32(lineIdx), Character: startCol},
						End:   protocol.Position{Line: uint32(lineIdx), Character: endCol},
					},
					NewText: newName,
				})
			}

			offset = pos + len(oldName)
		}
	}

	return edits
}

// wordRange stores the byte column range of a word on a line.
type wordRange struct {
	startCol int
	endCol   int
}

// wordRangeAtPosition finds the byte range of the word at the given position.
func wordRangeAtPosition(content string, line, utf16Col int, word string) *wordRange {
	lines := strings.Split(content, "\n")
	if line >= len(lines) {
		return nil
	}
	lineStr := lines[line]
	col := utf16ColToByteCol(lineStr, uint32(utf16Col))

	// Find word boundaries
	start := col
	if start >= len(lineStr) {
		start = len(lineStr) - 1
	}
	if start < 0 {
		return nil
	}
	for start > 0 && isIdentRune(rune(lineStr[start-1])) {
		start--
	}
	end := col
	for end < len(lineStr) && isIdentRune(rune(lineStr[end])) {
		end++
	}

	return &wordRange{startCol: start, endCol: end}
}
