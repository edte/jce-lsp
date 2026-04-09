package protocol

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// completionData is stored in CompletionItem.Data for lazy resolve.
type completionData struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (h *Handler) completionResolve(_ *glsp.Context, params *protocol.CompletionItem) (*protocol.CompletionItem, error) {
	if params.Data == nil {
		return params, nil
	}

	raw, err := json.Marshal(params.Data)
	if err != nil {
		return params, nil
	}

	var data completionData
	if err := json.Unmarshal(raw, &data); err != nil {
		return params, nil
	}

	syms := h.Project.Index.FindDefinition(data.Name)
	if len(syms) == 0 {
		return params, nil
	}

	// Build detailed documentation from the first matching symbol
	sym := syms[0]
	doc := buildCompletionDoc(sym)
	if doc != "" {
		markup := protocol.MarkupContent{
			Kind:  protocol.MarkupKindMarkdown,
			Value: doc,
		}
		params.Documentation = &markup
	}

	return params, nil
}

// buildCompletionDoc builds detailed markdown documentation for a symbol.
func buildCompletionDoc(sym *workspace.Symbol) string {
	var sb strings.Builder

	switch sym.Kind {
	case workspace.SymbolStruct:
		fmt.Fprintf(&sb, "```cpp\nstruct %s\n```\n", sym.Name)
		if sym.Module != "" {
			fmt.Fprintf(&sb, "*module*: `%s`\n\n", sym.Module)
		}
		if len(sym.Children) > 0 {
			sb.WriteString("**Fields:**\n")
			for _, child := range sym.Children {
				if child.Kind == workspace.SymbolField {
					fmt.Fprintf(&sb, "- `%s` %s", child.Type, child.Name)
					if child.Detail != "" {
						fmt.Fprintf(&sb, " (%s)", child.Detail)
					}
					sb.WriteString("\n")
				}
			}
		}
	case workspace.SymbolEnum:
		fmt.Fprintf(&sb, "```cpp\nenum %s\n```\n", sym.Name)
		if len(sym.Children) > 0 {
			sb.WriteString("**Members:**\n")
			for _, child := range sym.Children {
				fmt.Fprintf(&sb, "- `%s`", child.Name)
				if child.Detail != "" {
					fmt.Fprintf(&sb, " %s", child.Detail)
				}
				sb.WriteString("\n")
			}
		}
	case workspace.SymbolInterface:
		fmt.Fprintf(&sb, "```cpp\ninterface %s\n```\n", sym.Name)
		if len(sym.Children) > 0 {
			sb.WriteString("**Operations:**\n")
			for _, child := range sym.Children {
				fmt.Fprintf(&sb, "- `%s %s(...)`\n", child.Type, child.Name)
			}
		}
	case workspace.SymbolConst:
		fmt.Fprintf(&sb, "```cpp\nconst %s %s %s\n```\n", sym.Type, sym.Name, sym.Detail)
	case workspace.SymbolModule:
		fmt.Fprintf(&sb, "```cpp\nmodule %s\n```\n", sym.Name)
	default:
		return sym.Comment
	}

	if sym.Comment != "" {
		fmt.Fprintf(&sb, "\n%s", sym.Comment)
	}

	return sb.String()
}
