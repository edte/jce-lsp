package protocol

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func (h *Handler) definition(_ *glsp.Context, params *protocol.DefinitionParams) (any, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	// Check if cursor is on an #include line -> jump to the included file
	if loc := h.tryIncludeDefinition(doc, uri, line); loc != nil {
		return *loc, nil
	}

	word := getWordAtPosition(doc.Content, line, col)
	if word == "" {
		return nil, nil
	}

	// For qualified names (Module::Type), determine which part the cursor is on
	word = resolveQualifiedPart(doc.Content, line, col, word)

	// If cursor is on a field/param name, stay at current position
	if sym := h.Project.Index.FindAtPosition(uri, line, col); sym != nil {
		if (sym.Kind == workspace.SymbolField || sym.Kind == workspace.SymbolParam) && sym.Name == word {
			conv := h.converterForURI(uri)
			return protocol.Location{
				URI:   uri,
				Range: conv.rangeToProtocol(sym.NameRange),
			}, nil
		}
	}

	syms := h.findSymbols(word)
	if len(syms) == 0 {
		return h.currentLocation(uri, params.Position), nil
	}

	// Prioritize: current file > include-reachable > others
	if len(syms) > 1 {
		var local []*workspace.Symbol
		for _, s := range syms {
			if s.URI == uri {
				local = append(local, s)
			}
		}
		if len(local) > 0 {
			syms = local
		} else {
			reachable := h.Project.ReachableURIs(uri)
			var included []*workspace.Symbol
			for _, s := range syms {
				if reachable[s.URI] {
					included = append(included, s)
				}
			}
			if len(included) > 0 {
				syms = included
			}
		}
	}

	if len(syms) == 1 {
		sym := syms[0]
		conv := h.converterForURI(sym.URI)
		return protocol.Location{
			URI:   sym.URI,
			Range: conv.rangeToProtocol(sym.NameRange),
		}, nil
	}

	var locations []protocol.Location
	for _, sym := range syms {
		conv := h.converterForURI(sym.URI)
		locations = append(locations, protocol.Location{
			URI:   sym.URI,
			Range: conv.rangeToProtocol(sym.NameRange),
		})
	}
	return locations, nil
}

func (h *Handler) currentLocation(uri string, pos protocol.Position) protocol.Location {
	return protocol.Location{
		URI:   uri,
		Range: protocol.Range{Start: pos, End: pos},
	}
}

// tryIncludeDefinition checks if the given line contains an #include directive
// (including in comments) and returns a Location pointing to the included file.
func (h *Handler) tryIncludeDefinition(doc *workspace.Document, uri string, line int) *protocol.Location {
	lines := strings.Split(doc.Content, "\n")
	if line >= len(lines) {
		return nil
	}

	lineStr := lines[line]

	// Match #include "path" or #include <path>, even inside comments
	var path string
	if idx := strings.Index(lineStr, "#include"); idx >= 0 {
		rest := strings.TrimSpace(lineStr[idx+8:])
		if len(rest) > 1 {
			if rest[0] == '"' {
				if end := strings.Index(rest[1:], "\""); end >= 0 {
					path = rest[1 : end+1]
				}
			} else if rest[0] == '<' {
				if end := strings.Index(rest[1:], ">"); end >= 0 {
					path = rest[1 : end+1]
				}
			}
		}
	}

	if path == "" {
		return nil
	}

	baseDir := filepath.Dir(uriToFilePath(uri))
	absPath := filepath.Join(baseDir, path)
	absPath, _ = filepath.Abs(absPath)
	targetURI := "file://" + absPath

	return &protocol.Location{
		URI: targetURI,
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 0, Character: 0},
		},
	}
}

func uriToFilePath(uri string) string {
	if strings.HasPrefix(uri, "file://") {
		u, err := url.Parse(uri)
		if err == nil {
			return u.Path
		}
	}
	return uri
}
