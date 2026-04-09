package protocol

import (
	"testing"

	"github.com/edte/jce-lsp/workspace"
)

func TestIntegration_OpenAndIndex(t *testing.T) {
	src := `module TestModule {
	struct UserInfo {
		0 require string name;
		1 require int age;
	};
	enum Status {
		ACTIVE = 0,
		INACTIVE = 1
	};
	interface UserService {
		int getUser(long userId, out UserInfo info);
	};
};`

	project := workspace.NewProject()
	project.OpenDocument("file:///test.jce", src, 1)

	// Verify all symbols are indexed
	syms := project.Index.AllSymbols("file:///test.jce")
	if len(syms) == 0 {
		t.Fatal("no symbols indexed")
	}

	// Check specific symbols
	names := make(map[string]workspace.SymbolKind)
	for _, s := range syms {
		names[s.Name] = s.Kind
	}

	checks := map[string]workspace.SymbolKind{
		"TestModule":  workspace.SymbolModule,
		"UserInfo":    workspace.SymbolStruct,
		"name":        workspace.SymbolField,
		"age":         workspace.SymbolField,
		"Status":      workspace.SymbolEnum,
		"ACTIVE":      workspace.SymbolEnumMember,
		"UserService": workspace.SymbolInterface,
		"getUser":     workspace.SymbolOperation,
	}

	for name, kind := range checks {
		if got, ok := names[name]; !ok {
			t.Errorf("missing symbol '%s'", name)
		} else if got != kind {
			t.Errorf("symbol '%s': expected %v, got %v", name, kind, got)
		}
	}

	t.Logf("Total symbols: %d", len(syms))
}

func TestIntegration_FindDefinition(t *testing.T) {
	src := `module M {
	struct A {
		0 require string name;
	};
	struct B {
		0 require A ref;
	};
};`

	project := workspace.NewProject()
	project.OpenDocument("file:///test.jce", src, 1)

	// Find definition of A
	defs := project.Index.FindDefinition("A")
	if len(defs) == 0 {
		t.Fatal("expected to find definition of A")
	}

	// Filter for the struct definition (not field references)
	var structDef *workspace.Symbol
	for _, d := range defs {
		if d.Kind == workspace.SymbolStruct {
			structDef = d
			break
		}
	}
	if structDef == nil {
		t.Fatal("expected to find struct A definition")
	}
	if structDef.Name != "A" {
		t.Errorf("expected 'A', got '%s'", structDef.Name)
	}
}

func TestIntegration_FindReferences(t *testing.T) {
	src := `module M {
	struct UserInfo {
		0 require string name;
	};
	struct Request {
		0 require UserInfo info;
	};
	struct Response {
		0 require UserInfo user;
	};
};`

	project := workspace.NewProject()
	project.OpenDocument("file:///test.jce", src, 1)

	refs := project.Index.FindReferences("UserInfo")
	// Should find: definition + 2 field type references (at minimum)
	if len(refs) < 3 {
		t.Errorf("expected at least 3 references, got %d", len(refs))
	}

	for _, ref := range refs {
		t.Logf("Ref: %s (%s) in %s", ref.Name, ref.Kind, ref.Parent)
	}
}

func TestIntegration_UpdateAndReindex(t *testing.T) {
	src1 := `module M {
	struct A {
		0 require string name;
	};
};`
	src2 := `module M {
	struct A {
		0 require string name;
		1 require int age;
	};
	struct B {
		0 require A ref;
	};
};`

	project := workspace.NewProject()
	project.OpenDocument("file:///test.jce", src1, 1)

	syms1 := project.Index.AllSymbols("file:///test.jce")
	count1 := len(syms1)

	project.UpdateDocument("file:///test.jce", src2, 2)

	syms2 := project.Index.AllSymbols("file:///test.jce")
	count2 := len(syms2)

	if count2 <= count1 {
		t.Errorf("expected more symbols after update: %d vs %d", count2, count1)
	}

	// Verify B exists now
	defs := project.Index.FindDefinition("B")
	if len(defs) == 0 {
		t.Fatal("expected to find B after update")
	}

	t.Logf("Before: %d symbols, After: %d symbols", count1, count2)
}

func TestIntegration_SymbolHierarchy(t *testing.T) {
	src := `module M {
	struct S {
		0 require int id;
		1 optional string name;
	};
};`

	project := workspace.NewProject()
	project.OpenDocument("file:///test.jce", src, 1)

	// Module should have struct as child
	modDefs := project.Index.FindDefinition("M")
	if len(modDefs) == 0 {
		t.Fatal("module not found")
	}

	// Find the module symbol (not other symbols named M)
	var modSym *workspace.Symbol
	for _, d := range modDefs {
		if d.Kind == workspace.SymbolModule {
			modSym = d
			break
		}
	}
	if modSym == nil {
		t.Fatal("module symbol not found")
	}
	if len(modSym.Children) == 0 {
		t.Fatal("module has no children")
	}

	structSym := modSym.Children[0]
	if structSym.Name != "S" {
		t.Errorf("expected struct S, got %s", structSym.Name)
	}
	if len(structSym.Children) != 2 {
		t.Errorf("expected 2 fields, got %d", len(structSym.Children))
	}

	for _, child := range structSym.Children {
		t.Logf("Field: %s (type: %s)", child.Name, child.Type)
	}
}
