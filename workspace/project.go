package workspace

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Project manages a multi-file JCE project.
type Project struct {
	RootDir    string
	Docs       *Manager
	Index      *Index
	mu         sync.RWMutex
	userOpened map[string]bool // URIs explicitly opened by user (via didOpen)
}

// NewProject creates a new project rooted at the given directory.
func NewProject() *Project {
	return &Project{
		Docs:       NewManager(),
		Index:      NewIndex(),
		userOpened: make(map[string]bool),
	}
}

// OpenDocument opens a document and indexes it.
func (p *Project) OpenDocument(uri, content string, version int32) {
	p.mu.Lock()
	p.userOpened[uri] = true
	p.mu.Unlock()

	doc := p.Docs.Open(uri, content, version)
	p.Index.Update(doc)
	p.resolveIncludes(doc, map[string]bool{uri: true})
}

// UpdateDocument updates a document and re-indexes it.
func (p *Project) UpdateDocument(uri, content string, version int32) {
	doc := p.Docs.Update(uri, content, version)
	p.Index.Update(doc)
}

// CloseDocument closes a document opened by the user.
// Include-loaded documents are kept in the index.
func (p *Project) CloseDocument(uri string) {
	p.mu.Lock()
	delete(p.userOpened, uri)
	p.mu.Unlock()

	// Only remove from docs manager (stop tracking changes),
	// but keep the index so other files can still reference its symbols.
	p.Docs.Close(uri)
}

// resolveIncludes loads included files that aren't already open.
func (p *Project) resolveIncludes(doc *Document, visited map[string]bool) {
	if doc.File == nil {
		return
	}

	baseDir := filepath.Dir(uriToPath(doc.URI))

	for _, inc := range doc.File.Includes {
		incPath := filepath.Join(baseDir, inc.Path)
		incURI := pathToURI(incPath)

		// Skip circular includes
		if visited[incURI] {
			continue
		}

		// Skip if already loaded
		if p.Docs.Get(incURI) != nil {
			continue
		}

		// Try to read from disk
		content, err := os.ReadFile(incPath)
		if err != nil {
			continue
		}

		visited[incURI] = true
		incDoc := p.Docs.Open(incURI, string(content), 0)
		p.Index.Update(incDoc)
		// Recursively resolve includes
		p.resolveIncludes(incDoc, visited)
	}
}

// ReachableURIs returns the set of URIs reachable from the given URI via #include (including itself).
func (p *Project) ReachableURIs(uri string) map[string]bool {
	reachable := map[string]bool{uri: true}
	p.collectIncludes(uri, reachable)
	return reachable
}

func (p *Project) collectIncludes(uri string, visited map[string]bool) {
	doc := p.Docs.Get(uri)
	if doc == nil || doc.File == nil {
		return
	}
	baseDir := filepath.Dir(uriToPath(uri))
	for _, inc := range doc.File.Includes {
		incPath := filepath.Join(baseDir, inc.Path)
		incURI := pathToURI(incPath)
		if !visited[incURI] {
			visited[incURI] = true
			p.collectIncludes(incURI, visited)
		}
	}
}

var excludeDirs = map[string]bool{
	".git": true, ".svn": true, ".hg": true,
	"node_modules": true, "vendor": true,
	"build": true, "target": true, ".cache": true,
	"__pycache__": true, ".idea": true, ".vscode": true,
}

// ScanDirectory scans a directory recursively for .jce files and indexes them.
func (p *Project) ScanDirectory(dir string) {
	dir = uriToPath(dir)
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if excludeDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".jce" {
			return nil
		}

		uri := pathToURI(path)
		if p.Docs.Get(uri) != nil {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		doc := p.Docs.Open(uri, string(content), 0)
		p.Index.Update(doc)
		return nil
	})
}

// uriToPath converts a file:// URI to a file path.
func uriToPath(uri string) string {
	if strings.HasPrefix(uri, "file://") {
		u, err := url.Parse(uri)
		if err == nil {
			return u.Path
		}
	}
	return uri
}

// pathToURI converts a file path to a file:// URI.
func pathToURI(path string) string {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}
	return "file://" + absPath
}
