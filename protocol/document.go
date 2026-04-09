package protocol

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/edte/jce-lsp/parser"
	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// didOpen handles textDocument/didOpen notification.
func (h *Handler) didOpen(ctx *glsp.Context, params *protocol.DidOpenTextDocumentParams) error {
	uri := params.TextDocument.URI
	content := params.TextDocument.Text
	version := params.TextDocument.Version

	h.Project.OpenDocument(uri, content, version)
	h.refCacheDirty = true
	h.publishDiagnostics(ctx, uri)
	return nil
}

// didChange handles textDocument/didChange notification.
func (h *Handler) didChange(ctx *glsp.Context, params *protocol.DidChangeTextDocumentParams) error {
	uri := params.TextDocument.URI
	version := params.TextDocument.Version

	// We use full sync, so take the last content change
	if len(params.ContentChanges) > 0 {
		last := params.ContentChanges[len(params.ContentChanges)-1]
		if change, ok := last.(protocol.TextDocumentContentChangeEventWhole); ok {
			h.Project.UpdateDocument(uri, change.Text, version)
			h.refCacheDirty = true
		}
	}

	h.publishDiagnostics(ctx, uri)
	return nil
}

// didClose handles textDocument/didClose notification.
func (h *Handler) didClose(_ *glsp.Context, params *protocol.DidCloseTextDocumentParams) error {
	h.Project.CloseDocument(params.TextDocument.URI)
	return nil
}

// didSave handles textDocument/didSave notification.
func (h *Handler) didSave(ctx *glsp.Context, params *protocol.DidSaveTextDocumentParams) error {
	uri := params.TextDocument.URI
	if params.Text != nil {
		h.Project.UpdateDocument(uri, *params.Text, 0)
		h.refCacheDirty = true
	}

	h.publishDiagnostics(ctx, uri)
	return nil
}

// publishDiagnostics sends diagnostic information to the client.
func (h *Handler) publishDiagnostics(ctx *glsp.Context, uri string) {
	doc := h.Project.Docs.Get(uri)
	if doc == nil {
		return
	}

	conv := newPosConverter(doc.Content)

	var diagnostics []protocol.Diagnostic = make([]protocol.Diagnostic, 0)
	for _, err := range doc.Errors {
		severity := protocol.DiagnosticSeverityError
		startPos := conv.posToProtocol(err.Pos)
		endPos := startPos
		endPos.Character++
		diagnostics = append(diagnostics, protocol.Diagnostic{
			Range: protocol.Range{
				Start: startPos,
				End:   endPos,
			},
			Severity: &severity,
			Source:   strPtr(ServerName),
			Message:  err.Message,
		})
	}

	// Check for duplicate field IDs
	if doc.File != nil {
		// Collect all known type names for reference validation
		knownTypes := map[string]bool{
			"bool": true, "byte": true, "short": true, "int": true,
			"long": true, "float": true, "double": true, "string": true,
			"vector": true, "map": true, "void": true,
			"unsigned int": true, "unsigned short": true, "unsigned byte": true,
		}
		for _, mod := range doc.File.Modules {
			knownTypes[mod.Name] = true
			for _, s := range mod.Structs {
				knownTypes[s.Name] = true
			}
			for _, e := range mod.Enums {
				knownTypes[e.Name] = true
			}
			for _, i := range mod.Interfaces {
				knownTypes[i.Name] = true
			}
		}
		// Also include types from other indexed files
		for _, sym := range h.Project.Index.AllSymbolsGlobal() {
			if sym.Kind == workspace.SymbolModule || sym.Kind == workspace.SymbolStruct || sym.Kind == workspace.SymbolEnum || sym.Kind == workspace.SymbolInterface {
				knownTypes[sym.Name] = true
			}
		}

		// Check include files exist
		for _, inc := range doc.File.Includes {
			baseDir := filepath.Dir(uriToFilePath(uri))
			incPath := filepath.Join(baseDir, inc.Path)
			if _, err := os.Stat(incPath); os.IsNotExist(err) {
				severity := protocol.DiagnosticSeverityError
				diagnostics = append(diagnostics, protocol.Diagnostic{
					Range:    conv.rangeToProtocol(inc.Range_),
					Severity: &severity,
					Source:   strPtr(ServerName),
					Message:  fmt.Sprintf("included file '%s' not found", inc.Path),
				})
			}
		}

		// Check unused includes
		if len(doc.File.Includes) > 0 && len(doc.File.Modules) > 0 {
			// Collect all type names referenced in this file
			referencedTypes := make(map[string]bool)
			for _, mod := range doc.File.Modules {
				for _, s := range mod.Structs {
					for _, f := range s.Fields {
						collectTypeNames(&f.Type, referencedTypes)
					}
				}
				for _, iface := range mod.Interfaces {
					for _, op := range iface.Operations {
						collectTypeNames(&op.ReturnType, referencedTypes)
						for _, p := range op.Params {
							collectTypeNames(&p.Type, referencedTypes)
						}
					}
				}
			}

			for _, inc := range doc.File.Includes {
				baseDir := filepath.Dir(uriToFilePath(uri))
				incPath := filepath.Join(baseDir, inc.Path)
				incURI := "file://" + incPath
				if absPath, err := filepath.Abs(incPath); err == nil {
					incURI = "file://" + absPath
				}

				// Check if any symbol from this include is referenced
				incSyms := h.Project.Index.AllSymbols(incURI)
				used := false
				for _, sym := range incSyms {
					if isDeclarationKind(sym.Kind) && referencedTypes[sym.Name] {
						used = true
						break
					}
				}
				if !used && len(incSyms) > 0 {
					severity := protocol.DiagnosticSeverityHint
					diagnostics = append(diagnostics, protocol.Diagnostic{
						Range:    conv.rangeToProtocol(inc.Range_),
						Severity: &severity,
						Source:   strPtr(ServerName),
						Message:  fmt.Sprintf("unused include '%s'", inc.Path),
						Tags:     []protocol.DiagnosticTag{protocol.DiagnosticTagUnnecessary},
					})
				}
			}
		}

		for _, mod := range doc.File.Modules {
			for _, s := range mod.Structs {
				seen := make(map[int]string)
				for _, f := range s.Fields {
					// Check duplicate field IDs
					if prev, exists := seen[f.ID]; exists {
						severity := protocol.DiagnosticSeverityError
						diagnostics = append(diagnostics, protocol.Diagnostic{
							Range:    conv.rangeToProtocol(f.Range_),
							Severity: &severity,
							Source:   strPtr(ServerName),
							Message:  fmt.Sprintf("duplicate field ID %d, already used by '%s'", f.ID, prev),
						})
					}
					seen[f.ID] = f.Name

					// Check field ID range
					if f.ID < 0 || f.ID > 255 {
						severity := protocol.DiagnosticSeverityError
						diagnostics = append(diagnostics, protocol.Diagnostic{
							Range:    conv.rangeToProtocol(f.Range_),
							Severity: &severity,
							Source:   strPtr(ServerName),
							Message:  fmt.Sprintf("field ID %d out of range (must be 0-255)", f.ID),
						})
					}

					// Check default value type mismatch
					if f.Default != "" {
						if mismatch := checkDefaultValueType(f.Type.Name, f.Default); mismatch != "" {
							severity := protocol.DiagnosticSeverityWarning
							diagnostics = append(diagnostics, protocol.Diagnostic{
								Range:    conv.rangeToProtocol(f.Range_),
								Severity: &severity,
								Source:   strPtr(ServerName),
								Message:  mismatch,
							})
						}
					}

					// Check nested generic depth
					if depth := typeExprDepth(&f.Type); depth > 4 {
						severity := protocol.DiagnosticSeverityWarning
						diagnostics = append(diagnostics, protocol.Diagnostic{
							Range:    conv.rangeToProtocol(f.Range_),
							Severity: &severity,
							Source:   strPtr(ServerName),
							Message:  fmt.Sprintf("deeply nested generic type (depth %d), consider simplifying", depth),
						})
					}

					// Check undefined type references
					diagnostics = append(diagnostics, checkTypeRef(f.Type, knownTypes, conv)...)
				}

				// Strict-only checks
				if h.Strict {
					// Check for non-continuous field IDs
					if len(s.Fields) > 1 {
						ids := make([]int, len(s.Fields))
						for i, f := range s.Fields {
							ids[i] = f.ID
						}
						sort.Ints(ids)
						for i := 1; i < len(ids); i++ {
							if ids[i] != ids[i-1]+1 && ids[i] != ids[i-1] {
								severity := protocol.DiagnosticSeverityWarning
								diagnostics = append(diagnostics, protocol.Diagnostic{
									Range:    conv.rangeToProtocol(s.NameRange),
									Severity: &severity,
									Source:   strPtr(ServerName),
									Message:  fmt.Sprintf("field IDs in struct '%s' are not continuous (gap between %d and %d)", s.Name, ids[i-1], ids[i]),
								})
								break
							}
						}
					}

					// Check empty struct
					if len(s.Fields) == 0 {
						severity := protocol.DiagnosticSeverityWarning
						diagnostics = append(diagnostics, protocol.Diagnostic{
							Range:    conv.rangeToProtocol(s.NameRange),
							Severity: &severity,
							Source:   strPtr(ServerName),
							Message:  fmt.Sprintf("struct '%s' has no fields", s.Name),
						})
					}
				}
			}

			// Check enums
			for _, e := range mod.Enums {
				// Check empty enum (strict only)
				if h.Strict && len(e.Members) == 0 {
					severity := protocol.DiagnosticSeverityWarning
					diagnostics = append(diagnostics, protocol.Diagnostic{
						Range:    conv.rangeToProtocol(e.NameRange),
						Severity: &severity,
						Source:   strPtr(ServerName),
						Message:  fmt.Sprintf("enum '%s' has no members", e.Name),
					})
				}
				// Check duplicate enum values
				seenVals := make(map[string]string)
				for _, m := range e.Members {
					if m.Value != "" {
						if prev, exists := seenVals[m.Value]; exists {
							severity := protocol.DiagnosticSeverityError
							diagnostics = append(diagnostics, protocol.Diagnostic{
								Range:    conv.rangeToProtocol(m.Range_),
								Severity: &severity,
								Source:   strPtr(ServerName),
								Message:  fmt.Sprintf("duplicate enum value %s, already used by '%s'", m.Value, prev),
							})
						}
						seenVals[m.Value] = m.Name
					}
				}
			}
		}

		// NOTE: "unused type" check removed — JCE is an IDL, types are typically
		// consumed by external languages (Go/C++), not within .jce files themselves.
	}

	ctx.Notify(protocol.ServerTextDocumentPublishDiagnostics, protocol.PublishDiagnosticsParams{
		URI:         uri,
		Diagnostics: diagnostics,
	})
}

func strPtr(s string) *string { return &s }

// checkTypeRef validates that all type references in a TypeExpr are defined.
func checkTypeRef(t parser.TypeExpr, known map[string]bool, conv *posConverter) []protocol.Diagnostic {
	var diags []protocol.Diagnostic

	// Skip built-in container types, check their params
	if t.Name == "vector" || t.Name == "map" {
		for _, p := range t.Params {
			diags = append(diags, checkTypeRef(*p, known, conv)...)
		}
		return diags
	}

	// Check if the type name is known
	// Support both "Type" and "Module::Type" formats
	name := t.Name
	if idx := strings.LastIndex(name, "::"); idx >= 0 {
		// For "Module::Type", both module and type must be known
		modulePart := name[:idx]
		typePart := name[idx+2:]
		if !known[modulePart] {
			severity := protocol.DiagnosticSeverityError
			diags = append(diags, protocol.Diagnostic{
				Range:    conv.rangeToProtocol(t.Range_),
				Severity: &severity,
				Source:   strPtr(ServerName),
				Message:  fmt.Sprintf("undefined module '%s'", modulePart),
			})
		}
		if !known[typePart] {
			severity := protocol.DiagnosticSeverityError
			diags = append(diags, protocol.Diagnostic{
				Range:    conv.rangeToProtocol(t.Range_),
				Severity: &severity,
				Source:   strPtr(ServerName),
				Message:  fmt.Sprintf("undefined type '%s' in module '%s'", typePart, modulePart),
			})
		}
	} else if !known[name] {
		severity := protocol.DiagnosticSeverityError
		diags = append(diags, protocol.Diagnostic{
			Range:    conv.rangeToProtocol(t.Range_),
			Severity: &severity,
			Source:   strPtr(ServerName),
			Message:  fmt.Sprintf("undefined type '%s'", name),
		})
	}

	return diags
}

// checkDefaultValueType checks if a default value is compatible with the field type.
func checkDefaultValueType(typeName, defaultVal string) string {
	switch typeName {
	case "bool":
		if defaultVal != "true" && defaultVal != "false" {
			return fmt.Sprintf("default value '%s' is not a valid bool (expected true or false)", defaultVal)
		}
	case "byte", "short", "int", "long", "unsigned byte", "unsigned short", "unsigned int":
		for i, ch := range defaultVal {
			if i == 0 && ch == '-' {
				continue
			}
			if ch < '0' || ch > '9' {
				// Allow hex
				if i == 1 && ch == 'x' {
					continue
				}
				if i > 1 && ((ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
					continue
				}
				return fmt.Sprintf("default value '%s' is not a valid integer for type '%s'", defaultVal, typeName)
			}
		}
	case "float", "double":
		// Simple check: must contain digits, may have one dot and optional 'e'/'E'
		hasDot := false
		for i, ch := range defaultVal {
			if i == 0 && ch == '-' {
				continue
			}
			if ch == '.' {
				if hasDot {
					return fmt.Sprintf("default value '%s' is not a valid float", defaultVal)
				}
				hasDot = true
				continue
			}
			if ch == 'e' || ch == 'E' || ch == '+' || ch == '-' {
				continue
			}
			if ch < '0' || ch > '9' {
				return fmt.Sprintf("default value '%s' is not a valid float", defaultVal)
			}
		}
	case "string":
		if len(defaultVal) < 2 || defaultVal[0] != '"' || defaultVal[len(defaultVal)-1] != '"' {
			return fmt.Sprintf("default value '%s' should be a quoted string", defaultVal)
		}
	}
	return ""
}

// collectTypeNames recursively collects all user-defined type names from a TypeExpr.
func collectTypeNames(t *parser.TypeExpr, names map[string]bool) {
	if t.Name != "" && !isBuiltinJceType(t.Name) {
		name := t.Name
		if idx := strings.LastIndex(name, "::"); idx >= 0 {
			names[name[idx+2:]] = true
			names[name[:idx]] = true
		} else {
			names[name] = true
		}
	}
	for _, p := range t.Params {
		collectTypeNames(p, names)
	}
}

// typeExprDepth returns the nesting depth of a generic type expression.
func typeExprDepth(t *parser.TypeExpr) int {
	if len(t.Params) == 0 {
		return 0
	}
	maxChild := 0
	for _, p := range t.Params {
		d := typeExprDepth(p)
		if d > maxChild {
			maxChild = d
		}
	}
	return maxChild + 1
}
