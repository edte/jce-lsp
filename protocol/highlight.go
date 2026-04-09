package protocol

import (
	"strings"

	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// documentHighlight highlights all occurrences of the word under the cursor in the current file.
func (h *Handler) documentHighlight(_ *glsp.Context, params *protocol.DocumentHighlightParams) ([]protocol.DocumentHighlight, error) {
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

	// For qualified names like Module::Type, just use the part under cursor
	if idx := strings.Index(word, "::"); idx >= 0 {
		word = resolveQualifiedPart(doc.Content, line, col, word)
		// If still qualified, extract the type part for matching
		if idx2 := strings.Index(word, "::"); idx2 >= 0 {
			word = word[idx2+2:]
		}
	}

	conv := h.converterForURI(uri)

	// Find all symbol occurrences of this word in the current file
	syms := h.Project.Index.AllSymbols(uri)
	var highlights []protocol.DocumentHighlight

	for _, sym := range syms {
		if sym.Name == word {
			kind := protocol.DocumentHighlightKindRead
			// Declarations get Write kind
			if isDeclarationKind(sym.Kind) {
				kind = protocol.DocumentHighlightKindWrite
			}
			highlights = append(highlights, protocol.DocumentHighlight{
				Range: conv.rangeToProtocol(sym.NameRange),
				Kind:  &kind,
			})
		} else if sym.Type != "" && strings.Contains(sym.Type, word) {
			// Type reference — avoid duplicate if Name already matched
			kind := protocol.DocumentHighlightKindRead
			highlights = append(highlights, protocol.DocumentHighlight{
				Range: conv.rangeToProtocol(sym.NameRange),
				Kind:  &kind,
			})
		}
	}

	// Fallback: text-based search if no symbols matched
	if len(highlights) == 0 {
		highlights = textBasedHighlight(doc.Content, word, conv)
	}

	return highlights, nil
}

// textBasedHighlight finds all occurrences of a word in the text using word boundaries.
func textBasedHighlight(content, word string, conv *posConverter) []protocol.DocumentHighlight {
	var highlights []protocol.DocumentHighlight

	lines := strings.Split(content, "\n")
	for lineIdx, lineStr := range lines {
		offset := 0
		for {
			idx := strings.Index(lineStr[offset:], word)
			if idx < 0 {
				break
			}
			pos := offset + idx

			// Check word boundaries
			before := pos == 0 || !isIdentRune(rune(lineStr[pos-1]))
			after := pos+len(word) >= len(lineStr) || !isIdentRune(rune(lineStr[pos+len(word)]))

			if before && after {
				startCol := conv.byteColToUTF16(lineIdx, pos)
				endCol := conv.byteColToUTF16(lineIdx, pos+len(word))
				kind := protocol.DocumentHighlightKindText
				highlights = append(highlights, protocol.DocumentHighlight{
					Range: protocol.Range{
						Start: protocol.Position{Line: uint32(lineIdx), Character: startCol},
						End:   protocol.Position{Line: uint32(lineIdx), Character: endCol},
					},
					Kind: &kind,
				})
			}

			offset = pos + len(word)
		}
	}

	return highlights
}
