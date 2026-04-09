package protocol

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// findSymbols looks up a word (possibly qualified like Module::Type) in the index.
func (h *Handler) findSymbols(word string) []*workspace.Symbol {
	syms := h.Project.Index.FindDefinition(word)
	if len(syms) > 0 {
		return syms
	}
	// Try the part after :: (e.g. "NS_PUSH_DEFINE::Buttons" -> "Buttons")
	if idx := strings.LastIndex(word, "::"); idx >= 0 {
		modulePart := word[:idx]
		typePart := word[idx+2:]

		// First try to find the type scoped to the module
		allDefs := h.Project.Index.FindDefinition(typePart)
		var scoped []*workspace.Symbol
		for _, s := range allDefs {
			if s.Module == modulePart {
				scoped = append(scoped, s)
			}
		}
		if len(scoped) > 0 {
			return scoped
		}

		// Fallback: return all matches for the type part
		if len(allDefs) > 0 {
			return allDefs
		}

		// Try the module part itself
		return h.Project.Index.FindDefinition(modulePart)
	}
	return nil
}

func (h *Handler) hover(_ *glsp.Context, params *protocol.HoverParams) (*protocol.Hover, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	word := getWordAtPosition(doc.Content, line, col)
	if word == "" {
		return nil, nil
	}

	// Look up in symbol index
	syms := h.findSymbols(word)
	if len(syms) == 0 {
		// Try built-in types
		if info := builtinTypeInfo(word); info != "" {
			return &protocol.Hover{
				Contents: protocol.MarkupContent{
					Kind:  protocol.MarkupKindMarkdown,
					Value: info,
				},
			}, nil
		}
		return nil, nil
	}

	// Build hover content
	var parts []string
	for _, sym := range syms {
		info := formatSymbolHover(sym)
		// Show source file if from a different file
		if sym.URI != uri {
			filename := filepath.Base(uriToFilePath(sym.URI))
			info += fmt.Sprintf("\n\n*from* `%s`", filename)
		}
		parts = append(parts, info)
	}

	return &protocol.Hover{
		Contents: protocol.MarkupContent{
			Kind:  protocol.MarkupKindMarkdown,
			Value: strings.Join(parts, "\n\n---\n\n"),
		},
	}, nil
}

func formatSymbolHover(sym *workspace.Symbol) string {
	var sb strings.Builder

	switch sym.Kind {
	case workspace.SymbolModule:
		fmt.Fprintf(&sb, "```cpp\nmodule %s\n```", sym.Name)
	case workspace.SymbolStruct:
		fmt.Fprintf(&sb, "```cpp\nstruct %s\n```", sym.Name)
		if sym.Module != "" {
			fmt.Fprintf(&sb, "\n\n*module*: `%s`", sym.Module)
		}
		if len(sym.Children) > 0 {
			sb.WriteString("\n\n**Fields:**\n")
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
		fmt.Fprintf(&sb, "```cpp\nenum %s\n```", sym.Name)
		if len(sym.Children) > 0 {
			sb.WriteString("\n\n**Members:**\n")
			for _, child := range sym.Children {
				fmt.Fprintf(&sb, "- `%s`", child.Name)
				if child.Detail != "" {
					fmt.Fprintf(&sb, " %s", child.Detail)
				}
				sb.WriteString("\n")
			}
		}
	case workspace.SymbolInterface:
		fmt.Fprintf(&sb, "```cpp\ninterface %s\n```", sym.Name)
		if len(sym.Children) > 0 {
			sb.WriteString("\n\n**Operations:**\n")
			for _, child := range sym.Children {
				fmt.Fprintf(&sb, "- `%s %s(...)`\n", child.Type, child.Name)
			}
		}
	case workspace.SymbolField:
		fmt.Fprintf(&sb, "```cpp\n%s %s\n```", sym.Type, sym.Name)
		if sym.Detail != "" {
			fmt.Fprintf(&sb, "\n\n%s", sym.Detail)
		}
	case workspace.SymbolConst:
		fmt.Fprintf(&sb, "```cpp\nconst %s %s %s\n```", sym.Type, sym.Name, sym.Detail)
	case workspace.SymbolEnumMember:
		fmt.Fprintf(&sb, "```cpp\n%s\n```", sym.Name)
		if sym.Detail != "" {
			fmt.Fprintf(&sb, " %s", sym.Detail)
		}
	case workspace.SymbolOperation:
		fmt.Fprintf(&sb, "```cpp\n%s %s(...)\n```", sym.Type, sym.Name)
	}

	if sym.Comment != "" {
		fmt.Fprintf(&sb, "\n\n%s", sym.Comment)
	}

	return sb.String()
}

func builtinTypeInfo(name string) string {
	types := map[string]string{
		"bool":   "**bool** - Boolean type (true/false)",
		"byte":   "**byte** - 8-bit signed integer",
		"short":  "**short** - 16-bit signed integer",
		"int":    "**int** - 32-bit signed integer",
		"long":   "**long** - 64-bit signed integer",
		"float":  "**float** - 32-bit floating point",
		"double": "**double** - 64-bit floating point",
		"string": "**string** - UTF-8 string",
		"vector": "**vector\\<T\\>** - Dynamic array of type T",
		"map":    "**map\\<K, V\\>** - Key-value mapping",
		"void":   "**void** - No return type",
	}
	if info, ok := types[name]; ok {
		return info
	}
	return ""
}

// getWordAtPosition extracts the word at the given line and column (UTF-16 units).
func getWordAtPosition(content string, line, utf16Col int) string {
	lines := strings.Split(content, "\n")
	if line >= len(lines) {
		return ""
	}
	lineStr := lines[line]
	// Convert UTF-16 column to byte offset
	col := utf16ColToByteCol(lineStr, uint32(utf16Col))

	// If col is at or past end of line, try the last character
	if col >= len(lineStr) {
		col = len(lineStr) - 1
	}
	if col < 0 {
		return ""
	}

	// If col is not on an identifier char, try one position back
	// (handles selectionRangeEnd which points past the last char)
	if !isQualifiedIdentByte(lineStr, col) && col > 0 && isQualifiedIdentByte(lineStr, col-1) {
		col--
	}

	// Find word boundaries, including :: for qualified names (Module::Type)
	start := col
	for start > 0 && isQualifiedIdentByte(lineStr, start-1) {
		start--
	}
	end := col
	for end < len(lineStr) && isQualifiedIdentByte(lineStr, end) {
		end++
	}

	if start == end {
		return ""
	}

	word := lineStr[start:end]
	// Trim leading/trailing ::
	word = strings.TrimPrefix(word, "::")
	word = strings.TrimSuffix(word, "::")
	return word
}

// resolveQualifiedPart extracts the part of a qualified name (Module::Type)
// that the cursor is actually on. If the cursor is on the module part,
// return just the module name; if on the type part, return the full qualified name.
func resolveQualifiedPart(content string, line, utf16Col int, fullWord string) string {
	sepIdx := strings.Index(fullWord, "::")
	if sepIdx < 0 {
		return fullWord
	}

	// Find where the full word starts in the line
	lines := strings.Split(content, "\n")
	if line >= len(lines) {
		return fullWord
	}
	lineStr := lines[line]
	col := utf16ColToByteCol(lineStr, uint32(utf16Col))

	// Walk back to find the start of the word
	start := col
	if start >= len(lineStr) {
		start = len(lineStr) - 1
	}
	if start >= 0 && !isQualifiedIdentByte(lineStr, start) && start > 0 {
		start--
	}
	for start > 0 && isQualifiedIdentByte(lineStr, start-1) {
		start--
	}

	// cursor offset within the word
	offsetInWord := col - start
	if offsetInWord < sepIdx {
		// Cursor is on the module part
		return fullWord[:sepIdx]
	}
	// Cursor is on :: or the type part, return full qualified name
	return fullWord
}

// isQualifiedIdentByte checks if the byte at pos is part of a qualified identifier (including ::).
func isQualifiedIdentByte(s string, pos int) bool {
	ch := s[pos]
	if isIdentRune(rune(ch)) {
		return true
	}
	// Allow :: as part of qualified name
	if ch == ':' && pos+1 < len(s) && s[pos+1] == ':' {
		return true
	}
	if ch == ':' && pos > 0 && s[pos-1] == ':' {
		return true
	}
	return false
}

func isIdentRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_'
}
