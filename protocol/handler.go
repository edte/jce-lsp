package protocol

import (
	"encoding/json"

	"github.com/edte/jce-lsp/workspace"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

const (
	ServerName    = "jce-lsp"
	ServerVersion = "0.1.0"
)

// Handler holds the LSP handler and project state.
type Handler struct {
	Protocol      protocol.Handler
	Project       *workspace.Project
	Strict        bool // enable strict diagnostics (field ID gaps, etc.)
	NoDiagnostics bool // disable all diagnostics
	refCountCache map[refKey]int
	refCacheDirty bool
	// Semantic tokens cache for delta support
	semTokenCache   map[string]*semTokenCacheEntry // URI -> cached tokens
	semTokenCounter uint64                         // monotonic counter for result IDs
}

// NewHandler creates a new LSP handler with all capabilities registered.
func NewHandler() *Handler {
	h := &Handler{
		Project:       workspace.NewProject(),
		refCacheDirty: true,
		semTokenCache: make(map[string]*semTokenCacheEntry),
	}

	h.Protocol = protocol.Handler{
		Initialize:             h.initialize,
		Initialized:            h.initialized,
		Shutdown:               h.shutdown,
		SetTrace:               h.setTrace,
		TextDocumentDidOpen:    h.didOpen,
		TextDocumentDidChange:  h.didChange,
		TextDocumentDidClose:   h.didClose,
		TextDocumentDidSave:    h.didSave,
		TextDocumentHover:      h.hover,
		TextDocumentCompletion: h.completion,
		TextDocumentDefinition: h.definition,
		TextDocumentReferences: h.references,
		TextDocumentDocumentSymbol:     h.documentSymbol,
		TextDocumentSemanticTokensFull: h.semanticTokensFull,
		TextDocumentFoldingRange:       h.foldingRange,
		TextDocumentFormatting:         h.formatting,
		TextDocumentCodeLens:           h.codeLens,
		TextDocumentDocumentHighlight:  h.documentHighlight,
		TextDocumentRename:             h.rename,
		TextDocumentPrepareRename:      h.prepareRename,
		WorkspaceSymbol:                h.workspaceSymbol,
		TextDocumentSelectionRange:     h.selectionRange,
		TextDocumentDocumentLink:       h.documentLink,
		TextDocumentSignatureHelp:      h.signatureHelp,
		TextDocumentCodeAction:         h.codeAction,
		TextDocumentTypeDefinition:     h.typeDefinition,
		CompletionItemResolve:          h.completionResolve,
		TextDocumentSemanticTokensFullDelta: h.semanticTokensFullDelta,
		TextDocumentRangeFormatting:    h.rangeFormatting,
		TextDocumentOnTypeFormatting:   h.onTypeFormatting,
		WorkspaceDidChangeWatchedFiles: h.didChangeWatchedFiles,
	}

	return h
}

func (h *Handler) initialize(_ *glsp.Context, params *protocol.InitializeParams) (any, error) {
	if params.RootURI != nil {
		h.Project.RootDir = *params.RootURI
	}

	capabilities := h.Protocol.CreateServerCapabilities()

	// Text document sync: full content on each change
	syncKind := protocol.TextDocumentSyncKindFull
	capabilities.TextDocumentSync = &protocol.TextDocumentSyncOptions{
		OpenClose: boolPtr(true),
		Change:    &syncKind,
		Save: &protocol.SaveOptions{
			IncludeText: boolPtr(true),
		},
	}

	// Hover
	capabilities.HoverProvider = true

	// Completion
	capabilities.CompletionProvider = &protocol.CompletionOptions{
		TriggerCharacters: []string{".", "<", "#"},
		ResolveProvider:   boolPtr(true),
	}

	// Definition
	capabilities.DefinitionProvider = true

	// Type Definition
	capabilities.TypeDefinitionProvider = true

	// References
	capabilities.ReferencesProvider = true

	// Document symbols
	capabilities.DocumentSymbolProvider = true

	// Semantic Tokens (with delta support)
	capabilities.SemanticTokensProvider = &protocol.SemanticTokensOptions{
		Legend: protocol.SemanticTokensLegend{
			TokenTypes:     semanticTokenTypes,
			TokenModifiers: semanticTokenModifiers,
		},
		Full: protocol.SemanticDelta{Delta: boolPtr(true)},
	}

	// Folding Range
	capabilities.FoldingRangeProvider = true

	// Formatting
	capabilities.DocumentFormattingProvider = true

	// Range Formatting
	capabilities.DocumentRangeFormattingProvider = true

	// On-Type Formatting
	capabilities.DocumentOnTypeFormattingProvider = &protocol.DocumentOnTypeFormattingOptions{
		FirstTriggerCharacter: ";",
		MoreTriggerCharacter:  []string{"}"},
	}

	// CodeLens
	capabilities.CodeLensProvider = &protocol.CodeLensOptions{}

	// Rename with prepare support
	capabilities.RenameProvider = &protocol.RenameOptions{
		PrepareProvider: boolPtr(true),
	}

	// Signature Help
	capabilities.SignatureHelpProvider = &protocol.SignatureHelpOptions{
		TriggerCharacters: []string{"("},
	}

	// Document Link
	capabilities.DocumentLinkProvider = &protocol.DocumentLinkOptions{}

	version := ServerVersion

	// Return custom result with InlayHintProvider (3.17 feature not in GLSP v0.2.2)
	return initializeResultWithInlayHints{
		InitializeResult: protocol.InitializeResult{
			Capabilities: capabilities,
			ServerInfo: &protocol.InitializeResultServerInfo{
				Name:    ServerName,
				Version: &version,
			},
		},
		InlayHintProvider: true,
	}, nil
}

func (h *Handler) initialized(_ *glsp.Context, _ *protocol.InitializedParams) error {
	if h.Project.RootDir != "" {
		go h.Project.ScanDirectory(h.Project.RootDir)
	}
	return nil
}

func (h *Handler) shutdown(_ *glsp.Context) error {
	protocol.SetTraceValue(protocol.TraceValueOff)
	return nil
}

func (h *Handler) setTrace(_ *glsp.Context, params *protocol.SetTraceParams) error {
	protocol.SetTraceValue(params.Value)
	return nil
}

func boolPtr(b bool) *bool { return &b }

// initializeResultWithInlayHints wraps InitializeResult to add inlayHintProvider capability.
type initializeResultWithInlayHints struct {
	protocol.InitializeResult
	InlayHintProvider bool `json:"-"` // handled via custom MarshalJSON
}

func (r initializeResultWithInlayHints) MarshalJSON() ([]byte, error) {
	// Marshal the base result, then inject inlayHintProvider into capabilities
	type Alias initializeResultWithInlayHints
	data, err := json.Marshal(struct {
		Capabilities json.RawMessage `json:"capabilities"`
		ServerInfo   any             `json:"serverInfo,omitempty"`
	}{
		ServerInfo: r.InitializeResult.ServerInfo,
	})
	if err != nil {
		return nil, err
	}

	// Marshal capabilities separately
	capData, err := json.Marshal(r.InitializeResult.Capabilities)
	if err != nil {
		return nil, err
	}

	// Inject inlayHintProvider into capabilities JSON
	var capMap map[string]json.RawMessage
	if err := json.Unmarshal(capData, &capMap); err != nil {
		return nil, err
	}
	if r.InlayHintProvider {
		capMap["inlayHintProvider"] = json.RawMessage("true")
	}

	capData, err = json.Marshal(capMap)
	if err != nil {
		return nil, err
	}

	// Rebuild the result
	var resultMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &resultMap); err != nil {
		return nil, err
	}
	resultMap["capabilities"] = capData

	return json.Marshal(resultMap)
}

// WrappedHandler wraps the GLSP protocol.Handler to support custom methods (e.g., textDocument/inlayHint).
type WrappedHandler struct {
	Inner   *protocol.Handler
	Handler *Handler
}

// Handle implements glsp.Handler. It intercepts custom methods and delegates the rest.
func (w *WrappedHandler) Handle(context *glsp.Context) (r any, validMethod bool, validParams bool, err error) {
	switch context.Method {
	case "textDocument/inlayHint":
		validMethod = true
		validParams = true
		r, err = w.Handler.handleInlayHint(context, context.Params)
		return
	default:
		return w.Inner.Handle(context)
	}
}

// converterForURI returns a posConverter for the document at the given URI.
func (h *Handler) converterForURI(uri string) *posConverter {
	doc := h.Project.Docs.Get(uri)
	if doc != nil {
		return newPosConverter(doc.Content)
	}
	return newPosConverter("")
}

// Semantic token types (LSP standard types that map to JCE)
var semanticTokenTypes = []string{
	"namespace",  // 0: module name
	"type",       // 1: builtin types (int, string, etc)
	"class",      // 2: user-defined type reference (fallback)
	"enum",       // 3: enum name (declaration + reference)
	"interface",  // 4: interface name (declaration + reference)
	"struct",     // 5: struct name (declaration + reference)
	"keyword",    // 6: declaration keywords (struct, enum, module, interface, const)
	"variable",   // 7: variable/const names
	"number",     // 8: numeric literals
	"string",     // 9: string literals
	"comment",    // 10: comments
	"operator",   // 11: <, >, =, etc
	"property",   // 12: struct field names
	"enumMember", // 13: enum member names
	"method",     // 14: interface operation names
	"parameter",  // 15: operation parameter names
	"macro",      // 16: #include directive
	"modifier",   // 17: require, optional, key, routekey, out
}

// Semantic token modifiers
var semanticTokenModifiers = []string{
	"declaration",    // 0: declaration site
	"definition",     // 1: definition site
	"readonly",       // 2: const values
	"static",         // 3: const declarations
	"defaultLibrary", // 4: builtin types
	"deprecated",     // 5: reserved for future use
}

// Token type indices for encoding
const (
	TokenTypeNamespace  = iota // 0
	TokenTypeType              // 1
	TokenTypeClass             // 2
	TokenTypeEnum              // 3
	TokenTypeInterface         // 4
	TokenTypeStruct            // 5
	TokenTypeKeyword           // 6
	TokenTypeVariable          // 7
	TokenTypeNumber            // 8
	TokenTypeString            // 9
	TokenTypeComment           // 10
	TokenTypeOperator          // 11
	TokenTypeProperty          // 12
	TokenTypeEnumMember        // 13
	TokenTypeMethod            // 14
	TokenTypeParameter         // 15
	TokenTypeMacro             // 16
	TokenTypeModifier          // 17
)

// Token modifier bits for encoding
const (
	TokenModDeclaration    = 1 << iota // 1
	TokenModDefinition                 // 2
	TokenModReadonly                   // 4
	TokenModStatic                     // 8
	TokenModDefaultLibrary             // 16
	TokenModDeprecated                 // 32
)
