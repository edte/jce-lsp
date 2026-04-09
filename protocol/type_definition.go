package protocol

import (
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func (h *Handler) typeDefinition(_ *glsp.Context, params *protocol.TypeDefinitionParams) (any, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	// Find the symbol at the cursor position
	sym := h.Project.Index.FindAtPosition(uri, line, col)
	if sym == nil {
		return nil, nil
	}

	// Only handle fields and params — they have a Type to jump to
	var typeName string
	switch sym.Kind {
	case workspace.SymbolField, workspace.SymbolParam:
		typeName = sym.Type
	case workspace.SymbolOperation:
		// For operations, jump to the return type
		typeName = sym.Type
	default:
		return nil, nil
	}

	if typeName == "" {
		return nil, nil
	}

	// Extract the primary user-defined type name from the type string
	// e.g. "vector<UserInfo>" -> "UserInfo", "map<string, Status>" -> "Status"
	targetName := extractPrimaryTypeName(typeName)
	if targetName == "" {
		return nil, nil
	}

	syms := h.findSymbols(targetName)
	if len(syms) == 0 {
		return nil, nil
	}

	if len(syms) == 1 {
		conv := h.converterForURI(syms[0].URI)
		return protocol.Location{
			URI:   syms[0].URI,
			Range: conv.rangeToProtocol(syms[0].NameRange),
		}, nil
	}

	var locations []protocol.Location
	for _, s := range syms {
		conv := h.converterForURI(s.URI)
		locations = append(locations, protocol.Location{
			URI:   s.URI,
			Range: conv.rangeToProtocol(s.NameRange),
		})
	}
	return locations, nil
}

// extractPrimaryTypeName extracts the first user-defined type name from a type string.
// "UserInfo" -> "UserInfo"
// "vector<UserInfo>" -> "UserInfo"
// "map<string, UserInfo>" -> "UserInfo"
// "Module::Type" -> "Module::Type"
// "int" -> "" (builtin)
func extractPrimaryTypeName(typeStr string) string {
	// Handle qualified names
	if strings.Contains(typeStr, "::") {
		return typeStr
	}

	// Simple type (no generics)
	if !strings.Contains(typeStr, "<") {
		if isBuiltinJceType(typeStr) {
			return ""
		}
		return typeStr
	}

	// Generic type: extract inner type params and find the first user-defined one
	start := strings.IndexByte(typeStr, '<')
	end := strings.LastIndexByte(typeStr, '>')
	if start < 0 || end <= start {
		return ""
	}

	inner := typeStr[start+1 : end]
	for _, param := range strings.Split(inner, ",") {
		param = strings.TrimSpace(param)
		name := extractPrimaryTypeName(param)
		if name != "" {
			return name
		}
	}

	return ""
}
