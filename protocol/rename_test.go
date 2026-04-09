package protocol

import (
	"testing"

	"github.com/edte/jce-lsp/workspace"
)

func TestRename_FindTypeRenameEdits(t *testing.T) {
	src := `module M {
	struct UserInfo {
		0 require string name;
	};
	struct Request {
		0 require UserInfo info;
	};
};`

	project := workspace.NewProject()
	project.OpenDocument("file:///test.jce", src, 1)

	h := &Handler{Project: project}

	edits := findTypeRenameEdits(h, "file:///test.jce", "UserInfo", "UserData")
	if len(edits) < 2 {
		t.Errorf("expected at least 2 edits (definition + reference), got %d", len(edits))
	}

	for i, edit := range edits {
		t.Logf("Edit %d: line=%d col=%d-%d", i, edit.Range.Start.Line, edit.Range.Start.Character, edit.Range.End.Character)
	}
}

func TestRename_WordRange(t *testing.T) {
	content := "    0 require UserInfo info;"
	r := wordRangeAtPosition(content, 0, 14, "UserInfo")
	if r == nil {
		t.Fatal("expected non-nil range")
	}
	t.Logf("Word range: %d-%d", r.startCol, r.endCol)

	word := content[r.startCol:r.endCol]
	if word != "UserInfo" {
		t.Errorf("expected 'UserInfo', got '%s'", word)
	}
}
