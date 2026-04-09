package protocol

import (
	"sort"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

const maxWorkspaceSymbolResults = 200

// workspaceSymbol searches all symbols across the workspace matching the query.
// Supports:
//   - fuzzy matching (subsequence)
//   - prefix "#" to filter by kind: "#struct", "#enum", "#interface", "#const", "#field"
//   - results sorted: exact match > prefix match > fuzzy match
func (h *Handler) workspaceSymbol(_ *glsp.Context, params *protocol.WorkspaceSymbolParams) ([]protocol.SymbolInformation, error) {
	query := params.Query

	// Parse kind filter prefix
	kindFilter := workspace.SymbolKind(-1)
	if strings.HasPrefix(query, "#") {
		parts := strings.SplitN(query[1:], " ", 2)
		kindFilter = parseKindFilter(parts[0])
		if len(parts) > 1 {
			query = parts[1]
		} else {
			query = ""
		}
	}

	queryLower := strings.ToLower(query)

	allSyms := h.Project.Index.AllSymbolsGlobal()
	if len(allSyms) == 0 {
		return nil, nil
	}

	type scoredSymbol struct {
		sym   *workspace.Symbol
		score int // 0 = exact, 1 = prefix, 2 = fuzzy
	}

	var matches []scoredSymbol

	for _, sym := range allSyms {
		// Kind filter
		if kindFilter >= 0 && sym.Kind != kindFilter {
			continue
		}

		// Default: skip fields/params unless kind filter is active
		if kindFilter < 0 && !isWorkspaceSymbolTarget(sym.Kind) {
			continue
		}

		nameLower := strings.ToLower(sym.Name)

		// Score the match
		if queryLower == "" {
			matches = append(matches, scoredSymbol{sym, 1})
			continue
		}

		if nameLower == queryLower {
			matches = append(matches, scoredSymbol{sym, 0}) // exact
		} else if strings.HasPrefix(nameLower, queryLower) {
			matches = append(matches, scoredSymbol{sym, 1}) // prefix
		} else if fuzzyMatch(nameLower, queryLower) {
			matches = append(matches, scoredSymbol{sym, 2}) // fuzzy
		}
	}

	// Sort: exact > prefix > fuzzy, then by name length (shorter = more relevant)
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score < matches[j].score
		}
		return len(matches[i].sym.Name) < len(matches[j].sym.Name)
	})

	// Limit results
	if len(matches) > maxWorkspaceSymbolResults {
		matches = matches[:maxWorkspaceSymbolResults]
	}

	var results []protocol.SymbolInformation
	for _, m := range matches {
		sym := m.sym
		conv := h.converterForURI(sym.URI)
		info := protocol.SymbolInformation{
			Name: sym.Name,
			Kind: symbolKindToProtocol(sym.Kind),
			Location: protocol.Location{
				URI:   sym.URI,
				Range: conv.rangeToProtocol(sym.NameRange),
			},
		}

		if sym.Parent != "" {
			info.ContainerName = strPtr(sym.Parent)
		}

		results = append(results, info)
	}

	return results, nil
}

// parseKindFilter parses a kind name to SymbolKind. Returns -1 if not recognized.
func parseKindFilter(s string) workspace.SymbolKind {
	switch strings.ToLower(s) {
	case "struct", "s":
		return workspace.SymbolStruct
	case "enum", "e":
		return workspace.SymbolEnum
	case "interface", "i":
		return workspace.SymbolInterface
	case "const", "c":
		return workspace.SymbolConst
	case "module", "m":
		return workspace.SymbolModule
	case "field", "f":
		return workspace.SymbolField
	case "operation", "op":
		return workspace.SymbolOperation
	case "member":
		return workspace.SymbolEnumMember
	default:
		return -1
	}
}

// isWorkspaceSymbolTarget returns true for symbol kinds that should appear in workspace symbol search.
func isWorkspaceSymbolTarget(kind workspace.SymbolKind) bool {
	switch kind {
	case workspace.SymbolModule, workspace.SymbolStruct, workspace.SymbolEnum,
		workspace.SymbolInterface, workspace.SymbolOperation, workspace.SymbolConst,
		workspace.SymbolEnumMember:
		return true
	default:
		return false
	}
}

// fuzzyMatch checks if query is a subsequence of name (both already lowercased).
func fuzzyMatch(name, query string) bool {
	qi := 0
	for ni := 0; ni < len(name) && qi < len(query); ni++ {
		if name[ni] == query[qi] {
			qi++
		}
	}
	return qi == len(query)
}
