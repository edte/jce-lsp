package protocol

import (
	"fmt"
	"strings"

	"github.com/edte/jce-lsp/parser"
	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// semTokenCacheEntry holds cached semantic tokens for delta computation.
type semTokenCacheEntry struct {
	ResultID string
	Data     []uint32
}

// tokenInfo stores the semantic token type and modifiers for an identifier at a given offset.
type tokenInfo struct {
	tokenType uint32
	modifiers uint32
}

// computeSemanticTokens computes the semantic token data for a document.
// index is used to resolve type references to their specific kind (struct/enum/interface).
func computeSemanticTokens(doc *workspace.Document, index *workspace.Index) []uint32 {
	if doc == nil {
		return []uint32{}
	}

	lines := strings.Split(doc.Content, "\n")

	var data []uint32
	var prevLine uint32
	var prevStartChar uint32

	byteColToUTF16 := func(lineIdx int, byteCol int) uint32 {
		if lineIdx >= len(lines) {
			return uint32(byteCol)
		}
		line := lines[lineIdx]
		if byteCol > len(line) {
			byteCol = len(line)
		}
		return utf16Len(line[:byteCol])
	}

	byteLenToUTF16 := func(lineIdx int, byteCol int, byteLength int) uint32 {
		if lineIdx >= len(lines) {
			return uint32(byteLength)
		}
		line := lines[lineIdx]
		end := byteCol + byteLength
		if end > len(line) {
			end = len(line)
		}
		if byteCol > len(line) {
			return uint32(byteLength)
		}
		return utf16Len(line[byteCol:end])
	}

	encode := func(line, byteCol, byteLength, tokenType, modifiers uint32) {
		col16 := byteColToUTF16(int(line), int(byteCol))
		len16 := byteLenToUTF16(int(line), int(byteCol), int(byteLength))

		deltaLine := line - prevLine
		var deltaStartChar uint32
		if deltaLine == 0 {
			deltaStartChar = col16 - prevStartChar
		} else {
			deltaStartChar = col16
		}
		data = append(data, deltaLine, deltaStartChar, len16, tokenType, modifiers)
		prevLine = line
		prevStartChar = col16
	}

	lexer := parser.NewLexer(doc.Content)
	allTokens := lexer.Tokenize()

	// Collect identifier positions from AST for precise token classification
	identPositions := collectIdentPositions(doc.File, index)

	for _, tok := range allTokens {
		line := uint32(tok.Pos.Line)
		col := uint32(tok.Pos.Column)
		byteLen := uint32(tok.End.Offset - tok.Pos.Offset)
		if byteLen == 0 {
			continue
		}

		switch tok.Type {
		// Comments
		case parser.TokenLineComment:
			encode(line, col, byteLen, TokenTypeComment, 0)
		case parser.TokenBlockComment:
			encode(line, col, byteLen, TokenTypeComment, 0)

		// Declaration keywords
		case parser.TokenModule:
			encode(line, col, 6, TokenTypeKeyword, TokenModDeclaration)
		case parser.TokenStruct:
			encode(line, col, 6, TokenTypeKeyword, TokenModDeclaration)
		case parser.TokenEnum:
			encode(line, col, 4, TokenTypeKeyword, TokenModDeclaration)
		case parser.TokenInterface:
			encode(line, col, 9, TokenTypeKeyword, TokenModDeclaration)
		case parser.TokenConst:
			encode(line, col, 5, TokenTypeKeyword, TokenModDeclaration)

		// Modifier keywords → use "modifier" token type
		case parser.TokenKey:
			encode(line, col, 3, TokenTypeModifier, 0)
		case parser.TokenRouteKey:
			encode(line, col, 8, TokenTypeModifier, 0)
		case parser.TokenRequire:
			encode(line, col, 7, TokenTypeModifier, 0)
		case parser.TokenOptional:
			encode(line, col, 8, TokenTypeModifier, 0)
		case parser.TokenOut:
			encode(line, col, 3, TokenTypeModifier, 0)

		// Boolean keywords
		case parser.TokenTrue:
			encode(line, col, 4, TokenTypeKeyword, 0)
		case parser.TokenFalse:
			encode(line, col, 5, TokenTypeKeyword, 0)

		// Builtin types → type + defaultLibrary modifier
		case parser.TokenBool:
			encode(line, col, 4, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenByte:
			encode(line, col, 4, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenShort:
			encode(line, col, 5, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenInt_:
			encode(line, col, 3, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenLong:
			encode(line, col, 4, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenFloat_:
			encode(line, col, 5, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenDouble:
			encode(line, col, 6, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenString_:
			encode(line, col, 6, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenVector:
			encode(line, col, 6, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenMap:
			encode(line, col, 3, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenVoid:
			encode(line, col, 4, TokenTypeType, TokenModDefaultLibrary)
		case parser.TokenUnsigned:
			encode(line, col, 8, TokenTypeType, TokenModDefaultLibrary)

		// Number literals
		case parser.TokenInt, parser.TokenFloat, parser.TokenHexInt:
			encode(line, col, uint32(len(tok.Value)), TokenTypeNumber, 0)

		// String literals
		case parser.TokenString:
			encode(line, col, byteLen, TokenTypeString, 0)

		// Identifiers: use AST-derived position map for precise classification
		case parser.TokenIdent:
			if info, ok := identPositions[tok.Pos.Offset]; ok {
				encode(line, col, uint32(len(tok.Value)), info.tokenType, info.modifiers)
			} else {
				encode(line, col, uint32(len(tok.Value)), TokenTypeVariable, 0)
			}

		// Include directive → macro
		case parser.TokenInclude:
			encode(line, col, byteLen, TokenTypeMacro, 0)

		// Operators
		case parser.TokenLAngle:
			encode(line, col, 1, TokenTypeOperator, 0)
		case parser.TokenRAngle:
			encode(line, col, 1, TokenTypeOperator, 0)
		case parser.TokenAssign:
			encode(line, col, 1, TokenTypeOperator, 0)
		}
	}

	return data
}

// collectIdentPositions collects token info for all identifiers from the AST.
// Returns a map from byte offset to tokenInfo for precise classification.
func collectIdentPositions(file *parser.File, index *workspace.Index) map[int]tokenInfo {
	positions := make(map[int]tokenInfo)
	if file == nil {
		return positions
	}

	for _, mod := range file.Modules {
		// Module name → namespace + declaration
		positions[mod.NameRange.Start.Offset] = tokenInfo{
			tokenType: TokenTypeNamespace,
			modifiers: TokenModDeclaration | TokenModDefinition,
		}

		// Structs
		for _, s := range mod.Structs {
			// Struct declaration name
			positions[s.NameRange.Start.Offset] = tokenInfo{
				tokenType: TokenTypeStruct,
				modifiers: TokenModDeclaration | TokenModDefinition,
			}

			for _, f := range s.Fields {
				// Field name → property + declaration
				positions[f.NameRange.Start.Offset] = tokenInfo{
					tokenType: TokenTypeProperty,
					modifiers: TokenModDeclaration,
				}
				// Field type references
				addTypeRefOffsets(positions, &f.Type, index)
			}
		}

		// Enums
		for _, e := range mod.Enums {
			// Enum declaration name
			positions[e.NameRange.Start.Offset] = tokenInfo{
				tokenType: TokenTypeEnum,
				modifiers: TokenModDeclaration | TokenModDefinition,
			}

			for _, m := range e.Members {
				// Enum member name → enumMember + declaration
				positions[m.NameRange.Start.Offset] = tokenInfo{
					tokenType: TokenTypeEnumMember,
					modifiers: TokenModDeclaration,
				}
			}
		}

		// Interfaces
		for _, iface := range mod.Interfaces {
			// Interface declaration name
			positions[iface.NameRange.Start.Offset] = tokenInfo{
				tokenType: TokenTypeInterface,
				modifiers: TokenModDeclaration | TokenModDefinition,
			}

			for _, op := range iface.Operations {
				// Operation name → method + declaration
				positions[op.NameRange.Start.Offset] = tokenInfo{
					tokenType: TokenTypeMethod,
					modifiers: TokenModDeclaration,
				}
				// Return type
				addTypeRefOffsets(positions, &op.ReturnType, index)
				// Parameters
				for _, p := range op.Params {
					// Parameter name → parameter
					if p.Name != "" && p.Range_.Start.Offset > 0 {
						// param name offset: after direction + type, at the name position
						nameOffset := findParamNameOffset(p)
						if nameOffset > 0 {
							positions[nameOffset] = tokenInfo{
								tokenType: TokenTypeParameter,
								modifiers: 0,
							}
						}
					}
					addTypeRefOffsets(positions, &p.Type, index)
				}
			}
		}

		// Constants
		for _, c := range mod.Consts {
			// Const name → variable + readonly + static
			positions[c.NameRange.Start.Offset] = tokenInfo{
				tokenType: TokenTypeVariable,
				modifiers: TokenModDeclaration | TokenModReadonly | TokenModStatic,
			}
			addTypeRefOffsets(positions, &c.Type, index)
		}
	}

	return positions
}

// findParamNameOffset computes the byte offset of a parameter's name.
// The Param AST node has Range_ covering the whole param, and Type with its range.
// The name comes after the type, so we use Type.Range_.End offset + skip whitespace.
func findParamNameOffset(p *parser.Param) int {
	if p.Name == "" {
		return 0
	}
	// The name starts after the type ends. We use the type's end offset
	// and add 1 for the space between type and name.
	// This is an approximation — for exact offset we'd need parser support.
	typeEnd := p.Type.Range_.End.Offset
	if typeEnd > 0 {
		return typeEnd + 1 // +1 for the space after type
	}
	return 0
}

// addTypeRefOffsets adds type reference positions with resolved token types.
// For user-defined types, it queries the index to determine if it's a struct, enum, or interface.
func addTypeRefOffsets(positions map[int]tokenInfo, t *parser.TypeExpr, index *workspace.Index) {
	if t.Name == "" || isBuiltinJceType(t.Name) ||
		t.Name == "unsigned int" || t.Name == "unsigned short" || t.Name == "unsigned byte" {
		// Skip builtin types (they're handled by lexer token types)
	} else {
		// User-defined type reference: resolve to specific kind
		tt := resolveTypeTokenType(t.Name, index)
		positions[t.Range_.Start.Offset] = tokenInfo{
			tokenType: tt,
			modifiers: 0,
		}
	}

	// Recurse into generic type parameters
	for _, p := range t.Params {
		addTypeRefOffsets(positions, p, index)
	}
}

// resolveTypeTokenType determines the token type for a user-defined type reference
// by looking up the symbol index.
func resolveTypeTokenType(name string, index *workspace.Index) uint32 {
	if index == nil {
		return TokenTypeClass
	}

	// Handle qualified names (Module::Type)
	lookupName := name
	if idx := strings.LastIndex(name, "::"); idx >= 0 {
		lookupName = name[idx+2:]
	}

	syms := index.FindDefinition(lookupName)
	if len(syms) == 0 {
		return TokenTypeClass // fallback
	}

	// Use the kind of the first match
	switch syms[0].Kind {
	case workspace.SymbolStruct:
		return TokenTypeStruct
	case workspace.SymbolEnum:
		return TokenTypeEnum
	case workspace.SymbolInterface:
		return TokenTypeInterface
	default:
		return TokenTypeClass
	}
}

// semanticTokensFull returns all semantic tokens for a document.
func (h *Handler) semanticTokensFull(_ *glsp.Context, params *protocol.SemanticTokensParams) (*protocol.SemanticTokens, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)

	data := computeSemanticTokens(doc, h.Project.Index)

	// Cache for delta support
	h.semTokenCounter++
	resultID := fmt.Sprintf("%d", h.semTokenCounter)
	h.semTokenCache[uri] = &semTokenCacheEntry{
		ResultID: resultID,
		Data:     data,
	}

	return &protocol.SemanticTokens{
		ResultID: &resultID,
		Data:     data,
	}, nil
}

// semanticTokensFullDelta returns semantic tokens delta for a document.
func (h *Handler) semanticTokensFullDelta(_ *glsp.Context, params *protocol.SemanticTokensDeltaParams) (any, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)

	newData := computeSemanticTokens(doc, h.Project.Index)

	// Generate new result ID
	h.semTokenCounter++
	newResultID := fmt.Sprintf("%d", h.semTokenCounter)

	// Look up the previous cached data
	prev, ok := h.semTokenCache[uri]

	// Update cache
	h.semTokenCache[uri] = &semTokenCacheEntry{
		ResultID: newResultID,
		Data:     newData,
	}

	// If no previous data or previous result ID doesn't match, return full tokens
	if !ok || prev.ResultID != params.PreviousResultID {
		return &protocol.SemanticTokens{
			ResultID: &newResultID,
			Data:     newData,
		}, nil
	}

	// Compute delta between old and new token data
	edits := computeSemanticTokenEdits(prev.Data, newData)

	return &protocol.SemanticTokensDelta{
		ResultId: &newResultID,
		Edits:    edits,
	}, nil
}

// computeSemanticTokenEdits computes the minimal set of edits to transform old into new.
func computeSemanticTokenEdits(oldData, newData []uint32) []protocol.SemanticTokensEdit {
	// Find the first difference
	prefixLen := 0
	minLen := len(oldData)
	if len(newData) < minLen {
		minLen = len(newData)
	}
	for prefixLen < minLen && oldData[prefixLen] == newData[prefixLen] {
		prefixLen++
	}

	// If identical, no edits
	if prefixLen == len(oldData) && prefixLen == len(newData) {
		return []protocol.SemanticTokensEdit{}
	}

	// Find the last difference (from the end)
	suffixLen := 0
	for suffixLen < minLen-prefixLen &&
		oldData[len(oldData)-1-suffixLen] == newData[len(newData)-1-suffixLen] {
		suffixLen++
	}

	// Build a single edit that covers the changed region
	deleteCount := uint32(len(oldData) - prefixLen - suffixLen)
	insertStart := prefixLen
	insertEnd := len(newData) - suffixLen

	var insertData []uint32
	if insertEnd > insertStart {
		insertData = newData[insertStart:insertEnd]
	}

	start := uint32(prefixLen)
	return []protocol.SemanticTokensEdit{
		{
			Start:       start,
			DeleteCount: deleteCount,
			Data:        insertData,
		},
	}
}
