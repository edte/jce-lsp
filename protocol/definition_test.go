package protocol

import (
	"testing"

	"github.com/edte/jce-lsp/parser"
	"github.com/edte/jce-lsp/workspace"
)

func TestExtractPrimaryTypeName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"int", ""},
		{"string", ""},
		{"UserInfo", "UserInfo"},
		{"vector<UserInfo>", "UserInfo"},
		{"map<string, UserInfo>", "UserInfo"},
		{"vector<int>", ""},
		{"map<string, int>", ""},
		{"Module::Type", "Module::Type"},
		{"vector<Module::Type>", "vector<Module::Type>"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := extractPrimaryTypeName(tt.input)
			if result != tt.expected {
				t.Errorf("extractPrimaryTypeName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDefinition_BasicLookup(t *testing.T) {
	src := `module M {
	struct UserInfo {
		0 require string name;
	};
	struct Request {
		0 require UserInfo info;
	};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	// Set up project
	project := workspace.NewProject()
	doc := project.Docs.Open("file:///test.jce", src, 1)
	doc.File = file
	project.Index.Update(doc)

	// Find definition of UserInfo
	syms := project.Index.FindDefinition("UserInfo")
	if len(syms) == 0 {
		t.Fatal("expected to find UserInfo definition")
	}
	if syms[0].Kind != workspace.SymbolStruct {
		t.Errorf("expected SymbolStruct, got %v", syms[0].Kind)
	}
}

func TestDefinition_QualifiedName(t *testing.T) {
	src := `module M {
	struct Foo {
		0 require int id;
	};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	project := workspace.NewProject()
	doc := project.Docs.Open("file:///test.jce", src, 1)
	doc.File = file
	project.Index.Update(doc)

	// Find Foo scoped to module M
	syms := project.Index.FindDefinition("Foo")
	if len(syms) == 0 {
		t.Fatal("expected to find Foo")
	}
	if syms[0].Module != "M" {
		t.Errorf("expected module M, got %s", syms[0].Module)
	}
}
