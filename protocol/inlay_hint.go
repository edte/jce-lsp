package protocol

// InlayHint types - defined locally because GLSP v0.2.2 (protocol 3.16) doesn't include them.
// InlayHints are a 3.17 feature. We define the types and handler here.

import (
	"encoding/json"
	"fmt"

	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// InlayHintParams represents the parameters for a textDocument/inlayHint request.
type InlayHintParams struct {
	TextDocument protocol.TextDocumentIdentifier `json:"textDocument"`
	Range        protocol.Range                  `json:"range"`
}

// InlayHintKind represents the kind of an inlay hint.
type InlayHintKind int

const (
	InlayHintKindType      InlayHintKind = 1
	InlayHintKindParameter InlayHintKind = 2
)

// InlayHint represents an inlay hint to be displayed inline in the editor.
type InlayHint struct {
	Position     protocol.Position `json:"position"`
	Label        string            `json:"label"`
	Kind         *InlayHintKind    `json:"kind,omitempty"`
	PaddingLeft  *bool             `json:"paddingLeft,omitempty"`
	PaddingRight *bool             `json:"paddingRight,omitempty"`
}

// handleInlayHint handles the textDocument/inlayHint request.
// Called from the WrappedHandler since GLSP v0.2.2 doesn't support this method natively.
func (h *Handler) handleInlayHint(_ *glsp.Context, rawParams json.RawMessage) (any, error) {
	var params InlayHintParams
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, err
	}

	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return nil, nil
	}

	conv := h.converterForURI(uri)
	startLine := int(params.Range.Start.Line)
	endLine := int(params.Range.End.Line)

	var hints []InlayHint

	for _, mod := range doc.File.Modules {
		for _, s := range mod.Structs {
			for _, f := range s.Fields {
				if f.Range_.Start.Line < startLine || f.Range_.Start.Line > endLine {
					continue
				}

				// Show field tag ID after the field name
				tagLabel := fmt.Sprintf("tag %d", f.ID)
				kindType := InlayHintKindType
				pos := conv.posToProtocol(f.NameRange.End)
				hints = append(hints, InlayHint{
					Position:     pos,
					Label:        tagLabel,
					Kind:         &kindType,
					PaddingLeft:  boolPtr(true),
					PaddingRight: boolPtr(false),
				})
			}
		}

		// Show implicit enum member values
		for _, e := range mod.Enums {
			nextVal := 0
			for _, m := range e.Members {
				if m.Value != "" {
					nextVal = parseIntOr(m.Value, nextVal) + 1
				} else {
					if m.Range_.Start.Line >= startLine && m.Range_.Start.Line <= endLine {
						kindType := InlayHintKindType
						pos := conv.posToProtocol(m.NameRange.End)
						hints = append(hints, InlayHint{
							Position:     pos,
							Label:        fmt.Sprintf("= %d", nextVal),
							Kind:         &kindType,
							PaddingLeft:  boolPtr(true),
							PaddingRight: boolPtr(false),
						})
					}
					nextVal++
				}
			}
		}

		// Show param direction hints for interface operations
		for _, iface := range mod.Interfaces {
			for _, op := range iface.Operations {
				if op.Range_.Start.Line < startLine || op.Range_.Start.Line > endLine {
					continue
				}

				for _, p := range op.Params {
					if p.Name != "" {
						kindParam := InlayHintKindParameter
						pos := conv.posToProtocol(p.Range_.Start)
						label := "in:"
						if p.Direction != "" {
							label = p.Direction + ":"
						}
						hints = append(hints, InlayHint{
							Position:     pos,
							Label:        label,
							Kind:         &kindParam,
							PaddingLeft:  boolPtr(false),
							PaddingRight: boolPtr(true),
						})
					}
				}
			}
		}
	}

	// Show const values where const names are referenced in default values
	for _, mod := range doc.File.Modules {
		for _, c := range mod.Consts {
			// Find all references to this const in fields' default values
			for _, s := range mod.Structs {
				for _, f := range s.Fields {
					if f.Default == c.Name && f.Range_.Start.Line >= startLine && f.Range_.Start.Line <= endLine {
						kindType := InlayHintKindType
						// Position after the default value
						pos := conv.posToProtocol(f.Range_.End)
						hints = append(hints, InlayHint{
							Position:     pos,
							Label:        fmt.Sprintf("(%s = %s)", c.Type.String(), c.Value),
							Kind:         &kindType,
							PaddingLeft:  boolPtr(true),
							PaddingRight: boolPtr(false),
						})
					}
				}
			}
		}
	}

	return hints, nil
}

// parseIntOr parses a string as int, returning fallback on error.
func parseIntOr(s string, fallback int) int {
	val := 0
	negative := false
	i := 0
	if len(s) > 0 && s[0] == '-' {
		negative = true
		i = 1
	}
	// Handle hex
	if len(s) > i+1 && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		i += 2
		for ; i < len(s); i++ {
			ch := s[i]
			switch {
			case ch >= '0' && ch <= '9':
				val = val*16 + int(ch-'0')
			case ch >= 'a' && ch <= 'f':
				val = val*16 + int(ch-'a'+10)
			case ch >= 'A' && ch <= 'F':
				val = val*16 + int(ch-'A'+10)
			default:
				return fallback
			}
		}
	} else {
		hasDigit := false
		for ; i < len(s); i++ {
			ch := s[i]
			if ch >= '0' && ch <= '9' {
				val = val*10 + int(ch-'0')
				hasDigit = true
			} else {
				return fallback
			}
		}
		if !hasDigit {
			return fallback
		}
	}
	if negative {
		val = -val
	}
	return val
}
