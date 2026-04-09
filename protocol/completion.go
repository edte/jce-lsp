package protocol

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// completionContext represents the cursor's position context in a JCE file.
type completionContext int

const (
	contextTopLevel completionContext = iota
	contextModule
	contextStruct
	contextEnum
	contextInterface
)

func (h *Handler) completion(_ *glsp.Context, params *protocol.CompletionParams) (any, error) {
	uri := params.TextDocument.URI
	line := int(params.Position.Line)
	col := int(params.Position.Character)

	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	var items []protocol.CompletionItem
	prefix := getWordAtPosition(doc.Content, line, col)
	ctx := detectCompletionContext(doc.Content, line, col)

	// Check if we're completing an #include path
	if includeItems := h.includePathCompletions(doc, line); includeItems != nil {
		return includeItems, nil
	}

	switch ctx {
	case contextTopLevel:
		items = append(items, topLevelCompletions(prefix)...)
	case contextModule:
		items = append(items, moduleBodyCompletions(prefix)...)
		items = append(items, h.symbolCompletions(uri, prefix)...)
	case contextStruct:
		items = append(items, builtinTypeCompletions(prefix)...)
		items = append(items, h.symbolCompletions(uri, prefix)...)
		items = append(items, h.contextCompletions(doc, line, col)...)
	case contextEnum:
		// No keyword completions for enum body - user types member names
	case contextInterface:
		items = append(items, builtinTypeCompletions(prefix)...)
		items = append(items, h.symbolCompletions(uri, prefix)...)
	default:
		items = append(items, keywordCompletions(prefix)...)
		items = append(items, builtinTypeCompletions(prefix)...)
		items = append(items, h.symbolCompletions(uri, prefix)...)
		items = append(items, h.contextCompletions(doc, line, col)...)
	}

	return items, nil
}

// detectCompletionContext analyzes the text around the cursor to determine
// which JCE construct (struct, enum, interface, module) we're inside.
func detectCompletionContext(content string, line, col int) completionContext {
	lines := splitLines(content)
	if line >= len(lines) {
		return contextTopLevel
	}

	// Walk backwards counting braces and looking for keywords
	braceDepth := 0
	for i := line; i >= 0; i-- {
		lineStr := lines[i]
		endCol := len(lineStr)
		if i == line {
			endCol = col
			if endCol > len(lineStr) {
				endCol = len(lineStr)
			}
		}
		for j := endCol - 1; j >= 0; j-- {
			ch := lineStr[j]
			if ch == '}' {
				braceDepth++
			} else if ch == '{' {
				braceDepth--
				if braceDepth < 0 {
					// Found the opening brace, look for the keyword before it
					for k := i; k >= 0 && k >= i-2; k-- {
						if containsWord(lines[k], "struct") {
							return contextStruct
						}
						if containsWord(lines[k], "enum") {
							return contextEnum
						}
						if containsWord(lines[k], "interface") {
							return contextInterface
						}
						if containsWord(lines[k], "module") {
							return contextModule
						}
					}
					return contextModule
				}
			}
		}
	}
	return contextTopLevel
}

func topLevelCompletions(prefix string) []protocol.CompletionItem {
	keywords := []struct {
		label   string
		detail  string
		snippet string
	}{
		{"module", "Module declaration", "module ${1:name}\n{\n\t$0\n};"},
		{"#include", "Include directive", "#include \"${1:file.jce}\""},
	}
	var items []protocol.CompletionItem
	snippetKind := protocol.InsertTextFormatSnippet
	for _, kw := range keywords {
		if prefix != "" && !hasPrefix(kw.label, prefix) {
			continue
		}
		kind := protocol.CompletionItemKindKeyword
		items = append(items, protocol.CompletionItem{
			Label:            kw.label,
			Kind:             &kind,
			Detail:           strPtr(kw.detail),
			InsertTextFormat: &snippetKind,
			InsertText:       strPtr(kw.snippet),
		})
	}
	return items
}

func moduleBodyCompletions(prefix string) []protocol.CompletionItem {
	keywords := []struct {
		label   string
		detail  string
		snippet string
	}{
		{"struct", "Struct declaration", "struct ${1:name}\n{\n\t$0\n};"},
		{"enum", "Enum declaration", "enum ${1:name}\n{\n\t$0\n};"},
		{"interface", "Interface declaration", "interface ${1:name}\n{\n\t$0\n};"},
		{"const", "Constant declaration", "const ${1:type} ${2:name} = ${3:value};"},
	}
	var items []protocol.CompletionItem
	snippetKind := protocol.InsertTextFormatSnippet
	for _, kw := range keywords {
		if prefix != "" && !hasPrefix(kw.label, prefix) {
			continue
		}
		kind := protocol.CompletionItemKindKeyword
		items = append(items, protocol.CompletionItem{
			Label:            kw.label,
			Kind:             &kind,
			Detail:           strPtr(kw.detail),
			InsertTextFormat: &snippetKind,
			InsertText:       strPtr(kw.snippet),
		})
	}
	return items
}

func keywordCompletions(prefix string) []protocol.CompletionItem {
	keywords := []struct {
		label   string
		detail  string
		snippet string
	}{
		{"module", "Module declaration", "module ${1:name} {\n\t$0\n};"},
		{"struct", "Struct declaration", "struct ${1:name} {\n\t$0\n};"},
		{"enum", "Enum declaration", "enum ${1:name} {\n\t$0\n};"},
		{"interface", "Interface declaration", "interface ${1:name} {\n\t$0\n};"},
		{"const", "Constant declaration", "const ${1:type} ${2:name} = ${3:value};"},
		{"require", "Required field modifier", "require"},
		{"optional", "Optional field modifier", "optional"},
		{"key", "Key field modifier", "key"},
		{"routekey", "Route key modifier", "routekey"},
		{"out", "Output parameter direction", "out"},
		{"#include", "Include directive", "#include \"${1:file.jce}\""},
	}

	var items []protocol.CompletionItem
	snippetKind := protocol.InsertTextFormatSnippet
	for _, kw := range keywords {
		if prefix != "" && !hasPrefix(kw.label, prefix) {
			continue
		}
		kind := protocol.CompletionItemKindKeyword
		item := protocol.CompletionItem{
			Label:            kw.label,
			Kind:             &kind,
			Detail:           strPtr(kw.detail),
			InsertTextFormat: &snippetKind,
			InsertText:       strPtr(kw.snippet),
		}
		items = append(items, item)
	}
	return items
}

func builtinTypeCompletions(prefix string) []protocol.CompletionItem {
	types := []struct {
		name    string
		detail  string
		snippet string // empty means use name as-is
	}{
		{"bool", "Boolean type", ""},
		{"byte", "8-bit integer", ""},
		{"short", "16-bit integer", ""},
		{"int", "32-bit integer", ""},
		{"long", "64-bit integer", ""},
		{"float", "32-bit float", ""},
		{"double", "64-bit float", ""},
		{"string", "UTF-8 string", ""},
		{"vector", "Dynamic array vector<T>", "vector<${1:string}>"},
		{"map", "Key-value map<K, V>", "map<${1:string}, ${2:string}>"},
		{"unsigned int", "Unsigned 32-bit integer", ""},
		{"unsigned short", "Unsigned 16-bit integer", ""},
		{"unsigned byte", "Unsigned 8-bit integer", ""},
		{"void", "No return type", ""},
	}

	var items []protocol.CompletionItem
	snippetKind := protocol.InsertTextFormatSnippet
	for _, t := range types {
		if prefix != "" && !hasPrefix(t.name, prefix) {
			continue
		}
		kind := protocol.CompletionItemKindTypeParameter
		item := protocol.CompletionItem{
			Label:  t.name,
			Kind:   &kind,
			Detail: strPtr(t.detail),
		}
		if t.snippet != "" {
			item.InsertTextFormat = &snippetKind
			item.InsertText = strPtr(t.snippet)
		}
		items = append(items, item)
	}
	return items
}

func (h *Handler) symbolCompletions(currentURI, prefix string) []protocol.CompletionItem {
	var items []protocol.CompletionItem

	for _, sym := range h.Project.Index.AllSymbolsGlobal() {
		if prefix != "" && !hasPrefix(sym.Name, prefix) {
			continue
		}

		var kind protocol.CompletionItemKind
		switch sym.Kind {
		case workspace.SymbolStruct:
			kind = protocol.CompletionItemKindStruct
		case workspace.SymbolEnum:
			kind = protocol.CompletionItemKindEnum
		case workspace.SymbolEnumMember:
			kind = protocol.CompletionItemKindEnumMember
		case workspace.SymbolInterface:
			kind = protocol.CompletionItemKindInterface
		case workspace.SymbolConst:
			kind = protocol.CompletionItemKindConstant
		case workspace.SymbolModule:
			kind = protocol.CompletionItemKindModule
		default:
			continue // skip fields, operations, params
		}

		item := protocol.CompletionItem{
			Label:  sym.Name,
			Kind:   &kind,
			Detail: strPtr(sym.Kind.String()),
		}
		// Store symbol info in Data for resolve
		data, _ := json.Marshal(completionData{Name: sym.Name, Kind: sym.Kind.String()})
		item.Data = json.RawMessage(data)
		items = append(items, item)
	}

	return items
}

func (h *Handler) contextCompletions(doc *workspace.Document, line, col int) []protocol.CompletionItem {
	// Find the next tag ID by scanning text content directly
	nextID := findNextTagFromText(doc.Content, line)
	if nextID == "" {
		return nil
	}

	var items []protocol.CompletionItem
	snippetKind := protocol.InsertTextFormatSnippet
	kind := protocol.CompletionItemKindSnippet

	items = append(items, protocol.CompletionItem{
		Label:            "require (tag " + nextID + ")",
		Kind:             &kind,
		Detail:           strPtr(nextID + " require <type> <name>;"),
		InsertTextFormat: &snippetKind,
		InsertText:       strPtr(nextID + " require ${1:string} ${2:name};"),
		FilterText:       strPtr("require"),
		SortText:         strPtr("0a"),
	})
	items = append(items, protocol.CompletionItem{
		Label:            "optional (tag " + nextID + ")",
		Kind:             &kind,
		Detail:           strPtr(nextID + " optional <type> <name>;"),
		InsertTextFormat: &snippetKind,
		InsertText:       strPtr(nextID + " optional ${1:string} ${2:name};"),
		FilterText:       strPtr("optional"),
		SortText:         strPtr("0b"),
	})

	return items
}

// includePathCompletions scans the project directory for .jce files and returns
// file path completions when the cursor is on an #include line.
func (h *Handler) includePathCompletions(doc *workspace.Document, line int) []protocol.CompletionItem {
	lines := splitLines(doc.Content)
	if line >= len(lines) {
		return nil
	}
	lineStr := lines[line]

	// Check if the current line has #include
	includeIdx := strings.Index(lineStr, "#include")
	if includeIdx < 0 {
		return nil
	}

	rest := lineStr[includeIdx+8:]
	trimmed := strings.TrimSpace(rest)
	if len(trimmed) == 0 || (trimmed[0] != '"' && trimmed[0] != '<') {
		return nil
	}

	// Get the partial path typed so far
	partial := ""
	if len(trimmed) > 1 {
		end := strings.IndexAny(trimmed[1:], "\"'>")
		if end >= 0 {
			partial = trimmed[1 : end+1]
		} else {
			partial = trimmed[1:]
		}
	}

	// Scan for .jce files
	rootDir := h.Project.RootDir
	if rootDir == "" {
		return nil
	}
	rootPath := uriToFilePath(rootDir)
	baseDir := filepath.Dir(uriToFilePath(doc.URI))

	var items []protocol.CompletionItem
	kind := protocol.CompletionItemKindFile

	filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || filepath.Ext(path) != ".jce" {
			return nil
		}
		// Skip self
		if absPath, _ := filepath.Abs(path); absPath == uriToFilePath(doc.URI) {
			return nil
		}

		relPath, err := filepath.Rel(baseDir, path)
		if err != nil {
			return nil
		}

		if partial != "" && !hasPrefix(relPath, partial) {
			return nil
		}

		items = append(items, protocol.CompletionItem{
			Label:  relPath,
			Kind:   &kind,
			Detail: strPtr("JCE file"),
		})
		return nil
	})

	return items
}

// findNextTagFromText scans the current text to find the max tag ID
// in the struct the cursor is inside, returns next ID as string.
// Pure text-based, no AST dependency.
func findNextTagFromText(content string, cursorLine int) string {
	lines := splitLines(content)
	if cursorLine >= len(lines) {
		return ""
	}

	// Walk up to find opening brace of enclosing struct
	braceDepth := 0
	structStartLine := -1
	for i := cursorLine; i >= 0; i-- {
		for j := len(lines[i]) - 1; j >= 0; j-- {
			if lines[i][j] == '}' {
				braceDepth++
			}
			if lines[i][j] == '{' {
				braceDepth--
				if braceDepth < 0 {
					// Check if this is a struct brace
					for k := i; k >= 0 && k >= i-1; k-- {
						if containsWord(lines[k], "struct") {
							structStartLine = i
							break
						}
					}
					if structStartLine < 0 {
						return ""
					}
					goto found
				}
			}
		}
	}
	return ""

found:
	// Scan from struct opening brace to cursor line for tag IDs
	maxID := -1
	for i := structStartLine + 1; i < cursorLine && i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") {
			continue
		}
		// Parse leading number as tag ID
		num := 0
		hasNum := false
		for _, ch := range line {
			if ch >= '0' && ch <= '9' {
				num = num*10 + int(ch-'0')
				hasNum = true
			} else {
				break
			}
		}
		if hasNum && num > maxID {
			maxID = num
		}
	}
	return fmt.Sprintf("%d", maxID+1)
}

func hasPrefix(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		sc := s[i]
		pc := prefix[i]
		// Case-insensitive
		if sc >= 'A' && sc <= 'Z' {
			sc += 'a' - 'A'
		}
		if pc >= 'A' && pc <= 'Z' {
			pc += 'a' - 'A'
		}
		if sc != pc {
			return false
		}
	}
	return true
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	lines = append(lines, s[start:])
	return lines
}

func containsWord(line, word string) bool {
	idx := 0
	for {
		pos := indexOf(line[idx:], word)
		if pos < 0 {
			return false
		}
		pos += idx
		// Check word boundaries
		before := pos == 0 || !isIdentRune(rune(line[pos-1]))
		after := pos+len(word) >= len(line) || !isIdentRune(rune(line[pos+len(word)]))
		if before && after {
			return true
		}
		idx = pos + 1
	}
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
