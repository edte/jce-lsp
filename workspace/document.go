package workspace

import (
	"sync"

	"github.com/edte/jce-lsp/parser"
)

// Document represents an open JCE document.
type Document struct {
	URI     string
	Content string
	Version int32
	File    *parser.File
	Errors  []*parser.ParseError
}

// Reparse parses the document content and updates the AST and errors.
func (d *Document) Reparse() {
	d.File, d.Errors = parser.Parse(d.Content)
}

// Manager manages open documents and their state.
type Manager struct {
	mu   sync.RWMutex
	docs map[string]*Document
}

// NewManager creates a new document manager.
func NewManager() *Manager {
	return &Manager{
		docs: make(map[string]*Document),
	}
}

// Open creates or updates a document.
func (m *Manager) Open(uri string, content string, version int32) *Document {
	m.mu.Lock()
	defer m.mu.Unlock()

	doc := &Document{
		URI:     uri,
		Content: content,
		Version: version,
	}
	doc.Reparse()
	m.docs[uri] = doc
	return doc
}

// Update updates a document's content.
func (m *Manager) Update(uri string, content string, version int32) *Document {
	m.mu.Lock()
	defer m.mu.Unlock()

	doc, ok := m.docs[uri]
	if !ok {
		doc = &Document{URI: uri}
		m.docs[uri] = doc
	}
	doc.Content = content
	doc.Version = version
	doc.Reparse()
	return doc
}

// Close removes a document.
func (m *Manager) Close(uri string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.docs, uri)
}

// Get returns a document by URI.
func (m *Manager) Get(uri string) *Document {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.docs[uri]
}

// All returns all open documents.
func (m *Manager) All() []*Document {
	m.mu.RLock()
	defer m.mu.RUnlock()

	docs := make([]*Document, 0, len(m.docs))
	for _, doc := range m.docs {
		docs = append(docs, doc)
	}
	return docs
}
