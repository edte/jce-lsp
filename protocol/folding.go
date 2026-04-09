package protocol

import (
	"github.com/edte/jce-lsp/parser"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// foldingRange returns folding ranges for a document.
func (h *Handler) foldingRange(_ *glsp.Context, params *protocol.FoldingRangeParams) ([]protocol.FoldingRange, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	var ranges []protocol.FoldingRange

	// Fold modules
	for _, mod := range doc.File.Modules {
		r := parserRangeToFoldingRange(mod.Range_)
		kind := "region"
		r.Kind = &kind
		ranges = append(ranges, r)
	}

	// Fold structs
	for _, mod := range doc.File.Modules {
		for _, s := range mod.Structs {
			r := parserRangeToFoldingRange(s.Range_)
			kind := "region"
			r.Kind = &kind
			ranges = append(ranges, r)
		}

		// Fold enums
		for _, e := range mod.Enums {
			r := parserRangeToFoldingRange(e.Range_)
			kind := "region"
			r.Kind = &kind
			ranges = append(ranges, r)
		}

		// Fold interfaces
		for _, iface := range mod.Interfaces {
			r := parserRangeToFoldingRange(iface.Range_)
			kind := "region"
			r.Kind = &kind
			ranges = append(ranges, r)
		}
	}

	// Fold comments (block comments only)
	lexer := parser.NewLexer(doc.Content)
	tokens := lexer.Tokenize()
	for _, tok := range tokens {
		if tok.Type == parser.TokenBlockComment {
			r := protocol.FoldingRange{
				StartLine: uint32(tok.Pos.Line),
				EndLine:   uint32(tok.End.Line),
			}
			kind := "comment"
			r.Kind = &kind
			ranges = append(ranges, r)
		}
	}

	// Fold includes
	for _, inc := range doc.File.Includes {
		r := parserRangeToFoldingRange(inc.Range_)
		kind := "imports"
		r.Kind = &kind
		ranges = append(ranges, r)
	}

	return ranges, nil
}

// parserRangeToFoldingRange converts parser.Range to protocol.FoldingRange.
func parserRangeToFoldingRange(r parser.Range) protocol.FoldingRange {
	return protocol.FoldingRange{
		StartLine: uint32(r.Start.Line),
		EndLine:   uint32(r.End.Line),
	}
}
