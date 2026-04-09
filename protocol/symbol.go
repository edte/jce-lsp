package protocol

import (
	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func (h *Handler) documentSymbol(_ *glsp.Context, params *protocol.DocumentSymbolParams) (any, error) {
	uri := params.TextDocument.URI

	syms := h.Project.Index.AllSymbols(uri)
	if len(syms) == 0 {
		return nil, nil
	}

	conv := h.converterForURI(uri)

	var result []protocol.DocumentSymbol
	for _, sym := range syms {
		if sym.Parent != "" && sym.Kind != workspace.SymbolStruct &&
			sym.Kind != workspace.SymbolEnum && sym.Kind != workspace.SymbolInterface &&
			sym.Kind != workspace.SymbolConst {
			continue
		}

		ds := symbolToDocumentSymbol(sym, conv)
		result = append(result, ds)
	}

	return result, nil
}

func symbolToDocumentSymbol(sym *workspace.Symbol, conv *posConverter) protocol.DocumentSymbol {
	ds := protocol.DocumentSymbol{
		Name:           sym.Name,
		Kind:           symbolKindToProtocol(sym.Kind),
		Range:          conv.rangeToProtocol(sym.Range),
		SelectionRange: conv.rangeToProtocol(sym.NameRange),
	}

	if sym.Detail != "" {
		ds.Detail = strPtr(sym.Detail)
	}
	if sym.Type != "" {
		ds.Detail = strPtr(sym.Type)
	}

	for _, child := range sym.Children {
		childDS := symbolToDocumentSymbol(child, conv)
		ds.Children = append(ds.Children, childDS)
	}

	return ds
}

func symbolKindToProtocol(kind workspace.SymbolKind) protocol.SymbolKind {
	switch kind {
	case workspace.SymbolModule:
		return protocol.SymbolKindNamespace
	case workspace.SymbolStruct:
		return protocol.SymbolKindStruct
	case workspace.SymbolEnum:
		return protocol.SymbolKindEnum
	case workspace.SymbolEnumMember:
		return protocol.SymbolKindEnumMember
	case workspace.SymbolInterface:
		return protocol.SymbolKindInterface
	case workspace.SymbolOperation:
		return protocol.SymbolKindMethod
	case workspace.SymbolField:
		return protocol.SymbolKindField
	case workspace.SymbolConst:
		return protocol.SymbolKindConstant
	default:
		return protocol.SymbolKindVariable
	}
}
