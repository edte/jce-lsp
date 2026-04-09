package protocol

import (
	"os"

	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

func (h *Handler) didChangeWatchedFiles(_ *glsp.Context, params *protocol.DidChangeWatchedFilesParams) error {
	for _, change := range params.Changes {
		uri := change.URI

		switch change.Type {
		case protocol.FileChangeTypeCreated, protocol.FileChangeTypeChanged:
			path := uriToFilePath(uri)
			content, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			doc := h.Project.Docs.Open(uri, string(content), 0)
			h.Project.Index.Update(doc)

		case protocol.FileChangeTypeDeleted:
			h.Project.Index.Remove(uri)
			h.Project.Docs.Close(uri)
		}
	}

	h.refCacheDirty = true
	return nil
}
