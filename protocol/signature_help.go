package protocol

import (
	"fmt"
	"strings"

	"github.com/edte/jce-lsp/parser"
	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// signatureHelp shows interface operation signatures when typing.
func (h *Handler) signatureHelp(_ *glsp.Context, params *protocol.SignatureHelpParams) (*protocol.SignatureHelp, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	// Find the function name before the '(' that triggered this
	funcName := findFunctionNameBeforeParen(doc.Content, line, col)
	if funcName == "" {
		return nil, nil
	}

	// Look up operations matching this name
	syms := h.Project.Index.FindDefinition(funcName)
	if len(syms) == 0 {
		return nil, nil
	}

	var signatures []protocol.SignatureInformation
	for _, sym := range syms {
		if sym.Kind != workspace.SymbolOperation {
			continue
		}

		// Find the AST operation from the document containing this symbol
		op := h.findOperationAST(sym)
		sig := buildOperationSignature(sym, op)
		signatures = append(signatures, sig)
	}

	if len(signatures) == 0 {
		return nil, nil
	}

	activeSig := uint32(0)
	activeParam := findActiveParam(doc.Content, line, col)

	return &protocol.SignatureHelp{
		Signatures:      signatures,
		ActiveSignature: &activeSig,
		ActiveParameter: &activeParam,
	}, nil
}

// findOperationAST looks up the AST Operation node for a given operation symbol.
func (h *Handler) findOperationAST(sym *workspace.Symbol) *parser.Operation {
	doc := h.Project.Docs.Get(sym.URI)
	if doc == nil || doc.File == nil {
		return nil
	}

	for _, mod := range doc.File.Modules {
		for _, iface := range mod.Interfaces {
			for _, op := range iface.Operations {
				if op.Name == sym.Name &&
					op.NameRange.Start.Line == sym.NameRange.Start.Line {
					return op
				}
			}
		}
	}
	return nil
}

// buildOperationSignature builds a SignatureInformation from an operation symbol and its AST node.
func buildOperationSignature(sym *workspace.Symbol, op *parser.Operation) protocol.SignatureInformation {
	var paramInfos []protocol.ParameterInformation
	var paramLabels []string

	if op != nil {
		for _, p := range op.Params {
			paramLabel := ""
			if p.Direction != "" {
				paramLabel = p.Direction + " "
			}
			paramLabel += p.Type.String()
			if p.Name != "" {
				paramLabel += " " + p.Name
			}
			paramLabels = append(paramLabels, paramLabel)
			paramInfos = append(paramInfos, protocol.ParameterInformation{
				Label: paramLabel,
			})
		}
	}

	label := fmt.Sprintf("%s %s(%s)", sym.Type, sym.Name, strings.Join(paramLabels, ", "))

	sig := protocol.SignatureInformation{
		Label:      label,
		Parameters: paramInfos,
	}

	if sym.Comment != "" {
		doc := protocol.MarkupContent{
			Kind:  protocol.MarkupKindMarkdown,
			Value: sym.Comment,
		}
		sig.Documentation = &doc
	}

	return sig
}

// findFunctionNameBeforeParen extracts the function name before the '(' at cursor.
func findFunctionNameBeforeParen(content string, line, col int) string {
	lines := strings.Split(content, "\n")
	if line >= len(lines) {
		return ""
	}
	lineStr := lines[line]
	byteCol := utf16ColToByteCol(lineStr, uint32(col))

	// Walk backwards from cursor to find '('
	parenPos := -1
	for i := byteCol - 1; i >= 0; i-- {
		ch := lineStr[i]
		if ch == '(' {
			parenPos = i
			break
		}
		// If we hit something that's not whitespace/comma/paren/identifier, stop
		if ch != ' ' && ch != '\t' && ch != ',' && ch != ')' &&
			!isIdentRune(rune(ch)) && !(ch >= '0' && ch <= '9') {
			break
		}
	}

	if parenPos < 0 {
		return ""
	}

	// Extract the word just before '('
	end := parenPos
	for end > 0 && (lineStr[end-1] == ' ' || lineStr[end-1] == '\t') {
		end--
	}
	start := end
	for start > 0 && isIdentRune(rune(lineStr[start-1])) {
		start--
	}

	if start == end {
		return ""
	}

	return lineStr[start:end]
}

// findActiveParam counts commas before cursor position to determine active parameter index.
func findActiveParam(content string, line, col int) uint32 {
	lines := strings.Split(content, "\n")
	if line >= len(lines) {
		return 0
	}
	lineStr := lines[line]
	byteCol := utf16ColToByteCol(lineStr, uint32(col))

	// Find the opening paren
	depth := 0
	commas := uint32(0)
	for i := byteCol - 1; i >= 0; i-- {
		ch := lineStr[i]
		if ch == ')' {
			depth++
		} else if ch == '(' {
			if depth == 0 {
				break
			}
			depth--
		} else if ch == ',' && depth == 0 {
			commas++
		}
	}

	return commas
}
