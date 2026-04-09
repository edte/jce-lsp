package workspace

import (
	"strings"
	"sync"

	"github.com/edte/jce-lsp/parser"
)

// SymbolKind represents the kind of a symbol.
type SymbolKind int

const (
	SymbolModule SymbolKind = iota
	SymbolStruct
	SymbolEnum
	SymbolEnumMember
	SymbolInterface
	SymbolOperation
	SymbolField
	SymbolConst
	SymbolParam
)

func (k SymbolKind) String() string {
	switch k {
	case SymbolModule:
		return "module"
	case SymbolStruct:
		return "struct"
	case SymbolEnum:
		return "enum"
	case SymbolEnumMember:
		return "enum member"
	case SymbolInterface:
		return "interface"
	case SymbolOperation:
		return "operation"
	case SymbolField:
		return "field"
	case SymbolConst:
		return "const"
	case SymbolParam:
		return "param"
	default:
		return "unknown"
	}
}

// Symbol represents a named symbol in the codebase.
type Symbol struct {
	Name       string
	Kind       SymbolKind
	Type       string // type string for fields/consts/params
	URI        string // document URI
	Range      parser.Range
	NameRange  parser.Range
	Comment    string
	Parent     string // parent symbol's qualified name (e.g., "ModuleName.StructName")
	Children   []*Symbol
	Module     string // owning module name
	Detail     string // extra detail (e.g., field ID, default value)
}

// QualifiedName returns the fully qualified name of the symbol.
func (s *Symbol) QualifiedName() string {
	if s.Parent != "" {
		return s.Parent + "." + s.Name
	}
	return s.Name
}

// Index provides symbol lookup across all documents.
type Index struct {
	mu       sync.RWMutex
	symbols  map[string][]*Symbol // URI -> symbols
	byName   map[string][]*Symbol // name -> symbols (for FindDefinition)
	typeRefs map[string][]*Symbol // typeName -> symbols that reference it (inverted index)
}

// NewIndex creates a new symbol index.
func NewIndex() *Index {
	return &Index{
		symbols:  make(map[string][]*Symbol),
		byName:   make(map[string][]*Symbol),
		typeRefs: make(map[string][]*Symbol),
	}
}

// Update rebuilds the symbol index for a document.
func (idx *Index) Update(doc *Document) {
	if doc.File == nil {
		return
	}

	symbols := extractSymbols(doc.URI, doc.File)

	idx.mu.Lock()
	defer idx.mu.Unlock()

	// Remove old entries for this URI from secondary indexes
	if old, ok := idx.symbols[doc.URI]; ok {
		idx.removeFromSecondaryIndexes(doc.URI, old)
	}

	idx.symbols[doc.URI] = symbols

	// Rebuild secondary indexes for new symbols
	for _, s := range symbols {
		idx.byName[s.Name] = append(idx.byName[s.Name], s)
		if s.Type != "" {
			for _, tn := range extractReferencedTypes(s.Type) {
				idx.typeRefs[tn] = append(idx.typeRefs[tn], s)
			}
		}
	}
}

func (idx *Index) removeFromSecondaryIndexes(uri string, symbols []*Symbol) {
	for _, s := range symbols {
		idx.byName[s.Name] = removeByURI(idx.byName[s.Name], uri)
		if len(idx.byName[s.Name]) == 0 {
			delete(idx.byName, s.Name)
		}
		if s.Type != "" {
			for _, tn := range extractReferencedTypes(s.Type) {
				idx.typeRefs[tn] = removeByURI(idx.typeRefs[tn], uri)
				if len(idx.typeRefs[tn]) == 0 {
					delete(idx.typeRefs, tn)
				}
			}
		}
	}
}

func removeByURI(syms []*Symbol, uri string) []*Symbol {
	n := 0
	for _, s := range syms {
		if s.URI != uri {
			syms[n] = s
			n++
		}
	}
	return syms[:n]
}

// extractReferencedTypes extracts type names from a type string.
func extractReferencedTypes(typeStr string) []string {
	if idx := strings.Index(typeStr, "::"); idx >= 0 {
		after := strings.TrimSpace(typeStr[idx+2:])
		if after != "" {
			return []string{after, typeStr}
		}
		return nil
	}
	if !strings.Contains(typeStr, "<") {
		if !isBuiltinType(typeStr) {
			return []string{typeStr}
		}
		return nil
	}
	start := strings.IndexByte(typeStr, '<')
	end := strings.LastIndexByte(typeStr, '>')
	if start >= 0 && end > start {
		inner := typeStr[start+1 : end]
		var names []string
		for _, param := range strings.Split(inner, ",") {
			param = strings.TrimSpace(param)
			names = append(names, extractReferencedTypes(param)...)
		}
		return names
	}
	return nil
}

var builtinTypeSet = map[string]bool{
	"bool": true, "byte": true, "short": true, "int": true, "long": true,
	"float": true, "double": true, "string": true, "void": true,
	"unsigned byte": true, "unsigned short": true, "unsigned int": true,
	"vector": true, "map": true,
}

func isBuiltinType(name string) bool {
	return builtinTypeSet[name]
}

// Remove removes all symbols for a document.
func (idx *Index) Remove(uri string) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if old, ok := idx.symbols[uri]; ok {
		idx.removeFromSecondaryIndexes(uri, old)
	}
	delete(idx.symbols, uri)
}

// FindDefinition finds the definition of a symbol by name using the name index.
func (idx *Index) FindDefinition(name string) []*Symbol {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.byName[name]
}

// FindReferences finds all references to a symbol name (including in type positions).
func (idx *Index) FindReferences(name string) []*Symbol {
	return idx.FindReferencesInModule(name, "")
}

// FindReferencesInModule finds references scoped to a module using the inverted index.
func (idx *Index) FindReferencesInModule(name, module string) []*Symbol {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	var results []*Symbol

	// Direct name matches
	for _, s := range idx.byName[name] {
		if module == "" || s.Module == module {
			results = append(results, s)
		}
	}

	// Type references via inverted index
	for _, s := range idx.typeRefs[name] {
		if module == "" || s.Module == module {
			results = append(results, s)
		}
	}

	// Cross-module qualified references (Module::Type)
	if module != "" {
		qualified := module + "::" + name
		for _, s := range idx.typeRefs[qualified] {
			results = append(results, s)
		}
	}

	return results
}

// FindAtPosition finds the symbol at the given position in the given document.
func (idx *Index) FindAtPosition(uri string, line, col int) *Symbol {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	syms, ok := idx.symbols[uri]
	if !ok {
		return nil
	}

	// Find the most specific (deepest) symbol at the position
	var best *Symbol
	for _, s := range syms {
		if posInRange(line, col, s.NameRange) {
			if best == nil || isMoreSpecific(s, best) {
				best = s
			}
		}
	}

	// Also check if we're on a type reference in a field
	if best == nil {
		for _, s := range syms {
			if posInRange(line, col, s.Range) {
				if best == nil || isMoreSpecific(s, best) {
					best = s
				}
			}
		}
	}

	return best
}

// AllSymbols returns all symbols in the given document.
func (idx *Index) AllSymbols(uri string) []*Symbol {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.symbols[uri]
}

// AllSymbolsGlobal returns all symbols across all documents.
func (idx *Index) AllSymbolsGlobal() []*Symbol {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	var all []*Symbol
	for _, syms := range idx.symbols {
		all = append(all, syms...)
	}
	return all
}

// extractSymbols extracts all symbols from a parsed JCE file.
func extractSymbols(uri string, file *parser.File) []*Symbol {
	var symbols []*Symbol

	for _, mod := range file.Modules {
		modSym := &Symbol{
			Name:      mod.Name,
			Kind:      SymbolModule,
			URI:       uri,
			Range:     mod.Range_,
			NameRange: mod.NameRange,
			Comment:   mod.Comment,
			Module:    mod.Name,
		}
		symbols = append(symbols, modSym)

		// Structs
		for _, s := range mod.Structs {
			structSym := &Symbol{
				Name:      s.Name,
				Kind:      SymbolStruct,
				URI:       uri,
				Range:     s.Range_,
				NameRange: s.NameRange,
				Comment:   s.Comment,
				Parent:    mod.Name,
				Module:    mod.Name,
			}
			symbols = append(symbols, structSym)
			modSym.Children = append(modSym.Children, structSym)

			for _, f := range s.Fields {
				fieldSym := &Symbol{
					Name:      f.Name,
					Kind:      SymbolField,
					Type:      f.Type.String(),
					URI:       uri,
					Range:     f.Range_,
					NameRange: f.NameRange,
					Comment:   f.Comment,
					Parent:    mod.Name + "." + s.Name,
					Module:    mod.Name,
					Detail:    formatFieldDetail(f),
				}
				symbols = append(symbols, fieldSym)
				structSym.Children = append(structSym.Children, fieldSym)
			}
		}

		// Enums
		for _, e := range mod.Enums {
			enumSym := &Symbol{
				Name:      e.Name,
				Kind:      SymbolEnum,
				URI:       uri,
				Range:     e.Range_,
				NameRange: e.NameRange,
				Comment:   e.Comment,
				Parent:    mod.Name,
				Module:    mod.Name,
			}
			symbols = append(symbols, enumSym)
			modSym.Children = append(modSym.Children, enumSym)

			for _, m := range e.Members {
				memberSym := &Symbol{
					Name:      m.Name,
					Kind:      SymbolEnumMember,
					URI:       uri,
					Range:     m.Range_,
					NameRange: m.NameRange,
					Comment:   m.Comment,
					Parent:    mod.Name + "." + e.Name,
					Module:    mod.Name,
				}
				if m.Value != "" {
					memberSym.Detail = "= " + m.Value
				}
				symbols = append(symbols, memberSym)
				enumSym.Children = append(enumSym.Children, memberSym)
			}
		}

		// Interfaces
		for _, i := range mod.Interfaces {
			ifaceSym := &Symbol{
				Name:      i.Name,
				Kind:      SymbolInterface,
				URI:       uri,
				Range:     i.Range_,
				NameRange: i.NameRange,
				Comment:   i.Comment,
				Parent:    mod.Name,
				Module:    mod.Name,
			}
			symbols = append(symbols, ifaceSym)
			modSym.Children = append(modSym.Children, ifaceSym)

			for _, op := range i.Operations {
				opSym := &Symbol{
					Name:      op.Name,
					Kind:      SymbolOperation,
					Type:      op.ReturnType.String(),
					URI:       uri,
					Range:     op.Range_,
					NameRange: op.NameRange,
					Comment:   op.Comment,
					Parent:    mod.Name + "." + i.Name,
					Module:    mod.Name,
				}
				symbols = append(symbols, opSym)
				ifaceSym.Children = append(ifaceSym.Children, opSym)
			}
		}

		// Constants
		for _, c := range mod.Consts {
			constSym := &Symbol{
				Name:      c.Name,
				Kind:      SymbolConst,
				Type:      c.Type.String(),
				URI:       uri,
				Range:     c.Range_,
				NameRange: c.NameRange,
				Comment:   c.Comment,
				Parent:    mod.Name,
				Module:    mod.Name,
				Detail:    "= " + c.Value,
			}
			symbols = append(symbols, constSym)
			modSym.Children = append(modSym.Children, constSym)
		}
	}

	return symbols
}

func formatFieldDetail(f *parser.Field) string {
	var parts []string
	parts = append(parts, f.Modifier)
	if f.Default != "" {
		parts = append(parts, "default: "+f.Default)
	}
	return strings.Join(parts, ", ")
}

func containsTypeName(typeStr, name string) bool {
	// Simple check: type contains the name as a word
	return strings.Contains(typeStr, name)
}

func posInRange(line, col int, r parser.Range) bool {
	if line < r.Start.Line || line > r.End.Line {
		return false
	}
	if line == r.Start.Line && col < r.Start.Column {
		return false
	}
	if line == r.End.Line && col > r.End.Column {
		return false
	}
	return true
}

func isMoreSpecific(a, b *Symbol) bool {
	// A is more specific if it has a deeper nesting (longer parent path)
	return len(a.Parent) > len(b.Parent)
}
