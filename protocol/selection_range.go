package protocol

import (
	"github.com/edte/jce-lsp/parser"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// selectionRange provides smart expand/shrink selection.
// Hierarchy: word -> field/member -> struct/enum/interface -> module -> file
func (h *Handler) selectionRange(_ *glsp.Context, params *protocol.SelectionRangeParams) ([]protocol.SelectionRange, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	conv := h.converterForURI(uri)
	var results []protocol.SelectionRange

	for _, pos := range params.Positions {
		line := int(pos.Line)
		col := int(pos.Character)

		sr := buildSelectionRange(doc.File, line, col, conv)
		results = append(results, sr)
	}

	return results, nil
}

// buildSelectionRange builds a nested SelectionRange chain for the given position.
func buildSelectionRange(file *parser.File, line, col int, conv *posConverter) protocol.SelectionRange {
	// Build from outermost to innermost, then chain them
	var ranges []protocol.Range

	// File-level range
	fileRange := conv.rangeToProtocol(file.Range_)
	ranges = append(ranges, fileRange)

	// Find containing module
	for _, mod := range file.Modules {
		if !posInParserRange(line, col, mod.Range_) {
			continue
		}
		ranges = append(ranges, conv.rangeToProtocol(mod.Range_))

		// Find containing struct
		for _, s := range mod.Structs {
			if !posInParserRange(line, col, s.Range_) {
				continue
			}
			ranges = append(ranges, conv.rangeToProtocol(s.Range_))

			// Find containing field
			for _, f := range s.Fields {
				if posInParserRange(line, col, f.Range_) {
					ranges = append(ranges, conv.rangeToProtocol(f.Range_))
					// Field name range (innermost)
					ranges = append(ranges, conv.rangeToProtocol(f.NameRange))
				}
			}
		}

		// Find containing enum
		for _, e := range mod.Enums {
			if !posInParserRange(line, col, e.Range_) {
				continue
			}
			ranges = append(ranges, conv.rangeToProtocol(e.Range_))

			for _, m := range e.Members {
				if posInParserRange(line, col, m.Range_) {
					ranges = append(ranges, conv.rangeToProtocol(m.Range_))
					ranges = append(ranges, conv.rangeToProtocol(m.NameRange))
				}
			}
		}

		// Find containing interface
		for _, iface := range mod.Interfaces {
			if !posInParserRange(line, col, iface.Range_) {
				continue
			}
			ranges = append(ranges, conv.rangeToProtocol(iface.Range_))

			for _, op := range iface.Operations {
				if posInParserRange(line, col, op.Range_) {
					ranges = append(ranges, conv.rangeToProtocol(op.Range_))
					ranges = append(ranges, conv.rangeToProtocol(op.NameRange))
				}
			}
		}

		// Find containing const
		for _, c := range mod.Consts {
			if posInParserRange(line, col, c.Range_) {
				ranges = append(ranges, conv.rangeToProtocol(c.Range_))
				ranges = append(ranges, conv.rangeToProtocol(c.NameRange))
			}
		}
	}

	// Chain ranges from innermost to outermost
	// ranges is ordered outermost-first, so reverse
	if len(ranges) == 0 {
		return protocol.SelectionRange{
			Range: protocol.Range{
				Start: protocol.Position{Line: uint32(line), Character: uint32(col)},
				End:   protocol.Position{Line: uint32(line), Character: uint32(col)},
			},
		}
	}

	// Build from innermost
	result := protocol.SelectionRange{
		Range: ranges[len(ranges)-1],
	}
	current := &result
	for i := len(ranges) - 2; i >= 0; i-- {
		parent := &protocol.SelectionRange{
			Range: ranges[i],
		}
		current.Parent = parent
		current = parent
	}

	return result
}

// posInParserRange checks if a position is within a parser.Range.
func posInParserRange(line, col int, r parser.Range) bool {
	if line < r.Start.Line || line > r.End.Line {
		return false
	}
	if line == r.Start.Line && col < r.Start.Column {
		return false
	}
	if line == r.End.Line && col > r.End.Column {
		return false
	}
	return true
}
