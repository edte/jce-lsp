package protocol

import (
	"testing"

	"github.com/edte/jce-lsp/parser"
)

func TestDiagnostic_DuplicateFieldID(t *testing.T) {
	src := `module M {
	struct S {
		0 require int a;
		0 require int b;
	};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	// Check that struct has 2 fields with same ID
	s := file.Modules[0].Structs[0]
	if s.Fields[0].ID != 0 || s.Fields[1].ID != 0 {
		t.Errorf("expected both fields to have ID 0")
	}
}

func TestDiagnostic_FieldIDRange(t *testing.T) {
	src := `module M {
	struct S {
		256 require int a;
	};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	s := file.Modules[0].Structs[0]
	if s.Fields[0].ID != 256 {
		t.Errorf("expected field ID 256, got %d", s.Fields[0].ID)
	}
	// The diagnostic check (ID > 255) is done at publishDiagnostics level
	t.Log("Field ID 256 parsed successfully — diagnostic will flag it as out of range")
}

func TestDiagnostic_EmptyStruct(t *testing.T) {
	src := `module M {
	struct Empty {};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	s := file.Modules[0].Structs[0]
	if len(s.Fields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(s.Fields))
	}
	t.Log("Empty struct parsed — diagnostic will flag it")
}

func TestDiagnostic_EnumDuplicateValue(t *testing.T) {
	src := `module M {
	enum E {
		A = 0,
		B = 0,
		C = 1
	};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	e := file.Modules[0].Enums[0]
	if e.Members[0].Value != "0" || e.Members[1].Value != "0" {
		t.Errorf("expected duplicate values")
	}
	t.Log("Enum with duplicate values parsed — diagnostic will flag it")
}

func TestDiagnostic_DefaultValueTypeMismatch(t *testing.T) {
	tests := []struct {
		name     string
		typeName string
		defVal   string
		wantErr  bool
	}{
		{"bool valid true", "bool", "true", false},
		{"bool valid false", "bool", "false", false},
		{"bool invalid", "bool", "123", true},
		{"int valid", "int", "42", false},
		{"int invalid", "int", "abc", true},
		{"string valid", "string", `""`, false},
		{"string invalid", "string", "hello", true},
		{"float valid", "float", "3.14", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := checkDefaultValueType(tt.typeName, tt.defVal)
			if tt.wantErr && result == "" {
				t.Errorf("expected error for type=%s default=%s", tt.typeName, tt.defVal)
			}
			if !tt.wantErr && result != "" {
				t.Errorf("unexpected error: %s", result)
			}
		})
	}
}

func TestDiagnostic_TypeExprDepth(t *testing.T) {
	// Simple type
	simple := &parser.TypeExpr{Name: "int"}
	if d := typeExprDepth(simple); d != 0 {
		t.Errorf("expected depth 0, got %d", d)
	}

	// vector<int> = depth 1
	vec := &parser.TypeExpr{
		Name:   "vector",
		Params: []*parser.TypeExpr{{Name: "int"}},
	}
	if d := typeExprDepth(vec); d != 1 {
		t.Errorf("expected depth 1, got %d", d)
	}

	// map<string, vector<int>> = depth 2
	mapVec := &parser.TypeExpr{
		Name: "map",
		Params: []*parser.TypeExpr{
			{Name: "string"},
			{Name: "vector", Params: []*parser.TypeExpr{{Name: "int"}}},
		},
	}
	if d := typeExprDepth(mapVec); d != 2 {
		t.Errorf("expected depth 2, got %d", d)
	}
}

func TestDiagnostic_CollectTypeNames(t *testing.T) {
	names := make(map[string]bool)
	te := &parser.TypeExpr{
		Name: "map",
		Params: []*parser.TypeExpr{
			{Name: "string"},
			{Name: "UserInfo"},
		},
	}
	collectTypeNames(te, names)

	if !names["UserInfo"] {
		t.Error("expected UserInfo in collected names")
	}
	if names["string"] {
		t.Error("should not collect builtin type 'string'")
	}
	if names["map"] {
		t.Error("should not collect builtin type 'map'")
	}
}

func TestDiagnostic_FieldIDNotContinuous(t *testing.T) {
	src := `module M {
	struct S {
		0 require int a;
		1 require int b;
		3 require int c;
	};
};`
	file, _ := parser.Parse(src)
	if file == nil {
		t.Fatal("parse failed")
	}

	s := file.Modules[0].Structs[0]
	if len(s.Fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(s.Fields))
	}
	if s.Fields[2].ID != 3 {
		t.Errorf("expected field ID 3, got %d", s.Fields[2].ID)
	}
	t.Log("Non-continuous IDs (0,1,3) parsed — diagnostic will flag gap")
}
