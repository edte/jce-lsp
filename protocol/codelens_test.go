package protocol

import (
	"testing"

	"github.com/edte/jce-lsp/parser"
	"github.com/edte/jce-lsp/workspace"
)

func setupTestHandler(input string) (*Handler, string) {
	uri := "file:///test.jce"
	file, _ := parser.Parse(input)
	h := &Handler{Project: workspace.NewProject()}
	doc := h.Project.Docs.Open(uri, input, 0)
	doc.File = file
	h.Project.Index.Update(doc)
	return h, uri
}

func TestCodeLens_ConstNoRef(t *testing.T) {
	input := "module M {\nconst int MY_CONST = 100;\nstruct Foo {\n0 require int id;\n};\n};"

	h, _ := setupTestHandler(input)
	counts := h.buildRefCounts()

	count := counts[refKey{"M", "MY_CONST"}]
	if count != 0 {
		t.Errorf("expected 0 references for unused const, got %d", count)
	}
}

func TestCodeLens_EnumWithRef(t *testing.T) {
	input := "module M {\nenum Status {\nACTIVE = 0,\nINACTIVE = 1\n};\nstruct Req {\n0 require Status status;\n};\n};"

	h, _ := setupTestHandler(input)
	counts := h.buildRefCounts()

	count := counts[refKey{"M", "Status"}]
	t.Logf("Status enum has %d references", count)
	if count != 1 {
		t.Errorf("expected 1 reference for Status enum, got %d", count)
	}
}

func TestCodeLens_StructWithRef(t *testing.T) {
	input := "module M {\nstruct UserInfo {\n0 require string name;\n};\nstruct Request {\n0 require UserInfo info;\n};\ninterface Svc {\nUserInfo getUser(long id);\n};\n};"

	h, _ := setupTestHandler(input)
	counts := h.buildRefCounts()

	count := counts[refKey{"M", "UserInfo"}]
	t.Logf("UserInfo struct has %d references", count)
	if count < 2 {
		t.Errorf("expected at least 2 references for UserInfo, got %d", count)
	}
}

func TestExtractTypeNames(t *testing.T) {
	tests := []struct {
		name     string
		typeStr  string
		expected []string
	}{
		{"simple", "Status", []string{"Status"}},
		{"builtin", "int", nil},
		{"vector", "vector<Status>", []string{"Status"}},
		{"map", "map<string, UserInfo>", []string{"UserInfo"}},
		{"qualified", "NS::Buttons", []string{"Buttons"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractTypeNames(tt.typeStr)
			if len(got) != len(tt.expected) {
				t.Errorf("extractTypeNames(%q) = %v, want %v", tt.typeStr, got, tt.expected)
				return
			}
			for i := range got {
				if got[i] != tt.expected[i] {
					t.Errorf("extractTypeNames(%q)[%d] = %q, want %q", tt.typeStr, i, got[i], tt.expected[i])
				}
			}
		})
	}
}
