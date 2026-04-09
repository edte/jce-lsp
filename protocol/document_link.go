package protocol

import (
	"path/filepath"
	"strings"

	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// documentLink makes #include paths clickable links.
func (h *Handler) documentLink(_ *glsp.Context, params *protocol.DocumentLinkParams) ([]protocol.DocumentLink, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	lines := strings.Split(doc.Content, "\n")
	conv := h.converterForURI(uri)
	var links []protocol.DocumentLink

	for lineIdx, lineStr := range lines {
		// Look for #include directive
		includeIdx := strings.Index(lineStr, "#include")
		if includeIdx < 0 {
			continue
		}

		rest := lineStr[includeIdx+8:]

		// Find the path between quotes or angle brackets
		var path string
		var pathStart, pathEnd int // byte offsets in the line

		trimmed := strings.TrimLeft(rest, " \t")
		trimOffset := len(rest) - len(trimmed)
		baseOffset := includeIdx + 8 + trimOffset

		if len(trimmed) > 1 && trimmed[0] == '"' {
			end := strings.Index(trimmed[1:], "\"")
			if end >= 0 {
				path = trimmed[1 : end+1]
				pathStart = baseOffset + 1
				pathEnd = baseOffset + 1 + end
			}
		} else if len(trimmed) > 1 && trimmed[0] == '<' {
			end := strings.Index(trimmed[1:], ">")
			if end >= 0 {
				path = trimmed[1 : end+1]
				pathStart = baseOffset + 1
				pathEnd = baseOffset + 1 + end
			}
		}

		if path == "" {
			continue
		}

		// Resolve the included file path
		baseDir := filepath.Dir(uriToFilePath(uri))
		absPath := filepath.Join(baseDir, path)
		absPath, _ = filepath.Abs(absPath)
		targetURI := "file://" + absPath

		startCol := conv.byteColToUTF16(lineIdx, pathStart)
		endCol := conv.byteColToUTF16(lineIdx, pathEnd)

		target := targetURI
		links = append(links, protocol.DocumentLink{
			Range: protocol.Range{
				Start: protocol.Position{Line: uint32(lineIdx), Character: startCol},
				End:   protocol.Position{Line: uint32(lineIdx), Character: endCol},
			},
			Target:  &target,
			Tooltip: strPtr("Open " + path),
		})
	}

	return links, nil
}
