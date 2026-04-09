package parser

import (
	"os"
	"testing"
)

func TestParser_SimpleModule(t *testing.T) {
	input := `module Foo {
		struct Bar {
			0 require string name;
			1 optional int age;
		};
	};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(file.Modules) != 1 {
		t.Fatalf("expected 1 module, got %d", len(file.Modules))
	}

	mod := file.Modules[0]
	if mod.Name != "Foo" {
		t.Errorf("expected module name 'Foo', got %q", mod.Name)
	}
	if len(mod.Structs) != 1 {
		t.Fatalf("expected 1 struct, got %d", len(mod.Structs))
	}

	s := mod.Structs[0]
	if s.Name != "Bar" {
		t.Errorf("expected struct name 'Bar', got %q", s.Name)
	}
	if len(s.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(s.Fields))
	}

	f0 := s.Fields[0]
	if f0.ID != 0 || f0.Modifier != "require" || f0.Type.Name != "string" || f0.Name != "name" {
		t.Errorf("field 0: got ID=%d Mod=%s Type=%s Name=%s", f0.ID, f0.Modifier, f0.Type.Name, f0.Name)
	}

	f1 := s.Fields[1]
	if f1.ID != 1 || f1.Modifier != "optional" || f1.Type.Name != "int" || f1.Name != "age" {
		t.Errorf("field 1: got ID=%d Mod=%s Type=%s Name=%s", f1.ID, f1.Modifier, f1.Type.Name, f1.Name)
	}
}

func TestParser_Enum(t *testing.T) {
	input := `module M {
		enum Color {
			RED = 0,
			GREEN = 1,
			BLUE = 2
		};
	};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	mod := file.Modules[0]
	if len(mod.Enums) != 1 {
		t.Fatalf("expected 1 enum, got %d", len(mod.Enums))
	}

	e := mod.Enums[0]
	if e.Name != "Color" {
		t.Errorf("expected enum name 'Color', got %q", e.Name)
	}
	if len(e.Members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(e.Members))
	}
	if e.Members[0].Name != "RED" || e.Members[0].Value != "0" {
		t.Errorf("member 0: got %s = %s", e.Members[0].Name, e.Members[0].Value)
	}
}

func TestParser_Interface(t *testing.T) {
	input := `module M {
		interface Svc {
			int getUser(long userId, out string name);
			void setUser(string name);
		};
	};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	mod := file.Modules[0]
	if len(mod.Interfaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(mod.Interfaces))
	}

	iface := mod.Interfaces[0]
	if iface.Name != "Svc" {
		t.Errorf("expected interface name 'Svc', got %q", iface.Name)
	}
	if len(iface.Operations) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(iface.Operations))
	}

	op0 := iface.Operations[0]
	if op0.Name != "getUser" || op0.ReturnType.Name != "int" {
		t.Errorf("op 0: name=%s ret=%s", op0.Name, op0.ReturnType.Name)
	}
	if len(op0.Params) != 2 {
		t.Fatalf("op 0: expected 2 params, got %d", len(op0.Params))
	}
	if op0.Params[1].Direction != "out" {
		t.Errorf("op 0 param 1: expected direction 'out', got %q", op0.Params[1].Direction)
	}
}

func TestParser_Const(t *testing.T) {
	input := `module M {
		const int MAX = 100;
		const string VER = "1.0";
	};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	mod := file.Modules[0]
	if len(mod.Consts) != 2 {
		t.Fatalf("expected 2 consts, got %d", len(mod.Consts))
	}
	if mod.Consts[0].Name != "MAX" || mod.Consts[0].Value != "100" {
		t.Errorf("const 0: %s = %s", mod.Consts[0].Name, mod.Consts[0].Value)
	}
	if mod.Consts[1].Name != "VER" || mod.Consts[1].Value != "\"1.0\"" {
		t.Errorf("const 1: %s = %s", mod.Consts[1].Name, mod.Consts[1].Value)
	}
}

func TestParser_GenericTypes(t *testing.T) {
	input := `module M {
		struct S {
			0 require vector<string> names;
			1 optional map<string, int> scores;
			2 optional map<string, vector<int>> nested;
		};
	};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	s := file.Modules[0].Structs[0]
	if len(s.Fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(s.Fields))
	}

	f0 := s.Fields[0]
	if f0.Type.String() != "vector<string>" {
		t.Errorf("field 0 type: expected 'vector<string>', got %q", f0.Type.String())
	}

	f1 := s.Fields[1]
	if f1.Type.String() != "map<string, int>" {
		t.Errorf("field 1 type: expected 'map<string, int>', got %q", f1.Type.String())
	}

	f2 := s.Fields[2]
	if f2.Type.String() != "map<string, vector<int>>" {
		t.Errorf("field 2 type: expected 'map<string, vector<int>>', got %q", f2.Type.String())
	}
}

func TestParser_Include(t *testing.T) {
	input := `#include "other.jce"
module M {
	struct S {
		0 require int id;
	};
};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(file.Includes) != 1 {
		t.Fatalf("expected 1 include, got %d", len(file.Includes))
	}
	if file.Includes[0].Path != "other.jce" {
		t.Errorf("expected include path 'other.jce', got %q", file.Includes[0].Path)
	}
}

func TestParser_DefaultValue(t *testing.T) {
	input := `module M {
		struct S {
			0 optional string name = "";
			1 optional int count = 0;
			2 optional bool active = true;
		};
	};`

	file, errs := Parse(input)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	s := file.Modules[0].Structs[0]
	if s.Fields[0].Default != "\"\"" {
		t.Errorf("field 0 default: expected empty string value, got %q", s.Fields[0].Default)
	}
	if s.Fields[1].Default != "0" {
		t.Errorf("field 1 default: expected '0', got %q", s.Fields[1].Default)
	}
	if s.Fields[2].Default != "true" {
		t.Errorf("field 2 default: expected 'true', got %q", s.Fields[2].Default)
	}
}

func TestParser_RealFile(t *testing.T) {
	content, err := os.ReadFile("../testdata/test.jce")
	if err != nil {
		t.Skip("test.jce not found")
	}

	file, errs := Parse(string(content))
	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("parse error: %s", e)
		}
		t.Fatal("parsing failed")
	}

	if len(file.Modules) != 1 {
		t.Fatalf("expected 1 module, got %d", len(file.Modules))
	}

	mod := file.Modules[0]
	if mod.Name != "TestModule" {
		t.Errorf("expected module 'TestModule', got %q", mod.Name)
	}
	if len(mod.Structs) != 2 {
		t.Errorf("expected 2 structs, got %d", len(mod.Structs))
	}
	if len(mod.Enums) != 1 {
		t.Errorf("expected 1 enum, got %d", len(mod.Enums))
	}
	if len(mod.Interfaces) != 1 {
		t.Errorf("expected 1 interface, got %d", len(mod.Interfaces))
	}
	if len(mod.Consts) != 2 {
		t.Errorf("expected 2 consts, got %d", len(mod.Consts))
	}
}
