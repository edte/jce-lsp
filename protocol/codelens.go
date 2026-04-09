package protocol

import (
	"fmt"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// codeLens returns reference count CodeLens for each top-level declaration.
func (h *Handler) codeLens(_ *glsp.Context, params *protocol.CodeLensParams) ([]protocol.CodeLens, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	syms := h.Project.Index.AllSymbols(uri)
	if len(syms) == 0 {
		return nil, nil
	}

	// Use cached reference counts, rebuild if dirty
	if h.refCacheDirty || h.refCountCache == nil {
		h.refCountCache = h.buildRefCounts()
		h.refCacheDirty = false
	}
	refCounts := h.refCountCache

	conv := h.converterForURI(uri)
	var lenses []protocol.CodeLens

	for _, sym := range syms {
		if !isCodeLensTarget(sym.Kind) {
			continue
		}

		count := refCounts[refKey{sym.Module, sym.Name}]
		if count == 0 {
			continue
		}

		title := fmt.Sprintf("%d references", count)
		if count == 1 {
			title = "1 reference"
		}

		lenses = append(lenses, protocol.CodeLens{
			Range: conv.rangeToProtocol(sym.NameRange),
			Command: &protocol.Command{
				Title:   title,
				Command: "editor.action.showReferences",
			},
		})
	}

	// Add field count for structs and operation count for interfaces
	for _, sym := range syms {
		switch sym.Kind {
		case workspace.SymbolStruct:
			fieldCount := len(sym.Children)
			if fieldCount > 0 {
				title := fmt.Sprintf("%d fields", fieldCount)
				if fieldCount == 1 {
					title = "1 field"
				}
				lenses = append(lenses, protocol.CodeLens{
					Range: conv.rangeToProtocol(sym.NameRange),
					Command: &protocol.Command{
						Title:   title,
						Command: "editor.action.showReferences",
					},
				})
			}
		case workspace.SymbolInterface:
			opCount := len(sym.Children)
			if opCount > 0 {
				title := fmt.Sprintf("%d operations", opCount)
				if opCount == 1 {
					title = "1 operation"
				}
				lenses = append(lenses, protocol.CodeLens{
					Range: conv.rangeToProtocol(sym.NameRange),
					Command: &protocol.Command{
						Title:   title,
						Command: "editor.action.showReferences",
					},
				})
			}
		}
	}

	return lenses, nil
}

type refKey struct {
	module string
	name   string
}

// buildRefCounts scans all symbols once and returns a map of (module, name) -> reference count.
func (h *Handler) buildRefCounts() map[refKey]int {
	allSyms := h.Project.Index.AllSymbolsGlobal()
	counts := make(map[refKey]int)

	for _, sym := range allSyms {
		if sym.Type == "" {
			continue
		}

		// Extract type names referenced by this symbol
		typeNames := extractTypeNames(sym.Type)
		for _, tn := range typeNames {
			// Same module reference
			counts[refKey{sym.Module, tn}]++

			// Cross-module qualified reference: if type contains "::", count for that module
			if idx := strings.Index(sym.Type, "::"); idx >= 0 {
				parts := strings.Split(sym.Type, "::")
				if len(parts) == 2 {
					counts[refKey{strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])}]++
				}
			}
		}
	}

	return counts
}

// extractTypeNames extracts all user-defined type names from a type string.
// Handles: "Status", "vector<Status>", "map<string, UserInfo>", "Module::Type"
func extractTypeNames(typeStr string) []string {
	var names []string

	// Handle qualified names
	if idx := strings.Index(typeStr, "::"); idx >= 0 {
		after := strings.TrimSpace(typeStr[idx+2:])
		if after != "" {
			names = append(names, after)
		}
		return names
	}

	// Simple type (no generics)
	if !strings.Contains(typeStr, "<") {
		if !isBuiltinJceType(typeStr) {
			names = append(names, typeStr)
		}
		return names
	}

	// Generic: extract type params
	idx := strings.IndexByte(typeStr, '<')
	endIdx := strings.LastIndexByte(typeStr, '>')
	if idx >= 0 && endIdx > idx {
		inner := typeStr[idx+1 : endIdx]
		for _, param := range strings.Split(inner, ",") {
			param = strings.TrimSpace(param)
			// Recursively handle nested generics
			names = append(names, extractTypeNames(param)...)
		}
	}

	return names
}

var builtinJceTypes = map[string]bool{
	"bool": true, "byte": true, "short": true, "int": true, "long": true,
	"float": true, "double": true, "string": true, "void": true,
	"unsigned byte": true, "unsigned short": true, "unsigned int": true,
	"vector": true, "map": true,
}

func isBuiltinJceType(name string) bool {
	return builtinJceTypes[name]
}

// isCodeLensTarget returns true for symbol kinds that should show reference count.
func isCodeLensTarget(kind workspace.SymbolKind) bool {
	switch kind {
	case workspace.SymbolModule, workspace.SymbolStruct, workspace.SymbolEnum, workspace.SymbolInterface, workspace.SymbolConst:
		return true
	default:
		return false
	}
}
