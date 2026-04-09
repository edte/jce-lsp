package protocol

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// codeAction provides quick fixes and refactoring actions.
func (h *Handler) codeAction(_ *glsp.Context, params *protocol.CodeActionParams) (any, error) {
	uri := params.TextDocument.URI
	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return nil, nil
	}

	var actions []protocol.CodeAction

	// Check diagnostics for actionable fixes
	for _, diag := range params.Context.Diagnostics {
		actions = append(actions, h.diagnosticActions(uri, doc, diag)...)
	}

	// Context-aware actions based on cursor position
	line := int(params.Range.Start.Line)
	col := int(params.Range.Start.Character)
	actions = append(actions, h.cursorActions(uri, doc, line, col)...)

	return actions, nil
}

// diagnosticActions returns code actions for a specific diagnostic.
func (h *Handler) diagnosticActions(uri string, doc *workspace.Document, diag protocol.Diagnostic) []protocol.CodeAction {
	var actions []protocol.CodeAction

	msg := diag.Message

	// "undefined type 'Foo'" -> suggest adding #include for files that define it
	if strings.HasPrefix(msg, "undefined type '") {
		typeName := msg[len("undefined type '") : len(msg)-1]
		actions = append(actions, h.suggestIncludeForType(uri, doc, typeName, diag)...)
		actions = append(actions, suggestCreateStruct(doc, typeName, diag)...)
	}

	// "undefined module 'Foo'" -> suggest adding #include
	if strings.HasPrefix(msg, "undefined module '") {
		moduleName := msg[len("undefined module '") : len(msg)-1]
		actions = append(actions, h.suggestIncludeForModule(uri, doc, moduleName, diag)...)
	}

	// "duplicate field ID N" -> suggest next available ID
	if strings.HasPrefix(msg, "duplicate field ID ") {
		actions = append(actions, suggestFixDuplicateID(doc, diag)...)
	}

	// "unused include 'xxx'" -> suggest removing the include line
	if strings.HasPrefix(msg, "unused include '") {
		actions = append(actions, suggestRemoveInclude(doc, diag)...)
	}

	// "not continuous" -> suggest reordering field IDs
	if strings.Contains(msg, "not continuous") {
		actions = append(actions, h.suggestReorderFieldIDs(doc, diag)...)
	}

	// "struct 'X' has no fields" -> suggest adding a template field
	if strings.HasPrefix(msg, "struct '") && strings.HasSuffix(msg, "' has no fields") {
		actions = append(actions, suggestAddField(doc, diag)...)
	}

	return actions
}

// suggestIncludeForType suggests adding #include for a file that defines the given type.
func (h *Handler) suggestIncludeForType(uri string, doc *workspace.Document, typeName string, diag protocol.Diagnostic) []protocol.CodeAction {
	// Find where this type is defined
	syms := h.Project.Index.FindDefinition(typeName)
	if len(syms) == 0 {
		return nil
	}

	var actions []protocol.CodeAction
	seen := make(map[string]bool)

	for _, sym := range syms {
		if sym.URI == uri {
			continue // Already in this file
		}
		if !isDeclarationKind(sym.Kind) {
			continue
		}

		includePath := computeIncludePath(uri, sym.URI)
		if includePath == "" || seen[includePath] {
			continue
		}
		seen[includePath] = true

		edit := buildAddIncludeEdit(uri, doc, includePath)
		if edit == nil {
			continue
		}

		kind := protocol.CodeActionKindQuickFix
		actions = append(actions, protocol.CodeAction{
			Title:       fmt.Sprintf("Add #include \"%s\"", includePath),
			Kind:        &kind,
			Diagnostics: []protocol.Diagnostic{diag},
			Edit:        edit,
		})
	}

	return actions
}

// suggestIncludeForModule suggests adding #include for a file that defines the given module.
func (h *Handler) suggestIncludeForModule(uri string, doc *workspace.Document, moduleName string, diag protocol.Diagnostic) []protocol.CodeAction {
	syms := h.Project.Index.FindDefinition(moduleName)
	if len(syms) == 0 {
		return nil
	}

	var actions []protocol.CodeAction
	seen := make(map[string]bool)

	for _, sym := range syms {
		if sym.URI == uri || sym.Kind != workspace.SymbolModule {
			continue
		}

		includePath := computeIncludePath(uri, sym.URI)
		if includePath == "" || seen[includePath] {
			continue
		}
		seen[includePath] = true

		edit := buildAddIncludeEdit(uri, doc, includePath)
		if edit == nil {
			continue
		}

		kind := protocol.CodeActionKindQuickFix
		actions = append(actions, protocol.CodeAction{
			Title:       fmt.Sprintf("Add #include \"%s\"", includePath),
			Kind:        &kind,
			Diagnostics: []protocol.Diagnostic{diag},
			Edit:        edit,
		})
	}

	return actions
}

// suggestFixDuplicateID suggests changing a duplicate field ID to the next available one.
func suggestFixDuplicateID(doc *workspace.Document, diag protocol.Diagnostic) []protocol.CodeAction {
	if doc.File == nil {
		return nil
	}

	// Find the max field ID in the struct containing this diagnostic
	diagLine := int(diag.Range.Start.Line)
	maxID := -1

	for _, mod := range doc.File.Modules {
		for _, s := range mod.Structs {
			if s.Range_.Start.Line > diagLine || s.Range_.End.Line < diagLine {
				continue
			}
			for _, f := range s.Fields {
				if f.ID > maxID {
					maxID = f.ID
				}
			}
		}
	}

	if maxID < 0 {
		return nil
	}

	nextID := maxID + 1

	// Find the field at the diagnostic line and replace its ID
	lines := strings.Split(doc.Content, "\n")
	if diagLine >= len(lines) {
		return nil
	}
	lineStr := lines[diagLine]
	trimmed := strings.TrimSpace(lineStr)

	// Parse the leading number
	numEnd := 0
	for numEnd < len(trimmed) && trimmed[numEnd] >= '0' && trimmed[numEnd] <= '9' {
		numEnd++
	}
	if numEnd == 0 {
		return nil
	}

	// Find the start of the number in the original line
	leadingSpaces := len(lineStr) - len(trimmed)

	conv := newPosConverter(doc.Content)
	startCol := conv.byteColToUTF16(diagLine, leadingSpaces)
	endCol := conv.byteColToUTF16(diagLine, leadingSpaces+numEnd)

	kind := protocol.CodeActionKindQuickFix
	return []protocol.CodeAction{
		{
			Title:       fmt.Sprintf("Change field ID to %d", nextID),
			Kind:        &kind,
			Diagnostics: []protocol.Diagnostic{diag},
			Edit: &protocol.WorkspaceEdit{
				Changes: map[string][]protocol.TextEdit{
					doc.URI: {
						{
							Range: protocol.Range{
								Start: protocol.Position{Line: uint32(diagLine), Character: startCol},
								End:   protocol.Position{Line: uint32(diagLine), Character: endCol},
							},
							NewText: fmt.Sprintf("%d", nextID),
						},
					},
				},
			},
		},
	}
}

// cursorActions returns code actions based on cursor position.
func (h *Handler) cursorActions(uri string, doc *workspace.Document, line, col int) []protocol.CodeAction {
	var actions []protocol.CodeAction

	sym := h.Project.Index.FindAtPosition(uri, line, col)
	if sym == nil {
		return nil
	}

	// Generate "Extract to new file" for structs/enums/interfaces
	if sym.Kind == workspace.SymbolStruct || sym.Kind == workspace.SymbolEnum || sym.Kind == workspace.SymbolInterface {
		kind := protocol.CodeActionKindRefactorExtract
		actions = append(actions, protocol.CodeAction{
			Title: fmt.Sprintf("Generate field tag comments for %s", sym.Name),
			Kind:  &kind,
		})
	}

	// Offer "Reorder field IDs" when cursor is on a struct
	if sym.Kind == workspace.SymbolStruct {
		kind2 := protocol.CodeActionKindSource
		actions = append(actions, protocol.CodeAction{
			Title: fmt.Sprintf("Reorder field IDs in '%s'", sym.Name),
			Kind:  &kind2,
		})
	}

	return actions
}

// suggestCreateStruct suggests creating a new struct definition in the current module.
func suggestCreateStruct(doc *workspace.Document, typeName string, diag protocol.Diagnostic) []protocol.CodeAction {
	if doc.File == nil || len(doc.File.Modules) == 0 {
		return nil
	}
	// Find the end of the current module (before };)
	mod := doc.File.Modules[0]
	insertLine := mod.Range_.End.Line
	if insertLine == 0 {
		return nil
	}

	newText := fmt.Sprintf("\n    struct %s\n    {\n        0 require string name;\n    };\n", typeName)

	kind := protocol.CodeActionKindQuickFix
	return []protocol.CodeAction{
		{
			Title:       fmt.Sprintf("Create struct '%s'", typeName),
			Kind:        &kind,
			Diagnostics: []protocol.Diagnostic{diag},
			Edit: &protocol.WorkspaceEdit{
				Changes: map[string][]protocol.TextEdit{
					doc.URI: {
						{
							Range: protocol.Range{
								Start: protocol.Position{Line: uint32(insertLine), Character: 0},
								End:   protocol.Position{Line: uint32(insertLine), Character: 0},
							},
							NewText: newText,
						},
					},
				},
			},
		},
	}
}

// suggestRemoveInclude suggests removing an unused include line.
func suggestRemoveInclude(doc *workspace.Document, diag protocol.Diagnostic) []protocol.CodeAction {
	startLine := diag.Range.Start.Line
	kind := protocol.CodeActionKindQuickFix
	return []protocol.CodeAction{
		{
			Title:       "Remove unused include",
			Kind:        &kind,
			Diagnostics: []protocol.Diagnostic{diag},
			Edit: &protocol.WorkspaceEdit{
				Changes: map[string][]protocol.TextEdit{
					doc.URI: {
						{
							Range: protocol.Range{
								Start: protocol.Position{Line: startLine, Character: 0},
								End:   protocol.Position{Line: startLine + 1, Character: 0},
							},
							NewText: "",
						},
					},
				},
			},
		},
	}
}

// suggestReorderFieldIDs suggests reordering field IDs to be continuous (0, 1, 2, ...).
func (h *Handler) suggestReorderFieldIDs(doc *workspace.Document, diag protocol.Diagnostic) []protocol.CodeAction {
	if doc.File == nil {
		return nil
	}

	diagLine := int(diag.Range.Start.Line)
	conv := newPosConverter(doc.Content)

	for _, mod := range doc.File.Modules {
		for _, s := range mod.Structs {
			if int(conv.byteColToUTF16(s.NameRange.Start.Line, s.NameRange.Start.Column)) != int(diag.Range.Start.Character) {
				if s.NameRange.Start.Line != diagLine {
					continue
				}
			}

			var edits []protocol.TextEdit
			lines := strings.Split(doc.Content, "\n")

			for i, f := range s.Fields {
				if f.ID == i {
					continue
				}
				fLine := f.Range_.Start.Line
				if fLine >= len(lines) {
					continue
				}
				lineStr := lines[fLine]
				trimmed := strings.TrimSpace(lineStr)

				numEnd := 0
				for numEnd < len(trimmed) && trimmed[numEnd] >= '0' && trimmed[numEnd] <= '9' {
					numEnd++
				}
				if numEnd == 0 {
					continue
				}

				leadingSpaces := len(lineStr) - len(trimmed)
				startCol := conv.byteColToUTF16(fLine, leadingSpaces)
				endCol := conv.byteColToUTF16(fLine, leadingSpaces+numEnd)

				edits = append(edits, protocol.TextEdit{
					Range: protocol.Range{
						Start: protocol.Position{Line: uint32(fLine), Character: startCol},
						End:   protocol.Position{Line: uint32(fLine), Character: endCol},
					},
					NewText: fmt.Sprintf("%d", i),
				})
			}

			if len(edits) == 0 {
				continue
			}

			kind := protocol.CodeActionKindQuickFix
			return []protocol.CodeAction{
				{
					Title:       fmt.Sprintf("Reorder field IDs in '%s' (0, 1, 2, ...)", s.Name),
					Kind:        &kind,
					Diagnostics: []protocol.Diagnostic{diag},
					Edit: &protocol.WorkspaceEdit{
						Changes: map[string][]protocol.TextEdit{
							doc.URI: edits,
						},
					},
				},
			}
		}
	}
	return nil
}

// suggestAddField suggests adding a template field to an empty struct.
func suggestAddField(doc *workspace.Document, diag protocol.Diagnostic) []protocol.CodeAction {
	insertLine := diag.Range.Start.Line + 2 // After "struct Name\n{"
	newText := "        0 require string name;\n"

	kind := protocol.CodeActionKindQuickFix
	return []protocol.CodeAction{
		{
			Title:       "Add template field",
			Kind:        &kind,
			Diagnostics: []protocol.Diagnostic{diag},
			Edit: &protocol.WorkspaceEdit{
				Changes: map[string][]protocol.TextEdit{
					doc.URI: {
						{
							Range: protocol.Range{
								Start: protocol.Position{Line: insertLine, Character: 0},
								End:   protocol.Position{Line: insertLine, Character: 0},
							},
							NewText: newText,
						},
					},
				},
			},
		},
	}
}

// computeIncludePath computes the relative path from fromURI's directory to toURI.
func computeIncludePath(fromURI, toURI string) string {
	fromPath := uriToFilePath(fromURI)
	toPath := uriToFilePath(toURI)

	fromDir := filepath.Dir(fromPath)
	relPath, err := filepath.Rel(fromDir, toPath)
	if err != nil {
		return filepath.Base(toPath)
	}

	return relPath
}

// buildAddIncludeEdit creates a WorkspaceEdit that adds an #include directive at the top of the file.
func buildAddIncludeEdit(uri string, doc *workspace.Document, includePath string) *protocol.WorkspaceEdit {
	// Check if this include already exists
	if doc.File != nil {
		for _, inc := range doc.File.Includes {
			if inc.Path == includePath {
				return nil
			}
		}
	}

	// Insert after the last existing #include, or at line 0
	insertLine := uint32(0)
	if doc.File != nil && len(doc.File.Includes) > 0 {
		lastInc := doc.File.Includes[len(doc.File.Includes)-1]
		insertLine = uint32(lastInc.Range_.End.Line + 1)
	}

	newText := fmt.Sprintf("#include \"%s\"\n", includePath)

	return &protocol.WorkspaceEdit{
		Changes: map[string][]protocol.TextEdit{
			uri: {
				{
					Range: protocol.Range{
						Start: protocol.Position{Line: insertLine, Character: 0},
						End:   protocol.Position{Line: insertLine, Character: 0},
					},
					NewText: newText,
				},
			},
		},
	}
}
